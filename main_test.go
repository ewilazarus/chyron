package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/ewilazarus/chyron/internal/command"
	"github.com/ewilazarus/chyron/internal/settings"
)

func TestFlags(t *testing.T) {
	base := settings.Default()
	open := base
	open.Port, open.Network, open.Edge = 9000, true, "top"
	for name, c := range map[string]struct {
		args []string
		from settings.Settings
		want settings.Settings
		bad  bool
	}{
		"none":       {nil, open, open, false},
		"open":       {[]string{"-addr", "0.0.0.0:9000", "-edge", "top"}, base, open, false},
		"close":      {[]string{"-addr", "127.0.0.1:7788", "-edge", "bottom"}, open, base, false},
		"other host": {[]string{"-addr", "10.0.10.20:9000"}, base, base, true},
		"no port":    {[]string{"-addr", "0.0.0.0"}, base, base, true},
		"bad edge":   {[]string{"-edge", "left"}, base, base, true},
	} {
		got, _, err := flags(c.args, c.from)
		if (err != nil) != c.bad || !c.bad && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestPluginFlags(t *testing.T) {
	_, dirs, err := flags([]string{"--plugin", "./chart", "--edge", "top", "--plugin", "/log"}, settings.Default())
	if err != nil || !slices.Equal(dirs, []string{"./chart", "/log"}) {
		t.Errorf("%q %v", dirs, err)
	}
}

func TestAnEmptyArgumentShowsTheUsage(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", home)
	if err := run([]string{""}); err == nil || err.Error() != command.Usage {
		t.Errorf("got %v", err)
	}
}
