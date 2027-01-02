package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `{"api": 1, "name": "chart", "version": "0.1.0", "renderers": {"line": {"page": "line.html", "width": 420, "height": 260, "pin": true, "history": "memory"}}}`

// folder makes a plugin with this manifest and a page called line.html.
func folder(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "plugin.json"), manifest)
	write(t, filepath.Join(dir, "line.html"), "<p>one")
	return dir
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := folder(t, good)
	s, err := Load([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := s.Find("chart/line")
	if !ok || r.Plugin != "chart" || r.Name != "line" || r.Width != 420 || r.Height != 260 || !r.Pin || !r.Memory {
		t.Errorf("%+v %v", r, ok)
	}
	for _, name := range []string{"chart", "chart/bar", "log/line", "", "/"} {
		if _, ok := s.Find(name); ok {
			t.Errorf("found %q", name)
		}
	}
	if _, ok := (*Set)(nil).Find("chart/line"); ok {
		t.Error("found in no set")
	}
	write(t, filepath.Join(dir, "line.html"), "<p>two")
	if page, err := r.Page(); err != nil || string(page) != "<p>two" {
		t.Errorf("the page isn't read again: %q %v", page, err)
	}
}

func TestDefaults(t *testing.T) {
	s, err := Load([]string{folder(t, `{"api": 1, "name": "a", "program": {"mac": "x"}, "renderers": {"b": {"page": "line.html", "width": 1, "height": 1, "later": 1}}}`)})
	if r, ok := s.Find("a/b"); err != nil || !ok || r.Pin || r.Memory {
		t.Errorf("%+v %v %v", r, ok, err)
	}
}

func TestWhatIsWrong(t *testing.T) {
	change := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	for name, c := range map[string]struct{ manifest, says string }{
		"newer":         {change(`"api": 1`, `"api": 2`), "update Chyron"},
		"no api":        {change(`"api": 1, `, ``), "api"},
		"no JSON":       {`{`, "plugin.json"},
		"no name":       {change(`"chart"`, `""`), "name"},
		"bad name":      {change(`"chart"`, `"My Chart"`), "name"},
		"bad renderer":  {change(`"line":`, `"a/b":`), "name"},
		"no renderers":  {`{"api": 1, "name": "chart"}`, "renderers"},
		"no width":      {change(`"width": 420, `, ``), "width"},
		"bad history":   {change(`"memory"`, `"cloud"`), "history"},
		"no page":       {change(`line.html`, `gone.html`), "gone.html"},
		"page outside":  {change(`line.html`, `../line.html`), "line.html"},
		"page absolute": {change(`line.html`, `/etc/hosts`), "/etc/hosts"},
	} {
		s, err := Load([]string{folder(t, c.manifest)})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want something about %q", name, err, c.says)
		}
		if _, ok := s.Find("chart/line"); ok {
			t.Errorf("%s: it is there", name)
		}
	}
}

func TestALinkOutOfTheFolder(t *testing.T) {
	dir, secret := folder(t, good), filepath.Join(t.TempDir(), "secret")
	write(t, secret, "x")
	os.Remove(filepath.Join(dir, "line.html"))
	if err := os.Symlink(secret, filepath.Join(dir, "line.html")); err != nil {
		t.Skip(err)
	}
	if _, err := Load([]string{dir}); err == nil {
		t.Error("it was followed")
	}
}

func TestOneBadPluginDoesNotStopTheOthers(t *testing.T) {
	s, err := Load([]string{filepath.Join(t.TempDir(), "gone"), folder(t, good)})
	if err == nil {
		t.Error("nothing was said")
	}
	if _, ok := s.Find("chart/line"); !ok {
		t.Error("the good one isn't there")
	}
}

func TestTwoWithOneName(t *testing.T) {
	first := folder(t, good)
	s, err := Load([]string{first, folder(t, strings.Replace(good, "420", "500", 1))})
	if err == nil || !strings.Contains(err.Error(), "chart") {
		t.Error(err)
	}
	if r, _ := s.Find("chart/line"); r.Width != 420 {
		t.Errorf("the second one won: %+v", r)
	}
}

func TestCheckName(t *testing.T) {
	for name, ok := range map[string]bool{"chart/line": true, "a-1/b-2": true, "chart": false, "/line": false, "chart/": false, "a/b/c": false, "A/b": false, "a/..": false, "": false} {
		if err := CheckName(name); (err == nil) != ok {
			t.Errorf("%q: %v", name, err)
		}
	}
}
