package plugins

import (
	"fmt"
	"slices"
)

// Setting is something that the user can choose for each item, as a plugin declares it.
type Setting struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"` // toggle, choice or number
	Label   string   `json:"label"`
	Default any      `json:"default"`
	Options []Option `json:"options,omitempty"` // of a choice
	Min     *float64 `json:"min,omitempty"`     // of a number
	Max     *float64 `json:"max,omitempty"`
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Takes says whether a value, as it comes from JSON, is one of this setting.
func (s Setting) Takes(value any) bool {
	switch v := value.(type) {
	case bool:
		return s.Type == "toggle"
	case string:
		return s.Type == "choice" && slices.ContainsFunc(s.Options, func(o Option) bool { return o.Value == v })
	case float64:
		return s.Type == "number" && (s.Min == nil || v >= *s.Min) && (s.Max == nil || v <= *s.Max)
	}
	return false
}

func checkSettings(all []Setting) error {
	names := map[string]bool{}
	for _, s := range all {
		switch {
		case !word.MatchString(s.Name):
			return fmt.Errorf("the name %q of a setting may only have a-z, 0-9 and -", s.Name)
		case names[s.Name]:
			return fmt.Errorf("there are two settings called %s", s.Name)
		case s.Label == "":
			return fmt.Errorf("setting %s needs a label", s.Name)
		case !slices.Contains([]string{"toggle", "choice", "number"}, s.Type):
			return fmt.Errorf("the type of setting %s must be toggle, choice or number", s.Name)
		case !s.Takes(s.Default):
			return fmt.Errorf("setting %s needs a default that is one of its values", s.Name)
		}
		names[s.Name] = true
	}
	return nil
}

// Setting finds one that a plugin declares.
func (s *Set) Setting(plugin, name string) (Setting, bool) {
	p, _ := s.plugin(plugin)
	i := slices.IndexFunc(p.Settings, func(s Setting) bool { return s.Name == name })
	if i < 0 {
		return Setting{}, false
	}
	return p.Settings[i], true
}

// Values are those of all settings of a plugin: what was given, or the default where that isn't valid.
func (s *Set) Values(plugin string, given map[string]any) map[string]any {
	p, _ := s.plugin(plugin)
	out := map[string]any{}
	for _, d := range p.Settings {
		if out[d.Name] = d.Default; d.Takes(given[d.Name]) {
			out[d.Name] = given[d.Name]
		}
	}
	return out
}
