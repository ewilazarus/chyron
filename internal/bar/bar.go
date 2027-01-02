// Package bar decides what the bar shows and does. It draws nothing itself, so it can be tested without a screen.
package bar

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

// More is the id of the "+N" at the end of the bar.
const More = "+"

// Gap is the space between the bar and an open list. The height counts it too, so the bar itself is that much thinner.
const Gap = 4

const (
	maxRows   = 10
	maxPieces = 12 // of the line under a list; more would be specks
	drawEvery = 200 * time.Millisecond
	grace     = 500 * time.Millisecond // how long the pointer may be away before a list closes
	hold      = time.Second            // the bar holds still until the pointer on it has rested this long
	settle    = 2 * time.Second        // after this, the pointer is at rest, and is read less often
	near      = 150                    // pixels from the bar at which the pointer is read often
	rowsPad   = 5                      // around the rows of a list, as in list.html
	slideTime = 450 * time.Millisecond // how long things take to move on the bar, and a little more
	leaves    = 40                     // pixels after which a pointer isn't where it was
)

type Rect struct{ X, Y, W, H int }

type Look struct {
	Top      bool
	Right    bool // the icon is at the right end
	Folded   bool // only the dot is there
	Height   int
	Margin   int // between the bar or the dot and the edges of the screen
	TextSize float64
	Arrows   bool // cards can have one, which takes transparent windows

	Places map[string]PluginPlace // by plugin

	Stay       bool          // also when there is nothing to show
	HideUrgent bool          // not beside the dot, unless the pointer is there
	Never      bool          // nothing glows, and the dot sends out no ripples
	Once       bool          // what is new glows only when it arrives
	Every      time.Duration // or else again after this, until it was seen; zero is 30 seconds
}

// Cell is a topic on the bar. Arrived is true once, when it becomes new, and Grew when a list that was here gets a new row:
// then it glows, unless the user wants no glow.
type Cell struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Icon    string `json:"icon"`
	Level   string `json:"level"`
	URL     string `json:"url"`
	List    bool   `json:"list"`
	New     bool   `json:"new"`
	Stale   bool   `json:"stale"`
	Arrived bool   `json:"arrived"`
	Grew    bool   `json:"grew"`
	Quiet   bool   `json:"-"` // true once, when the user made it new
	Running bool   `json:"running"`
	Undo    bool   `json:"undo"`   // it was dismissed, and a click brings it back
	At      string `json:"at"`     // tv or gear, if it has its place there
	Beside  bool   `json:"beside"` // it stays beside the dot
	Plugin  bool   `json:"plugin"` // a plugin draws its card
	Rows    string `json:"rows"`   // the line under a list: a piece for each row: "0", or if it is new, the first letter of its level
}

type Frame struct {
	Serial int    `json:"serial"`
	Topics []Cell `json:"topics"`
	Swept  bool   `json:"swept"` // what is gone leaves one after the other, towards the TV
}

// Row is a line of an open list: an item of a topic, or a whole topic in the list behind "+N".
type Row struct {
	ID      string `json:"id"`
	Item    string `json:"item"` // the id of an item, if it has one
	Text    string `json:"text"`
	URL     string `json:"url"`
	Icon    string `json:"icon"`
	Level   string `json:"level"`
	New     bool   `json:"new"`
	Stale   bool   `json:"stale"`
	Topic   bool   `json:"topic"`
	List    bool   `json:"list"`
	Undo    bool   `json:"undo"` // it was dismissed, and a click brings it back
	Rows    string `json:"rows"` // of a topic, as in Cell
	Index   int    `json:"index"`
	Plugin  bool   `json:"plugin"` // as in Cell
	buttons string // the names of its actions, one on each line
	does    string // the actions
	run     string // stays here, as they do: the page says which row was clicked, never what to run
	detail  string
	since   int64 // in milliseconds

	renderer string
}

