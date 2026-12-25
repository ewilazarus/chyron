package topics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestARestartForgetsNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "topics.json")
	s, c := newStore()
	put(t, s, Topic{ID: "seen", Text: "x", Items: rows("a", "b")})
	put(t, s, Topic{ID: "dismissed", Text: "x"})
	put(t, s, Topic{ID: "muted", Text: "x"})
	put(t, s, Topic{ID: "short", Text: "x", TTL: 60})
	put(t, s, Topic{ID: "new", Text: "x"})
	s.Seen("seen")
	s.Dismiss("dismissed")
	s.Mute("muted", c.t.Add(time.Hour))
	put(t, s, Topic{ID: "seen", Text: "x", Items: rows("a", "b", "c")})
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}

	c.forward(2 * time.Minute) // closed for two minutes
	s, err := Load(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "topics", ids(s), "seen new")
	want(t, "new rows", view(t, s, "seen").NewItems, []int{2})
	want(t, "new", view(t, s, "new").New, true)
	want(t, "muted", s.Muted(), []string{"muted"})
	put(t, s, Topic{ID: "dismissed", Text: "x"})
	want(t, "still dismissed", ids(s), "seen new")
}

func TestABrokenFileStartsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "topics.json")
	for _, content := range []string{"{oops", `{"entries":[null]}`} {
		os.WriteFile(path, []byte(content), 0o600)
		s, err := Load(path, time.Now)
		if s == nil {
			t.Fatalf("%s: no store, %v", content, err)
		}
		want(t, "topics", ids(s), "")
		put(t, s, Topic{ID: "a", Text: "x"})
	}
}

func TestSavingIsNotDoneForEveryPost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "topics.json")
	s, _ := newStore()
	writes := 0
	stop := s.KeepSaved(path, 200*time.Millisecond, func(err error) {
		if err != nil {
			t.Error(err)
		}
		writes++
	})
	for range 5000 {
		put(t, s, Topic{ID: "busy", Text: "x"})
	}
	put(t, s, Topic{ID: "last", Text: "x"})
	stop() // writes what is still waiting
	if writes == 0 || writes > 20 {
		t.Errorf("%d writes for 5001 posts", writes)
	}
	again, err := Load(path, s.now)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "saved", ids(again), "busy last")
}
