package bar

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// screen records what the bar asks of the windows.
type screen struct {
	undo      time.Duration
	undoHeld  bool
	bar, list Rect // zero when hidden
	sub       Rect
	subRows   []Row
	dot       Rect
	full      Rect
	from      int
	tip       *Tip
	tipAt     Rect
	frames    []Frame
	rows      []Row
	open      string
	marked    []string
	glows     int
	ripples   []string
	rippleAt  Rect
	opened    bool // the last ShowList was for a list that just opened
	links     []string
	card      Card
	cardAt    Rect
	arrow     Arrow
	runs      []string
	onBar     [2]int
	onList    [2]int
	onSub     [2]int
	onCard    [2]int
	has       string // the page and the item with the card
	onTip     [2]int

	changed string // the text of the last ChangeCard
	pins    map[int]Rect
	marks   map[int]Mark
	lit     map[int]bool
	dimmed  bool
	onPin   [3]int
}

func (s *screen) ShowBar(r Rect, strip int)   { s.bar, s.dot, s.from = r, Rect{}, strip }
func (s *screen) ShowDot(r, full Rect)        { s.bar, s.dot, s.full = Rect{}, r, full }
func (s *screen) HideBar()                    { s.bar, s.dot = Rect{}, Rect{} }
func (s *screen) Glow()                       { s.glows++ }
func (s *screen) Ripple(level string, r Rect) { s.ripples, s.rippleAt = append(s.ripples, level), r }
func (s *screen) DrawTip(t Tip)               { s.tip = &t }
func (s *screen) PlaceTip(r, _ Rect)          { s.tipAt = r }
func (s *screen) HideTip(bool)                { s.tip, s.tipAt = nil, Rect{} }
func (s *screen) DrawBar(f Frame)             { s.frames = append(s.frames, f) }
func (s *screen) ShowList(r Rect, rows []Row, opened bool) {
	s.list, s.rows, s.opened = r, rows, opened
}
func (s *screen) ShowSub(r Rect, rows []Row, _ bool) { s.sub, s.subRows = r, rows }
func (s *screen) MarkCard(page string, i Spot)       { s.has = page + " " + i.Text }
func (s *screen) HideSub()                           { s.sub, s.subRows = Rect{}, nil }
func (s *screen) PointSub(x, y int)                  { s.onSub = [2]int{x, y} }
func (s *screen) PointCard(x, y int)                 { s.onCard = [2]int{x, y} }
func (s *screen) HideList()                          { s.list, s.rows = Rect{}, nil }
func (s *screen) DrawCard(c Card)                    { s.card = c }
func (s *screen) PlaceCard(r Rect, a Arrow)          { s.cardAt, s.arrow = r, a }
func (s *screen) Undo(left time.Duration, held bool) { s.undo, s.undoHeld = left, held }
func (s *screen) HideCard()                          { s.card, s.cardAt = Card{}, Rect{} }
func (s *screen) MarkOpen(id string)                 { s.open = id }
func (s *screen) MarkRows(id, rows string, isNew bool) {
	s.marked = append(s.marked, fmt.Sprint(id, " ", rows, " ", isNew))
}
func (s *screen) PointBar(x, y int)      { s.onBar = [2]int{x, y} }
func (s *screen) PointTip(x, y int)      { s.onTip = [2]int{x, y} }
func (s *screen) PointList(x, y int)     { s.onList = [2]int{x, y} }
func (s *screen) OpenLink(link string)   { s.links = append(s.links, link) }
func (s *screen) Run(id, command string) { s.runs = append(s.runs, id+": "+command) }

func (s *screen) ChangeCard(c Card)            { s.changed = c.Text }
func (s *screen) ClosePinned(serial int)       { delete(s.pins, serial) }
func (s *screen) PointPinned(serial, x, y int) { s.onPin = [3]int{serial, x, y} }

func (s *screen) DimPinned(on bool)               { s.dimmed = on }
func (s *screen) LightPinned(serial int, on bool) { s.lit[serial] = on }

// PinCard takes the card away from the place where the next one will be.
func (s *screen) PinCard(serial int, r Rect, m Mark) {
	if s.pins == nil {
		s.pins, s.marks, s.lit = map[int]Rect{}, map[int]Mark{}, map[int]bool{}
	}
	if s.card.Serial == serial {
		s.card, s.cardAt = Card{}, Rect{}
	}
	s.pins[serial], s.marks[serial] = r, m
}

