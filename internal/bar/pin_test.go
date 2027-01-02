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

func TestPinnedCardsJoin(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 1000, "b": 1090, "c": 2500})
	a := w.pin("a", 1000)
	want(t, "alone it is a usual card", []any{w.win.pins[a], w.win.marks[a]}, []any{Rect{1004, 1459, 400, 208}, Mark{Side: "bottom", At: []int{40}}})
	b, c := w.pin("b", 1090), w.pin("c", 2500)
	// the middles of the items are 1044 and 1134: the pack starts at the mean of 1044-200 and 1134-600
	want(t, "the first", []any{w.win.pins[a], w.win.marks[a]}, []any{Rect{689, 1432, 400, 235}, Mark{Side: "bottom", At: []int{355}, Tag: 27, Right: true}})
	want(t, "the second, whose arrow is below it", []any{w.win.pins[b], w.win.marks[b]}, []any{Rect{1089, 1432, 400, 235}, Mark{Side: "bottom", At: []int{45}, Tag: 27, Left: true}})
	want(t, "far away", []any{w.win.pins[c].X, w.win.marks[c].Tag}, []any{2504, 0})
	w.itemsAt("bar", map[string]int{"a": 1000, "b": 1400, "c": 1500})
	want(t, "others join", []any{w.win.marks[a].Right, w.win.marks[b].Left, w.win.marks[b].Right, w.win.marks[c].Left}, []any{true, true, true, true})
	w.itemsAt("bar", map[string]int{"a": 100, "b": 1100, "c": 2100})
	want(t, "and come apart", []int{w.win.pins[a].X, w.win.pins[b].X, w.win.pins[c].X}, []int{104, 1104, 2104})
}

func TestAnArrowBelowAnotherCard(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 20, "b": 110})
	a, b := w.pin("a", 20), w.pin("b", 110)
	want(t, "both are below the first", w.win.marks[a].At, []int{60, 150})
	want(t, "none below the second", []any{len(w.win.marks[b].At), w.win.marks[b].Side, w.win.pins[b].H == w.win.pins[a].H}, []any{0, "bottom", true})
	w.itemsAt("bar", map[string]int{"a": 20, "b": 360})
	want(t, "on the line between them, each draws a half", []any{w.win.marks[a].At, w.win.marks[b].At}, []any{[]int{60, 400}, []int{0}})
}

// drags moves an edge of a pinned card.
func (w *world) drags(serial int, edges string, dx, dy int) {
	w.pass(time.Second)
	w.bar.GrabPin(serial, edges)
	w.x, w.y = w.x+dx, w.y+dy
	w.pass(time.Second)
	w.bar.DropPin()
	w.pass(time.Second)
}

func TestResizingACard(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 1000})
	a := w.pin("a", 1000)
	w.away()
	w.drags(a, "ra", 100, -50)
	want(t, "the corner", w.win.pins[a], Rect{1004, 1409, 500, 258})
	w.drags(a, "l", -60, -50)
	want(t, "the other side, without the height", w.win.pins[a], Rect{944, 1409, 560, 258})
	w.bar.CardSize(a, 300, 300)
	want(t, "its page has no say anymore", w.win.pins[a], Rect{944, 1409, 560, 258})
	w.drags(a, "r", -5000, 0)
	want(t, "not away from its arrow", w.win.pins[a].W, 120)
	w.drags(a, "ra", 9999, 9999)
	want(t, "to the edge of the screen, and not too low", []int{w.win.pins[a].X + w.win.pins[a].W, w.win.pins[a].H}, []int{2996, 48})
	w.drags(a, "a", 0, -9999)
	want(t, "not above the screen", w.win.pins[a].Y, 4)
	w.drags(a, "r", -1000, 0)
	w.itemsAt("bar", map[string]int{"a": 1100})
	want(t, "it goes with its item", w.win.pins[a].X, 1044)
	w.looks(func(l *Look) { l.Top = true })
	high := w.win.pins[a].H
	w.drags(a, "a", 0, -100)
	want(t, "at the top, the lower edge moves", []int{w.win.pins[a].Y, w.win.pins[a].H}, []int{33, high - 100})
}

