package ui

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ewilazarus/chyron/internal/bar"
)

// openMenu shows the system's own menu. id is the topic that was clicked on, if any, and row the row of its list.
func (a *app) openMenu(window *application.WebviewWindow, id string, row *bar.Row, x, y int) {
	menu := a.wails.ContextMenu.New()
	item := func(m *application.Menu, label string, do func()) *application.MenuItem {
		return m.Add(label).OnClick(func(*application.Context) { do() })
	}
	for _, v := range a.Store.Views() {
		if v.ID != id {
			continue
		}
		both := func(what string, dismiss func(), mute func(until time.Time)) {
			item(menu.Menu, "Dismiss"+what, dismiss)
			sub := menu.AddSubmenu("Mute" + what)
			item(sub, "For 1 hour", func() { mute(time.Now().Add(time.Hour)) })
			item(sub, "Until tomorrow", func() { mute(bar.Tomorrow(time.Now())) })
			item(sub, "Until I unmute", func() { mute(time.Time{}) })
		}
		what := ""
		if v.Items != nil {
			what = " list"
			if row != nil {
				both("", func() { a.run(func() { a.bar.DismissRow(*row) }) },
					func(until time.Time) { a.run(func() { a.bar.MuteRow(*row, until) }) })
				menu.AddSeparator()
			}
		}
		both(what, func() { a.Store.Dismiss(id) }, func(until time.Time) { a.Store.Mute(id, until) })
		menu.AddSeparator()
	}
	item(menu.Menu, "Mark all as seen", a.Store.SeenAll)
	s, what, turn := a.live.Get(), "bar", "Fold into a dot"
	if s.Folded {
		what, turn = "dot", "Open the bar"
	}
	if fold := item(menu.Menu, turn, func() { go a.toggleFold() }); s.ShortcutFold != "" {
		fold.SetAccelerator(s.ShortcutFold)
	}
	if s.Shortcut != "" {
		item(menu.Menu, "Hide "+what, a.toggle).SetAccelerator(s.Shortcut)
	} else {
		item(menu.Menu, "Hide "+what+" (open Chyron again to show it)", a.toggle)
	}
	if muted, rows := a.Store.Muted(), a.Store.MutedRows(); len(muted)+len(rows) > 0 {
		sub := menu.AddSubmenu("Muted")
		for _, m := range rows {
			item(sub, "Unmute “"+m.Text+"” in "+m.ID, func() { a.Store.UnmuteRow(m.ID, m.Row) })
		}
		for _, id := range muted {
			item(sub, "Unmute "+id, func() { a.Store.Unmute(id) })
		}
	}
	menu.AddSeparator()
	item(menu.Menu, "Quit", a.wails.Quit)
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
		Name: "settings", Title: "Chyron Settings", URL: "/settings.html", Width: 700, Height: 600,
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