func (s *screen) texts() string {
	if len(s.frames) == 0 {
		return ""
	}
	out := []string{}
	for _, c := range s.frames[len(s.frames)-1].Topics {
		if c.Undo {
			c.Text = "Undo"
		}
		out = append(out, c.Text)
	}
	return strings.Join(out, ", ")
}

type world struct {
	t     *testing.T
	at    time.Time
	store *topics.Store
	win   *screen
	bar   *Bar
	x, y  int
	reads int
}

func start(t *testing.T) *world {
	w := &world{t: t, at: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC), win: &screen{}, x: 500, y: 100}
	now := func() time.Time { return w.at }
	w.store = topics.New(now)
	w.bar = New(w.store, w.win, now)
	w.store.OnChange(w.bar.Changed)
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.bar.SetScreen(Rect{0, 0, 3000, 1700})
	return w
}

func (w *world) put(topic topics.Topic) {
	w.t.Helper()
	if err := w.store.Put(topic); err != nil {
		w.t.Fatal(err)
	}
}

// pass lets time go by the way the app does: it ticks, and waits as long as the bar says.
func (w *world) pass(d time.Duration) {
	w.t.Helper()
	end := w.at.Add(d)
	for {
		wait := w.bar.Tick(func() (int, int) { w.reads++; return w.x, w.y })
		if wait <= 0 {
			w.t.Fatal("the bar would spin")
		}
		if w.at.Add(wait).After(end) {
			w.at = end
			return
		}
		w.at = w.at.Add(wait)
	}
}

func (w *world) point(x, y int) { w.x, w.y = x, y; w.pass(300 * time.Millisecond) }

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

var (
	list = topics.Topic{ID: "prs", Text: "2 PRs", Items: []topics.Item{{Text: "one", URL: "https://x.test/1"}, {Text: "two", URL: "https://x.test/2"}}}
	link = topics.Topic{ID: "log", Text: "Log", URL: "https://x.test/log"}
)

func TestShownWhileThereIsSomethingToShow(t *testing.T) {
	w := start(t)
	w.pass(time.Second)
	want(t, "empty bar", w.win.bar, Rect{})
	w.put(topics.Topic{ID: "a", Text: "A", TTL: 60})
	w.pass(time.Second)
	want(t, "bar", w.win.bar, Rect{4, 1668, 2992, 28})
	want(t, "texts", w.win.texts(), "A")
	w.pass(time.Minute)
	want(t, "after expiry", w.win.bar, Rect{})
}

func TestItCanStayWithNothingToShow(t *testing.T) {
	w := start(t)
	look := Look{Height: 32, Margin: 4, TextSize: 13.5, Stay: true}
	w.bar.SetLook(look)
	w.pass(time.Second)
	there := Rect{4, 1668, 2992, 28}
	want(t, "empty bar", w.win.bar, there)
	w.put(topics.Topic{ID: "a", Text: "A", TTL: 60})
	w.pass(time.Second)
	want(t, "texts", w.win.texts(), "A")
	w.pass(time.Minute)
	want(t, "after expiry", w.win.bar, there)
	want(t, "nothing on it", w.win.texts(), "")

	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "hidden by the user", w.win.bar, Rect{})
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "and back", w.win.bar, there)
	w.bar.SetCovered(true)
	w.pass(time.Second)
	want(t, "below a full-screen app", w.win.bar, Rect{})
	w.bar.SetCovered(false)

	look.Folded = true
	w.bar.SetLook(look)
	w.pass(time.Second)
	want(t, "the dot", w.win.dot, DotRect(Rect{0, 0, 3000, 1700}, look))
	w.x, w.y = 20, 1680
	w.pass(time.Second)
	want(t, "says that there is nothing", w.tips(), []string{})
	w.point(500, 100)
	look.Stay = false
	w.bar.SetLook(look)
	w.pass(time.Second)
	want(t, "turned off", w.win.dot, Rect{})
}

func TestAtTheTop(t *testing.T) {
	w := start(t)
	w.bar.SetLook(Look{Top: true, Height: 40, Margin: 4, TextSize: 13.5})
	w.bar.SetScreen(Rect{-2560, 100, 2560, 1440})
	w.put(list)
	w.pass(time.Second)
	want(t, "bar", w.win.bar, Rect{-2556, 104, 2552, 36})
	w.bar.Click("prs", "", 200)
	want(t, "list", w.win.list, Rect{-2356, 144, 459, 78})
}

