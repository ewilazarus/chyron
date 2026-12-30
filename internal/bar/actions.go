package bar

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/ewilazarus/chyron/internal/topics"
)

// buttons are the names of the actions, if they do more than a click does, and the actions themselves.
func buttons(actions []topics.Action, link, run string) (names, does string) {
	if len(actions) == 0 || len(actions) == 1 && actions[0].URL == link && actions[0].Run == run {
		return "", ""
	}
	list := []string{}
	for _, a := range actions {
		list = append(list, a.Name)
	}
	all, _ := json.Marshal(actions)
	return strings.Join(list, "\n"), string(all)
}

func (r Row) with(actions []topics.Action, link, run string) Row {
	r.Buttons, r.does = buttons(actions, link, run)
	return r
}

// item is enough of it for the store to know it.
func (r Row) item() topics.Item { return topics.Item{ID: r.Item, Text: r.Text, URL: r.URL} }

// ClickAction is a click on the nth button of a topic, or of a row of the open list. It does what was shown.
func (b *Bar) ClickAction(clicked Row, n int, inList bool) {
	rows := b.rows
	if !inList {
		rows = nil
		for _, c := range b.cells {
			rows = append(rows, Row{ID: c.ID, Text: c.Text, URL: c.URL, Topic: true, Buttons: c.Buttons, does: c.does})
		}
	}
	i := slices.IndexFunc(rows, func(r Row) bool {
		return r.ID == clicked.ID && r.Index == clicked.Index && r.Text == clicked.Text && r.Buttons == clicked.Buttons
	})
	var actions []topics.Action
	if i >= 0 && json.Unmarshal([]byte(rows[i].does), &actions) == nil && n >= 0 && n < len(actions) {
		b.Do(rows[i], actions[n])
	}
}

// Do is also for the menu, where the list may have closed meanwhile.
func (b *Bar) Do(r Row, a topics.Action) {
	b.NoCard()
	b.closeList()
	b.openLink(a.URL)
	if a.Run != "" {
		b.run(r.ID, r.Text, a.Run)
	}
	if !r.Topic {
		b.store.SeenRow(r.ID, r.item())
		b.markRows(r.ID)
	} else if v, ok := find(b.store.Views(), r.ID); ok && b.asDrawn(v) {
		b.store.Seen(r.ID)
	}
}
