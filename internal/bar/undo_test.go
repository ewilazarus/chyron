package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

func undoWorld(t *testing.T) *world {
	w := start(t)
	w.put(link)
	w.put(list)
	w.put(topics.Topic{ID: "end", Text: "End"})
	w.pass(time.Second)
	return w
}

func (w *world) cell(id string) Cell {
	for _, c := range w.win.frames[len(w.win.frames)-1].Topics {
		if c.ID == id {
			return c
		}
	}
	return Cell{}
}

func (w *world) over(page string, s Spot) { w.bar.Over(page, s); w.pass(50 * time.Millisecond) }

func TestUndoADismissedItem(t *testing.T) {
	w := undoWorld(t)
	w.bar.Dismiss("log")
	w.pass(3 * time.Second)
	want(t, "in its place", w.win.texts(), "Undo, 2 PRs, End")
	w.bar.Click("log", "https://x.test/log", 0)
	w.pass(50 * time.Millisecond)
	want(t, "back", w.win.texts(), "Log, 2 PRs, End")
	want(t, "new as it was, but it doesn't glow", []bool{w.cell("log").New, w.cell("log").Arrived}, []bool{true, false})
	want(t, "and not opened", len(w.win.links), 0)

	w.bar.Dismiss("log")
	w.pass(undoFor + 50*time.Millisecond)
	want(t, "too late", w.win.texts(), "2 PRs, End")

	w.bar.Dismiss("end")
	w.pass(time.Second)
	w.put(topics.Topic{ID: "end", Text: "News"})
	w.pass(time.Second)
	want(t, "came back by itself", w.win.texts(), "2 PRs, News")
}

func TestUndoADismissedTopic(t *testing.T) {
	w := undoWorld(t)
	w.bar.Click("prs", "", 90)
	w.bar.ClickRow(w.win.rows[0]) // seen
	w.bar.Dismiss("prs")
	w.x, w.y = 110, 1680
	w.pass(50 * time.Millisecond)
	w.over("bar", Spot{ID: "prs", Text: "2 PRs", Topic: true, X: 100, W: 80})
	w.pass(20 * time.Second)
	want(t, "it waits for the pointer", w.win.texts(), "Log, Undo, End")
	want(t, "without a list or a card", []any{w.bar.open, w.win.card}, []any{"", Card{}})
	w.bar.Click("prs", "", 100)
	w.pass(time.Second)
	want(t, "back", w.win.texts(), "Log, 2 PRs, End")
	want(t, "only what was new is new", w.cell("prs").Rows, "0i")
	want(t, "that click opens nothing", w.bar.open, "")
	want(t, "nor glows", w.cell("prs").Grew || w.cell("prs").Arrived, false)

	w.bar.Dismiss("prs")
	w.x, w.y = 500, 100
	w.over("bar", Spot{})
	w.pass(undoFor + 100*time.Millisecond)
	want(t, "gone", w.win.texts(), "Log, End")
}

func TestUndoRows(t *testing.T) {
	w := undoWorld(t)
	w.bar.Click("prs", "", 90)
	w.x, w.y = w.win.list.X+5, w.win.list.Y+w.win.list.H-5
	rows := func() (out []string) {
		for _, r := range w.win.rows {
			if r.Undo {
				r.Text = "Undo"
			}
			out = append(out, r.Text)
		}
		return
	}
	w.bar.DismissRow(w.win.rows[1])
	w.pass(time.Second)
	want(t, "the second", rows(), []string{"one", "Undo"})
	w.bar.DismissRow(w.win.rows[0])
	w.pass(time.Second)
	want(t, "both", rows(), []string{"Undo", "Undo"})
	want(t, "the topic stays for them", w.win.texts(), "Log, 2 PRs, End")
	w.bar.ClickRow(w.win.rows[1])
	w.pass(50 * time.Millisecond)
	want(t, "one is back", rows(), []string{"Undo", "two"})
	want(t, "and new", w.cell("prs").Rows, "i")
	w.pass(undoFor)
	want(t, "the other one went", rows(), []string{"two"})

	w.bar.DismissRow(w.win.rows[0])
	w.x, w.y = 500, 100
	w.pass(time.Second)
	w.pass(2 * time.Second)
	want(t, "closed list", w.win.texts(), "Log, 2 PRs, End")
	w.pass(2 * time.Second)
	want(t, "the last one takes the topic with it", w.win.texts(), "Log, End")

	w = undoWorld(t)
	w.bar.Click("prs", "", 90)
	w.bar.DismissRow(w.win.rows[0])
	w.bar.Mute("prs", time.Time{})
	w.pass(50 * time.Millisecond)
	want(t, "muted", w.win.texts(), "Log, End")
}

