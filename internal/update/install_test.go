//go:build darwin

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The app runs the installer when it updates itself, and pkill spares the programs that started it unless told otherwise.
func TestTheInstallerStopsTheAppThatRunsIt(t *testing.T) {
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	stop := regexp.MustCompile(`(?m)^\s*pkill .*$`).FindString(string(script))
	dir := t.TempDir()
	only := strings.Replace(stop, `'/Chyron`, `'`+regexp.QuoteMeta(dir)+`/Chyron`, 1) // not the one the developer uses
	if only == stop {
		t.Fatalf("can't tell what %q stops", stop)
	}
	app := filepath.Join(dir, "Chyron.app/Contents/MacOS/chyron")
	os.MkdirAll(filepath.Dir(app), 0o700)
	os.WriteFile(filepath.Join(dir, "install"), []byte(only+"\n"), 0o600)
	os.WriteFile(app, []byte("/bin/sh '"+dir+"/install'\nsleep 1\necho still there\n"), 0o600)
	began := time.Now()
	if out, err := exec.Command("/bin/sh", app).CombinedOutput(); err == nil || strings.Contains(string(out), "still there") {
		t.Errorf("it was not stopped in %v: %s", time.Since(began), out)
	}
}
