package bar

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// placed is a bar on which the user gave these items a place, if the plugin p draws them.
func placed(t *testing.T, right, folded bool) *world {
	w := start(t)
	w.bar.SetLook(Look{Right: right, Folded: folded, Height: 32, Margin: 4, TextSize: 13.5, Places: map[string]map[string]PluginPlace{"p": {
		"tv": {At: "tv"}, "tv1": {At: "tv"}, "tv2": {At: "tv"}, "gear": {At: "gear"}, "gear1": {At: "gear"}, "gear2": {At: "gear"}, "b": {At: "line"}, "t1": {At: "tv"}, "t2": {At: "tv"}, "t3": {At: "tv"}, "t4": {At: "tv"},
		"g1": {At: "gear"}, "g2": {At: "gear"}, "g3": {At: "gear"}, "g4": {At: "gear"}, "list/row": {At: "tv"},
		"always": {BesideDot: true}, "more": {BesideDot: true}}}})
	return w
}

func from(id, plugin string) topics.Topic {
	t := topics.Topic{ID: id, Text: id}
	if plugin != "" {
		t.Renderer = plugin + "/x"
	}
	return t
}

func TestPlacesOnTheBar(t *testing.T) {
	for _, right := range []bool{false, true} {
		w := placed(t, right, false)
		urgent := from("u", "")
		urgent.Level = "urgent"
		for _, v := range []topics.Topic{from("gear1", "p"), from("a", ""), from("tv1", "p"), urgent, from("b", "p"), from("gear2", "p"), from("tv2", "p"), from("c", "p"),
			{ID: "list", Text: "list", Items: []topics.Item{{ID: "row", Text: "row", Renderer: "p/x"}}}} {
			w.put(v)
		}
		w.pass(time.Second)
		want(t, "order", w.win.texts(), "tv1, tv2, u, a, b, c, list, gear2, gear1")
		ends := []string{}
		for _, c := range w.win.frames[len(w.win.frames)-1].Topics {
			ends = append(ends, c.At)
		}
		want(t, "ends", strings.Join(ends, ","), "tv,tv,,,,,,gear,gear")
	}
}

func TestAPlaceIsOfOneItem(t *testing.T) {
	w := placed(t, false, false)
	for _, v := range []topics.Topic{from("a", "p"), from("tv", ""), from("tv1", "other"), from("tv2", "p")} {
		w.put(v)
	}
	w.pass(time.Second)
	want(t, "order", w.win.texts(), "tv2, a, tv, tv1")
}

func TestWhatHidesFirst(t *testing.T) {
	const tv, urgent, line, gear = 0, 1, 2, 3
	zones := []int{tv, tv, urgent, line, line, gear, gear}
	widths := []int{100, 100, 100, 100, 100, 100, 100}
	for space, shown := range map[int]string{700: "[0 1 2 3 4 5 6]", 699: "[0 1 2 3 5 6]", 550: "[0 1 2 5 6]", 450: "[0 1 5 6]", 350: "[0 1 6]", 250: "[0 1]", 150: "[0]", 50: "[]"} {
		got, hidden := Fit(widths, zones, 50, space)
		if fmt.Sprint(got) != shown || len(got)+len(hidden) != 7 {
			t.Errorf("%d: %v and %v, want %s", space, got, hidden, shown)
		}
	}
}

func TestDismissAllSeenLeavesPlaces(t *testing.T) {
	w := placed(t, false, false)
	for _, v := range []topics.Topic{from("a", ""), from("tv", "p"), from("gear", "p"), from("b", "p")} {
		w.put(v)
	}
	w.pass(time.Second)
	w.bar.SeenAll()
	w.pass(time.Second)
	w.bar.DismissSeen()
	w.pass(10 * time.Second)
	want(t, "left", w.win.texts(), "tv, gear")
	w.bar.Dismiss("gear")
	w.pass(time.Second)
	want(t, "the undo is in its place", w.win.texts(), "tv, Undo")
	w.pass(10 * time.Second)
	want(t, "one by itself", w.win.texts(), "tv")
}

func TestBesideTheDot(t *testing.T) {
	w := placed(t, false, true)
	for _, v := range []topics.Topic{from("a", ""), from("tv", "p"), from("always", "p")} {
		w.put(v)
	}
	w.pass(time.Second)
	w.bar.SeenAll()
	w.pass(time.Second)
	if w.win.tip == nil || len(w.win.tip.Topics) != 1 || w.win.tip.Topics[0].Text != "always" {
		t.Fatalf("tip: %+v", w.win.tip)
	}
	w.bar.look.HideUrgent = true
	w.put(from("more", "p"))
	w.pass(time.Second)
	if w.win.tip == nil || len(w.win.tip.Topics) != 2 {
		t.Errorf("without urgent ones: %+v", w.win.tip)
	}
	w.store.Delete("always")
	w.store.Delete("more")
	w.pass(time.Second)
	if w.win.tip != nil {
		t.Errorf("when they are gone: %+v", w.win.tip)
	}
}

func TestWhatIsFromAPlugin(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", ""), drawn("c", "gone/x"))
	from := func() (out []bool) {
		for _, c := range w.win.frames[len(w.win.frames)-1].Topics {
			out = append(out, c.Plugin)
		}
		return out
	}
	want(t, "on the bar, if the plugin is there", from(), []bool{true, false, false})
	for _, it := range []topics.Item{{ID: "one", Text: "1", Renderer: "p/not"}, {ID: "two", Text: "2"}} {
		if err := w.store.PutItem("lab", it); err != nil {
			t.Fatal(err)
		}
	}
	w.pass(time.Second)
	want(t, "a topic is not", from(), []bool{true, false, false, false})
	w.bar.Click("lab", "", 100)
	want(t, "but its rows are", []bool{w.win.rows[0].Plugin, w.win.rows[1].Plugin}, []bool{true, false})
}
