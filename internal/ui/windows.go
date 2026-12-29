package ui

import (
	"encoding/json"
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// windows draws what package bar decides. The pages answer through /ui/... in pages.go.
type windows struct {
	bar, list *application.WebviewWindow
	run       func(id, command string)

	barHand, listHand atomic.Bool // the pointer is on something to click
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

func (w *windows) ShowBar(r bar.Rect)  { place(w.bar, r) }
func (w *windows) HideBar()            { w.bar.Hide() }
func (w *windows) DrawBar(f bar.Frame) { call(w.bar, "render", f) }
func (w *windows) HideList()           { w.PointList(-1, -1); w.list.Hide() }
func (w *windows) MarkOpen(id string)  { call(w.bar, "markOpen", id) }
func (w *windows) MarkRows(id, rows string, isNew bool) {
	call(w.bar, "markRows", id, rows, isNew)
}
func (w *windows) PointBar(x, y int)  { call(w.bar, "pointer", x, y); w.keepHand(x) }
func (w *windows) PointList(x, y int) { call(w.list, "pointer", x, y); w.keepHand(x) }

// keepHand sets the hand again as the pointer moves, because the app in front may have set its own cursor.
func (w *windows) keepHand(x int) {
	if x >= 0 && (w.barHand.Load() || w.listHand.Load()) {
		cursor(true)
	}
}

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
