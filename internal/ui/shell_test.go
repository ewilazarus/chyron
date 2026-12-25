package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("written for a Unix shell")
	}
	file := filepath.Join(t.TempDir(), "out")
	if err := runShell("my/topic", "echo \"$CHYRON_TOPIC it's\" | tr a-z A-Z > '"+file+"'"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "MY/TOPIC IT'S\n" {
		t.Errorf("got %q", b)
	}
	if err := runShell("x", "echo first; echo no such job >&2; exit 3"); err == nil || err.Error() != "no such job" {
		t.Errorf("failure with output: %v", err)
	}
	if err := runShell("x", "exit 3"); err == nil || !strings.Contains(err.Error(), "3") {
		t.Errorf("failure without output: %v", err)
	}
	begin := time.Now()
	if err := runShell("x", "sleep 30 & echo started"); err != nil || time.Since(begin) > 10*time.Second {
		t.Errorf("leaving something running: %v after %v", err, time.Since(begin))
	}
}
