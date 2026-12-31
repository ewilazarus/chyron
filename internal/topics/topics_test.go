package topics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) forward(d time.Duration) { c.t = c.t.Add(d) }

func newStore() (*Store, *clock) {
	c := &clock{time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}
	return New(c.now), c
}

func put(t *testing.T, s *Store, topic Topic) {
	t.Helper()
	if err := s.Put(topic); err != nil {
		t.Fatalf("Put(%q): %v", topic.ID, err)
	}
}

func rows(names ...string) []Item {
	items := []Item{}
	for _, n := range names {
		items = append(items, Item{Text: n, URL: "https://x.test/" + n})
	}
	return items
}

func ids(s *Store) string {
	out := []string{}
	for _, v := range s.Views() {
		out = append(out, v.ID)
	}
	return strings.Join(out, " ")
}

func view(t *testing.T, s *Store, id string) View {
	t.Helper()
	for _, v := range s.Views() {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("%q is not on the bar", id)
	return View{}
}

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestReplacingKeepsThePlace(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	put(t, s, Topic{ID: "b", Text: "two"})
	put(t, s, Topic{ID: "a", Text: "changed"})
	want(t, "order", ids(s), "a b")
	want(t, "text", view(t, s, "a").Text, "changed")
}

func TestAnEmptyListRemovesTheTopic(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "prs", Text: "1 PR", Items: rows("a")})
	put(t, s, Topic{ID: "prs", Text: "0 PRs", Items: []Item{}})
	want(t, "topics", ids(s), "")
	put(t, s, Topic{ID: "never-there", Text: "0", Items: []Item{}})
	want(t, "topics", ids(s), "")
}

func TestDelete(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	want(t, "deleted", s.Delete("a"), true)
	want(t, "deleted again", s.Delete("a"), false)
	want(t, "topics", ids(s), "")
}

func TestWhatIsNew(t *testing.T) {
	plain := Topic{ID: "x", Text: "Backup done", URL: "https://x.test/1", Level: "good"}
	list := Topic{ID: "x", Text: "2 PRs", Items: rows("a", "b")}
	with := func(t Topic, change func(*Topic)) Topic { change(&t); return t }
	for name, c := range map[string]struct {
		before, after Topic
		isNew         bool
	}{
		"same again":          {plain, plain, false},
		"other text":          {plain, with(plain, func(t *Topic) { t.Text = "Backup failed" }), true},
		"other link":          {plain, with(plain, func(t *Topic) { t.URL = "https://x.test/2" }), true},
		"other command":       {Topic{ID: "x", Text: "Job", Run: "a"}, Topic{ID: "x", Text: "Job", Run: "b"}, true},
		"worse level":         {plain, with(plain, func(t *Topic) { t.Level = "warn" }), true},
		"better level":        {with(plain, func(t *Topic) { t.Level = "warn" }), with(plain, func(t *Topic) { t.Level = "good" }), false},
		"only another icon":   {plain, with(plain, func(t *Topic) { t.Icon = "f09b" }), false},
		"quiet text":          {plain, with(plain, func(t *Topic) { t.Text = "50%"; t.Quiet = true }), false},
		"row added":           {list, with(list, func(t *Topic) { t.Text = "3 PRs"; t.Items = rows("a", "b", "c") }), true},
		"row gone":            {list, with(list, func(t *Topic) { t.Text = "1 PR"; t.Items = rows("b") }), false},
		"rows reordered":      {list, with(list, func(t *Topic) { t.Items = rows("b", "a") }), false},
		"row swapped":         {list, with(list, func(t *Topic) { t.Items = rows("a", "c") }), true},
		"quiet row":           {list, with(list, func(t *Topic) { t.Items = rows("a", "b", "c"); t.Quiet = true }), false},
		"plain became a list": {plain, list, true},
		"list without items":  {list, plain, false},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newStore()
			put(t, s, c.before)
			want(t, "new at first", view(t, s, "x").New, true)
			s.Seen("x")
			want(t, "new once seen", view(t, s, "x").New, false)
			put(t, s, c.after)
			want(t, "new", view(t, s, "x").New, c.isNew)
		})
	}
}

func TestAQuietTopicIsNeverNew(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "10%", Quiet: true})
	want(t, "new", view(t, s, "a").New, false)
}

func TestOnlyTheAddedRowsAreNew(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "prs", Text: "2", Items: rows("a", "b")})
	s.Seen("prs")
	put(t, s, Topic{ID: "prs", Text: "3", Items: rows("c", "a", "b")})
	want(t, "new rows", view(t, s, "prs").NewItems, []int{0})
	// The new row goes away before anybody saw it: nothing is new any more.
	put(t, s, Topic{ID: "prs", Text: "2", Items: rows("a", "b")})
	want(t, "new", view(t, s, "prs").New, false)
}

