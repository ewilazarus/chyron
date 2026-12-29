package ui

import (
	"log"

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

func (a *app) dotClicked() {
	a.run(a.bar.ReleaseDot)
	a.fold(false)
}

// dotDropped sends the dot to the nearest corner. x and y are its middle.
func (a *app) dotDropped(x, y int) {
	defer a.run(a.bar.ReleaseDot)
	screen, top, right := bar.Nearest(a.allScreens(), x, y)
	if screen.Name == "" {
		return
	}
	look := lookOf(a.live.Get())
	look.Top, look.Right = top, right
	glide(a.win.dot, bar.DotRect(screen.Rect, look), 0.26)
	a.edit(func(s *settings.Settings) {
		if s.Screen != "" || !screen.Main { // or it stays with the main one, whichever that is
			s.Screen = screen.Name
		}
		s.Edge, s.Side = "bottom", "left"
		if top {
			s.Edge = "top"
		}
		if right {
			s.Side = "right"
		}
	})
}
