// Package topics holds what is on the bar and every rule about it. It knows nothing about windows.
package topics

import (
	"cmp"
	"encoding/json"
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
	maxDetail  = 2000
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

// Item is something with news. It is on the bar by itself, or in a topic, where it is a row of the list. Its id counts
// within the topic.
type Item struct {
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Run  string `json:"run,omitempty"` // a shell command, instead of a link
	Icon string `json:"icon,omitempty"`

	Level      string `json:"level,omitempty"`
	Detail     string `json:"detail,omitempty"` // shows when the pointer rests on it
	TTL        int    `json:"ttl,omitempty"`
	StaleAfter int    `json:"stale_after,omitempty"`
	Quiet      bool   `json:"quiet,omitempty"`

	Actions []Action `json:"actions,omitempty"` // a click does the first one, unless there is a link or command too

	Renderer string          `json:"renderer,omitempty"` // of a plugin, which draws the card
	Data     json.RawMessage `json:"data,omitempty"`     // for the renderer. It is added to the history, and not kept here
}

// Topic is something on the bar: an item by itself, if Items is nil, or else a topic with its items. A topic has only
// a text and an icon of its own. See items.go for what sources can do with them.
type Topic struct {
	ID         string   `json:"id"`
	Text       string   `json:"text"`
	Icon       string   `json:"icon,omitempty"`
	Level      string   `json:"level,omitempty"`
	Detail     string   `json:"detail,omitempty"` // shows when the pointer rests on it
	URL        string   `json:"url,omitempty"`
	Run        string   `json:"run,omitempty"` // a shell command, instead of a link
	Items      []Item   `json:"items,omitempty"`
	Actions    []Action `json:"actions,omitempty"`
	TTL        int      `json:"ttl,omitempty"`
	StaleAfter int      `json:"stale_after,omitempty"`
	Quiet      bool     `json:"quiet,omitempty"`
	Renderer   string   `json:"renderer,omitempty"`
}

// View is a topic as the bar shows it.
type View struct {
	Topic
	New      bool  `json:"new"`
	Stale    bool  `json:"stale"`
	NewItems []int `json:"new_items,omitempty"`

	Since     time.Time   `json:"since,omitzero"` // when it last changed
	ItemSince []time.Time `json:"-"`              // the same for each row
	ItemStale []bool      `json:"-"`
}

// entry is a topic and what has happened to it since it arrived.
type entry struct {
	Topic     Topic                `json:"topic"`
	Updated   time.Time            `json:"updated"`
	Since     time.Time            `json:"since,omitzero"`      // the last post that said something else
	RowSince  map[string]time.Time `json:"row_since,omitempty"` // the same for each row, by its key
	Fresh     bool                 `json:"fresh,omitempty"`     // the topic itself is new
	NewRows   map[string]bool      `json:"new_rows,omitempty"`  // keys of the rows that are new
	Dismissed bool                 `json:"dismissed,omitempty"`
	GoneRows  map[string]bool      `json:"gone_rows,omitempty"`  // keys of the rows that were dismissed
	RowPosted map[string]time.Time `json:"row_posted,omitempty"` // when each row was last posted
	Empty     bool                 `json:"empty,omitempty"`      // a topic without items, which would be saved like an item

	away bool // it wasn't on the bar after the last change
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

	histories map[place]*history // see history.go
	entry     int                // the number of the last entry of any history
	collected chan struct{}      // holds one value while a history may have to be saved
}

func New(now func() time.Time) *Store {
	return &Store{now: now, mutes: map[string]time.Time{}, histories: map[place]*history{}, collected: make(chan struct{}, 1)}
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
	s.lineUp()
	s.dropHistories()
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
	for _, e := range s.entries {
		for _, it := range e.Topic.Items {
			if at, ok := e.rowExpires(it); ok && !now.Before(at) {
				e.dropRow(it.key())
			}
		}
	}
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
	s.lineUp()
	s.dropHistories()
}

// lineUp puts what came back to the bar last, as if it were new. In its old place it would push away what is there now.
func (s *Store) lineUp() {
	back := []*entry{}
	s.entries = slices.DeleteFunc(s.entries, func(e *entry) bool {
		was := e.away
		e.away = !s.shows(e)
		if was && !e.away {
			back = append(back, e)
			return true
		}
		return false
	})
	s.entries = append(s.entries, back...)
}

// shows says whether it is on the bar.
func (s *Store) shows(e *entry) bool {
	if _, muted := s.mutes[e.Topic.ID]; muted || e.Dismissed {
		return false
	}
	return e.Topic.Items == nil || slices.ContainsFunc(e.Topic.Items, func(it Item) bool {
		return !e.GoneRows[it.key()] && !s.rowMuted(e.Topic.ID, it.key())
	})
}

func (s *Store) rowMuted(id, key string) bool {
	return slices.ContainsFunc(s.rowMutes, func(m RowMute) bool { return m.ID == id && m.Row == key })
}

// expires says when an item on the bar goes. A topic stays known until it is removed, also without items.
func (e *entry) expires() (time.Time, bool) {
	if e.Topic.Items != nil {
		return time.Time{}, false
	}
	return lasts(e.Updated, e.Topic.TTL, e.Topic.Level, e.Dismissed)
}

func (e *entry) rowExpires(it Item) (time.Time, bool) {
	return lasts(e.RowPosted[it.key()], it.TTL, it.Level, e.GoneRows[it.key()])
}

func lasts(posted time.Time, ttl int, level string, dismissed bool) (time.Time, bool) {
	switch own := time.Duration(ttl) * time.Second; {
	case dismissed: // it has to stay known, or the same news would come back
		return posted.Add(max(remembered, own)), true
	case ttl > 0:
		return posted.Add(own), true
	case level == "urgent":
		return time.Time{}, false
	}
	return posted.Add(defaultTTL), true
}

func (e *entry) rowStale(it Item) (time.Time, bool) {
	return e.RowPosted[it.key()].Add(time.Duration(it.StaleAfter) * time.Second), it.StaleAfter > 0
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
	s.change(func(now time.Time) bool {
		err = s.put(t, now)
		return err == nil
	})
	return err
}

// put needs the lock, and a clean topic.
func (s *Store) put(t Topic, now time.Time) error {
	if i := s.index(t.ID); i >= 0 {
		e := s.entries[i]
		if t.Items == nil {
			t.Items = e.Topic.Items
		} else {
			e.RowPosted = nil
			e.posted(t.Items, now)
		}
		e.replace(t, now)
		return nil
	}
	if len(s.entries) >= maxTopics {
		i := slices.IndexFunc(s.entries, func(e *entry) bool { return e.Empty || e.Dismissed && e.Topic.Items == nil })
		if i < 0 {
			return fmt.Errorf("there are already %d topics", maxTopics)
		}
		s.entries = slices.Delete(s.entries, i, i+1)
	}
	e := &entry{Topic: t, Updated: now, Since: now, Empty: t.Items != nil && len(t.Items) == 0}
	e.posted(t.Items, now)
	e.dateRows(nil, now)
	e.markNew()
	s.entries = append(s.entries, e)
	return nil
}

// setRows is replace with nothing else changed. Whether it is news depends on the row, not on how the topic was put.
func (e *entry) setRows(items []Item, now time.Time) {
	t, quiet := e.Topic, e.Topic.Quiet
	t.Items, t.Quiet = items, false
	e.replace(t, now)
	e.Topic.Quiet = quiet
}

func (e *entry) dropRow(key string) {
	e.Topic.Items = slices.DeleteFunc(slices.Clone(e.Topic.Items), func(it Item) bool { return it.key() == key })
	delete(e.NewRows, key)
	delete(e.GoneRows, key)
	delete(e.RowSince, key)
	delete(e.RowPosted, key)
	if e.Empty = len(e.Topic.Items) == 0; e.Empty {
		e.Fresh, e.Dismissed = false, false
	}
}

func (e *entry) posted(items []Item, now time.Time) {
	if e.RowPosted == nil {
		e.RowPosted = map[string]time.Time{}
	}
	for _, it := range items {
		e.RowPosted[it.key()] = now
	}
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
		if !it.Quiet {
			e.NewRows[it.key()] = true
		}
	}
}

