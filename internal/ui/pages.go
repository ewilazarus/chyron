package ui

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"runtime"
	"strconv"
	"strings"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/settings"
)

//go:embed page
var files embed.FS

// pages serves the windows' pages and the calls they make. Nothing outside the app can reach it.
func (a *app) pages() http.Handler {
	page, _ := fs.Sub(files, "page")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(page))
	on := func(path string, f func(get func(string) string) any) {
		mux.HandleFunc("/ui/"+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(f(r.URL.Query().Get))
		})
	}
	number := func(s string) int { n, _ := strconv.Atoi(s); return n }

	on("ready", func(get func(string) string) any {
		if get("page") == "list" {
			a.listReady.Store(true)
		} else {
			a.barReady.Store(true)
		}
		if a.running.Load() { // the page had to reload and is empty, which happens after sleep
			a.run(func() { a.show(a.live.Get()) })
		}
		return nil
	})
	on("fit", func(get func(string) string) any {
		widths := []int{}
		for _, w := range strings.Split(get("widths"), ",") {
			widths = append(widths, number(w))
		}
		var answer any
		a.run(func() {
			if l, ok := a.bar.Fit(number(get("serial")), widths, number(get("more")), number(get("space"))); ok {
				answer = l
			}
		})
		return answer
	})
	on("click", func(get func(string) string) any {
		var isNew bool
		a.run(func() { a.bar.Click(get("id"), get("url"), number(get("x"))); isNew = a.bar.IsNew(get("id")) })
		return isNew
	})
	on("row", func(get func(string) string) any {
		var r bar.Row
		if json.Unmarshal([]byte(get("row")), &r) == nil {
			a.run(func() { a.bar.ClickRow(r) })
		}
		return nil
	})
	on("scroll", func(get func(string) string) any { a.run(a.bar.Scrolled); return nil })
	on("menu", func(get func(string) string) any {
		window := a.win.bar
		if get("from") == "list" {
			window = a.win.list
		}
		var row *bar.Row
		if r := (bar.Row{}); json.Unmarshal([]byte(get("row")), &r) == nil && !r.Topic {
			row = &r
		}
		go a.openMenu(window, get("id"), row, number(get("x")), number(get("y")))
		return nil
	})

	on("settings/open", func(get func(string) string) any { go a.openSettings(); return nil })
	on("settings", func(get func(string) string) any { return a.state(nil) })
	on("settings/change", func(get func(string) string) any {
		return a.state(a.live.Edit(func(s *settings.Settings) error {
			if err := json.Unmarshal([]byte(get("json")), s); err != nil {
				return errors.New("that is not a valid value")
			}
			return nil
		}))
	})
	on("port/retry", func(get func(string) string) any { return a.state(a.live.Retry()) })
	on("token/copy", func(get func(string) string) any {
		if a.Token() == "" || !a.wails.Clipboard.SetText(a.Token()) {
			return a.state(errors.New("the token couldn't be copied"))
		}
		return a.state(nil)
	})
	on("token/replace", func(get func(string) string) any { return a.state(a.ReplaceToken()) })
	return mux
}

type state struct {
	Settings settings.Settings `json:"settings"`
	Shortcut string            `json:"shortcut"` // as the system writes it
	Screens  []string          `json:"screens"`
	Token    string            `json:"token"`
	Mac      bool              `json:"mac"`
	Open     bool              `json:"open"` // the port is
	Error    string            `json:"error"`
}

func (a *app) state(err error) state {
	s := state{Settings: a.live.Get(), Token: a.Token(), Mac: runtime.GOOS == "darwin", Open: a.Listening()}
	if s.Settings.Shortcut != "" {
		s.Shortcut = pretty(s.Settings.Shortcut)
	}
	for _, screen := range a.allScreens() {
		s.Screens = append(s.Screens, screen.Name)
	}
	if err != nil {
		s.Error = err.Error()
	}
	return s
}
