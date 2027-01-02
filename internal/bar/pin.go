package bar

import (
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

// pinned is a card that stays until the user closes it, or its item goes. It has no arrow, because it isn't always at its
// item.
type pinned struct {
	card  Card
	of    Row
	rect  Rect
	in    bool      // the pointer is on it
	loose bool      // it was unpinned, and goes once the pointer has been away for a moment
	left  time.Time // when the pointer went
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
	return Card{Renderer: name, Width: r.Width, Height: r.Height, Pin: r.Pin, Topic: topic, Item: item, Text: of.Text, Icon: of.Icon,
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
	p := &pinned{card: *c.shown, of: c.of, rect: b.freeSpot(c.rect), in: b.inCard}
	c.shown, c.on, c.rect, c.window, c.gone = nil, "", Rect{}, Rect{}, b.now()
	b.inCard = false
	b.pins = append(b.pins, p)
	b.win.PinCard(serial, p.rect)
	b.win.MarkCard("", Spot{})
	return true
}

// freeSpot is the nearest place along the bar where it covers no pinned card, or where it is if there is none.
func (b *Bar) freeSpot(r Rect) Rect {
	free := func(r Rect) bool {
		return !slices.ContainsFunc(b.pins, func(p *pinned) bool {
			o := p.rect
			return r.X < o.X+o.W && o.X < r.X+r.W && r.Y < o.Y+o.H && o.Y < r.Y+r.H
		})
	}
	if free(r) {
		return r
	}
	best, far := r, -1
	for _, p := range b.pins {
		for _, x := range []int{p.rect.X + p.rect.W + Gap, p.rect.X - Gap - r.W} {
			to := r
			to.X = x
			if d := max(x-r.X, r.X-x); x >= b.at.X && x+r.W <= b.at.X+b.at.W && free(to) && (far < 0 || d < far) {
				best, far = to, d
			}
		}
	}
	return best
}

// fits is the size that the page of a renderer may have.
func (b *Bar) fits(w, h, gap int) (int, int) {
	high := b.at.Y - b.screen.Y
	if b.look.Top {
		high = b.screen.Y + b.screen.H - b.at.Y - b.at.H
	}
	return max(minCardW, min(w, b.at.W)), max(minCardH, min(h, high-gap-b.look.Margin))
}

// sizePinned keeps the side of it that is next to the bar where it is.
func (b *Bar) sizePinned(p *pinned, w, h int) {
	w, h = b.fits(w, h, Gap)
	r := Rect{p.rect.X, p.rect.Y, w, h}
	if !b.look.Top {
		r.Y += p.rect.H - h
	}
	b.movePinned(p, r)
}

// movePinned also brings it back when the screen got smaller.
func (b *Bar) movePinned(p *pinned, r Rect) {
	r.X = max(b.screen.X, min(r.X, b.screen.X+b.screen.W-r.W))
	r.Y = max(b.screen.Y, min(r.Y, b.screen.Y+b.screen.H-r.H))
	if r != p.rect {
		p.rect = r
		b.win.PinCard(p.card.Serial, r)
	}
}

func (b *Bar) closePinned(p *pinned) {
	b.pins = slices.DeleteFunc(b.pins, func(o *pinned) bool { return o == p })
	b.win.ClosePinned(p.card.Serial)
}

// renewPins is for when the topics have changed.
func (b *Bar) renewPins() {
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
		b.movePinned(p, p.rect)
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

// pointPins tells them where the pointer is, and returns how long until one that was unpinned goes.
func (b *Bar) pointPins(x, y int, moved bool, now time.Time) time.Duration {
	wait := time.Minute
	for _, p := range slices.Clone(b.pins) {
		in := !b.inCard && p.rect.has(x, y) // the other card is on top
		switch {
		case in && (moved || !p.in):
			b.win.PointPinned(p.card.Serial, x-p.rect.X, y-p.rect.Y)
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
			}
		}
	}
	return wait
}

// Failed says that the page of a card didn't start. The item has the default card until the pointer comes again.
// One that was pinned in the meantime would stay empty, so it goes.
func (b *Bar) Failed(serial int) {
	if p := b.pinBy(serial); p != nil {
		b.closePinned(p)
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
