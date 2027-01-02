package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/plugins"
	"github.com/ewilazarus/chyron/internal/settings"
)

// pluginState is a plugin as the settings show it: one that can be installed, or that is there.
type pluginState struct {
	Name      string            `json:"name"`
	Title     string            `json:"title"`
	About     string            `json:"about"`
	Repo      string            `json:"repo"` // empty if it can't be installed
	Version   string            `json:"version"`
	Here      bool              `json:"here"`
	Installed bool              `json:"installed"` // not if it was given by hand
	Settings  []plugins.Setting `json:"settings"`
	Items     []itemState       `json:"items"`  // those that the user has added
	Others    []string          `json:"others"` // that are there now and weren't added
}

type itemState struct {
	Key       string         `json:"key"`
	Here      bool           `json:"here"`
	Row       bool           `json:"row"` // it is in a topic, so it has no place of its own
	Place     string         `json:"place"`
	BesideDot bool           `json:"beside_dot"`
	Values    map[string]any `json:"values"`
}

type pluginItem struct {
	Plugin string `json:"plugin"`
	Item   string `json:"item"`
}

func (a *app) pluginStates() []pluginState {
	out := []pluginState{}
	for _, k := range a.Installer.Known {
		out = append(out, pluginState{Name: k.Name, Title: k.Title, About: k.About, Repo: k.Repo})
	}
	for _, p := range a.Plugins.Plugins() {
		i := slices.IndexFunc(out, func(s pluginState) bool { return s.Name == p.Name })
		if i < 0 {
			i = len(out)
			out = append(out, pluginState{Name: p.Name, Title: p.Name})
		}
		out[i].Here, out[i].Installed, out[i].Version, out[i].Settings = true, p.Installed, p.Version, p.Settings
	}
	set, drawn := a.live.Get().Plugins, a.drawnItems()
	for i := range out {
		p := &out[i]
		items := set[p.Name].Items
		p.Items, p.Others = []itemState{}, []string{}
		for _, key := range slices.Sorted(maps.Keys(items)) {
			it := items[key]
			row, here := drawn[p.Name][key]
			p.Items = append(p.Items, itemState{key, here, row, it.Place, it.BesideDot, a.Plugins.Values(p.Name, it.Settings)})
		}
		for _, key := range slices.Sorted(maps.Keys(drawn[p.Name])) {
			if _, added := items[key]; !added {
				p.Others = append(p.Others, key)
			}
		}
	}
	return out
}

// drawnItems are those that are there now, by plugin, and whether each is in a topic.
func (a *app) drawnItems() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	add := func(renderer, topic, item string) {
		plugin, _, ok := strings.Cut(renderer, "/")
		if !ok || item == "" {
			return
		}
		if out[plugin] == nil {
			out[plugin] = map[string]bool{}
		}
		out[plugin][bar.ItemKey(topic, item)] = topic != ""
	}
	for _, v := range a.Store.Views() {
		if v.Items == nil {
			add(v.Renderer, "", v.ID)
		}
		for _, it := range v.Items {
			add(it.Renderer, v.ID, it.ID)
		}
	}
	return out
}

// changeItem sets what is in the JSON, and adds the item if needed.
func (a *app) changeItem(plugin, item, change string) error {
	var c struct {
		Place     *string        `json:"place"`
		BesideDot *bool          `json:"beside_dot"`
		Settings  map[string]any `json:"settings"`
	}
	if err := json.Unmarshal([]byte(change), &c); err != nil {
		return errors.New("that is not a valid value")
	}
	if item = strings.TrimSpace(item); item == "" {
		return errors.New("the item needs a name")
	}
	declared := map[string]plugins.Setting{}
	for name, value := range c.Settings {
		d, ok := a.Plugins.Setting(plugin, name)
		if !ok || !d.Takes(value) {
			return fmt.Errorf("%v is not a valid value for %s", value, name)
		}
		declared[name] = d
	}
	return a.live.Edit(func(s *settings.Settings) error {
		s.EditItem(plugin, item, func(i *settings.PluginItem) {
			if c.Place != nil {
				i.Place = *c.Place
			}
			if c.BesideDot != nil {
				i.BesideDot = *c.BesideDot
			}
			for name, d := range declared {
				if i.Settings[name] = c.Settings[name]; c.Settings[name] == d.Default {
					delete(i.Settings, name)
				}
			}
		})
		return nil
	})
}

// valuesOf is what the page of a renderer gets as the settings of an item.
func (a *app) valuesOf(renderer, topic, item string) map[string]any {
	plugin, _, _ := strings.Cut(renderer, "/")
	return a.Plugins.Values(plugin, a.live.Get().Plugins[plugin].Items[bar.ItemKey(topic, item)].Settings)
}

// pluginsChange is for when one came or went: its items look different now.
func (a *app) pluginsChange(err error) error {
	a.run(a.bar.Changed)
	return err
}

// openItem opens the settings of an item, which adds it there.
func (a *app) openItem(i pluginItem) {
	if err := a.changeItem(i.Plugin, i.Item, `{}`); err != nil {
		return
	}
	a.goTo.Store(&i)
	a.openSettings()
	if w := a.settings.Load(); w != nil {
		call(w, "refresh")
	}
}
