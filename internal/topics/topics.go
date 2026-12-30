// Package topics holds what is on the bar and every rule about it. It knows nothing about windows.
package topics

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxTopics  = 200
	maxItems   = 200
	maxActions = 8
	maxID      = 200
	maxSeconds = 10 * 365 * 24 * 60 * 60
	defaultTTL = 24 * time.Hour
	remembered = 30 * 24 * time.Hour // how long a dismissal outlives the last post

	MaxTTL = maxSeconds // for what must not go by itself
)

// ranks orders levels by how bad they are.
var ranks = map[string]int{"": 0, "info": 0, "good": 0, "warn": 1, "urgent": 2}

// Action is one of several things to do with a topic or a row, each with a button of its own.
type Action struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
	Run  string `json:"run,omitempty"`
}

type Item struct {
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Run  string `json:"run,omitempty"` // a shell command, instead of a link
	Icon string `json:"icon,omitempty"`
	Note string `json:"note,omitempty"`

	Actions []Action `json:"actions,omitempty"` // a click does the first one, unless there is a link or command too
}

// Topic is what a source sends. Items nil means a plain topic; an empty list removes the topic.
type Topic struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	Icon       string   `json:"icon,omitempty"`
	Level      string   `json:"level,omitempty"`
	URL        string   `json:"url,omitempty"`
	Run        string   `json:"run,omitempty"` // a shell command, instead of a link
	Items      []Item   `json:"items,omitempty"`
	Actions    []Action `json:"actions,omitempty"` // not for a list: its rows have their own
	TTL        int      `json:"ttl,omitempty"`
	StaleAfter int      `json:"stale_after,omitempty"`
	Quiet      bool     `json:"quiet,omitempty"`
}

// View is a topic as the bar shows it.
type View struct {
	Topic
	New      bool  `json:"new"`
	Stale    bool  `json:"stale"`
	NewItems []int `json:"new_items,omitempty"`
}

// entry is a topic and what has happened to it since it arrived.
type entry struct {
	Topic     Topic           `json:"topic"`
	Updated   time.Time       `json:"updated"`
	Fresh     bool            `json:"fresh,omitempty"`    // the topic itself is new
	NewRows   map[string]bool `json:"new_rows,omitempty"` // keys of the rows that are new
	Dismissed bool            `json:"dismissed,omitempty"`
	GoneRows  map[string]bool `json:"gone_rows,omitempty"` // keys of the rows that were dismissed
}

// RowMute hides one row of a list, also when the source drops it and adds it again.
type RowMute struct {
	ID    string    `json:"id"`
	Row   string    `json:"row"`  // its key
	Text  string    `json:"text"` // for the user
	Until time.Time `json:"until"`
}

// Store is safe to use from several goroutines.
type Store struct {
	saving   sync.Mutex // taken before mu
	mu       sync.Mutex
	now      func() time.Time
	entries  []*entry
	mutes    map[string]time.Time // the zero time means until unmuted
	rowMutes []RowMute
	onChange []func()
}

func New(now func() time.Time) *Store {
	return &Store{now: now, mutes: map[string]time.Time{}}
}

// OnChange adds a function to call after every change.
func (s *Store) OnChange(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onChange = append(s.onChange, f)
}

// change runs f with the lock held, then tells the listeners if f says something changed.
func (s *Store) change(f func(now time.Time) bool) bool {
	s.mu.Lock()
	// Round drops the monotonic clock, which stands still while a Mac sleeps.
	now := s.now().Round(0)
	s.purge(now)
	changed := f(now)
	listeners := slices.Clone(s.onChange)
	s.mu.Unlock()
	if changed {
		for _, tell := range listeners {
			tell()
		}
	}
	return changed
}

// purge forgets what has run out.
func (s *Store) purge(now time.Time) {
	s.entries = slices.DeleteFunc(s.entries, func(e *entry) bool {
		at, ok := e.expires()
		return ok && !now.Before(at)
	})
	for id, until := range s.mutes {
		if !until.IsZero() && !now.Before(until) {
			delete(s.mutes, id)
		}
	}
	s.rowMutes = slices.DeleteFunc(s.rowMutes, func(m RowMute) bool { return !m.Until.IsZero() && !now.Before(m.Until) })
}

