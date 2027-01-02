package bar

import (
	"slices"
	"testing"
	"time"
)

func sorting(t *testing.T, right bool, saved ...string) (*world, *[]string) {
	w := placed(t, right, false)
	last := &[]string{}
	w.bar.KeepOrder(saved, func(ids []string) { *last = slices.Clone(ids) })
	for _, id := range []string{"t1", "t2", "t3"} {
		w.put(from(id, "p"))
	}
	w.put(from("a", ""))
	w.put(from("b", ""))
	for _, id := range []string{"g1", "g2", "g3"} {
		w.put(from(id, "p"))
	}
	w.pass(time.Second)
	return w, last
}

func TestTheUserSortsWhatHasAPlace(t *testing.T) {
	for _, right := range []bool{false, true} {
		w, saved := sorting(t, right)
		want(t, "as they came", w.win.texts(), "t1, t2, t3, a, b, g3, g2, g1")
		w.bar.Sort([]string{"t3", "t1", "t2"})
		w.pass(time.Second)
		want(t, "next to the TV", w.win.texts(), "t3, t1, t2, a, b, g3, g2, g1")
		w.bar.Sort([]string{"g1", "g3", "g2"})
		w.pass(time.Second)
		want(t, "next to the gear", w.win.texts(), "t3, t1, t2, a, b, g1, g3, g2")
		w.put(from("t4", "p"))
		w.put(from("g4", "p"))
		w.pass(time.Second)
		want(t, "new ones are the last", w.win.texts(), "t3, t1, t2, t4, a, b, g4, g1, g3, g2")

		again, _ := sorting(t, right, *saved...)
		want(t, "after a restart", again.win.texts(), "t3, t1, t2, a, b, g1, g3, g2")
	}
}

func TestAnItemThatComesBackHasItsPlace(t *testing.T) {
	w, _ := sorting(t, false)
	w.bar.Sort([]string{"t3", "t1", "t2"})
	w.store.Delete("t1")
	w.pass(time.Second)
	w.bar.Sort([]string{"t2", "t3"})
	w.pass(time.Second)
	want(t, "without it", w.win.texts(), "t2, t3, a, b, g3, g2, g1")
	w.put(from("t1", "p"))
	w.pass(time.Second)
	want(t, "between them again", w.win.texts(), "t2, t1, t3, a, b, g3, g2, g1")
}

func TestSortingWhatShows(t *testing.T) {
	w, _ := sorting(t, false)
	w.bar.Sort([]string{"t3", "t1"}) // t2 is behind "+N"
	w.pass(time.Second)
	want(t, "the others keep their places", w.win.texts(), "t3, t2, t1, a, b, g3, g2, g1")
	for _, ids := range [][]string{{"b", "a"}, {"g1", "t1"}, {"t1", "t1"}, {"t1", "gone"}, {}} {
		w.bar.Sort(ids)
		w.pass(time.Second)
		want(t, "not these", w.win.texts(), "t3, t2, t1, a, b, g3, g2, g1")
	}
}

func TestTheBarHoldsStillWhileTheUserSorts(t *testing.T) {
	w, _ := sorting(t, false)
	w.bar.PressSort()
	w.put(from("t4", "p"))
	w.pass(10 * time.Second)
	want(t, "nothing new", w.win.texts(), "t1, t2, t3, a, b, g3, g2, g1")
	w.bar.Sort([]string{"t2", "t1", "t3"})
	w.bar.Release()
	w.pass(time.Second)
	want(t, "until it is over", w.win.texts(), "t2, t1, t3, t4, a, b, g3, g2, g1")
}

func TestOldItemsAreForgottenInTheEnd(t *testing.T) {
	old := []string{}
	for i := range 2 * mostSorted {
		old = append(old, string(rune(0x4e00+i)))
	}
	w, saved := sorting(t, false, old...)
	w.bar.Sort([]string{"t2", "t1", "t3"})
	want(t, "not more than this", len(*saved), mostSorted)
	want(t, "and not those that are there", slices.Contains(*saved, "t2"), true)
}

func TestSortingBesideTheDot(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("other", ""))
	w.looks(func(l *Look) {
		l.Places = map[string]map[string]PluginPlace{"p": {"a": {At: "tv", BesideDot: true}, "b": {At: "tv", BesideDot: true}, "c": {At: "tv", BesideDot: true}}}
	})
	w.itemsAt("bar", map[string]int{"a": 50, "b": 140, "other": 230})
	a, b := w.pin("a", 50), w.pin("b", 140)
	w.away()
	w.looks(func(l *Look) { l.Folded = true })
	strip := func() (ids []string) {
		for _, c := range w.win.tip.Topics {
			ids = append(ids, c.ID)
		}
		return ids
	}
	w.x, w.y = w.bar.rect.X+5, w.bar.rect.Y+5
	w.pass(time.Second)
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	want(t, "all that is new, with the pointer there", strip(), []string{"a", "b", "other"})
	serial := w.win.tip.Serial
	w.bar.PressSort()
	w.put(drawn("c", "p/pin"))
	w.away()
	w.pass(5 * time.Second)
	want(t, "it holds still, also without the pointer", w.win.tip.Serial, serial)
	w.bar.Sort([]string{"b", "a"})
	w.bar.Release()
	w.pass(time.Second)
	want(t, "sorted", strip()[:2], []string{"b", "a"})
	want(t, "so are the pinned cards", w.win.pins[b].X < w.win.pins[a].X, true)
	w.looks(func(l *Look) { l.Folded = false })
	want(t, "and the bar", w.win.texts(), "b, a, c, other")
}
