package ui

import (
	"math"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/bar"
)

func TestBezier(t *testing.T) {
	for _, x := range []float64{0, .25, .5, 1} {
		if got := bezier(.3, .3, .7, .7, x); math.Abs(got-x) > .001 {
			t.Errorf("a straight one at %v: %v", x, got)
		}
	}
	if got := bezier(.42, 0, 1, 1, .5); math.Abs(got-.3154) > .001 {
		t.Errorf("ease-in in the middle: %v", got)
	}
}

func TestAWindowSlidesToItsPlace(t *testing.T) {
	s, xs := slider{}, []int{}
	set := func(r bar.Rect) { xs = append(xs, r.X) }
	s.move(bar.Rect{X: 100}, false, set)
	s.move(bar.Rect{X: 200}, true, set)
	time.Sleep(slideFor / 4)
	s.move(bar.Rect{X: 300}, true, set) // it turns up again meanwhile
	time.Sleep(slideFor + 200*time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if xs[0] != 100 || xs[len(xs)-1] != 300 || len(xs) < 5 {
		t.Fatalf("%v", xs)
	}
	for i := range xs[1:] {
		if xs[i+1] < xs[i] {
			t.Fatalf("it went back: %v", xs)
		}
	}
}