func (e *entry) replace(t Topic, now time.Time) {
	old := e.Topic
	e.Topic, e.Updated, e.Empty = t, now, t.Items != nil && len(t.Items) == 0
	if old.Text != t.Text || old.Level != t.Level || old.Detail != t.Detail || old.URL != t.URL || old.Run != t.Run {
		e.Since = now
	}
	e.dateRows(old.Items, now)
	if (old.Items == nil) != (t.Items == nil) {
		e.Fresh, e.NewRows, e.GoneRows = false, nil, nil
		e.markNew()
		e.Dismissed = e.Dismissed && !e.isNew()
		return
	}
	if t.Items == nil {
		if !t.Quiet && (old.Text != t.Text || old.URL != t.URL || old.Run != t.Run || ranks[t.Level] > ranks[old.Level]) {
			e.Fresh, e.Dismissed = true, false
		}
		return
	}
	had, was := map[string]bool{}, map[string]Item{}
	for _, it := range old.Items {
		had[it.key()], was[it.key()] = true, it
	}
	for _, it := range t.Items { // a row that got worse, or has an id and says something else, is as good as a new one
		k := it.key()
		o := was[k]
		other := it.ID != "" && o.ID != "" && (it.Text != o.Text || it.URL != o.URL || it.Run != o.Run)
		if had[k] && !t.Quiet && !it.Quiet && (other || ranks[it.Level] > ranks[o.Level]) {
			delete(had, k)
			delete(e.GoneRows, k)
		}
	}
	isNew, gone, left, added := map[string]bool{}, map[string]bool{}, false, false
	for _, it := range t.Items {
		k := it.key()
		news := !had[k] && !t.Quiet && !it.Quiet
		if e.NewRows[k] || news {
			isNew[k] = true
		}
		if e.GoneRows[k] {
			gone[k] = true
		} else {
			left = true
		}
		added = added || news
	}
	e.NewRows, e.GoneRows = isNew, gone
	switch {
	case added:
		e.Dismissed = false
	case e.Empty:
		e.Fresh, e.Dismissed = false, false
	case !left:
		e.Dismissed = true
	}
}

