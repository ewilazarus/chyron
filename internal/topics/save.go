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
	Rows    []RowMute            `json:"row_mutes,omitempty"`
}

// Load returns the saved topics, or an empty store with an error if the file is broken.
func Load(path string, now func() time.Time) (*Store, error) {
	s := New(now)
	var from saved
	if err := files.ReadJSON(path, &from); err != nil {
		return s, err
	}
	s.entries = slices.DeleteFunc(from.Entries, func(e *entry) bool { return e == nil })
	for _, e := range s.entries {
		if e.Empty {
			e.Topic.Items = []Item{}
		}
		if e.RowPosted == nil && !e.Updated.IsZero() { // from before version 3
			e.posted(e.Topic.Items, e.Updated)
		}
	}
	if from.Mutes != nil {
		s.mutes = from.Mutes
	}
	s.rowMutes = from.Rows
	return s, nil
}

func (s *Store) Save(path string) error {
	s.saving.Lock() // so an older state can't overwrite a newer one
	defer s.saving.Unlock()
	s.mu.Lock() // not while writing: the bar would wait for the disk
	data, err := files.JSON(saved{s.entries, s.mutes, s.rowMutes})
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return files.Write(path, data)
}

// KeepSaved saves after changes, at most once per interval, and tries again if that fails, less and less often.
// stop writes what is still waiting.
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
		failed, wait, retry := false, every, every
		for {
			if !failed {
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
			}
			select {
			case <-time.After(wait):
			case <-quit:
			}
			select { // everything up to here is in this save
			case <-changed:
			default:
			}
			err := s.Save(path)
			done(err)
			failed, wait = err != nil, every
			if failed {
				retry = min(2*retry, max(every, time.Minute))
				wait = retry
				select {
				case <-quit:
					return
				default:
				}
			} else {
				retry = every
			}
		}
	}()
	return sync.OnceFunc(func() { close(quit); <-finished })
}