func TestTheBarStaysForAnUndo(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	w.bar.Dismiss("log")
	w.pass(time.Second)
	want(t, "there", w.win.bar != Rect{}, true)
	w.pass(undoFor)
	want(t, "gone", w.win.bar, Rect{})
}

func TestDismissAllSeen(t *testing.T) {
	w := undoWorld(t)
	sweep := func() {
		w.bar.DismissSeen()
		w.pass(50 * time.Millisecond)
	}
	w.bar.DismissSeen()
	want(t, "nothing was seen", []any{w.bar.UndoSeen(), w.win.undo == 0}, []any{false, true})
	w.store.Seen("log")
	w.bar.Click("prs", "", 90)
	w.bar.ClickRow(w.win.rows[0])
	w.pass(time.Second)
	sweep()
	want(t, "what is new", w.win.texts(), "2 PRs, End")
	want(t, "also in a topic", w.cell("prs").Rows, "i")
	want(t, "the page is told", []any{w.win.frames[len(w.win.frames)-1].Swept, w.win.undo}, []any{true, sweptFor})
	want(t, "a click that was meant to fold", w.bar.UndoSeen(), true)
	w.pass(time.Second)
	want(t, "does nothing", w.win.texts(), "2 PRs, End")
	want(t, "a click", w.bar.UndoSeen(), true)
	w.pass(50 * time.Millisecond)
	want(t, "all back", w.win.texts(), "Log, 2 PRs, End")
	want(t, "and still seen", []any{w.cell("log").New, w.cell("prs").Rows, w.win.undo < 0}, []any{false, "0i", true})
	want(t, "the next click folds", w.bar.UndoSeen(), false)

	sweep()
	w.x, w.y = 10, 1680 // the TV
	w.pass(10 * time.Second)
	want(t, "waits for the pointer", []any{w.win.undoHeld, w.win.undo > 3*time.Second}, []any{true, true})
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5, Folded: true})
	w.x, w.y = 500, 100
	w.pass(time.Second)
	want(t, "goes on in the dot", []any{w.win.undoHeld, w.win.undo > 0}, []any{false, true})
	w.pass(sweptFor)
	want(t, "over", []any{w.win.undo < 0, w.bar.UndoSeen()}, []any{true, false})

	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.store.SeenAll()
	sweep()
	want(t, "an empty bar stays for it", []any{w.win.texts(), w.win.bar != Rect{}}, []any{"", true})
	w.pass(sweptFor)
	want(t, "and goes", w.win.bar, Rect{})
}

func TestASweepBesideASingleUndo(t *testing.T) {
	w := undoWorld(t)
	w.store.Seen("log")
	w.bar.Dismiss("end")
	w.bar.DismissSeen()
	w.pass(50 * time.Millisecond)
	want(t, "both", w.win.texts(), "2 PRs, Undo")
	w.bar.Click("end", "", 0)
	w.pass(50 * time.Millisecond)
	want(t, "the single one", w.win.texts(), "2 PRs, End")
}

func TestUndoBesideTheDot(t *testing.T) {
	w := undoWorld(t)
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5, Folded: true})
	w.pass(time.Second)
	w.bar.Dismiss("log")
	w.pass(time.Second)
	want(t, "there", w.bar.tip != nil && len(w.bar.tip.Topics) == 1 && w.bar.tip.Topics[0].Undo, true)
	w.pass(undoFor)
	want(t, "gone", w.bar.tip == nil, true)
}