// dateRows says since when each row is as it is.
func (e *entry) dateRows(old []Item, now time.Time) {
	was := map[string]Item{}
	for _, it := range old {
		was[it.key()] = it
	}
	since := map[string]time.Time{}
	for _, it := range e.Topic.Items {
		k := it.key()
		since[k] = now
		if o, ok := was[k]; ok && o.Text == it.Text && o.Level == it.Level && o.Detail == it.Detail && o.URL == it.URL && o.Run == it.Run {
			since[k] = e.RowSince[k] // zero if an older version saved it
		}
	}
	e.RowSince = since
}

// Same says whether they are the same row, perhaps as it was at another time.
func (i Item) Same(o Item) bool { return i.key() == o.key() }

// key tells rows apart: by id, or else by link, or by text when there is none.
func (i Item) key() string {
	if i.ID != "" {
		return i.ID
	}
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
		v := View{Topic: e.Topic, New: e.Fresh, Since: e.Since}
		v.Items = slices.DeleteFunc(slices.Clone(e.Topic.Items), func(it Item) bool {
			return e.GoneRows[it.key()] || s.rowMuted(e.Topic.ID, it.key())
		})
		if e.Topic.Items != nil && len(v.Items) == 0 {
			continue // the rest is dismissed or muted
		}
		at, ok := e.stale()
		v.Stale = ok && !now.Before(at)
		for i, it := range v.Items {
			v.ItemSince = append(v.ItemSince, e.RowSince[it.key()])
			at, ok := e.rowStale(it)
			v.ItemStale = append(v.ItemStale, ok && !now.Before(at))
			if e.NewRows[it.key()] {
				v.NewItems, v.New = append(v.NewItems, i), true
			}
		}
		if v.Items != nil {
			v.Level = v.worst()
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
	for _, e := range s.entries {
		for _, it := range e.Topic.Items {
			consider(e.rowExpires(it))
			consider(e.rowStale(it))
		}
	}
	for _, until := range s.mutes {
		consider(until, !until.IsZero())
	}
	for _, m := range s.rowMutes {
		consider(m.Until, !m.Until.IsZero())
	}
	return views, next
}

// worst is the level of a topic: that of its worst item that wasn't seen.
func (v View) worst() string {
	for _, l := range []string{"urgent", "warn", "info", "", "good"} {
		if slices.ContainsFunc(v.NewItems, func(i int) bool { return v.Items[i].Level == l }) {
			return l
		}
	}
	return ""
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

// DismissSeen dismisses all that shows and isn't new, also single rows, and returns it for Undismiss. An item on the bar
// stays if keep says so; nil keeps none.
func (s *Store) DismissSeen(keep func(View) bool) (gone []View) {
	s.change(func(time.Time) bool {
		for _, e := range s.entries {
			if _, muted := s.mutes[e.Topic.ID]; muted || e.Dismissed || e.Empty {
				continue
			}
			if e.Topic.Items == nil {
				if !e.Fresh && (keep == nil || !keep(View{Topic: e.Topic})) {
					e.Dismissed = true
					gone = append(gone, View{Topic: e.Topic})
				}
				continue
			}
			seen, left := []Item{}, 0
			for _, it := range e.Topic.Items {
				switch k := it.key(); {
				case e.GoneRows[k] || s.rowMuted(e.Topic.ID, k):
				case e.NewRows[k]:
					left++
				default:
					seen = append(seen, it)
				}
			}
			if len(seen) == 0 {
				continue
			}
			if e.GoneRows == nil {
				e.GoneRows = map[string]bool{}
			}
			for _, it := range seen {
				e.GoneRows[it.key()] = true
			}
			e.Dismissed = left == 0
			v := View{Topic: e.Topic}
			v.Items = seen
			gone = append(gone, v)
		}
		return len(gone) > 0
	})
	return gone
}

// Undismiss brings back what was dismissed: a topic with the rows that v has, which may be only one of them. They are new
// again if they were in v.
func (s *Store) Undismiss(v View) {
	s.change(func(time.Time) bool {
		i := s.index(v.ID)
		if i < 0 {
			return false
		}
		e := s.entries[i]
		e.away = false // so it comes back where it was
		if v.Items == nil {
			was := e.Dismissed
			e.Dismissed = false
			return was
		}
		any := false
		for n, it := range v.Items {
			k := it.key()
			if !e.GoneRows[k] || !slices.ContainsFunc(e.Topic.Items, it.Same) {
				continue
			}
			any = true
			delete(e.GoneRows, k)
			if slices.Contains(v.NewItems, n) {
				s.unseeRow(e, k)
			}
		}
		e.Dismissed = e.Dismissed && !any
		return any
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
	var err error
	if t.Detail, err = cleanDetail(t.Detail); err != nil {
		return t, err
	}
	if t.Actions, err = cleanActions(t.Actions, &t.URL, &t.Run); err != nil {
		return t, err
	}
	if err := CheckLink(t.URL); err != nil {
		return t, err
	}
	if err := checkRenderer(t.Renderer); err != nil {
		return t, err
	}
	t.Items = slices.Clone(t.Items)
	ids := map[string]bool{}
	for i, it := range t.Items {
		if t.Items[i], err = cleanItem(it); err != nil {
			return t, fmt.Errorf("item %d: %w", i+1, err)
		}
		if it.ID != "" && ids[it.ID] {
			return t, fmt.Errorf("item %d: another one has the id %q", i+1, it.ID)
		}
		ids[it.ID] = true
	}
	return t, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func cleanItem(it Item) (Item, error) {
	it.Text = oneLine(it.Text)
	switch _, known := ranks[it.Level]; {
	case len(it.ID) > maxID:
		return it, fmt.Errorf("id is longer than %d bytes", maxID)
	case it.Text == "":
		return it, errors.New("text is required")
	case it.URL != "" && it.Run != "":
		return it, errors.New("use url or run, not both")
	case !known:
		return it, fmt.Errorf("unknown level %q: use info, good, warn or urgent", it.Level)
	case it.TTL < 0 || it.TTL > maxSeconds:
		return it, errors.New("ttl must be a number of seconds, at most ten years")
	}
	var err error
	if it.Detail, err = cleanDetail(it.Detail); err != nil {
		return it, err
	}
	if it.Actions, err = cleanActions(it.Actions, &it.URL, &it.Run); err != nil {
		return it, err
	}
	it.Data = nil // see PutItem
	return it, cmp.Or(CheckLink(it.URL), checkRenderer(it.Renderer))
}

// cleanDetail keeps the lines, unlike the other texts.
func cleanDetail(s string) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	if len(s) > maxDetail {
		return "", fmt.Errorf("detail is longer than %d bytes", maxDetail)
	}
	return s, nil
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
	return t.Run != "" || runs(t.Actions) || slices.ContainsFunc(t.Items, Item.HasCommand)
}

func (i Item) HasCommand() bool {
	return i.Run != "" || slices.ContainsFunc(i.Actions, func(a Action) bool { return a.Run != "" })
}
