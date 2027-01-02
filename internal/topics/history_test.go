package topics

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/plugins"
)

func item(id, renderer, data string) Item {
	it := Item{ID: id, Text: id, Renderer: renderer}
	if data != "" {
		it.Data = json.RawMessage(data)
	}
	return it
}

func post(t *testing.T, s *Store, topic string, it Item) {
	t.Helper()
	if err := s.PutItem(topic, it); err != nil {
		t.Fatal(err)
	}
}

func has(t *testing.T, s *Store, topic, id, want string) {
	t.Helper()
	all, _ := s.History(topic, id, 0)
	out := []string{}
	for _, e := range all {
		out = append(out, string(e))
	}
	if got := strings.Join(out, " "); got != want {
		t.Errorf("%s/%s has %q, want %q", topic, id, got, want)
	}
}

func stopped() (*Store, *time.Time) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	return New(func() time.Time { return now }), &now
}

func TestDataIsCollected(t *testing.T) {
	for _, topic := range []string{"", "lab"} {
		s, _ := stopped()
		post(t, s, topic, item("cpu", "chart/line", `{ "v": 1 }`))
		post(t, s, topic, item("cpu", "chart/line", `[2, [3], "x\ny"]`))
		post(t, s, topic, item("cpu", "chart/line", ``))
		post(t, s, topic, item("cpu", "chart/line", `null`))
		post(t, s, topic, item("cpu", "chart/line", `[]`))
		has(t, s, topic, "cpu", `{"v":1} 2 [3] "x\ny"`)
		_, last := s.History(topic, "cpu", 0)
		post(t, s, topic, item("cpu", "chart/line", `5`))
		if added, _ := s.History(topic, "cpu", last); len(added) != 1 || string(added[0]) != "5" {
			t.Errorf("after the last: %s", added)
		}
		for _, v := range s.Views() {
			for _, it := range v.Items {
				if it.Data != nil {
					t.Error("the item itself holds the data")
				}
			}
		}
	}
}

func TestDataIsNoNews(t *testing.T) {
	for _, topic := range []string{"", "lab"} {
		s, _ := stopped()
		post(t, s, topic, item("cpu", "", ""))
		s.SeenAll()
		post(t, s, topic, item("cpu", "chart/line", "1"))
		post(t, s, topic, item("cpu", "chart/bar", "2"))
		if s.Views()[0].New {
			t.Errorf("topic %q is new", topic)
		}
	}
}

func TestLimitsOfAHistory(t *testing.T) {
	s, _ := stopped()
	for i := range maxEntries + 1 {
		post(t, s, "", item("cpu", "chart/line", fmt.Sprint(i)))
	}
	all, _ := s.History("", "cpu", 0)
	if len(all) != 2000 || string(all[0]) != "1" {
		t.Errorf("%d entries from %s", len(all), all[0])
	}
	big := `"` + strings.Repeat("x", 300_000) + `"`
	for range 5 {
		post(t, s, "", item("big", "chart/line", big))
	}
	if all, _ := s.History("", "big", 0); len(all) != 3 {
		t.Errorf("%d entries of 300 kB", len(all))
	}
}

func TestTooManyHistories(t *testing.T) {
	s, _ := stopped()
	for i := range 100 {
		post(t, s, "", item(fmt.Sprint(i), "chart/line", "1"))
	}
	if err := s.PutItem("", item("more", "chart/line", "1")); err == nil || !strings.Contains(err.Error(), "100") {
		t.Error(err)
	}
	if len(s.Views()) != 100 {
		t.Error("what was refused is on the bar")
	}
	if err := s.PutItems("lab", []Item{item("a", "chart/line", "1")}); err == nil {
		t.Error("a list passed")
	}
	post(t, s, "", item("more", "chart/line", "")) // without data it is an item as any other
	post(t, s, "", item("7", "chart/line", "2"))
	s.Delete("8")
	post(t, s, "", item("more", "chart/line", "1"))
}

