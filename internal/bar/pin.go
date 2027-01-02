package bar

import (
	"cmp"
	"slices"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// Renderer is what the bar has to know about what draws a card.
type Renderer struct {
	Width, Height int // at first
	Pin           bool
}

// The least that a page can make of its card.
const minCardW, minCardH = 120, 40

// pinned is a card that stays until the user closes it, or its item goes. See pack.go for
// where it is.
type pinned struct {
	card   Card
	of     Row
	along  int  // how far from the end of the bar with the TV it was pinned
	w, h   int  // what its page wants
	rect   Rect // empty while it can't be seen
	window Rect // with its arrow
	mark   Mark
	pack   int  // which one it is in; -1 if it can't be seen
	sized  bool // the user has chosen w and h
	held   bool // and off: where the card starts, from the middle of its item
	off    int
	lit    bool      // the pointer is on its item
	in     bool      // the pointer is on it
	loose  bool      // it was unpinned, and goes once the pointer has been away for a moment
	left   time.Time // when the pointer went
}

// SetRenderers says how to find a renderer by its name.
func (b *Bar) SetRenderers(find func(name string) (Renderer, bool)) { b.renderers = find }

// drawnBy makes it the card of a renderer, if the item has one that is there. topic is empty for an item on the bar.
func (b *Bar) drawnBy(name, topic, item string, card Card, of Row, actions []topics.Action) (Card, Row, bool) {
	if name == "" || b.renderers == nil || b.card.failed == (cardOf{topic, item}) {
		return card, of, false
	}
	r, ok := b.renderers(name)
	if !ok {
		return card, of, false
	}
	of.buttons, of.does = all(actions)
	return Card{Renderer: name, Width: r.Width, Height: r.Height, Pin: r.Pin && (!b.look.Folded || b.look.besideDot(name)), Topic: topic, Item: item, Text: of.Text, Icon: of.Icon,
		Detail: of.detail, Buttons: of.buttons, Stale: of.Stale, Level: of.Level, Since: of.since}, of, true
}

// cardOf tells items apart by their ids, whatever they say now.
type cardOf struct{ topic, item string }

func (c Card) of() cardOf { return cardOf{c.Topic, c.Item} }

func (b *Bar) pinOf(of cardOf) *pinned {
	for _, p := range b.pins {
		if p.card.of() == of {
			return p
		}
	}
	return nil
}

func (b *Bar) pinBy(serial int) *pinned {
	for _, p := range b.pins {
		if p.card.Serial == serial {
			return p
		}
	}
	return nil
}

// TogglePin is a click on the pin of a card. It says whether the card is pinned now.
func (b *Bar) TogglePin(serial int) bool {
	if p := b.pinBy(serial); p != nil {
		p.loose, p.left = !p.loose, b.now()
		return !p.loose
	}
	c := &b.card
	if c.shown == nil || c.shown.Serial != serial || !c.shown.Pin || c.rect.W == 0 {
		return false
	}
	p := &pinned{card: *c.shown, of: c.of, along: c.rect.X - b.at.X, w: c.rect.W, h: c.rect.H, in: b.inCard}
	if b.look.Right {
		p.along = b.at.X + b.at.W - c.rect.X - c.rect.W
	}
	old := b.pinOf(p.card.of()) // one that can't be seen, or there would be no card
	pins := slices.DeleteFunc(slices.Clone(b.pins), func(o *pinned) bool { return o == old })
	pins = append(pins, p)
	if _, ok := b.pinSpots(pins); !ok { // the screen is full
		return false
	}
	c.shown, c.on, c.rect, c.window, c.gone = nil, "", Rect{}, Rect{}, b.now()
	b.inCard = false
	if old != nil {
		b.closePinned(old)
	}
	b.pins = pins
	b.placePins()
	b.win.MarkCard("", Spot{})
	return true
}

func (b *Bar) closePinned(p *pinned) {
	b.pins = slices.DeleteFunc(b.pins, func(o *pinned) bool { return o == p })
	for _, o := range b.pins { // the others move up
		o.held = o.held && o.pack != p.pack
	}
	b.win.ClosePinned(p.card.Serial)
}

// renewPins is for when the topics have changed. Tick places them.
func (b *Bar) renewPins() {
	b.restorePins()
	for _, p := range slices.Clone(b.pins) {
		card, of, ok := b.cardNow(p.card.of())
		if !ok || card.Renderer != p.card.Renderer {
			b.closePinned(p)
			continue
		}
		card.Serial = p.card.Serial
		if card != p.card || of.does != p.of.does {
			p.card = card
			b.win.ChangeCard(card)
		}
		p.of = of
	}
}

// cardNow is what the card of an item with a renderer has to say now. It is not ok if the item doesn't show.
func (b *Bar) cardNow(at cardOf) (card Card, of Row, ok bool) {
	views := b.store.Views()
	if at.topic == "" {
		v, there := find(views, at.item)
		if !there || v.Items != nil {
			return card, of, false
		}
		return b.drawnBy(v.Renderer, "", v.ID, card, rowOf(v), v.Actions)
	}
	v, _ := find(views, at.topic)
	for i, it := range v.Items {
		if it.ID == at.item {
			return b.drawnBy(it.Renderer, at.topic, it.ID, card, itemRow(v, i), it.Actions)
		}
	}
	return card, of, false
}

// seenPin is true if the item has a pinned card that can be seen.
func (b *Bar) seenPin(of cardOf) bool {
	p := b.pinOf(of)
	return p != nil && p.rect.W > 0
}

// pointPins tells them where the pointer is, and returns how long until one that was unpinned goes.
func (b *Bar) pointPins(x, y int, moved bool, now time.Time) time.Duration {
	wait := time.Minute
	for _, p := range slices.Clone(b.pins) {
		in := !b.inCard && p.window.has(x, y) // the other card is on top
		switch {
		case in && (moved || !p.in):
			b.win.PointPinned(p.card.Serial, x-p.window.X, y-p.window.Y)
		case !in && p.in:
			b.win.PointPinned(p.card.Serial, -1, -1)
			p.left = now
		}
		p.in = in
		if p.loose && !in {
			if due := p.left.Add(cardGrace).Sub(now); due > 0 {
				wait = min(wait, due)
			} else {
				b.closePinned(p)
				b.placePins()
			}
		}
	}
	return wait
}

// lightPins shows what belongs together while the pointer is on a pinned card or on its item.
func (b *Bar) lightPins() {
	page := "bar"
	if b.look.Folded {
		page = "tip"
	}
	if dim := b.card.shown != nil && b.card.rect.W > 0; dim != b.dimmed {
		b.dimmed = dim
		b.win.DimPinned(dim)
	}
	over, mark := "", Spot{}
	if b.visible && (b.inTip || b.inBar && !b.look.Folded) {
		over = b.spots[page].ID
	}
	for _, p := range b.pins {
		id := cmp.Or(p.card.Topic, p.card.Item)
		if lit := (over == id || p.in) && p.rect.W > 0; lit != p.lit {
			p.lit = lit
			b.win.LightPinned(p.card.Serial, lit)
		}
		if v, ok := find(b.views, id); ok && p.in && p.rect.W > 0 {
			mark = Spot{ID: id, Text: v.Text, Topic: true}
		}
	}
	if mark == b.marked || b.card.shown != nil { // that one has the mark
		return
	}
	if b.marked = mark; mark.ID == "" {
		page = ""
	}
	b.win.MarkCard(page, mark)
}

// Failed says that the page of a card didn't start. The item has the default card until the pointer comes again.
// One that was pinned in the meantime would stay empty, so it goes.
func (b *Bar) Failed(serial int) {
	if p := b.pinBy(serial); p != nil {
		b.closePinned(p)
		b.placePins()
		return
	}
	c := &b.card
	if c.shown == nil || c.shown.Serial != serial {
		return
	}
	c.failed = c.shown.of()
	if card, of, ok := b.about(c.on, c.at); ok {
		b.drawCard(card, of)
	} else {
		b.hideCard()
	}
}
