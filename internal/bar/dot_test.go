package bar

import (
	"fmt"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

var folded = Look{Height: 32, Margin: 14, TextSize: 13.5, Folded: true, Right: true}

func (w *world) tips() []string {
	if w.win.tip == nil {
		return nil
	}
	out := []string{}
	for _, c := range w.win.tip.Topics {
		out = append(out, c.ID)
	}
	return out
}

func TestFoldingAndOpening(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	want(t, "no dot", w.win.dot, Rect{})
	w.bar.SetLook(folded)
	w.pass(time.Second)
	want(t, "dot", w.win.dot, Rect{2950, 1654, 36, 36})
	want(t, "opens at", w.win.full, Rect{14, 1658, 2972, 28})
	want(t, "no bar", w.win.bar, Rect{})
	w.bar.SetLook(Look{Height: 32, Margin: 14, TextSize: 13.5, Right: true})
	w.pass(time.Second)
	want(t, "bar", w.win.bar, Rect{14, 1658, 2972, 28})
	want(t, "no dot again", w.win.dot, Rect{})
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "hidden", w.win.bar, Rect{})
}

func TestTheDotHidesWhenThereIsNothing(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(topics.Topic{ID: "a", Text: "A", TTL: 60})
	w.pass(time.Second)
	want(t, "dot", w.win.dot, Rect{2950, 1654, 36, 36})
	w.pass(time.Minute)
	want(t, "after expiry", w.win.dot, Rect{})
}

func TestCornersOfTheDot(t *testing.T) {
	s := Rect{-2560, 100, 2560, 1440}
	want(t, "top left", DotRect(s, Look{Height: 55, Margin: 14, Top: true}), Rect{-2546, 114, 51, 51})
	want(t, "bottom right", DotRect(s, Look{Height: 55, Margin: 14, Right: true}), Rect{-65, 1475, 51, 51})
}

func TestNearest(t *testing.T) {
	screens := []Screen{{Name: "a", Rect: Rect{0, 30, 1000, 970}, Whole: Rect{0, 0, 1000, 1000}},
		{Name: "b", Rect: Rect{1000, 0, 2000, 1000}, Whole: Rect{1000, 0, 2000, 1000}}}
	for _, c := range []struct {
		x, y       int
		name       string
		top, right bool
	}{{10, 10, "a", true, false}, {990, 900, "a", false, true}, {1010, 900, "b", false, false}, {2999, 0, "b", true, true},
		{-50, 1200, "a", false, false}, {5000, 400, "b", true, true}} {
		s, top, right := Nearest(screens, c.x, c.y)
		if s.Name != c.name || top != c.top || right != c.right {
			t.Errorf("%d, %d: got %s top=%v right=%v", c.x, c.y, s.Name, top, right)
		}
	}
}

func TestTheLabelOfTheDot(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(list)
	w.put(link)
	w.pass(time.Second)
	want(t, "none at first", w.tips(), []string(nil))
	w.x, w.y = 2960, 1660
	w.pass(200 * time.Millisecond)
	want(t, "not in passing", w.tips(), []string(nil))
	w.pass(time.Second)
	want(t, "what is new", w.tips(), []string{"prs", "log"})
	w.bar.TipSize(w.win.tip.Serial-1, 200, 60, false, nil)
	want(t, "an old size", w.win.tipAt, Rect{})
	w.bar.TipSize(w.win.tip.Serial, 200, 60, false, nil)
	want(t, "beside it", w.win.tipAt, Rect{2742, 1630, 200, 60})
	w.bar.TipSize(w.win.tip.Serial, 200, 30, false, nil)
	want(t, "a low one", w.win.tipAt, Rect{2742, 1657, 200, 30})

	w.store.Seen("log")
	w.pass(300 * time.Millisecond)
	want(t, "one was seen, but keeps its place", w.tips(), []string{"prs", "log"})
	w.store.SeenAll()
	w.point(100, 100)
	want(t, "all were seen", w.tips(), []string(nil))
	w.x, w.y = 2960, 1660
	w.pass(time.Second)
	want(t, "nothing new", w.tips(), []string{})
	w.point(100, 100)
	want(t, "left", w.tips(), []string(nil))

	w.x, w.y = 2960, 1660
	w.pass(time.Second)
	w.bar.PressDot()
	want(t, "pressed", w.tips(), []string(nil))
	w.pass(time.Second)
	want(t, "still pressed", w.tips(), []string(nil))
	w.bar.Release()
	w.pass(time.Second)
	want(t, "let go", w.tips(), []string{})
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.pass(time.Second)
	want(t, "opened", w.tips(), []string(nil))
}

func TestALongLabel(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		w.put(topics.Topic{ID: id, Text: id})
	}
	w.point(2960, 1660)
	w.pass(time.Second)
	want(t, "all of them: the page sees what fits", len(w.win.tip.Topics), 8)
}

