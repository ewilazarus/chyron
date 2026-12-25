package settings

import (
	"fmt"
	"reflect"
	"sync"
)

// System is what a changed setting has to reach. Show gets everything that only concerns the windows.
type System struct {
	Listen   func(port int, network bool) error
	Shortcut func(old, new string) error
	Login    func(on bool) error
	Show     func(Settings)
}

// Live is the settings in use. They differ from the stored ones where the command line says so.
type Live struct {
	mu     sync.Mutex
	path   string
	stored Settings
	used   Settings
	sys    System
}

func NewLive(path string, stored, used Settings, sys System) *Live {
	return &Live{path: path, stored: stored, used: used, sys: sys}
}

func (l *Live) Get() Settings {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.used
}

// Change applies and saves new settings. If one is refused, everything stays as it was.
func (l *Live) Change(s Settings) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := s.Check(); err != nil {
		return err
	}
	old := l.used
	undo := []func(){}
	try := func(changed bool, do func() error, back func()) error {
		if !changed {
			return nil
		}
		err := do()
		if err != nil {
			for _, f := range undo {
				f()
			}
			return err
		}
		undo = append(undo, back)
		return nil
	}
	if err := try(s.Port != old.Port || s.Network != old.Network,
		func() error { return l.sys.Listen(s.Port, s.Network) },
		func() { l.sys.Listen(old.Port, old.Network) }); err != nil {
		return err
	}
	if err := try(s.Shortcut != old.Shortcut,
		func() error { return l.sys.Shortcut(old.Shortcut, s.Shortcut) },
		func() { l.sys.Shortcut(s.Shortcut, old.Shortcut) }); err != nil {
		return err
	}
	if err := try(s.StartAtLogin != old.StartAtLogin,
		func() error { return l.sys.Login(s.StartAtLogin) },
		func() { l.sys.Login(old.StartAtLogin) }); err != nil {
		return err
	}
	l.stored = merge(l.stored, old, s)
	l.used = s
	l.sys.Show(s)
	if err := l.stored.Save(l.path); err != nil {
		return fmt.Errorf("in use, but not saved: %w", err)
	}
	return nil
}

// merge puts into stored only what changed from old to new, so a command-line flag isn't saved.
func merge(stored, old, new Settings) Settings {
	to, was, is := reflect.ValueOf(&stored).Elem(), reflect.ValueOf(old), reflect.ValueOf(new)
	for i := range to.NumField() {
		if !was.Field(i).Equal(is.Field(i)) {
			to.Field(i).Set(is.Field(i))
		}
	}
	return stored
}
