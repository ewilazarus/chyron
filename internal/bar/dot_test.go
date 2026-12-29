package bar

import (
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
	want(t, "dot", w.win.dot, Rect{2950, 1650, 36, 36})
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
	want(t, "dot", w.win.dot, Rect{2950, 1650, 36, 36})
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
	w.bar.TipSize(w.win.tip.Serial-1, 200, 60)
	want(t, "an old size", w.win.tipAt, Rect{})
	w.bar.TipSize(w.win.tip.Serial, 200, 60)
	want(t, "beside it", w.win.tipAt, Rect{2742, 1626, 200, 60})
	w.bar.TipSize(w.win.tip.Serial, 200, 30)
	want(t, "a low one", w.win.tipAt, Rect{2742, 1653, 200, 30})

	w.store.Opened("log") // the dot does not hold still
	w.pass(300 * time.Millisecond)
	want(t, "one was seen", w.tips(), []string{"prs"})
	w.store.SeenAll()
	w.pass(300 * time.Millisecond)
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
	want(t, "shown", len(w.win.tip.Topics), 6)
	want(t, "more", w.win.tip.More, 2)
}

func TestUrgentTopicsPeekOut(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(link)
	w.pass(time.Second)
	fire := topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"}
	w.put(fire)
	w.pass(time.Second)
	want(t, "peeks", w.tips(), []string{"fire"})
	want(t, "by itself", w.win.tip.Peek, true)
	w.pass(4 * time.Second)
	want(t, "goes again", w.tips(), []string(nil))
	w.put(fire)
	w.pass(time.Second)
	want(t, "not for the same", w.tips(), []string(nil))

	w.put(topics.Topic{ID: "flood", Text: "Flood", Level: "urgent"})
	w.pass(time.Second)
	want(t, "the next one", w.tips(), []string{"flood"})
	w.store.Delete("flood")
	w.pass(time.Second)
	want(t, "gone", w.tips(), []string(nil))

	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.put(topics.Topic{ID: "storm", Text: "Storm", Level: "urgent"})
	w.pass(time.Second)
	want(t, "not beside the bar", w.tips(), []string(nil))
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
