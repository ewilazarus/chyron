package command

import (
	"bytes"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestItemsAndTopics(t *testing.T) {
	s, port := start(t)
	for _, args := range [][]string{
		{"topic", "prs/me", "--text", "PRs", "--icon", "f09b"},
		{"set", "a/1", "--topic", "prs/me", "--text", "#1 Fix a|b", "--url", "https://x.test/1", "--level", "urgent", "--icon", "f00d",
			"--detail", "one\ntwo", "--ttl", "50", "--stale-after", "30", "--action", "Agent", "--run", "a | b", "--action", "PR", "--url", "https://x.test/pr"},
		{"set", "2", "--run", "ps | grep x", "--text", "Restart", "--quiet", "--topic", "prs/me"},
		{"set", "3", "--topic", "prs/me", "--text", "soon gone"},
		{"rm", "3", "--topic", "prs/me"},
		{"set", "2", "--text", "On the bar", "--detail", "more"},
		{"topic", "empty", "--text", "Nothing yet"},
	} {
		if err := Run(args, port, &bytes.Buffer{}); err != nil {
			t.Fatal(args, err)
		}
	}
	want := []topics.Item{
		{ID: "a/1", Text: "#1 Fix a|b", URL: "https://x.test/1", Level: "urgent", Icon: "f00d", Detail: "one\ntwo", TTL: 50, StaleAfter: 30,
			Actions: []topics.Action{{Name: "Agent", Run: "a | b"}, {Name: "PR", URL: "https://x.test/pr"}}},
		{ID: "2", Text: "Restart", Run: "ps | grep x", Quiet: true}}
	if got := s.Views()[0]; got.Text != "PRs" || got.Icon != "f09b" || !reflect.DeepEqual(got.Items, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := s.Views()[1]; got.ID != "2" || got.Detail != "more" || got.Items != nil {
		t.Errorf("item: %+v", got)
	}
	var out bytes.Buffer
	if err := Run([]string{"list"}, port, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "* 2\tOn the bar\n* prs/me\tPRs\n    * a/1\t#1 Fix a|b\n      2\tRestart\n"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	for _, args := range [][]string{{"rm", "2"}, {"rm", "--topic", "prs/me"}} {
		if err := Run(args, port, &out); err != nil {
			t.Error(args, err)
		}
		if err := Run(args, port, &out); err == nil {
			t.Error(args, "removing nothing gave no error")
		}
	}
	if len(s.Views()) != 0 {
		t.Errorf("left: %+v", s.Views())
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
		"nothing to rm":   {[]string{"rm"}, port, "usage"},
		"topic only":      {[]string{"topic", "a", "--text", "x", "--level", "warn"}, port, "level"},
		"no such topic":   {[]string{"rm", "a", "--topic", "b"}, port, "no such topic: b"},
		"empty action":    {[]string{"set", "a", "--text", "x", "--action", "PR"}, port, `action "PR"`},
		"both":            {[]string{"set", "a", "--text", "x", "--action", "b", "--url", "https://x.test", "--run", "c"}, port, `action "b"`},
	} {
		if err := Run(c.args, c.port, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRendererAndData(t *testing.T) {
	s, port := start(t)
	if err := Run([]string{"set", "cpu", "--text", "CPU", "--renderer", "chart/line", "--data", `{"v": 1}`}, port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.History("", "cpu", 0); len(all) != 1 || string(all[0]) != `{"v":1}` || s.Views()[0].Renderer != "chart/line" {
		t.Errorf("%s %+v", all, s.Views())
	}
	file := filepath.Join(t.TempDir(), "reading.json")
	os.WriteFile(file, []byte("\ufeff{\"v\": 2}\n"), 0o600) // as PowerShell writes it
	if err := Run([]string{"set", "cpu", "--text", "CPU", "--renderer", "chart/line", "--data", "@" + file}, port, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.History("", "cpu", 0); len(got) != 2 || string(got[1]) != `{"v":2}` {
		t.Errorf("from a file: %s", got)
	}
	if err := Run([]string{"set", "cpu", "--text", "CPU", "--renderer", "chart/line", "--data", "@gone.json"}, port, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "gone.json") {
		t.Error(err)
	}
	if err := Run([]string{"set", "cpu", "--text", "CPU", "--renderer", "chart/line", "--data", "{"}, port, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "data must be JSON") {
		t.Error(err)
	}
}
