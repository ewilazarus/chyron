package bar

import (
	"cmp"
	"reflect"
	"slices"
)

// Pinned cards that would touch are one balloon: a pack. Each keeps its own window, and draws its part of the balloon.

// Mark is how a pinned card looks at its place.
type Mark struct {
	Side  string `json:"side"`  // where the arrows are, as in Arrow. No side is no arrow
	At    []int  `json:"at"`    // along the card. Those of others in the pack can be below it, and partly beside it
	Tag   int    `json:"tag"`   // the height of a line at its top with the icon and the text of its item, or 0
	Left  bool   `json:"left"`  // another card of the pack is there
	Right bool   `json:"right"` // and there
	Top   bool   `json:"top"`   // the bar is above it
	Fixed string `json:"fixed"` // l or r is the end that stays where it is, beside the dot
}

type pinSpot struct {
	card, window Rect // as in cardState
	mark         Mark
	pack         int
}

type room struct {
	pin, w, wish int // where it would be by itself
	middle       int // of its item
	there        bool
}

type pack struct {
	rooms   []room
	x, w, h int
}

// fits is the size that the page of a renderer may have.
func (b *Bar) fits(w, h int) (int, int) {
	return max(minCardW, min(w, b.at.W)), max(minCardH, min(h, b.highest()))
}

func (b *Bar) highest() int {
	high := b.rect.Y - b.screen.Y
	if b.look.Top {
		high = b.screen.Y + b.screen.H - b.rect.Y - b.rect.H
	}
	return high - b.cardGap() - b.look.Margin
}

func (b *Bar) tagHeight() int { return int(2 * b.look.TextSize) }

// placePins puts the pinned cards where they belong now: at their items on the bar, or beside the dot while it is folded.
// Without room for all of them, the last ones have to wait.
func (b *Bar) placePins() {
	spots, ok := b.pinSpots(b.pins)
	for n := len(b.pins) - 1; !ok; n-- {
		spots, ok = b.pinSpots(b.pins[:n])
	}
	for i, p := range b.pins {
		to := pinSpot{pack: -1}
		if i < len(spots) {
			to = spots[i]
		}
		p.rect, p.pack = to.card, to.pack
		if to.window != p.window || !reflect.DeepEqual(to.mark, p.mark) {
			p.window, p.mark = to.window, to.mark
			b.win.PinCard(p.card.Serial, p.window, p.mark)
		}
	}
	if c := b.card.shown; c != nil && b.seenPin(c.of()) { // the pinned one is back
		b.hideCard()
	}
}

// itemAt is where the item of a card is on the screen, or the topic it is in, or the "+N" it is behind. There is none if it
// isn't beside the dot. It is not known while a page is still drawing.
func (b *Bar) itemAt(of cardOf) (at Place, there, own, known bool) {
	page, left := "bar", b.rect.X
	if b.look.Folded {
		if b.tip == nil || len(b.tip.Topics) == 0 {
			return at, false, false, true
		}
		page, left = "tip", b.tipRect.X
		if b.tipRect.W == 0 {
			return at, false, false, false
		}
	}
	places := b.places[page]
	if at, own = places[cmp.Or(of.topic, of.item)]; !own {
		at, there = places[More]
	}
	at.X += left
	return at, there || own, own, places != nil
}

// stripEnd is where the strip beside the dot starts: the near end of its first item. It is not ok on the bar, or while there
// is no strip.
func (b *Bar) stripEnd() (x int, ok bool) {
	if !b.look.Folded || b.tip == nil || b.tipRect.W == 0 {
		return 0, false
	}
	for _, at := range b.places["tip"] {
		end := at.X
		if b.look.Right {
			end += at.W
		}
		if !ok || b.look.Right && end > x || !b.look.Right && end < x {
			x, ok = end, true
		}
	}
	return x + b.tipRect.X, ok
}

