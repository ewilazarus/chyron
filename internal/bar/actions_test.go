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

func TestActionsOfATopic(t *testing.T) {
	w := start(t)
	w.put(review)
	w.put(topics.Topic{ID: "one", Text: "One", Actions: both[:1]})
	w.pass(time.Second)
	cells := w.win.frames[0].Topics
	want(t, "buttons", cells[0].Buttons, "Agent\nPR")
	want(t, "what a click does needs no button", cells[1].Buttons, "")

	w.bar.ClickAction(Row{ID: "review", Text: "an older text", Buttons: "Agent\nPR"}, 1, false)
	want(t, "not what was shown", len(w.win.links), 0)
	w.bar.ClickAction(Row{ID: "review", Text: "Review done", Buttons: "Agent\nPR"}, 1, false)
	want(t, "links", w.win.links, "[https://x.test/pr]")
	want(t, "runs", len(w.win.runs), 0)
	want(t, "seen", w.bar.IsNew("review"), false)

	w.bar.Click("review", "", 100)
	want(t, "a click does the first", w.win.runs, "[review: open agent]")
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
	w.put(topics.Topic{ID: "prs", Text: "PRs", Items: []topics.Item{{Text: "one", Actions: both}, {Text: "two", Actions: both}}})
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	want(t, "buttons", w.win.rows[1].Buttons, "Agent\nPR")
	w.bar.ClickAction(w.win.rows[1], 1, true)
	want(t, "links", w.win.links, "[https://x.test/pr]")
	v := w.store.Views()[0]
	want(t, "new rows", v.NewItems, "[0]")
}

func TestActionsOfAnItemInATopic(t *testing.T) {
	w := start(t)
	if err := w.store.PutTopic("prs", "PRs", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.store.PutItem("prs", topics.Item{ID: "1", Text: "one", Actions: both, StaleAfter: 60}); err != nil {
		t.Fatal(err)
	}
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	want(t, "buttons", w.win.rows[0].Buttons, "Agent\nPR")
	w.pass(2 * time.Minute)
	w.bar.Click("prs", "", 0)
	want(t, "stale", w.win.rows[0].Stale, true)
	w.bar.ClickAction(w.win.rows[0], 0, true)
	want(t, "runs", w.win.runs, "[prs: open agent]")
	want(t, "seen, by its id", w.bar.IsNew("prs"), false)
}