func TestAnUnseenTopicStaysNewWhenRepeated(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	put(t, s, Topic{ID: "a", Text: "one"})
	want(t, "new", view(t, s, "a").New, true)
}

func TestSeenAll(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	put(t, s, Topic{ID: "b", Text: "two", Items: rows("x")})
	s.SeenAll()
	want(t, "new", []bool{view(t, s, "a").New, view(t, s, "b").New}, []bool{false, false})
}

func TestExpiry(t *testing.T) {
	s, c := newStore()
	put(t, s, Topic{ID: "default", Text: "x"})
	put(t, s, Topic{ID: "short", Text: "x", TTL: 60})
	put(t, s, Topic{ID: "urgent", Text: "x", Level: "urgent"})
	put(t, s, Topic{ID: "urgent-short", Text: "x", Level: "urgent", TTL: 60})
	c.forward(59 * time.Second)
	want(t, "after 59 s", ids(s), "default short urgent urgent-short")
	c.forward(time.Second)
	want(t, "after 60 s", ids(s), "default urgent")
	c.forward(24 * time.Hour)
	want(t, "after a day", ids(s), "urgent")
}

func TestPostingAgainRestartsTheClock(t *testing.T) {
	s, c := newStore()
	put(t, s, Topic{ID: "a", Text: "x", TTL: 60, StaleAfter: 30})
	c.forward(30 * time.Second)
	want(t, "stale", view(t, s, "a").Stale, true)
	put(t, s, Topic{ID: "a", Text: "x", TTL: 60, StaleAfter: 30})
	want(t, "stale after posting again", view(t, s, "a").Stale, false)
	c.forward(45 * time.Second)
	want(t, "topics", ids(s), "a")
}

// macOS stops Go's monotonic clock while it sleeps, so stored times must be wall-clock times.
func TestTimesSurviveSleep(t *testing.T) {
	s := New(time.Now)
	put(t, s, Topic{ID: "a", Text: "x"})
	if got := s.entries[0].Updated.String(); strings.Contains(got, "m=") {
		t.Errorf("stored time has a monotonic reading: %s", got)
	}
}

func TestNextSaysWhenTheBarChangesByItself(t *testing.T) {
	s, c := newStore()
	if _, next := s.State(); !next.IsZero() {
		t.Error("nothing to wait for on an empty store")
	}
	put(t, s, Topic{ID: "a", Text: "x", TTL: 100, StaleAfter: 40})
	_, next := s.State()
	want(t, "goes stale", next.Sub(c.t), 40*time.Second)
	c.forward(40 * time.Second)
	_, next = s.State()
	want(t, "expires", next.Sub(c.t), 60*time.Second)
	s.Mute("a", c.t.Add(10*time.Second))
	_, next = s.State()
	want(t, "mute ends", next.Sub(c.t), 10*time.Second)
}

func TestDismiss(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	want(t, "dismissed", s.Dismiss("a"), true)
	put(t, s, Topic{ID: "a", Text: "one"})
	want(t, "after a repeat", ids(s), "")
	put(t, s, Topic{ID: "a", Text: "one, 50%", Quiet: true})
	want(t, "after a quiet change", ids(s), "")
	put(t, s, Topic{ID: "a", Text: "two"})
	want(t, "after a change", ids(s), "a")
	want(t, "new", view(t, s, "a").New, true)
}

func prs(level string, names ...string) Topic {
	return Topic{ID: "prs", Text: "PRs", Level: level, Items: rows(names...)}
}

func shown(t *testing.T, s *Store) string {
	t.Helper()
	names := []string{}
	for _, it := range view(t, s, "prs").Items {
		names = append(names, it.Text)
	}
	return strings.Join(names, " ")
}

func TestDismissingAListDismissesItsRows(t *testing.T) {
	s, _ := newStore()
	put(t, s, prs("", "a", "b"))
	want(t, "dismissed", s.Dismiss("prs"), true)
	want(t, "topics", ids(s), "")
	put(t, s, prs("", "a", "b"))
	want(t, "after a repeat", ids(s), "")
	put(t, s, prs("", "b"))
	want(t, "after a row went", ids(s), "")
	quiet := prs("", "b", "q")
	quiet.Quiet = true
	put(t, s, quiet)
	want(t, "after a quiet row", ids(s), "")

	put(t, s, prs("", "c", "b"))
	want(t, "only the row that wasn't dismissed", shown(t, s), "c")
	want(t, "new rows", view(t, s, "prs").NewItems, []int{0})
	put(t, s, prs("", "b"))
	want(t, "when only dismissed rows are left", ids(s), "")
	put(t, s, prs("", "a", "b"))
	want(t, "a row that went and came back", shown(t, s), "a")
}

