package plugins

import (
	"reflect"
	"strings"
	"testing"
)

const withSettings = `{"api": 1, "name": "chart", "version": "1", "renderers": {"line": {"page": "line.html", "width": 9, "height": 9}}, "settings": [
  {"name": "grid", "type": "toggle", "label": "Grid", "default": true},
  {"name": "range", "type": "choice", "label": "Range", "default": "", "options": [{"value": "", "label": "Automatic"}, {"value": "60", "label": "1 minute"}]},
  {"name": "rows", "type": "number", "label": "Rows", "default": 5, "min": 1, "max": 20}]}`

func TestSettingsOfAPlugin(t *testing.T) {
	s, err := Load([]string{folder(t, withSettings)})
	if err != nil {
		t.Fatal(err)
	}
	p := s.Plugins()[0]
	if p.Name != "chart" || p.Version != "1" || len(p.Settings) != 3 || p.Settings[0].Label != "Grid" || p.Settings[1].Options[1].Label != "1 minute" {
		t.Errorf("%+v", p)
	}
	defaults := map[string]any{"grid": true, "range": "", "rows": 5.0}
	if got := s.Values("chart", nil); !reflect.DeepEqual(got, defaults) {
		t.Error(got)
	}
	if got := s.Values("chart", map[string]any{"grid": "yes", "range": "61", "rows": 21.0, "gone": 1.0}); !reflect.DeepEqual(got, defaults) {
		t.Errorf("what isn't valid: %v", got)
	}
	if got := s.Values("chart", map[string]any{"grid": false, "range": "60", "rows": 20.0}); !reflect.DeepEqual(got, map[string]any{"grid": false, "range": "60", "rows": 20.0}) {
		t.Error(got)
	}
	if got := s.Values("gone", nil); got == nil || len(got) != 0 {
		t.Errorf("a plugin that isn't there: %v", got)
	}
}

func TestSettingsThatMakeNoSense(t *testing.T) {
	for name, c := range map[string][2]string{
		"type":            {`"toggle"`, `"slider"`},
		"name":            {`"name": "grid"`, `"name": "My grid"`},
		"twice":           {`"name": "rows"`, `"name": "grid"`},
		"label":           {`"label": "Grid"`, `"label": ""`},
		"toggle default":  {`"default": true`, `"default": 1`},
		"choice default":  {`"default": ""`, `"default": "5"`},
		"number default":  {`"default": 5`, `"default": 50`},
		"missing default": {`, "default": true`, ``},
	} {
		if _, err := Load([]string{folder(t, strings.Replace(withSettings, c[0], c[1], 1))}); err == nil || !strings.Contains(err.Error(), "setting") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
