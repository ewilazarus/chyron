package ui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/plugins"
	"github.com/ewilazarus/chyron/internal/settings"
	"github.com/ewilazarus/chyron/internal/topics"
)

func probe(t *testing.T) *app {
	t.Helper()
	loaded, err := plugins.Load([]string{"testdata/probe"})
	if err != nil {
		t.Fatal(err)
	}
	return &app{Config: Config{Store: topics.New(time.Now), Plugins: loaded}}
}

func TestThePageOfAPlugin(t *testing.T) {
	h := guard(probe(t).pages())
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	w := get("/plugin/probe/main")
	page := w.Body.String()
	if w.Code != 200 || w.Header().Get("Content-Security-Policy") != framePolicy || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	ours, theirs := strings.Index(page, "const chyron ="), strings.Index(page, "chyron.start(")
	if ours < 0 || theirs < ours {
		t.Errorf("chyron isn't there before the page needs it: %d %d", ours, theirs)
	}
	for _, path := range []string{"/plugin/probe/gone", "/plugin/gone/main", "/plugin/probe/main.html", "/plugin/probe/../plugin.json"} {
		if w := get(path); w.Code == 200 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := get("/card.html?card2"); w.Code != 200 || w.Header().Get("Content-Security-Policy") != hostPolicy {
		t.Errorf("card.html: %d %v", w.Code, w.Header())
	}
}

func TestThePageReadsTheHistory(t *testing.T) {
	a := probe(t)
	if err := a.Store.PutItem("", topics.Item{ID: "cpu", Text: "CPU", Renderer: "probe/main", Data: json.RawMessage(`[1,{"v":2}]`)}); err != nil {
		t.Fatal(err)
	}
	a.live = settings.NewLive("", settings.Settings{}, settings.Settings{Plugins: map[string]settings.Plugin{"probe": {Items: map[string]settings.PluginItem{"cpu": {Settings: map[string]any{"rows": 7.0}}}}}}, settings.System{})
	get := func(after string) string {
		r := httptest.NewRequest("GET", "/ui/history?topic=&item=cpu&renderer=probe%2Fmain", nil) // always the same: see history
		r.Header.Set("X-After", after)
		r.Header.Set("X-Chyron", "1")
		w := httptest.NewRecorder()
		guard(a.pages()).ServeHTTP(w, r)
		return strings.TrimSpace(w.Body.String())
	}
	if got := get("0"); got != `{"entries":[1,{"v":2}],"last":2,"settings":{"rows":7}}` {
		t.Error(got)
	}
	if got := get("2"); got != `{"entries":[],"last":2,"settings":{"rows":7}}` {
		t.Error(got)
	}
}

// What a card tells its page must not have the commands of an item, or its links.
func TestACardHoldsNoCommands(t *testing.T) {
	data, _ := json.Marshal(bar.Card{Buttons: "Open"})
	var fields map[string]any
	json.Unmarshal(data, &fields)
	for _, name := range []string{"run", "url", "actions", "does"} {
		if _, ok := fields[name]; ok {
			t.Errorf("it has %s", name)
		}
	}
}
