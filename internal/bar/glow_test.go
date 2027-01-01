package bar

import (
	"slices"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

func (w *world) news() (out string) {
	for _, c := range w.win.frames[len(w.win.frames)-1].Topics {
		if c.Arrived || c.Grew {
			out += c.ID + " "
		}
	}
	return out
}

func TestWhatIsNewGlowsAgainUntilSeen(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	want(t, "arrives", w.news(), "log ")
	want(t, "that was enough", w.win.glows, 0)
	w.pass(28 * time.Second)
	want(t, "not yet", w.win.glows, 0)
	w.pass(2 * time.Second)
	want(t, "again", w.win.glows, 1)
	w.pass(time.Minute)
	want(t, "and again", w.win.glows, 3)
	w.point(100, 1680)
	w.pass(5 * time.Minute)
	want(t, "not under the pointer", w.win.glows, 3)
	w.point(100, 100)
	w.pass(3 * time.Second)
	want(t, "after it left", w.win.glows, 4)
	w.store.Seen("log")
	w.pass(5 * time.Minute)
	want(t, "seen", w.win.glows, 4)
	want(t, "no dot, no ripple", len(w.win.ripples), 0)
}

func TestOnlyNewRowsAreNews(t *testing.T) {
	w := start(t)
	one, two, three := topics.Item{Text: "one"}, topics.Item{Text: "two"}, topics.Item{Text: "three"}
	post := func(quiet bool, items ...topics.Item) string {
		w.put(topics.Topic{ID: "l", Text: "L", Items: items, Quiet: quiet})
		w.pass(time.Second)
		return w.news()
	}
	want(t, "a new list", post(false, one, two), "l ")
	want(t, "a new row", post(false, one, two, three), "l ")
	want(t, "one fewer", post(false, one, three), "")
	want(t, "another instead", post(false, one, two), "l ")
	want(t, "quiet", post(true, one, two, three), "")
	w.store.SeenAll()
	w.pass(time.Second)
	w.bar.Mark("l", true)
	w.pass(time.Second)
	want(t, "marked by the user", w.news(), "")
}

func TestTheDotRipples(t *testing.T) {
	w := start(t)
	w.bar.SetLook(folded)
	w.put(topics.Topic{ID: "a", Text: "A", Level: "good"})
	w.pass(300 * time.Millisecond)
	want(t, "arrives", w.win.ripples, []string{"good"})
	want(t, "around the dot", w.win.rippleAt, Rect{2925, 1629, 86, 86})
	w.put(topics.Topic{ID: "b", Text: "B", Level: "good"})
	w.pass(300 * time.Millisecond)
	want(t, "still going", w.win.ripples, []string{"good"})
	w.put(topics.Topic{ID: "c", Text: "C", Level: "warn"})
	w.pass(300 * time.Millisecond)
	want(t, "worse", w.win.ripples, []string{"good", "warn"})
	w.pass(30 * time.Second)
	want(t, "again, in the worst color", w.win.ripples, []string{"good", "warn", "warn"})
	w.store.Seen("c")
	w.pass(30 * time.Second)
	want(t, "of what is left", w.win.ripples, []string{"good", "warn", "warn", "good"})
	w.bar.Toggle()
	w.pass(5 * time.Minute)
	want(t, "hidden", len(w.win.ripples), 4)
	w.bar.Toggle()
	w.store.SeenAll()
	w.pass(5 * time.Minute)
	want(t, "seen", len(w.win.ripples), 4)
	want(t, "no bar, no glow", w.win.glows, 0)
}

func TestMarkedAsUnseenGlowsLater(t *testing.T) {
	w := start(t)
	w.put(link)
	w.put(list)
	w.pass(time.Second)
	w.store.Seen("prs")
	w.pass(24 * time.Second) // the other topic would glow in 5 seconds
	mark := map[string]func(){
		"a topic": func() { w.bar.Mark("prs", true) },
		"a row":   func() { w.bar.MarkRow(Row{ID: "prs", Text: "one", URL: "https://x.test/1"}, true) },
	}
	for _, what := range []string{"a topic", "a row"} {
		w.bar.Mark("prs", false)
		w.pass(time.Second)
		before := w.win.glows
		mark[what]()
		w.pass(29 * time.Second)
		want(t, what+", not at once", w.news(), "")
		want(t, what+", not yet", w.win.glows, before)
		w.pass(2 * time.Second)
		want(t, what+", after 30 seconds", w.win.glows, before+1)
	}
}

func TestHowOftenItGlows(t *testing.T) {
	look := Look{Height: 32, Margin: 4, TextSize: 13.5}
	w := start(t)
	look.Every = 2 * time.Minute
	w.bar.SetLook(look)
	w.put(link)
	w.pass(119 * time.Second)
	want(t, "not yet", w.win.glows, 0)
	w.pass(3 * time.Second)
	want(t, "after the time that was set", w.win.glows, 1)
	look.Every = 5 * time.Second
	w.bar.SetLook(look)
	w.pass(6 * time.Second)
	want(t, "a shorter time counts at once", w.win.glows, 2)
	look.Once = true
	w.bar.SetLook(look)
	w.pass(time.Hour)
	want(t, "only once", w.win.glows, 2)
	w.bar.Mark("log", false)
	w.bar.Mark("log", true)
	w.pass(time.Hour)
	want(t, "also when marked as unseen", w.win.glows, 2)

	look.Folded = true
	w.bar.SetLook(look)
	w.put(list)
	w.pass(time.Hour)
	want(t, "the dot ripples when something arrives", len(w.win.ripples), 1)
}

func TestNothingGlowsIfTheUserWantsThat(t *testing.T) {
	look := Look{Height: 32, Margin: 4, TextSize: 13.5, Never: true}
	w := start(t)
	w.bar.SetLook(look)
	w.put(link)
	w.put(list)
	w.pass(time.Second)
	want(t, "on arrival", w.news(), "")
	more := list
	more.Items = append(slices.Clone(list.Items), topics.Item{Text: "three"})
	w.put(more)
	w.pass(time.Second)
	want(t, "a new row", w.news(), "")
	w.pass(time.Hour)
	want(t, "later", w.win.glows, 0)
	want(t, "it is still new", w.bar.IsNew("log"), true)

	look.Folded = true
	w.bar.SetLook(look)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.pass(time.Hour)
	want(t, "no ripples", len(w.win.ripples), 0)
	want(t, "urgent ones are beside the dot", w.tips(), []string{"fire"})

	look.Folded, look.Never = false, false
	w.bar.SetLook(look)
	w.pass(time.Second)
	want(t, "turned on, what was there is no news", w.news(), "")
	w.pass(30 * time.Second)
	want(t, "but it glows in time", w.win.glows, 1)
}
