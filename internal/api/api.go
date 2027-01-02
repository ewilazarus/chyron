// Package api is how sources talk to the bar, and decides who may.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

const (
	maxBody = 1 << 20
	product = "chyron" // the Server header, by which a second copy knows the first
)

// Item is an item with what became of it.
type Item struct {
	topics.Item
	New   bool      `json:"new"`
	Stale bool      `json:"stale"`
	Since time.Time `json:"since,omitzero"` // when it last changed
}

// Topic is a topic with its items. Its level is that of the worst one that wasn't seen.
type Topic struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Icon  string `json:"icon,omitempty"`
	Level string `json:"level,omitempty"`
	New   bool   `json:"new"`
	Items []Item `json:"items"`
}

// shown is what is on the bar: the items by themselves, and the topics.
func shown(s *topics.Store, commands bool) ([]Item, []Topic) {
	items, lists := []Item{}, []Topic{}
	item := func(it topics.Item, isNew, stale bool, since time.Time) Item {
		if !commands {
			it.Run, it.Actions = "", slices.Clone(it.Actions) // the store has the same ones
			for i := range it.Actions {
				it.Actions[i].Run = ""
			}
		}
		return Item{it, isNew, stale, since}
	}
	for _, v := range s.Views() {
		if v.Items == nil {
			items = append(items, item(topics.Item{ID: v.ID, Text: v.Text, Icon: v.Icon, Level: v.Level, Detail: v.Detail, URL: v.URL, Run: v.Run,
				Actions: v.Actions, TTL: v.TTL, StaleAfter: v.StaleAfter, Quiet: v.Quiet, Renderer: v.Renderer}, v.New, v.Stale, v.Since))
			continue
		}
		t := Topic{ID: v.ID, Text: v.Text, Icon: v.Icon, Level: v.Level, New: v.New}
		for i, it := range v.Items {
			t.Items = append(t.Items, item(it, slices.Contains(v.NewItems, i), v.ItemStale[i], v.ItemSince[i]))
		}
		lists = append(lists, t)
	}
	return items, lists
}

// Handler serves the topics and items. token returns the password for other machines; empty lets none in. show is called
// when the app is started a second time.
func Handler(s *topics.Store, token func() string, show func()) http.Handler {
	mux := http.NewServeMux()
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	}
	// Commands can hold passwords, and the way to other machines is not encrypted, so they don't see them.
	mux.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) { items, _ := shown(s, local(r)); send(w, items) })
	mux.HandleFunc("GET /topics", func(w http.ResponseWriter, r *http.Request) { _, lists := shown(s, local(r)); send(w, lists) })

	putItem := func(w http.ResponseWriter, r *http.Request) {
		it, err := decode[topics.Item](w, r)
		if err == nil {
			err = allowedToRun(r, it)
		}
		if err == nil {
			it.ID = r.PathValue("item")
			err = s.PutItem(r.PathValue("topic"), it)
		}
		answer(w, err)
	}
	removeItem := func(w http.ResponseWriter, r *http.Request) {
		answer(w, s.RemoveItem(r.PathValue("topic"), r.PathValue("item")))
	}
	mux.HandleFunc("PUT /items/{item}", putItem)
	mux.HandleFunc("PUT /topics/{topic}/items/{item}", putItem)
	mux.HandleFunc("DELETE /items/{item}", removeItem)
	mux.HandleFunc("DELETE /topics/{topic}/items/{item}", removeItem)
	mux.HandleFunc("PUT /topics/{topic}/items", func(w http.ResponseWriter, r *http.Request) {
		items, err := decode[[]topics.Item](w, r)
		if err == nil {
			err = allowedToRun(r, items...)
		}
		if err == nil {
			err = s.PutItems(r.PathValue("topic"), items)
		}
		answer(w, err)
	})
	mux.HandleFunc("PUT /topics/{topic}", func(w http.ResponseWriter, r *http.Request) {
		t, err := decode[struct{ Text, Icon string }](w, r)
		if err == nil {
			err = s.PutTopic(r.PathValue("topic"), t.Text, t.Icon)
		}
		answer(w, err)
	})
	mux.HandleFunc("DELETE /topics/{topic}", func(w http.ResponseWriter, r *http.Request) { answer(w, s.RemoveTopic(r.PathValue("topic"))) })
	mux.HandleFunc("POST /show", func(w http.ResponseWriter, r *http.Request) {
		if !local(r) {
			http.Error(w, "only from this computer", http.StatusForbidden)
			return
		}
		show()
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", product)
		if !allowed(r, token()) {
			http.Error(w, "refused: browsers can't use this, and other machines need the token", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var errCommand = errors.New("refused: a command (run) is accepted only from this computer")

func allowedToRun(r *http.Request, items ...topics.Item) error {
	if !local(r) && slices.ContainsFunc(items, topics.Item.HasCommand) {
		return errCommand
	}
	return nil
}

func answer(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, errCommand):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.As(err, &topics.NotThere{}):
		http.Error(w, err.Error(), http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var t T
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields() // a misspelt field should not pass in silence
	err := d.Decode(&t)
	if err == nil && d.Decode(&struct{}{}) != io.EOF {
		err = errors.New("more than one value")
	}
	if err != nil {
		return t, errors.New("bad JSON: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	return t, nil
}

// allowed lets this computer in without a password, and other machines only with it.
func allowed(r *http.Request, token string) bool {
	// A web page open on this computer can reach localhost too: refuse anything a browser sent.
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		return false
	}
	if local(r) {
		// The name must be local as well, or a web site whose name points here would pass.
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	sent, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && token != "" && subtle.ConstantTimeCompare([]byte(sent), []byte(token)) == 1
}

func local(r *http.Request) bool {
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && from.Addr().Unmap().IsLoopback()
}