// pinSpots is where these cards go. Those that don't show get an empty place. It is not ok if there isn't room for all.
func (b *Bar) pinSpots(pins []*pinned) ([]pinSpot, bool) {
	spots, heights := make([]pinSpot, len(pins)), make([]int, len(pins))
	rooms, sum := []room{}, 0
	for i, p := range pins {
		spots[i].pack = -1
		if b.visible && (!b.look.Folded || b.look.besideDot(p.card.Renderer)) {
			r := room{pin: i}
			r.w, heights[i] = b.fits(p.w, p.h)
			rooms, sum = append(rooms, r), sum+r.w
		}
	}
	for sum > b.at.W { // the widest get narrower
		r := slices.MaxFunc(rooms, func(p, q room) int { return p.w - q.w })
		if r.w <= minCardW {
			return spots, false
		}
		i := slices.Index(rooms, r)
		less := min(sum-b.at.W, r.w-minCardW, 8)
		rooms[i].w, sum = r.w-less, sum-less
	}
	for i := range rooms {
		r := &rooms[i]
		p := pins[r.pin]
		at, there, _, _ := b.itemAt(p.card.of())
		along := p.along
		if b.look.Folded && !p.held {
			along = 0
		}
		r.wish, r.there, r.middle = b.at.X+along, there, at.X+at.W/2
		if b.look.Right {
			r.wish = b.at.X + b.at.W - along - r.w
		}
		switch {
		case !there:
			r.middle = r.wish + r.w/2
		case p.held:
			r.wish = r.middle + p.off
		case b.look.Right:
			r.wish = at.X + at.W - r.w
		default:
			r.wish = at.X
		}
	}
	slices.SortStableFunc(rooms, func(p, q room) int { return p.middle - q.middle })
	packs := []pack{}
	if _, ok := b.stripEnd(); ok && len(rooms) > 0 { // all start at the same place
		packs, rooms = append(packs, b.packOf(pins, heights, rooms)), nil
	}
	for _, r := range rooms {
		packs = append(packs, b.packOf(pins, heights, []room{r}))
	}
	for i := 0; i+1 < len(packs); {
		p, q := packs[i], packs[i+1]
		if p.x+p.w+Gap <= q.x {
			i++
			continue
		}
		packs = slices.Replace(packs, i, i+2, b.packOf(pins, heights, slices.Concat(p.rooms, q.rooms)))
		i = max(0, i-1) // it may touch the one before now
	}
	for n, p := range packs {
		b.furnish(spots, pins, p, n)
	}
	return spots, true
}

// packOf puts a pack where the arrows are nearest to the middle of their cards, or where the user has left it. Beside the
// dot it starts with the strip.
func (b *Bar) packOf(pins []*pinned, heights []int, rooms []room) pack {
	p := pack{rooms: rooms}
	held := slices.ContainsFunc(rooms, func(r room) bool { return pins[r.pin].held })
	first, last := b.at.X, b.at.X+b.at.W
	sum, n := 0, 0
	for _, r := range rooms {
		switch {
		case held && !pins[r.pin].held:
		case held || !r.there || len(rooms) == 1:
			sum, n = sum+r.wish-p.w, n+1
		default:
			sum, n = sum+r.middle-r.w/2-p.w, n+1
		}
		p.w += r.w
		p.h = max(p.h, heights[r.pin])
	}
	least, most := -1<<30, 1<<30
	for _, r := range rooms {
		if r.there {
			least, most = max(least, r.middle+arrowEdge-p.w), min(most, r.middle-arrowEdge)
		}
	}
	p.x = sum / n
	if end, ok := b.stripEnd(); ok {
		p.x = end
		if b.look.Right {
			p.x -= p.w
		}
	}
	p.x = min(max(p.x, least), most)
	p.x = max(first, min(p.x, last-p.w))
	return p
}

// furnish says how each card of a pack looks.
func (b *Bar) furnish(spots []pinSpot, pins []*pinned, p pack, n int) {
	side := "bottom"
	if b.look.Top {
		side = "top"
	}
	arrows := []int{}
	for _, r := range p.rooms {
		if at := max(p.x+arrowEdge, min(r.middle, p.x+p.w-arrowEdge)); r.there && b.look.Arrows && !slices.Contains(arrows, at) {
			arrows = append(arrows, at)
		}
	}
	tag := 0
	for _, r := range p.rooms {
		if _, _, own, known := b.itemAt(pins[r.pin].card.of()); len(p.rooms) > 1 || known && (!own || !b.look.Arrows) {
			tag = b.tagHeight()
		}
	}
	fixed := ""
	if _, ok := b.stripEnd(); ok {
		fixed = "l"
		if b.look.Right {
			fixed = "r"
		}
	}
	h := min(p.h+tag, max(b.highest(), minCardH+tag))
	x, y := p.x, b.rect.Y-b.cardGap()-h
	if b.look.Top {
		y = b.rect.Y + b.rect.H + b.cardGap()
	}
	for i, r := range p.rooms {
		s := pinSpot{card: Rect{x, y, r.w, h}, pack: n, mark: Mark{Tag: tag, Left: i > 0, Right: i < len(p.rooms)-1, Top: b.look.Top}}
		if fixed == "l" && i == 0 || fixed == "r" && i == len(p.rooms)-1 {
			s.mark.Fixed = fixed
		}
		s.window = s.card
		if len(arrows) > 0 { // all windows are equally high
			s.mark.Side = side
			s.window = Arrow{Side: side}.around(s.card)
		}
		for _, at := range arrows {
			if at > x-arrowSize && at < x+r.w+arrowSize {
				s.mark.At = append(s.mark.At, at-x)
			}
		}
		spots[r.pin] = s
		x += r.w
	}
}

