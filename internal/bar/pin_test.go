package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// drawing is a bar with the renderers p/pin, which can be pinned, and p/not, and with these items.
func drawing(t *testing.T, items ...topics.Topic) *world {
	w := start(t)
	w.bar.SetRenderers(func(name string) (Renderer, bool) {
		return Renderer{Width: 400, Height: 200, Pin: name == "p/pin"}, name == "p/pin" || name == "p/not"
	})
	for _, v := range items {
		w.put(v)
	}
	w.pass(time.Second)
	return w
}

func drawn(id, renderer string) topics.Topic {
	return topics.Topic{ID: id, Text: id, Renderer: renderer, Detail: "more"}
}

// hovers rests the pointer on an item of the bar until its card is there, as its page would.
func (w *world) hovers(id string, x int) {
	w.x, w.y = x+10, 1680
	w.pass(50 * time.Millisecond)
	v, _ := find(w.store.Views(), id)
	w.bar.Over("bar", Spot{ID: id, Text: v.Text, Topic: true, X: x, W: 80})
	w.pass(time.Second)
	if c := w.win.card; c.Renderer != "" {
		w.bar.CardSize(c.Serial, c.Width, c.Height)
	}
}

func (w *world) away() {
	w.x, w.y = 1500, 300
	w.pass(50 * time.Millisecond)
	w.bar.Over("bar", Spot{})
	w.pass(2 * time.Second)
}

func (w *world) pin(id string, x int) int {
	w.hovers(id, x)
	serial := w.win.card.Serial
	w.bar.TogglePin(serial)
	return serial
}

func TestTheCardOfARenderer(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "gone/x"), drawn("c", ""))
	w.hovers("a", 100)
	c := w.win.card
	want(t, "card", []any{c.Renderer, c.Width, c.Height, c.Pin, c.Topic, c.Item}, []any{"p/pin", 400, 200, true, "", "a"})
	want(t, "place", w.win.cardAt, Rect{104, 1464, 400, 200})
	w.bar.CardSize(c.Serial, 9999, 1)
	want(t, "not wider than the screen, and not too low", w.win.cardAt, Rect{0 + 4, 1624, 2992, 40})
	w.bar.CardSize(c.Serial, -5, 99999)
	want(t, "the other way around", []int{w.win.cardAt.W, w.win.cardAt.H, w.win.cardAt.Y}, []int{120, 1660, 4})
	w.hovers("b", 300)
	want(t, "its plugin isn't there", []any{w.win.card.Renderer, w.win.card.Detail}, []any{"", "more"})
	w.hovers("c", 500)
	want(t, "without one", []any{w.win.card.Renderer, w.win.card.Detail}, []any{"", "more"})
}

func TestAChangeKeepsThePage(t *testing.T) {
	w := drawing(t, drawn("a", "p/not"))
	w.hovers("a", 100)
	serial := w.win.card.Serial
	v := drawn("a", "p/not")
	v.Text, v.Quiet = "a 2", true
	w.put(v)
	w.pass(time.Second)
	w.bar.Over("bar", Spot{ID: "a", Text: "a 2", Topic: true, X: 100, W: 90}) // the page tells it with its new text
	w.pass(time.Second)
	want(t, "the same card", w.win.card.Serial, serial)
	want(t, "changed", w.win.changed, "a 2")
}

func TestAChangeOfARowKeepsThePage(t *testing.T) {
	w := drawing(t)
	row := func(id, text string) {
		if err := w.store.PutItem("lab", topics.Item{ID: id, Text: text, Renderer: "p/pin", Quiet: true}); err != nil {
			t.Fatal(err)
		}
	}
	row("one", "1")
	row("two", "2")
	w.pass(time.Second)
	w.bar.Click("lab", "", 100)
	l := w.win.list
	w.x, w.y = l.X+10, l.Y+45
	w.pass(50 * time.Millisecond)
	w.bar.Over("list", Spot{ID: "lab", Text: "2", Index: 1, Y: 39})
	w.pass(time.Second)
	c := w.win.card
	want(t, "card", []any{c.Renderer, c.Topic, c.Item}, []any{"p/pin", "lab", "two"})
	w.bar.CardSize(c.Serial, 400, 200)
	row("two", "3")
	w.pass(time.Second)
	w.bar.Over("list", Spot{ID: "lab", Text: "3", Index: 1, Y: 39})
	w.pass(time.Second)
	want(t, "the same card", w.win.card.Serial, c.Serial)
	want(t, "changed", w.win.changed, "3")
	w.bar.TogglePin(c.Serial)
	w.away()
	want(t, "pinned", len(w.win.pins), 1)
	w.store.RemoveItem("lab", "two")
	w.pass(time.Second)
	want(t, "gone with its row", len(w.win.pins), 0)
}

