package topics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ewilazarus/chyron/internal/plugins"
)

// The data of an item with a renderer is collected, so that its card can show more than the last of it. Nothing here looks
// into an entry.
const (
	maxEntries   = 2000    // of an item
	maxHistory   = 1 << 20 // in bytes, also of an item
	maxHistories = 100
)

// place is where an item is: on the bar, if topic is empty.
type place struct{ topic, item string }

type history struct {
	renderer string
	first    int // the number of its first entry, which tells it from an earlier one of the same item
	entries  []collected
	size     int
}

// collected is an entry with its number, which is higher than that of all before it.
type collected struct {
	n    int
	data json.RawMessage
}

// entries takes the data apart. A list is several entries.
func (i Item) entries() ([]json.RawMessage, error) {
	var line bytes.Buffer // each entry is a line of a file
	if len(i.Data) == 0 {
		return nil, nil
	}
	if err := json.Compact(&line, i.Data); err != nil {
		return nil, fmt.Errorf("bad data: %w", err)
	}
	data := line.Bytes()
	switch {
	case string(data) == "null":
		return nil, nil
	case i.Renderer == "":
		return nil, errors.New("data needs a renderer")
	case data[0] != '[':
		return []json.RawMessage{data}, nil
	}
	var all []json.RawMessage
	err := json.Unmarshal(data, &all)
	return all, err
}

func checkRenderer(name string) error {
	if name == "" {
		return nil
	}
	return plugins.CheckName(name)
}

var errHistories = fmt.Errorf("there are already %d items with data", maxHistories)

// room, as everything below, needs the lock.
func (s *Store) room(at place, data []json.RawMessage) error {
	if len(data) > 0 && s.histories[at] == nil && len(s.histories) >= maxHistories {
		return errHistories
	}
	return nil
}

// roomForAll is for when these will be all the items of a topic.
func (s *Store) roomForAll(topic string, items []Item, data [][]json.RawMessage) error {
	n := 0
	for at := range s.histories {
		if at.topic != topic {
			n++
		}
	}
	for i, it := range items {
		if len(data[i]) > 0 || s.histories[place{topic, it.ID}] != nil {
			n++
		}
	}
	if n > maxHistories && slices.ContainsFunc(data, func(d []json.RawMessage) bool { return len(d) > 0 }) {
		return errHistories
	}
	return nil
}

func (s *Store) collect(at place, renderer string, data []json.RawMessage) {
	if len(data) == 0 {
		return
	}
	h := s.histories[at]
	if h == nil || h.renderer != renderer {
		h = &history{renderer: renderer, first: s.entry + 1}
		s.histories[at] = h
	}
	for _, d := range data {
		s.entry++
		h.entries = append(h.entries, collected{s.entry, d})
		h.size += len(d)
	}
	h.trim()
	s.toSave()
}

func (h *history) trim() {
	drop := max(0, len(h.entries)-maxEntries)
	for i, e := range h.entries[:len(h.entries)-1] { // the last one stays, however big
		if i >= drop && h.size <= maxHistory {
			break
		}
		h.size -= len(e.data)
		drop = max(drop, i+1)
	}
	h.entries = slices.Delete(h.entries, 0, drop) // clears what is left behind, or it would stay in memory
}

// dropHistories forgets those whose item is gone, or has another renderer now.
func (s *Store) dropHistories() {
	for at, h := range s.histories {
		if s.rendererOf(at) != h.renderer {
			delete(s.histories, at)
			s.toSave()
		}
	}
}

func (s *Store) rendererOf(at place) string {
	id := at.topic
	if id == "" {
		id = at.item
	}
	i := s.index(id)
	if i < 0 {
		return ""
	}
	t := s.entries[i].Topic
	if at.topic == "" {
		if t.Items != nil {
			return ""
		}
		return t.Renderer
	}
	for _, it := range t.Items {
		if it.key() == at.item {
			return it.Renderer
		}
	}
	return ""
}

func (s *Store) toSave() {
	select {
	case s.collected <- struct{}{}:
	default: // a save is already due
	}
}

// History returns what an item has collected after the entry with this number, oldest first, and the number of the last
// one. The topic is empty for an item on the bar. Zero is before all of them.
func (s *Store) History(topic, item string, after int) (added []json.RawMessage, last int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	last = after
	h := s.histories[place{topic, item}]
	if h == nil {
		return nil, last
	}
	for _, e := range h.entries {
		if e.n > after {
			added, last = append(added, e.data), e.n
		}
	}
	return added, last
}
