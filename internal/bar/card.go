package bar

import (
	"slices"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// A card says more about the item that the pointer rests on, at least how old it is, and has its buttons. The pointer can go
// there. A topic has none, because its list is what there is to say.
const (
	cardAfter  = 300 * time.Millisecond // as for a list
	cardSwitch = 150 * time.Millisecond // while there is one: the pointer may only cross the next item on its way to it
	cardAgain  = 400 * time.Millisecond // within this after the last one, the next one takes no longer than that
	cardGrace  = 300 * time.Millisecond // how long the pointer may be on nothing before the card goes
)

type Card struct {
	Serial  int    `json:"serial"`
	Detail  string `json:"detail"`
	Buttons string `json:"buttons"` // the names of the actions, one on each line
	Stale   bool   `json:"stale"`
	Level   string `json:"level"`
	Since   int64  `json:"since"` // in milliseconds; not above zero if it isn't known
	Width   int    `json:"width"` // the most it can be, or what a renderer wants at first

	// The rest is only for a card that a renderer draws. Such a card keeps its serial when its item changes.
	Renderer string `json:"renderer"`
	Height   int    `json:"height"`
	Pin      bool   `json:"pin"`   // it can be pinned
	Topic    string `json:"topic"` // empty for an item on the bar
	Item     string `json:"item"`
	Text     string `json:"text"`
	Icon     string `json:"icon"`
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
	page  string    // what the pointer is on: the page,
	spot  Spot      // and the item
	since time.Time // when the pointer came to it
	done  bool      // it was clicked, so there is no card until the pointer is on something else

	shown  *Card
	on     string // what the card is about: the page,
	at     Spot   // the item,
	of     Row    // and its actions
	rect   Rect   // of the card, without its arrow
	window Rect   // with it; empty until the page has measured it
	arrow  Arrow
	gone   time.Time // when the last one went
	failed cardOf    // the page for it didn't start
}

// Over is told by the pages. No id is nothing.
func (b *Bar) Over(page string, s Spot) { b.spots[page] = s }

// NoCard is for a click: then the user knows enough. No list opens by itself either.
func (b *Bar) NoCard() {
	b.card.done, b.hovered.done = true, true
	b.hideCard()
}

func (b *Bar) hideCard() {
	if b.card.shown != nil {
		c := &b.card
		c.failed = cardOf{}
		c.shown, c.on, c.rect, c.window, c.gone = nil, "", Rect{}, Rect{}, b.now()
		b.marked = Spot{}
		if b.inCard {
			b.inCard = false
			b.win.PointCard(-1, -1)
		}
		b.win.HideCard()
		b.win.MarkCard("", Spot{})
	}
}

// showCard shows, changes or hides it, and returns how long that stays right.
func (b *Bar) showCard(now time.Time) time.Duration {
	c, page := &b.card, ""
	switch {
	case !b.visible || b.pressed || b.folded || b.grab != nil:
		b.hideCard()
	case b.inCard || b.slid: // it stays, but its item may have changed
		c.page = ""
		return b.renewCard()
	case b.inSub:
		page = "sub"
	case b.inList:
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
	if page != c.page || !spot.same(c.spot) && !b.stillOf(page, spot) {
		c.since, c.done = now, false
	}
	c.page, c.spot = page, spot
	if c.done {
		b.hideCard()
		return time.Minute
	}
	if c.shown != nil && page == c.on && (spot.same(c.at) || b.stillOf(page, spot)) {
		if spot != c.at { // it is somewhere else now
			c.at = spot
			b.followCard()
		}
		return b.renewCard()
	}
	card, of, ok := b.about(page, spot)
	wait := cardSwitch
	switch {
	case c.shown != nil && spot.ID == "":
		wait = cardGrace
	case c.shown == nil && !ok:
		return time.Minute
	case c.shown == nil && now.Sub(c.gone) >= cardAgain:
		wait = cardAfter
	}
	if due := c.since.Add(wait).Sub(now); due > 0 {
		if c.shown != nil {
			due = min(due, b.renewCard())
		}
		return due
	}
	if !ok {
		b.hideCard()
		return time.Minute
	}
	c.on, c.at = page, spot
	b.drawCard(card, of)
	b.win.MarkCard(page, spot)
	return time.Minute
}

func (b *Bar) drawCard(card Card, of Row) {
	c := &b.card
	b.serial++
	card.Serial = b.serial
	c.shown, c.of, c.rect = &card, of, Rect{}
	b.win.DrawCard(card)
}

// renewCard draws it again if there is something else to say. It hides it if the item is gone.
func (b *Bar) renewCard() time.Duration {
	c := &b.card
	if c.shown == nil {
		return time.Minute
	}
	card, of, ok := b.about(c.on, c.at)
	if c.shown.Renderer != "" {
		now, row, there := b.cardNow(c.shown.of())
		if there && now.Renderer == c.shown.Renderer {
			now.Serial = c.shown.Serial
			if now != *c.shown || row.does != c.of.does {
				c.shown = &now
				b.win.ChangeCard(now)
			}
			c.of = row
			return time.Minute
		}
	}
	if !ok {
		b.hideCard()
		return time.Minute
	}
	card.Serial = c.shown.Serial
	if card != *c.shown || of.does != c.of.does {
		b.drawCard(card, of)
	}
	return time.Minute
}

// stillOf is true if the card of a renderer is about this item, which may only say something else now.
func (b *Bar) stillOf(page string, s Spot) bool {
	c := &b.card
	if c.shown == nil || c.shown.Renderer == "" || page != c.on {
		return false
	}
	card, _, ok := b.about(page, s)
	return ok && card.Renderer == c.shown.Renderer && card.of() == c.shown.of()
}

// followCard puts it where its item is now.
func (b *Bar) followCard() {
	if c := &b.card; c.shown != nil && c.rect.W > 0 {
		b.CardSize(c.shown.Serial, c.rect.W, c.rect.H)
	}
}

// rowOf is an item on the bar.
func rowOf(v topics.View) Row {
	r := Row{ID: v.ID, Text: v.Text, URL: v.URL, Icon: v.Icon, Topic: true, Level: v.Level, Stale: v.Stale, renderer: v.Renderer}
	return r.about(v.Detail, v.Since).with(v.Actions, v.URL, v.Run)
}

// itemRow is the nth item of a topic.
func itemRow(v topics.View, n int) Row {
	it := v.Items[n]
	r := Row{Index: n, run: it.Run, ID: v.ID, Item: it.ID, Text: it.Text, URL: it.URL, Icon: it.Icon, Level: it.Level, Stale: v.ItemStale[n], New: slices.Contains(v.NewItems, n), renderer: it.Renderer}
	return r.about(it.Detail, v.ItemSince[n]).with(it.Actions, it.URL, it.Run)
}

func (r Row) about(detail string, since time.Time) Row {
	r.detail, r.since = detail, max(0, since.UnixMilli())
	return r
}

// says is false for what an older version saved, whose age isn't known.
func (c Card) says() bool { return c.Detail != "" || c.Buttons != "" || c.Stale || c.Since > 0 }

// about is false if there is nothing to say.
func (b *Bar) about(page string, s Spot) (card Card, of Row, ok bool) {
	rows := b.rows
	switch page {
	case "list":
	case "sub":
		rows = b.subRows
	default:
		v, there := find(b.views, s.ID)
		if s.ID == "" || !there || v.Items != nil || b.undoOf(s.ID) != nil || b.open != "" { // the list is where the card would be
			return card, of, false
		}
		if b.seenPin(cardOf{"", v.ID}) {
			return card, of, false
		}
		of = rowOf(v)
		if card, of, ok := b.drawnBy(v.Renderer, "", v.ID, card, of, v.Actions); ok {
			return card, of, true
		}
		rows, s = []Row{of}, Spot{ID: v.ID, Text: v.Text, Topic: true}
	}
	for _, r := range rows {
		if s.ID != "" && r.ID == s.ID && r.Text == s.Text && r.Index == s.Index && r.Topic == s.Topic {
			at := cardOf{r.ID, r.Item}
			if r.Topic {
				at = cardOf{"", r.ID}
			}
			if r.renderer != "" && !r.Undo && !r.List {
				if b.seenPin(at) {
					return card, of, false
				}
				if card, of, ok := b.cardNow(at); ok {
					return card, of, true
				}
			}
			card = Card{Width: min(int(26*b.look.TextSize), b.at.W), Detail: r.detail, Buttons: r.buttons, Stale: r.Stale, Level: r.Level, Since: r.since}
			return card, r, !r.List && !r.Undo && card.says()
		}
	}
	return card, of, false
}

// cardGap is between a card and what it is at. It is the same for all, so none moves when it is pinned.
func (b *Bar) cardGap() int {
	if b.look.Arrows {
		return arrowSize + 1
	}
	return Gap
}

// CardSize answers the page, which measured it, or wants to have it so if it is one of a plugin. A topic has its card where
// its list would be, and a row beside the list.
func (b *Bar) CardSize(serial, w, h int) {
	c := &b.card
	if p := b.pinBy(serial); p != nil {
		if p.sized {
			return
		}
		p.w, p.h = w, h
		b.placePins()
		return
	}
	if c.shown == nil || c.shown.Serial != serial {
		return
	}
	gap := b.cardGap()
	if c.shown.Renderer != "" {
		w, h = b.fits(w, h)
	}
	r, item, side := Rect{W: w, H: h}, Rect{}, ""
	if c.on == "list" || c.on == "sub" {
		l, away := b.listRect, false
		if c.on == "sub" {
			l, away = b.subRect, b.subRect.X < b.listRect.X // or it would be on the other list
		}
		item, side = Rect{l.X, l.Y + c.at.Y, l.W, RowHeight(b.look)}, "left"
		r.X, r.Y = l.X+l.W+gap, item.Y
		if away || r.X+w > b.at.X+b.at.W { // no room there
			r.X, side = l.X-gap-w, "right"
		}
		r.Y = min(r.Y, l.Y+l.H-h)
		if b.look.Top {
			r.Y = max(r.Y, l.Y)
		}
	} else {
		x := b.rect.X
		if c.on == "tip" {
			x = b.tipRect.X
		}
		item, side = Rect{x + c.at.X, b.rect.Y, c.at.W, b.rect.H}, "top"
		r.X = item.X
		if b.look.Right {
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
		default:
			arrow.At = pointAt(r.X, w, item.X, item.W)
		}
		window = arrow.around(r)
	}
	if r != c.rect || arrow != c.arrow {
		c.rect, c.window, c.arrow = r, window, arrow
		b.win.PlaceCard(window, arrow)
	}
}

// around is the window of a card with this arrow.
func (a Arrow) around(r Rect) Rect {
	switch a.Side {
	case "left":
		r.X, r.W = r.X-arrowSize, r.W+arrowSize
	case "right":
		r.W += arrowSize
	case "top":
		r.Y, r.H = r.Y-arrowSize, r.H+arrowSize
	case "bottom":
		r.H += arrowSize
	}
	return r
}

// pointAt is the middle of what a card and its item have in common, from the start of the card.
func pointAt(card, size, item, itemSize int) int {
	middle := (max(card, item)+min(card+size, item+itemSize))/2 - card
	edge := min(arrowEdge, size/2)
	return max(edge, min(middle, size-edge))
}