func (s *Store) rowMuted(id, key string) bool {
	return slices.ContainsFunc(s.rowMutes, func(m RowMute) bool { return m.ID == id && m.Row == key })
}

func (e *entry) expires() (time.Time, bool) {
	switch {
	case e.Dismissed: // it has to stay known, or the same news would come back
		return e.Updated.Add(max(remembered, time.Duration(e.Topic.TTL)*time.Second)), true
	case e.Topic.TTL > 0:
		return e.Updated.Add(time.Duration(e.Topic.TTL) * time.Second), true
	case e.Topic.Level == "urgent":
		return time.Time{}, false
	}
	return e.Updated.Add(defaultTTL), true
}

func (e *entry) stale() (time.Time, bool) {
	return e.Updated.Add(time.Duration(e.Topic.StaleAfter) * time.Second), e.Topic.StaleAfter > 0
}

func (s *Store) index(id string) int {
	return slices.IndexFunc(s.entries, func(e *entry) bool { return e.Topic.ID == id })
}

// Put adds a topic or replaces the one with the same id.
func (s *Store) Put(t Topic) error {
	t, err := clean(t)
	if err != nil {
		return err
	}
	if t.Items != nil && len(t.Items) == 0 {
		s.Delete(t.ID)
		return nil
	}
	s.change(func(now time.Time) bool {
		if i := s.index(t.ID); i >= 0 {
			s.entries[i].replace(t, now)
			return true
		}
		if len(s.entries) >= maxTopics {
			i := slices.IndexFunc(s.entries, func(e *entry) bool { return e.Dismissed })
			if i < 0 {
				err = fmt.Errorf("there are already %d topics", maxTopics)
				return false
			}
			s.entries = slices.Delete(s.entries, i, i+1)
		}
		e := &entry{Topic: t, Updated: now}
		e.markNew()
		s.entries = append(s.entries, e)
		return true
	})
	return err
}

func (e *entry) markNew() {
	if e.Topic.Quiet {
		return
	}
	if e.Topic.Items == nil {
		e.Fresh = true
		return
	}
	e.NewRows = map[string]bool{}
	for _, it := range e.Topic.Items {
		e.NewRows[it.key()] = true
	}
}

func (e *entry) replace(t Topic, now time.Time) {
	old := e.Topic
	e.Topic, e.Updated = t, now
	if (old.Items == nil) != (t.Items == nil) {
		e.Fresh, e.NewRows, e.GoneRows = false, nil, nil
		e.markNew()
		e.Dismissed = e.Dismissed && t.Quiet
		return
	}
	if t.Items == nil {
		if !t.Quiet && (old.Text != t.Text || old.URL != t.URL || old.Run != t.Run || old.Level != t.Level) {
			e.Fresh, e.Dismissed = true, false
		}
		return
	}
	worse := !t.Quiet && ranks[t.Level] > ranks[old.Level]
	e.Fresh = e.Fresh || worse
	had := map[string]bool{}
	for _, it := range old.Items {
		had[it.key()] = true
	}
	isNew, gone, left, added := map[string]bool{}, map[string]bool{}, false, false
	for _, it := range t.Items {
		k := it.key()
		if e.NewRows[k] || !had[k] && !t.Quiet {
			isNew[k] = true
		}
		if e.GoneRows[k] {
			gone[k] = true
		} else {
			left = true
		}
		added = added || !had[k] && !t.Quiet
	}
	e.NewRows, e.GoneRows = isNew, gone
	switch {
	case added:
		e.Dismissed = false
	case worse && (e.Dismissed || !left): // no row says what got worse, so they all come back
		e.Dismissed, e.GoneRows = false, nil
	case !left:
		e.Dismissed = true
	}
}

// key tells rows apart: by link, or by text when there is none.
func (i Item) key() string {
	if i.URL != "" {
		return i.URL
	}
	return i.Text
}

