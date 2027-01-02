package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "none.json"))
	want := Settings{Edge: "bottom", Height: 40, Margin: 14, TextSize: 13.5, ShowEmpty: true, ShowUrgent: true, Glow: true, GlowRepeat: true, GlowEvery: 30, OverFullScreen: runtime.GOOS == "darwin",
		Shortcut: "Ctrl+OptionOrAlt+Shift+T", Port: 7788, Theme: "dark", Side: "left"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	want := Default()
	want.Edge, want.Height, want.Screen, want.Network, want.Port = "top", 40, "XG27ACS", true, 9000
	if err := want.Save(path); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestMissingFieldsKeepTheirDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"edge":"top"}`), 0o600)
	if got, err := Load(path); err != nil || got.Edge != "top" || got.Height != 40 || got.Margin != 14 || !got.ShowEmpty || !got.ShowUrgent || !got.Glow || !got.GlowRepeat || got.GlowEvery != 30 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestABrokenFileGivesTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"height": 50, "edge"`), 0o600)
	got, err := Load(path)
	if err == nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("got %+v, %v", got, err)
	}
}

// chyron set, rm and list read the settings too, perhaps while the user is editing them.
func TestLoadingTouchesNothing(t *testing.T) {
	for _, content := range []string{`{"height": 50, "edge"`, `{"height": 500}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "settings.json")
		os.WriteFile(path, []byte(content), 0o600)
		Load(path)
		if b, _ := os.ReadFile(path); string(b) != content {
			t.Errorf("%s: the file is now %q", content, b)
		}
		if all, _ := os.ReadDir(dir); len(all) != 1 {
			t.Errorf("%s: left %v", content, all)
		}
	}
}

func TestValuesThatMakeNoSense(t *testing.T) {
	for name, change := range map[string]func(*Settings){
		"edge":           func(s *Settings) { s.Edge = "left" },
		"side":           func(s *Settings) { s.Side = "top" },
		"flat":           func(s *Settings) { s.Height = 5 },
		"huge":           func(s *Settings) { s.Height = 500 },
		"margin below 0": func(s *Settings) { s.Margin = -1 },
		"wide margin":    func(s *Settings) { s.Margin = 41 },
		"tiny text":      func(s *Settings) { s.TextSize = 1 },
		"text too tall":  func(s *Settings) { s.TextSize = 31 },
		"glow too often": func(s *Settings) { s.GlowEvery = 4 },
		"glow too rare":  func(s *Settings) { s.GlowEvery = 3601 },
		"port 0":         func(s *Settings) { s.Port = 0 },
		"reserved port":  func(s *Settings) { s.Port = 80 },
		"port too large": func(s *Settings) { s.Port = 70000 },
	} {
		t.Run(name, func(t *testing.T) {
			s := Default()
			change(&s)
			if s.Check() == nil {
				t.Error("accepted")
			}
			path := filepath.Join(t.TempDir(), "settings.json")
			if s.Save(path) == nil {
				t.Error("saved")
			}
		})
	}
	if err := Default().Check(); err != nil {
		t.Errorf("the defaults are refused: %v", err)
	}
}

func TestOneBadValueDoesNotResetTheOthers(t *testing.T) {
	for name, c := range map[string]struct {
		file string
		want func(*Settings)
	}{
		"out of range":        {`{"edge":"top","height":500,"port":9000}`, func(s *Settings) { s.Edge, s.Port = "top", 9000 }},
		"several":             {`{"edge":"left","height":40,"port":80,"network":true}`, func(s *Settings) { s.Height, s.Network = 40, true }},
		"text for a bad bar":  {`{"height":500,"text_size":30,"port":9000}`, func(s *Settings) { s.Port = 9000 }},
		"text for a low bar":  {`{"height":20,"text_size":30}`, func(s *Settings) { s.Height = 20 }},
		"wrong type":          {`{"edge":"top","height":"40","port":9000}`, func(s *Settings) { s.Edge, s.Port = "top", 9000 }},
		"wrong type and size": {`{"edge":"top","height":"40","port":80}`, func(s *Settings) { s.Edge = "top" }},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			os.WriteFile(path, []byte(c.file), 0o600)
			want := Default()
			c.want(&want)
			got, err := Load(path)
			if err == nil {
				t.Error("nothing said")
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
			// The next start has to find the good values too, and the next save must not lose the bad ones.
			if err := KeepAside(path); err != nil {
				t.Error(err)
			}
			for _, p := range []string{path, path + ".broken"} {
				if b, _ := os.ReadFile(p); string(b) != c.file {
					t.Errorf("%s has %q", filepath.Base(p), b)
				}
			}
		})
	}
}

func TestABadColorGetsItsDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"colors":{"info":"red;}","warn":"#FFaa00"}}`), 0o600)
	s, err := Load(path)
	if err == nil || s.Colors != (Colors{Warn: "#FFaa00"}) {
		t.Errorf("got %+v, %v", s.Colors, err)
	}
}

func TestAThemeThatDoesNotExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"theme":"pink","height":40}`), 0o600)
	if s, err := Load(path); err == nil || s.Theme != "dark" || s.Height != 40 {
		t.Errorf("got %+v, %v", s, err)
	}
}

func TestPlugins(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"edge":"top","plugins":{"old":{"place":"tv"},"p":{"items":{"a":{"place":"gear","beside_dot":true,"settings":{"x":1}},"b":{"place":"roof","beside_dot":true},"c":{}}}}}`), 0o600)
	s, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "roof") {
		t.Error(err)
	}
	items := s.Plugins["p"].Items
	if s.Edge != "top" || items["a"].Place != "gear" || !items["a"].BesideDot || items["b"].Place != "" || !items["b"].BesideDot || len(items) != 3 {
		t.Errorf("%+v", s)
	}
	l := NewLive(path, s, s, System{Show: func(Settings) {}})
	before := l.Get()
	if err := l.Edit(func(s *Settings) error {
		s.EditItem("p", "a", func(i *PluginItem) { i.Place = "tv"; i.Settings["x"] = 2; i.Settings["y"] = true })
		s.EditItem("new", "d", func(i *PluginItem) { i.Settings["z"] = "1" })
		s.ForgetItem("p", "b")
		s.ForgetItem("gone", "b")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if was := before.Plugins["p"].Items; was["a"].Place != "gear" || len(was["a"].Settings) != 1 || was["a"].Settings["x"] != 1.0 || len(was) != 3 || len(before.Plugins) != 2 {
		t.Errorf("the settings in use were changed in place: %+v", before.Plugins)
	}
	saved, err := Load(path)
	items = saved.Plugins["p"].Items
	if err != nil || items["a"].Place != "tv" || items["a"].Settings["x"] != 2.0 || len(items) != 2 || saved.Plugins["new"].Items["d"].Settings["z"] != "1" {
		t.Errorf("saved: %+v %v", saved.Plugins, err)
	}
}
