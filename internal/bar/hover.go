package bar

import "time"

// The list of a topic opens when the pointer rests on it, as an item shows its card. The same goes for a topic behind "+N".
const (
	openAfter   = 300 * time.Millisecond // as for a card
	switchAfter = 150 * time.Millisecond // while a list or a card is open; the pointer may only cross the next topic on its way to it
)

type hoverState struct {
	page, id string
	since    time.Time // when the pointer came to it
	done     bool      // its list was opened or closed, or it was clicked: nothing more until the pointer is on something else
	opened   bool      // the open list wasn't asked for by a click, so the first click keeps it
}

// hover opens and closes lists, and returns how long that stays right.
func (b *Bar) hover(now time.Time) time.Duration {
	h, page := &b.hovered, ""
	switch {
	case !b.visible || b.pressed || b.folded || b.grab != nil:
	case b.slid:
		return time.Minute
	case b.inList && b.open == More:
		page = "list"
	case b.inTip:
		page = "tip"
	case b.inBar && !b.look.Folded:
		page = "bar"
	}
	spot := Spot{}
	if page != "" {
		spot = b.spots[page]
	}
	if page != h.page || spot.ID != h.id {
		h.page, h.id, h.since, h.done = page, spot.ID, now, false
	}
	if spot.ID == "" || h.done {
		return time.Minute
	}
	wait := openAfter
	if page == "list" && b.sub != "" || page != "list" && (b.open != "" || b.card.shown != nil) {
		wait = switchAfter
	}
	if due := h.since.Add(wait).Sub(now); due > 0 {
		return due
	}
	h.done = true
	v, _ := find(b.views, spot.ID)
	switch {
	case page == "list":
		if spot.Topic && v.Items != nil {
			b.showSub(spot.ID, b.listRect.Y+spot.Y)
		} else {
			b.closeSub()
		}
	case spot.ID == b.open:
	case spot.ID != More && (v.Items == nil || b.undoOf(spot.ID) != nil):
		b.closeList() // it has a card instead
	default:
		x := spot.X
		if page == "tip" {
			x += b.tipRect.X - b.at.X
		}
		b.showList(spot.ID, x)
		h.opened = b.open == spot.ID
	}
	return time.Minute
}
