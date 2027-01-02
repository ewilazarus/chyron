package topics

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// NotThere is the error for a topic or an item that isn't there.
type NotThere struct{ what, id string }

func (e NotThere) Error() string { return "no such " + e.what + ": " + e.id }

// PutItem adds an item to a topic, or replaces the one with the same id. No topic is the bar itself. A topic that isn't
// there is made, with its id as the text.
func (s *Store) PutItem(topic string, it Item) error {
	if it.ID == "" {
		return errors.New("id is required")
	}
	data, err := it.entries()
	if err != nil {
		return err
	}
	if it, err = cleanItem(it); err != nil {
		return err
	}
	at := place{topic, it.ID}
	if topic == "" {
		t, err := clean(Topic{ID: it.ID, Text: it.Text, Icon: it.Icon, Level: it.Level, Detail: it.Detail, URL: it.URL, Run: it.Run,
			Actions: it.Actions, TTL: it.TTL, StaleAfter: it.StaleAfter, Quiet: it.Quiet, Renderer: it.Renderer})
		if err != nil {
			return err
		}
		s.change(func(now time.Time) bool {
			if err = s.room(at, data); err != nil {
				return false
			}
			if i := s.index(t.ID); i >= 0 && s.entries[i].Topic.Items != nil {
				if !s.entries[i].Empty {
					err = fmt.Errorf("%s is a topic, so an item on the bar needs another name", t.ID)
					return false
				}
				s.entries = slices.Delete(s.entries, i, i+1) // nobody sees that topic, so it can't be in the way
			}
			if err = s.put(t, now); err == nil {
				s.collect(at, t.Renderer, data)
			}
			return err == nil
		})
		return err
	}
	return s.inTopic(topic, true, func(e *entry, now time.Time) error {
		if err := s.room(at, data); err != nil {
			return err
		}
		items := slices.Clone(e.Topic.Items)
		if n := slices.IndexFunc(items, func(o Item) bool { return o.key() == it.ID }); n >= 0 && e.GoneRows[it.ID] {
			items = append(slices.Delete(items, n, n+1), it) // if it comes back, then last, as in lineUp
		} else if n >= 0 {
			items[n] = it
		} else if len(items) >= maxItems {
			return fmt.Errorf("more than %d items", maxItems)
		} else {
			items = append(items, it)
		}
		e.posted([]Item{it}, now)
		e.setRows(items, now)
		s.collect(at, it.Renderer, data)
		return nil
	})
}

// PutItems replaces all the items of a topic.
func (s *Store) PutItems(topic string, items []Item) error {
	data := make([][]json.RawMessage, len(items))
	for i, it := range items {
		var err error
		if data[i], err = it.entries(); err != nil {
			return fmt.Errorf("item %d: %w", i+1, err)
		}
	}
	t, err := clean(Topic{ID: topic, Text: "x", Items: append([]Item{}, items...)})
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(t.Items, func(it Item) bool { return it.ID == "" }); i >= 0 {
		return fmt.Errorf("item %d: id is required", i+1)
	}
	return s.inTopic(topic, true, func(e *entry, now time.Time) error {
		if err := s.roomForAll(topic, t.Items, data); err != nil {
			return err
		}
		e.RowPosted = nil
		e.posted(t.Items, now)
		e.setRows(t.Items, now)
		for i, it := range t.Items {
			s.collect(place{topic, it.ID}, it.Renderer, data[i])
		}
		return nil
	})
}

// PutTopic gives a topic a text and an icon, also before it has items. Without items it doesn't show.
func (s *Store) PutTopic(id, text, icon string) error {
	t, err := clean(Topic{ID: id, Text: text, Icon: icon})
	if err != nil {
		return err
	}
	return s.inTopic(id, true, func(e *entry, _ time.Time) error {
		e.Topic.Text, e.Topic.Icon = t.Text, t.Icon
		return nil
	})
}

// RemoveItem takes an item out of a topic, or off the bar if topic is empty.
func (s *Store) RemoveItem(topic, id string) error {
	if topic == "" {
		if !s.isItem(id) || !s.Delete(id) {
			return NotThere{"item", id}
		}
		return nil
	}
	return s.inTopic(topic, false, func(e *entry, _ time.Time) error {
		if !slices.ContainsFunc(e.Topic.Items, func(o Item) bool { return o.key() == id }) {
			return NotThere{"item", id}
		}
		e.dropRow(id)
		return nil
	})
}

// RemoveTopic removes a topic with its items.
func (s *Store) RemoveTopic(id string) error {
	if !s.isTopic(id) || !s.Delete(id) {
		return NotThere{"topic", id}
	}
	return nil
}

// inTopic changes a topic, and can make it if it isn't there. That is one step, or two agents that start together could
// each make it, and one would lose its item.
func (s *Store) inTopic(id string, create bool, f func(*entry, time.Time) error) error {
	made, err := clean(Topic{ID: id, Text: id, Items: []Item{}})
	if err != nil {
		return err
	}
	s.change(func(now time.Time) bool {
		i := s.index(id)
		switch {
		case i < 0 && create:
			if err = s.put(made, now); err != nil {
				return false
			}
			i = s.index(id)
		case i >= 0 && s.entries[i].Topic.Items == nil && create:
			err = fmt.Errorf("%s is an item on the bar, so a topic needs another name", id)
			return false
		case i < 0 || s.entries[i].Topic.Items == nil:
			err = NotThere{"topic", id}
			return false
		}
		err = f(s.entries[i], now)
		return err == nil
	})
	return err
}

func (s *Store) isTopic(id string) bool { there, topic := s.kind(id); return there && topic }
func (s *Store) isItem(id string) bool  { there, topic := s.kind(id); return there && !topic }

func (s *Store) kind(id string) (there, topic bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purge(s.now())
	i := s.index(id)
	return i >= 0, i >= 0 && s.entries[i].Topic.Items != nil
}
