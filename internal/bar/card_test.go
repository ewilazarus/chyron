package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

func TestTheCardOfATopic(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", Detail: "more"})
	w.put(link)
	w.pass(time.Second)
	w.x, w.y = 110, 1680
	w.pass(100 * time.Millisecond)
	w.bar.Over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 100, W: 80})
	w.pass(200 * time.Millisecond)
	want(t, "too soon", w.win.card.Detail, "")
	w.pass(300 * time.Millisecond)
	want(t, "card", w.win.card.Detail, "more")
	w.bar.CardSize(w.win.card.Serial, 200, 60)
	want(t, "place", w.win.cardAt, Rect{104, 1604, 200, 60})
	want(t, "reading is not seeing", w.bar.IsNew("a"), true)

	w.bar.Over("bar", Spot{ID: "log", Text: "Log", Topic: true, X: 200, W: 80})
	w.pass(100 * time.Millisecond)
	want(t, "only crossing it", w.win.card.Detail, "more")
	w.pass(100 * time.Millisecond)
	want(t, "no detail, but an age", w.win.card.Detail == "" && w.win.card.Since > 0, true)
	w.bar.Over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 100, W: 80})
	w.pass(200 * time.Millisecond)
	want(t, "back soon", w.win.card.Detail, "more")
	w.bar.Click("a", "", 100)
	w.pass(2 * time.Second)
	want(t, "after a click", w.win.card.Detail, "")
}

func TestTheCardWithTheTVOnTheRight(t *testing.T) {
	w := start(t)
	w.bar.SetLook(Look{Right: true, Top: true, Height: 32, Margin: 4, TextSize: 13.5})
	w.put(topics.Topic{ID: "a", Text: "A", Detail: "more"})
	w.pass(time.Second)
	w.x, w.y = 2900, 10
	w.pass(100 * time.Millisecond)
	w.bar.Over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 2800, W: 100})
	w.pass(time.Second)
	w.bar.CardSize(w.win.card.Serial, 200, 60)
	want(t, "place", w.win.cardAt, Rect{2704, 36, 200, 60})
	w.bar.Over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 2700, W: 200}) // it has grown to the left
	w.pass(100 * time.Millisecond)
	want(t, "after it has grown", w.win.cardAt, Rect{2704, 36, 200, 60})
}

func TestTheCardsOfRows(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "prs", Text: "PRs", Detail: "all", Items: []topics.Item{{Text: "one", Detail: "first", Level: "warn"}, {Text: "two", Detail: "second"}}})
	w.pass(time.Second)
	w.bar.Click("prs", "", 100)
	l := w.win.list
	w.x, w.y = l.X+10, l.Y+10
	w.pass(100 * time.Millisecond)
	w.bar.Over("list", Spot{ID: "prs", Text: "one", Y: 5})
	w.pass(time.Second)
	want(t, "card", w.win.card.Detail+w.win.card.Level, "firstwarn")
	w.bar.CardSize(w.win.card.Serial, 200, 30)
	want(t, "beside the list", w.win.cardAt, Rect{l.X + l.W + Gap, l.Y + 5, 200, 30})
	w.bar.Over("list", Spot{ID: "prs", Text: "two", Index: 1, Y: 39})
	w.pass(200 * time.Millisecond)
	want(t, "the next one soon", w.win.card.Detail, "second")
	w.bar.CardSize(w.win.card.Serial, 200, 70)
	want(t, "not below the list", w.win.cardAt.Y+70, l.Y+l.H)
	w.x, w.y = 500, 100
	w.pass(2 * time.Second)
	want(t, "gone with the pointer", w.win.card.Detail, "")
}

func TestTheCardGoesWhereThereIsRoom(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "prs", Text: "PRs", Items: []topics.Item{{Text: "one", Detail: "first"}}})
	w.pass(time.Second)
	w.bar.Click("prs", "", 2900)
	l := w.win.list
	w.x, w.y = l.X+10, l.Y+10
	w.pass(100 * time.Millisecond)
	w.bar.Over("list", Spot{ID: "prs", Text: "one", Y: 5})
	w.pass(time.Second)
	w.bar.CardSize(w.win.card.Serial, 200, 30)
	want(t, "left of the list", w.win.cardAt.X, l.X-Gap-200)
}

func TestEveryItemHasItsDetailOnTheCard(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", Detail: "38 s"})
	w.put(topics.Topic{ID: "prs", Text: "PRs", Items: []topics.Item{{Text: "one", Detail: "2 comments"}, {Text: "two", Detail: "took 4 min", Actions: both}}})
	w.pass(time.Second)
	w.x, w.y = 110, 1680
	over := func(page string, s Spot) string {
		w.pass(100 * time.Millisecond)
		w.bar.Over(page, s)
		w.pass(time.Second)
		return w.win.card.Detail
	}
	want(t, "on the bar", over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 100, W: 80}), "38 s")
	over("bar", Spot{ID: "prs", Text: "PRs", Topic: true, X: 200, W: 80})
	want(t, "a topic has no card", w.win.card, Card{})
	w.bar.Click("prs", "", 100)
	w.x, w.y = w.win.list.X+10, w.win.list.Y+10
	want(t, "in a list", over("list", Spot{ID: "prs", Text: "one", Y: 5}), "2 comments")
	want(t, "with buttons", over("list", Spot{ID: "prs", Text: "two", Index: 1, Y: 39}), "took 4 min")
}

