package command

import (
	"bytes"
	"net"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/api"
	"github.com/ewilazarus/chyron/internal/topics"
)

func start(t *testing.T) (*topics.Store, int) {
	s := topics.New(time.Now)
	srv := httptest.NewServer(api.Handler(s, func() string { return "" }, func() {}))
	t.Cleanup(srv.Close)
	return s, srv.Listener.Addr().(*net.TCPAddr).Port
}

func TestSet(t *testing.T) {
	s, port := start(t)
	err := Run([]string{"set", "prs/me", "--text", "2 PRs", "--icon", "f09b", "--level", "warn", "--ttl", "60", "--stale-after", "30",
		"--item", "#1 Fix a|b|https://x.test/1", "--item", "no link | here"}, port, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	got := s.Views()[0].Topic
	want := topics.Topic{ID: "prs/me", Text: "2 PRs", Icon: "f09b", Level: "warn", TTL: 60, StaleAfter: 30,
		Items: []topics.Item{{Text: "#1 Fix a|b", URL: "https://x.test/1"}, {Text: "no link | here"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestSetCommands(t *testing.T) {
	s, port := start(t)
	if err := Run([]string{"set", "a", "--text", "A", "--run", "echo hi | wc"}, port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"set", "b", "--text", "B", "--item", "Restart a|b|run: ps | grep x|wc"}, port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got := s.Views()[0].Run; got != "echo hi | wc" {
		t.Errorf("topic: %q", got)
	}
	if got, want := s.Views()[1].Items[0], (topics.Item{Text: "Restart a|b", Run: "ps | grep x|wc"}); !reflect.DeepEqual(got, want) {
		t.Errorf("row: %+v", got)
	}
}

func TestSetActions(t *testing.T) {
	s, port := start(t)
	actions := []string{"--action", "Agent|run: a | b", "--action", "PR|https://x.test/1"}
	if err := Run(append([]string{"set", "a", "--text", "A"}, actions...), port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := Run(append([]string{"set", "b", "--text", "B", "--item", "one", "--item", "two"}, actions...), port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	want := []topics.Action{{Name: "Agent", Run: "a | b"}, {Name: "PR", URL: "https://x.test/1"}}
	a, b := s.Views()[0], s.Views()[1]
	if !reflect.DeepEqual(a.Actions, want) || a.Run != "a | b" {
		t.Errorf("topic: %+v", a)
	}
	if b.Actions != nil || b.Items[0].Actions != nil || !reflect.DeepEqual(b.Items[1].Actions, want) {
		t.Errorf("list: %+v", b)
	}
}

func TestSetAPlainQuietTopic(t *testing.T) {
	s, port := start(t)
	if err := Run([]string{"set", "b", "--text", "50%", "--url", "https://x.test", "--quiet"}, port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if v := s.Views()[0]; v.Items != nil || v.New || v.URL != "https://x.test" {
		t.Errorf("got %+v", v)
	}
}

func TestRmAndList(t *testing.T) {
	s, port := start(t)
	s.Put(topics.Topic{ID: "a", Text: "one"})
	s.Put(topics.Topic{ID: "b", Text: "two", Items: []topics.Item{{Text: "row"}}})
	s.Seen("a")
	var out bytes.Buffer
	if err := Run([]string{"list"}, port, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "  a\tone\n* b\ttwo\n      row\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := Run([]string{"rm", "a"}, port, &out); err != nil || len(s.Views()) != 1 {
		t.Errorf("rm: %v, left %v", err, s.Views())
	}
	if err := Run([]string{"rm", "a"}, port, &out); err == nil {
		t.Error("removing nothing gave no error")
	}
}

func TestMistakes(t *testing.T) {
	_, port := start(t)
	closed := 1 // nothing listens on port 1
	for name, c := range map[string]struct {
		args []string
		port int
		says string
	}{
		"not running":     {[]string{"list"}, closed, "isn't running"},
		"refused by app":  {[]string{"set", "a", "--text", "x", "--level", "loud"}, port, "loud"},
		"no id":           {[]string{"set"}, port, "usage"},
		"flag for an id":  {[]string{"set", "--text", "x"}, port, "usage"},
		"left over":       {[]string{"set", "a", "--text", "x", "y"}, port, "y"},
		"unknown flag":    {[]string{"set", "a", "--colour", "x"}, port, "colour"},
		"unknown command": {[]string{"put"}, port, "usage"},
	} {
		if err := Run(c.args, c.port, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