// Layout answers the page's measurements: which topics to show, by index, and how many are behind "+N".
type Layout struct {
	Shown       []int  `json:"shown"`
	Hidden      int    `json:"hidden"`
	HiddenNew   bool   `json:"hidden_new"`
	HiddenLevel string `json:"hidden_level"` // the worst of what is new there
}

// Windows is what the bar needs from the screen. A pointer position of -1, -1 means it left.
type Windows interface {
	// ShowBar opens the bar from the dot, if that is what was there.
	ShowBar(r Rect, strip int)
	// ShowDot folds the bar, if that is what was there. full is where it will open again.
	ShowDot(r, full Rect)
	HideBar() // or the dot
	// DrawTip prepares the label beside the dot. TipSize answers with where to put it.
	DrawTip(Tip)
	PlaceTip(r, room Rect) // room is as wide as the bar
	HideTip(slowly bool)
	DrawBar(Frame)               // what arrived glows
	Glow()                       // so does everything that is new
	Ripple(level string, r Rect) // from the dot, which is in the middle of r
	// ShowList opens a list, or brings the open one up to date: then it must not jump.
	ShowList(r Rect, rows []Row, opened bool)
	HideList()
	// ShowSub does the same for the list beside it, of a topic behind "+N".
	ShowSub(r Rect, rows []Row, opened bool)
	HideSub()
	// DrawCard prepares what there is to say about a topic or a row. CardSize answers with where to put it.
	DrawCard(Card)
	PlaceCard(Rect, Arrow)
	HideCard()
	// ChangeCard tells the page of a renderer, in the card or in a pinned one, that its item was posted again.
	ChangeCard(Card)
	// PinCard makes the card with this serial one that stays, or moves one that is. The next DrawCard is for another one.
	// Without a place it is hidden, until it gets one.
	PinCard(serial int, r Rect, m Mark)
	LightPinned(serial int, on bool) // the pointer is on it or its item
	DimPinned(on bool)               // all of them: another card is in front
	ClosePinned(serial int)
	PointPinned(serial, x, y int)
	// MarkCard says which item has the card: it looks as if the pointer were still there. No page is none.
	MarkCard(page string, s Spot)
	MarkOpen(id string)
	// MarkRows changes the line under a list, without waiting for the next DrawBar. No topic moves.
	MarkRows(id, rows string, isNew bool)
	PointBar(x, y int) // or the dot
	PointTip(x, y int)
	PointList(x, y int)
	PointSub(x, y int)
	PointCard(x, y int) // with its arrow
	// Undo makes the TV an "Undo" for this long, and its circle stands still while held. Less than zero ends it.
	Undo(left time.Duration, held bool)
	OpenLink(link string)
	// Run starts a shell command and reports back through Finished.
	Run(id, command string)
}

type Screen struct {
	Name  string
	Rect  Rect // without the taskbar, or a Dock and menu bar that are always there
	Whole Rect
	Main  bool
}

