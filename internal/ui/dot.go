package ui

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/settings"
)

// The dot is a small window of its own, and the bar's window keeps its size: resizing one while it moves would stutter.

// edit changes settings from outside the settings window, and brings that up to date.
func (a *app) edit(f func(*settings.Settings)) {
	if err := a.live.Edit(func(s *settings.Settings) error { f(s); return nil }); err != nil {
		log.Println("settings:", err)
	}
	if w := a.settings.Load(); w != nil {
		call(w, "refresh")
	}
}

// fold turns the bar into the dot, or back.
func (a *app) fold(on bool) { a.edit(func(s *settings.Settings) { s.Folded = on }) }

func (a *app) toggleFold() { a.edit(func(s *settings.Settings) { s.Folded = !s.Folded }) }

func (a *app) dotPressed() { a.run(func() { a.bar.PressDot(); a.win.stopRipple() }) }

func (a *app) dotDragged() { a.run(a.bar.DragDot) }

func (a *app) dotClicked() {
	defer a.run(a.bar.Release) // after it, or the label would show for a moment
	a.tvClicked(false)
}

// tvClicked folds the bar or opens it, unless the TV is an "Undo" now.
func (a *app) tvClicked(fold bool) {
	undone := false
	a.run(func() { undone = a.bar.UndoSeen() })
	if !undone {
		a.fold(fold)
	}
}

// dotDropped sends the dot to the nearest corner. x and y are its middle.
func (a *app) dotDropped(x, y int) {
	defer a.run(a.bar.Release)
	screen, top, right := bar.Nearest(a.allScreens(), x, y)
	look := lookOf(a.live.Get())
	look.Top, look.Right = top, right
	a.dropped(a.win.dot, screen, bar.DotRect(screen.Rect, look), look)
}

func (a *app) barPressed() { a.run(a.bar.PressBar) }

// barSorting is for an item that is dragged along the bar, to another place among its neighbours. The page moves it.
func (a *app) barSorting() {
	a.run(a.bar.PressSort)
	call(a.win.bar, "sortFrom")
}

// barDropped sends the bar to the nearest edge, top or bottom. x and y are the pointer.
func (a *app) barDropped(x, y int) {
	defer a.run(a.bar.Release)
	screen, top, _ := bar.Nearest(a.allScreens(), x, y)
	look := lookOf(a.live.Get())
	look.Top = top
	a.dropped(a.win.bar, screen, bar.BarRect(screen.Rect, look), look)
}

func (a *app) dropped(w *application.WebviewWindow, screen bar.Screen, to bar.Rect, look bar.Look) {
	if screen.Name == "" {
		return
	}
	if calm() {
		setFrame(w, to)
	} else {
		glide(w, to, 0.26)
	}
	a.edit(func(s *settings.Settings) {
		if s.Screen != "" || !screen.Main { // or it stays with the main one, whichever that is
			s.Screen = screen.Name
		}
		s.Edge, s.Side = "bottom", "left"
		if look.Top {
			s.Edge = "top"
		}
		if look.Right {
			s.Side = "right"
		}
	})
}
