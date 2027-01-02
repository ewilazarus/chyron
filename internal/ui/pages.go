package ui

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/settings"
	"github.com/ewilazarus/chyron/internal/topics"
	"github.com/ewilazarus/chyron/internal/update"
)

//go:embed page
var files embed.FS

// pages serves the windows' pages and the calls they make. Nothing outside the app can reach it.
func (a *app) pages() http.Handler {
	page, _ := fs.Sub(files, "page")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(page))
	mux.HandleFunc("/card.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", hostPolicy)
		http.ServeFileFS(w, r, page, "card.html")
	})
	mux.HandleFunc("GET /plugin/{plugin}/{renderer}", a.pluginPage)
	on := func(path string, f func(get func(string) string) any) {
		mux.HandleFunc("/ui/"+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(f(r.URL.Query().Get))
		})
	}
	number := func(s string) int { n, _ := strconv.Atoi(s); return n }

	on("ready", func(get func(string) string) any {
		if c := a.win.cardNamed(get("page")); c != nil {
			a.cardsReady.Add(1)
			if a.running.Load() {
				a.run(func() { a.cardReady(c) })
			}
			return nil
		}
		map[string]*atomic.Bool{"bar": &a.barReady, "list": &a.listReady, "sub": &a.subReady, "dot": &a.dotReady, "tip": &a.tipReady, "ripple": &a.rippleReady}[get("page")].Store(true)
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
		click := a.bar.Click
		if get("page") == "tip" {
			click = a.bar.ClickTip
		}
		a.run(func() { click(get("id"), get("url"), number(get("x"))); isNew = a.bar.IsNew(get("id")) })
		return isNew
	})
	on("row", func(get func(string) string) any {
		var r bar.Row
		if json.Unmarshal([]byte(get("row")), &r) == nil {
			a.run(func() { a.bar.ClickRow(r) })
		}
		return nil
	})
	on("act", func(get func(string) string) any {
		a.run(func() { a.bar.ClickAction(number(get("serial")), number(get("n"))) })
		return nil
	})
	on("over", func(get func(string) string) any {
		var s bar.Spot
		json.Unmarshal([]byte(get("spot")), &s)
		a.run(func() { a.bar.Over(get("page"), s) })
		return nil
	})
	on("placed", func(get func(string) string) any {
		var at map[string]bar.Place
		if json.Unmarshal([]byte(get("at")), &at) == nil {
			a.run(func() { a.bar.Placed(get("page"), at) })
		}
		return nil
	})
	on("card", func(get func(string) string) any {
		a.run(func() {
			a.win.started(number(get("serial")))
			a.bar.CardSize(number(get("serial")), number(get("w")), number(get("h")))
		})
		return nil
	})
	on("pin", func(get func(string) string) any {
		pinned := false
		a.run(func() { pinned = a.bar.TogglePin(number(get("serial"))) })
		return pinned
	})
	mux.HandleFunc("/ui/history", a.history)
	on("scroll", func(get func(string) string) any { a.run(a.bar.Scrolled); return nil })
	on("menu", func(get func(string) string) any {
		a.run(a.bar.NoCard)
		window, x := a.win.bar, number(get("x"))
		switch get("from") {
		case "list":
			window = a.win.list.WebviewWindow
		case "sub":
			window = a.win.sub.WebviewWindow
		case "dot":
			window = a.win.dot
		case "tip": // the strip can go while its menu is open
			window = a.win.dot
			a.run(func() { x = a.bar.TipAt(x) })
		}
		var row *bar.Row
		if r := (bar.Row{}); json.Unmarshal([]byte(get("row")), &r) == nil && !r.Topic {
			row = &r
		}
		go a.openMenu(window, get("id"), row, x, number(get("y")))
		return nil
	})

	on("hand", func(get func(string) string) any {
		if c := a.win.cardNamed(get("page")); c != nil {
			c.hand.Store(int32(number(get("on"))))
		} else if hand := map[string]*atomic.Bool{"bar": &a.win.barHand, "list": &a.win.list.hand, "sub": &a.win.sub.hand, "dot": &a.win.dotHand, "tip": &a.win.tipHand}[get("page")]; hand != nil {
			hand.Store(get("on") != "")
		}
		cursor(a.win.hand())
		return nil
	})
	on("fold", func(get func(string) string) any { go a.tvClicked(true); return nil })
	on("grab", func(get func(string) string) any {
		a.run(func() { a.bar.GrabPin(number(get("serial")), get("edges")) })
		return nil
	})
	on("drop", func(func(string) string) any { a.run(a.bar.DropPin); return nil })
	on("sorts", func(get func(string) string) any { a.sorts.Store(get("on") != ""); return nil })
	on("sort/start", func(func(string) string) any { a.run(a.bar.PressSort); return nil }) // beside the dot
	on("sort", func(get func(string) string) any {                                         // without ids, it is back where it was
		var ids []string
		json.Unmarshal([]byte(get("ids")), &ids)
		a.run(func() { a.bar.Sort(ids); a.bar.Release() })
		return nil
	})
	on("drag", func(get func(string) string) any { go a.drag(get("page") == "bar"); return nil })
	on("tip", func(get func(string) string) any {
		a.run(func() {
			a.bar.TipSize(number(get("serial")), number(get("w")), number(get("h")), get("over") != "", strings.Split(get("hidden"), "\n"))
		})
		return nil
	})
	on("repository/open", func(get func(string) string) any { a.win.OpenLink("https://github.com/ewilazarus/chyron"); return nil })
	on("settings/open", func(get func(string) string) any { go a.openSettings(); return nil })
	on("settings", func(get func(string) string) any {
		s := a.state(nil)
		s.GoTo = a.goTo.Swap(nil)
		return s
	})
	on("settings/change", func(get func(string) string) any {
		return a.state(a.live.Edit(func(s *settings.Settings) error {
			if err := json.Unmarshal([]byte(get("json")), s); err != nil {
				return errors.New("that is not a valid value")
			}
			return nil
		}))
	})
	on("plugins/item", func(get func(string) string) any {
		return a.state(a.changeItem(get("plugin"), get("item"), get("json")))
	})
	on("plugins/forget", func(get func(string) string) any {
		return a.state(a.live.Edit(func(s *settings.Settings) error { s.ForgetItem(get("plugin"), get("item")); return nil }))
	})
	on("plugins/install", func(get func(string) string) any { return a.state(a.pluginsChange(a.Installer.Install(get("plugin")))) })
	on("plugins/remove", func(get func(string) string) any { return a.state(a.pluginsChange(a.Installer.Remove(get("plugin")))) })
	on("plugins/check", func(get func(string) string) any {
		latest, newer, err := a.Installer.Check(get("plugin"))
		answer := map[string]any{"latest": latest, "newer": newer}
		if err != nil {
			answer["error"] = err.Error()
		}
		return answer
	})
	on("plugins/open", func(get func(string) string) any {
		for _, k := range a.Installer.Known {
			if k.Name == get("plugin") {
				a.win.OpenLink("https://github.com/" + k.Repo)
			}
		}
		return nil
	})
	on("port/retry", func(get func(string) string) any { return a.state(a.live.Retry()) })
	on("token/copy", func(get func(string) string) any {
		if a.Token() == "" || !a.wails.Clipboard.SetText(a.Token()) {
			return a.state(errors.New("the token couldn't be copied"))
		}
		return a.state(nil)
	})
	on("token/replace", func(get func(string) string) any { return a.state(a.ReplaceToken()) })
	on("example/copy", func(get func(string) string) any {
		if !a.wails.Clipboard.SetText(a.example(a.Token())) {
			return a.state(errors.New("the example couldn't be copied"))
		}
		return a.state(nil)
	})
	on("topic/test", func(get func(string) string) any {
		const id = "chyron/test"
		a.Store.Unmute(id)
		a.Store.Delete(id) // or it would be no news the second time
		return a.state(a.Store.Put(topics.Topic{ID: id, Text: "Hello from Chyron", Icon: "f0e7", Level: "good", TTL: 600}))
	})
	on("unmute", func(get func(string) string) any {
		if row := get("row"); row != "" {
			a.Store.UnmuteRow(get("id"), row)
		} else {
			a.Store.Unmute(get("id"))
		}
		return a.state(nil)
	})
	// The page keeps the text of a row, because the row may not be in the list now. until is in milliseconds; 0 is no end.
	on("mute", func(get func(string) string) any {
		until := time.Time{}
		if ms := number(get("until")); ms > 0 {
			until = time.UnixMilli(int64(ms))
		}
		if row := get("row"); row != "" {
			it := topics.Item{Text: get("text")}
			if row != it.Text { // then it is known by its id or link, which are the same here
				it.ID = row
			}
			a.Store.MuteRow(get("id"), it, until)
		} else {
			a.Store.Mute(get("id"), until)
		}
		return a.state(nil)
	})
	on("author/mail", func(get func(string) string) any {
		a.win.OpenLink("mailto:gvclima@gmail.com?subject=Chyron")
		return nil
	})
	on("files/open", func(get func(string) string) any {
		path := filepath.Dir(a.Path)
		if get("what") == "log" {
			path = filepath.Join(path, "chyron.log")
		}
		return a.state(openURL(path))
	})
	on("update/check", func(get func(string) string) any {
		latest, newer, err := update.Check(a.Version)
		answer := map[string]any{"latest": latest, "newer": newer}
		if err != nil {
			answer["error"] = err.Error()
		}
		return answer
	})
	on("update/notes", func(get func(string) string) any {
		a.win.OpenLink("https://github.com/ewilazarus/chyron/releases/tag/v" + url.PathEscape(get("version")))
		return nil
	})
	on("update/run", func(get func(string) string) any {
		if !a.updating.CompareAndSwap(false, true) {
			return a.state(nil)
		}
		defer a.updating.Store(false)
		return a.state(update.FromApp(a.Version, filepath.Join(filepath.Dir(a.Path), "update.log")))
	})
	return mux
}

