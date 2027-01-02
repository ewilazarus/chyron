package bar

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ewilazarus/chyron/internal/topics"
)

// Pinned cards are one balloon: a pack, in the order of their items. It starts where the first item of the bar is, and is at
// the same place while the bar is folded. Each card keeps its own window, and draws its part of the balloon.

// Mark is how a pinned card looks at its place.
type Mark struct {
	Side  string `json:"side"`  // where its window has room for an arrow. Only the card that isn't pinned has one
	Tag   int    `json:"tag"`   // the height of a line at its top with the icon and the text of its item, or 0
	Left  bool   `json:"left"`  // another card of the pack is there
	Right bool   `json:"right"` // and there
	Top   bool   `json:"top"`   // the bar is above it
	Fixed string `json:"fixed"` // l or r is the end of the pack that stays where it is
}

type pinSpot struct {
	card, window Rect // as in cardState
	mark         Mark
}

// First is where Placed has the first place on the bar. Its X is from the end with the TV.
const First = ""

// fits is the size that the page of a renderer may have.
func (b *Bar) fits(w, h int) (int, int) {
	high := b.rect.Y - b.screen.Y
	if b.look.Top {
		high = b.screen.Y + b.screen.H - b.rect.Y - b.rect.H
	}
	return max(minCardW, min(w, b.at.W)), max(minCardH, min(h, high-b.cardGap()-b.look.Margin))
}

// pinRoom is where pinned cards can be. The dot can be higher than the bar, and they are clear of both.
func (b *Bar) pinRoom() Rect {
	dot, gap := DotRect(b.screen, b.look), b.cardGap()
	r := Rect{X: b.at.X, W: b.at.W - b.first}
	if !b.look.Right {
		r.X += b.first
	}
	if b.look.Top {
		r.Y = max(b.at.Y+b.at.H, dot.Y+dot.H) + gap
		r.H = b.screen.Y + b.screen.H - b.look.Margin - r.Y
	} else {
		r.Y = b.screen.Y + b.look.Margin
		r.H = min(b.at.Y, dot.Y) - gap - r.Y
	}
	return r
}

func (b *Bar) tagHeight() int { return int(2 * b.look.TextSize) }

// placePins puts the pinned cards where they belong now.
// Without room for all of them, the last ones have to wait.
func (b *Bar) placePins() {
	spots, ok := b.pinSpots(b.pins)
	for n := len(b.pins) - 1; !ok; n-- {
		spots, ok = b.pinSpots(b.pins[:n])
	}
	for i, p := range b.pins {
		to := pinSpot{}
		if i < len(spots) {
			to = spots[i]
		}
		p.rect = to.card
		if to.window != p.window || to.mark != p.mark {
			p.window, p.mark = to.window, to.mark
			b.win.PinCard(p.card.Serial, p.window, p.mark)
		}
	}
	if c := b.card.shown; c != nil && b.seenPin(c.of()) { // the pinned one is back
		b.hideCard()
	}
}

// outOfSight says whether the item of a card can't be seen: it is behind "+N", or not beside the dot.
func (b *Bar) outOfSight(of cardOf) bool {
	page := "bar"
	if b.look.Folded {
		page = "tip"
		if b.tip == nil || len(b.tip.Topics) == 0 {
			return true
		}
	}
	places := b.places[page]
	_, there := places[cmp.Or(of.topic, of.item)]
	return places != nil && !there // or the page is still drawing
}