func TestAPageThatDoesNotStart(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", ""))
	w.hovers("a", 100)
	w.bar.Failed(w.win.card.Serial)
	want(t, "the default card", []any{w.win.card.Renderer, w.win.card.Detail}, []any{"", "more"})
	w.pass(5 * time.Second)
	want(t, "it stays so", w.win.card.Renderer, "")
	w.away()
	w.hovers("a", 100)
	want(t, "the next time it is tried again", w.win.card.Renderer, "p/pin")
}

func TestAPageThatDoesNotStartCannotStay(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", ""))
	w.bar.Failed(w.pin("a", 100))
	want(t, "no empty card stays", len(w.win.pins), 0)
	w.away()
	w.hovers("a", 100)
	want(t, "its card can open again", w.win.card.Renderer, "p/pin")
}

func TestAPinnedCardStays(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", ""))
	serial := w.pin("a", 100)
	want(t, "it is no card anymore", w.win.card, Card{})
	want(t, "at its place", w.win.pins[serial], Rect{104, 1464, 400, 200})
	w.away()
	want(t, "without the pointer", len(w.win.pins), 1)
	w.hovers("a", 100)
	want(t, "no second one", w.win.card, Card{})
	w.hovers("b", 300)
	want(t, "another card", w.win.card.Detail, "more")
	w.x, w.y = 200, 1500
	w.pass(time.Second)
	want(t, "the pointer on it", w.win.onPin, [3]int{serial, 96, 36})
	w.away()
	want(t, "the pointer left", w.win.onPin, [3]int{serial, -1, -1})
	w.bar.CardSize(serial, 400, 300)
	want(t, "it grows away from the bar", w.win.pins[serial], Rect{104, 1364, 400, 300})
}

func TestUnpinning(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	serial := w.pin("a", 100)
	w.x, w.y = 200, 1500
	w.pass(time.Second)
	w.bar.TogglePin(serial)
	w.pass(5 * time.Second)
	want(t, "while the pointer is on it", len(w.win.pins), 1)
	w.away()
	want(t, "then it goes", len(w.win.pins), 0)
	w.hovers("a", 100)
	want(t, "and comes back as a card", w.win.card.Renderer, "p/pin")
}

func TestOnlyWhatAsksCanBePinned(t *testing.T) {
	w := drawing(t, drawn("a", "p/not"), drawn("b", ""))
	w.pin("a", 100)
	w.pin("b", 300)
	want(t, "pins", len(w.win.pins), 0)
}

func TestPinnedCardsMakeRoom(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"))
	a := w.pin("a", 1000)
	b := w.pin("b", 1100)
	c := w.pin("c", 900)
	want(t, "the first stays", w.win.pins[a].X, 1004)
	want(t, "the second moves to the near side", w.win.pins[b].X, 1004+400+Gap)
	want(t, "the third too", w.win.pins[c].X, 1004-400-Gap)
	w = drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"))
	w.bar.SetScreen(Rect{0, 0, 700, 1700})
	w.pass(time.Second)
	w.pin("a", 100)
	b = w.pin("b", 200)
	want(t, "no room along the bar: above the other", w.win.pins[b], Rect{204, 1464 - Gap - 200, 400, 200})
}

// looks changes the look, as the settings do.
func (w *world) looks(f func(*Look)) {
	l := w.bar.look
	f(&l)
	w.bar.SetLook(l)
	w.pass(time.Second)
}

// apart fails if pinned cards overlap, or leave the screen.
func (w *world) apart(when string) {
	w.t.Helper()
	s := w.bar.screen
	for i, p := range w.win.pins {
		if p.W > 0 && (p.X < s.X || p.Y < s.Y || p.X+p.W > s.X+s.W || p.Y+p.H > s.Y+s.H) {
			w.t.Errorf("%s: %v is not on the screen", when, p)
		}
		for j, q := range w.win.pins {
			if i < j && p.X < q.X+q.W && q.X < p.X+p.W && p.Y < q.Y+q.H && q.Y < p.Y+p.H {
				w.t.Errorf("%s: %v covers %v", when, p, q)
			}
		}
	}
}