func TestUrgentTopicsComeFirst(t *testing.T) {
	w := start(t)
	w.put(link)
	w.put(topics.Topic{ID: "u", Text: "Help", Level: "urgent"})
	w.pass(time.Second)
	want(t, "texts", w.win.texts(), "Help, Log")
}

func TestRepeatedPostsDrawNothing(t *testing.T) {
	w := start(t)
	for range 20 {
		w.put(link)
		w.pass(time.Second)
	}
	want(t, "frames", len(w.win.frames), 1)
}

func TestManyPostsASecondDrawAFewTimes(t *testing.T) {
	w := start(t)
	for i := range 1000 {
		w.put(topics.Topic{ID: "busy", Text: fmt.Sprint(i)})
		w.bar.Tick(func() (int, int) { return 500, 100 })
		w.at = w.at.Add(time.Millisecond)
	}
	w.pass(time.Second)
	if n := len(w.win.frames); n > 7 {
		t.Errorf("%d frames in a second", n)
	}
	want(t, "last text", w.win.texts(), "999")
}

func TestSleepingPastAnExpiry(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", TTL: 60})
	w.pass(time.Second)
	want(t, "bar before", w.win.bar, Rect{4, 1668, 2992, 28})
	w.at = w.at.Add(8 * time.Hour) // asleep: nothing ran
	w.bar.Tick(func() (int, int) { return 500, 100 })
	want(t, "bar on wake", w.win.bar, Rect{})
}

func TestOnlyArrivalsFadeIn(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	w.put(topics.Topic{ID: "b", Text: "B"})
	w.pass(time.Second)
	last := w.win.frames[len(w.win.frames)-1]
	want(t, "arrived", []bool{last.Topics[0].Arrived, last.Topics[1].Arrived}, []bool{false, true})
}

func TestNoPointerReadingWhileHidden(t *testing.T) {
	w := start(t)
	w.pass(time.Hour)
	want(t, "reads with an empty bar", w.reads, 0)
	w.put(link)
	w.pass(time.Second)
	w.bar.Toggle()
	w.reads = 0
	w.pass(time.Hour)
	want(t, "reads while hidden", w.reads, 0)
	want(t, "bar", w.win.bar, Rect{})
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "bar again", w.win.bar, Rect{4, 1668, 2992, 28})
}

func TestTheFarPointerIsReadSlowly(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	w.reads = 0
	w.pass(10 * time.Second)
	if w.reads > 60 {
		t.Errorf("%d reads in 10 s", w.reads)
	}
	w.y, w.reads = 1650, 0
	for range 100 { // moving right above the bar
		w.x++
		w.pass(33 * time.Millisecond)
	}
	if w.reads < 90 {
		t.Errorf("%d reads in 3 s near the bar", w.reads)
	}
}

func TestPointerPositions(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	want(t, "on the bar", w.win.onBar, [2]int{96, 12})
	w.bar.Click("prs", "", 90)
	w.point(100, w.win.list.Y+5)
	want(t, "off the bar", w.win.onBar, [2]int{-1, -1})
	want(t, "on the list", w.win.onList, [2]int{6, 5})
}

func TestListOpensAndCloses(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	want(t, "list", w.win.list, Rect{94, 1586, 459, 78})
	want(t, "marked", w.win.open, "prs")
	want(t, "still new", w.store.Views()[0].New, true)
	want(t, "new rows still marked", []bool{w.win.rows[0].New, w.win.rows[1].New}, []bool{true, true})
	w.bar.Click("prs", "", 90)
	want(t, "second click", w.win.list, Rect{})
	want(t, "marked", w.win.open, "")

	w.bar.Click("prs", "", 2990)
	want(t, "stays on the screen", w.win.list.X, 3000-4-459)
	w.point(500, 100)
	if w.win.list == (Rect{}) {
		t.Error("closed too soon")
	}
	w.pass(time.Second)
	want(t, "after leaving", w.win.list, Rect{})
}

