// Package command is chyron set, rm and list: the API for people who write shell scripts.
package command

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

const Usage = `usage:
  chyron                      show the bar
  chyron set ID --text TEXT   put a topic on the bar, or replace it
      --icon CODE             a Nerd Font character or its code, such as f09b
      --level LEVEL           info, good, warn or urgent
      --url LINK              opened by a click
      --run COMMAND           a shell command, run by a click instead of a link
      --item "TEXT|LINK"      a row of the topic's list; repeat it for more
      --item "TEXT|run:CMD"   a row that runs a command
      --action "NAME|LINK"    a button; repeat it for more. After an --item, it
                              belongs to that row
      --action "NAME|run:CMD" a button that runs a command
      --ttl SECONDS           when it disappears (default: a day; urgent stays)
      --stale-after SECONDS   when it is dimmed as out of date
      --quiet                 this change is not news
  chyron rm ID                take a topic off the bar
  chyron list                 show the topics; * marks the new ones
  chyron update               install the latest version, and restart the bar
  chyron version              show which version this is`

// Run does one command against the app on this computer.
func Run(args []string, port int, out io.Writer) error {
	c := client{fmt.Sprintf("http://127.0.0.1:%d/topics", port)}
	switch {
	case len(args) >= 2 && args[0] == "set" && !strings.HasPrefix(args[1], "-"):
		t, err := parse(args[1], args[2:])
		if err != nil {
			return err
		}
		body, err := json.Marshal(t)
		if err != nil {
			return err
		}
		_, err = c.do("PUT", "/"+url.PathEscape(t.ID), body)
		return err
	case len(args) == 2 && args[0] == "rm":
		_, err := c.do("DELETE", "/"+url.PathEscape(args[1]), nil)
		return err
	case len(args) == 1 && args[0] == "list":
		return c.list(out)
	}
	return errors.New(Usage)
}

func parse(id string, args []string) (topics.Topic, error) {
	t := topics.Topic{ID: id}
	f := flag.NewFlagSet("set", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&t.Text, "text", "", "")
	f.StringVar(&t.Icon, "icon", "", "")
	f.StringVar(&t.Level, "level", "", "")
	f.StringVar(&t.URL, "url", "", "")
	f.StringVar(&t.Run, "run", "", "")
	f.IntVar(&t.TTL, "ttl", 0, "")
	f.IntVar(&t.StaleAfter, "stale-after", 0, "")
	f.BoolVar(&t.Quiet, "quiet", false, "")
	f.Func("item", "", func(s string) error {
		it := topics.Item{Text: s}
		if text, run, ok := strings.Cut(s, "|run:"); ok { // a command may contain a | itself
			t.Items = append(t.Items, topics.Item{Text: text, Run: strings.TrimSpace(run)})
			return nil
		}
		// Only the part after the last | can be the link, and only if it is one: titles may contain a |.
		if i := strings.LastIndex(s, "|"); i >= 0 {
			if link, err := url.Parse(strings.TrimSpace(s[i+1:])); err == nil && link.Scheme != "" {
				it = topics.Item{Text: s[:i], URL: link.String()}
			}
		}
		t.Items = append(t.Items, it)
		return nil
	})
	f.Func("action", "", func(s string) error {
		name, do, ok := strings.Cut(s, "|")
		if !ok {
			return errors.New("an action needs a name and a link or command: NAME|LINK or NAME|run:CMD")
		}
		a := topics.Action{Name: name, URL: strings.TrimSpace(do)}
		if run, ok := strings.CutPrefix(a.URL, "run:"); ok {
			a.URL, a.Run = "", strings.TrimSpace(run)
		}
		if n := len(t.Items); n > 0 {
			t.Items[n-1].Actions = append(t.Items[n-1].Actions, a)
		} else {
			t.Actions = append(t.Actions, a)
		}
		return nil
	})
	if err := f.Parse(args); err != nil {
		return t, err
	}
	if f.NArg() > 0 {
		return t, fmt.Errorf("don't know what to do with %q; does a text need quotes?", f.Arg(0))
	}
	return t, nil
}

type client struct{ base string }

func (c client) do(method, path string, body []byte) ([]byte, error) {
	r, err := http.NewRequest(method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	w, err := (&http.Client{Timeout: 5 * time.Second}).Do(r)
	if err != nil {
		return nil, fmt.Errorf("chyron isn't running, or doesn't answer: %w", err)
	}
	defer w.Body.Close()
	answer, err := io.ReadAll(w.Body)
	if err == nil && w.StatusCode >= 300 {
		err = errors.New(strings.TrimSpace(string(answer)))
	}
	return answer, err
}

func (c client) list(out io.Writer) error {
	answer, err := c.do("GET", "", nil)
	if err != nil {
		return err
	}
	var views []topics.View
	if err := json.Unmarshal(answer, &views); err != nil {
		return err
	}
	for _, v := range views {
		mark := " "
		if v.New {
			mark = "*"
		}
		fmt.Fprintf(out, "%s %s\t%s\n", mark, v.ID, v.Text)
		for _, it := range v.Items {
			fmt.Fprintf(out, "      %s\n", it.Text)
		}
	}
	return nil
}
