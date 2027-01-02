package bar

import (
	"slices"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// keeps records what is saved.
func (w *world) keeps(saved []SavedPin) *[]SavedPin {
	last := slices.Clone(saved)
	w.bar.KeepPins(saved, func(p []SavedPin) { last = p })
	return &last
}

func wide(l *Look) { l.Arrows = true }

func TestPinsAreThereAfterARestart(t *testing.T) {
	items := []topics.Topic{drawn("a", "p/pin"), drawn("b", "p/pin"), drawn("c", "p/pin")}
	at := map[string]int{"a": 1000, "b": 1090, "c": 2400}
	w := drawing(t, items...)
	saved := w.keeps(nil)
	w.looks(wide)
	w.itemsAt("bar", at)
	a, b := w.pin("a", 1000), w.pin("b", 1090)
	w.away()
	w.drags(a, "r", 70, 0)
	w.drags(b, "ra", 50, -40)
	c := w.pin("c", 2400)
	w.away()
	was := []Rect{w.win.pins[a], w.win.pins[b], w.win.pins[c]}

	again := drawing(t, items...)
	after := again.keeps(*saved)
	again.looks(wide)
	again.itemsAt("bar", at)
	got := []Rect{}
	for _, p := range again.bar.pins {
		got = append(got, again.win.pins[p.card.Serial])
	}
	want(t, "the same places and sizes", got, was)
	want(t, "no card in front", again.win.card, Card{})
	want(t, "nothing new to save", *after, *saved)
	first := again.bar.pins[0].card.Serial
	again.bar.CardSize(first, 300, 300)
	again.pass(time.Second)
	want(t, "its page has no say", again.win.pins[first], was[0])
	third := again.bar.pins[2].card.Serial
	again.bar.CardSize(third, 300, 100)
	again.pass(time.Second)
	want(t, "but in one that the user didn't resize", again.win.pins[third].W, 300)
}

func TestWhatIsSaved(t *testing.T) {
	w := drawing(t, drawn("a", "p/pin"), drawn("b", "p/pin"))
	saved := w.keeps(nil)
	w.itemsAt("bar", map[string]int{"a": 100, "b": 2000})
	a := w.pin("a", 100)
	w.pass(time.Second)
	want(t, "a pin", *saved, []SavedPin{{Item: "a", Renderer: "p/pin"}})
	w.bar.GrabPin(a, "r")
	w.x += 50
	w.pass(time.Second)
	want(t, "not while it is dragged", (*saved)[0].W, 0)
	w.bar.DropPin()
	w.pass(time.Second)
	want(t, "its size", []int{(*saved)[0].W, (*saved)[0].H}, []int{450, 200})
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "also while the bar is hidden", len(*saved), 1)
	w.bar.Toggle()
	w.pass(time.Second)
	w.bar.TogglePin(a)
	w.pass(time.Second)
	want(t, "unpinned", len(*saved), 0)
}

func TestPinsThatCannotComeBack(t *testing.T) {
	w := drawing(t, drawn("other", "p/not"), drawn("a", "p/pin"), drawn("later", "gone/x"))
	pins := []SavedPin{{Item: "no such item", Renderer: "p/pin"}, {Item: "other", Renderer: "p/pin"}, {Item: "later", Renderer: "gone/x", W: 300, H: 200}, {Item: "a", Renderer: "p/pin"}}
	saved := w.keeps(pins)
	w.bar.Changed()
	w.pass(time.Second)
	want(t, "only what is there", len(w.win.pins), 1)
	want(t, "one waits for its plugin", *saved, []SavedPin{pins[3], pins[2]})
}

func TestPinsOfRowsComeBack(t *testing.T) {
	w := drawing(t)
	if err := w.store.PutItem("lab", topics.Item{ID: "two", Text: "2", Renderer: "p/pin"}); err != nil {
		t.Fatal(err)
	}
	w.keeps([]SavedPin{{Topic: "lab", Item: "two", Renderer: "p/pin"}})
	w.pass(time.Second)
	want(t, "pinned", []any{len(w.win.pins), w.bar.pins[0].card.Text}, []any{1, "2"})
}