// Bar is not safe for concurrent use: call everything but Changed from one goroutine.
type Bar struct {
	store *topics.Store
	win   Windows

	renderers func(name string) (Renderer, bool)

	now func() time.Time

	look            Look
	screen          Rect
	hidden, covered bool

	changed chan struct{} // holds one value while a redraw is due
	force   bool
	soon    bool   // the user changed something, so the bar doesn't hold still
	unseen  string // what the user made new since the last redraw
	drawn   time.Time
	next    time.Time // when the topics change by themselves
	visible bool
	rect    Rect // of the bar or the dot
	at      Rect // of the bar, also while it is folded
	serial  int
	frame   int               // the serial of the last one
	running map[string]string // topics whose command is running, and what was clicked
	views   []topics.View     // as drawn, from the TV to the gear
	cells   []Cell
	behind  []string // ids behind "+N"

	open     string // the topic whose list is open, or More
	openAt   int
	listRect Rect
	rows     []Row

	sub     string // the topic behind "+N" whose list is open beside the first
	subY    int    // where its row is on the screen
	subRect Rect
	subRows []Row

	slid         bool // things have moved, and the pointer hasn't since
	slidX, slidY int  // where it was
	slidAt       time.Time

	spots          map[string]Spot // by page, what the pointer is on
	card           cardState
	pins           []*pinned
	waiting, saved []SavedPin // see savepins.go
	save           func([]SavedPin)
	grab           *grab    // while the user drags an edge
	first          int      // how far the first place is from the end of the bar with the TV
	sorted         []string // see sort.go
	saveOrder      func([]string)
	sorting        bool // the user drags an item
	dimmed         bool
	marked         Spot                        // the item that looks pointed at because of its pinned card
	places         map[string]map[string]Place // by page, where the topics are
	hovered        hoverState
	undos          []*undo
	swept          *swept
	sweeps         bool // the next frame is after "Dismiss all seen"

	x, y          int
	moved         time.Time
	inBar, inList bool
	inSub, inCard bool
	left          time.Time // when the pointer left an open list; zero if it didn't

	over    time.Time // when the pointer came to the dot
	wide    bool      // the strip shows all that is new
	pressed bool      // the dot is, or the bar is being dragged
	tip     *Tip      // the label there is
	dragged bool      // the dot is
	folded  bool      // the bar has just been folded, and the pointer may still be where the TV was clicked
	tipRect Rect
	inTip   bool
	shown   []string // the topics on the strip while the pointer is there
	tucked  []string // those that didn't fit on it

	lit     map[string][]string // the new rows of each list, when last drawn
	again   time.Time           // when what is new asks for attention again; zero if nothing is
	rippled time.Time
	ripple  string // the level of the last one
}

func New(s *topics.Store, w Windows, now func() time.Time) *Bar {
	b := &Bar{store: s, win: w, now: now, changed: make(chan struct{}, 1), running: map[string]string{}, places: map[string]map[string]Place{}, spots: map[string]Spot{}}
	b.Changed()
	return b
}

