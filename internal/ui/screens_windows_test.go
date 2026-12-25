package ui

import (
	"testing"
	"unsafe"
)

func TestDisplaySizes(t *testing.T) {
	for want, got := range map[uintptr]uintptr{72: unsafe.Sizeof(displayPath{}), 84: unsafe.Sizeof(sourceName{}), 420: unsafe.Sizeof(targetName{})} {
		if got != want {
			t.Errorf("size %d, want %d", got, want)
		}
	}
}

// This needs somebody signed in at the screen.
func TestMonitorNames(t *testing.T) {
	names := monitorNames()
	if len(names) == 0 {
		t.Skip("Windows names no monitors here")
	}
	for device, name := range names {
		t.Logf("%s is %q", device, name)
	}
}
