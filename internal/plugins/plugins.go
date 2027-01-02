// Package plugins reads what plugins say about themselves. A plugin is a folder with a plugin.json, which names its
// renderers: pages that draw the card of an item.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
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

// Plugin is what there is to know about one that is loaded.
type Plugin struct {
	Name, Version string
	Settings      []Setting
	Installed     bool // by Chyron, and not given by hand

	renderers map[string]Renderer
}

// Set is the plugins there are. They can come and go while the app runs.
type Set struct {
	mu      sync.RWMutex
	plugins map[string]Plugin
}

// Plugins are in the order of their names.
func (s *Set) Plugins() []Plugin {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.SortedFunc(maps.Values(s.plugins), func(a, b Plugin) int { return strings.Compare(a.Name, b.Name) })
}

func (s *Set) plugin(name string) (Plugin, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.plugins[name]
	return p, ok
}

func (s *Set) put(p Plugin) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plugins == nil {
		s.plugins = map[string]Plugin{}
	}
	s.plugins[p.Name] = p
}

func (s *Set) drop(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.plugins, name)
}

// Find takes a name such as chart/line.
func (s *Set) Find(name string) (Renderer, bool) {
	if s == nil {
		return Renderer{}, false
	}
	plugin, renderer, _ := strings.Cut(name, "/")
	p, _ := s.plugin(plugin)
	r, ok := p.renderers[renderer]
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
	s, wrong := &Set{}, []error{}
	for _, dir := range dirs {
		p, err := read(dir)
		if _, there := s.plugin(p.Name); err == nil && there {
			err = fmt.Errorf("there is already a plugin called %s", p.Name)
		}
		if err != nil {
			wrong = append(wrong, fmt.Errorf("plugin in %s: %w", dir, err))
			continue
		}
		s.put(p)
	}
	return s, errors.Join(wrong...)
}

// read returns an empty plugin if something is wrong with it.
func read(dir string) (Plugin, error) {
	none := Plugin{}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return none, err
	}
	m, err := readManifest(dir)
	if err != nil {
		return none, err
	}
	switch {
	case m.API > api:
		return none, fmt.Errorf("it needs a newer version (api %d): update Chyron", m.API)
	case m.API < 1:
		return none, fmt.Errorf("api must be %d", api)
	case !word.MatchString(m.Name):
		return none, fmt.Errorf("the name %q may only have a-z, 0-9 and -", m.Name)
	case len(m.Renderers) == 0:
		return none, errors.New("it has no renderers")
	}
	if err := checkSettings(m.Settings); err != nil {
		return none, err
	}
	p := Plugin{Name: m.Name, Version: m.Version, Settings: m.Settings, renderers: map[string]Renderer{}}
	for name, d := range m.Renderers {
		r := Renderer{Plugin: m.Name, Name: name, Width: d.Width, Height: d.Height, Pin: d.Pin, Memory: d.History == "memory", dir: dir, page: d.Page}
		switch {
		case !word.MatchString(name):
			return none, fmt.Errorf("the name %q of a renderer may only have a-z, 0-9 and -", name)
		case d.Width <= 0 || d.Height <= 0:
			return none, fmt.Errorf("renderer %s needs a width and a height", name)
		case d.History != "" && d.History != "disk" && d.History != "memory":
			return none, fmt.Errorf("history of renderer %s must be disk or memory", name)
		}
		if _, err := r.Page(); err != nil {
			return none, fmt.Errorf("the page of renderer %s: %w", name, err)
		}
		p.renderers[name] = r
	}
	return p, nil
}

// manifest is plugin.json. What isn't known is left alone: it may be for a later version of Chyron that doesn't need a newer
// api.
type manifest struct {
	API           int
	Name, Version string
	Settings      []Setting
	Renderers     map[string]struct {
		Page          string
		Width, Height int
		Pin           bool
		History       string
	}
}

func readManifest(dir string) (m manifest, err error) {
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("plugin.json: %w", err)
	}
	return m, nil
}