func TestADismissedTopicComesBackForWhatIsWorse(t *testing.T) {
	s, _ := newStore()
	two := rows("a", "b")
	put(t, s, Topic{ID: "prs", Text: "PRs", Items: two})
	s.Dismiss("prs")
	two = rows("a", "b")
	two[1].Level = "warn"
	put(t, s, Topic{ID: "prs", Text: "PRs", Items: two})
	want(t, "rows", shown(t, s), "b")
	want(t, "level", view(t, s, "prs").Level, "warn")
	s.Seen("prs")
	want(t, "level once seen", view(t, s, "prs").Level, "")
}

func TestMute(t *testing.T) {
	s, c := newStore()
	put(t, s, Topic{ID: "a", Text: "one"})
	put(t, s, Topic{ID: "b", Text: "two"})
	s.Mute("a", c.t.Add(time.Hour))
	s.Mute("b", time.Time{}) // until unmuted
	put(t, s, Topic{ID: "a", Text: "changed"})
	s.Delete("b")
	put(t, s, Topic{ID: "b", Text: "back"})
	want(t, "while muted", ids(s), "")
	want(t, "muted", len(s.Mutes()), 2)
	c.forward(time.Hour)
	want(t, "an hour later", ids(s), "a")
	c.forward(time.Hour)
	s.Unmute("b")
	want(t, "unmuted", ids(s), "a b")
}

func TestBadTopicsAreRefused(t *testing.T) {
	many := []Item{}
	for i := range 201 {
		many = append(many, Item{Text: fmt.Sprint(i)})
	}
	for name, topic := range map[string]Topic{
		"no id":                 {Text: "x"},
		"no text":               {ID: "a", Text: "  "},
		"unknown level":         {ID: "a", Text: "x", Level: "loud"},
		"negative ttl":          {ID: "a", Text: "x", TTL: -1},
		"negative stale":        {ID: "a", Text: "x", StaleAfter: -1},
		"ttl that overflows":    {ID: "a", Text: "x", TTL: 1 << 60},
		"stale that overflows":  {ID: "a", Text: "x", StaleAfter: 1 << 60},
		"201 items":             {ID: "a", Text: "x", Items: many},
		"item without text":     {ID: "a", Text: "x", Items: []Item{{URL: "https://x.test"}}},
		"link and command":      {ID: "a", Text: "x", URL: "https://x.test", Run: "true"},
		"both in an item":       {ID: "a", Text: "x", Items: []Item{{Text: "x", URL: "https://x.test", Run: "true"}}},
		"file link":             {ID: "a", Text: "x", URL: "file:///etc/passwd"},
		"script link":           {ID: "a", Text: "x", URL: "JavaScript:alert(1)"},
		"data link":             {ID: "a", Text: "x", URL: "data:text/html,x"},
		"vbscript link":         {ID: "a", Text: "x", URL: "vbscript:x"},
		"Windows path":          {ID: "a", Text: "x", URL: `C:\Windows\System32\calc.exe`},
		"Windows path, slashes": {ID: "a", Text: "x", URL: "d:/x.bat"},
		"Windows shell":         {ID: "a", Text: "x", URL: "shell:startup"},
		"Windows diagnostics":   {ID: "a", Text: "x", URL: "ms-msdt:/id"},
		"Windows search":        {ID: "a", Text: "x", URL: "search-ms:query=x"},
		"link without scheme":   {ID: "a", Text: "x", URL: "example.com"},
		"bad link in an item":   {ID: "a", Text: "x", Items: []Item{{Text: "x", URL: "file:///x"}}},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := newStore()
			if s.Put(topic) == nil {
				t.Error("accepted")
			}
			want(t, "topics", ids(s), "")
		})
	}
}

func TestAppLinksAreFine(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "x", URL: "obsidian://open?vault=Work"})
	put(t, s, Topic{ID: "b", Text: "x", URL: "orca://open"})
}

func TestTextIsOneLine(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: " one\n two\t", Items: []Item{{Text: "x\ny"}}})
	want(t, "text", view(t, s, "a").Text, "one two")
	want(t, "row", view(t, s, "a").Items[0].Text, "x y")
}

