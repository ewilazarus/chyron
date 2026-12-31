package bar

import (
	"cmp"
	"slices"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// What was dismissed leaves an "Undo" in its place for a while. It is as wide as what was there, so that nothing moves
// before it goes. The time stands still while the pointer is on it. The pages count too, for the line that runs out, and
// let it shrink at the end.
const undoFor = 4*time.Second + 250*time.Millisecond // as in common.js, and the time to shrink

type undo struct {
	view  topics.View // the topic as it was
	row   *Row        // or only this row of it
	isNew bool        // the row was
	at    int         // where it was in the list, or on the bar
	home  int         // of a row: where its topic was on the bar, which stays for it

	left time.Duration
	last time.Time // when left was right
	held bool      // the pointer was on it then
}

// Dismiss shows at once, as Mark does. So do Mute and SeenAll.
func (b *Bar) Dismiss(id string) {
	v, ok := find(b.store.Views(), id)
	at := b.place(id)
	b.store.Dismiss(id)
	b.soon = true
	if b.open == id {
		b.closeList()
	}
	b.NoCard()
	b.forget(id)
	if ok && at >= 0 {
		b.undos = append(b.undos, &undo{view: v, at: at, left: undoFor, last: b.now()})
	}
}

func (b *Bar) Mute(id string, until time.Time) {
	b.store.Mute(id, until)
	b.forget(id)
	b.soon = true
}

func (b *Bar) SeenAll() { b.store.SeenAll(); b.soon = true }

// DismissRow takes one row off a list, which stays open for the next one.
func (b *Bar) DismissRow(r Row) {
	v, _ := find(b.store.Views(), r.ID)
	rows := b.rowsOf(r.ID)
	at := slices.IndexFunc(rows, func(o Row) bool { return !o.Undo && o.item().Same(r.item()) })
	if b.store.DismissRow(r.ID, r.item()) && at >= 0 {
		b.undos = append(b.undos, &undo{view: v, row: &rows[at], isNew: rows[at].New, at: at, home: b.place(r.ID), left: undoFor, last: b.now()})
	}
	b.rowGone(r)
}

func (b *Bar) place(id string) int {
	return slices.IndexFunc(b.views, func(v topics.View) bool { return v.ID == id })
}

// forget is for when there is nothing to undo anymore.
func (b *Bar) forget(id string) {
	b.undos = slices.DeleteFunc(b.undos, func(u *undo) bool { return u.view.ID == id })
}

// undoOf is nil unless the whole topic was dismissed.
func (b *Bar) undoOf(id string) *undo {
	for _, u := range b.undos {
		if u.row == nil && u.view.ID == id {
			return u
		}
	}
	return nil
}

// bringBack is a click on an "Undo".
func (b *Bar) bringBack(u *undo) {
	b.undos = slices.DeleteFunc(b.undos, func(o *undo) bool { return o == u })
	v := u.view
	if u.row != nil {
		v.Items, v.NewItems = []topics.Item{u.row.item()}, nil
		if u.isNew {
			v.NewItems = []int{0}
		}
	}
	b.store.Undismiss(v)
	b.unseen, b.force = v.ID, true // it is no news, so it doesn't glow
	if b.again.Before(b.now().Add(b.every())) {
		b.again = b.now().Add(b.every())
	}
	if u.row != nil {
		b.refresh(v.ID)
	}
}

// countUndos takes away those whose time is up, and returns how long until the next one.
func (b *Bar) countUndos(now time.Time) time.Duration {
	wait := b.countSwept(now)
	for _, u := range slices.Clone(b.undos) {
		if !u.held {
			u.left -= now.Sub(u.last)
		}
		u.last, u.held = now, b.pointsAt(u)
		if u.left > 0 {
			if !u.held {
				wait = min(wait, u.left)
			}
			continue
		}
		b.undos = slices.DeleteFunc(b.undos, func(o *undo) bool { return o == u })
		for _, o := range b.undos { // what comes after it moves up
			if o.at > u.at && (o.row == nil) == (u.row == nil) && (u.row == nil || o.view.ID == u.view.ID) {
				o.at--
			}
		}
		b.soon = true
		if u.row != nil && (b.open == u.view.ID || b.sub == u.view.ID) {
			b.refresh(u.view.ID)
			if b.open != "" {
				b.left = now.Add(settle) // the list got shorter, as in rowGone
			}
		}
	}
	return wait
}

func (b *Bar) pointsAt(u *undo) bool {
	if b.inList || b.inSub {
		s := b.spots["list"]
		if b.inSub {
			s = b.spots["sub"]
		}
		return s.ID == u.view.ID && (u.row == nil && s.Topic || u.row != nil && !s.Topic && s.Text == u.row.Text)
	}
	return u.row == nil && (b.inBar && !b.look.Folded && b.spots["bar"].ID == u.view.ID || b.inTip && b.spots["tip"].ID == u.view.ID)
}

// withUndos puts them between the topics that show, and forgets those that came back by themselves. A topic whose last
// row was dismissed stays for as long as the row can come back.
func (b *Bar) withUndos(views []topics.View) []topics.View {
	b.undos = slices.DeleteFunc(b.undos, func(u *undo) bool {
		v, ok := find(views, u.view.ID)
		return ok && (u.row == nil || slices.ContainsFunc(v.Items, u.row.item().Same))
	})
	type place struct {
		view topics.View
		at   int
	}
	places := []place{}
	for _, u := range b.undos {
		p := place{u.view, u.at}
		if u.row != nil {
			if _, ok := find(views, u.view.ID); ok || u.home < 0 || slices.ContainsFunc(places, func(p place) bool { return p.view.ID == u.view.ID }) {
				continue
			}
			p.at = u.home
			p.view.Items, p.view.NewItems, p.view.New = []topics.Item{}, nil, false
		}
		places = append(places, p)
	}
	slices.SortStableFunc(places, func(p, q place) int { return cmp.Compare(p.at, q.at) })
	for _, p := range places {
		views = slices.Insert(views, min(p.at, len(views)), p.view)
	}
	return views
}

// withRowUndos does the same for the rows of a list.
func (b *Bar) withRowUndos(id string, rows []Row) []Row {
	undos := []*undo{}
	for _, u := range b.undos {
		if u.row != nil && u.view.ID == id && !slices.ContainsFunc(rows, func(r Row) bool { return r.item().Same(u.row.item()) }) {
			undos = append(undos, u)
		}
	}
	slices.SortStableFunc(undos, func(p, q *undo) int { return cmp.Compare(p.at, q.at) })
	for _, u := range undos {
		r := Row{ID: id, Item: u.row.Item, Text: u.row.Text, URL: u.row.URL, Undo: true}
		rows = slices.Insert(rows, min(u.at, len(rows)), r)
	}
	for i := range rows {
		rows[i].Index = i
	}
	return rows
}