func TestALongListIsNotTallerThanTheScreen(t *testing.T) {
	w := start(t)
	long := list
	long.Items = nil
	for i := range 50 {
		long.Items = append(long.Items, topics.Item{Text: fmt.Sprint(i)})
	}
	w.put(long)
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	want(t, "ten rows", w.win.list.H, 10*34+10)
	w.bar.Click("prs", "", 0)
	w.bar.SetScreen(Rect{0, 0, 800, 200})
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	want(t, "small screen", w.win.list, Rect{4, 4, 459, 160})
}

func TestClickingALink(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	w.bar.Click("log", "https://x.test/log", 0)
	want(t, "opened", w.win.links, []string{"https://x.test/log"})
	want(t, "new", w.store.Views()[0].New, false)
}

func TestClickingAnUrgentTopicOpensAndDismissesIt(t *testing.T) {
	w := start(t)
	urgent := link
	urgent.Level = "urgent"
	w.put(urgent)
	w.pass(time.Second)
	w.bar.Click("log", link.URL, 0)
	want(t, "opened", len(w.win.links), 1)
	want(t, "left", len(w.store.Views()), 0)
}

func TestAClickNeverDismissesWhatWasNotSeen(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "u", Text: "Old question", URL: "https://x.test/1", Level: "urgent"})
	w.pass(time.Second)
	w.put(topics.Topic{ID: "u", Text: "New question", URL: "https://x.test/2", Level: "urgent"}) // not drawn yet
	w.bar.Click("u", "https://x.test/1", 0)
	want(t, "opened what was shown", w.win.links, []string{"https://x.test/1"})
	want(t, "still there and new", []any{len(w.store.Views()), w.store.Views()[0].New}, []any{1, true})
}

func TestAListThatChangesWhileOpen(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	changed := list
	changed.Text, changed.Items = "1 PR", list.Items[1:]
	w.x = 101
	w.pass(100 * time.Millisecond)
	w.put(changed)
	w.pass(500 * time.Millisecond)
	want(t, "rows hold still under a moving pointer", len(w.win.rows), 2)
	w.bar.ClickRow(w.win.rows[0]) // gone by now, but it is what the user clicked
	want(t, "opened", w.win.links, []string{"https://x.test/1"})
	want(t, "list", w.win.list, Rect{})
}

func TestNothingOldStaysUnderAParkedPointer(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	changed := list
	changed.Text, changed.Items = "1 PR", list.Items[1:]
	w.put(changed)
	w.pass(5 * time.Second)
	want(t, "bar", w.win.texts(), "1 PR")
	want(t, "rows", ageless(w.win.rows), []Row{{ID: "prs", Text: "two", URL: "https://x.test/2", New: true}})
	w.store.Delete("prs")
	w.pass(5 * time.Second)
	want(t, "list of a removed topic", w.win.list, Rect{})
}

func TestShowBringsAHiddenBarBack(t *testing.T) {
	w := start(t)
	w.put(link)
	w.pass(time.Second)
	w.bar.Toggle()
	w.pass(time.Second)
	want(t, "hidden", w.win.bar, Rect{})
	w.bar.Show()
	w.bar.Show() // not a toggle
	w.pass(time.Second)
	want(t, "shown", w.win.bar, Rect{4, 1668, 2992, 28})
}

// A page that had to reload is told the look again, and needs everything drawn again.
func TestSettingTheLookRedrawsAndClosesTheList(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	w.bar.SetLook(Look{Height: 32, Margin: 4, TextSize: 13.5})
	w.pass(300 * time.Millisecond)
	want(t, "frames", len(w.win.frames), 2)
	want(t, "list", w.win.list, Rect{})
}

func TestTheRestOpensAsAList(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(link)
	w.put(topics.Topic{ID: "c", Text: "C"})
	w.pass(time.Second)
	f := w.win.frames[0]
	if _, ok := w.bar.Fit(f.Serial-1, []int{1, 1, 1}, 50, 1000); ok {
		t.Error("measurements of an older frame were used")
	}
	layout, ok := w.bar.Fit(f.Serial, []int{100, 100, 100}, 50, 180)
	want(t, "layout", layout, Layout{Shown: []int{0}, Hidden: 2, HiddenNew: true, HiddenLevel: "info"})
	want(t, "ok", ok, true)

	w.point(170, 1680)
	w.bar.Click(More, "", 100)
	want(t, "rows", ageless(w.win.rows), []Row{
		{ID: "log", Text: "Log", URL: link.URL, New: true, Topic: true},
		{ID: "c", Text: "C", New: true, Topic: true}})
	w.bar.ClickRow(w.win.rows[0])
	want(t, "opened", w.win.links, []string{link.URL})
	want(t, "list", w.win.list, Rect{})
}

