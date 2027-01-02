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
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	getWindowRect       = user32.NewProc("GetWindowRect")
	getClassName        = user32.NewProc("GetClassNameW")
	getWindowLong       = user32.NewProc("GetWindowLongW")
	setWindowLong       = user32.NewProc("SetWindowLongW")
	isZoomed            = user32.NewProc("IsZoomed")
	setWindowPos        = user32.NewProc("SetWindowPos")
	systemParameters    = user32.NewProc("SystemParametersInfoW")
	setWindowAttribute  = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

// front is the window that has the keyboard.
func front() uintptr {
	w, _, _ := getForegroundWindow.Call()
	return w
}

// giveBack returns the keyboard to the window that had it, if the bar or a list took it.
func (w *windows) giveBack(to uintptr) {
	now := front()
	if to == 0 || now == 0 || now == to {
		return
	}
	all := []*application.WebviewWindow{w.bar, w.list.WebviewWindow, w.sub.WebviewWindow, w.dot, w.tip}
	for _, c := range w.allCards() {
		all = append(all, c.WebviewWindow)
	}
	for _, mine := range all {
		if now == uintptr(mine.NativeWindow()) {
			setForegroundWindow.Call(to)
		}
	}
}

// calm is true if the user turned off the animation effects of Windows.
func calm() bool {
	const getClientAreaAnimation = 0x1042
	on := int32(1)
	systemParameters.Call(getClientAreaAnimation, 0, uintptr(unsafe.Pointer(&on)), 0)
	return on == 0
}

func pointer() (int, int) {
	var p struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	d := application.Get().Screen.PhysicalToDipPoint(application.Point{X: int(p.X), Y: int(p.Y)})
	return d.X, d.Y
}

// raise puts the window back above all others. Wails shows a window that must not take the focus at the very bottom,
// where it also stops being always on top.
func raise(w *application.WebviewWindow) {
	const topmost, noSize, noMove, noActivate = ^uintptr(0), 1, 2, 0x10
	application.InvokeSync(func() {
		if h := w.NativeWindow(); h != nil {
			setWindowPos.Call(uintptr(h), topmost, 0, 0, 0, 0, noSize|noMove|noActivate)
		}
	})
}

// transparent is for systems where windows can be transparent.
func transparent(*application.WebviewWindow) {}

// cursor is for systems where the pages can't change the cursor themselves.
func cursor(int) {}

// roundCorners makes the corners of a window square while another one is right beside it.
func roundCorners(w *application.WebviewWindow, round bool) {
	shape := uint32(1)
	if round {
		shape = 2
	}
	application.InvokeSync(func() {
		if h := uintptr(w.NativeWindow()); h != 0 {
			setWindowAttribute.Call(h, 33, uintptr(unsafe.Pointer(&shape)), 4)
		}
	})
}

// frame gives what the system draws of a window its theme.
func frame(w *application.WebviewWindow, _ string, dark bool) {
	application.InvokeAsync(func() {
		if h := w.NativeWindow(); h != nil {
			const darkMode = 20
			on := uint32(0)
			if dark {
				on = 1
			}
			setWindowAttribute.Call(uintptr(h), darkMode, uintptr(unsafe.Pointer(&on)), 4)
		}
	})
}

// radii says how round the bar and a list are. Windows allows only this.
func radii(int) (bar, list int) { return 8, 8 }

// prepare makes a window a plain pop-up with round corners, or square ones for a radius of 0. They stay square before Windows 11. Windows forces a minimum height of 39 pixels on the kind Wails makes.
func prepare(w *application.WebviewWindow, _ bool, radius int) {
	const index, overlapped, popup = ^uintptr(15), 0xCF0000, 0x80000000 // GWL_STYLE is -16
	const noSize, noMove, noOrder, noActivate, frameChanged = 1, 2, 4, 0x10, 0x20
	application.InvokeSync(func() {
		h := uintptr(w.NativeWindow())
		if h == 0 {
			return
		}
		style, _, _ := getWindowLong.Call(h, index)
		setWindowLong.Call(h, index, style&^overlapped|popup)
		setWindowPos.Call(h, 0, 0, 0, 0, 0, noSize|noMove|noOrder|noActivate|frameChanged)
		const corners, borderColour = 33, 34
		round, none := uint32(2), uint32(0xFFFFFFFE)
		if radius == 0 {
			round = 1 // square
		}
		setWindowAttribute.Call(h, corners, uintptr(unsafe.Pointer(&round)), 4)
		setWindowAttribute.Call(h, borderColour, uintptr(unsafe.Pointer(&none)), 4) // the page draws its own
	})
}

// shell runs a command as if typed after "cmd /c", without showing a console.
func shell(command string) *exec.Cmd {
	c := exec.Command("cmd.exe")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000, CmdLine: `cmd.exe /d /s /c "` + command + `"`}
	return c
}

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
	// A maximised window also fills the screen where there is no taskbar. It still has its title bar.
	const style, caption = ^uintptr(15), 0xC00000 // GWL_STYLE is -16
	if zoomed, _, _ := isZoomed.Call(w); zoomed != 0 {
		if s, _, _ := getWindowLong.Call(w, style); s&caption == caption {
			return false
		}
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
