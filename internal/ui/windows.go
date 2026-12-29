package ui

import (
	"encoding/json"
	"log"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// windows draws what package bar decides. The pages answer through /ui/... in pages.go.
type windows struct {
	bar, list, dot, tip *application.WebviewWindow
	ripple              *application.WebviewWindow // nil where windows can't be transparent
	run                 func(id, command string)

	barHand, listHand, dotHand atomic.Bool // the pointer is on something to click

	// what is on the screen; only used on the goroutine of loop
	barUp, dotUp, tipUp bool
	rippleEnd           *time.Timer
}

func call(w *application.WebviewWindow, f string, args ...any) {
	js := f + "("
	for i, a := range args {
		b, err := json.Marshal(a) // escapes <, > and line separators, so it is safe as a script
		if err != nil {
			log.Println(f, err)
			return
		}
		if i > 0 {
			js += ","
		}
		js += string(b)
	}
	w.ExecJS(js + ")")
}

func place(w *application.WebviewWindow, r bar.Rect) {
	w.SetSize(r.W, r.H)
	w.SetPosition(r.X, r.Y)
	w.Show()
	raise(w)
}

// ShowBar and ShowDot hold up the loop while one turns into the other, for less than a second.
func (w *windows) ShowBar(r bar.Rect) {
	turn := w.dotUp && rolls
	call(w.bar, "rolled", turn)
	if turn {
		time.Sleep(60 * time.Millisecond) // for its page to draw
	}
	place(w.bar, r)
	if turn {
		call(w.dot, "small", true)
		call(w.bar, "roll", true)
		time.Sleep(230 * time.Millisecond)
	}
	w.hideDot()
	w.barUp = true
}

func (w *windows) ShowDot(r, full bar.Rect) {
	turn := w.barUp && rolls
	call(w.dot, "small", turn)
	if turn {
		call(w.bar, "roll", false)
		time.Sleep(470 * time.Millisecond)
		place(w.dot, r)
		time.Sleep(60 * time.Millisecond) // for its page to draw
		w.hideBar()
		call(w.dot, "small", false)
	} else {
		w.hideBar()
		place(w.dot, r)
	}
	w.dotUp = true
	// So that the topics are where they belong when it opens.
	w.bar.SetSize(full.W, full.H)
	w.bar.SetPosition(full.X, full.Y)
}

func (w *windows) HideBar() { w.hideBar(); w.hideDot() }

func (w *windows) hideBar() {
	call(w.bar, "pointer", -1, -1)
	w.bar.Hide()
	w.barUp = false
}

func (w *windows) hideDot() {
	call(w.dot, "pointer", -1, -1)
	w.dot.Hide()
	w.dotUp = false
	w.stopRipple()
}

func (w *windows) Glow() { call(w.bar, "glow") }

// Ripple uses a window of its own, below the dot, because nothing can be drawn outside of a window.
func (w *windows) Ripple(level string, r bar.Rect) {
	if w.ripple == nil {
		call(w.dot, "glow", level)
		return
	}
	w.stopRipple()
	place(w.ripple, r)
	call(w.ripple, "ripple", level)
	w.rippleEnd = time.AfterFunc(2*time.Second, func() { w.ripple.Hide() })
}

func (w *windows) stopRipple() {
	if w.rippleEnd != nil && w.rippleEnd.Stop() {
		w.ripple.Hide()
	}
}

func (w *windows) DrawBar(f bar.Frame) {
	call(w.bar, "render", f)
	call(w.dot, "render", f)
}

func (w *windows) DrawTip(t bar.Tip) { call(w.tip, "render", t) }
func (w *windows) HideTip()          { w.tip.Hide(); w.tipUp = false }
func (w *windows) PlaceTip(r bar.Rect) {
	if !w.tipUp {
		call(w.tip, "appear")
	}
	w.tipUp = true
	place(w.tip, r)
}

func (w *windows) HideList()          { w.PointList(-1, -1); w.list.Hide() }
func (w *windows) MarkOpen(id string) { call(w.bar, "markOpen", id) }
func (w *windows) MarkRows(id, rows string, isNew bool) {
	call(w.bar, "markRows", id, rows, isNew)
}
func (w *windows) PointBar(x, y int) {
	at := w.bar
	if w.dotUp {
		at = w.dot
	}
	call(at, "pointer", x, y)
	w.keepHand(x)
}
func (w *windows) PointList(x, y int) { call(w.list, "pointer", x, y); w.keepHand(x) }

// keepHand sets the hand again as the pointer moves, because the app in front may have set its own cursor.
func (w *windows) keepHand(x int) {
	if x >= 0 && w.hand() {
		cursor(true)
	}
}

func (w *windows) hand() bool { return w.barHand.Load() || w.listHand.Load() || w.dotHand.Load() }

func (w *windows) ShowList(r bar.Rect, rows []bar.Row, opened bool) {
	call(w.list, "render", rows, opened)
	place(w.list, r)
}

func (w *windows) Run(id, command string) { w.run(id, command) }

func (w *windows) OpenLink(link string) {
	go func() {
		if err := openURL(link); err != nil {
			log.Println("open link:", err)
		}
	}()
}

// panel describes a window with nothing of the system's own: no title bar, buttons, border, shadow or round corners.
func panel(name, page string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name: name, Title: "Chyron", URL: page, Width: 460, Height: 60, MinWidth: 1, MinHeight: 1,
		Frameless: true, DisableResize: true, AlwaysOnTop: true,
		Hidden: true, ShowInactive: true, DefaultContextMenuDisabled: true,
		BackgroundColour: application.NewRGB(0x17, 0x18, 0x1f),
		Mac: application.MacWindow{
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true, FloatingPanel: true, BecomesKeyOnlyIfNeeded: true},
			// Above ordinary windows, but below the Dock and the menu bar, so they can still slide out at the edge.
			WindowLevel:   application.MacWindowLevelFloating,
			DisableShadow: true,
			CornerType:    application.MacWindowCornerTypeSquare,
		},
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true, HiddenOnTaskbar: true, DisableIcon: true, DisableMenu: true,
			// This replaces the flags Wails would use, to add the one against taking the focus:
			// WS_EX_TOPMOST, WS_EX_TOOLWINDOW, WS_EX_CONTROLPARENT and WS_EX_NOACTIVATE.
			ExStyle: 0x8 | 0x80 | 0x10000 | 0x8000000,
		},
	}
}
