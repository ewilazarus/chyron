package ui

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// slideFor and slideEase are those of a topic on the bar, so that a list or a card stays with its topic. See move in bar.html.
const slideFor = 360 * time.Millisecond

func slideEase(t float64) float64 { return bezier(.2, .75, .2, 1, t) }

// bezier is the cubic-bezier of CSS.
func bezier(x1, y1, x2, y2, t float64) float64 {
	at := func(a, b, s float64) float64 { return 3*(1-s)*(1-s)*s*a + 3*(1-s)*s*s*b + s*s*s }
	low, high := 0.0, 1.0
	for range 20 {
		if mid := (low + high) / 2; at(x1, x2, mid) < t {
			low = mid
		} else {
			high = mid
		}
	}
	return at(y1, y2, (low+high)/2)
}

// slider puts a window somewhere, or lets it slide there from where it is. It only slides sideways.
type slider struct {
	mu   sync.Mutex
	turn int // of the last call; an older one that still slides has to stop
	x    int
}

func (s *slider) move(r bar.Rect, slide bool, set func(bar.Rect)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn++
	turn, from, started := s.turn, s.x, time.Now()
	if !slide || from == r.X {
		s.x = r.X
		set(r)
		return
	}
	step := func() bool {
		at, t := r, float64(time.Since(started))/float64(slideFor)
		if t < 1 {
			at.X = from + int(float64(r.X-from)*slideEase(t))
		}
		s.x = at.X
		set(at)
		return t < 1
	}
	step()
	go func() {
		for more := true; more; {
			time.Sleep(8 * time.Millisecond)
			s.mu.Lock()
			more = s.turn == turn && step()
			s.mu.Unlock()
		}
	}()
}

// stop leaves it where it is.
func (s *slider) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn++
}

// listWindow is the window of a list. Where windows can be transparent, the page has all the room a list can take, and the
// window shows the part with the list, as with the strip: so nothing in it jumps when it grows.
type listWindow struct {
	*application.WebviewWindow
	hand  atomic.Bool
	up    bool // it grows upwards, from a bar at the bottom
	there bool
	at    slider
	end   *time.Timer // hides it once it has closed
}

func (l *listWindow) show(r bar.Rect, rows []bar.Row, opened bool) {
	if l.end != nil {
		l.end.Stop()
	}
	call(l.WebviewWindow, "render", rows, opened, r.H)
	l.at.move(r, l.there && !opened && !calm(), func(r bar.Rect) {
		room := r
		room.H = max(r.H, 1000)
		if l.up {
			room.Y -= room.H - r.H
		}
		crop(l.WebviewWindow, r, room)
	})
	if !l.there || opened {
		l.Show()
		raise(l.WebviewWindow)
	}
	l.there = true
}

func (l *listWindow) hide() {
	call(l.WebviewWindow, "point", -1, -1)
	l.there = false
	if !rolls {
		l.Hide()
		return
	}
	call(l.WebviewWindow, "leave")
	l.end = time.AfterFunc(130*time.Millisecond, func() { l.Hide() })
}
