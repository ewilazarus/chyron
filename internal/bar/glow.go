package bar

import (
	"slices"
	"time"
)

// What is new asks for attention when it arrives, and again and again until it is seen, if the user wants that: on the bar it glows, and the
// dot sends out a ripple.
const (
	rippleTime = 1600 * time.Millisecond // as in the pages
	Reach      = 2.4                     // how much bigger than the dot a ripple gets
)

// levels are in the order in which one of them speaks for all.
var levels = []string{"urgent", "warn", "info", "good"}

func worst(cells []Cell, which func(Cell) bool) string {
	for _, l := range levels {
		if slices.ContainsFunc(cells, func(c Cell) bool { return which(c) && (c.Level == l || c.Level == "" && l == "info") }) {
			return l
		}
	}
	return ""
}

// grew returns the lists that got a new row since the last time. The bar may look the same: another row can have gone.
func (b *Bar) grew() (ids []string) {
	lit := map[string][]string{}
	for _, v := range b.views {
		if v.Items == nil {
			continue
		}
		rows := []string{}
		for _, n := range v.NewItems {
			rows = append(rows, v.Items[n].Text+"\n"+v.Items[n].URL)
		}
		lit[v.ID] = rows
		old, was := b.lit[v.ID]
		if was && v.ID != b.unseen && slices.ContainsFunc(rows, func(r string) bool { return !slices.Contains(old, r) }) {
			ids = append(ids, v.ID)
		}
	}
	b.lit = lit
	return ids
}

func (b *Bar) every() time.Duration {
	if b.look.Every == 0 {
		return 30 * time.Second
	}
	return b.look.Every
}

// remind repeats it for what is still new, and returns how long until the next time. It doesn't while the user is there.
func (b *Bar) remind(now time.Time) time.Duration {
	level := worst(b.cells, func(c Cell) bool { return c.New })
	if !b.visible || level == "" || b.look.Once || b.look.Never {
		b.again = time.Time{}
		return time.Minute
	}
	if b.again.IsZero() {
		b.again = now.Add(b.every())
	}
	if busy := b.inBar || b.inTip || b.open != "" || b.pressed; busy && b.again.Before(now.Add(settle)) {
		b.again = now.Add(settle)
	}
	if !now.Before(b.again) {
		b.again = now.Add(b.every())
		if b.look.Folded {
			b.rippleFor(level, now)
		} else {
			b.win.Glow()
		}
	}
	return b.again.Sub(now)
}

// rippleFor lets a ripple finish when several topics come one after the other, unless the next one is worse.
func (b *Bar) rippleFor(level string, now time.Time) {
	if !b.look.Folded || !b.visible || b.pressed ||
		now.Sub(b.rippled) < rippleTime && slices.Index(levels, level) >= slices.Index(levels, b.ripple) {
		return
	}
	b.rippled, b.ripple = now, level
	grow := int(float64(b.rect.W) * (Reach - 1) / 2)
	b.win.Ripple(level, Rect{b.rect.X - grow, b.rect.Y - grow, b.rect.W + 2*grow, b.rect.H + 2*grow})
}
