package bar

import (
	"slices"
	"strings"

	"github.com/ewilazarus/chyron/internal/topics"
)

// PluginPlace is where the user wants an item that a plugin draws. At is tv or gear for that end of the bar, and anything else is in
// line with the others. Beside the dot it stays for as long as it is there, seen or not.
type PluginPlace struct {
	At        string
	BesideDot bool
}

// The bar from the TV to the gear. "+N" is before the last one.
const (
	atTV = iota
	urgent
	inLine
	atGear
)

func (l Look) placeOf(v topics.View) PluginPlace {
	if v.Items != nil || v.Renderer == "" {
		return PluginPlace{}
	}
	return l.Places[pluginOf(v.Renderer)][v.ID]
}

func pluginOf(renderer string) string {
	plugin, _, _ := strings.Cut(renderer, "/")
	return plugin
}

// besideDot is for the card of an item, which can also be in a topic.
func (l Look) besideDot(renderer string, of cardOf) bool {
	return l.Places[pluginOf(renderer)][ItemKey(of.topic, of.item)].BesideDot
}

// ItemKey is the name of an item in the settings of a plugin.
func ItemKey(topic, item string) string {
	if topic == "" {
		return item
	}
	return topic + "/" + item
}

func (l Look) zone(v topics.View) int {
	switch at := l.placeOf(v).At; {
	case at == "tv":
		return atTV
	case at == "gear":
		return atGear
	case v.Level == "urgent":
		return urgent
	}
	return inLine
}

// order is from the TV to the gear. What came first is next to the TV, or to the gear if it belongs there, unless the user has
// sorted the items there.
func (l Look) order(views []topics.View, sorted []string) {
	slices.SortStableFunc(views, func(p, q topics.View) int { return l.zone(p) - l.zone(q) })
	if i := slices.IndexFunc(views, func(v topics.View) bool { return l.zone(v) != atTV }); i >= 0 {
		bySorted(views[:i], sorted)
	} else {
		bySorted(views, sorted)
	}
	if i := slices.IndexFunc(views, func(v topics.View) bool { return l.zone(v) == atGear }); i >= 0 {
		bySorted(views[i:], sorted)
		slices.Reverse(views[i:])
	}
}

// at is the end of the bar for the page; empty is in line.
func (l Look) at(v topics.View) string { return [...]string{atTV: "tv", atGear: "gear"}[l.zone(v)] }

// hides is the order in which the topics of these zones go behind "+N": the newest first, and those at the ends last.
func hides(zones []int) []int {
	out := []int{}
	for _, zone := range []int{inLine, urgent, atGear, atTV} {
		of := []int{}
		for i, z := range zones {
			if z == zone {
				of = append(of, i)
			}
		}
		if zone != atGear { // there, the newest is the first one
			slices.Reverse(of)
		}
		out = append(out, of...)
	}
	return out
}