func TestPinnedCardsHideWithTheBar(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	a := w.pin("a", 100)
	at := w.win.pins[a]
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "hidden", w.win.pins[a], Rect{})
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "back", w.win.pins[a], at)
	w.bar.SetCovered(true)
	w.pass(time.Second)
	want(t, "behind a full screen", w.win.pins[a], Rect{})
	w.bar.SetCovered(false)
	w.pass(time.Second)
	want(t, "still there", w.win.pins[a], at)
}

func TestPinnedCardsFollowTheBar(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"))
	a, b := w.pin("a", 100), w.pin("b", 200)
	w.looks(func(l *Look) { l.Top = true })
	want(t, "to the top", w.win.pins[a], Rect{104, 4 + 28 + Gap, 400, 200})
	want(t, "the other too", w.win.pins[b], Rect{104 + 400 + Gap, 4 + 28 + Gap, 400, 200})
	w.looks(func(l *Look) { l.Right = true })
	want(t, "as far from the TV on the other side", w.win.pins[a].X, 2996-100-400)
	w.apart("mirrored")
	w.bar.SetScreen(Rect{3000, 100, 1500, 900})
	w.pass(time.Second)
	want(t, "to another screen", w.win.pins[a], Rect{4496 - 100 - 400, 100 + 4 + 28 + Gap, 400, 200})
	w.apart("another screen")
	w.looks(func(l *Look) { l.Top, l.Right = false, false })
	w.bar.SetScreen(Rect{0, 0, 3000, 1700})
	w.pass(time.Second)
	want(t, "and back", w.win.pins[a], Rect{104, 1464, 400, 200})
}

func TestPinnedCardsFollowTheDot(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"))
	beside := func(l *Look) { l.Places = map[string]PluginPlace{"p": {BesideDot: true}} }
	w.looks(beside)
	a, b := w.pin("a", 1000), w.pin("b", 2000)
	w.away()
	w.looks(func(l *Look) { l.Folded = true })
	want(t, "at the dot", w.win.pins[a], Rect{4, 1664 - Gap - 200, 400, 200})
	want(t, "the second beside it", w.win.pins[b], Rect{4 + 400 + Gap, 1664 - Gap - 200, 400, 200})
	w.looks(func(l *Look) { l.Top, l.Right = true, true })
	want(t, "with it to another corner", w.win.pins[a], Rect{2996 - 400, 36 + Gap, 400, 200})
	want(t, "both", w.win.pins[b], Rect{2996 - 800 - Gap, 36 + Gap, 400, 200})
	w.looks(func(l *Look) { l.Top, l.Right, l.Folded = false, false, false })
	want(t, "back along the bar", []int{w.win.pins[a].X, w.win.pins[b].X}, []int{1004, 2004})
}

// at tells where items are, as the pages do: each 80 wide.
func (w *world) itemsAt(page string, x map[string]int) {
	places := map[string]Place{}
	for id, x := range x {
		places[id] = Place{x, 80}
	}
	w.bar.Placed(page, places)
	w.pass(time.Second)
}

func TestAPinnedCardPointsAtItsItem(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 1000, "b": 1090, "c": 1180})
	a := w.pin("a", 1000)
	want(t, "where its card was", w.win.pins[a], Rect{1004, 1459, 400, 208})
	want(t, "arrow", w.win.marks[a], Mark{Arrow: Arrow{"bottom", 40}})
	b := w.pin("b", 1090)
	want(t, "the first makes room, and still points", []any{w.win.pins[a].X, w.win.marks[a].Arrow.At}, []any{690, 354})
	want(t, "the second", []any{w.win.pins[b].X, w.win.marks[b].Arrow.At}, []any{1094, 40})
	c := w.pin("c", 1180)
	want(t, "no arrow reaches, so it says whose it is", []any{w.win.marks[c].Arrow, w.win.marks[c].Tag > 0}, []any{Arrow{}, true})
	want(t, "which makes it higher", w.win.pins[c].H, 200+w.win.marks[c].Tag)
	w.apart("three")
	w.itemsAt("bar", map[string]int{"a": 100, "b": 1090, "c": 2000})
	for id, s := range map[string]int{"a": a, "b": b, "c": c} {
		want(t, id+" goes with its item", []any{w.win.pins[s].X, w.win.marks[s]}, []any{map[string]int{"a": 104, "b": 1094, "c": 2004}[id], Mark{Arrow: Arrow{"bottom", 40}}})
	}
	w.itemsAt("bar", map[string]int{"b": 1090, "c": 2000})
	want(t, "behind +N", []any{w.win.marks[a].Arrow, w.win.marks[a].Tag > 0}, []any{Arrow{}, true})
	w.itemsAt("bar", map[string]int{"a": 100, "b": 1090, "c": 2000})
	w.looks(func(l *Look) { l.Top = true })
	want(t, "at the top", []any{w.win.pins[a], w.win.marks[a].Arrow}, []any{Rect{104, 32 + 1, 400, 208}, Arrow{"top", 40}})
	w.looks(func(l *Look) { l.Arrows = false })
	want(t, "where there are no arrows", w.win.marks[a].Tag > 0, true)
}

