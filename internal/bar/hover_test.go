package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

func TestAListOpensWhenThePointerRests(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(topics.Topic{ID: "bugs", Text: "Bugs", Items: []topics.Item{{Text: "a bug"}}})
	w.put(link)
	w.pass(time.Second)
	over := func(id string, x int, d time.Duration) string {
		w.x, w.y = x+10, 1680
		w.pass(50 * time.Millisecond)
		w.bar.Over("bar", Spot{ID: id, Topic: true, X: x, W: 80})
		w.pass(d)
		return w.bar.open
	}
	const crossing, resting = 100 * time.Millisecond, 400 * time.Millisecond
	want(t, "only crossing it", over("prs", 100, crossing), "")
	want(t, "an item", over("log", 300, resting), "")
	want(t, "resting", over("prs", 100, resting), "prs")
	want(t, "where the topic is", w.win.list.X, 104)
	want(t, "nothing is seen by that", []bool{w.win.rows[0].New, w.win.rows[1].New}, []bool{true, true})
	want(t, "crossing the next one", over("bugs", 200, crossing), "prs")
	w.x, w.y = w.win.list.X+200, w.win.list.Y+10
	w.bar.Over("bar", Spot{})
	w.pass(3 * time.Second)
	want(t, "in the list", w.bar.open, "prs")
	want(t, "the next one", over("bugs", 200, 200*time.Millisecond), "bugs")
	want(t, "an item closes it", over("log", 300, 200*time.Millisecond), "")

	over("prs", 100, resting)
	w.bar.Click("prs", "", 100)
	want(t, "a click keeps it", w.bar.open, "prs")
	w.bar.Click("prs", "", 100)
	w.pass(time.Second)
	want(t, "another one closes it for good", w.bar.open, "")
	over("log", 300, crossing)
	over("prs", 100, crossing)
	w.bar.Click("prs", "", 100)
	w.pass(time.Second)
	want(t, "a click doesn't wait", w.bar.open, "prs")
	w.bar.Click("prs", "", 100)
	want(t, "and then the next one closes it", w.bar.open, "")

	over("log", 300, crossing)
	over("prs", 100, resting)
	w.x, w.y = 500, 100
	w.pass(time.Second)
	want(t, "the pointer left", w.bar.open, "")
	over("prs", 100, crossing)
	w.bar.PressBar()
	w.pass(time.Second)
	want(t, "while it is dragged", w.bar.open, "")
}