func TestARowWithoutALinkDoesNothing(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", Items: []topics.Item{{Text: "just text"}}})
	w.pass(time.Second)
	w.bar.Click("a", "", 0)
	w.bar.ClickRow(w.win.rows[0])
	want(t, "links", len(w.win.links), 0)
	if w.win.list == (Rect{}) {
		t.Error("the list closed")
	}
}

func TestBadLinksAreNotOpenedWhateverThePageSays(t *testing.T) {
	w := start(t)
	w.bar.Click("x", "file:///etc/passwd", 0)
	w.bar.ClickRow(Row{URL: "javascript:alert(1)"})
	w.bar.ClickRow(Row{URL: "https://x.test"})
	want(t, "links", w.win.links, []string{"https://x.test"})
}

func TestCoveredByAFullScreenApp(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.bar.Click("prs", "", 0)
	w.bar.SetCovered(true)
	w.pass(time.Second)
	want(t, "bar and list", []Rect{w.win.bar, w.win.list}, []Rect{{}, {}})
	w.bar.SetCovered(false)
	w.pass(time.Second)
	want(t, "bar", w.win.bar, Rect{4, 1668, 2992, 28})
}

func TestFit(t *testing.T) {
	v := func(kinds string) []int { // s seen, n new, u urgent and seen, U urgent and new
		out := []int{}
		for _, k := range kinds {
			view := topics.View{New: k == 'n' || k == 'U'}
			if k == 'u' || k == 'U' {
				view.Level = "urgent"
			}
			out = append(out, Look{}.zone(view))
		}
		return out
	}
	for name, c := range map[string]struct {
		kinds         string
		widths        []int
		space         int
		shown, hidden []int
	}{
		"all fit exactly":              {"sns", []int{100, 100, 100}, 300, []int{0, 1, 2}, nil},
		"the newest goes first":        {"snss", []int{100, 100, 100, 100}, 399, []int{0, 1, 2}, []int{3}},
		"then the one before it":       {"snss", []int{100, 100, 100, 100}, 300, []int{0, 1}, []int{2, 3}},
		"new or not":                   {"ssn", []int{100, 100, 100}, 160, []int{0}, []int{1, 2}},
		"urgent last":                  {"Uuns", []int{100, 100, 100, 100}, 160, []int{0}, []int{1, 2, 3}},
		"urgent stays":                 {"unn", []int{100, 100, 100}, 260, []int{0, 1}, []int{2}},
		"wider than everything":        {"sn", []int{100, 9000}, 500, []int{0}, []int{1}},
		"wider than everything, first": {"ns", []int{9000, 100}, 500, []int{1}, []int{0}},
		"no space at all":              {"s", []int{100}, 0, nil, []int{0}},
		"nothing":                      {"", nil, 100, nil, nil},
	} {
		shown, hidden := Fit(c.widths, v(c.kinds), 50, c.space)
		if !reflect.DeepEqual(shown, c.shown) || !reflect.DeepEqual(hidden, c.hidden) {
			t.Errorf("%s: shown %v hidden %v, want %v %v", name, shown, hidden, c.shown, c.hidden)
		}
	}
}

func TestPick(t *testing.T) {
	dell, asus := Screen{Name: "DELL U3223QE", Rect: Rect{0, 0, 3008, 1692}, Main: true}, Screen{Name: "XG27ACS", Rect: Rect{3008, 0, 2560, 1440}}
	both := []Screen{asus, dell}
	for name, c := range map[string]struct {
		screens []Screen
		wanted  string
		want    Screen
	}{
		"default is the main one": {both, "", dell},
		"by name":                 {both, "XG27ACS", asus},
		"part, any case":          {both, "xg27", asus},
		"exactly, not a part":     {[]Screen{{Name: "DELL 24"}, {Name: "DELL 2"}}, "DELL 2", Screen{Name: "DELL 2"}},
		"unplugged":               {[]Screen{dell}, "XG27ACS", dell},
		"no main one":             {[]Screen{asus}, "", asus},
	} {
		if got, ok := Pick(c.screens, c.wanted); !ok || got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if _, ok := Pick(nil, ""); ok {
		t.Error("picked a screen out of none")
	}
}

func TestTomorrow(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.Local)
	want(t, "tomorrow", Tomorrow(now), time.Date(2027, 1, 1, 6, 0, 0, 0, time.Local))
}