func TestAPinnedCardPointsAtTheStrip(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	w.looks(func(l *Look) { l.Arrows, l.Places = true, map[string]PluginPlace{"p": {BesideDot: true}} })
	w.itemsAt("bar", map[string]int{"a": 1000})
	a := w.pin("a", 1000)
	w.away()
	w.looks(func(l *Look) { l.Folded = true })
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.itemsAt("tip", map[string]int{"a": 20})
	x := w.win.tipAt.X + 20
	want(t, "at its item", []any{w.win.pins[a].X, w.win.marks[a]}, []any{x, Mark{Arrow: Arrow{"bottom", 40}}})
	w.looks(func(l *Look) { l.Folded = false })
	want(t, "and on the bar again", w.win.pins[a].X, 1004)
}

func TestACardAndItsItemLightUpTogether(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	w.itemsAt("bar", map[string]int{"a": 100})
	a := w.pin("a", 100)
	w.away()
	want(t, "nothing", []any{w.win.has, w.win.lit[a]}, []any{" ", false})
	w.x, w.y = 300, 1600
	w.pass(time.Second)
	want(t, "the item of the card", w.win.has, "bar a")
	w.away()
	want(t, "not anymore", w.win.has, " ")
	w.hovers("a", 100)
	want(t, "the card of the item", w.win.lit[a], true)
	w.away()
	want(t, "it neither", w.win.lit[a], false)
}

func TestPinningAtTheDot(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	w.looks(func(l *Look) { l.Folded, l.Places = true, map[string]PluginPlace{"p": {BesideDot: true}} })
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.x, w.y = w.win.tipAt.X+20, 1680
	w.pass(50 * time.Millisecond)
	w.bar.Over("tip", Spot{ID: "a", Text: "a", Topic: true, W: 80})
	w.pass(time.Second)
	c := w.win.card
	want(t, "its card has a pin", []any{c.Item, c.Pin}, []any{"a", true})
	w.bar.CardSize(c.Serial, c.Width, c.Height)
	want(t, "pinned", w.bar.TogglePin(c.Serial), true)
	w.away()
	w.pass(time.Minute)
	want(t, "it stays at the dot", w.win.pins[c.Serial], Rect{4, 1664 - Gap - 200, 400, 200})
	w.looks(func(l *Look) { l.Folded = false })
	want(t, "and when the bar opens", w.win.pins[c.Serial].W, 400)
	w.looks(func(l *Look) { l.Folded = true })
	want(t, "and folds again", w.win.pins[c.Serial], Rect{4, 1664 - Gap - 200, 400, 200})
}

func TestPinnedCardsOfOthersHideWithTheDot(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	a := w.pin("a", 100)
	w.away()
	w.looks(func(l *Look) { l.Folded = true })
	want(t, "not beside the dot", w.win.pins[a], Rect{})
	w.bar.CardSize(a, 300, 100)
	want(t, "also when its page wants another size", w.win.pins[a], Rect{})

	w.x, w.y = 20, 1680 // the dot, and then its strip
	w.pass(time.Second)
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.x = w.win.tipAt.X + 20
	w.pass(50 * time.Millisecond)
	w.bar.Over("tip", Spot{ID: "a", Text: "a", Topic: true, W: 80})
	w.pass(time.Second)
	want(t, "its card can be seen there, without a pin", []any{w.win.card.Renderer, w.win.card.Pin}, []any{"p/pin", false})
	w.bar.TogglePin(w.win.card.Serial)
	want(t, "nothing to click", len(w.win.pins), 1)

	w.looks(func(l *Look) { l.Folded = false })
	want(t, "back, as its page wants it", w.win.pins[a], Rect{104, 1564, 300, 100})
	want(t, "no second one", w.win.card, Card{})
}

