package settings

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type system struct {
	port     int
	network  bool
	shortcut string // of HideOrShow
	keys     map[string]Action
	login    bool
	shown    Settings
	refuse   string
}

func (s *system) refused(what string) error {
	if s.refuse == what {
		return errors.New(what + " refused")
	}
	return nil
}

func live(t *testing.T, stored, used Settings) (*Live, *system, string) {
	path := filepath.Join(t.TempDir(), "settings.json")
	sys := &system{port: used.Port, shortcut: used.Shortcut, keys: map[string]Action{used.Shortcut: HideOrShow}}
	return NewLive(path, stored, used, System{
		Listen: func(port int, network bool) error {
			if err := sys.refused("port"); err != nil {
				return err
			}
			sys.port, sys.network = port, network
			return nil
		},
		Shortcut: func(a Action, old, new string) error {
			if err := sys.refused("shortcut"); err != nil {
				return err
			}
			if _, taken := sys.keys[new]; taken && new != "" {
				return errors.New("taken")
			}
			delete(sys.keys, old)
			if new != "" {
				sys.keys[new] = a
			}
			if a == HideOrShow {
				sys.shortcut = new
			}
			return nil
		},
		Login: func(on bool) error {
			if err := sys.refused("login"); err != nil {
				return err
			}
			sys.login = on
			return nil
		},
		Show: func(s Settings) { sys.shown = s },
	}), sys, path
}

func TestAChangeAppliesAndIsSaved(t *testing.T) {
	l, sys, path := live(t, Default(), Default())
	s := l.Get()
	s.Port, s.Network, s.Shortcut, s.StartAtLogin, s.Edge = 9000, true, "Ctrl+Shift+Y", true, "top"
	if err := l.Change(s); err != nil {
		t.Fatal(err)
	}
	if sys.port != 9000 || !sys.network || sys.shortcut != "Ctrl+Shift+Y" || !sys.login || !reflect.DeepEqual(sys.shown, s) || !reflect.DeepEqual(l.Get(), s) {
		t.Errorf("applied %+v", sys)
	}
	if saved, _ := Load(path); !reflect.DeepEqual(saved, s) {
		t.Errorf("saved %+v", saved)
	}
}

func TestARefusedChangeLeavesEverythingAsItWas(t *testing.T) {
	for _, what := range []string{"port", "shortcut", "login"} {
		l, sys, path := live(t, Default(), Default())
		sys.refuse = what
		s := l.Get()
		s.Port, s.Shortcut, s.StartAtLogin = 9000, "Ctrl+Shift+Y", true
		if err := l.Change(s); err == nil || err.Error() != what+" refused" {
			t.Errorf("%s: error %v", what, err)
		}
		if sys.port != 7788 || sys.shortcut != Default().Shortcut || sys.login || !reflect.DeepEqual(l.Get(), Default()) {
			t.Errorf("%s: left %+v", what, sys)
		}
		if saved, _ := Load(path); !reflect.DeepEqual(saved, Default()) {
			t.Errorf("%s: saved %+v", what, saved)
		}
	}
}

func TestNonsenseIsNotApplied(t *testing.T) {
	l, sys, _ := live(t, Default(), Default())
	s := l.Get()
	s.Height, s.Port = 5000, 9000
	if l.Change(s) == nil || sys.port != 7788 {
		t.Error("applied")
	}
}

func TestCommandLineFlagsAreNotSaved(t *testing.T) {
	used := Default()
	used.Edge, used.Port = "top", 9999 // from flags
	l, _, path := live(t, Default(), used)
	s := l.Get()
	s.Height = 40
	if err := l.Change(s); err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.Height = 40
	if saved, _ := Load(path); !reflect.DeepEqual(saved, want) {
		t.Errorf("saved %+v", saved)
	}
	s.Edge = "bottom"
	s.Port = 9998
	l.Change(s)
	want.Port = 9998
	if saved, _ := Load(path); !reflect.DeepEqual(saved, want) {
		t.Errorf("then saved %+v", saved)
	}
}

// The windows read the settings while they are being changed.
func TestShowCanReadTheNewSettings(t *testing.T) {
	var l *Live
	got := make(chan Settings, 1)
	l = NewLive(filepath.Join(t.TempDir(), "settings.json"), Default(), Default(), System{Show: func(Settings) { got <- l.Get() }})
	s := l.Get()
	s.Height = 40
	done := make(chan error, 1)
	go func() { done <- l.Change(s) }()
	select {
	case now := <-got:
		if !reflect.DeepEqual(now, s) {
			t.Errorf("got %+v", now)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock")
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// A shortcut the system refused at the start isn't in use, so entering it again must try it again.
func TestARefusedShortcutCanBeTriedAgain(t *testing.T) {
	l, sys, path := live(t, Default(), Default())
	sys.shortcut = ""
	l.NoShortcut(HideOrShow)
	delete(sys.keys, Default().Shortcut)
	if got := l.Get().Shortcut; got != "" {
		t.Errorf("in use: %q", got)
	}
	s := l.Get()
	s.Height = 40
	l.Change(s)
	if saved, _ := Load(path); saved.Shortcut != Default().Shortcut {
		t.Errorf("saved %q", saved.Shortcut)
	}
	s.Shortcut = Default().Shortcut
	if err := l.Change(s); err != nil || sys.shortcut != Default().Shortcut {
		t.Errorf("%v, registered %q", err, sys.shortcut)
	}
}

func TestQuickChangesDoNotUndoEachOther(t *testing.T) {
	l, _, _ := live(t, Default(), Default())
	begun, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		l.Edit(func(s *Settings) error {
			close(begun)
			time.Sleep(100 * time.Millisecond)
			s.Height = 40
			return nil
		})
	}()
	<-begun
	l.Edit(func(s *Settings) error { s.Edge = "top"; return nil })
	<-done
	if s := l.Get(); s.Height != 40 || s.Edge != "top" {
		t.Errorf("got %+v", s)
	}
}

func TestTheSamePortCanBeTriedAgain(t *testing.T) {
	l, sys, _ := live(t, Default(), Default())
	sys.port = 0 // it was taken at the start
	if err := l.Retry(); err != nil || sys.port != Default().Port {
		t.Errorf("%v, port %d", err, sys.port)
	}
	sys.refuse = "port"
	if l.Retry() == nil {
		t.Error("no error")
	}
}

func TestShortcutsOfSeveralActions(t *testing.T) {
	l, sys, _ := live(t, Default(), Default())
	set := func(hide, open, seen string) error {
		return l.Edit(func(s *Settings) error { s.Shortcut, s.ShortcutOpen, s.ShortcutSeen = hide, open, seen; return nil })
	}
	if err := set("Ctrl+a", "Ctrl+b", ""); err != nil || sys.keys["Ctrl+a"] != HideOrShow || sys.keys["Ctrl+b"] != OpenSettings {
		t.Errorf("%v, %v", sys.keys, err)
	}
	if err := set("Ctrl+a", "Ctrl+b", "ctrl+A"); err == nil {
		t.Error("two actions got the same shortcut")
	}
	if err := set("Ctrl+b", "", ""); err != nil || sys.keys["Ctrl+b"] != HideOrShow || len(sys.keys) != 1 {
		t.Errorf("keys another action gave up: %v, %v", sys.keys, err)
	}
}
