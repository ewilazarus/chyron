package bar

import "time"

// A card says more about the item that the pointer rests on, and at least how old it is. It is only for reading, so it goes
// with the pointer. A topic has none, because its list is what there is to say.
const (
	cardAfter = 600 * time.Millisecond // after the buttons
	cardAgain = 400 * time.Millisecond // within this, the next one comes at once
)

type Card struct {
	Serial int    `json:"serial"`
	Detail string `json:"detail"`
	Note   string `json:"note"`
	Stale  bool   `json:"stale"`
	Level  string `json:"level"`
	Since  int64  `json:"since"` // in milliseconds; not above zero if it isn't known
	Width  int    `json:"width"` // the most it can be
}

// Arrow is the tip of a card that points at its item: on which side of the card, and how far along it. No side is no arrow.
type Arrow struct {
	Side string
	At   int
}

const (
	arrowSize = 8  // how far it sticks out; as in card.html
	arrowEdge = 18 // the least from its middle to a corner of the card, which is round
)

// Spot is what the pointer is on, as a page sees it. X and W are where a topic is on the bar or the strip, and Y where a
// row is in its list.
type Spot struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Index int    `json:"index"`
	Topic bool   `json:"topic"`
	X     int    `json:"x"`
	W     int    `json:"w"`
	Y     int    `json:"y"`
}

func (s Spot) same(o Spot) bool {
	return s.ID == o.ID && s.Text == o.Text && s.Index == o.Index && s.Topic == o.Topic
}

type cardState struct {
	page  string // of the spot
	spot  Spot
	since time.Time // when the pointer came to it
	done  bool      // it was clicked, so there is no card until the pointer is on something else
	shown *Card
	at    Rect // of the card, without its arrow
	arrow Arrow
	gone  time.Time // when the last one went
}

// Over is told by the pages. No id is nothing.
func (b *Bar) Over(page string, s Spot) { b.spots[page] = s }

// NoCard is for a click: then the user knows enough.
func (b *Bar) NoCard() {
	b.card.done = true
	b.hideCard()
}

func (b *Bar) hideCard() {
	if b.card.shown != nil {
		b.card.shown, b.card.at, b.card.gone = nil, Rect{}, b.now()
		b.win.HideCard()
	}
}

// showCard shows, changes or hides it, and returns how long that stays right.
func (b *Bar) showCard(now time.Time) time.Duration {
	c, page := &b.card, ""
	switch {
	case !b.visible || b.pressed || b.folded:
	case b.inList:
		page = "list"
	case b.open != "": // the list is where the card of a topic would be
	case b.inTip:
		page = "tip"
	case b.inBar && !b.look.Folded:
		page = "bar"
	}
	spot := b.spots[page]
	if page != c.page || !spot.same(c.spot) {
		c.since, c.done = now, false
	}
	c.page, c.spot = page, spot
	card, ok := b.about(page, spot)
	if !ok || c.done {
		b.hideCard()
		return time.Minute
	}
	if c.shown == nil && now.Sub(c.gone) >= cardAgain {
		if due := c.since.Add(cardAfter).Sub(now); due > 0 {
			return due
		}
	}
	if c.shown != nil {
		card.Serial = c.shown.Serial
		if card == *c.shown {
			if c.at.W > 0 { // it may have to move, such as when a topic has grown
				b.CardSize(card.Serial, c.at.W, c.at.H)
			}
			return time.Minute
		}
	}
	b.serial++
	card.Serial = b.serial
	c.shown, c.at = &card, Rect{}
	b.win.DrawCard(card)
	return time.Minute
}

func (r Row) about(detail string, since time.Time) Row {
	r.detail, r.since = detail, max(0, since.UnixMilli())
	return r
}

// says is false for what an older version saved, whose age isn't known.
func (c Card) says() bool { return c.Detail != "" || c.Note != "" || c.Stale || c.Since > 0 }

func (b *Bar) about(page string, s Spot) (Card, bool) {
	card := Card{Width: min(int(26*b.look.TextSize), b.at.W)}
	if s.ID == "" {
		return card, false
	}
	if page != "list" {
		v, ok := find(b.views, s.ID)
		card.Detail, card.Note, card.Stale, card.Level, card.Since = v.Detail, v.Note, v.Stale, v.Level, max(0, v.Since.UnixMilli())
		return card, ok && v.Items == nil && card.says()
	}
	for _, r := range b.rows {
		if r.ID == s.ID && r.Text == s.Text && r.Index == s.Index && r.Topic == s.Topic {
			card.Detail, card.Stale, card.Level, card.Since = r.detail, r.Stale, r.Level, r.since
			if r.Buttons != "" { // which are where the note was
				card.Note = r.Note
			}
			return card, !r.List && card.says()
		}
	}
	return card, false
}

// CardSize answers the page, which measured it. A topic has its card where its list would be, and a row beside the list.
func (b *Bar) CardSize(serial, w, h int) {
	c := &b.card
	if c.shown == nil || c.shown.Serial != serial {
		return
	}
	gap := Gap
	if b.look.Arrows {
		gap = arrowSize + 1
	}
	r, item, side := Rect{W: w, H: h}, Rect{}, ""
	if c.page == "list" {
		l := b.listRect
		item, side = Rect{l.X, l.Y + c.spot.Y, l.W, RowHeight(b.look)}, "left"
		r.X, r.Y = l.X+l.W+gap, item.Y
		if r.X+w > b.at.X+b.at.W { // no room there
			r.X, side = l.X-gap-w, "right"
		}
		r.Y = min(r.Y, l.Y+l.H-h)
		if b.look.Top {
			r.Y = max(r.Y, l.Y)
		}
	} else {
		x := b.rect.X
		if c.page == "tip" {
			x = b.tipRect.X
		}
		item, side = Rect{x + c.spot.X, b.rect.Y, c.spot.W, b.rect.H}, "top"
		r.X = item.X
		if b.look.Right { // where a topic stays when it grows
			r.X += item.W - w
		}
		r.Y = b.rect.Y + b.rect.H + gap
		if !b.look.Top {
			r.Y, side = b.rect.Y-gap-h, "bottom"
		}
	}
	r.X = max(b.at.X, min(r.X, b.at.X+b.at.W-w))
	r.Y = max(b.screen.Y, min(r.Y, b.screen.Y+b.screen.H-h))
	arrow, window := Arrow{}, r
	if b.look.Arrows {
		arrow.Side = side
		switch side {
		case "left", "right":
			arrow.At = pointAt(r.Y, h, item.Y, item.H)
			window.W += arrowSize
		default:
			arrow.At = pointAt(r.X, w, item.X, item.W)
			window.H += arrowSize
		}
		switch side {
		case "left":
			window.X -= arrowSize
		case "top":
			window.Y -= arrowSize
		}
	}
	if r != c.at || arrow != c.arrow {
		c.at, c.arrow = r, arrow
		b.win.PlaceCard(window, arrow)
	}
}

// pointAt is the middle of what a card and its item have in common, from the start of the card.
func pointAt(card, size, item, itemSize int) int {
	middle := (max(card, item)+min(card+size, item+itemSize))/2 - card
	edge := min(arrowEdge, size/2)
	return max(edge, min(middle, size-edge))
}