func TestResizingAPack(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin"), drawn("far", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 1000, "b": 1090, "c": 1180, "far": 2400})
	a, b, c, far := w.pin("a", 1000), w.pin("b", 1090), w.pin("c", 1180), w.pin("far", 2400)
	w.away()
	x := w.win.pins[a].X
	widths := func() []int { return []int{w.win.pins[a].W, w.win.pins[b].W, w.win.pins[c].W} }
	together := func(when string) {
		t.Helper()
		p, q, r := w.win.pins[a], w.win.pins[b], w.win.pins[c]
		want(t, when+": no gap", []int{q.X, r.X}, []int{p.X + p.W, q.X + q.W})
		want(t, when+": one height", []int{q.H, r.H, q.Y, r.Y}, []int{p.H, p.H, p.Y, p.Y})
	}
	w.drags(b, "a", 0, -80)
	want(t, "the height is for all", w.win.pins[c].H, 200+80+27+8)
	want(t, "but not of other packs", w.win.pins[far].H, 208)
	together("higher")
	w.drags(a, "r", 100, 0)
	want(t, "the line between two", widths(), []int{500, 300, 400})
	w.drags(b, "l", -100, 0)
	want(t, "is the same from the other side", widths(), []int{400, 400, 400})
	w.drags(b, "r", 9999, 0)
	want(t, "none gets too narrow", widths(), []int{400, 680, 120})
	w.drags(c, "l", -280, 0)
	want(t, "back", []any{widths(), w.win.pins[a].X}, []any{[]int{400, 400, 400}, x})
	w.drags(c, "r", -300, 0)
	want(t, "the end is for all", []any{widths(), w.win.pins[a].X}, []any{[]int{300, 300, 300}, x})
	together("narrower")
	w.drags(a, "l", -90, 0)
	want(t, "the other end", []any{widths(), w.win.pins[a].X}, []any{[]int{330, 330, 330}, x - 90})
	w.drags(c, "r", 9999, 0)
	want(t, "up to the next one", w.win.pins[c].X+w.win.pins[c].W, w.win.pins[far].X-Gap)
	together("wide")
	w.apart("wide")
	w.drags(c, "ra", -9999, 9999)
	together("as small as it gets")
	if got := widths(); got[0] < 120 || got[1] < 120 || got[2] < 120 {
		t.Error("too narrow:", got)
	}
	w.bar.GrabPin(b, "r")
	w.store.Delete("b")
	w.pass(time.Second)
	w.x += 50
	w.pass(time.Second)
	want(t, "gone while it was dragged", len(w.win.pins), 3)
	w.apart("one less")
}

func TestPinnedCardsAreBehindAnother(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", ""))
	w.pin("a", 100)
	w.away()
	want(t, "alone", w.win.dimmed, false)
	w.hovers("b", 300)
	w.bar.CardSize(w.win.card.Serial, 200, 60)
	w.pass(time.Second)
	want(t, "behind", w.win.dimmed, true)
	w.away()
	want(t, "alone again", w.win.dimmed, false)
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
	a, b := w.pin("a", 100), w.pin("b", 1500)
	w.looks(func(l *Look) { l.Top = true })
	want(t, "to the top", w.win.pins[a], Rect{104, 4 + 28 + Gap, 400, 200})
	want(t, "the other too", w.win.pins[b], Rect{1504, 4 + 28 + Gap, 400, 200})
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
	want(t, "at the dot", w.win.pins[a], Rect{4, 1664 - Gap - 227, 400, 227})
	want(t, "the second joins it", w.win.pins[b], Rect{4 + 400, 1664 - Gap - 227, 400, 227})
	w.looks(func(l *Look) { l.Top, l.Right = true, true })
	w.bar.TipSize(w.win.tip.Serial, 300, 28, false, nil)
	w.itemsAt("tip", map[string]int{"a": 150, "b": 20})
	want(t, "with it to another corner, mirrored", w.win.pins[a], Rect{w.win.tipAt.X + 230 - 400, 36 + Gap, 400, 227})
	want(t, "both", w.win.pins[b], Rect{w.win.tipAt.X + 230 - 800, 36 + Gap, 400, 227})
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

func TestAPinnedCardWithoutAnArrowOfItsOwn(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"))
	w.looks(func(l *Look) { l.Arrows = true })
	w.itemsAt("bar", map[string]int{"a": 1000})
	a := w.pin("a", 1000)
	w.itemsAt("bar", map[string]int{"+": 2800})
	want(t, "behind +N", []any{w.win.marks[a].Tag, w.win.pins[a].X + w.win.marks[a].At[0]}, []any{27, 4 + 2800 + 40})
	w.itemsAt("bar", map[string]int{"a": 1000})
	w.looks(func(l *Look) { l.Top = true })
	want(t, "at the top", []any{w.win.pins[a], w.win.marks[a]}, []any{Rect{1004, 32 + 1, 400, 208}, Mark{Side: "top", At: []int{40}, Top: true}})
	w.looks(func(l *Look) { l.Arrows = false })
	want(t, "where there are no arrows", w.win.marks[a], Mark{Tag: 27, Top: true})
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
	want(t, "at its item", []any{w.win.pins[a].X, w.win.marks[a]}, []any{x, Mark{Side: "bottom", At: []int{40}, Fixed: "l"}})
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
		want(t, "size", []int{r.W, r.H}, []int{400, 227})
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
