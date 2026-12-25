package ui

import (
	"runtime"
	"testing"
)

func TestPretty(t *testing.T) {
	want := map[string]string{"Ctrl+OptionOrAlt+Shift+t": "Ctrl+Alt+Shift+T", "Super+f5": "Win+F5"}
	if runtime.GOOS == "darwin" {
		want = map[string]string{"Ctrl+OptionOrAlt+Shift+t": "⌃⌥⇧T", "Cmd+f5": "⌘F5"}
	}
	for in, out := range want {
		if got := pretty(in); got != out {
			t.Errorf("pretty(%q) = %q, want %q", in, got, out)
		}
	}
}

// Someone may write anything into the settings file.
func TestPrettyTakesAnyShortcut(t *testing.T) {
	for _, in := range []string{"", "+", "Ctrl+", "Ctrl++", "Ctrl+é"} {
		pretty(in)
	}
	if got := pretty("é"); got != "É" {
		t.Errorf("got %q", got)
	}
}