func TestAtMost200Topics(t *testing.T) {
	s, _ := newStore()
	for i := range 200 {
		put(t, s, Topic{ID: fmt.Sprint(i), Text: "x"})
	}
	if s.Put(Topic{ID: "extra", Text: "x"}) == nil {
		t.Error("the 201st was accepted")
	}
	put(t, s, Topic{ID: "7", Text: "replacing still works"})
	s.Dismiss("3") // a dismissed topic gives up its place when space is needed
	put(t, s, Topic{ID: "extra", Text: "x"})
}

func TestOnChange(t *testing.T) {
	s, _ := newStore()
	calls := 0
	s.OnChange(func() { calls++; s.Views() }) // must not deadlock
	put(t, s, Topic{ID: "a", Text: "x"})
	s.Seen("a")
	s.Seen("a") // already seen: nothing changed
	s.Mute("a", time.Time{})
	s.Unmute("a")
	s.Dismiss("a")
	s.Delete("a")
	want(t, "calls", calls, 6)
}

func TestViewsAreCopies(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "x", Items: rows("one")})
	view(t, s, "a").Items[0].Text = "changed"
	want(t, "row", view(t, s, "a").Items[0].Text, "one")
}

func TestHasCommand(t *testing.T) {
	want(t, "plain", Topic{Text: "x", URL: "https://x.test"}.HasCommand(), false)
	want(t, "topic", Topic{Run: "true"}.HasCommand(), true)
	want(t, "row", Topic{Items: []Item{{Text: "a"}, {Text: "b", Run: "true"}}}.HasCommand(), true)
}

func TestADismissedTopicStaysAwayAfterItsTime(t *testing.T) {
	for name, topic := range map[string]Topic{
		"a day": {ID: "a", Text: "x"}, "a minute": {ID: "a", Text: "x", TTL: 60}, "urgent": {ID: "a", Text: "x", Level: "urgent"},
	} {
		s, c := newStore()
		put(t, s, topic)
		s.Dismiss("a")
		c.forward(7 * 24 * time.Hour)
		put(t, s, topic)
		want(t, name+": after a week", ids(s), "")
		c.forward(31 * 24 * time.Hour)
		s.Views()
		want(t, name+": remembered after a month of silence", len(s.entries), 0)
	}
}

// Time goes on between two looks at the clock.
func TestNoChangeFallsBetweenTheViewsAndTheNextOne(t *testing.T) {
	c := &clock{time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}
	s := New(func() time.Time { c.forward(time.Second); return c.t })
	put(t, s, Topic{ID: "a", Text: "x", TTL: 10})
	for range 20 {
		if views, next := s.State(); len(views) > 0 && next.IsZero() {
			t.Fatal("the topic is shown, and nothing says when it goes")
		}
	}
}

func TestDismissingARow(t *testing.T) {
	s, _ := newStore()
	put(t, s, prs("", "a", "b", "c"))
	want(t, "dismissed", s.DismissRow("prs", rows("b")[0]), true)
	want(t, "again", s.DismissRow("prs", rows("b")[0]), false)
	want(t, "unknown row", s.DismissRow("prs", rows("z")[0]), false)
	want(t, "unknown topic", s.DismissRow("z", rows("b")[0]), false)
	want(t, "rows", shown(t, s), "a c")
	want(t, "new rows", view(t, s, "prs").NewItems, []int{0, 1})
	put(t, s, prs("warn", "a", "b", "c"))
	want(t, "after a repeat that is worse", shown(t, s), "a c")
	put(t, s, prs("", "a", "c"))
	put(t, s, prs("", "a", "b", "c"))
	want(t, "a row that went and came back", shown(t, s), "a b c")
}

func TestDismissingTheLastRowDismissesTheList(t *testing.T) {
	s, _ := newStore()
	put(t, s, prs("", "a", "b"))
	s.DismissRow("prs", rows("a")[0])
	s.DismissRow("prs", rows("b")[0])
	want(t, "topics", ids(s), "")
	put(t, s, prs("", "a", "b"))
	want(t, "after a repeat", ids(s), "")
	put(t, s, prs("", "a", "b", "c"))
	want(t, "after a new row", shown(t, s), "c")
}

