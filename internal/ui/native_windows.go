package ui

import (
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	getCursorPos        = user32.NewProc("GetCursorPos")
	getForegroundWindow = user32.NewProc("GetForegroundWindow")
	getWindowRect       = user32.NewProc("GetWindowRect")
	getClassName        = user32.NewProc("GetClassNameW")
)

func pointer() (int, int) {
	var p struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	d := application.Get().Screen.PhysicalToDipPoint(application.Point{X: int(p.X), Y: int(p.Y)})
	return d.X, d.Y
}

func prepare(*application.WebviewWindow, bool) {}

// covered says whether the window in front fills the whole screen the bar is on, as games and videos do.
func covered(screen bar.Rect) bool {
	w, _, _ := getForegroundWindow.Call()
	if w == 0 {
		return false
	}
	var name [64]uint16
	getClassName.Call(w, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	if class := syscall.UTF16ToString(name[:]); class == "Progman" || class == "WorkerW" { // the desktop itself
		return false
	}
	var r struct{ Left, Top, Right, Bottom int32 }
	if ok, _, _ := getWindowRect.Call(w, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	d := application.Get().Screen.PhysicalToDipRect(application.Rect{X: int(r.Left), Y: int(r.Top),
		Width: int(r.Right - r.Left), Height: int(r.Bottom - r.Top)})
	const slack = 1 // from rounding
	return d.X <= screen.X+slack && d.Y <= screen.Y+slack &&
		d.X+d.Width >= screen.X+screen.W-slack && d.Y+d.Height >= screen.Y+screen.H-slack
}

func openURL(link string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Run()
}
