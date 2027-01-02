package ui

/*
#cgo LDFLAGS: -framework QuartzCore
void dotPrepare(void *dot, void *bar, void *tip, void *ripple, void *card, void *list, void *sub);
void clearWindow(void *window);
void setFrame(void *window, double x, double y, double w, double h);
void crop(void *window, double x, double y, double w, double h, double roomX, double roomY, double roomW, double roomH);
void dotGlide(void *window, double x, double y, double seconds);
*/
import "C"

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// rolls says whether the windows can be transparent, which the bar needs to unroll from the dot.
const rolls = true

var dragged *app // whose dot it is

// AppKit's thread must not wait for the loop, which may be waiting for AppKit.

//export dotPressed
func dotPressed() { go dragged.dotPressed() }

//export dotClicked
func dotClicked() { go dragged.dotClicked() }

//export dotDropped
func dotDropped(x, y C.double) { go dragged.dotDropped(int(x), int(y)) }

//export dotDragged
func dotDragged() { go dragged.dotDragged() }

//export barPressed
func barPressed() { go dragged.barPressed() }

// barSorts says whether the pointer is on an item that can be dragged along the bar.
//
//export barSorts
func barSorts() C.int {
	if dragged.sorts.Load() {
		return 1
	}
	return 0
}

//export barSorting
func barSorting() { go dragged.barSorting() }

//export barDropped
func barDropped(x, y C.double) { go dragged.barDropped(int(x), int(y)) }

func (a *app) prepareDot() {
	dragged = a
	C.dotPrepare(a.win.dot.NativeWindow(), a.win.bar.NativeWindow(), a.win.tip.NativeWindow(), a.win.ripple.NativeWindow(), a.win.card.NativeWindow(),
		a.win.list.NativeWindow(), a.win.sub.NativeWindow())
}

// transparent makes a window transparent, as prepareDot does for those that are there at the start.
func transparent(w *application.WebviewWindow) {
	if p := w.NativeWindow(); p != nil {
		C.clearWindow(p)
	}
}

// drag is for systems where the page has to say that the dot or the bar was pressed.
func (a *app) drag(bool) {}

// glide moves a window, and returns when it is there.
func glide(w *application.WebviewWindow, to bar.Rect, seconds float64) {
	C.dotGlide(w.NativeWindow(), C.double(to.X), C.double(to.Y), C.double(seconds))
	time.Sleep(time.Duration(seconds * float64(time.Second)))
}

func setFrame(w *application.WebviewWindow, r bar.Rect) {
	if p := w.NativeWindow(); p != nil {
		C.setFrame(p, C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H))
	}
}

func crop(w *application.WebviewWindow, r, room bar.Rect) {
	if p := w.NativeWindow(); p != nil {
		C.crop(p, C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H), C.double(room.X), C.double(room.Y), C.double(room.W), C.double(room.H))
	}
}
