package settings

import (
	"maps"
	"slices"
)

// Plugin is what the user has set for the items of a plugin. There is nothing for all of them.
type Plugin struct {
	Items map[string]PluginItem `json:"items,omitempty"` // by id, or as topic/item in a topic
}

// PluginItem has only what differs from the defaults.
type PluginItem struct {
	Place     string         `json:"place,omitempty"` // tv or gear; anything else is in line with other items
	BesideDot bool           `json:"beside_dot,omitempty"`
	Settings  map[string]any `json:"settings,omitempty"` // what the plugin declares, see plugins.Setting
}

// EditItem changes what is set for an item, which is added if needed. The maps are new ones, because others may be reading
// the old ones.
func (s *Settings) EditItem(plugin, item string, f func(*PluginItem)) {
	s.copyItems(plugin)
	i := s.Plugins[plugin].Items[item]
	values := map[string]any{}
	maps.Copy(values, i.Settings)
	i.Settings = values
	f(&i)
	s.Plugins[plugin].Items[item] = i
}

func (s *Settings) ForgetItem(plugin, item string) {
	if _, ok := s.Plugins[plugin].Items[item]; ok {
		s.copyItems(plugin)
		delete(s.Plugins[plugin].Items, item)
	}
}

func (s *Settings) copyItems(plugin string) {
	all, items := map[string]Plugin{}, map[string]PluginItem{}
	maps.Copy(all, s.Plugins)
	maps.Copy(items, all[plugin].Items)
	all[plugin] = Plugin{items}
	s.Plugins = all
}

// misplaced finds an item with a place that there isn't.
func (s *Settings) misplaced() (plugin, item string, ok bool) {
	for _, plugin := range slices.Sorted(maps.Keys(s.Plugins)) {
		items := s.Plugins[plugin].Items
		for _, item := range slices.Sorted(maps.Keys(items)) {
			if !slices.Contains([]string{"", "line", "tv", "gear"}, items[item].Place) {
				return plugin, item, true
			}
		}
	}
	return "", "", false
}
