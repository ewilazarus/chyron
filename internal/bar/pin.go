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

// pinned is a card that stays until the user closes it, or its item goes. It is at its item
// if there is room.
type pinned struct {
	card   Card
	of     Row
	along  int  // how far from the end of the bar with the TV it was pinned
	w, h   int  // what its page wants
	rect   Rect // empty while it can't be seen
	window Rect // with its arrow
	mark   Mark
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
	if pins = append(pins, p); slices.Contains(b.pinSpots(pins), pinSpot{}) { // the screen is full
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

// Mark says to which item a pinned card belongs: with an arrow if one reaches it, and else with a tag of this height, at the
// top of the card, that has the icon and the text of the item. Neither is for as long as it isn't known where the item is.
type Mark struct {
	Arrow Arrow
	Tag   int
}

type pinSpot struct {
	card, window Rect // as in cardState
	mark         Mark
}

// placePins puts the pinned cards where they belong now: at their items on the bar, or beside the dot while it is folded.
func (b *Bar) placePins() {
	spots := b.pinSpots(b.pins)
	for i, p := range b.pins {
		if spots[i] != (pinSpot{p.rect, p.window, p.mark}) {
			p.rect, p.window, p.mark = spots[i].card, spots[i].window, spots[i].mark
			b.win.PinCard(p.card.Serial, p.window, p.mark)
		}
	}
	if c := b.card.shown; c != nil && b.seenPin(c.of()) { // the pinned one is back
		b.hideCard()
	}
}

// itemAt is where the item of a card is on the screen, or the topic it is in. It is not there if it is behind "+N" or not
// beside the dot, and not known while a page is still drawing.
func (b *Bar) itemAt(of cardOf) (at Place, there, known bool) {
	id, page, left := cmp.Or(of.topic, of.item), "bar", b.rect.X
	if b.look.Folded {
		if b.tip == nil || len(b.tip.Topics) == 0 {
			return at, false, true
		}
		page, left = "tip", b.tipRect.X
		if b.tipRect.W == 0 {
			return at, false, false
		}
	}
	places := b.places[page]
	at, there = places[id]
	at.X += left
	return at, there, places != nil
}

// pinSpots is where these cards go, none of them on another. Those that don't show get an empty one. If there isn't room for
// all of them, the largest get smaller.
func (b *Bar) pinSpots(pins []*pinned) []pinSpot {
	sizes, show := make([]Rect, len(pins)), []int{}
	for i, p := range pins {
		if b.visible && (!b.look.Folded || b.look.besideDot(p.card.Renderer)) {
			sizes[i].W, sizes[i].H = b.fits(p.w, p.h)
			show = append(show, i)
		}
	}
	for {
		spots, ok := b.trySpots(pins, sizes, show)
		large := -1
		for _, i := range show {
			if s := sizes[i]; (s.W > minCardW || s.H > minCardH) && (large < 0 || s.W*s.H > sizes[large].W*sizes[large].H) {
				large = i
			}
		}
		if ok || large < 0 {
			return spots
		}
		s := &sizes[large]
		s.W, s.H = max(minCardW, s.W*3/4), max(minCardH, s.H*3/4)
	}
}

// trySpots is not ok if there isn't room for cards of these sizes.
func (b *Bar) trySpots(pins []*pinned, sizes []Rect, show []int) (spots []pinSpot, ok bool) {
	spots, ok = make([]pinSpot, len(pins)), true
	taken, pointing := []Rect{}, []reach{}
	tag := int(2 * b.look.TextSize)
	_, highest := b.fits(0, 1<<30)
	if b.look.Arrows { // who was pinned first gets one first
		for _, i := range show {
			if at, there, _ := b.itemAt(pins[i].card.of()); there {
				if more, ok := b.lineUp(append(slices.Clone(pointing), b.reachOf(i, at, sizes[i].W))); ok {
					pointing = more
				}
			}
		}
	}
	for _, r := range pointing {
		side := "bottom"
		card := Rect{r.x, b.rect.Y - b.cardGap() - sizes[r.pin].H, r.w, sizes[r.pin].H}
		if b.look.Top {
			side, card.Y = "top", b.rect.Y+b.rect.H+b.cardGap()
		}
		arrow := Arrow{side, r.middle - r.x}
		spots[r.pin] = pinSpot{card, arrow.around(card), Mark{Arrow: arrow}}
		taken = append(taken, card)
	}
	for _, i := range show {
		if spots[i].card.W > 0 {
			continue
		}
		at, there, known := b.itemAt(pins[i].card.of())
		along, w, h, mark := pins[i].along, sizes[i].W, sizes[i].H, Mark{}
		if known {
			mark.Tag, h = tag, min(h+tag, max(highest, minCardH+tag))
		}
		switch {
		case there && b.look.Right:
			along = b.at.X + b.at.W - at.X - at.W
		case there:
			along = at.X - b.at.X
		case b.look.Folded:
			along = 0
		}
		r, free := b.freeSpot(along, w, h, taken)
		if !free {
			ok = false
			continue
		}
		spots[i] = pinSpot{r, r, mark}
		taken = append(taken, r)
	}
	return spots, ok
}

// reach is a card next to the bar with an arrow that has to point at middle: it can be from first to last, and is best at wish.
type reach struct{ pin, middle, w, first, last, wish, x int }

func (b *Bar) reachOf(pin int, item Place, w int) reach {
	edge := min(arrowEdge, w/2)
	r := reach{pin: pin, middle: item.X + item.W/2, w: w, wish: item.X}
	if b.look.Right {
		r.wish += item.W - w
	}
	r.first, r.last = max(b.at.X, r.middle-w+edge), min(b.at.X+b.at.W-w, r.middle-edge)
	return r
}

// lineUp puts cards beside each other, in the order of their items. It is not ok if an arrow wouldn't reach.
func (b *Bar) lineUp(cards []reach) ([]reach, bool) {
	slices.SortStableFunc(cards, func(p, q reach) int { return p.middle - q.middle })
	from := b.at.X
	for i := range cards { // as far to the left as they can be
		c := &cards[i]
		if c.x = max(c.first, from); c.x > c.last {
			return nil, false
		}
		from = c.x + c.w + Gap
	}
	to := b.at.X + b.at.W
	for i := len(cards) - 1; i >= 0; i-- { // and from there to where they are best
		c := &cards[i]
		c.x = max(c.x, min(c.wish, c.last, to-c.w))
		to = c.x - Gap
	}
	return cards, true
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

// renewPins is for when the topics have changed. Tick places them.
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
	over, mark := "", Spot{}
	if b.visible && (b.inTip || b.inBar && !b.look.Folded) {
		over = b.spots[page].ID
	}
	for _, p := range b.pins {
		id := cmp.Or(p.card.Topic, p.card.Item)
		if lit := over == id && p.rect.W > 0; lit != p.lit {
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
