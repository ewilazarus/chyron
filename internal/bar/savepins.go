package bar

import "slices"

// SavedPin is a pinned card as it is kept for the next start.
type SavedPin struct {
	Topic    string `json:"topic,omitempty"` // empty for an item on the bar
	Item     string `json:"item"`
	Renderer string `json:"renderer"`
	Along    int    `json:"along"`       // these are as in pinned
	W        int    `json:"w,omitempty"` // zero if the user hasn't resized it
	H        int    `json:"h,omitempty"`
	Held     bool   `json:"held,omitempty"`
	Off      int    `json:"off,omitempty"`
}

// KeepPins brings back the cards that were pinned, and calls save when that changes.
func (b *Bar) KeepPins(saved []SavedPin, save func([]SavedPin)) {
	b.waiting, b.saved, b.save = slices.Clone(saved), slices.Clone(saved), save
	b.Changed()
}

func (b *Bar) savePins() {
	if b.save == nil || b.grab != nil {
		return
	}
	now := []SavedPin{}
	for _, p := range b.pins {
		if p.loose {
			continue
		}
		s := SavedPin{Topic: p.card.Topic, Item: p.card.Item, Renderer: p.card.Renderer, Along: p.along, Held: p.held}
		if p.sized {
			s.W, s.H = p.w, p.h
		}
		if p.held {
			s.Off = p.off
		}
		now = append(now, s)
	}
	if now = append(now, b.waiting...); !slices.Equal(now, b.saved) {
		b.saved = now
		b.save(slices.Clone(now))
	}
}

// restorePins pins again what was pinned. What belongs to a plugin that isn't there waits for it, and the rest is forgotten
// if its item is gone or is drawn by something else now.
func (b *Bar) restorePins() {
	b.waiting = slices.DeleteFunc(b.waiting, func(s SavedPin) bool {
		at := cardOf{s.Topic, s.Item}
		if b.rendererOf(at) != s.Renderer || b.pinOf(at) != nil {
			return true
		}
		if b.renderers == nil {
			return false
		}
		r, ok := b.renderers(s.Renderer)
		if !ok {
			return false
		}
		card, of, ok := b.cardNow(at)
		if !ok || !r.Pin {
			return true
		}
		b.hideCard() // its window is the one that gets pinned
		b.serial++
		card.Serial = b.serial
		p := &pinned{card: card, of: of, along: s.Along, w: r.Width, h: r.Height, held: s.Held, off: s.Off, pack: -1}
		if s.W > 0 && s.H > 0 {
			p.w, p.h, p.sized = s.W, s.H, true
		}
		b.pins = append(b.pins, p)
		b.win.DrawCard(card)
		b.win.PinCard(card.Serial, Rect{}, Mark{}) // hidden until it is placed
		return true
	})
}

// rendererOf is empty if the item doesn't show.
func (b *Bar) rendererOf(at cardOf) string {
	for _, v := range b.store.Views() {
		if at.topic == "" && v.ID == at.item && v.Items == nil {
			return v.Renderer
		}
		for _, it := range v.Items {
			if at.topic == v.ID && at.topic != "" && it.ID == at.item {
				return it.Renderer
			}
		}
	}
	return ""
}