// Delete removes a topic and says whether it was there.
func (s *Store) Delete(id string) bool {
	return s.change(func(time.Time) bool {
		i := s.index(id)
		if i >= 0 {
			s.entries = slices.Delete(s.entries, i, i+1)
		}
		return i >= 0
	})
}

// Views returns what belongs on the bar, in order of arrival.
func (s *Store) Views() []View {
	views, _ := s.State()
	return views
}

// State is Views and the next moment they change with nobody doing anything; zero if they won't. Both are for the
// same moment, so no change can fall between them.
func (s *Store) State() (views []View, next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.purge(now)
	views = []View{}
	for _, e := range s.entries {
		if _, muted := s.mutes[e.Topic.ID]; muted || e.Dismissed {
			continue
		}
		v := View{Topic: e.Topic, New: e.Fresh}
		v.Items = slices.DeleteFunc(slices.Clone(e.Topic.Items), func(it Item) bool {
			return e.GoneRows[it.key()] || s.rowMuted(e.Topic.ID, it.key())
		})
		if e.Topic.Items != nil && len(v.Items) == 0 {
			continue // the rest is dismissed or muted
		}
		at, ok := e.stale()
		v.Stale = ok && !now.Before(at)
		for i, it := range v.Items {
			if e.NewRows[it.key()] {
				v.NewItems, v.New = append(v.NewItems, i), true
			}
		}
		views = append(views, v)
	}

	consider := func(at time.Time, ok bool) {
		if ok && at.After(now) && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	for _, e := range s.entries {
		consider(e.expires())
		consider(e.stale())
	}
	for _, until := range s.mutes {
		consider(until, !until.IsZero())
	}
	for _, m := range s.rowMutes {
		consider(m.Until, !m.Until.IsZero())
	}
	return views, next
}

func (e *entry) isNew() bool { return e.Fresh || len(e.NewRows) > 0 }

func (e *entry) see() bool {
	wasNew := e.isNew()
	e.Fresh, e.NewRows = false, nil
	return wasNew
}

// Seen is for a whole topic, with all its rows.
func (s *Store) Seen(id string) {
	s.change(func(time.Time) bool {
		i := s.index(id)
		return i >= 0 && s.entries[i].see()
	})
}

// Opened says that a list was opened. That shows its level, but its new rows stay new until they are clicked.
func (s *Store) Opened(id string) {
	s.change(func(time.Time) bool {
		i := s.index(id)
		if i < 0 || !s.entries[i].Fresh {
			return false
		}
		s.entries[i].Fresh = false
		return true
	})
}

// SeenRow says that a row of a list was clicked.
func (s *Store) SeenRow(id string, it Item) {
	s.change(func(time.Time) bool {
		i := s.index(id)
		if i < 0 || !s.entries[i].NewRows[it.key()] {
			return false
		}
		delete(s.entries[i].NewRows, it.key())
		return true
	})
}

// Unseen makes a topic new again, or a list with every row that shows. It stays so until it is seen.
func (s *Store) Unseen(id string) {
	s.change(func(time.Time) bool {
		i := s.index(id)
		if i < 0 {
			return false
		}
		e := s.entries[i]
		if e.Topic.Items == nil {
			was := e.Fresh
			e.Fresh = true
			return !was
		}
		any := false
		for _, it := range e.Topic.Items {
			any = s.unseeRow(e, it.key()) || any
		}
		return any
	})
}

// UnseenRow is Unseen for one row of a list.
func (s *Store) UnseenRow(id string, it Item) {
	s.change(func(time.Time) bool {
		i := s.index(id)
		return i >= 0 && s.unseeRow(s.entries[i], it.key())
	})
}

func (s *Store) unseeRow(e *entry, key string) bool {
	there := slices.ContainsFunc(e.Topic.Items, func(it Item) bool { return it.key() == key })
	if !there || e.NewRows[key] || e.GoneRows[key] || s.rowMuted(e.Topic.ID, key) {
		return false
	}
	if e.NewRows == nil {
		e.NewRows = map[string]bool{}
	}
	e.NewRows[key] = true
	return true
}

func (s *Store) SeenAll() {
	s.change(func(time.Time) bool {
		any := false
		for _, e := range s.entries {
			any = e.see() || any
		}
		return any
	})
}

// Dismiss hides a topic until its content changes. A list goes with all its rows: it comes back for a new row, without
// the ones that were dismissed, or with all of them when only its level got worse.
func (s *Store) Dismiss(id string) bool {
	return s.change(func(time.Time) bool {
		i := s.index(id)
		if i < 0 || s.entries[i].Dismissed {
			return false
		}
		e := s.entries[i]
		e.Dismissed = true
		if e.Topic.Items != nil {
			e.see()
			e.GoneRows = map[string]bool{}
			for _, it := range e.Topic.Items {
				e.GoneRows[it.key()] = true
			}
		}
		return true
	})
}

// DismissRow hides one row of a list for as long as the source keeps sending it. With the last row, the list goes too.
func (s *Store) DismissRow(id string, it Item) bool {
	return s.change(func(time.Time) bool {
		i, k := s.index(id), it.key()
		if i < 0 {
			return false
		}
		e := s.entries[i]
		if e.GoneRows[k] || !slices.ContainsFunc(e.Topic.Items, func(it Item) bool { return it.key() == k }) {
			return false
		}
		if e.GoneRows == nil {
			e.GoneRows = map[string]bool{}
		}
		e.GoneRows[k] = true
		delete(e.NewRows, k)
		if !slices.ContainsFunc(e.Topic.Items, func(it Item) bool { return !e.GoneRows[it.key()] }) {
			e.Dismissed = true
			e.see()
		}
		return true
	})
}

// Mute hides a topic, whatever it says, until the given time; the zero time means until Unmute.
func (s *Store) Mute(id string, until time.Time) {
	s.change(func(time.Time) bool {
		s.mutes[id] = until.Round(0)
		return true
	})
}

func (s *Store) Unmute(id string) {
	s.change(func(time.Time) bool {
		_, was := s.mutes[id]
		delete(s.mutes, id)
		return was
	})
}

// MuteRow is Mute for one row of a list.
func (s *Store) MuteRow(id string, it Item, until time.Time) {
	s.change(func(time.Time) bool {
		s.dropRowMute(id, it.key())
		s.rowMutes = append(s.rowMutes, RowMute{id, it.key(), it.Text, until.Round(0)})
		return true
	})
}

// UnmuteRow takes the row's key, as in RowMute.
func (s *Store) UnmuteRow(id, key string) {
	s.change(func(time.Time) bool { return s.dropRowMute(id, key) })
}

func (s *Store) dropRowMute(id, key string) bool {
	n := len(s.rowMutes)
	s.rowMutes = slices.DeleteFunc(s.rowMutes, func(m RowMute) bool { return m.ID == id && m.Row == key })
	return len(s.rowMutes) < n
}

// Mute is a topic or a row that is muted, for a list of them.
type Mute struct {
	ID    string
	Row   string // the row's key; empty for a whole topic
	Text  string // empty if the topic isn't there now
	Until time.Time
}

// Mutes returns everything that is muted: first what ends soonest, and last what has no end.
func (s *Store) Mutes() []Mute {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purge(s.now())
	all := []Mute{}
	for id, until := range s.mutes {
		m := Mute{ID: id, Until: until}
		if i := s.index(id); i >= 0 {
			m.Text = s.entries[i].Topic.Text
		}
		all = append(all, m)
	}
	for _, m := range s.rowMutes {
		all = append(all, Mute(m))
	}
	slices.SortFunc(all, func(a, b Mute) int {
		if a.Until.IsZero() != b.Until.IsZero() {
			if a.Until.IsZero() {
				return 1
			}
			return -1
		}
		return cmp.Or(a.Until.Compare(b.Until), strings.Compare(a.ID, b.ID), strings.Compare(a.Row, b.Row))
	})
	return all
}

// clean checks a topic and puts its texts on one line.
func clean(t Topic) (Topic, error) {
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	t.Text = oneLine(t.Text)
	switch _, known := ranks[t.Level]; {
	case t.ID == "":
		return t, errors.New("id is required")
	case len(t.ID) > maxID:
		return t, fmt.Errorf("id is longer than %d bytes", maxID)
	case t.Text == "":
		return t, errors.New("text is required")
	case !known:
		return t, fmt.Errorf("unknown level %q: use info, good, warn or urgent", t.Level)
	case t.TTL < 0 || t.TTL > maxSeconds:
		return t, errors.New("ttl must be a number of seconds, at most ten years")
	case t.StaleAfter < 0 || t.StaleAfter > maxSeconds:
		return t, errors.New("stale_after must be a number of seconds, at most ten years")
	case len(t.Items) > maxItems:
		return t, fmt.Errorf("more than %d items", maxItems)
	case t.URL != "" && t.Run != "":
		return t, errors.New("use url or run, not both")
	}
	if t.Items != nil && t.Actions != nil {
		return t, errors.New("the actions of a list belong to its items")
	}
	var err error
	if t.Actions, err = cleanActions(t.Actions, &t.URL, &t.Run); err != nil {
		return t, err
	}
	if err := CheckLink(t.URL); err != nil {
		return t, err
	}
	t.Items = slices.Clone(t.Items)
	for i := range t.Items {
		it := &t.Items[i]
		it.Text, it.Note = oneLine(it.Text), oneLine(it.Note)
		if it.Text == "" {
			return t, fmt.Errorf("item %d: text is required", i+1)
		}
		if it.URL != "" && it.Run != "" {
			return t, fmt.Errorf("item %d: use url or run, not both", i+1)
		}
		if it.Actions, err = cleanActions(it.Actions, &it.URL, &it.Run); err != nil {
			return t, fmt.Errorf("item %d: %w", i+1, err)
		}
		if err := CheckLink(it.URL); err != nil {
			return t, fmt.Errorf("item %d: %w", i+1, err)
		}
	}
	return t, nil
}

// cleanActions also makes the first action what a click does, if nothing else is.
func cleanActions(actions []Action, link, run *string) ([]Action, error) {
	actions = slices.Clone(actions)
	if len(actions) > maxActions {
		return nil, fmt.Errorf("more than %d actions", maxActions)
	}
	for i := range actions {
		a := &actions[i]
		a.Name = strings.Join(strings.Fields(a.Name), " ")
		if a.Name == "" {
			return nil, fmt.Errorf("action %d: name is required", i+1)
		}
		if (a.URL == "") == (a.Run == "") {
			return nil, fmt.Errorf("action %q: use either url or run", a.Name)
		}
		if err := CheckLink(a.URL); err != nil {
			return nil, fmt.Errorf("action %q: %w", a.Name, err)
		}
	}
	if len(actions) > 0 && *link == "" && *run == "" {
		*link, *run = actions[0].URL, actions[0].Run
	}
	return actions, nil
}

// CheckLink refuses links that could run something or open a local file. No link is fine.
func CheckLink(link string) error {
	if link == "" {
		return nil
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme == "" {
		return fmt.Errorf("not a full link: %q", link)
	}
	if len(u.Scheme) == 1 {
		return errors.New("links to files are not allowed") // C:\... looks like a scheme called c
	}
	switch strings.ToLower(u.Scheme) {
	case "file", "javascript", "data", "vbscript", "shell", "ms-msdt", "search-ms":
		return fmt.Errorf("%s links are not allowed", u.Scheme)
	}
	return nil
}

// HasCommand says whether the topic or one of its rows can run something.
func (t Topic) HasCommand() bool {
	runs := func(actions []Action) bool {
		return slices.ContainsFunc(actions, func(a Action) bool { return a.Run != "" })
	}
	return t.Run != "" || runs(t.Actions) || slices.ContainsFunc(t.Items, func(i Item) bool { return i.Run != "" || runs(i.Actions) })
}
