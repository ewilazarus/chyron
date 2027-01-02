package ui

import (
	"math"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// rolls says whether the windows can be transparent, which the bar needs to unroll from the dot. Here that would take
// a flag that panel leaves out.
const rolls = false

var (
	getAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
)

func (a *app) prepareDot() {}

// drag follows the pointer from when the page says that the dot or the bar was pressed until the button is up.
func (a *app) drag(isBar bool) {
	if !a.dragging.CompareAndSwap(false, true) {
		return
	}
	defer a.dragging.Store(false)
	w := a.win.dot
	if isBar {
		w = a.win.bar
	}
	h := uintptr(w.NativeWindow())
	if h == 0 {
		return
	}
	if !isBar {
		a.dotPressed()
	}
	const swapped, left, right = 23, 1, 2
	button := uintptr(left)
	if s, _, _ := getSystemMetrics.Call(swapped); s != 0 {
		button = right
	}
	type point struct{ X, Y int32 }
	at := func() (p point) { getCursorPos.Call(uintptr(unsafe.Pointer(&p))); return p }
	dip := func(x, y int32) application.Point {
		return application.Get().Screen.PhysicalToDipPoint(application.Point{X: int(x), Y: int(y)})
	}
	var r struct{ Left, Top, Right, Bottom int32 }
	getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	from, moved, sorts := at(), false, isBar && a.sorts.Load()
	for {
		if down, _, _ := getAsyncKeyState.Call(button); down&0x8000 == 0 {
			break
		}
		p := at()
		x, y := p.X-from.X, p.Y-from.Y
		if !moved && sorts && x*x+y*y >= 25 && x*x > y*y {
			a.barSorting() // the page does the rest
			return
		}
		if !moved && x*x+y*y >= 25 {
			moved = true
			if isBar {
				a.barPressed()
			} else {
				a.dotDragged()
			}
		}
		if moved {
			if isBar { // it only goes up and down
				x = 0
			}
			const noSize, noOrder, noActivate = 1, 4, 0x10
			setWindowPos.Call(h, 0, uintptr(r.Left+x), uintptr(r.Top+y), 0, 0, noSize|noOrder|noActivate)
		}
		time.Sleep(8 * time.Millisecond)
	}
	if isBar {
		if moved {
			p := at()
			d := dip(p.X, p.Y)
			a.barDropped(d.X, d.Y)
		}
		return // the page takes care of a click
	}
	if !moved {
		a.dotClicked()
		return
	}
	getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	d := dip((r.Left+r.Right)/2, (r.Top+r.Bottom)/2)
	a.dotDropped(d.X, d.Y)
}

// glide moves a window, and returns when it is there.
func glide(w *application.WebviewWindow, to bar.Rect, seconds float64) {
	x, y := w.Position()
	const steps = 16
	for i := 1; i <= steps; i++ {
		k := 1 - math.Pow(1-float64(i)/steps, 3)
		w.SetPosition(x+int(math.Round(float64(to.X-x)*k)), y+int(math.Round(float64(to.Y-y)*k)))
		time.Sleep(time.Duration(seconds / steps * float64(time.Second)))
	}
}

func setFrame(w *application.WebviewWindow, r bar.Rect) {
	w.SetSize(r.W, r.H)
	w.SetPosition(r.X, r.Y)
}

func crop(w *application.WebviewWindow, r, _ bar.Rect) { setFrame(w, r) }
