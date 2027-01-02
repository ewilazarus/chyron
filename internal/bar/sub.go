package bar

import "slices"

// The list behind "+N" can have topics in it. The pointer opens their lists beside it, as a menu does.

// showSub opens the list of a topic beside the list behind "+N", or brings it up to date. y is where its row is on the screen.
func (b *Bar) showSub(id string, y int) {
	rows := b.rowsOf(id)
	if b.open != More || len(rows) == 0 {
		b.closeSub()
		return
	}
	l := b.listRect
	r := Rect{X: l.X + l.W + Gap, W: l.W, H: b.listHeight(len(rows))}
	if r.X+r.W > b.at.X+b.at.W { // no room there
		r.X = l.X - Gap - r.W
	}
	r.X = max(b.at.X, r.X)
	if b.look.Top {
		r.Y = max(l.Y, min(y-rowsPad, b.screen.Y+b.screen.H-b.look.Margin-r.H))
	} else {
		r.Y = max(b.screen.Y+b.look.Margin, min(y+RowHeight(b.look)+rowsPad, l.Y+l.H)-r.H)
	}
	opened := b.sub != id
	if !opened && r == b.subRect && slices.Equal(rows, b.subRows) {
		return
	}
	if opened {
		b.closeSub()
	}
	b.sub, b.subY, b.subRows, b.subRect = id, y, rows, r
	b.win.ShowSub(r, slices.Clone(rows), opened)
	b.followCard()
}

func (b *Bar) closeSub() {
	if b.sub == "" {
		return
	}
	b.sub, b.subRows, b.subRect = "", nil, Rect{}
	if b.inSub {
		b.inSub = false
		b.win.PointSub(-1, -1)
	}
	if b.card.on == "sub" {
		b.hideCard()
	}
	b.win.HideSub()
}

// followSub keeps it at its row, when the list behind "+N" has changed from old.
func (b *Bar) followSub(old []Row) {
	if b.sub == "" {
		return
	}
	at := func(rows []Row) int {
		return slices.IndexFunc(rows, func(r Row) bool { return r.ID == b.sub && !r.Undo })
	}
	from, to := at(old), at(b.rows)
	if to < 0 { // it is on the bar now, or gone
		b.closeSub()
		return
	}
	step := RowHeight(b.look)
	if !b.look.Top { // where the oldest row is at the bottom
		step = -step
	}
	b.showSub(b.sub, b.subY+(to-from)*step)
}

// refresh brings the list of a topic up to date, if it is open.
func (b *Bar) refresh(id string) {
	if id == "" {
		return
	}
	if b.sub == id {
		b.showSub(id, b.subY)
	} else if b.open == id {
		b.showList(id, b.openAt)
	}
}

// inLists is whether the pointer is on a list or a card.
func (b *Bar) inLists() bool { return b.inList || b.inSub || b.inCard }

// Place is where a topic is on the bar or the strip.
type Place struct{ X, W int }

// Placed is told by the pages after they have drawn the topics. An open list or card goes along with its topic.
func (b *Bar) Placed(page string, places map[string]Place) {
	b.places[page] = places
	if at, ok := places[First]; ok {
		b.first = at.X
	}
	if (page == "tip") != b.look.Folded || !b.visible {
		return
	}
	left := 0
	if page == "tip" {
		left = b.tipRect.X - b.at.X
	}
	slid := false
	if p, ok := places[b.open]; ok && b.open != "" && p.X+left != b.openAt {
		slid = true
		b.showList(b.open, p.X+left)
	}
	if c := &b.card; c.shown != nil && c.on == page {
		if p, ok := places[c.at.ID]; ok && (p.X != c.at.X || p.W != c.at.W) {
			slid = slid || p.X != c.at.X
			c.at.X, c.at.W = p.X, p.W
			b.followCard()
		}
	}
	if slid && (b.inBar || b.inTip || b.inLists()) {
		b.slid, b.slidX, b.slidY, b.slidAt = true, b.x, b.y, b.now()
	}
}

// slides is true for a moment after something has moved below the pointer. A click then isn't meant for what is there now.
func (b *Bar) slides() bool { return b.slid && b.now().Sub(b.slidAt) < slideTime }

// stillThere is for a pointer that rests while a list moves away below it: it counts as being where it was until it moves.
func (b *Bar) stillThere() {
	far := func(d int) bool { return d > leaves || d < -leaves }
	if far(b.x-b.slidX) || far(b.y-b.slidY) || b.open == "" && b.card.shown == nil {
		b.slid = false
	}
}