func TestUrgentTopicsStayBesideTheDot(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(link)
	w.pass(time.Second)
	want(t, "nothing urgent", w.tips(), []string(nil))
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.pass(time.Second)
	want(t, "there", w.tips(), []string{"fire"})
	w.pass(time.Hour)
	want(t, "still there", w.tips(), []string{"fire"})
	w.put(topics.Topic{ID: "flood", Text: "Flood", Level: "urgent"})
	w.pass(time.Second)
	want(t, "both", len(w.tips()), 2)
	w.store.Seen("fire")
	w.pass(time.Second)
	want(t, "one was seen", w.tips(), []string{"flood"})

	w.x, w.y = 2960, 1660
	w.pass(time.Second)
	want(t, "all that is new", w.tips(), []string{"flood", "log"})
	w.point(100, 100)
	w.pass(time.Second)
	want(t, "only the urgent one again", w.tips(), []string{"flood"})

	w.bar.PressDot()
	want(t, "a click may follow", w.tips(), []string{"flood"})
	w.bar.DragDot()
	want(t, "not while dragging", w.tips(), []string(nil))
	w.bar.Release()
	w.pass(time.Second)
	want(t, "let go", w.tips(), []string{"flood"})
	serial, big := w.win.tip.Serial, folded
	big.TextSize++
	w.bar.SetLook(big)
	w.pass(time.Second)
	want(t, "measured again", w.win.tip.Serial > serial, true)

	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.pass(time.Second)
	want(t, "not beside the bar", w.tips(), []string(nil))
	w.bar.SetLook(folded)
	w.pass(time.Second)
	want(t, "folded again", w.tips(), []string{"flood"})
	for i := range 9 {
		w.put(topics.Topic{ID: fmt.Sprint("u", i), Text: "U", Level: "urgent"})
	}
	w.pass(time.Second)
	want(t, "all of them", len(w.tips()), 10)
	want(t, "as wide as the bar", w.win.tip.Space, 3000-2*folded.Margin)
	dot := DotRect(Rect{0, 0, 3000, 1700}, folded)
	w.bar.TipSize(w.win.tip.Serial, 500, dot.H, true, nil)
	want(t, "it starts below the dot", w.win.tipAt, Rect{dot.X + dot.W - 500, dot.Y, 500, dot.H})
	w.store.SeenAll()
	w.pass(time.Second)
	want(t, "seen", w.tips(), []string(nil))
}

func TestMargin(t *testing.T) {
	screen := Rect{-2560, 100, 2560, 1440}
	for _, margin := range []int{0, 14, 40} {
		for _, l := range []Look{{Top: true}, {Top: true, Right: true}, {}, {Right: true}} {
			l.Height, l.Margin, l.TextSize = 40, margin, 13.5
			w := start(t)
			w.bar.SetScreen(screen)
			w.bar.SetLook(l)
			w.put(list)
			w.pass(time.Second)
			r, d := w.win.bar, DotRect(screen, l)
			want(t, "as thick as the dot", []int{r.H, r.Y}, []int{d.H, d.Y})
			want(t, "both sides", []int{r.X - screen.X, screen.X + screen.W - r.X - r.W}, []int{margin, margin})
			if l.Right {
				want(t, "the dot at its end", d.X+d.W, r.X+r.W)
			} else {
				want(t, "the dot at its end", d.X, r.X)
			}
			if l.Top {
				want(t, "from the edge", r.Y-screen.Y, margin)
			} else {
				want(t, "from the edge", screen.Y+screen.H-r.Y-r.H, margin)
			}
			w.bar.Click("prs", "", 90)
			at := r.Y + r.H + Gap
			if !l.Top {
				at = r.Y - Gap - w.win.list.H
			}
			want(t, "list", w.win.list.Y, at)
		}
	}
}

func TestDraggingTheBar(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.bar.Click("prs", "", 90)
	w.bar.PressBar()
	want(t, "the list closes", w.win.list, Rect{})
	w.pass(time.Minute)
	want(t, "nothing glows meanwhile", w.win.glows, 0)
	w.bar.Release()
	top := Look{Height: 32, Margin: 4, TextSize: 13.5, Top: true}
	w.bar.SetLook(top)
	w.pass(3 * time.Second)
	want(t, "at the top", w.win.bar, BarRect(Rect{0, 0, 3000, 1700}, top))
	want(t, "and it glows again", w.win.glows, 1)
}

