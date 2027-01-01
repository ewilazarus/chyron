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
	bar, dot, tip, card *application.WebviewWindow
	list, sub           listWindow                 // sub is beside the list behind "+N"
	ripple              *application.WebviewWindow // nil where windows can't be transparent
	run                 func(id, command string)

	barHand, dotHand, tipHand, cardHand atomic.Bool // the pointer is on something to click

	// what is on the screen; only used on the goroutine of loop
	barUp, dotUp, tipUp bool
	rippleEnd           *time.Timer
	barEnd              *time.Timer // hides the bar once the strip is there
	rolledUp            time.Time
	tipEnd              *time.Timer // hides or crops the strip once that can't be seen
	tipWide             int
	cardEnd             *time.Timer // hides the card once it has faded
	cardAt              slider
	cardUp, cardSame    bool // it has only moved, and not changed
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
	setFrame(w, r)
	w.Show()
	raise(w)
}

// ShowBar and ShowDot hold up the loop while one turns into the other, for less than a second.
// strip is how wide the strip is that the bar grows out of, or 0 if there is only the dot.
func (w *windows) ShowBar(r bar.Rect, strip int) {
	turn := w.dotUp && rolls && !calm()
	if w.barEnd != nil {
		w.barEnd.Stop()
	}
	call(w.bar, "rolled", turn, strip)
	if turn {
		time.Sleep(60 * time.Millisecond) // for its page to draw
	}
	place(w.bar, r)
	if turn {
		call(w.dot, "small", true)
		call(w.bar, "roll", true, strip)
		time.Sleep(230 * time.Millisecond)
		if w.tipUp { // it has no TV, so it has to go while the dot is still there
			w.HideTip(false)
			time.Sleep(90 * time.Millisecond)
		}
	}
	w.hideDot()
	w.barUp = true
}

func (w *windows) ShowDot(r, full bar.Rect) {
	turn := w.barUp && rolls && !calm()
	call(w.dot, "small", turn, true)
	if turn {
		call(w.bar, "roll", false)
		time.Sleep(470 * time.Millisecond)
		place(w.dot, r)
		time.Sleep(60 * time.Millisecond) // for its page to draw
		call(w.bar, "pointer", -1, -1)
		w.barUp, w.rolledUp = false, time.Now()
		w.barEnd = time.AfterFunc(250*time.Millisecond, func() { w.bar.Hide() }) // what is left of it looks like the strip
		call(w.dot, "small", false)
	} else {
		w.hideBar()
		place(w.dot, r)
	}
	w.dotUp = true
	// So that the topics are where they belong when it opens.
	setFrame(w.bar, full)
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

func (w *windows) Undo(left time.Duration, held bool) {
	call(w.bar, "undoSeen", undoLeft(left), held)
	call(w.dot, "undoSeen", undoLeft(left), held)
}

// undoLeft is in milliseconds, for the pages. Less than zero is the end, and must not be rounded to zero.
func undoLeft(left time.Duration) int64 {
	if left < 0 {
		return -1
	}
	return left.Milliseconds()
}

func (w *windows) DrawTip(t bar.Tip) { call(w.tip, "render", t) }

// HideTip lets the page go blank first, or the window would come back with what it showed the last time.
func (w *windows) HideTip(slowly bool) {
	wait := 60 * time.Millisecond
	if slowly && rolls {
		wait += 240 * time.Millisecond
	}
	if w.tipEnd != nil {
		w.tipEnd.Stop()
	}
	call(w.tip, "leave", slowly)
	w.tipUp = false
	w.tipEnd = time.AfterFunc(wait, func() { w.tip.Hide() })
}

// PlaceTip shows the strip. Where windows can be transparent, the page has all the room there is and draws how the strip
// grows and shrinks, and the window only shows the part with the strip: resizing a page makes what is in it jump.
func (w *windows) PlaceTip(r, room bar.Rect) {
	if w.tipEnd != nil {
		w.tipEnd.Stop()
	}
	if w.tipUp && rolls && r.W < w.tipWide && !calm() { // once it has shrunk
		w.tipEnd = time.AfterFunc(320*time.Millisecond, func() { crop(w.tip, r, room) })
	} else {
		crop(w.tip, r, room)
	}
	if !w.tipUp {
		call(w.tip, "appear", time.Since(w.rolledUp) > time.Second/2) // it doesn't grow if the bar has just turned into it
		w.tip.Show()
		raise(w.tip)
	}
	w.tipUp, w.tipWide = true, r.W
}

func (w *windows) HideList()          { w.list.hide() }
func (w *windows) HideSub()           { w.sub.hide(); call(w.list.WebviewWindow, "markOpen", "") }
func (w *windows) MarkOpen(id string) { call(w.bar, "markOpen", id); call(w.tip, "markOpen", id) }
func (w *windows) MarkRows(id, rows string, isNew bool) {
	call(w.bar, "markRows", id, rows, isNew)
	call(w.tip, "markRows", id, rows, isNew)
}
func (w *windows) PointBar(x, y int) {
	at := w.bar
	if w.dotUp {
		at = w.dot
	}
	call(at, "pointer", x, y)
	w.keepHand(x)
}
func (w *windows) PointTip(x, y int) {
	call(w.tip, "point", x, y)
	w.keepHand(x)
}
func (w *windows) PointList(x, y int) { call(w.list.WebviewWindow, "point", x, y); w.keepHand(x) }
func (w *windows) PointSub(x, y int)  { call(w.sub.WebviewWindow, "point", x, y); w.keepHand(x) }
func (w *windows) PointCard(x, y int) { call(w.card, "pointer", x, y); w.keepHand(x) }

// keepHand sets the hand again as the pointer moves, because the app in front may have set its own cursor.
func (w *windows) keepHand(x int) {
	if x >= 0 && w.hand() {
		cursor(true)
	}
}

func (w *windows) hand() bool {
	return w.barHand.Load() || w.list.hand.Load() || w.sub.hand.Load() || w.dotHand.Load() || w.tipHand.Load() || w.cardHand.Load()
}

func (w *windows) ShowList(r bar.Rect, rows []bar.Row, opened bool) {
	w.list.show(r, rows, opened)
}
func (w *windows) ShowSub(r bar.Rect, rows []bar.Row, opened bool) {
	w.sub.show(r, rows, opened)
	call(w.list.WebviewWindow, "markOpen", rows[0].ID)
}

func (w *windows) MarkCard(page string, s bar.Spot) {
	for name, at := range map[string]*application.WebviewWindow{"bar": w.bar, "tip": w.tip, "list": w.list.WebviewWindow, "sub": w.sub.WebviewWindow} {
		if name == page {
			call(at, "markCard", s)
		} else {
			call(at, "markCard", nil)
		}
	}
}

func (w *windows) DrawCard(c bar.Card) { w.cardSame = false; call(w.card, "render", c) }

func (w *windows) PlaceCard(r bar.Rect, arrow bar.Arrow) {
	if w.cardEnd != nil {
		w.cardEnd.Stop()
	}
	w.cardAt.move(r, w.cardUp && w.cardSame && !calm(), func(r bar.Rect) { setFrame(w.card, r) })
	if !w.cardUp {
		w.card.Show()
		raise(w.card)
	}
	w.cardUp, w.cardSame = true, true
	call(w.card, "appear", arrow.Side, arrow.At)
}

func (w *windows) HideCard() {
	if w.cardEnd != nil {
		w.cardEnd.Stop()
	}
	w.cardUp = false
	call(w.card, "leave")
	w.cardEnd = time.AfterFunc(140*time.Millisecond, func() { w.card.Hide() })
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
