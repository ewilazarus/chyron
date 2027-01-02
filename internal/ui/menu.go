package ui

import (
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/topics"
)

// openMenu shows the system's own menu. It is about what was clicked on: a row of a list, a topic, or else Chyron itself.
func (a *app) openMenu(window *application.WebviewWindow, id string, row *bar.Row, x, y int) {
	menu := a.wails.ContextMenu.New()
	if !a.topicMenu(menu.Menu, id, row) {
		a.appMenu(menu.Menu)
	}
	a.wails.ContextMenu.Add("bar", menu)
	had := front()
	a.opening.Store(false)
	window.OpenContextMenu(&application.ContextMenuData{Id: "bar", X: x, Y: y})
	if had != 0 { // a menu can't work without the keyboard on Windows, where this waits until it closes
		time.Sleep(200 * time.Millisecond)
		if !a.opening.Load() {
			a.win.giveBack(had)
		}
	}
}

func item(m *application.Menu, label string, do func()) *application.MenuItem {
	return m.Add(label).OnClick(func(*application.Context) { do() })
}

// topicMenu is false if the topic is gone.
func (a *app) topicMenu(menu *application.Menu, id string, row *bar.Row) bool {
	views := a.Store.Views()
	i := slices.IndexFunc(views, func(v topics.View) bool { return v.ID == id })
	if i < 0 {
		return false
	}
	v := views[i]
	title, isNew, actions := v.Text, v.New, v.Actions
	renderer, drawn := v.Renderer, pluginItem{Item: id}
	if v.Items != nil {
		actions, renderer = nil, ""
	}
	clicked := bar.Row{ID: id, Text: v.Text, URL: v.URL, Topic: true}
	mark := func(isNew bool) { a.bar.Mark(id, isNew) }
	dismiss := func() { a.bar.Dismiss(id) }
	mute := func(until time.Time) { a.bar.Mute(id, until) }
	if row != nil {
		title, clicked, actions = row.Text, *row, nil
		if i := slices.IndexFunc(v.Items, func(it topics.Item) bool { return it.ID == row.Item && it.Text == row.Text && it.URL == row.URL }); i >= 0 {
			actions, renderer, drawn.Item = v.Items[i].Actions, v.Items[i].Renderer, bar.ItemKey(id, row.Item)
		}
		isNew = slices.ContainsFunc(v.NewItems, func(i int) bool {
			it := v.Items[i]
			return it.ID == row.Item && it.Text == row.Text && it.URL == row.URL
		})
		mark = func(isNew bool) { a.bar.MarkRow(*row, isNew) }
		dismiss = func() { a.bar.DismissRow(*row) }
		mute = func(until time.Time) { a.bar.MuteRow(*row, until) }
	}
	if runtime.GOOS == "darwin" {
		menu.AddSectionHeader(menuTitle(title))
	} else { // which has no titles
		menu.Add(menuTitle(title)).SetEnabled(false)
		menu.AddSeparator()
	}
	for _, action := range actions {
		item(menu, menuTitle(action.Name), func() { a.run(func() { a.bar.Do(clicked, action) }) })
	}
	if len(actions) > 0 {
		menu.AddSeparator()
	}
	label := "Mark as unseen"
	if isNew {
		label = "Mark as seen"
	}
	item(menu, label, func() { a.run(func() { mark(!isNew) }) })
	item(menu, "Dismiss", func() { a.run(dismiss) })
	sub := menu.AddSubmenu("Mute")
	item(sub, "For 1 hour", func() { a.run(func() { mute(time.Now().Add(time.Hour)) }) })
	item(sub, "Until tomorrow", func() { a.run(func() { mute(bar.Tomorrow(time.Now())) }) })
	item(sub, "Until I unmute", func() { a.run(func() { mute(time.Time{}) }) })
	if r, ok := a.Plugins.Find(renderer); ok && (row == nil || row.Item != "") {
		drawn.Plugin = r.Plugin
		item(menu, "Settings for this item…", func() { go a.openItem(drawn) })
	}
	menu.AddSeparator()
	a.appMenu(menu.AddSubmenu("Chyron"))
	return true
}

func (a *app) appMenu(menu *application.Menu) {
	s, what, turn := a.live.Get(), "bar", "Fold into a dot"
	if s.Folded {
		what, turn = "dot", "Open the bar"
	}
	item(menu, "Mark all as seen", func() { go a.run(a.bar.SeenAll) })
	any := slices.ContainsFunc(a.Store.Views(), func(v topics.View) bool { return !v.New || len(v.NewItems) < len(v.Items) })
	item(menu, "Dismiss all seen", func() { go a.run(a.bar.DismissSeen) }).SetEnabled(any)
	if fold := item(menu, turn, func() { go a.toggleFold() }); s.ShortcutFold != "" {
		fold.SetAccelerator(s.ShortcutFold)
	}
	if s.Shortcut != "" { // which is also the way to get it back
		item(menu, "Hide "+what, a.toggle).SetAccelerator(s.Shortcut)
	}
	menu.AddSeparator()
	item(menu, "Quit Chyron", a.wails.Quit)
}

// menuTitle keeps a menu from getting as wide as the longest topic.
func menuTitle(text string) string {
	const most = 40
	if r := []rune(text); len(r) > most {
		text = strings.TrimSpace(string(r[:most-1])) + "…"
	}
	if runtime.GOOS == "windows" {
		text = strings.ReplaceAll(text, "&", "&&") // one alone would underline the next letter
	}
	return text
}

func (a *app) openSettings() {
	a.opening.Store(true)
	if w := a.settings.Load(); w != nil {
		w.Focus()
		return
	}
	theme := a.live.Get().Theme
	background := application.NewRGB(0xf4, 0xf4, 0xf7)
	if a.dark(theme) {
		background = application.NewRGB(0x1b, 0x1c, 0x24)
	}
	w := a.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "settings", Title: "Chyron Settings", URL: "/settings.html", Width: 700, Height: 700,
		DisableResize: true, DefaultContextMenuDisabled: true, BackgroundColour: background,
		Mac: application.MacWindow{Appearance: map[string]application.MacAppearanceType{
			"light": application.NSAppearanceNameAqua, "dark": application.NSAppearanceNameDarkAqua}[theme], TitleBar: application.MacTitleBarHidden},
		Windows: application.WindowsWindow{Theme: map[string]application.Theme{"light": application.Light, "dark": application.Dark}[theme]},
	})
	a.settings.Store(w)
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { a.settings.CompareAndSwap(w, nil) })
	w.Show()
	w.Focus()
}