// Changed says that the topics may have changed. It can be called from any goroutine; Tick does the work.
func (b *Bar) Changed() {
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

// SetLook always draws everything again, also for a page that had to reload.
func (b *Bar) SetLook(l Look) {
	b.closeList()
	if l.TextSize != b.look.TextSize { // it has to be measured again
		b.hideTip(false)
	}
	if l.Never != b.look.Never || l.Once != b.look.Once || l.Every != b.look.Every {
		b.again = time.Time{}
	}
	b.look, b.force = l, true
}

func (b *Bar) SetScreen(r Rect) { b.force = b.force || r != b.screen; b.screen = r }
func (b *Bar) SetCovered(covered bool) {
	b.force = b.force || covered != b.covered
	b.covered = covered
}

// Toggle hides the bar if it can be seen. Otherwise it shows it, now or when there is something to show.
func (b *Bar) Toggle() { b.hidden, b.force = b.visible, true }

// Show brings a hidden bar back.
func (b *Bar) Show() { b.hidden, b.force = false, true }

// Tick does what is due and returns how long to wait before the next call.
func (b *Bar) Tick(pointer func() (x, y int)) time.Duration {
	now := b.now()
	if !b.next.IsZero() && !now.Before(b.next) {
		b.next = time.Time{} // the redraw finds the next one; until then there is nothing to wake up for
		b.Changed()
	}
	undos := b.countUndos(now)
	if b.force || b.soon || len(b.changed) > 0 && !b.held(now) && now.Sub(b.drawn) >= drawEvery {
		b.draw(now)
	}
	wait := undos
	if b.visible {
		b.point(pointer, now)
		wait = min(wait, b.pointerWait(now), b.pointPins(b.x, b.y, b.moved.Equal(now), now))
	}
	wait = min(wait, b.hover(now)) // first, because an open list decides the rest
	wait = min(wait, b.label(now), b.remind(now), b.showCard(now))
	if b.grab != nil {
		b.drag()
		wait = min(wait, 16*time.Millisecond)
	}
	if len(b.pins) > 0 || b.marked.ID != "" {
		b.placePins() // now it is known what is beside the dot
		b.lightPins()
	}
	b.savePins()
	if len(b.changed) > 0 {
		wait = min(wait, drawEvery)
	}
	if !b.next.IsZero() {
		wait = min(wait, b.next.Sub(now))
	}
	return max(wait, time.Millisecond)
}

// held is true while the pointer moves over the bar: a click must hit what the user saw.
func (b *Bar) held(now time.Time) bool {
	return b.sorting || (b.inBar && !b.look.Folded || b.inTip || b.inLists()) && now.Sub(b.moved) < hold
}

// Scrolled is as good as a moved pointer: somebody is reading.
func (b *Bar) Scrolled() { b.moved = b.now() }

func (b *Bar) draw(now time.Time) {
	select {
	case <-b.changed:
	default:
	}
	b.drawn = now
	b.views, b.next = b.store.State()
	b.look.order(b.views, b.sorted)
	b.views = b.withUndos(b.views)
	force, news := b.force, ""
	b.force, b.soon = false, false
	defer func() { b.unseen = "" }()

	if b.hidden || b.covered || len(b.views) == 0 && b.swept == nil && !b.look.Stay || b.screen.W == 0 {
		b.closeList()
		if b.visible {
			b.visible, b.inBar = false, false
			b.win.PointBar(-1, -1)
			b.win.HideBar()
		}
		b.renewPins()
		return
	}
	wasNew := map[string]bool{}
	for _, c := range b.cells {
		wasNew[c.ID] = c.New
	}
	cells := []Cell{}
	for _, v := range b.views {
		if b.undoOf(v.ID) != nil {
			cells = append(cells, Cell{ID: v.ID, Text: v.Text, Level: v.Level, Undo: true, At: b.look.at(v)})
			continue
		}
		_, running := b.running[v.ID]
		cells = append(cells, Cell{Running: running, ID: v.ID, Text: v.Text, Icon: v.Icon, Level: v.Level, URL: v.URL, List: v.Items != nil,
			New: v.New, Stale: v.Stale, Rows: pieces(v), At: b.look.at(v), Beside: b.look.placeOf(v).BesideDot, Plugin: b.fromPlugin(v.Renderer)})
	}
	grew := b.grew()
	if force || len(grew) > 0 || !slices.Equal(cells, b.cells) {
		b.cells = slices.Clone(cells)
		for i := range cells {
			cells[i].Quiet = cells[i].ID == b.unseen
			cells[i].Grew = !b.look.Never && slices.Contains(grew, cells[i].ID)
			cells[i].Arrived = !b.look.Never && cells[i].New && !wasNew[cells[i].ID] && !cells[i].Quiet
		}
		news = worst(cells, func(c Cell) bool { return c.Arrived || c.Grew })
		b.serial++
		b.frame = b.serial
		b.win.DrawBar(Frame{b.serial, cells, b.sweeps})
	}
	b.sweeps = false
	at := BarRect(b.screen, b.look)
	rect := at
	if b.look.Folded {
		rect = DotRect(b.screen, b.look)
	}
	if !b.visible || rect != b.rect || at != b.at {
		strip := b.strip().W
		b.folded = b.look.Folded && b.visible && b.rect == b.at
		b.visible, b.rect, b.at = true, rect, at
		b.closeList()
		b.inBar = false // the pointer is somewhere else on it now
		if b.look.Folded {
			b.hideTip(false)
			b.win.ShowDot(rect, at)
		} else {
			b.win.ShowBar(rect, strip)
			b.hideTip(false) // the bar has come up below the strip
		}
	}
	b.renewPins()
	if news != "" {
		b.again = now.Add(b.every())
		b.rippleFor(news, now)
	}
	if b.open != More {
		b.refresh(b.open)
	} else if b.sub != "" {
		b.refresh(b.sub)
	}
}

// pieces is the line under a list. With many rows, a piece stands for several, and shows the worst of those that are new.
func pieces(v topics.View) string {
	if v.Items == nil {
		return ""
	}
	n := min(len(v.Items), maxPieces)
	line := []byte(strings.Repeat("0", n))
	for _, i := range v.NewItems {
		level := byte('i')
		if l := v.Items[i].Level; l != "" {
			level = l[0]
		}
		const worse = "uwig0" // as in levels
		if p := &line[i*n/len(v.Items)]; strings.IndexByte(worse, level) < strings.IndexByte(worse, *p) {
			*p = level
		}
	}
	return string(line)
}

// markRows brings the line under a list up to date at once, though the bar may be holding still.
func (b *Bar) markRows(id string) {
	i := slices.IndexFunc(b.cells, func(c Cell) bool { return c.ID == id })
	v, ok := find(b.store.Views(), id)
	if i < 0 || !ok || v.Items == nil {
		return
	}
	if c, rows := &b.cells[i], pieces(v); c.Rows != rows || c.New != v.New {
		c.Rows, c.New = rows, v.New
		b.win.MarkRows(id, rows, v.New)
	}
	b.refresh(More) // which may have it too
}

// Fit answers the page, which measured the topics of a frame. It is false if there is a newer frame by now.
func (b *Bar) Fit(serial int, widths []int, more, space int) (Layout, bool) {
	if serial != b.frame || len(widths) != len(b.cells) || len(b.views) != len(b.cells) {
		return Layout{}, false
	}
	zones := []int{}
	for _, v := range b.views {
		zones = append(zones, b.look.zone(v))
	}
	shown, hidden := Fit(widths, zones, more, space)
	l := Layout{Shown: shown, Hidden: len(hidden)}
	b.behind = nil
	for _, i := range hidden {
		b.behind = append(b.behind, b.views[i].ID)
		l.HiddenNew = l.HiddenNew || b.views[i].New
	}
	l.HiddenLevel = worst(b.cells, func(c Cell) bool { return c.New && slices.Contains(b.behind, c.ID) })
	b.refresh(More)
	return l, true
}

// Fit says which topics fit side by side. The others go behind a "+N" of the given width: first what can't fit anyway, and
// then the newest. What is on the bar stays there, and when it goes, what has waited longest comes. Urgent ones go later,
// and last those with a place at an end.
func Fit(widths, zones []int, more, space int) (shown, hidden []int) {
	total := 0
	for _, w := range widths {
		total += w
	}
	out := make([]bool, len(widths))
	if total > space {
		space -= more
		for i, w := range widths {
			if w > space {
				out[i] = true
				total -= w
			}
		}
		for _, i := range hides(zones) {
			if !out[i] && total > space {
				out[i] = true
				total -= widths[i]
			}
		}
	}
	for i := range widths {
		if out[i] {
			hidden = append(hidden, i)
		} else {
			shown = append(shown, i)
		}
	}
	return shown, hidden
}

// Click is a click on a topic or "+N" at x on the bar. The page sends the link too, so what opens is what was
// shown, even if the topic has changed since.
func (b *Bar) Click(id, url string, x int) {
	if b.slides() {
		return
	}
	b.NoCard()
	if u := b.undoOf(id); u != nil {
		b.bringBack(u)
		return
	}
	if id == b.open && id != "" {
		if b.hovered.opened { // it has only just opened, and the click was meant to do that
			b.hovered.opened = false
			return
		}
		b.closeList()
		return
	}
	if id == More {
		b.showList(id, x)
		return
	}
	v, ok := find(b.store.Views(), id)
	if ok && v.Items != nil || !ok && len(b.rowsOf(id)) > 0 { // or it only has rows that can come back
		b.showList(id, x)
		b.markRows(id)
		return
	}
	b.closeList()
	b.openLink(url)
	if !ok || !b.asDrawn(v) {
		return
	}
	if v.Run != "" {
		b.run(id, v.Text, v.Run)
	}
	b.store.Seen(id)
	if v.Level == "urgent" && len(v.Actions) < 2 { // or the others would be gone too
		b.store.Dismiss(id)
		b.soon = true
	}
}

func (b *Bar) ClickRow(r Row) {
	if b.slides() {
		return
	}
	b.NoCard()
	rows := b.rows
	if b.sub == r.ID && !r.Topic {
		rows = b.subRows
	}
	if v, _ := find(b.store.Views(), r.ID); r.Topic && b.open == More && v.Items != nil && b.undoOf(r.ID) == nil {
		b.showSub(r.ID, b.listRect.Y+b.spots["list"].Y)
		b.markRows(r.ID)
	} else if r.Topic {
		b.Click(r.ID, r.URL, b.openAt)
	} else if r.Undo {
		for _, u := range b.undos {
			if u.row != nil && u.view.ID == r.ID && u.row.item().Same(r.item()) {
				b.bringBack(u)
				return
			}
		}
	} else if r.URL != "" {
		b.closeList()
		b.openLink(r.URL)
		b.store.SeenRow(r.ID, r.item())
		b.markRows(r.ID)
	} else if r.Index >= 0 && r.Index < len(rows) {
		row := rows[r.Index]
		if row.ID != r.ID || row.Item != r.Item || row.Text != r.Text {
			return
		}
		b.store.SeenRow(row.ID, row.item())
		b.markRows(row.ID)
		if row.run != "" {
			b.closeList()
			b.run(row.ID, row.Text, row.run)
		} else if row.New { // the list stays open, so the dot has to go now
			rows[r.Index].New = false
			if b.sub == r.ID {
				b.win.ShowSub(b.subRect, slices.Clone(rows), false)
			} else {
				b.win.ShowList(b.listRect, slices.Clone(rows), false)
			}
		}
	}
}

// MuteRow is DismissRow, but the row stays away until the given time; the zero time means until it is unmuted.
func (b *Bar) MuteRow(r Row, until time.Time) {
	b.store.MuteRow(r.ID, r.item(), until)
	b.rowGone(r)
}

// Mark makes a topic seen, or new again. It shows at once, though the pointer is still on the bar.
func (b *Bar) Mark(id string, isNew bool) {
	if isNew {
		b.unseen, b.again = id, b.now().Add(b.every()) // it doesn't glow before that
		b.store.Unseen(id)
	} else {
		b.store.Seen(id)
	}
	b.force = true
}

// MarkRow is Mark for one row of a list.
func (b *Bar) MarkRow(r Row, isNew bool) {
	it := r.item()
	if isNew {
		b.unseen, b.again = r.ID, b.now().Add(b.every())
		b.store.UnseenRow(r.ID, it)
	} else {
		b.store.SeenRow(r.ID, it)
	}
	b.force = true
	b.rowGone(r)
}

// rowGone is for after a choice from the menu of a row.
func (b *Bar) rowGone(r Row) {
	b.soon = true
	b.markRows(r.ID)
	if b.sub != "" && b.sub == r.ID {
		b.refresh(r.ID)
	} else if !b.visible || b.open != "" && b.open != r.ID {
		return
	} else {
		b.showList(r.ID, b.openAt) // it may have closed while the pointer was on the menu
	}
	if b.open != "" {
		b.left = b.now().Add(settle) // the list got shorter, so give the pointer time to come back to it
	}
}

// asDrawn is false if the topic changed after it was last drawn, so the user can't have seen it like this.
func (b *Bar) asDrawn(v topics.View) bool {
	old, ok := find(b.views, v.ID)
	return ok && reflect.DeepEqual(old.Topic, v.Topic)
}

func find(views []topics.View, id string) (topics.View, bool) {
	i := slices.IndexFunc(views, func(v topics.View) bool { return v.ID == id })
	if i < 0 {
		return topics.View{}, false
	}
	return views[i], true
}

func (b *Bar) openLink(link string) {
	if link != "" && topics.CheckLink(link) == nil {
		b.win.OpenLink(link)
	}
}

// showList opens a list, or brings the open one up to date.
func (b *Bar) showList(id string, x int) {
	rows := b.rowsOf(id)
	if len(rows) == 0 {
		b.closeList()
		return
	}
	if b.open == id && x == b.openAt && slices.Equal(rows, b.rows) {
		return
	}
	r := Rect{W: min(int(34*b.look.TextSize), b.at.W), Y: b.rect.Y + b.rect.H + Gap, H: b.listHeight(len(rows))}
	if id == More { // on a small screen, leave room for another one and a card
		r.W = min(r.W, max(int(20*b.look.TextSize), (b.at.W-int(26*b.look.TextSize))/2-2*Gap))
	}
	r.X = max(b.at.X, min(b.at.X+x, b.at.X+b.at.W-r.W))
	if !b.look.Top {
		r.Y = b.rect.Y - Gap - r.H
	}
	opened := b.open != id
	if opened {
		b.closeSub()
		b.hideCard() // it would be in the way
		b.win.MarkOpen(id)
	}
	old := b.rows
	b.open, b.openAt, b.rows, b.listRect, b.left = id, x, rows, r, time.Time{}
	b.win.ShowList(r, slices.Clone(rows), opened)
	if !opened {
		b.followSub(old)
		b.followCard()
	}
}

func (b *Bar) listHeight(rows int) int {
	return min(min(rows, maxRows)*RowHeight(b.look)+2*rowsPad, b.screen.H-b.look.Margin-b.rect.H-2*Gap)
}

func RowHeight(l Look) int { return int(l.TextSize*2.5 + 0.5) }

func (b *Bar) rowsOf(id string) []Row {
	views := b.store.Views()
	rows := []Row{}
	if id == More {
		behind := b.behind
		if b.look.Folded {
			behind = b.tucked
		}
		for _, id := range behind {
			if u := b.undoOf(id); u != nil {
				rows = append(rows, Row{ID: id, Text: u.view.Text, Topic: true, Undo: true})
				continue
			}
			if v, ok := find(views, id); ok {
				rows = append(rows, Row{ID: id, Text: v.Text, URL: v.URL, Icon: v.Icon, Stale: v.Stale, Level: v.Level, New: v.New,
					Topic: true, List: v.Items != nil, Rows: pieces(v), Plugin: b.fromPlugin(v.Renderer), renderer: v.Renderer})
				if v.Items == nil {
					rows[len(rows)-1] = rows[len(rows)-1].about(v.Detail, v.Since).with(v.Actions, v.URL, v.Run)
				}
			}
		}
		return rows
	}
	v, _ := find(views, id)
	for i := range v.Items {
		r := itemRow(v, i)
		r.Plugin = b.fromPlugin(r.renderer)
		rows = append(rows, r)
	}
	return b.withRowUndos(id, rows)
}

func (b *Bar) closeList() {
	if b.open == "" {
		return
	}
	b.closeSub()
	if b.card.on == "list" {
		b.hideCard()
	}
	b.card.gone = b.now() // the next item needs no more time than the next list would
	b.open, b.rows, b.listRect, b.inList, b.left = "", nil, Rect{}, false, time.Time{}
	b.hovered.opened = false
	b.win.HideList()
	b.win.MarkOpen("")
}

func (r Rect) has(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// point tells the windows where the pointer is: hovering doesn't reach a window without focus.
func (b *Bar) point(pointer func() (x, y int), now time.Time) {
	x, y := pointer()
	moved := x != b.x || y != b.y
	if moved {
		b.x, b.y, b.moved = x, y, now
	}
	b.stillThere()
	inBar, inList, inSub := b.rect.has(x, y), b.open != "" && b.listRect.has(x, y), b.sub != "" && b.subRect.has(x, y)
	inTip := !inBar && b.strip().has(x, y)
	inCard := b.card.window.has(x, y)
	if inTip && (moved || !b.inTip) {
		b.win.PointTip(x-b.tipRect.X, y-b.tipRect.Y)
	} else if !inTip && b.inTip {
		b.win.PointTip(-1, -1)
	}
	if inBar && (moved || !b.inBar) {
		b.win.PointBar(x-b.rect.X, y-b.rect.Y)
	} else if !inBar && b.inBar {
		b.win.PointBar(-1, -1)
	}
	if inList && (moved || !b.inList) {
		b.win.PointList(x-b.listRect.X, y-b.listRect.Y)
	} else if !inList && b.inList {
		b.win.PointList(-1, -1)
	}
	for _, p := range []struct {
		is, was bool
		r       Rect
		tell    func(x, y int)
	}{{inSub, b.inSub, b.subRect, b.win.PointSub}, {inCard, b.inCard, b.card.window, b.win.PointCard}} {
		if p.is && (moved || !p.was) {
			p.tell(x-p.r.X, y-p.r.Y)
		} else if !p.is && p.was {
			p.tell(-1, -1)
		}
	}
	if inBar && !b.inBar {
		b.over = now
	}
	b.folded = b.folded && (inBar || inTip)
	b.inBar, b.inTip, b.inList, b.inSub, b.inCard = inBar, inTip, inList, inSub, inCard
	switch {
	case b.open == "" || b.slid || inBar || inTip || b.inLists():
		b.left = time.Time{}
	case b.left.IsZero():
		b.left = now
	case now.Sub(b.left) >= grace:
		b.closeList()
	}
}

// pointerWait reads the pointer often only where it matters.
func (b *Bar) pointerWait(now time.Time) time.Duration {
	still := now.Sub(b.moved)
	r := b.rect
	if s := b.strip(); s.W > 0 {
		r = s
	}
	isNear := b.card.shown != nil || slices.ContainsFunc(b.pins, func(p *pinned) bool { return p.in }) || b.x >= r.X-near && b.x < r.X+r.W+near && b.y >= r.Y-near && b.y < r.Y+r.H+near
	switch {
	case (b.open != "" || isNear) && still < settle:
		return 33 * time.Millisecond
	case b.open != "" || isNear:
		return 100 * time.Millisecond
	case still < 30*time.Second:
		return 200 * time.Millisecond
	}
	return 500 * time.Millisecond
}

// Distinct numbers names that repeat, such as those of two equal screens.
func Distinct(names []string) []string {
	out, count := []string{}, map[string]int{}
	for _, n := range names {
		count[n]++
		if count[n] > 1 {
			n = fmt.Sprintf("%s (%d)", n, count[n])
		}
		out = append(out, n)
	}
	return out
}

// Pick finds the screen the user chose by name or part of it, or else the main one.
func Pick(screens []Screen, wanted string) (Screen, bool) {
	if len(screens) == 0 {
		return Screen{}, false
	}
	if wanted != "" {
		for _, s := range screens {
			if s.Name == wanted {
				return s, true
			}
		}
		for _, s := range screens {
			if strings.Contains(strings.ToLower(s.Name), strings.ToLower(wanted)) {
				return s, true
			}
		}
	}
	for _, s := range screens {
		if s.Main {
			return s, true
		}
	}
	return screens[0], true
}

// Tomorrow is when a mute until tomorrow ends: at six in the morning.
func Tomorrow(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d+1, 6, 0, 0, 0, now.Location())
}

// run starts a command, unless the topic's last one hasn't finished: a double click must not run it twice.
func (b *Bar) run(id, text, command string) {
	if _, busy := b.running[id]; busy {
		return
	}
	b.running[id], b.force = text, true
	b.win.Run(id, command)
}

// Finished says that the command of a topic ended. A failure goes on the bar, where the click was.
func (b *Bar) Finished(id string, err error) {
	text := b.running[id]
	delete(b.running, id)
	b.Changed()
	if err != nil {
		b.store.Put(topics.Topic{ID: "chyron/failed", Level: "warn", Text: fmt.Sprintf("Command of “%s” failed: %v", text, err)})
	}
}

// IsNew says whether a topic still has something nobody clicked on.
func (b *Bar) IsNew(id string) bool {
	v, _ := find(b.store.Views(), id)
	return v.New
}
