package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

var (
	both   = []topics.Action{{Name: "Agent", Run: "open agent"}, {Name: "PR", URL: "https://x.test/pr"}}
	review = topics.Topic{ID: "review", Text: "Review done", Actions: both}
)

// rest leaves the pointer on something until its card is there, and measures that.
func (w *world) rest(page string, s Spot, x, y int) Card {
	w.x, w.y = x, y
	w.pass(50 * time.Millisecond)
	w.bar.Over(page, s)
	w.pass(500 * time.Millisecond)
	if w.win.card.Serial > 0 {
		w.bar.CardSize(w.win.card.Serial, 200, 60)
	}
	return w.win.card
}

func TestActionsOfAnItem(t *testing.T) {
	w := start(t)
	w.put(review)
	w.put(topics.Topic{ID: "one", Text: "One", Actions: both[:1]})
	w.pass(time.Second)
	want(t, "what a click does needs no button", w.rest("bar", Spot{ID: "one", Text: "One", Topic: true, X: 200, W: 80}, 210, 1680).Buttons, "")
	at := Spot{ID: "review", Text: "Review done", Topic: true, X: 100, W: 80}
	card := w.rest("bar", at, 110, 1680)
	want(t, "buttons", card.Buttons, "Agent\nPR")

	w.bar.Over("bar", Spot{})
	w.x, w.y = w.win.cardAt.X+20, w.win.cardAt.Y+30
	w.pass(5 * time.Second)
	want(t, "the pointer can go there", w.win.card.Buttons, "Agent\nPR")
	want(t, "its item is still marked", w.win.has, "bar Review done")
	want(t, "and the page knows", w.win.onCard, [2]int{20, 30})
	w.bar.ClickAction(card.Serial-1, 1)
	want(t, "not what was shown", len(w.win.links), 0)
	w.bar.ClickAction(card.Serial, 1)
	want(t, "links", w.win.links, "[https://x.test/pr]")
	want(t, "runs", len(w.win.runs), 0)
	want(t, "seen", w.bar.IsNew("review"), false)
	want(t, "the card goes", w.win.cardAt, Rect{})

	w.bar.Click("review", "", 100)
	want(t, "a click does the first", w.win.runs, "[review: open agent]")

	w.rest("bar", Spot{}, 500, 100)
	w.rest("bar", at, 110, 1680)
	w.x, w.y = 500, 100
	w.bar.Over("bar", Spot{})
	w.pass(200 * time.Millisecond)
	want(t, "the pointer may be on its way", w.win.card.Buttons, "Agent\nPR")
	w.pass(300 * time.Millisecond)
	want(t, "gone with it", w.win.card.Buttons, "")
	want(t, "and the mark", w.win.has, " ")
}

func TestUrgentTopicsWithActionsStay(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "u", Text: "Help", Level: "urgent", Actions: both})
	w.pass(time.Second)
	w.bar.Click("u", "", 100)
	want(t, "topics", len(w.store.Views()), 1)
	want(t, "seen", w.bar.IsNew("u"), false)
}

func TestActionsOfARow(t *testing.T) {
	w := start(t)
	if err := w.store.PutItem("prs", topics.Item{ID: "1", Text: "one", Actions: both}); err != nil {
		t.Fatal(err)
	}
	if err := w.store.PutItem("prs", topics.Item{ID: "2", Text: "two", Actions: both, StaleAfter: 60}); err != nil {
		t.Fatal(err)
	}
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	l := w.win.list
	card := w.rest("list", Spot{ID: "prs", Text: "two", Index: 1, Y: 39}, l.X+10, l.Y+45)
	want(t, "buttons", card.Buttons, "Agent\nPR")
	w.x, w.y = w.win.cardAt.X+20, w.win.cardAt.Y+30
	w.bar.Over("list", Spot{})
	w.pass(2 * time.Minute)
	want(t, "the list stays while the pointer is on the card", w.win.list, l)
	want(t, "stale", w.win.card.Stale, true)
	w.bar.ClickAction(w.win.card.Serial, 1)
	want(t, "links", w.win.links, "[https://x.test/pr]")
	v := w.store.Views()[0]
	want(t, "new rows", v.NewItems, "[0]")
}