func TestBadData(t *testing.T) {
	s, _ := stopped()
	for name, it := range map[string]Item{"no renderer": item("a", "", "1"), "bad name": item("a", "chart", "1"), "no JSON": item("a", "chart/line", "{")} {
		if s.PutItem("", it) == nil || s.PutItem("lab", it) == nil || s.PutItems("lab", []Item{it}) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if len(s.Views()) != 0 {
		t.Error("something is on the bar")
	}
}

func TestWhenAHistoryGoes(t *testing.T) {
	s, now := stopped()
	fill := func() {
		post(t, s, "", item("cpu", "chart/line", "1"))
		post(t, s, "lab", item("cpu", "chart/line", "2"))
		post(t, s, "lab", item("mem", "chart/line", "3"))
	}
	fill()
	s.Dismiss("cpu")
	s.DismissRow("lab", Item{ID: "mem"})
	has(t, s, "", "cpu", "1")
	has(t, s, "lab", "mem", "3")
	s.Undismiss(View{Topic: Topic{ID: "cpu"}})
	has(t, s, "", "cpu", "1")
	s.RemoveItem("", "cpu")
	has(t, s, "", "cpu", "")
	has(t, s, "lab", "cpu", "2")
	if err := s.PutItems("lab", []Item{item("mem", "chart/line", "4")}); err != nil {
		t.Fatal(err)
	}
	has(t, s, "lab", "cpu", "")
	has(t, s, "lab", "mem", "3 4")
	post(t, s, "lab", item("mem", "chart/bar", "5"))
	has(t, s, "lab", "mem", "5")
	post(t, s, "lab", item("mem", "", ""))
	has(t, s, "lab", "mem", "")
	s.RemoveTopic("lab")
	fill()
	*now = now.Add(25 * time.Hour)
	s.Views()
	has(t, s, "", "cpu", "")
	has(t, s, "lab", "mem", "")
}

func TestDismissSeenKeeps(t *testing.T) {
	s, _ := stopped()
	post(t, s, "", item("a", "chart/line", ""))
	post(t, s, "", item("b", "", ""))
	s.SeenAll()
	gone := s.DismissSeen(func(v View) bool { return v.Renderer != "" })
	if len(gone) != 1 || gone[0].ID != "b" || len(s.Views()) != 1 {
		t.Errorf("gone: %v", gone)
	}
}

// find knows chart/line, which goes to the disk, and meeting/panel, which doesn't.
func find(name string) (plugins.Renderer, bool) {
	return plugins.Renderer{Memory: name == "meeting/panel"}, name == "chart/line" || name == "meeting/panel"
}

func keep(t *testing.T, s *Store, dir string) (stop func()) {
	t.Helper()
	return s.KeepHistory(dir, find, 2*time.Millisecond, func(err error) {
		if err != nil {
			t.Error(err)
		}
	})
}

func jsonl(t *testing.T, dir string) []string {
	t.Helper()
	all, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestAHistorySurvivesARestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s, now := stopped()
	stop := keep(t, s, dir)
	post(t, s, "", item("cpu", "chart/line", "[1,2]"))
	time.Sleep(20 * time.Millisecond)
	post(t, s, "", item("cpu", "chart/line", "3"))
	post(t, s, "lab", item("cpu", "chart/line", `"ü\n"`))
	post(t, s, "", item("talk", "meeting/panel", "1"))
	post(t, s, "", item("odd", "gone/away", "1"))
	stop()
	if n := len(jsonl(t, dir)); n != 2 {
		t.Errorf("%d files", n)
	}
	path := filepath.Join(t.TempDir(), "topics.json")
	s.Save(path)
	again := func() (*Store, func()) {
		s, err := Load(path, func() time.Time { return *now })
		if err != nil {
			t.Fatal(err)
		}
		return s, keep(t, s, dir)
	}
	s, stop = again()
	has(t, s, "", "cpu", "1 2 3")
	has(t, s, "lab", "cpu", `"ü\n"`)
	has(t, s, "", "talk", "")
	post(t, s, "", item("cpu", "chart/line", "4"))
	s.RemoveTopic("lab")
	stop()
	if n := len(jsonl(t, dir)); n != 1 {
		t.Errorf("%d files after one was removed", n)
	}
	s, stop = again()
	has(t, s, "", "cpu", "1 2 3 4")
	stop()

	s, _ = Load(path, func() time.Time { return *now }) // the plugin isn't loaded this time
	s.KeepHistory(dir, func(string) (plugins.Renderer, bool) { return plugins.Renderer{}, false }, time.Millisecond, func(error) {})()
	s, stop = again()
	has(t, s, "", "cpu", "1 2 3 4")
	stop()
}

func TestBrokenHistories(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s, now := stopped()
	stop := keep(t, s, dir)
	post(t, s, "", item("cpu", "chart/line", "[1,2]"))
	stop()
	path := filepath.Join(t.TempDir(), "topics.json")
	s.Save(path)
	file := jsonl(t, dir)[0]
	good, _ := os.ReadFile(file)
	os.WriteFile(file, append(good, `{"v":`...), 0o600)
	s, _ = Load(path, func() time.Time { return *now })
	stop = keep(t, s, dir)
	has(t, s, "", "cpu", "1 2")
	post(t, s, "", item("cpu", "chart/line", "3"))
	stop()
	s, _ = Load(path, func() time.Time { return *now })
	stop = keep(t, s, dir)
	has(t, s, "", "cpu", "1 2 3")
	stop()

	os.WriteFile(file, []byte("what\nis this\n"), 0o600)
	s, _ = Load(path, func() time.Time { return *now })
	var said error
	stop = s.KeepHistory(dir, find, time.Millisecond, func(err error) { said = errors.Join(said, err) })
	has(t, s, "", "cpu", "")
	stop()
	if _, err := os.Stat(file + ".broken"); err != nil || said == nil {
		t.Error("it wasn't put aside:", err, said)
	}
}

func TestAFileStaysSmall(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s, _ := stopped()
	stop := s.KeepHistory(dir, find, 0, func(err error) {
		if err != nil {
			t.Error(err)
		}
	})
	for i := range 5000 {
		post(t, s, "", item("cpu", "chart/line", fmt.Sprint(i)))
		if i%500 == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	stop()
	data, _ := os.ReadFile(jsonl(t, dir)[0])
	if n := strings.Count(string(data), "\n"); n > 2*maxEntries+1 || !strings.HasSuffix(string(data), "\n4999\n") {
		t.Errorf("%d lines", n)
	}
}

func TestAnEntryAboveTheLimitStaysUntilTheNext(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s, _ := stopped()
	stop := keep(t, s, dir)
	post(t, s, "", item("cpu", "chart/line", "1"))
	post(t, s, "", item("cpu", "chart/line", `"`+strings.Repeat("x", maxHistory+1)+`"`))
	if all, _ := s.History("", "cpu", 0); len(all) != 1 {
		t.Errorf("%d entries", len(all))
	}
	post(t, s, "", item("cpu", "chart/line", "2"))
	has(t, s, "", "cpu", "2")
	stop()
}