// pinSpots is where these cards go. Those that don't show get an empty place. It is not ok if there isn't room for all.
func (b *Bar) pinSpots(pins []*pinned) ([]pinSpot, bool) {
	spots, all, widths := make([]pinSpot, len(pins)), []int{}, map[int]int{}
	room, sum, h := b.pinRoom(), 0, minCardH
	for i, p := range pins {
		if b.visible && (!b.look.Folded || b.look.besideDot(p.card.Renderer)) {
			all = append(all, i)
			widths[i] = max(minCardW, min(p.w, room.W))
			sum, h = sum+widths[i], max(h, p.h)
		}
	}
	for sum > room.W { // the widest get narrower
		i := slices.MaxFunc(all, func(i, j int) int { return widths[i] - widths[j] })
		if widths[i] <= minCardW {
			return spots, false
		}
		less := min(sum-room.W, widths[i]-minCardW, 8)
		widths[i], sum = widths[i]-less, sum-less
	}
	order := func(i int) int {
		id := cmp.Or(pins[i].card.Topic, pins[i].card.Item)
		return slices.IndexFunc(b.views, func(v topics.View) bool { return v.ID == id })
	}
	slices.SortStableFunc(all, func(i, j int) int { return order(i) - order(j) })
	side, x, tag := "bottom", room.X, 0
	if b.look.Top {
		side = "top"
	}
	if b.look.Right {
		slices.Reverse(all)
		x += room.W - sum
	}
	if len(all) > 1 || len(all) == 1 && b.outOfSight(pins[all[0]].card.of()) {
		tag = b.tagHeight()
	}
	h = min(h+tag, max(room.H, minCardH+tag))
	y := room.Y
	if !b.look.Top {
		y += room.H - h
	}
	for n, i := range all {
		s := pinSpot{card: Rect{x, y, widths[i], h}, mark: Mark{Tag: tag, Left: n > 0, Right: n < len(all)-1, Top: b.look.Top}}
		if !b.look.Right && n == 0 {
			s.mark.Fixed = "l"
		} else if b.look.Right && n == len(all)-1 {
			s.mark.Fixed = "r"
		}
		s.window = s.card
		if b.look.Arrows { // the window is as that of a card with an arrow, so it doesn't change when that gets pinned
			s.mark.Side = side
			s.window = Arrow{Side: side}.around(s.card)
		}
		spots[i] = s
		x += widths[i]
	}
	return spots, true
}

// grab is a pinned card whose edge the user drags.
type grab struct {
	pins              []*pinned // all that show, from left to right
	nth               int
	left, right, away bool // which edges. away is the one that is not at the bar
	x, y              int  // where the pointer was
	widths            []int
	height            int
}

// GrabPin is the start of dragging an edge: l, r, a for the one away from the bar, or two of them for a corner. Between two
// cards, it moves the line between them. At the end of the pack, all of its cards change.
func (b *Bar) GrabPin(serial int, edges string) {
	p := b.pinBy(serial)
	if p == nil || p.rect.W == 0 {
		return
	}
	g := &grab{x: b.x, y: b.y, height: p.rect.H - p.mark.Tag}
	g.left = strings.Contains(edges, "l") && p.mark.Fixed != "l"
	g.right = strings.Contains(edges, "r") && p.mark.Fixed != "r"
	g.away = strings.Contains(edges, "a")
	for _, o := range b.pins {
		if o.rect.W > 0 {
			g.pins = append(g.pins, o)
		}
	}
	slices.SortFunc(g.pins, func(p, q *pinned) int { return p.rect.X - q.rect.X })
	g.nth = slices.Index(g.pins, p)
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
	dx, dy, h, room := b.x-g.x, b.y-g.y, g.height, b.pinRoom()
	widths, sum, between := slices.Clone(g.widths), 0, -1
	for _, w := range widths {
		sum += w
	}
	if g.left && g.nth > 0 {
		between = g.nth - 1
	} else if g.right && g.nth < len(widths)-1 {
		between = g.nth
	}
	switch {
	case between >= 0:
		d := max(minCardW-widths[between], min(dx, widths[between+1]-minCardW))
		widths[between] += d
		widths[between+1] -= d
	case g.right:
		widths = share(widths, min(sum+dx, room.W))
	case g.left:
		widths = share(widths, min(sum-dx, room.W))
	}
	if g.away {
		if !b.look.Top {
			dy = -dy
		}
		h = max(minCardH, min(h+dy, room.H-g.pins[0].mark.Tag))
	}
	for i, p := range g.pins {
		p.w, p.h, p.sized = widths[i], h, true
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
