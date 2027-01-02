package bar

import (
	"slices"

	"github.com/ewilazarus/chyron/internal/topics"
)

// The order that the user gave to the items with a place at an end of the bar.

const mostSorted = 200 // ids to remember

// KeepOrder brings back that order, and calls save when it changes.
func (b *Bar) KeepOrder(ids []string, save func([]string)) {
	b.sorted, b.saveOrder, b.force = slices.Clone(ids), save, true
}

// PressSort is the start of dragging an item to another place among its neighbours, until Release. The bar holds still.
func (b *Bar) PressSort() { b.PressBar(); b.sorting = true }

// Sort is where the user let go of it: these are the items at one end of the bar, from the TV to the gear. Some of that end
// may be behind "+N", and they keep their places.
func (b *Bar) Sort(ids []string) {
	zone, all := -1, []string{}
	for i, id := range ids {
		v, ok := find(b.views, id)
		if z := b.look.zone(v); !ok || z != atTV && z != atGear || i > 0 && z != zone || slices.Contains(ids[:i], id) {
			return
		} else {
			zone = z
		}
	}
	if len(ids) < 2 {
		return
	}
	for _, v := range b.views {
		if b.look.zone(v) == zone {
			all = append(all, v.ID)
		}
	}
	ids = slices.Clone(ids)
	if zone == atGear { // kept from the end on, so that new ones are the last here too
		slices.Reverse(ids)
		slices.Reverse(all)
	}
	for _, id := range all {
		if !slices.Contains(b.sorted, id) {
			b.sorted = append(b.sorted, id)
		}
	}
	next := 0
	for i, id := range b.sorted { // they share the places they had
		if slices.Contains(ids, id) {
			b.sorted[i] = ids[next]
			next++
		}
	}
	views := b.store.Views()
	for i := 0; i < len(b.sorted) && len(b.sorted) > mostSorted; {
		if _, ok := find(views, b.sorted[i]); ok {
			i++
		} else {
			b.sorted = slices.Delete(b.sorted, i, i+1)
		}
	}
	b.force = true
	if b.saveOrder != nil {
		b.saveOrder(slices.Clone(b.sorted))
	}
}

// bySorted puts what the user has sorted first, and leaves the rest as it came.
func bySorted(views []topics.View, sorted []string) {
	rank := map[string]int{}
	for i, id := range sorted {
		rank[id] = i - len(sorted)
	}
	slices.SortStableFunc(views, func(p, q topics.View) int { return rank[p.ID] - rank[q.ID] })
}