func TestTheArrowPointsAtTheItem(t *testing.T) {
	for name, c := range map[string]struct {
		top, right bool
		spot       Spot
		w          int
		wantAt     Rect
		wantArrow  Arrow
	}{
		"above, a wide card":   {false, false, Spot{X: 100, W: 80}, 200, Rect{104, 1599, 200, 68}, Arrow{"bottom", 40}},
		"above, a small card":  {false, false, Spot{X: 100, W: 280}, 90, Rect{104, 1599, 90, 68}, Arrow{"bottom", 45}},
		"above, a tiny item":   {false, false, Spot{X: 100, W: 20}, 200, Rect{104, 1599, 200, 68}, Arrow{"bottom", 18}},
		"below, on the right":  {true, true, Spot{X: 2800, W: 100}, 200, Rect{2704, 33, 200, 68}, Arrow{"top", 150}},
		"no room at the right": {false, false, Spot{X: 2900, W: 80}, 300, Rect{}, Arrow{"bottom", 300}},
	} {
		w := start(t)
		look := Look{Top: c.top, Right: c.right, Arrows: true, Height: 32, Margin: 4, TextSize: 13.5}
		w.bar.SetLook(look)
		w.put(topics.Topic{ID: "a", Text: "A", Detail: "more"})
		w.pass(time.Second)
		w.x, w.y = 110, 1680
		if c.top {
			w.y = 10
		}
		w.pass(100 * time.Millisecond)
		c.spot.ID, c.spot.Text, c.spot.Topic = "a", "A", true
		w.bar.Over("bar", c.spot)
		w.pass(time.Second)
		w.bar.CardSize(w.win.card.Serial, c.w, 60)
		if c.wantAt == (Rect{}) { // only that the arrow is still at the item
			at := w.win.cardAt.X + w.win.arrow.At
			want(t, name, at >= 4+c.spot.X && at <= 4+c.spot.X+c.spot.W, true)
			continue
		}
		want(t, name, w.win.cardAt, c.wantAt)
		want(t, name, w.win.arrow, c.wantArrow)
	}
}

func TestTheArrowBesideAList(t *testing.T) {
	for x, side := range map[int]string{100: "left", 2900: "right"} {
		w := start(t)
		w.bar.SetLook(Look{Arrows: true, Height: 32, Margin: 4, TextSize: 13.5})
		w.put(topics.Topic{ID: "prs", Text: "PRs", Items: []topics.Item{{Text: "one", Detail: "first"}, {Text: "two", Detail: "second"}}})
		w.pass(time.Second)
		w.bar.Click("prs", "", x)
		l := w.win.list
		w.x, w.y = l.X+10, l.Y+10
		w.pass(100 * time.Millisecond)
		w.bar.Over("list", Spot{ID: "prs", Text: "two", Index: 1, Y: 39})
		w.pass(time.Second)
		w.bar.CardSize(w.win.card.Serial, 200, 60)
		want(t, "side", w.win.arrow.Side, side)
		want(t, "at the middle of the row", w.win.cardAt.Y+w.win.arrow.At, l.Y+39+RowHeight(Look{TextSize: 13.5})/2)
		want(t, "width, with the arrow", w.win.cardAt.W, 208)
		if edge := map[string]int{"left": w.win.cardAt.X - 1, "right": w.win.cardAt.X + 208 + 1 - l.W}[side]; side == "left" && edge != l.X+l.W || side == "right" && edge+l.W != l.X {
			t.Errorf("%s: list at %v, card at %v", side, l, w.win.cardAt)
		}
	}
}

func TestTheCardSaysWhatIsStale(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", StaleAfter: 60})
	w.put(topics.Topic{ID: "prs", Text: "PRs", Items: []topics.Item{{Text: "one", StaleAfter: 60}, {Text: "two"}}})
	w.x, w.y = 110, 1680
	over := func(page string, s Spot) bool {
		w.pass(100 * time.Millisecond)
		w.bar.Over(page, s)
		w.pass(time.Second)
		return w.win.card.Stale
	}
	want(t, "at first", over("bar", Spot{ID: "a", Text: "A", Topic: true, X: 100, W: 80}), false)
	w.pass(time.Minute)
	want(t, "after a minute", w.win.card.Stale, true)
	w.bar.Click("prs", "", 100)
	w.x, w.y = w.win.list.X+10, w.win.list.Y+10
	want(t, "a row", over("list", Spot{ID: "prs", Text: "one", Y: 5}), true)
	want(t, "another row", over("list", Spot{ID: "prs", Text: "two", Index: 1, Y: 39}), false)
}
