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
	"os"
	"strings"
	"time"

	"github.com/ewilazarus/chyron/internal/api"
	"github.com/ewilazarus/chyron/internal/topics"
)

const Usage = `usage:
  chyron                      show the bar
  chyron set ITEM [options]   put an item on the bar or in a topic, or replace it
  chyron rm ITEM              take an item off
  chyron topic TOPIC --text TEXT [--icon CODE]
                              give a topic, which is a list of items, a text and icon
  chyron rm --topic TOPIC     remove a topic with its items
  chyron list                 show everything; * marks what is new
  chyron update               install the latest version, and restart the bar
  chyron version              show which version this is

options of set:
  --topic TOPIC           the list it is in, made if needed; also for rm
  --text TEXT             what it says; required
  --icon CODE             a Nerd Font character or its code, such as f09b
  --level LEVEL           info, good, warn or urgent
  --detail TEXT           more about it, shown when you point at it
  --url LINK              opened by a click
  --run COMMAND           a shell command, run by a click instead of a link
  --action NAME           a button, followed by its own --url or --run
  --ttl SECONDS           when it disappears (default: a day; urgent stays)
  --stale-after SECONDS   when it is dimmed as stale, if not posted again
  --quiet                 this change is not news
  --renderer NAME         what draws its card, such as chart/line, from a plugin
  --data JSON             for the renderer, added to what the item has already;
                          @FILE reads it from a file, which needs no quoting`

// Run does one command against the app on this computer.
func Run(args []string, port int, out io.Writer) error {
	c := client{fmt.Sprintf("http://127.0.0.1:%d", port)}
	if len(args) == 0 {
		return errors.New(Usage)
	}
	verb, name, rest := args[0], "", args[1:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		name, rest = rest[0], rest[1:]
	}
	var topic string
	f := flag.NewFlagSet(verb, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	parse := func() error {
		if err := f.Parse(rest); err != nil {
			return err
		}
		if f.NArg() > 0 {
			return fmt.Errorf("don't know what to do with %q; does a text need quotes?", f.Arg(0))
		}
		return nil
	}
	switch {
	case verb == "set" && name != "":
		var it topics.Item
		f.StringVar(&topic, "topic", "", "")
		itemFlags(f, &it)
		if err := parse(); err != nil {
			return err
		}
		return c.put(path(topic, name), it)
	case verb == "topic" && name != "":
		var t struct {
			Text string `json:"text"`
			Icon string `json:"icon,omitempty"`
		}
		f.StringVar(&t.Text, "text", "", "")
		f.StringVar(&t.Icon, "icon", "", "")
		if err := parse(); err != nil {
			return err
		}
		return c.put(path(name, ""), t)
	case verb == "rm":
		f.StringVar(&topic, "topic", "", "")
		if err := parse(); err != nil {
			return err
		}
		if name == "" && topic == "" {
			return errors.New(Usage)
		}
		_, err := c.do("DELETE", path(topic, name), nil)
		return err
	case len(args) == 1 && verb == "list":
		return c.list(out)
	}
	return errors.New(Usage)
}

// path is that of an item on the bar or in a topic, or of a topic if there is no item.
func path(topic, item string) string {
	p := ""
	if topic != "" {
		p = "/topics/" + url.PathEscape(topic)
	}
	if item != "" {
		p += "/items/" + url.PathEscape(item)
	}
	return p
}

func itemFlags(f *flag.FlagSet, it *topics.Item) {
	f.StringVar(&it.Text, "text", "", "")
	f.StringVar(&it.Icon, "icon", "", "")
	f.StringVar(&it.Level, "level", "", "")
	f.StringVar(&it.Detail, "detail", "", "")
	f.IntVar(&it.TTL, "ttl", 0, "")
	f.IntVar(&it.StaleAfter, "stale-after", 0, "")
	f.BoolVar(&it.Quiet, "quiet", false, "")
	f.StringVar(&it.Renderer, "renderer", "", "")
	f.Func("data", "", func(s string) error {
		data := []byte(s)
		if file, ok := strings.CutPrefix(s, "@"); ok {
			var err error
			if data, err = os.ReadFile(file); err != nil {
				return err
			}
			data = bytes.TrimPrefix(data, []byte("\ufeff")) // from PowerShell
		}
		if !json.Valid(data) {
			return errors.New("data must be JSON")
		}
		it.Data = data
		return nil
	})
	// After an --action, a link or command is that of the button.
	link, run := &it.URL, &it.Run
	f.Func("url", "", func(s string) error { *link = s; return nil })
	f.Func("run", "", func(s string) error { *run = s; return nil })
	f.Func("action", "", func(s string) error {
		it.Actions = append(it.Actions, topics.Action{Name: s})
		a := &it.Actions[len(it.Actions)-1]
		link, run = &a.URL, &a.Run
		return nil
	})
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

func (c client) put(path string, v any) error {
	body, err := json.Marshal(v)
	if err == nil {
		_, err = c.do("PUT", path, body)
	}
	return err
}

func (c client) get(path string, v any) error {
	answer, err := c.do("GET", path, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(answer, v)
}

func (c client) list(out io.Writer) error {
	var items []api.Item
	var lists []api.Topic
	if err := errors.Join(c.get("/items", &items), c.get("/topics", &lists)); err != nil {
		return err
	}
	line := func(indent string, isNew bool, id, text string) {
		mark := " "
		if isNew {
			mark = "*"
		}
		fmt.Fprintf(out, "%s%s %s\t%s\n", indent, mark, id, text)
	}
	for _, it := range items {
		line("", it.New, it.ID, it.Text)
	}
	for _, t := range lists {
		line("", t.New, t.ID, t.Text)
		for _, it := range t.Items {
			line("    ", it.New, it.ID, it.Text)
		}
	}
	return nil
}
