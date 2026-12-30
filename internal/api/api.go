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

	"github.com/ewilazarus/chyron/internal/topics"
)

const (
	maxBody = 1 << 20
	product = "chyron" // the Server header, by which a second copy knows the first
)

// Handler serves the topics. token returns the password for other machines; empty lets none in. show is called when
// the app is started a second time.
func Handler(s *topics.Store, token func() string, show func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /topics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		views := s.Views()
		if !local(r) { // commands can hold passwords, and this is not encrypted
			without := func(actions []topics.Action) []topics.Action {
				actions = slices.Clone(actions) // the store has the same ones
				for i := range actions {
					actions[i].Run = ""
				}
				return actions
			}
			for i := range views {
				views[i].Run, views[i].Actions = "", without(views[i].Actions)
				for j := range views[i].Items {
					it := &views[i].Items[j]
					it.Run, it.Actions = "", without(it.Actions)
				}
			}
		}
		json.NewEncoder(w).Encode(views)
	})
	mux.HandleFunc("PUT /topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, err := decode(http.MaxBytesReader(w, r.Body, maxBody))
		if err == nil && t.HasCommand() && !local(r) {
			http.Error(w, "refused: a command (run) is accepted only from this computer", http.StatusForbidden)
			return
		}
		if err == nil {
			t.ID = r.PathValue("id")
			err = s.Put(t)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !s.Delete(r.PathValue("id")) {
			http.Error(w, "no such topic", http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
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

func decode(body io.Reader) (topics.Topic, error) {
	var t topics.Topic
	d := json.NewDecoder(body)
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
