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

// drag follows the pointer from when the page says that the dot was pressed until the button is up.
func (a *app) drag() {
	if !a.dragging.CompareAndSwap(false, true) {
		return
	}
	defer a.dragging.Store(false)
	h := uintptr(a.win.dot.NativeWindow())
	if h == 0 {
		return
	}
	a.dotPressed()
	const swapped, left, right = 23, 1, 2
	button := uintptr(left)
	if s, _, _ := getSystemMetrics.Call(swapped); s != 0 {
		button = right
	}
	type point struct{ X, Y int32 }
	at := func() (p point) { getCursorPos.Call(uintptr(unsafe.Pointer(&p))); return p }
	var r struct{ Left, Top, Right, Bottom int32 }
	getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	from, moved := at(), false
	for {
		if down, _, _ := getAsyncKeyState.Call(button); down&0x8000 == 0 {
			break
		}
		p := at()
		x, y := p.X-from.X, p.Y-from.Y
		if moved = moved || x*x+y*y >= 25; moved {
			const noSize, noOrder, noActivate = 1, 4, 0x10
			setWindowPos.Call(h, 0, uintptr(r.Left+x), uintptr(r.Top+y), 0, 0, noSize|noOrder|noActivate)
		}
		time.Sleep(8 * time.Millisecond)
	}
	if !moved {
		a.dotClicked()
		return
	}
	getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	d := application.Get().Screen.PhysicalToDipPoint(application.Point{X: int(r.Left+r.Right) / 2, Y: int(r.Top+r.Bottom) / 2})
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
