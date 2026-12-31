package bar

import (
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// full is a bar with room for one topic. The others are behind "+N", whose list is open.
func full(t *testing.T, look Look) *world {
	w := start(t)
	w.bar.SetLook(look)
	w.put(link)
	w.put(list)
	w.put(topics.Topic{ID: "c", Text: "C", Detail: "about C"})
	w.pass(time.Second)
	w.fit(100)
	w.bar.Click(More, "", 2800)
	return w
}

func (w *world) fit(space int) {
	f, widths := w.win.frames[len(w.win.frames)-1], []int{}
	for range f.Topics {
		widths = append(widths, 50)
	}
	w.bar.Fit(f.Serial, widths, 40, space)
}

var low = Look{Height: 32, Margin: 4, TextSize: 13.5}

func TestATopicBehindTheRestOpensBesideIt(t *testing.T) {
	w := full(t, low)
	l := w.win.list
	want(t, "rows", []string{w.win.rows[0].ID, w.win.rows[0].Rows, w.win.rows[1].ID}, []string{"prs", "ii", "c"})
	// the oldest is at the bottom
	prs, c := Spot{ID: "prs", Text: "2 PRs", Topic: true, Y: 39}, Spot{ID: "c", Text: "C", Topic: true, Y: 5}
	w.rest("list", prs, l.X+10, l.Y+45)
	want(t, "its list", w.win.sub, Rect{l.X - Gap - l.W, l.Y, l.W, 78})
	want(t, "its rows", len(w.win.subRows), 2)
	want(t, "both are there", w.win.list, l)

	s := w.win.sub
	w.bar.Over("list", Spot{})
	w.rest("sub", Spot{ID: "prs", Text: "two", Index: 1, Y: 5}, s.X+10, s.Y+10)
	want(t, "the card of a row, away from the other list", w.win.cardAt.X+200, s.X-Gap)
	w.pass(5 * time.Second)
	want(t, "all stay", []Rect{w.win.list, w.win.sub}, []Rect{l, s})
	w.bar.ClickRow(w.win.subRows[1])
	want(t, "a click on it", w.win.links, "[https://x.test/2]")
	want(t, "closes all", []Rect{w.win.list, w.win.sub}, []Rect{{}, {}})

	w.bar.Click(More, "", 2800)
	w.rest("list", prs, l.X+10, l.Y+45)
	w.x, w.y = l.X+10, l.Y+10
	w.bar.Over("list", c)
	w.pass(100 * time.Millisecond)
	want(t, "crossing another row", w.win.sub, s)
	w.pass(300 * time.Millisecond)
	want(t, "resting on it", w.win.sub, Rect{})
	want(t, "its card", w.win.card.Detail, "about C")
	w.x, w.y = 500, 100
	w.pass(2 * time.Second)
	want(t, "the pointer left", w.win.list, Rect{})
}

func TestTheSecondListFollowsItsTopic(t *testing.T) {
	w := full(t, low)
	l := w.win.list
	w.rest("list", Spot{ID: "prs", Text: "2 PRs", Topic: true, Y: 39}, l.X+10, l.Y+45)
	s := w.win.sub
	w.put(topics.Topic{ID: "d", Text: "D"})
	w.pass(2 * time.Second)
	w.fit(100)
	want(t, "the list grows", []int{len(w.win.rows), w.win.list.Y}, []int{3, l.Y - 34})
	want(t, "away from it", w.win.sub, s)
	if err := w.store.PutItem("prs", topics.Item{ID: "3", Text: "three"}); err != nil {
		t.Fatal(err)
	}
	w.pass(2 * time.Second)
	want(t, "a new row grows it too", []int{len(w.win.subRows), w.win.sub.Y + w.win.sub.H}, []int{3, s.Y + s.H})
	w.bar.DismissRow(w.win.subRows[0])
	want(t, "undo in it", w.win.subRows[0].Undo, true)
	w.bar.ClickRow(w.win.subRows[0])
	want(t, "back again", w.win.subRows[0].Undo, false)
	w.store.RemoveItem("", "log")
	w.pass(2 * time.Second)
	w.fit(100)
	want(t, "what waited longest is on the bar", w.win.rows[0].ID, "c")
	want(t, "and its list closes", w.win.sub, Rect{})
}

func TestTheSecondListAtTheTop(t *testing.T) {
	look := low
	look.Top = true
	w := full(t, look)
	l := w.win.list
	w.rest("list", Spot{ID: "prs", Text: "2 PRs", Topic: true, Y: 5}, l.X+10, l.Y+10)
	want(t, "its list", w.win.sub, Rect{l.X - Gap - l.W, l.Y, l.W, 78})
}

func TestOnASmallScreenThreeFitSideBySide(t *testing.T) {
	w := full(t, low)
	w.bar.SetScreen(Rect{0, 0, 1100, 800})
	w.pass(time.Second)
	w.fit(100)
	w.bar.Click(More, "", 900)
	want(t, "width", 2*w.win.list.W+351+4*Gap <= 1100, true)
}

func TestAnOpenListFollowsItsTopic(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.rest("bar", Spot{ID: "prs", Text: "2 PRs", Topic: true, X: 100, W: 80}, 110, 1680)
	want(t, "list", w.win.list.X, 104)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.pass(2 * time.Second)
	w.bar.Placed("bar", map[string]Place{"fire": {5, 80}, "prs": {190, 80}})
	want(t, "goes along", []any{w.win.list.X, w.win.opened}, []any{194, false})
	w.bar.Over("bar", Spot{ID: "fire", Text: "Fire", Topic: true, X: 5, W: 180}) // which is below the pointer now
	w.bar.Click("fire", "", 5)
	want(t, "a click wasn't meant for that", w.bar.IsNew("fire"), true)
	w.pass(5 * time.Second)
	want(t, "the pointer hasn't moved", w.win.list.X, 194)
	w.x += 20
	w.pass(time.Second)
	want(t, "or not much", w.win.list.X, 194)
	w.x += 40
	w.pass(time.Second)
	want(t, "now it has", w.win.list, Rect{})
}

func TestAnOpenCardFollowsItsItem(t *testing.T) {
	w := start(t)
	w.put(review)
	w.pass(time.Second)
	card := w.rest("bar", Spot{ID: "review", Text: "Review done", Topic: true, X: 100, W: 80}, 110, 1680)
	want(t, "card", w.win.cardAt.X, 104)
	w.x, w.y = w.win.cardAt.X+20, w.win.cardAt.Y+30
	w.pass(2 * time.Second)
	w.bar.Placed("bar", map[string]Place{"review": {190, 80}})
	want(t, "goes along", w.win.cardAt.X, 194)
	w.bar.ClickAction(card.Serial, 0)
	want(t, "no click while it moves", len(w.win.runs), 0)
	w.pass(5 * time.Second)
	want(t, "it stays", w.win.cardAt.X, 194)
	w.bar.ClickAction(card.Serial, 0)
	want(t, "then a click counts", len(w.win.runs), 1)
}