func TestMutingARow(t *testing.T) {
	s, c := newStore()
	put(t, s, prs("", "a", "b"))
	s.MuteRow("prs", rows("a")[0], time.Time{})
	s.MuteRow("prs", rows("b")[0], c.t.Add(time.Hour))
	want(t, "with every row muted", ids(s), "")
	put(t, s, prs("", "c"))
	put(t, s, prs("", "a", "b", "c"))
	want(t, "rows that went and came back", shown(t, s), "c")
	s.SeenRow("prs", rows("c")[0])
	want(t, "new, from muted rows only", view(t, s, "prs").New, false)
	_, next := s.State()
	want(t, "next change", next, c.t.Add(time.Hour))

	path := filepath.Join(t.TempDir(), "topics.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	c.forward(time.Hour)
	s, err := Load(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "an hour later, after a restart", shown(t, s), "b c")
	muted := s.Mutes()
	want(t, "muted", len(muted), 1)
	s.UnmuteRow(muted[0].ID, muted[0].Row)
	want(t, "unmuted", shown(t, s), "a b c")
}

func TestMutesAreInTheOrderTheyEnd(t *testing.T) {
	s, c := newStore()
	put(t, s, Topic{ID: "a", Text: "Forever"})
	put(t, s, prs("", "x", "y"))
	s.Mute("a", time.Time{})
	s.Mute("gone", c.t.Add(2*time.Hour))
	s.MuteRow("prs", rows("x")[0], c.t.Add(time.Hour))
	names := func() string {
		out := []string{}
		for _, m := range s.Mutes() {
			out = append(out, m.ID+":"+m.Text)
		}
		return strings.Join(out, " ")
	}
	want(t, "mutes", names(), "prs:x gone: a:Forever")
	s.MuteRow("prs", Item{Text: "x", URL: rows("x")[0].URL}, c.t.Add(3*time.Hour)) // another end
	want(t, "after a change", names(), "gone: prs:x a:Forever")
	c.forward(2 * time.Hour)
	want(t, "later", names(), "prs:x a:Forever")
}

func TestUnseen(t *testing.T) {
	s, _ := newStore()
	put(t, s, Topic{ID: "a", Text: "A", Quiet: true})
	s.Unseen("a")
	want(t, "a topic", view(t, s, "a").New, true)
	put(t, s, Topic{ID: "a", Text: "A", Quiet: true})
	want(t, "posted again", view(t, s, "a").New, true)
	s.Seen("a")
	want(t, "seen again", view(t, s, "a").New, false)

	put(t, s, Topic{ID: "l", Text: "L", Items: rows("one", "two", "three", "four")})
	s.Seen("l")
	s.DismissRow("l", rows("two")[0])
	s.MuteRow("l", rows("three")[0], time.Time{})
	s.UnseenRow("l", rows("four")[0])
	want(t, "a row", view(t, s, "l").NewItems, []int{1})
	s.UnseenRow("l", rows("five")[0])
	want(t, "a row that isn't there", view(t, s, "l").NewItems, []int{1})
	s.Unseen("l")
	want(t, "a list", view(t, s, "l").NewItems, []int{0, 1})
	s.UnmuteRow("l", rows("three")[0].key())
	want(t, "not what was muted", view(t, s, "l").NewItems, []int{0, 2})
	s.Unseen("nothing")
}

func TestActions(t *testing.T) {
	s := New(time.Now)
	agent, pr := Action{Name: " Open\nagent ", Run: "agent"}, Action{Name: "PR", URL: "https://x.test/1"}
	if err := s.Put(Topic{ID: "a", Text: "A", Actions: []Action{agent, pr}}); err != nil {
		t.Fatal(err)
	}
	if v := s.Views()[0]; v.Run != "agent" || v.URL != "" || v.Actions[0].Name != "Open agent" {
		t.Errorf("a click does the first one: %+v", v)
	}
	s.Put(Topic{ID: "a", Text: "A", URL: "https://x.test/2", Actions: []Action{agent, pr}})
	if v := s.Views()[0]; v.Run != "" || v.URL != "https://x.test/2" {
		t.Errorf("unless there is a link: %+v", v)
	}
	s.Seen("a")
	s.Put(Topic{ID: "a", Text: "A", URL: "https://x.test/2", Actions: []Action{pr}})
	if v := s.Views()[0]; v.New || len(v.Actions) != 1 {
		t.Errorf("other buttons are no news: %+v", v)
	}
	for what, bad := range map[string]Topic{
		"no name":        {Actions: []Action{{URL: "https://x.test"}}},
		"nothing to do":  {Actions: []Action{{Name: "a"}}},
		"both":           {Actions: []Action{{Name: "a", URL: "https://x.test", Run: "b"}}},
		"file":           {Actions: []Action{{Name: "a", URL: "file:///etc/hosts"}}},
		"too many":       {Actions: make([]Action, maxActions+1)},
		"file, in a row": {Items: []Item{{Text: "a", Actions: []Action{{Name: "a", URL: "file:///etc/hosts"}}}}},
	} {
		bad.ID, bad.Text = "bad", "Bad"
		if s.Put(bad) == nil {
			t.Errorf("%s: accepted", what)
		}
	}
}

func TestDetailsAndTheirAge(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	s := New(func() time.Time { return now })
	put := func(detail, second string) View {
		t.Helper()
		err := s.Put(Topic{ID: "a", Text: "A", Detail: " one\r\ntwo ", Items: []Item{{Text: "x", Detail: detail}, {Text: "y", Detail: second}}})
		if err != nil {
			t.Fatal(err)
		}
		return s.Views()[0]
	}
	first := now
	v := put("d", "")
	if v.Detail != "one\ntwo" || !v.Since.Equal(first) || !v.ItemSince[0].Equal(first) {
		t.Errorf("first: %+v", v)
	}
	s.Seen("a")
	now = now.Add(time.Hour)
	v = put("d", "new")
	if v.New || !v.Since.Equal(first) || !v.ItemSince[0].Equal(first) || !v.ItemSince[1].Equal(now) {
		t.Errorf("only the second row changed, and a detail is no news: %+v", v)
	}
	if s.Put(Topic{ID: "b", Text: "B", Detail: strings.Repeat("x", maxDetail+1)}) == nil {
		t.Error("a very long detail was accepted")
	}
}

func TestARowThatGetsWorseIsNews(t *testing.T) {
	s := New(time.Now)
	put := func(level string, quiet bool) {
		t.Helper()
		if err := s.Put(Topic{ID: "a", Text: "A", Quiet: quiet, Items: []Item{{Text: "x", Level: level}, {Text: "y"}}}); err != nil {
			t.Fatal(err)
		}
	}
	news := func() string { return fmt.Sprint(s.Views()[0].NewItems) }
	put("warn", false)
	s.Seen("a")
	put("good", false)
	if news() != "[]" {
		t.Errorf("better: %s", news())
	}
	put("warn", true)
	if news() != "[]" {
		t.Errorf("quiet: %s", news())
	}
	s.DismissRow("a", Item{Text: "x"})
	put("urgent", false)
	if news() != "[0]" || len(s.Views()[0].Items) != 2 {
		t.Errorf("worse, and dismissed before: %+v", s.Views()[0])
	}
	if s.Put(Topic{ID: "b", Text: "B", Items: []Item{{Text: "x", Level: "bad"}}}) == nil {
		t.Error("an unknown level was accepted")
	}
}

func putRow(t *testing.T, s *Store, topic string, it Item) {
	t.Helper()
	if err := s.PutItem(topic, it); err != nil {
		t.Fatal(err)
	}
}

func names(s *Store) string {
	out := []string{}
	for _, v := range s.Views() {
		for i, it := range v.Items {
			mark := ""
			if slices.Contains(v.NewItems, i) {
				mark = "*"
			}
			out = append(out, it.ID+mark)
		}
	}
	return strings.Join(out, " ")
}

func TestItemsInATopic(t *testing.T) {
	s, c := newStore()
	topic := func(text string) {
		t.Helper()
		if err := s.PutTopic("prs", text, "f09b"); err != nil {
			t.Fatal(err)
		}
	}
	topic("PRs")
	want(t, "without items", ids(s), "")
	putRow(t, s, "prs", Item{ID: "1", Text: "one", URL: "https://x.test/1"})
	putRow(t, s, "prs", Item{ID: "2", Text: "two", Quiet: true})
	want(t, "items, with the new ones", names(s), "1* 2")
	s.Seen("prs")
	since := c.t
	c.forward(time.Hour)

	putRow(t, s, "prs", Item{ID: "1", Text: "one", URL: "https://x.test/1", Detail: "more"})
	want(t, "a detail is no news", names(s), "1 2")
	want(t, "but it is a change", view(t, s, "prs").ItemSince, []time.Time{c.t, since})
	putRow(t, s, "prs", Item{ID: "1", Text: "one, reworded", Quiet: true})
	want(t, "quiet", names(s), "1 2")
	putRow(t, s, "prs", Item{ID: "1", Text: "one, reworded again"})
	want(t, "another text, in its place", names(s), "1* 2")
	s.SeenRow("prs", Item{ID: "1"})
	want(t, "seen by its id", names(s), "1 2")
	topic("All PRs")
	want(t, "a renamed topic", view(t, s, "prs").Text+" "+names(s), "All PRs 1 2")

	s.DismissRow("prs", Item{ID: "2"})
	want(t, "dismissed", names(s), "1")
	putRow(t, s, "prs", Item{ID: "2", Text: "two"})
	want(t, "nothing new to say", names(s), "1")
	putRow(t, s, "prs", Item{ID: "2", Text: "two", Level: "warn"})
	want(t, "worse", names(s), "1 2*")

	if err := s.PutItems("prs", []Item{{ID: "2", Text: "two", Level: "warn"}, {ID: "3", Text: "three"}}); err != nil {
		t.Fatal(err)
	}
	want(t, "all at once", names(s), "2* 3*")
	for what, bad := range map[string][]Item{
		"no id": {{Text: "x"}}, "no text": {{ID: "x"}}, "ttl": {{ID: "x", Text: "x", TTL: -1}}, "file": {{ID: "x", Text: "x", URL: "file:///x"}},
		"level": {{ID: "x", Text: "x", Level: "loud"}},
	} {
		if s.PutItem("prs", bad[0]) == nil || s.PutItem("", bad[0]) == nil || s.PutItems("prs", bad) == nil {
			t.Errorf("%s: accepted", what)
		}
	}
	if s.PutItems("prs", []Item{{ID: "1", Text: "a"}, {ID: "1", Text: "b"}}) == nil {
		t.Error("two items with the same id were accepted")
	}
	want(t, "after what was refused", names(s), "2* 3*")
}

func TestAnItemAndATopicNeedDifferentNames(t *testing.T) {
	s, _ := newStore()
	putRow(t, s, "", Item{ID: "a", Text: "one"})
	if s.PutTopic("a", "A", "") == nil || s.PutItem("a", Item{ID: "1", Text: "x"}) == nil || s.RemoveTopic("a") == nil {
		t.Error("an item was taken for a topic")
	}
	s.PutTopic("b", "B", "")
	putRow(t, s, "b", Item{ID: "a", Text: "the same name, in a topic"})
	if s.PutItem("", Item{ID: "b", Text: "x"}) == nil || s.RemoveItem("", "b") == nil {
		t.Error("a topic was taken for an item")
	}
	want(t, "both", ids(s), "a b")
	if err := errors.Join(s.RemoveItem("", "a"), s.RemoveItem("b", "a"), s.RemoveTopic("b")); err != nil {
		t.Errorf("removing: %v", err)
	}
}

func TestATopicStaysKnownWithoutItems(t *testing.T) {
	s, c := newStore()
	s.PutTopic("prs", "PRs", "")
	putRow(t, s, "prs", Item{ID: "1", Text: "one"})
	if err := s.RemoveItem("prs", "2"); err == nil || err.Error() != "no such item: 2" {
		t.Errorf("an item that isn't there: %v", err)
	}
	if err := s.RemoveItem("prs", "1"); err != nil {
		t.Fatal(err)
	}
	want(t, "hidden", ids(s), "")

	c.forward(500 * 24 * time.Hour)
	path := filepath.Join(t.TempDir(), "topics.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "hidden after a restart, much later", ids(s), "")
	putRow(t, s, "prs", Item{ID: "3", Text: "three", Quiet: true})
	want(t, "back", ids(s)+" "+names(s), "prs 3")
}

func TestItemsInATopicGoByThemselves(t *testing.T) {
	s, c := newStore()
	s.PutTopic("prs", "PRs", "")
	putRow(t, s, "prs", Item{ID: "1", Text: "one", TTL: 60, StaleAfter: 20})
	putRow(t, s, "prs", Item{ID: "2", Text: "two"})
	putRow(t, s, "prs", Item{ID: "3", Text: "three", Level: "urgent"})
	if _, next := s.State(); !next.Equal(c.t.Add(20 * time.Second)) {
		t.Errorf("next change: %v", next)
	}
	c.forward(30 * time.Second)
	want(t, "stale", view(t, s, "prs").ItemStale, []bool{true, false, false})
	if _, next := s.State(); !next.Equal(c.t.Add(30 * time.Second)) {
		t.Errorf("next change: %v", next)
	}
	c.forward(30 * time.Second)
	want(t, "after a minute", names(s), "2* 3*")
	s.PutTopic("prs", "Other", "") // that doesn't renew them
	c.forward(24 * time.Hour)
	want(t, "after a day, only what is urgent", names(s), "3*")
	s.DismissRow("prs", Item{ID: "3"})
	c.forward(28 * 24 * time.Hour)
	putRow(t, s, "prs", Item{ID: "3", Text: "three", Level: "urgent"})
	want(t, "still dismissed after weeks", names(s), "")
}

func TestListsFromBeforeVersion3(t *testing.T) {
	path := filepath.Join(t.TempDir(), "topics.json")
	c := &clock{time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}
	old := `{"entries":[{"topic":{"id":"prs","text":"PRs","level":"warn","items":[{"text":"a","url":"https://x.test/a"}]},"updated":"2026-12-30T08:00:00Z","new_rows":{"https://x.test/a":true}}],"mutes":{}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "rows", shown(t, s), "a")
	putRow(t, s, "prs", Item{ID: "b", Text: "b"})
	want(t, "as a topic", shown(t, s), "a b")
	c.forward(23 * time.Hour)
	want(t, "a day after it was posted", shown(t, s), "b")
}

func TestAnItemMakesItsTopic(t *testing.T) {
	s, _ := newStore()
	putRow(t, s, "prs", Item{ID: "1", Text: "one", Quiet: true})
	want(t, "text", view(t, s, "prs").Text, "prs")
	want(t, "new, with a quiet item", view(t, s, "prs").New, false)
	s.PutTopic("prs", "PRs for review", "f09b")
	putRow(t, s, "prs", Item{ID: "2", Text: "two"})
	want(t, "named later", view(t, s, "prs").Text+" "+names(s), "PRs for review 1 2*")

	s.RemoveItem("prs", "1")
	s.RemoveItem("prs", "2")
	want(t, "without items", ids(s), "")
	putRow(t, s, "prs", Item{ID: "3", Text: "three"})
	want(t, "its text is remembered", view(t, s, "prs").Text, "PRs for review")

	s.RemoveItem("prs", "3")
	putRow(t, s, "", Item{ID: "prs", Text: "by itself"})
	want(t, "an item can have the name of a topic nobody sees", view(t, s, "prs").Text, "by itself")
}

func TestManyAgentsMakeTheSameTopic(t *testing.T) {
	s, _ := newStore()
	var wait sync.WaitGroup
	for i := range 40 {
		wait.Go(func() {
			s.PutTopic("prs", "PRs", "")
			s.PutItem("prs", Item{ID: fmt.Sprint(i), Text: "x"})
		})
	}
	wait.Wait()
	want(t, "items", len(view(t, s, "prs").Items), 40)
}

func TestHiddenTopicsMakeRoom(t *testing.T) {
	s, _ := newStore()
	for i := range maxTopics {
		s.PutTopic(fmt.Sprint(i), "x", "")
	}
	putRow(t, s, "prs", Item{ID: "1", Text: "one"})
	want(t, "topics", ids(s), "prs")
}

func TestWhatComesBackIsLast(t *testing.T) {
	for name, c := range map[string]struct {
		do   func(s *Store, c *clock)
		want string
	}{
		"dismissed, and then it says something else": {func(s *Store, _ *clock) { s.Dismiss("a"); s.Put(Topic{ID: "a", Text: "news"}) }, "prs c a"},
		"dismissed by mistake":                       {func(s *Store, _ *clock) { s.Dismiss("a"); s.Undismiss(View{Topic: Topic{ID: "a"}}) }, "a prs c"},
		"it only changes":                            {func(s *Store, _ *clock) { s.Put(Topic{ID: "a", Text: "news"}) }, "a prs c"},
		"a topic that was empty": {func(s *Store, _ *clock) {
			s.RemoveItem("prs", "1")
			s.PutItem("prs", Item{ID: "2", Text: "two"})
		}, "a c prs"},
		"a new row":           {func(s *Store, _ *clock) { s.PutItem("prs", Item{ID: "2", Text: "two"}) }, "a prs c"},
		"unmuted":             {func(s *Store, _ *clock) { s.Mute("a", time.Time{}); s.Unmute("a") }, "prs c a"},
		"a mute that ran out": {func(s *Store, c *clock) { s.Mute("a", c.now().Add(time.Minute)); c.forward(time.Hour) }, "prs c a"},
	} {
		s, k := newStore()
		s.Put(Topic{ID: "a", Text: "a"})
		s.PutItem("prs", Item{ID: "1", Text: "one"})
		s.Put(Topic{ID: "c", Text: "c"})
		c.do(s, k)
		want(t, name, ids(s), c.want)
	}
}

func TestADismissedRowThatComesBackIsLast(t *testing.T) {
	s, _ := newStore()
	for _, id := range []string{"1", "2", "3"} {
		s.PutItem("prs", Item{ID: id, Text: id})
	}
	s.DismissRow("prs", Item{ID: "1"})
	s.PutItem("prs", Item{ID: "1", Text: "1"})
	want(t, "no news", len(s.Views()[0].Items), 2)
	s.PutItem("prs", Item{ID: "1", Text: "news"})
	want(t, "last", s.Views()[0].Items[2].Text, "news")
}
