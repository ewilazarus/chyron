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
	along int       // how far from the end of the bar with the TV it was pinned
	w, h  int       // what its page wants
	rect  Rect      // empty while it can't be seen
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
	if pins = append(pins, p); slices.Contains(b.pinSpots(pins), Rect{}) { // the screen is full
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

// fits is the size that the page of a renderer may have.
func (b *Bar) fits(w, h int) (int, int) {
	high := b.rect.Y - b.screen.Y
	if b.look.Top {
		high = b.screen.Y + b.screen.H - b.rect.Y - b.rect.H
	}
	return max(minCardW, min(w, b.at.W)), max(minCardH, min(h, high-b.cardGap()-b.look.Margin))
}

// placePins puts the pinned cards where they belong now: at the bar, or at the dot while it is folded.
func (b *Bar) placePins() {
	spots := b.pinSpots(b.pins)
	for i, p := range b.pins {
		if spots[i] != p.rect {
			p.rect = spots[i]
			b.win.PinCard(p.card.Serial, p.rect)
		}
	}
	if c := b.card.shown; c != nil && b.seenPin(c.of()) { // the pinned one is back
		b.hideCard()
	}
}

// pinSpots is where these cards go, none of them on another. Those that don't show get an empty one. If there isn't room for
// all of them, the largest get smaller.
func (b *Bar) pinSpots(pins []*pinned) []Rect {
	spots, sizes, show := make([]Rect, len(pins)), make([]Rect, len(pins)), []int{}
	for i, p := range pins {
		if b.visible && (!b.look.Folded || b.look.besideDot(p.card.Renderer)) {
			sizes[i].W, sizes[i].H = b.fits(p.w, p.h)
			show = append(show, i)
		}
	}
	for {
		taken, large, all := []Rect{}, -1, true
		for _, i := range show {
			wish := pins[i].along
			if b.look.Folded {
				wish = 0
			}
			r, ok := b.freeSpot(wish, sizes[i].W, sizes[i].H, taken)
			if spots[i] = r; ok {
				taken = append(taken, r)
			}
			all = all && ok
			if s := sizes[i]; (s.W > minCardW || s.H > minCardH) && (large < 0 || s.W*s.H > sizes[large].W*sizes[large].H) {
				large = i
			}
		}
		if all || large < 0 {
			return spots
		}
		s := &sizes[large]
		s.W, s.H = max(minCardW, s.W*3/4), max(minCardH, s.H*3/4)
	}
}

// freeSpot is the place for a card of this size that is next to the bar and nearest to along, which counts from the end with
// the TV. If none is free there, it is further from the bar.
func (b *Bar) freeSpot(along, w, h int, taken []Rect) (Rect, bool) {
	r := Rect{X: b.at.X + along, W: w, H: h}
	if b.look.Right {
		r.X = b.at.X + b.at.W - along - w
	}
	first, last := b.at.X, b.at.X+b.at.W-w
	xs := []int{max(first, min(r.X, last)), first, last}
	ys := []int{b.rect.Y - b.cardGap() - h}
	if b.look.Top {
		ys[0] = b.rect.Y + b.rect.H + b.cardGap()
	}
	for _, o := range taken {
		xs = append(xs, o.X+o.W+Gap, o.X-Gap-w)
		if b.look.Top {
			ys = append(ys, o.Y+o.H+Gap)
		} else {
			ys = append(ys, o.Y-Gap-h)
		}
	}
	far := func(a, b int) int { return max(a-b, b-a) }
	slices.SortStableFunc(xs, func(p, q int) int { return far(p, r.X) - far(q, r.X) })
	slices.SortStableFunc(ys[1:], func(p, q int) int { return far(p, ys[0]) - far(q, ys[0]) })
	for _, r.Y = range ys {
		for _, r.X = range xs {
			if r.X >= first && r.X <= last && r.Y >= b.screen.Y && r.Y+h <= b.screen.Y+b.screen.H && !slices.ContainsFunc(taken, func(o Rect) bool {
				return r.X < o.X+o.W+Gap && o.X < r.X+w+Gap && r.Y < o.Y+o.H+Gap && o.Y < r.Y+h+Gap
			}) {
				return r, true
			}
		}
	}
	return Rect{}, false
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
	}
	b.placePins()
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
				b.placePins()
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
