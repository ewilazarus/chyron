package topics

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ewilazarus/chyron/internal/files"
	"github.com/ewilazarus/chyron/internal/plugins"
)

// Each history has a file of its own, or every new entry would write all of them. Its first line says whose it is, and
// each other line is an entry. New ones are added at the end, until there are so many old ones that it is written anew.
type header struct {
	Topic    string `json:"topic"`
	Item     string `json:"item"`
	Renderer string `json:"renderer"`
}

// kept is what a file has.
type kept struct {
	first, last  int // numbers of entries. A file with another first one is of an earlier history
	lines, bytes int
	known        bool // its renderer is there. If not, the file waits for it
}

type keeper struct {
	s    *Store
	dir  string
	find func(string) (plugins.Renderer, bool)
	has  map[place]kept
}

func fileOf(at place) string {
	sum := sha256.Sum256([]byte(at.topic + "\x00" + at.item))
	return hex.EncodeToString(sum[:16]) + ".jsonl"
}

// KeepHistory brings back the histories in dir, and saves what is added, at most once per interval. find says whether a
// renderer is there and wants that. stop writes what is still waiting.
func (s *Store) KeepHistory(dir string, find func(string) (plugins.Renderer, bool), every time.Duration, done func(error)) (stop func()) {
	k := &keeper{s, dir, find, map[place]kept{}}
	if err := k.load(); err != nil {
		done(err)
	}
	quit, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-s.collected:
			case <-quit:
				done(k.save())
				return
			}
			done(k.save())
			select {
			case <-time.After(every):
			case <-quit:
			}
		}
	}()
	return sync.OnceFunc(func() { close(quit); <-finished })
}

func (k *keeper) load() error {
	paths, err := filepath.Glob(filepath.Join(k.dir, "*.jsonl"))
	wrong := []error{err}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			wrong = append(wrong, err)
			continue
		}
		of, entries, whole, err := parse(data)
		at := place{of.Topic, of.Item}
		if err == nil && filepath.Base(path) != fileOf(at) {
			err = errors.New("it has the name of another one")
		}
		if err != nil {
			wrong = append(wrong, fmt.Errorf("%s: %w; kept as .broken", path, err), os.Rename(path, path+".broken"))
			continue
		}
		k.s.mu.Lock()
		switch r, known := k.find(of.Renderer); {
		case k.s.rendererOf(at) != of.Renderer || r.Memory:
			err = os.Remove(path)
		case !known:
			k.has[at] = kept{}
		case k.s.histories[at] == nil:
			k.s.collect(at, of.Renderer, entries)
			if h := k.s.histories[at]; h != nil && whole {
				k.has[at] = kept{h.first, k.s.entry, len(entries), len(data), true}
			} else {
				k.has[at] = kept{known: true} // to write it anew
			}
		}
		k.s.mu.Unlock()
		wrong = append(wrong, err)
	}
	return errors.Join(wrong...)
}

// parse is not whole if the last line was cut off, as by a crash. Without that line it is fine.
func parse(data []byte) (of header, entries []json.RawMessage, whole bool, err error) {
	end := bytes.LastIndexByte(data, '\n') + 1
	lines := bytes.Split(bytes.TrimSuffix(data[:end], []byte("\n")), []byte("\n"))
	if err := json.Unmarshal(lines[0], &of); err != nil {
		return of, nil, false, err
	}
	for i, line := range lines[1:] {
		if !json.Valid(line) {
			return of, nil, false, fmt.Errorf("line %d is no JSON", i+2)
		}
		entries = append(entries, line)
	}
	return of, entries, end == len(data), nil
}

// save does as little as it can with the lock held, because the bar would wait for the disk.
func (k *keeper) save() error {
	type job struct {
		at   place
		text []byte
		anew bool
		then kept
	}
	jobs, gone := []job{}, []place{}
	k.s.mu.Lock()
	for at, h := range k.s.histories {
		r, known := k.find(h.renderer)
		if !known || r.Memory {
			continue
		}
		has := k.has[at]
		j := job{at: at, then: has}
		j.anew = has.first != h.first || has.lines >= 2*maxEntries || has.bytes >= 2*maxHistory || h.entries[0].n > has.last+1
		if j.anew {
			top, _ := json.Marshal(header{at.topic, at.item, h.renderer})
			j.text, j.then = append(top, '\n'), kept{first: h.first, known: true}
		}
		for _, e := range h.entries {
			if e.n > j.then.last {
				j.text = append(append(j.text, e.data...), '\n')
				j.then.last, j.then.lines = e.n, j.then.lines+1
			}
		}
		if j.then.bytes += len(j.text); len(j.text) > 0 {
			jobs = append(jobs, j)
		}
	}
	for at, has := range k.has {
		if h := k.s.histories[at]; h == nil && (has.known || k.s.rendererOf(at) == "") {
			gone = append(gone, at)
		}
	}
	k.s.mu.Unlock()
	wrong := []error{}
	for _, j := range jobs {
		path := filepath.Join(k.dir, fileOf(j.at))
		var err error
		if j.anew {
			err = files.Write(path, j.text)
		} else {
			err = add(path, j.text)
		}
		if err != nil { // it may have half of it, so the next time it is written anew
			wrong = append(wrong, err)
			j.then = kept{known: true}
		}
		k.has[j.at] = j.then
	}
	for _, at := range gone {
		if err := os.Remove(filepath.Join(k.dir, fileOf(at))); err != nil && !errors.Is(err, os.ErrNotExist) {
			wrong = append(wrong, err)
			continue
		}
		delete(k.has, at)
	}
	return errors.Join(wrong...)
}

func add(path string, text []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	return errors.Join(err, f.Close())
}
