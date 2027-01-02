package bar

import (
	"reflect"
	"slices"
	"time"
)

const (
	minDot   = 36                     // a smaller ring can't be read
	tipAfter = 350 * time.Millisecond // the pointer may only be passing by
)

// Tip is what shows beside the dot: a strip of topics, which can be clicked as on the bar. What is urgent is there by
// itself until it was seen (unless the user turned that off), so are the items of plugins for which the user wants that, and the rest of what is new once the pointer was on the dot. Without topics it says so.
type Tip struct {
	Serial int    `json:"serial"`
	Topics []Cell `json:"topics"`
	Space  int    `json:"space"` // the width there is for the strip and the dot. The page sees how many fit
}

// BarRect is where the bar is when it is not folded. The dot is at its end.
func BarRect(screen Rect, l Look) Rect {
	m, h := l.Margin, l.Height-Gap
	r := Rect{screen.X + m, screen.Y + m, screen.W - 2*m, h}
	if !l.Top {
		r.Y = screen.Y + screen.H - m - h
	}
	return r
}

// DotRect is where the dot rests: its middle is that of the TV on the bar, also when the bar is lower than the dot.
func DotRect(screen Rect, l Look) Rect {
	d := max(minDot, l.Height-Gap)
	out := min((d-l.Height+Gap)/2, l.Margin)
	r := Rect{screen.X + l.Margin, screen.Y + l.Margin - out, d, d}
	if l.Right {
		r.X = screen.X + screen.W - l.Margin - d
	}
	if !l.Top {
		r.Y = screen.Y + screen.H - l.Margin - d + out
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

// PressDot is the start of a click on the dot, or of dragging it. The strip stays until DragDot: a click opens the
// bar, which grows out of it.
func (b *Bar) PressDot() { b.pressed = true; b.label(b.now()) }
func (b *Bar) DragDot()  { b.dragged = true; b.label(b.now()) }
func (b *Bar) Release()  { b.pressed, b.dragged, b.sorting, b.over = false, false, false, b.now() }

// PressBar is the start of dragging the bar, until Release.
func (b *Bar) PressBar() { b.pressed = true; b.NoCard(); b.closeList() }

// label shows, changes or hides what is beside the dot, and returns how long that stays right.
func (b *Bar) label(now time.Time) time.Duration {
	wait := time.Minute
	if b.sorting && b.visible && b.look.Folded { // the user is dragging something on it
		return wait
	}
	var want *Tip
	if !b.visible || !b.look.Folded || b.dragged {
		b.wide = false
	} else {
		// All of it, or only what is urgent. The dot opens the rest. What is on the strip only has a card or a list, which keep it as it is.
		all := b.wide && !b.folded && (b.inBar || b.inTip || b.open != "" || b.card.shown != nil)
		if b.inBar && !b.folded && !all {
			due := b.over.Add(tipAfter).Sub(now)
			if all = due <= 0; !all {
				wait = due
			}
		}
		if b.wide = all; !all {
			b.shown = nil
		}
		cells := []Cell{}
		for _, c := range b.cells { // what was clicked keeps its place while the pointer is there
			if c.New && (all || c.Level == "urgent" && !b.look.HideUrgent) || slices.Contains(b.shown, c.ID) || c.Undo || c.Beside {
				cells = append(cells, c)
			}
		}
		if all {
			b.shown = nil
			for _, c := range cells {
				b.shown = append(b.shown, c.ID)
			}
		}
		if len(cells) > 0 || all && !b.pressed {
			want = &Tip{Topics: cells, Space: b.at.W}
		}
	}
	switch {
	case want == nil:
		b.hideTip(b.visible && !b.dragged)
	default:
		if b.tip != nil {
			want.Serial = b.tip.Serial
			if reflect.DeepEqual(want, b.tip) {
				return wait
			}
		}
		b.serial++
		want.Serial = b.serial
		b.win.DrawTip(*want)
		b.tip = want
	}
	return wait
}

func (b *Bar) hideTip(slowly bool) {
	if b.tip == nil {
		return
	}
	if b.inTip {
		b.win.PointTip(-1, -1)
	}
	b.tip, b.tipRect, b.inTip, b.tucked = nil, Rect{}, false, nil
	delete(b.places, "tip")
	b.win.HideTip(slowly)
}

// TipSize answers the page, which measured it. over is for a strip that starts below the dot, and not beside it.
// hidden are the topics that didn't fit.
func (b *Bar) TipSize(serial, w, h int, over bool, hidden []string) {
	if b.tip == nil || b.tip.Serial != serial {
		return
	}
	r := Rect{b.rect.X + b.rect.W + 2*Gap, b.rect.Y, w, h}
	if b.look.Right {
		r.X = b.rect.X - 2*Gap - w
	}
	if over {
		r.X = b.rect.X
		if b.look.Right {
			r.X += b.rect.W - w
		}
	}
	if h < b.rect.H {
		r.Y += (b.rect.H - h) / 2
	} else if !b.look.Top {
		r.Y += b.rect.H - h
	}
	b.tipRect, b.tucked = r, hidden
	b.win.PlaceTip(r, Rect{b.at.X, b.rect.Y, b.at.W, b.rect.H})
	b.refresh(More)
	if b.inTip { // it is somewhere else on it now
		b.win.PointTip(b.x-r.X, b.y-r.Y)
	}
}

// ClickTip is Click on the strip. x is on the strip too.
func (b *Bar) ClickTip(id, url string, x int) { b.Click(id, url, x+b.tipRect.X-b.at.X) }

// TipAt is where x on the strip is on the dot, which is the window that stays.
func (b *Bar) TipAt(x int) int { return x + b.tipRect.X - b.rect.X }

// strip is where the pointer counts as being on the strip. There may be a gap between it and the dot.
func (b *Bar) strip() Rect {
	if b.tip == nil || len(b.tip.Topics) == 0 || b.tipRect.W == 0 {
		return Rect{}
	}
	r, d := b.tipRect, b.rect
	x := min(r.X, d.X)
	return Rect{x, r.Y, max(r.X+r.W, d.X+d.W) - x, r.H}
}
