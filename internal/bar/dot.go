package bar

import (
	"reflect"
	"slices"
	"time"
)

// DotGap is the space between the dot and the edges of the screen.
const DotGap = 14

const (
	minDot   = 36 // a smaller ring can't be read
	maxTip   = 6
	tipAfter = 350 * time.Millisecond // the pointer may only be passing by
	peekFor  = 4 * time.Second
)

// Tip is the label beside the dot: what is new, or for a moment what just became urgent.
type Tip struct {
	Serial int    `json:"serial"`
	Topics []Cell `json:"topics"`
	More   int    `json:"more"` // that many didn't fit
	Peek   bool   `json:"peek"` // it came by itself
}

// full is where the bar is when it is not folded.
func (b *Bar) full() Rect {
	r := Rect{b.screen.X + Gap, b.screen.Y + Gap, b.screen.W - 2*Gap, b.look.Height - Gap}
	if !b.look.Top {
		r.Y = b.screen.Y + b.screen.H - b.look.Height
	}
	return r
}

// DotRect is where the dot rests.
func DotRect(screen Rect, l Look) Rect { return corner(screen, l, DotGap) }

// dock is where the dot turns into the bar: at its end.
func (b *Bar) dock() Rect { return corner(b.screen, b.look, Gap) }

func corner(screen Rect, l Look, gap int) Rect {
	d := max(minDot, l.Height-Gap)
	r := Rect{screen.X + gap, screen.Y + gap, d, d}
	if l.Right {
		r.X = screen.X + screen.W - gap - d
	}
	if !l.Top {
		r.Y = screen.Y + screen.H - gap - d
	}
	return r
}

// Nearest finds the corner for a dot that was let go of at x, y.
func Nearest(screens []Screen, x, y int) (s Screen, top, right bool) {
	far := -1
	for _, c := range screens {
		r := c.Whole
		dx, dy := max(r.X-x, 0, x-r.X-r.W), max(r.Y-y, 0, y-r.Y-r.H)
		if d := dx*dx + dy*dy; far < 0 || d < far {
			s, far = c, d
		}
	}
	return s, y < s.Rect.Y+s.Rect.H/2, x >= s.Rect.X+s.Rect.W/2
}

// PressDot is the start of a click on the dot, or of dragging it. No label shows until ReleaseDot.
func (b *Bar) PressDot()   { b.pressed, b.peeks = true, nil; b.label(b.now()) }
func (b *Bar) ReleaseDot() { b.pressed, b.over = false, b.now() }

// arrived notes urgent topics that came while there is only the dot.
func (b *Bar) arrived(cells []Cell, now time.Time) {
	for _, c := range cells {
		if b.look.Folded && c.Arrived && c.Level == "urgent" {
			b.peeks, b.peekEnd = append(b.peeks, c.ID), now.Add(peekFor)
		}
	}
}

// label shows, changes or hides the label, and returns how long that stays right.
func (b *Bar) label(now time.Time) time.Duration {
	wait := time.Minute
	var want *Tip
	if b.visible && b.look.Folded && !b.pressed {
		keep := func(Cell) bool { return true }
		if len(b.peeks) > 0 && now.Before(b.peekEnd) {
			want, wait = &Tip{Peek: true}, b.peekEnd.Sub(now)
			keep = func(c Cell) bool { return slices.Contains(b.peeks, c.ID) }
		} else {
			b.peeks = nil
		}
		if due := b.over.Add(tipAfter).Sub(now); b.inBar && due <= 0 {
			want, keep = &Tip{}, func(Cell) bool { return true }
		} else if b.inBar {
			wait = min(wait, due)
		}
		if want != nil {
			want.Topics = []Cell{}
			for _, c := range b.cells {
				if !c.New || !keep(c) {
					continue
				}
				if len(want.Topics) < maxTip {
					want.Topics = append(want.Topics, c)
				} else {
					want.More++
				}
			}
			if want.Peek && len(want.Topics) == 0 { // it was seen or is gone
				want = nil
			}
		}
	}
	switch {
	case want == nil && b.tip != nil:
		b.win.HideTip()
	case want != nil:
		if b.tip != nil {
			want.Serial = b.tip.Serial
			if reflect.DeepEqual(want, b.tip) {
				return wait
			}
		}
		b.serial++
		want.Serial = b.serial
		b.win.DrawTip(*want)
	}
	b.tip = want
	return wait
}

// TipSize answers the page, which measured the label.
func (b *Bar) TipSize(serial, w, h int) {
	if b.tip == nil || b.tip.Serial != serial {
		return
	}
	r := Rect{b.rect.X + b.rect.W + 2*Gap, b.rect.Y, w, h}
	if b.look.Right {
		r.X = b.rect.X - 2*Gap - w
	}
	if h < b.rect.H {
		r.Y += (b.rect.H - h) / 2
	} else if !b.look.Top {
		r.Y += b.rect.H - h
	}
	b.win.PlaceTip(r)
}
