package main

import (
	"os"
	"syscall"
)

// attachConsole lets the commands print. A Windows program with windows starts without a console, even in a terminal.
func attachConsole() {
	if h, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE); err == nil && h != 0 && h != syscall.InvalidHandle {
		return // redirected to a file or a pipe
	}
	const parent = ^uintptr(0)
	if ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole").Call(parent); ok == 0 {
		return
	}
	if out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = out, out
	}
}

// allowFocus lets the running app come to the front, which Windows allows only to the program the user just started.
func allowFocus() {
	const any = ^uintptr(0)
	syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(any)
}