func TestAnExpiryUnderAMovingPointerDoesNotSpin(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "A", TTL: 60})
	w.put(link)
	w.pass(59 * time.Second)
	w.y, w.reads = 1680, 0
	for range 60 { // three seconds on the bar, always moving
		w.x++
		w.pass(50 * time.Millisecond)
	}
	if w.reads > 250 {
		t.Errorf("%d reads in 3 s", w.reads)
	}
}

// The app reports the screen every second.
func TestTheSameScreenAgainDrawsNothing(t *testing.T) {
	w := start(t)
	w.put(link)
	for range 20 {
		w.bar.SetScreen(Rect{0, 0, 3000, 1700})
		w.bar.SetCovered(false)
		w.pass(time.Second)
	}
	want(t, "frames", len(w.win.frames), 1)
}

// Pressing the shortcut to see where the bar is must not hide the news that comes later.
func TestTheShortcutDoesNotHideAnEmptyBar(t *testing.T) {
	w := start(t)
	w.pass(time.Second)
	w.bar.Toggle()
	w.pass(time.Second)
	w.put(link)
	w.pass(time.Second)
	want(t, "bar", w.win.bar, Rect{4, 1668, 2992, 28})
}

var job = topics.Topic{ID: "job", Text: "Job failed", Run: "retry-job"}

func (w *world) running() bool { return w.win.frames[len(w.win.frames)-1].Topics[0].Running }

func TestClickingATopicWithACommand(t *testing.T) {
	w := start(t)
	w.put(job)
	w.pass(time.Second)
	w.bar.Click("job", "", 0)
	w.bar.Click("job", "", 0) // a double click
	w.pass(time.Second)
	want(t, "ran once", w.win.runs, []string{"job: retry-job"})
	want(t, "shown as running", w.running(), true)
	want(t, "new", w.store.Views()[0].New, false)
	w.bar.Finished("job", nil)
	w.pass(time.Second)
	want(t, "still running", w.running(), false)
	want(t, "topics", w.win.texts(), "Job failed")
	w.bar.Click("job", "", 0)
	want(t, "can run again", len(w.win.runs), 2)
}

func TestAFailedCommandSaysSo(t *testing.T) {
	w := start(t)
	urgent := job
	urgent.Level = "urgent"
	w.put(urgent)
	w.pass(time.Second)
	w.bar.Click("job", "", 0)
	w.pass(time.Second)
	want(t, "dismissed", w.win.bar, Rect{})
	w.bar.Finished("job", errors.New("no such job"))
	w.pass(time.Second)
	want(t, "topics", w.win.texts(), "Command of “Job failed” failed: no such job")
	want(t, "level", w.store.Views()[0].Level, "warn")
}

func TestACommandThatWasNotShownDoesNotRun(t *testing.T) {
	w := start(t)
	w.put(job)
	w.pass(time.Second)
	other := job
	other.Run = "delete-everything"
	w.put(other)
	w.bar.Click("job", "", 0)
	want(t, "runs", len(w.win.runs), 0)
}

func TestRowsWithCommands(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "jobs", Text: "2 jobs", Items: []topics.Item{{Text: "one", Run: "retry 1"}, {Text: "two", Run: "retry 2"}}})
	w.pass(time.Second)
	w.bar.Click("jobs", "", 0)
	two := w.win.rows[1]
	page := Row{Index: two.Index, ID: two.ID, Text: two.Text, New: two.New} // what comes back from the page
	w.bar.ClickRow(page)
	want(t, "ran", w.win.runs, []string{"jobs: retry 2"})
	want(t, "list", w.win.list, Rect{})
	w.bar.Finished("jobs", nil)
	w.bar.ClickRow(page) // the list is closed
	want(t, "after closing", len(w.win.runs), 1)
}

func TestAnUpdateIsNotAnOpening(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	want(t, "opened", w.win.opened, true)
	changed := list
	changed.Items = list.Items[1:]
	w.put(changed)
	w.pass(5 * time.Second)
	want(t, "rows", len(w.win.rows), 1)
	want(t, "opened by the update", w.win.opened, false)
}

