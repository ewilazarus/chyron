// Package settings holds what the user can configure.
package settings

import (
	"errors"
	"fmt"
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

// Load always returns usable settings: the defaults if the file is missing or, with an error, broken.
func Load(path string) (Settings, error) {
	s := Default()
	if err := files.ReadJSON(path, &s); err != nil {
		return Default(), err
	}
	if err := s.Check(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s Settings) Save(path string) error {
	if err := s.Check(); err != nil {
		return err
	}
	return files.WriteJSON(path, s)
}

func (s Settings) Check() error {
	switch {
	case s.Edge != "top" && s.Edge != "bottom":
		return errors.New("edge must be top or bottom")
	case s.Height < 20 || s.Height > 80:
		return errors.New("height must be from 20 to 80")
	case s.TextSize < 9 || s.TextSize > float64(s.Height)*0.7:
		return fmt.Errorf("text size must be from 9 to %.0f at this height", float64(s.Height)*0.7)
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("port must be from 1024 to 65535")
	}
	return nil
}
