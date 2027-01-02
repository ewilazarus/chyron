package ui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
	"github.com/ewilazarus/chyron/internal/settings"
)

//go:embed page/frame.js
var frameScript string

// What a page of a plugin looks like if it says nothing about it: as a card.
const frameStyle = `*{box-sizing:border-box}html{height:100%;overflow:hidden;background:transparent;color:var(--text);cursor:default;` +
	`-webkit-font-smoothing:antialiased;font:500 var(--size,13.5px)/1.35 -apple-system,"Segoe UI Variable","Segoe UI",sans-serif}`

// pluginPage serves the page of a renderer, for the frame in a card.
func (a *app) pluginPage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("plugin") + "/" + r.PathValue("renderer")
	found, ok := a.Plugins.Find(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	page, err := found.Page()
	if err != nil {
		log.Println("renderer", name+":", err)
		http.Error(w, "the page can't be read", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", framePolicy)
	fmt.Fprintf(w, "<!doctype html><meta charset=\"utf-8\"><style>%s</style><script>%s</script>\n%s", frameStyle, frameScript, page)
}

// history is read each time something is posted or set. The number of the last entry is in a header, because WebKit keeps some
// memory for each new address.
func (a *app) history(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.Atoi(r.Header.Get("X-After"))
	entries, last := a.Store.History(r.FormValue("topic"), r.FormValue("item"), after)
	if entries == nil {
		entries = []json.RawMessage{}
	}
	json.NewEncoder(w).Encode(struct {
		Entries  []json.RawMessage `json:"entries"`
		Last     int               `json:"last"`
		Settings map[string]any    `json:"settings"`
	}{entries, last, a.valuesOf(r.FormValue("renderer"), r.FormValue("topic"), r.FormValue("item"))})
}

func (a *app) renderer(name string) (bar.Renderer, bool) {
	r, ok := a.Plugins.Find(name)
	return bar.Renderer{Width: r.Width, Height: r.Height, Pin: r.Pin}, ok
}

// startFor is how long the page of a plugin has until the default card shows instead.
const startFor = time.Second

// cardWindow is a window for a card. There is always a spare one, because the one that is pinned keeps its window, or its
// page would start again. They are all equal, and none is ever closed.
type cardWindow struct {
	*application.WebviewWindow
	name string
	hand atomic.Int32 // see cursor

	// only used on the goroutine of loop
	ready bool     // its page is there
	card  bar.Card // what it shows, if it has a serial
	at    slider
	mark  bar.Mark
	rect  bar.Rect    // while it is pinned; empty if it is hidden
	end   *time.Timer // hides it once it has faded
	start *time.Timer // gives up on the page of a plugin
}

func (w *windows) newCard(make func(name, page string) *application.WebviewWindow) *cardWindow {
	w.cardsMu.Lock()
	name := fmt.Sprint("card", len(w.cards)+1)
	c := &cardWindow{name: name}
	w.cards = append(w.cards, c)
	w.cardsMu.Unlock()
	made := make(name, "/card.html?"+name)
	w.cardsMu.Lock()
	defer w.cardsMu.Unlock()
	c.WebviewWindow = made
	return c
}

// allCards is safe on any goroutine. A window that is still being made isn't in it.
func (w *windows) allCards() []*cardWindow {
	w.cardsMu.Lock()
	defer w.cardsMu.Unlock()
	return slices.DeleteFunc(slices.Clone(w.cards), func(c *cardWindow) bool { return c.WebviewWindow == nil })
}

func (w *windows) cardNamed(name string) *cardWindow {
	w.cardsMu.Lock()
	defer w.cardsMu.Unlock()
	for _, c := range w.cards {
		if c.name == name {
			return c
		}
	}
	return nil
}

func (w *windows) cardWith(serial int) *cardWindow {
	if c := w.pinned[serial]; c != nil {
		return c
	}
	if w.card.card.Serial == serial {
		return w.card
	}
	return nil
}

func (c *cardWindow) stop() {
	for _, t := range []*time.Timer{c.end, c.start} {
		if t != nil {
			t.Stop()
		}
	}
}

func (w *windows) DrawCard(card bar.Card) {
	c := w.card
	if c.start != nil {
		c.start.Stop()
	}
	w.cardSame, c.card = false, card
	call(c.WebviewWindow, "render", card)
	if c.ready {
		w.await(c)
	}
}

// await gives the page of a plugin some time to start.
func (w *windows) await(c *cardWindow) {
	if card := c.card; card.Renderer != "" {
		c.start = time.AfterFunc(startFor, func() { w.failed(card) })
	}
}

// started is told by the page of a card, which was told by the one in its frame.
func (w *windows) started(serial int) {
	if c := w.cardWith(serial); c != nil && c.start != nil {
		c.start.Stop()
	}
}

func (w *windows) ChangeCard(card bar.Card) {
	if c := w.cardWith(card.Serial); c != nil {
		c.card = card
		call(c.WebviewWindow, "change", card)
	}
}

func (w *windows) PlaceCard(r bar.Rect, arrow bar.Arrow) {
	c := w.card
	if c.end != nil {
		c.end.Stop()
	}
	c.at.move(r, w.cardUp && w.cardSame && !calm(), func(r bar.Rect) { setFrame(c.WebviewWindow, r) })
	if !w.cardUp {
		c.Show()
		raise(c.WebviewWindow)
	}
	w.cardUp, w.cardSame = true, true
	call(c.WebviewWindow, "appear", arrow.Side, arrow.At)
}

func (w *windows) HideCard() {
	w.cardUp = false
	w.card.fade()
}

func (c *cardWindow) fade() {
	c.stop()
	c.card = bar.Card{}
	c.hand.Store(0)
	call(c.WebviewWindow, "leave")
	c.end = time.AfterFunc(140*time.Millisecond, func() { c.Hide() })
}

func (w *windows) PinCard(serial int, r bar.Rect, m bar.Mark) {
	c := w.pinned[serial]
	isNew := c == nil
	if isNew {
		c = w.card
		w.pinned[serial] = c
		w.card, w.cardUp, w.cardSame = w.spare[0], false, false
		if w.spare = w.spare[1:]; len(w.spare) == 0 {
			w.spare = append(w.spare, w.another())
		}
		call(c.WebviewWindow, "setPinned", true) // it may be one of the last run, which nobody clicked
	}
	was := c.rect
	c.rect = r
	if r.W == 0 {
		c.at.stop()
		c.hand.Store(0)
		c.Hide()
		return
	}
	if isNew || m != c.mark {
		if joined := m.Left || m.Right; joined != (c.mark.Left || c.mark.Right) {
			roundCorners(c.WebviewWindow, !joined)
		}
		c.mark = m
		call(c.WebviewWindow, "stay", m)
	}
	slide := was.W == r.W && was.H == r.H && was.Y == r.Y && !calm()
	c.at.move(r, slide, func(r bar.Rect) { setFrame(c.WebviewWindow, r) })
	if was.W == 0 && !isNew {
		c.Show()
		raise(c.WebviewWindow)
	}
}

func (w *windows) ClosePinned(serial int) {
	if c := w.pinned[serial]; c != nil {
		delete(w.pinned, serial)
		c.rect = bar.Rect{}
		if c.mark.Left || c.mark.Right {
			roundCorners(c.WebviewWindow, true)
		}
		c.mark = bar.Mark{}
		c.fade()
		w.spare = append(w.spare, c)
	}
}

func (w *windows) PointCard(x, y int) { call(w.card.WebviewWindow, "point", x, y); w.keepHand(x) }
func (w *windows) PointPinned(serial, x, y int) {
	if c := w.pinned[serial]; c != nil {
		call(c.WebviewWindow, "point", x, y)
		w.keepHand(x)
	}
}

func (w *windows) LightPinned(serial int, on bool) {
	if c := w.pinned[serial]; c != nil {
		call(c.WebviewWindow, "light", on)
	}
}

func (w *windows) DimPinned(on bool) {
	for _, c := range w.pinned {
		call(c.WebviewWindow, "dim", on)
	}
}

// more says that there may be something new to read for what is open.
func (w *windows) more() {
	for _, c := range append(slices.Collect(maps.Values(w.pinned)), w.card) {
		if c.card.Renderer != "" {
			call(c.WebviewWindow, "more")
		}
	}
}

// anotherCard makes a window while the app runs. Its page says when it is ready, and is dressed then. On Windows a new web
// view takes the keyboard, so it is given back for a while.
func (a *app) anotherCard() *cardWindow {
	before := front()
	c := a.win.newCard(a.window)
	a.keepOpen(c.WebviewWindow)
	go func() {
		for range 100 {
			time.Sleep(20 * time.Millisecond)
			a.win.giveBack(before)
		}
	}()
	return c
}

// cardReady is for a page that came up while the app runs: of a new window, or again after the system threw it away.
func (a *app) cardReady(c *cardWindow) {
	transparent(c.WebviewWindow)
	a.lookCard(c, a.live.Get())
	if c.card.Serial > 0 {
		call(c.WebviewWindow, "render", c.card)
		if a.win.pinned[c.card.Serial] == c {
			call(c.WebviewWindow, "stay", c.mark)
			call(c.WebviewWindow, "setPinned", true)
		}
		if !c.ready {
			a.win.await(c)
		}
	}
	c.ready = true
}

func (a *app) lookCard(c *cardWindow, s settings.Settings) {
	_, radius := radii(s.Height - bar.Gap)
	call(c.WebviewWindow, "look", style(s, radius))
	if rolls { // the page rounds it, and its arrow is outside
		radius = 0
	}
	prepare(c.WebviewWindow, s.OverFullScreen, radius)
	if c.mark.Left || c.mark.Right {
		roundCorners(c.WebviewWindow, false)
	}
}

// style is what the pages need for their look.
func style(s settings.Settings, radius int) any {
	l := lookOf(s)
	return map[string]any{"size": l.TextSize, "row": bar.RowHeight(l), "dot": bar.DotRect(bar.Rect{}, l).W, "radius": radius, "theme": s.Theme, "colors": s.Colors, "rolls": rolls}
}