// grab is a pinned card whose edge the user drags.
type grab struct {
	pins              []*pinned // of the pack, from left to right
	nth               int
	left, right, away bool // which edges. away is the one that is not at the bar
	x, y              int  // where the pointer was
	from              int  // where the pack was
	widths            []int
	height            int
	first, last       int // how far the pack can go
}

// GrabPin is the start of dragging an edge: l, r, a for the one away from the bar, or two of them for a corner. Between two
// cards of a pack, it moves the line between them. At the ends of a pack, all of its cards change.
func (b *Bar) GrabPin(serial int, edges string) {
	p := b.pinBy(serial)
	if p == nil || p.rect.W == 0 {
		return
	}
	g := &grab{x: b.x, y: b.y, height: p.rect.H - p.mark.Tag, first: b.at.X, last: b.at.X + b.at.W}
	for _, e := range edges {
		switch e {
		case 'l':
			g.left = p.mark.Fixed != "l"
		case 'r':
			g.right = p.mark.Fixed != "r"
		case 'a':
			g.away = true
		}
	}
	for _, o := range b.pins {
		switch {
		case o.rect.W == 0:
		case o.pack == p.pack:
			g.pins = append(g.pins, o)
		case o.rect.X < p.rect.X:
			g.first = max(g.first, o.rect.X+o.rect.W+Gap)
		default:
			g.last = min(g.last, o.rect.X-Gap)
		}
	}
	slices.SortFunc(g.pins, func(p, q *pinned) int { return p.rect.X - q.rect.X })
	g.nth, g.from = slices.Index(g.pins, p), g.pins[0].rect.X
	for _, o := range g.pins {
		g.widths = append(g.widths, o.rect.W)
	}
	b.hideCard()
	b.grab = g
}

// DropPin is the end of it.
func (b *Bar) DropPin() { b.grab = nil }

// drag gives the cards the size that the pointer asks for. From then on their pages have no say in it.
func (b *Bar) drag() {
	g := b.grab
	if slices.ContainsFunc(g.pins, func(p *pinned) bool { return p.rect.W == 0 || !slices.Contains(b.pins, p) }) {
		b.grab = nil
		return
	}
	dx, dy, x, h := b.x-g.x, b.y-g.y, g.from, g.height
	widths, sum := slices.Clone(g.widths), 0
	least, most := 1<<30, -1<<30 // of the arrows, which have to stay on the pack
	for i, p := range g.pins {
		sum += widths[i]
		if at, there, _, _ := b.itemAt(p.card.of()); there {
			least, most = min(least, at.X+at.W/2-arrowEdge), max(most, at.X+at.W/2+arrowEdge)
		}
	}
	between := -1
	if g.left && g.nth > 0 {
		between = g.nth - 1
	} else if g.right && g.nth < len(widths)-1 {
		between = g.nth
	}
	switch least, most := min(least, x+sum), max(most, x); {
	case between >= 0:
		d := max(minCardW-widths[between], min(dx, widths[between+1]-minCardW))
		widths[between] += d
		widths[between+1] -= d
	case g.right:
		widths = share(widths, max(min(sum+dx, g.last-x), most-x))
	case g.left:
		widths = share(widths, max(min(sum-dx, x+sum-g.first), x+sum-least))
		for _, w := range widths {
			sum -= w
		}
		x += sum
	}
	if g.away {
		if !b.look.Top {
			dy = -dy
		}
		h = max(minCardH, min(h+dy, b.highest()-g.pins[0].mark.Tag))
	}
	for i, p := range g.pins {
		p.w, p.h, p.sized = widths[i], h, true
		if _, ok := b.stripEnd(); ok { // where it is on the bar stays as it was
			continue
		}
		p.held = true
		if at, there, _, _ := b.itemAt(p.card.of()); there {
			p.off = x - at.X - at.W/2
		}
		p.along = x - b.at.X
		if b.look.Right {
			p.along = b.at.X + b.at.W - x - widths[i]
		}
		x += widths[i]
	}
}

// share makes cards as wide as sum together, each by as much as it was. None gets too narrow.
func share(widths []int, sum int) []int {
	was := 0
	for _, w := range widths {
		was += w
	}
	out, left := make([]int, len(widths)), max(sum, len(widths)*minCardW)
	for i, w := range widths {
		out[i] = max(minCardW, w*max(sum, 0)/was)
		left -= out[i]
	}
	for left != 0 { // what rounding and the narrow ones have changed
		i := slices.Index(out, slices.Max(out))
		d := max(left, minCardW-out[i])
		out[i] += d
		left -= d
	}
	return out
}
