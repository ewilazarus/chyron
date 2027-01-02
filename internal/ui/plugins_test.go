package ui

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ewilazarus/chyron/internal/plugins"
	"github.com/ewilazarus/chyron/internal/settings"
	"github.com/ewilazarus/chyron/internal/topics"
)

func TestThePluginsPage(t *testing.T) {
	a := probe(t)
	a.Installer = &plugins.Installer{Set: a.Plugins, Known: []plugins.Known{{Name: "chart", Title: "Chart", Repo: "me/chart"}}}
	a.live = settings.NewLive(filepath.Join(t.TempDir(), "settings.json"), settings.Default(), settings.Default(), settings.System{Show: func(settings.Settings) {}})
	for _, it := range []topics.Topic{{ID: "cpu", Text: "CPU 1%", Renderer: "probe/main"}, {ID: "other", Text: "x"},
		{ID: "list", Text: "List", Items: []topics.Item{{ID: "row", Text: "Row", Renderer: "probe/main"}, {Text: "no id", Renderer: "probe/main"}}}} {
		if err := a.Store.Put(it); err != nil {
			t.Fatal(err)
		}
	}
	change := func(item, json string) {
		t.Helper()
		if err := a.changeItem("probe", item, json); err != nil {
			t.Fatal(item, json, err)
		}
	}
	page := func() pluginState {
		all := a.pluginStates()
		if len(all) != 2 || all[0].Name != "chart" || all[0].Here || all[1].Name != "probe" || !all[1].Here {
			t.Fatalf("%+v", all)
		}
		return all[1]
	}
	if p := page(); len(p.Items) != 0 || fmt.Sprint(p.Others) != "[cpu list/row]" {
		t.Errorf("at first: %+v", p)
	}
	change("cpu", `{}`)
	change("later", `{"place":"gear"}`)
	change("list/row", `{"beside_dot":true}`)
	change("cpu", `{"place":"tv"}`)
	change("cpu", `{"settings":{"rows":7}}`)
	p := page()
	if len(p.Others) != 0 || fmt.Sprintf("%+v", p.Items) != "[{Key:cpu Here:true Row:false Place:tv BesideDot:false Values:map[rows:7]} {Key:later Here:false Row:false Place:gear BesideDot:false Values:map[rows:5]} {Key:list/row Here:true Row:true Place: BesideDot:true Values:map[rows:5]}]" {
		t.Errorf("%+v", p)
	}
	change("cpu", `{"settings":{"rows":5}}`)
	if s := a.live.Get().Plugins["probe"].Items["cpu"].Settings; len(s) != 0 {
		t.Errorf("a default is kept: %v", s)
	}
	for _, bad := range []string{`{"settings":{"rows":50}}`, `{"settings":{"gone":1}}`, `{"place":"roof"}`, `{`} {
		if a.changeItem("probe", "cpu", bad) == nil {
			t.Errorf("%s was fine", bad)
		}
	}
	if a.changeItem("probe", " ", `{}`) == nil {
		t.Error("an item without a name")
	}
}
