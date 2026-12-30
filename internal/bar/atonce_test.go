package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// The bar holds still under a moving pointer, but not for what the user has just asked for.
func TestWhatTheUserDoesShowsAtOnce(t *testing.T) {
	fire := topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"}
	for name, c := range map[string]struct {
		do   func(w *world)
		want string
	}{
		"dismiss an item":       {func(w *world) { w.bar.Dismiss("log") }, "Fire, 2 PRs"},
		"dismiss a topic":       {func(w *world) { w.bar.Dismiss("prs") }, "Fire, Log"},
		"mute":                  {func(w *world) { w.bar.Mute("prs", time.Time{}) }, "Fire, Log"},
		"click an urgent item":  {func(w *world) { w.bar.Click("fire", "", 0) }, "2 PRs, Log"},
		"dismiss the last row":  {func(w *world) { r := w.rows(); w.bar.DismissRow(r[0]); w.bar.DismissRow(r[1]) }, "Fire, Log"},
		"mute the last row":     {func(w *world) { r := w.rows(); w.bar.MuteRow(r[0], time.Time{}); w.bar.MuteRow(r[1], time.Time{}) }, "Fire, Log"},
		"what a script removes": {func(w *world) { w.store.RemoveItem("", "log") }, "Fire, 2 PRs, Log"},
	} {
		w := start(t)
		w.put(list)
		w.put(link)
		w.put(fire)
		w.pass(time.Second)
		w.point(100, 1680)
		c.do(w)
		w.pass(50 * time.Millisecond)
		want(t, name, w.win.texts(), c.want)
		want(t, name+": the list", w.bar.open, "")
	}
}

func (w *world) rows() []Row { w.bar.Click("prs", "", 90); return w.win.rows }

func TestTheBarHoldsStillForASecond(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(link)
	w.pass(time.Second)
	w.point(100, 1680)
	w.store.RemoveItem("", "log")
	w.pass(500 * time.Millisecond)
	want(t, "the pointer has just moved", w.win.texts(), "2 PRs, Log")
	w.pass(700 * time.Millisecond)
	want(t, "it rests", w.win.texts(), "2 PRs")
}
