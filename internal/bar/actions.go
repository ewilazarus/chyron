package bar

import (
	"encoding/json"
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
	r.buttons, r.does = buttons(actions, link, run)
	return r
}

// item is enough of it for the store to know it.
func (r Row) item() topics.Item { return topics.Item{ID: r.Item, Text: r.Text, URL: r.URL} }

// ClickAction is a click on the nth button of a card. It does what was shown.
func (b *Bar) ClickAction(serial, n int) {
	c := &b.card
	var actions []topics.Action
	if c.shown == nil || c.shown.Serial != serial || b.slides() || json.Unmarshal([]byte(c.of.does), &actions) != nil {
		return
	}
	if n >= 0 && n < len(actions) {
		b.Do(c.of, actions[n])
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
