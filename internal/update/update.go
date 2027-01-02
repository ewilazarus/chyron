// Package update replaces the installed app with the latest release, by running that release's own installer.
package update

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"
	"time"
)

const (
	latestURL  = "https://github.com/ewilazarus/chyron/releases/latest"
	scriptsURL = "https://raw.githubusercontent.com/ewilazarus/chyron"
)

// Run updates to the latest release. The version is the running one, without the v, or empty for a build that isn't a release.
func Run(version string, out, errOut io.Writer) error {
	u := updater{latestURL, scriptsURL, func(script []byte, tag string) error { return install(script, tag, false, out, errOut) }}
	return u.run(version, out)
}

// FromApp is Run for the app itself, which the installer stops and starts again. What the installer says goes to a
// file, because nobody would be left to read a pipe.
func FromApp(version, logPath string) error {
	f, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer f.Close()
	u := updater{latestURL, scriptsURL, func(script []byte, tag string) error { return install(script, tag, true, f, f) }}
	if err = u.run(version, f); err != nil {
		if said, _ := os.ReadFile(logPath); len(bytes.TrimSpace(said)) > 0 {
			lines := strings.Split(strings.TrimSpace(string(said)), "\n")
			err = fmt.Errorf("%w (%s)", err, strings.TrimSpace(lines[len(lines)-1]))
		}
	}
	return err
}

// Check finds the latest release, without the v, and says whether it is newer than the given version.
func Check(version string) (latest string, newer bool, err error) {
	return updater{latest: latestURL}.check(version)
}

// Latest is the tag of the latest release, for the address that GitHub has for it.
func Latest(releases string) (tag string, err error) { return updater{latest: releases}.latestTag() }

func (u updater) check(version string) (string, bool, error) {
	tag, err := u.latestTag()
	if err != nil {
		return "", false, fmt.Errorf("can't find the latest release: %w", err)
	}
	return strings.TrimPrefix(tag, "v"), version == "" || Older("v"+version, tag), nil
}

type updater struct {
	latest, scripts string
	install         func(script []byte, tag string) error
}

func (u updater) run(version string, out io.Writer) error {
	latest, newer, err := u.check(version)
	if err != nil {
		return err
	}
	tag := "v" + latest
	if !newer {
		fmt.Fprintf(out, "Chyron %s is up to date.\n", version)
		return nil
	}
	name := "install.sh"
	if runtime.GOOS == "windows" {
		name = "install.ps1"
	}
	script, err := Get(u.scripts + "/" + tag + "/" + name)
	if err != nil {
		return fmt.Errorf("can't get the installer: %w", err)
	}
	if version == "" {
		version = "a build from source"
	}
	fmt.Fprintf(out, "Updating from %s to %s.\n", version, latest)
	if err := u.install(script, tag); err != nil {
		return fmt.Errorf("the update failed: %w", err)
	}
	return nil
}

// latestTag reads where GitHub's page for the latest release leads. Unlike its API, that has no low limit on requests.
func (u updater) latestTag() (string, error) {
	c := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// GitHub can repeat an old answer for minutes after a release, but not to an address it has not seen.
	w, err := c.Head(fmt.Sprintf("%s?t=%d", u.latest, time.Now().UnixNano()))
	if err != nil {
		return "", err
	}
	w.Body.Close()
	to, err := w.Location()
	if err != nil {
		return "", fmt.Errorf("GitHub answered %s", w.Status)
	}
	tag := path.Base(to.Path)
	if _, _, ok := parse(tag); !ok {
		return "", fmt.Errorf("GitHub answered with %s", to)
	}
	return tag, nil
}

// Get downloads a small file.
func Get(url string) ([]byte, error) {
	w, err := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if err != nil {
		return nil, err
	}
	defer w.Body.Close()
	if w.StatusCode != http.StatusOK {
		return nil, errors.New(w.Status)
	}
	return io.ReadAll(w.Body)
}

// Older compares tags such as v1.2.3. A pre-release such as v1.2.3-rc1 is older than v1.2.3.
func Older(a, b string) bool {
	x, xPre, _ := parse(a)
	y, yPre, _ := parse(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return xPre && !yPre
}

func parse(tag string) (numbers [3]int, pre, ok bool) {
	core, _, pre := strings.Cut(tag, "-")
	n, err := fmt.Sscanf(core, "v%d.%d.%d", &numbers[0], &numbers[1], &numbers[2])
	return numbers, pre, err == nil && n == 3
}

// install runs the installer. With app set, that may stop this program too.
func install(script []byte, tag string, app bool, out, errOut io.Writer) error {
	c := exec.Command("/bin/sh")
	if runtime.GOOS == "windows" {
		c = exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "[Console]::In.ReadToEnd() | Invoke-Expression")
	}
	for _, v := range os.Environ() {
		// PowerShell 7 sets this for its own modules, which Windows PowerShell can't load. Without it, it uses its own.
		// An app that chyron update started still has CHYRON_UPDATER from then.
		if name, _, _ := strings.Cut(v, "="); !strings.EqualFold(name, "PSModulePath") && name != "CHYRON_UPDATER" {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "CHYRON_VERSION="+tag)
	if app {
		detach(c)
	} else { // the installer stops what runs, but must not stop the command that waits for it
		c.Env = append(c.Env, fmt.Sprintf("CHYRON_UPDATER=%d", os.Getpid()))
	}
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(string(script)), out, errOut
	return c.Run()
}