func TestNoPinWithoutRoom(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"))
	a, b := w.pin("a", 10), w.pin("b", 500)
	w.away()
	w.bar.SetScreen(Rect{0, 0, 200, 90}) // for one, as small as it can be
	w.pass(time.Second)
	want(t, "the first", []bool{w.win.pins[a].W > 0, w.win.pins[b].W > 0}, []bool{true, false})
	w.y = 70
	w.x = 20
	w.pass(50 * time.Millisecond)
	w.bar.Over("bar", Spot{ID: "b", Text: "b", Topic: true, X: 10, W: 80})
	w.pass(time.Second)
	card := w.win.card
	want(t, "the card of a hidden one can open", card.Item, "b")
	w.bar.CardSize(card.Serial, 400, 200)
	want(t, "refused", w.bar.TogglePin(card.Serial), false)
	want(t, "the card stays", w.win.card.Serial, card.Serial)
	w.bar.SetScreen(Rect{0, 0, 3000, 1700})
	w.pass(time.Second)
	want(t, "both again", []int{w.win.pins[a].W, w.win.pins[b].W}, []int{400, 400})
	want(t, "no second one", w.win.card, Card{})
}

func TestPinnedCardsNeverOverlap(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"), drawn("d", "p/pin"), drawn("e", "p/pin"))
	w.looks(func(l *Look) { l.Places = map[string]PluginPlace{"p": {BesideDot: true}} })
	serials := []int{}
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		serials = append(serials, w.pin(id, 100+50*i))
		w.apart("pinned " + id)
	}
	w.away()
	for i, size := range [][2]int{{900, 300}, {2000, 800}, {500, 1600}, {9999, 9999}, {300, 300}} {
		w.bar.CardSize(serials[i], size[0], size[1])
		w.apart("grown")
	}
	for _, s := range []Rect{{0, 0, 1000, 700}, {0, 0, 640, 480}, {-1920, 50, 1920, 1080}, {0, 0, 3000, 1700}} {
		for range 2 {
			for _, f := range []func(*Look){func(l *Look) { l.Top = !l.Top }, func(l *Look) { l.Right = !l.Right }, func(l *Look) { l.Folded = !l.Folded }} {
				w.bar.SetScreen(s)
				w.looks(f)
				w.apart("moved")
			}
		}
	}
	for i, size := range []int{400, 400, 400, 400, 400} {
		w.bar.CardSize(serials[i], size, 200)
	}
	want(t, "room again: all are there as they want to be", len(w.win.pins), 5)
	for _, r := range w.win.pins {
		want(t, "size", []int{r.W, r.H}, []int{400, 200})
	}
	w.bar.TogglePin(serials[0])
	w.pass(time.Second)
	w.apart("one less")
}

func TestPinnedCardsGoWithTheirItem(t *testing.T) {
	for name, do := range map[string]func(*world){
		"removed":          func(w *world) { w.store.Delete("a") },
		"dismissed":        func(w *world) { w.bar.Dismiss("a") },
		"muted":            func(w *world) { w.bar.Mute("a", time.Time{}) },
		"another renderer": func(w *world) { w.put(drawn("a", "p/not")) },
		"no renderer":      func(w *world) { w.put(drawn("a", "")) },
		"out of time":      func(w *world) { w.pass(25 * time.Hour) },
	} {
		w := drawing(t, drawn("a", "p/pin"), topics.Topic{ID: "stays", Text: "b", Level: "urgent"})
		w.pin("a", 100)
		w.away()
		do(w)
		w.pass(time.Second)
		want(t, name, len(w.win.pins), 0)
	}
}

func TestAPinnedCardChangesWithItsItem(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	serial := w.pin("a", 100)
	w.away()
	v := drawn("a", "p/pin")
	v.Text = "a 2"
	w.put(v)
	w.pass(time.Second)
	want(t, "changed", w.win.changed, "a 2")
	if _, ok := w.win.pins[serial]; !ok {
		t.Error("it is another card")
	}
}

func TestActionsOfAPage(t *testing.T) {
	v := drawn("a", "p/pin")
	v.Actions = []topics.Action{{Name: "Open", URL: "https://x.test/1"}}
	w := drawing(t, v)
	w.hovers("a", 100)
	want(t, "also a single one", w.win.card.Buttons, "Open")
	w.bar.ClickAction(w.win.card.Serial, 0)
	w.pass(time.Second)
	want(t, "done", len(w.win.links), 1)
	want(t, "the card goes", w.win.card, Card{})
	w.away()
	serial := w.pin("a", 100)
	for _, n := range []int{0, 1, -1} {
		w.bar.ClickAction(serial, n)
	}
	w.pass(time.Second)
	want(t, "only the one there is", len(w.win.links), 2)
	want(t, "a pinned one stays", len(w.win.pins), 1)
}