// example is a request that puts a topic on the bar.
func (a *app) example(token string) string {
	s, host, header := a.live.Get(), "127.0.0.1", ""
	if s.Network {
		if name, err := os.Hostname(); err == nil {
			host = name
		}
		header = ` -H "Authorization: Bearer ` + token + `"`
	}
	return fmt.Sprintf(`curl -X PUT http://%s:%d/items/hello%s -d '{"text": "Hello"}'`, host, s.Port, header)
}

type muted struct {
	ID    string `json:"id"`
	Row   string `json:"row"`
	Text  string `json:"text"`
	Until int64  `json:"until"` // in milliseconds; 0 is no end
}

type state struct {
	Settings settings.Settings            `json:"settings"`
	Keys     map[settings.Action][]string `json:"keys"` // what is written on them
	Defaults map[settings.Action]string   `json:"defaults"`
	Version  string                       `json:"version"`
	Muted    []muted                      `json:"muted"`
	Plugins  []pluginState                `json:"plugins"`
	GoTo     *pluginItem                  `json:"go_to,omitempty"` // only once
	Tomorrow int64                        `json:"tomorrow"`        // when a mute until tomorrow ends
	Example  string                       `json:"example"`
	Screens  []string                     `json:"screens"`
	Token    string                       `json:"token"`
	Mac      bool                         `json:"mac"`
	Open     bool                         `json:"open"` // the port is
	Error    string                       `json:"error"`
}

func (a *app) state(err error) state {
	s := state{Settings: a.live.Get(), Token: a.Token(), Mac: runtime.GOOS == "darwin", Open: a.Listening(),
		Keys: map[settings.Action][]string{}, Defaults: map[settings.Action]string{}, Version: a.Version, Muted: []muted{}, Plugins: a.pluginStates(), Tomorrow: bar.Tomorrow(time.Now()).UnixMilli(), Example: a.example("…")}
	for _, m := range a.Store.Mutes() {
		until := int64(0)
		if !m.Until.IsZero() {
			until = m.Until.UnixMilli()
		}
		s.Muted = append(s.Muted, muted{m.ID, m.Row, m.Text, until})
	}
	defaults := settings.Default()
	for _, action := range settings.Actions {
		s.Defaults[action] = *defaults.Keys(action)
		if keys := *s.Settings.Keys(action); keys != "" {
			s.Keys[action] = keycaps(keys)
		}
	}
	for _, screen := range a.allScreens() {
		s.Screens = append(s.Screens, screen.Name)
	}
	if err != nil {
		s.Error = err.Error()
	}
	return s
}
