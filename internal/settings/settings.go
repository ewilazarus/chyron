// Package settings holds what the user can configure.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/ewilazarus/chyron/internal/files"
)

type Settings struct {
	Screen         string  `json:"screen"` // empty means the main one
	Edge           string  `json:"edge"`
	Side           string  `json:"side"`   // left or right: the end of the icon, and with the edge the corner of the dot
	Folded         bool    `json:"folded"` // into the dot
	Height         int     `json:"height"`
	Margin         int     `json:"margin"` // around the bar and the dot
	TextSize       float64 `json:"text_size"`
	ShowEmpty      bool    `json:"show_empty"`  // the bar or the dot stays when there is nothing on it
	ShowUrgent     bool    `json:"show_urgent"` // beside the dot, until it was seen
	Glow           bool    `json:"glow"`        // what is new does
	GlowRepeat     bool    `json:"glow_repeat"` // until it was seen, or else only once
	GlowEvery      int     `json:"glow_every"`  // seconds
	OverFullScreen bool    `json:"over_full_screen"`
	Shortcut       string  `json:"shortcut"` // hides or shows the bar
	ShortcutOpen   string  `json:"shortcut_settings"`
	ShortcutSeen   string  `json:"shortcut_seen"`
	ShortcutFold   string  `json:"shortcut_fold"`
	StartAtLogin   bool    `json:"start_at_login"`
	Port           int     `json:"port"`
	Network        bool    `json:"network"` // other machines may post, with the token
	Theme          string  `json:"theme"`   // light, dark or system
	Colors         Colors  `json:"colors"`

	Plugins map[string]Plugin `json:"plugins,omitempty"` // by name, also of plugins that aren't there
}

// Plugin is where the user wants the items of a plugin. It is Chyron's own, and nothing that the plugin asks for.
type Plugin struct {
	Place     string `json:"place"`      // tv or gear for that end of the bar, or line; empty is line
	BesideDot bool   `json:"beside_dot"` // always, while the bar is folded
}

// Colors replace those of the levels, written as #rrggbb. Empty means Chyron's own.
type Colors struct {
	Info   string `json:"info"`
	Good   string `json:"good"`
	Warn   string `json:"warn"`
	Urgent string `json:"urgent"`
}

var color = regexp.MustCompile(`^(#[0-9a-fA-F]{6})?$`)

// Action is something a shortcut can do, by the name of its setting.
type Action string

const (
	HideOrShow   Action = "shortcut"
	OpenSettings Action = "shortcut_settings"
	MarkSeen     Action = "shortcut_seen"
	Fold         Action = "shortcut_fold"
)

var Actions = []Action{HideOrShow, Fold, OpenSettings, MarkSeen}

// Keys is the shortcut of an action; empty if it has none.
func (s *Settings) Keys(a Action) *string {
	switch a {
	case OpenSettings:
		return &s.ShortcutOpen
	case MarkSeen:
		return &s.ShortcutSeen
	case Fold:
		return &s.ShortcutFold
	}
	return &s.Shortcut
}

func Default() Settings {
	return Settings{
		Theme: "dark", Edge: "bottom", Side: "left", Height: 40, Margin: 14, TextSize: 13.5,
		ShowEmpty: true, ShowUrgent: true, Glow: true, GlowRepeat: true, GlowEvery: 30,
		// On Windows, full-screen apps are mostly games.
		OverFullScreen: runtime.GOOS == "darwin",
		Shortcut:       "Ctrl+OptionOrAlt+Shift+T",
		Port:           7788,
	}
}

// Load always returns usable settings, and changes nothing on the disk. A value that makes no sense gets its default,
// and the error says which. A missing file, or one that isn't JSON at all, gives the defaults.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), err
	}
	s := Default()
	err = json.Unmarshal(data, &s)
	// A value of the wrong type is reported, but the rest is still read.
	if wrong := (*json.UnmarshalTypeError)(nil); err != nil && !errors.As(err, &wrong) {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if err = errors.Join(err, s.repair()); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// KeepAside copies the file to <path>.broken, because the next save replaces it.
func KeepAside(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return files.Write(path+".broken", data)
}

func (s Settings) Save(path string) error {
	if err := s.Check(); err != nil {
		return err
	}
	return files.WriteJSON(path, s)
}

func (s Settings) Check() error {
	err, _ := s.problem()
	return err
}

// repair gives every value that makes no sense its default, and says which ones.
func (s *Settings) repair() error {
	var all []error
	for {
		err, reset := s.problem()
		if err == nil {
			return errors.Join(all...)
		}
		all = append(all, err)
		reset()
	}
}

// problem finds the first value that makes no sense, and how to give it its default. The height comes before the
// text size, which depends on it; the default text fits every height.
func (s *Settings) problem() (err error, reset func()) {
	d := Default()
	switch {
	case s.Edge != "top" && s.Edge != "bottom":
		return errors.New("edge must be top or bottom"), func() { s.Edge = d.Edge }
	case s.Side != "left" && s.Side != "right":
		return errors.New("side must be left or right"), func() { s.Side = d.Side }
	case s.Theme != "light" && s.Theme != "dark" && s.Theme != "system":
		return errors.New("theme must be light, dark or system"), func() { s.Theme = d.Theme }
	case s.Height < 20 || s.Height > 80:
		return errors.New("height must be from 20 to 80"), func() { s.Height = d.Height }
	case s.Margin < 0 || s.Margin > 40:
		return errors.New("margin must be from 0 to 40"), func() { s.Margin = d.Margin }
	case s.TextSize < 9 || s.TextSize > float64(s.Height)*0.7:
		return fmt.Errorf("text size must be from 9 to %.0f at this height", float64(s.Height)*0.7), func() { s.TextSize = d.TextSize }
	case s.GlowEvery < 5 || s.GlowEvery > 3600:
		return errors.New("the time between glows must be from 5 to 3600 seconds"), func() { s.GlowEvery = d.GlowEvery }
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("port must be from 1024 to 65535"), func() { s.Port = d.Port }
	}
	for _, c := range []*string{&s.Colors.Info, &s.Colors.Good, &s.Colors.Warn, &s.Colors.Urgent} {
		if !color.MatchString(*c) {
			return fmt.Errorf("%q is not a color such as #6ea8fe", *c), func() { *c = "" }
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Plugins)) {
		if p := s.Plugins[name]; !slices.Contains([]string{"", "line", "tv", "gear"}, p.Place) {
			return fmt.Errorf("the place of plugin %s must be line, tv or gear, not %q", name, p.Place), func() { p.Place = "line"; s.Plugins[name] = p }
		}
	}
	for i, a := range Actions {
		for _, b := range Actions[:i] {
			if k := s.Keys(a); *k != "" && strings.EqualFold(*k, *s.Keys(b)) {
				return errors.New("two actions can't have the same shortcut"), func() { *k = "" }
			}
		}
	}
	return nil, nil
}
