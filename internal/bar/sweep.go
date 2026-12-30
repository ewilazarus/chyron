package bar

import (
	"slices"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// After "Dismiss all seen", the TV is an "Undo" for a while, with a circle around it that runs out. That is where the dot
// has its ring, so it is the same when the bar is folded.
const (
	sweptFor  = 4 * time.Second
	sweptOnly = 500 * time.Millisecond // a click this early was meant to fold the bar, or to open it
)

type swept struct {
	all  []topics.View // to bring back
	left time.Duration
	last time.Time // when left was right
	held bool      // the pointer was on the TV then
}

// DismissSeen dismisses everything that isn't new, also in topics.
func (b *Bar) DismissSeen() {
	gone := b.store.DismissSeen()
	if len(gone) == 0 {
		return
	}
	b.NoCard()
	b.closeList()
	still := b.store.Views()
	left := func(v topics.View) bool { _, ok := find(still, v.ID); return !ok && b.undoOf(v.ID) == nil }
	for _, u := range b.undos { // what comes after others moves up
		at := &u.at
		if u.row != nil {
			at = &u.home
		}
		*at -= len(slices.DeleteFunc(slices.Clone(b.views[:max(0, min(*at, len(b.views)))]), func(v topics.View) bool { return !left(v) }))
	}
	b.swept = &swept{all: gone, left: sweptFor, last: b.now()}
	b.sweeps, b.soon = true, true
	b.win.Undo(sweptFor, false)
}

// UndoSeen is a click on the TV or the dot. It is false when there is nothing to undo, so the click is for something else.
func (b *Bar) UndoSeen() bool {
	s := b.swept
	if s == nil {
		return false
	}
	if sweptFor-s.left < sweptOnly && b.now().Sub(s.last) < sweptOnly {
		return true
	}
	for _, v := range s.all {
		b.store.Undismiss(v)
	}
	b.swept, b.soon = nil, true
	b.win.Undo(-1, false)
	return true
}

func (b *Bar) countSwept(now time.Time) time.Duration {
	s := b.swept
	if s == nil {
		return time.Minute
	}
	if !s.held {
		s.left -= now.Sub(s.last)
	}
	s.last = now
	if s.left <= 0 {
		b.swept, b.soon = nil, true
		b.win.Undo(-1, false)
		return time.Minute
	}
	if held := b.visible && b.tv().has(b.x, b.y); held != s.held {
		s.held = held
		b.win.Undo(s.left, held)
	}
	if s.held {
		return time.Minute
	}
	return s.left
}

// tv is where the icon is: the end of the bar, or the dot.
func (b *Bar) tv() Rect {
	r := b.rect
	if b.look.Right {
		r.X += r.W - r.H
	}
	r.W = r.H
	return r
}
