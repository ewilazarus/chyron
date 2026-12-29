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
		label := "Dismiss"
		if v.Items != nil {
			label = "Dismiss list"
			if row != nil {
				item(menu.Menu, "Dismiss", func() { a.run(func() { a.bar.DismissRow(*row) }) })
			}
		}
		item(menu.Menu, label, func() { a.Store.Dismiss(id) })
		mute := menu.AddSubmenu("Mute")
		item(mute, "For 1 hour", func() { a.Store.Mute(id, time.Now().Add(time.Hour)) })
		item(mute, "Until tomorrow", func() { a.Store.Mute(id, bar.Tomorrow(time.Now())) })
		item(mute, "Until I unmute", func() { a.Store.Mute(id, time.Time{}) })
		menu.AddSeparator()
	}
	item(menu.Menu, "Mark all as seen", a.Store.SeenAll)
	if s := a.live.Get().Shortcut; s != "" {
		item(menu.Menu, "Hide bar", a.toggle).SetAccelerator(s)
	} else {
		item(menu.Menu, "Hide bar (open Chyron again to show it)", a.toggle)
	}
	if muted := a.Store.Muted(); len(muted) > 0 {
		sub := menu.AddSubmenu("Muted topics")
		for _, id := range muted {
			item(sub, "Unmute "+id, func() { a.Store.Unmute(id) })
		}
	}
	menu.AddSeparator()
	item(menu.Menu, "Settings…", a.openSettings).SetAccelerator("CmdOrCtrl+,")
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
	w := a.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "settings", Title: "Chyron Settings", URL: "/settings.html", Width: 520, Height: 640,
		DisableResize: true, DefaultContextMenuDisabled: true, BackgroundColour: application.NewRGB(0x17, 0x18, 0x1f),
		Mac: application.MacWindow{Appearance: application.NSAppearanceNameDarkAqua},
	})
	a.settings.Store(w)
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { a.settings.CompareAndSwap(w, nil) })
	w.Show()
	w.Focus()
}
