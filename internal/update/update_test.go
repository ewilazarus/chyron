package update

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

// github has v0.10.0 as its latest release.
func github(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/tag/v0.10.0", http.StatusFound) })
	mux.HandleFunc("/none", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/releases", http.StatusFound) })
	mux.HandleFunc("/v0.10.0/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.URL.Path) })
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func TestUpdatesOnlyWhatIsOlder(t *testing.T) {
	s := github(t)
	want := "/v0.10.0/install.sh"
	if runtime.GOOS == "windows" {
		want = "/v0.10.0/install.ps1"
	}
	for version, installs := range map[string]bool{
		"0.9.0": true, "0.10.0-rc1": true, "": true,
		"0.10.0": false, "0.11.0-rc1": false, "1.0.0": false,
	} {
		ran := ""
		u := updater{s.URL + "/latest", s.URL, func(script []byte, tag string) error { ran = string(script) + " " + tag; return nil }}
		var out bytes.Buffer
		if err := u.run(version, &out); err != nil {
			t.Errorf("%q: %v", version, err)
		}
		if installs && ran != want+" v0.10.0" || !installs && (ran != "" || !strings.Contains(out.String(), "up to date")) {
			t.Errorf("%q: ran %q, printed %q", version, ran, out.String())
		}
	}
}

func TestSaysWhatWentWrong(t *testing.T) {
	s := github(t)
	fine := func([]byte, string) error { return nil }
	for want, u := range map[string]updater{
		"latest release": {s.URL + "/none", s.URL, fine},
		"404":            {s.URL + "/latest", s.URL + "/missing", fine},
		"broke":          {s.URL + "/latest", s.URL, func([]byte, string) error { return errors.New("broke") }},
	} {
		if err := u.run("0.1.0", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

func TestInstallRunsTheScript(t *testing.T) {
	script, failing := `echo "$CHYRON_VERSION $CHYRON_UPDATER"`, "exit 3"
	if runtime.GOOS == "windows" {
		script, failing = "& {\n  Write-Host \"$env:CHYRON_VERSION $env:CHYRON_UPDATER\"\n}\n", "& {\n  $ErrorActionPreference = 'Stop'\n  throw 'no'\n}\n"
	}
	var out bytes.Buffer
	if err := install([]byte(script), "v1.2.3", false, &out, &out); err != nil {
		t.Fatal(err, out.String())
	}
	if want := fmt.Sprintf("v1.2.3 %d", os.Getpid()); strings.TrimSpace(out.String()) != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
	t.Setenv("CHYRON_UPDATER", "1")
	out.Reset()
	if err := install([]byte(script), "v1.2.3", true, &out, &out); err != nil || strings.TrimSpace(out.String()) != "v1.2.3" {
		t.Errorf("from the app: got %q, %v", out.String(), err)
	}
	if err := install([]byte(failing), "v1.2.3", false, &out, &out); err == nil {
		t.Error("a failing installer must be an error")
	}
}

// GitHub does this too, for minutes after a release.
func TestAnOldAnswerIsNotRepeated(t *testing.T) {
	release, answers := "v1.0.0", map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answers[r.URL.String()] == "" {
			answers[r.URL.String()] = release
		}
		http.Redirect(w, r, "/tag/"+answers[r.URL.String()], http.StatusFound)
	}))
	defer s.Close()
	u := updater{latest: s.URL + "/latest"}
	if latest, newer, err := u.check("1.0.0"); latest != "1.0.0" || newer || err != nil {
		t.Errorf("before the release: %s, %v, %v", latest, newer, err)
	}
	release = "v2.0.0"
	if latest, newer, err := u.check("1.0.0"); latest != "2.0.0" || !newer || err != nil {
		t.Errorf("after it: %s, %v, %v", latest, newer, err)
	}
}
