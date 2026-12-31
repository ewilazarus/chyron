package ui

import (
	"testing"
	"time"
)

// The pages end the "Undo" on the TV when what is left is less than zero, so that must not be rounded away.
func TestUndoLeft(t *testing.T) {
	for left, want := range map[time.Duration]int64{-1: -1, -time.Second: -1, 0: 0, 1500 * time.Millisecond: 1500} {
		if got := undoLeft(left); got != want {
			t.Errorf("%d ns: got %d, want %d", left, got, want)
		}
	}
}
