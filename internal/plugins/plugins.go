// Package plugins reads what plugins say about themselves. A plugin is a folder with a plugin.json, which names its
// renderers: pages that draw the card of an item.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// api is the version of what Chyron and a plugin expect of each other.
const api = 1

var word = regexp.MustCompile(`^[a-z0-9-]+$`)

type Renderer struct {
	Plugin, Name  string
	Width, Height int  // of the card at first
	Pin           bool // the card can be pinned
	Memory        bool // what the item collects is never written to the disk

	dir, page string
}

// Set is the plugins there are.
type Set struct{ renderers map[string]Renderer }

// Find takes a name such as chart/line.
func (s *Set) Find(name string) (Renderer, bool) {
	if s == nil {
		return Renderer{}, false
	}
	r, ok := s.renderers[name]
	return r, ok
}

// CheckName is for the name of a renderer, which need not be there.
func CheckName(name string) error {
	plugin, renderer, _ := strings.Cut(name, "/")
	if !word.MatchString(plugin) || !word.MatchString(renderer) {
		return fmt.Errorf("renderer must be a plugin and its renderer, such as chart/line, not %q", name)
	}
	return nil
}

// Page is read each time, so that a change to it shows when the next card opens.
func (r Renderer) Page() ([]byte, error) {
	root, err := os.OpenRoot(r.dir) // it doesn't follow links out of the folder
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(r.page)
}

// Load always returns the plugins that are fine. The error says what is wrong with the others.
func Load(dirs []string) (*Set, error) {
	s := &Set{renderers: map[string]Renderer{}}
	names, wrong := map[string]bool{}, []error{}
	for _, dir := range dirs {
		name, renderers, err := read(dir)
		if err == nil && names[name] {
			err = fmt.Errorf("there is already a plugin called %s", name)
		}
		if err != nil {
			wrong = append(wrong, fmt.Errorf("plugin in %s: %w", dir, err))
			continue
		}
		names[name] = true
		for _, r := range renderers {
			s.renderers[name+"/"+r.Name] = r
		}
	}
	return s, errors.Join(wrong...)
}

func read(dir string) (name string, renderers []Renderer, err error) {
	if dir, err = filepath.Abs(dir); err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return "", nil, err
	}
	// What isn't known is left alone: it may be for a later version of Chyron that doesn't need a newer api.
	var m struct {
		API       int
		Name      string
		Renderers map[string]struct {
			Page          string
			Width, Height int
			Pin           bool
			History       string
		}
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return "", nil, fmt.Errorf("plugin.json: %w", err)
	}
	switch {
	case m.API > api:
		return "", nil, fmt.Errorf("it needs a newer version (api %d): update Chyron", m.API)
	case m.API < 1:
		return "", nil, fmt.Errorf("api must be %d", api)
	case !word.MatchString(m.Name):
		return "", nil, fmt.Errorf("the name %q may only have a-z, 0-9 and -", m.Name)
	case len(m.Renderers) == 0:
		return "", nil, errors.New("it has no renderers")
	}
	for name, d := range m.Renderers {
		r := Renderer{Plugin: m.Name, Name: name, Width: d.Width, Height: d.Height, Pin: d.Pin, Memory: d.History == "memory", dir: dir, page: d.Page}
		switch {
		case !word.MatchString(name):
			return "", nil, fmt.Errorf("the name %q of a renderer may only have a-z, 0-9 and -", name)
		case d.Width <= 0 || d.Height <= 0:
			return "", nil, fmt.Errorf("renderer %s needs a width and a height", name)
		case d.History != "" && d.History != "disk" && d.History != "memory":
			return "", nil, fmt.Errorf("history of renderer %s must be disk or memory", name)
		}
		if _, err := r.Page(); err != nil {
			return "", nil, fmt.Errorf("the page of renderer %s: %w", name, err)
		}
		renderers = append(renderers, r)
	}
	return m.Name, renderers, nil
}