func TestClickingOnTheStrip(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(list)
	w.put(link)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.pass(time.Second)
	dot := w.win.dot
	size := func(width int, hidden ...string) { w.bar.TipSize(w.win.tip.Serial, width, dot.H, true, hidden) }
	size(200)
	want(t, "what is urgent", w.tips(), []string{"fire"})
	w.x, w.y = dot.X-50, dot.Y+5 // on the strip, not on the dot
	w.pass(time.Second)
	w.bar.Over("tip", Spot{ID: "fire", Text: "Fire", Topic: true, X: 20, W: 80})
	w.pass(3 * time.Second)
	want(t, "that has its card", w.win.has, "tip Fire")
	want(t, "and opens nothing else", w.tips(), []string{"fire"})
	w.bar.Over("tip", Spot{})
	w.x = dot.X + 5
	w.pass(time.Second)
	want(t, "the dot opens all that is new", w.tips(), []string{"fire", "prs", "log"})
	size(500)
	w.x = dot.X - 50
	w.pass(time.Second)
	want(t, "the page knows the pointer", w.win.onTip, [2]int{w.x - w.win.tipAt.X, 5})

	w.bar.ClickTip("log", link.URL, 10)
	want(t, "the link opens", w.win.links, []string{link.URL})
	w.pass(3 * time.Second)
	want(t, "what was clicked keeps its place", w.tips(), []string{"fire", "prs", "log"})
	w.bar.ClickTip("prs", "", 100)
	want(t, "the list opens above it", w.win.list.X+w.win.list.W, w.win.tipAt.X+w.win.tipAt.W)
	want(t, "and not on it", w.win.list.Y+w.win.list.H <= dot.Y, true)
	w.x, w.y = w.win.list.X+5, w.win.list.Y+5
	w.pass(3 * time.Second)
	want(t, "the strip stays with its list", len(w.tips()), 3)
	w.point(100, 100)
	w.pass(3 * time.Second)
	want(t, "the list closes", w.win.list, Rect{})
	want(t, "and the rest goes", w.tips(), []string{"fire"})

	size(200, "prs")
	w.bar.ClickTip(More, "", 100)
	want(t, "behind +N", []int{len(w.win.rows)}, []int{1})
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.pass(time.Second)
	want(t, "the bar grows out of the strip", w.win.from, 200)
	want(t, "no strip", w.win.tip, (*Tip)(nil))
}

func TestTheTVStaysWhereItIs(t *testing.T) {
	for _, h := range []int{28, 32, 40, 72} {
		for _, top := range []bool{false, true} {
			l := Look{Height: h, Margin: 14, Top: top}
			b, d := BarRect(Rect{0, 0, 3000, 1700}, l), DotRect(Rect{0, 0, 3000, 1700}, l)
			want(t, fmt.Sprint(h, top), 2*d.Y+d.H, 2*b.Y+b.H)
		}
	}
}

func TestTheHoverWaitsAfterFolding(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.x, w.y = 2960, 1665 // on the TV
	w.pass(time.Second)
	w.bar.SetLook(folded)
	w.pass(5 * time.Second)
	want(t, "only what is urgent", w.tips(), []string{"fire"})
	w.x++
	w.pass(5 * time.Second)
	want(t, "also when it moves on the dot", w.tips(), []string{"fire"})
	w.point(100, 100)
	w.x, w.y = 2960, 1665
	w.pass(time.Second)
	want(t, "it came back", w.tips(), []string{"fire", "prs"})
}

func TestUrgentTopicsCanStayInTheDot(t *testing.T) {
	w := start(t)
	look := folded
	look.HideUrgent = true
	w.bar.SetLook(look)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.pass(time.Second)
	want(t, "not by itself", w.tips(), []string(nil))
	want(t, "but it ripples", w.win.ripples, []string{"urgent"})
	w.x, w.y = 2960, 1665
	w.pass(time.Second)
	want(t, "with the pointer there", w.tips(), []string{"fire"})
	w.point(100, 100)
	w.pass(time.Second)
	want(t, "gone again", w.tips(), []string(nil))
	w.bar.SetLook(folded)
	w.pass(time.Second)
	want(t, "turned on", w.tips(), []string{"fire"})
}

func TestAnUrgentTopicOnTheStripOpensOnlyItsList(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(link)
	w.put(topics.Topic{ID: "alarms", Text: "Alarms", Items: []topics.Item{{Text: "smoke", Level: "urgent"}}})
	w.pass(time.Second)
	w.bar.TipSize(w.win.tip.Serial, 200, w.win.dot.H, true, nil)
	w.x, w.y = w.win.dot.X-50, w.win.dot.Y+5
	w.pass(50 * time.Millisecond)
	w.bar.Over("tip", Spot{ID: "alarms", Text: "Alarms", Topic: true, X: 20, W: 80})
	w.pass(3 * time.Second)
	want(t, "its list", w.bar.open, "alarms")
	want(t, "the strip", w.tips(), []string{"alarms"})
}
