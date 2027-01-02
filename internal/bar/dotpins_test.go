package bar

import "testing"

// atTheDot has pinned cards beside the dot, whose strip has these items.
func atTheDot(t *testing.T, right bool, at map[string]int, pins ...string) (*world, []int) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"))
	w.looks(func(l *Look) {
		l.Arrows, l.Right, l.Places = true, right, map[string]PluginPlace{"p": {BesideDot: true}}
	})
	w.itemsAt("bar", map[string]int{"a": 500, "b": 1200, "c": 1900})
	serials := []int{}
	for _, id := range pins {
		serials = append(serials, w.pin(id, map[string]int{"a": 500, "b": 1200, "c": 1900}[id]))
		w.away()
	}
	w.looks(func(l *Look) { l.Folded = true })
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.itemsAt("tip", at)
	return w, serials
}

func TestPinnedCardsStartWithTheStrip(t *testing.T) {
	strip := map[string]int{"a": 10, "b": 100, "c": 190}
	w, s := atTheDot(t, false, strip, "b")
	first := w.win.tipAt.X + 10
	want(t, "at the first item, and not at its own", w.win.pins[s[0]].X, first)
	want(t, "its arrow is at its own", w.win.marks[s[0]].At, []int{90 + 40})

	w, s = atTheDot(t, false, strip, "a", "c")
	want(t, "the first of two", w.win.pins[s[0]].X, w.win.tipAt.X+10)
	want(t, "the other one is next to it", w.win.pins[s[1]].X, w.win.tipAt.X+10+400)
	want(t, "as one balloon", []bool{w.win.marks[s[0]].Right, w.win.marks[s[1]].Left}, []bool{true, true})

	w, s = atTheDot(t, true, map[string]int{"a": 190, "b": 100, "c": 10}, "b")
	p := w.win.pins[s[0]]
	want(t, "mirrored", p.X+p.W, w.win.tipAt.X+190+80)
}

func TestResizingAtTheDot(t *testing.T) {
	strip := map[string]int{"a": 10, "b": 100, "c": 190}
	w, s := atTheDot(t, false, strip, "b")
	first := w.win.tipAt.X + 10
	want(t, "the end that stays can't be dragged", w.win.marks[s[0]].Fixed, "l")
	w.drags(s[0], "l", 50, 0)
	want(t, "so nothing happens", []int{w.win.pins[s[0]].X, w.win.pins[s[0]].W}, []int{first, 400})
	w.drags(s[0], "ra", 60, -30)
	want(t, "wider", []int{w.win.pins[s[0]].X, w.win.pins[s[0]].W}, []int{first, 460})
	w.looks(func(l *Look) { l.Folded = false })
	want(t, "on the bar it is at its item, with its new size", []int{w.win.pins[s[0]].X, w.win.pins[s[0]].W}, []int{4 + 1200, 460})
	want(t, "where both ends can be dragged", w.win.marks[s[0]].Fixed, "")
}

func TestAResizedCardStartsWithTheStripToo(t *testing.T) {
	w, s := atTheDot(t, false, map[string]int{"a": 10, "b": 100, "c": 190}, "b")
	w.looks(func(l *Look) { l.Folded = false })
	w.drags(s[0], "l", -70, 0)
	was := w.win.pins[s[0]]
	w.looks(func(l *Look) { l.Folded = true })
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.itemsAt("tip", map[string]int{"a": 10, "b": 100, "c": 190})
	want(t, "at the first item", w.win.pins[s[0]].X, w.win.tipAt.X+10)
	w.looks(func(l *Look) { l.Folded = false })
	want(t, "and back where the user left it", w.win.pins[s[0]], was)
}

func TestANarrowCardStillReachesItsItem(t *testing.T) {
	w, s := atTheDot(t, false, map[string]int{"a": 10, "b": 100, "c": 190}, "c")
	w.bar.CardSize(s[0], 120, 100)
	w.pass(0)
	p, m := w.win.pins[s[0]], w.win.marks[s[0]]
	want(t, "only as far as it has to", []int{p.X + m.At[0], m.At[0]}, []int{w.win.tipAt.X + 190 + 40, 120 - arrowEdge})
}