func TestAListHoldsStillWhileItIsScrolled(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("prs", "", 90)
	w.point(100, 1640)
	w.pass(5 * time.Second)
	w.bar.Scrolled()
	changed := list
	changed.Items = list.Items[1:]
	w.put(changed)
	w.pass(time.Second)
	want(t, "rows while scrolling", len(w.win.rows), 2)
	w.pass(2 * time.Second)
	want(t, "rows after it", len(w.win.rows), 1)
}

func TestDistinct(t *testing.T) {
	want(t, "names", Distinct([]string{"DELL", "XG27ACS", "DELL", "DELL"}), []string{"DELL", "XG27ACS", "DELL (2)", "DELL (3)"})
}

func (w *world) newRows() (out []bool) {
	for _, r := range w.win.rows {
		out = append(out, r.New)
	}
	return out
}

func TestOnlyAClickOnANewRowClearsItsDot(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.point(100, 1680)
	w.pass(5 * time.Second)
	want(t, "after hovering", w.bar.IsNew("prs"), true)
	w.bar.Click("prs", "", 90)
	want(t, "rows", w.newRows(), []bool{true, true})
	w.bar.Click("prs", "", 90) // closes it
	w.bar.Click("prs", "", 90)
	want(t, "rows, opened again", w.newRows(), []bool{true, true})
	want(t, "topic after opening", w.bar.IsNew("prs"), true)

	w.bar.ClickRow(w.win.rows[0])
	w.bar.Click("prs", "", 90)
	want(t, "rows after a click on the first", w.newRows(), []bool{false, true})
	want(t, "topic", w.bar.IsNew("prs"), true)
	w.bar.ClickRow(w.win.rows[1])
	want(t, "topic after both", w.bar.IsNew("prs"), false)
}

func TestClickingARowWithoutALinkClearsItsDotAtOnce(t *testing.T) {
	w := start(t)
	w.put(topics.Topic{ID: "a", Text: "x", Items: []topics.Item{{Text: "one"}, {Text: "two"}}})
	w.pass(time.Second)
	w.point(100, 1680)
	w.bar.Click("a", "", 90)
	w.bar.ClickRow(w.win.rows[1])
	want(t, "rows", w.newRows(), []bool{true, false})
	want(t, "opened again", w.win.opened, false)
}

func TestDismissingRowsKeepsTheListOpen(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.bar.Click("prs", "", 200)
	w.point(210, w.win.list.Y+5)
	w.bar.DismissRow(w.win.rows[0])
	want(t, "rows", []any{len(w.win.rows), w.win.rows[0].Undo, w.win.rows[1].Text}, []any{2, true, "two"})
	w.pass(undoFor + time.Second)
	want(t, "rows, when it can't be undone", []any{len(w.win.rows), w.win.rows[0].Text}, []any{1, "two"})
	want(t, "open above the pointer's reach", w.win.open, "prs")
	w.pass(3 * time.Second)
	want(t, "when the pointer doesn't come back", w.win.open, "")

	w.bar.DismissRow(Row{ID: "prs", Text: "two", URL: "https://x.test/2"})
	w.pass(undoFor + time.Second)
	want(t, "after the last row", w.win.open, "")
	want(t, "bar", w.win.bar, Rect{})
}

func TestAListThatClosedUnderTheMenuOpensAgain(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.bar.Click("prs", "", 200)
	row := w.win.rows[0]
	w.point(1500, 100)
	w.pass(time.Second)
	want(t, "closed", w.win.open, "")
	w.bar.DismissRow(row)
	want(t, "open", w.win.open, "prs")
	want(t, "rows", []any{len(w.win.rows), w.win.rows[0].Undo}, []any{2, true})
}

func TestMutingARowKeepsTheListOpen(t *testing.T) {
	w := start(t)
	w.put(list)
	w.pass(time.Second)
	w.bar.Click("prs", "", 200)
	w.bar.MuteRow(w.win.rows[0], time.Time{})
	want(t, "open", w.win.open, "prs")
	want(t, "rows", len(w.win.rows), 1)
}

