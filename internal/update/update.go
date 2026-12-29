// Package update replaces the installed app with the latest release, by running that release's own installer.
package update

import (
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
	u := updater{latestURL, scriptsURL, func(script []byte, tag string) error { return install(script, tag, out, errOut) }}
	return u.run(version, out)
}

type updater struct {
	latest, scripts string
	install         func(script []byte, tag string) error
}

func (u updater) run(version string, out io.Writer) error {
	tag, err := u.latestTag()
	if err != nil {
		return fmt.Errorf("can't find the latest release: %w", err)
	}
	if version != "" && !older("v"+version, tag) {
		fmt.Fprintf(out, "Chyron %s is up to date.\n", version)
		return nil
	}
	name := "install.sh"
	if runtime.GOOS == "windows" {
		name = "install.ps1"
	}
	script, err := get(u.scripts + "/" + tag + "/" + name)
	if err != nil {
		return fmt.Errorf("can't get the installer: %w", err)
	}
	if version == "" {
		version = "a build from source"
	}
	fmt.Fprintf(out, "Updating from %s to %s.\n", version, strings.TrimPrefix(tag, "v"))
	if err := u.install(script, tag); err != nil {
		return fmt.Errorf("the update failed: %w", err)
	}
	return nil
}

// latestTag reads where GitHub's page for the latest release leads. Unlike its API, that has no low limit on requests.
func (u updater) latestTag() (string, error) {
	c := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	w, err := c.Head(u.latest)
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

func get(url string) ([]byte, error) {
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

// older compares tags such as v1.2.3. A pre-release such as v1.2.3-rc1 is older than v1.2.3.
func older(a, b string) bool {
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

func install(script []byte, tag string, out, errOut io.Writer) error {
	c := exec.Command("/bin/sh")
	if runtime.GOOS == "windows" {
		c = exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", "[Console]::In.ReadToEnd() | Invoke-Expression")
	}
	for _, v := range os.Environ() {
		// PowerShell 7 sets this for its own modules, which Windows PowerShell can't load. Without it, it uses its own.
		if name, _, _ := strings.Cut(v, "="); !strings.EqualFold(name, "PSModulePath") {
			c.Env = append(c.Env, v)
		}
	}
	// The installer stops what runs, but must not stop the command that waits for it.
	c.Env = append(c.Env, "CHYRON_VERSION="+tag, fmt.Sprintf("CHYRON_UPDATER=%d", os.Getpid()))
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(string(script)), out, errOut
	return c.Run()
}
