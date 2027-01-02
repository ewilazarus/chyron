package settings

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
)

// System is what a changed setting has to reach. Show gets everything that only concerns the windows.
type System struct {
	Listen   func(port int, network bool) error
	Shortcut func(a Action, old, new string) error
	Login    func(on bool) error
	Show     func(Settings)
}

// Live is the settings in use. They differ from the stored ones where the command line says so.
type Live struct {
	mu     sync.Mutex // held during a change
	path   string
	stored Settings
	used   atomic.Pointer[Settings] // apart, because the windows read it during a change
	sys    System
}

func NewLive(path string, stored, used Settings, sys System) *Live {
	l := &Live{path: path, stored: stored, sys: sys}
	l.used.Store(&used)
	return l
}

func (l *Live) Get() Settings { return *l.used.Load() }

// Change applies and saves new settings. If one is refused, everything stays as it was.
func (l *Live) Change(s Settings) error {
	return l.Edit(func(now *Settings) error { *now = s; return nil })
}

// Edit is Change for a part of the settings. Edits wait for each other, so none undoes another.
func (l *Live) Edit(f func(*Settings) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.Get()
	s := old
	s.Plugins = maps.Clone(old.Plugins) // the windows may be reading the other one
	if err := f(&s); err != nil {
		return err
	}
	if err := s.Check(); err != nil {
		return err
	}
	undo := []func(){}
	try := func(changed bool, do func() error, back func()) error {
		if !changed {
			return nil
		}
		err := do()
		if err != nil {
			for _, f := range slices.Backward(undo) {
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
	for _, clearing := range []bool{true, false} { // first those that go, because another action may want the keys
		for _, a := range Actions {
			was, is := *old.Keys(a), *s.Keys(a)
			if err := try(is != was && (is == "") == clearing,
				func() error { return l.sys.Shortcut(a, was, is) },
				func() { l.sys.Shortcut(a, is, was) }); err != nil {
				return err
			}
		}
	}
	if err := try(s.StartAtLogin != old.StartAtLogin,
		func() error { return l.sys.Login(s.StartAtLogin) },
		func() { l.sys.Login(old.StartAtLogin) }); err != nil {
		return err
	}
	l.stored = merge(l.stored, old, s)
	l.used.Store(&s)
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
		if !reflect.DeepEqual(was.Field(i).Interface(), is.Field(i).Interface()) {
			to.Field(i).Set(is.Field(i))
		}
	}
	return stored
}

// NoShortcut says that the system refused a shortcut at the start. The stored one is kept, for the next start.
func (l *Live) NoShortcut(a Action) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.Get()
	*s.Keys(a) = ""
	l.used.Store(&s)
}

// Retry opens the port again that is in the settings, after another program had it.
func (l *Live) Retry() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.Get()
	return l.sys.Listen(s.Port, s.Network)
}
