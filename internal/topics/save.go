package topics

import (
	"slices"
	"sync"
	"time"

	"github.com/ewilazarus/chyron/internal/files"
)

type saved struct {
	Entries []*entry             `json:"entries"`
	Mutes   map[string]time.Time `json:"mutes"`
}

// Load returns the saved topics, or an empty store with an error if the file is broken.
func Load(path string, now func() time.Time) (*Store, error) {
	s := New(now)
	var from saved
	if err := files.ReadJSON(path, &from); err != nil {
		return s, err
	}
	s.entries = slices.DeleteFunc(from.Entries, func(e *entry) bool { return e == nil })
	if from.Mutes != nil {
		s.mutes = from.Mutes
	}
	return s, nil
}

func (s *Store) Save(path string) error {
	// Held while writing, so an older state can't overwrite a newer one.
	s.mu.Lock()
	defer s.mu.Unlock()
	return files.WriteJSON(path, saved{s.entries, s.mutes})
}

// KeepSaved saves after changes, at most once per interval. stop writes what is still waiting.
func (s *Store) KeepSaved(path string, every time.Duration, done func(error)) (stop func()) {
	changed, quit, finished := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	s.OnChange(func() {
		select {
		case changed <- struct{}{}:
		default: // a save is already due
		}
	})
	go func() {
		defer close(finished)
		for {
			select {
			case <-changed:
			case <-quit:
				select {
				case <-changed:
					done(s.Save(path))
				default:
				}
				return
			}
			select {
			case <-time.After(every):
			case <-quit:
			}
			select { // everything up to here is in this save
			case <-changed:
			default:
			}
			done(s.Save(path))
		}
	}()
	return sync.OnceFunc(func() { close(quit); <-finished })
}
