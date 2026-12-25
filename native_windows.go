package main

import (
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var getCursorPos = syscall.NewLazyDLL("user32.dll").NewProc("GetCursorPos")

func pointer() (int, int) {
	var p struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	d := application.Get().Screen.PhysicalToDipPoint(application.Point{X: int(p.X), Y: int(p.Y)})
	return d.X, d.Y
}

func allowFirstClick() {}

func openURL(link string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Run()
}