func TestTheLineUnderAList(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(link)
	w.pass(time.Second)
	last := func() Cell { return w.win.frames[len(w.win.frames)-1].Topics[0] }
	want(t, "all new", last().Rows, "ii")
	want(t, "of a single topic", w.win.frames[0].Topics[1].Rows, "")

	w.point(100, 1680) // the bar holds still now
	w.bar.Click("prs", "", 90)
	w.bar.ClickRow(w.win.rows[0])
	want(t, "at once, after a click on a row", w.win.marked, []string{"prs 0i true"})
	w.bar.Click("prs", "", 90)
	w.bar.DismissRow(w.win.rows[1])
	want(t, "without a dismissed row", w.win.marked[1:], []string{"prs 0 false"})
	w.bar.Click("prs", "", 90) // closes it
	drawn := len(w.win.frames)
	w.pass(5 * time.Second)
	want(t, "no need to draw it again", len(w.win.frames), drawn)

}

func TestTheLineUnderALongList(t *testing.T) {
	v := topics.View{New: true, NewItems: []int{49}}
	v.Items = make([]topics.Item, 50)
	want(t, "last of 50 is new", pieces(v), "00000000000i")
	v.Items, v.NewItems = v.Items[:13], []int{0}
	want(t, "first of 13 is new", pieces(v), "i00000000000")
	v.NewItems = nil
	for i, l := range []string{"good", "", "warn", "urgent", "info"} {
		v.Items[i].Level, v.NewItems = l, append(v.NewItems, i)
	}
	v.Items = v.Items[:6]
	want(t, "each has the color of its item", pieces(v), "giwui0")
	v.Items = make([]topics.Item, 24)
	v.Items[0].Level, v.Items[1].Level, v.Items[2].Level, v.Items[3].Level = "warn", "good", "good", "urgent"
	v.NewItems = []int{0, 1, 2}
	want(t, "the worst of two, if it is new", pieces(v), "wg0000000000")
}

func TestMarkingShowsAtOnceAndQuietly(t *testing.T) {
	w := start(t)
	w.put(list)
	w.put(topics.Topic{ID: "fire", Text: "Fire", Level: "urgent"})
	w.store.SeenAll()
	w.pass(time.Second)
	cell := func(id string) Cell {
		for _, c := range w.win.frames[len(w.win.frames)-1].Topics {
			if c.ID == id {
				return c
			}
		}
		return Cell{}
	}
	w.point(100, 1680) // the bar would hold still
	w.bar.Mark("prs", true)
	w.pass(50 * time.Millisecond)
	want(t, "list", cell("prs").Rows, "ii")
	want(t, "quiet", []bool{cell("prs").Quiet, cell("prs").Arrived}, []bool{true, false})
	w.bar.Mark("prs", false)
	w.pass(50 * time.Millisecond)
	want(t, "seen", cell("prs").Rows, "00")
	want(t, "only once", cell("prs").Quiet, false)

	w.bar.Click("prs", "", 90)
	w.bar.MarkRow(w.win.rows[1], true)
	w.pass(50 * time.Millisecond)
	want(t, "row", cell("prs").Rows, "0i")
	want(t, "in the open list", []bool{w.win.rows[0].New, w.win.rows[1].New}, []bool{false, true})
	w.bar.MarkRow(w.win.rows[1], false)
	w.pass(50 * time.Millisecond)
	want(t, "row seen", cell("prs").Rows, "00")

	w.bar.SetLook(folded)
	w.pass(time.Second)
	w.bar.Mark("fire", true)
	w.pass(time.Second)
	want(t, "new", cell("fire").New, true)
	want(t, "beside the dot", w.tips(), []string{"fire"})
}

func TestATopicIsAsUrgentAsItsWorstItem(t *testing.T) {
	w := start(t)
	w.put(link)
	items := []topics.Item{{Text: "one", Level: "good"}, {Text: "two", Level: "urgent"}}
	w.put(topics.Topic{ID: "prs", Text: "PRs", Items: items})
	w.pass(time.Second)
	first := func() Cell { return w.win.frames[len(w.win.frames)-1].Topics[0] }
	want(t, "first", first().ID+" "+first().Level, "prs urgent")
	w.store.SeenRow("prs", items[1])
	w.pass(time.Second)
	want(t, "once that was seen", first().ID, "log")
	want(t, "level", w.win.frames[len(w.win.frames)-1].Topics[1].Level, "good")
}

// ageless is for tests in which the time doesn't matter.
func ageless(rows []Row) []Row {
	rows = slices.Clone(rows)
	for i := range rows {
		rows[i].since = 0
	}
	return rows
}
