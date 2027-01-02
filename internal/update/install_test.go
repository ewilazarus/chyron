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

// A bar with flags, or started as a command, has to go too: it would keep the port, and the new one would leave again.
func TestWhatTheInstallerStops(t *testing.T) {
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	stops := func(line string) bool {
		for _, m := range regexp.MustCompile(`(?m)^\s*pkill -a -f '(.*)'`).FindAllStringSubmatch(string(script), -1) {
			if regexp.MustCompile(m[1]).MatchString(line) {
				return true
			}
		}
		return false
	}
	const app = "/Applications/Chyron.app/Contents/MacOS/chyron"
	for line, want := range map[string]bool{
		app:                        true,
		app + " --plugin /a/chart": true,
		"chyron":                   true,
		"chyron --plugin chart":    true,
		"/Users/me/.local/bin/chyron --height 40": true,
		app + " update":                          false,
		"chyron update":                          false,
		"chyron set a --text chyron":             false,
		"vim /Users/me/chyron":                   false,
		"git -C /Users/me/chyron --no-pager log": false,
	} {
		if stops(line) != want {
			t.Errorf("%q: stopped is %v", line, !want)
		}
	}
}
