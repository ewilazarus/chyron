// Package settings holds what the user can configure.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ewilazarus/chyron/internal/files"
)

type Settings struct {
	Screen         string  `json:"screen"` // empty means the main one
	Edge           string  `json:"edge"`
	Height         int     `json:"height"`
	TextSize       float64 `json:"text_size"`
	OverFullScreen bool    `json:"over_full_screen"`
	Shortcut       string  `json:"shortcut"`
	StartAtLogin   bool    `json:"start_at_login"`
	Port           int     `json:"port"`
	Network        bool    `json:"network"` // other machines may post, with the token
}

func Default() Settings {
	return Settings{
		Edge: "bottom", Height: 32, TextSize: 13.5,
		// On Windows, full-screen apps are mostly games.
		OverFullScreen: runtime.GOOS == "darwin",
		Shortcut:       "Ctrl+OptionOrAlt+Shift+T",
		Port:           7788,
	}
}

// Load always returns usable settings. A value that makes no sense gets its default, and the error says which;
// the file stays, with a copy in <path>.broken because the next save replaces it. A file that isn't JSON at all
// gives the defaults.
func Load(path string) (Settings, error) {
	s := Default()
	data, err := os.ReadFile(path)
	if err != nil || !json.Valid(data) {
		if err := files.ReadJSON(path, &s); err != nil {
			return Default(), err
		}
		return s, nil
	}
	// A value of the wrong type is reported, but the rest is still read.
	wrong := errors.Join(json.Unmarshal(data, &s), s.repair())
	if wrong == nil {
		return s, nil
	}
	return s, errors.Join(fmt.Errorf("%s: %w; the file is copied to %s.broken", path, wrong, filepath.Base(path)),
		files.Write(path+".broken", data))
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
	case s.Height < 20 || s.Height > 80:
		return errors.New("height must be from 20 to 80"), func() { s.Height = d.Height }
	case s.TextSize < 9 || s.TextSize > float64(s.Height)*0.7:
		return fmt.Errorf("text size must be from 9 to %.0f at this height", float64(s.Height)*0.7), func() { s.TextSize = d.TextSize }
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("port must be from 1024 to 65535"), func() { s.Port = d.Port }
	}
	return nil, nil
}
