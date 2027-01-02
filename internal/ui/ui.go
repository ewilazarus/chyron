// Package ui is the windows, the right-click menu and the settings window.
package ui

import (
	"cmp"
	_ "embed"
	"log"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ewilazarus/chyron/internal/bar"
	disk "github.com/ewilazarus/chyron/internal/files" // files are those of the pages here
	"github.com/ewilazarus/chyron/internal/plugins"
	"github.com/ewilazarus/chyron/internal/settings"
	"github.com/ewilazarus/chyron/internal/topics"
)

// ShortcutTopic tells the user on the bar itself that the shortcut does not work.
const ShortcutTopic = "chyron/shortcut"

// Config is what the app gets from main.
type Config struct {
	Store        *topics.Store
	Plugins      *plugins.Set
	Installer    *plugins.Installer // for the same set
	Path         string             // of the settings file; the log is beside it
	PinsPath     string             // of the file with the pinned cards
	OrderPath    string             // of the file with the order that the user gave to items
	Version      string             // empty if this isn't a release
	Stored, Used settings.Settings
	Listen       func(port int, network bool) error
	Listening    func() bool
	Token        func() string // empty unless other machines may post
	ReplaceToken func() error
	Show         <-chan struct{} // the app was started again
	Stopped      func()          // called when the app is about to end
}

//go:embed icon.png
var icon []byte // for the title bar on Windows

type app struct {
	Config
	wails *application.App
	live  *settings.Live
	win   *windows
	bar   *bar.Bar // only used on the goroutine of loop

	before      uintptr     // the window that had the keyboard when the app started
	opening     atomic.Bool // the settings window is on its way
	do          chan func()
	wake        chan struct{}
	barReady    atomic.Bool // the pages can be drawn on
	listReady   atomic.Bool
	subReady    atomic.Bool
	dotReady    atomic.Bool
	tipReady    atomic.Bool
	cardsReady  atomic.Int32
	posted      atomic.Bool // something was, so the cards may have more to read
	rippleReady atomic.Bool
	dragging    atomic.Bool
	sorts       atomic.Bool // the pointer is on an item that can be dragged along the bar
	running     atomic.Bool
	updating    atomic.Bool
	settings    atomic.Pointer[application.WebviewWindow]
	goTo        atomic.Pointer[pluginItem] // what the settings should show next
}

// Run shows the bar until the user quits.
func Run(c Config) error {
	a := &app{Config: c, before: front(), do: make(chan func()), wake: make(chan struct{}, 1)}
	a.wails = application.New(application.Options{
		Name:       "Chyron",
		Icon:       icon,
		OnShutdown: c.Stopped,
		Assets:     application.AssetOptions{Handler: a.pages(), Middleware: guard, DisableLogging: true},
		Mac:        application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
	})
	a.live = settings.NewLive(c.Path, c.Stored, c.Used, settings.System{
		Listen: c.Listen, Shortcut: a.shortcut, Login: a.login, Show: func(s settings.Settings) { a.run(func() { a.show(s) }) },
	})
	window := func(name string) *application.WebviewWindow { return a.window(name, "/"+name+".html") }
	a.win = &windows{bar: window("bar"), dot: window("dot"), tip: window("tip"), pinned: map[int]*cardWindow{}, another: a.anotherCard}
	a.win.card = a.win.newCard(a.window)
	a.win.spare = []*cardWindow{a.win.newCard(a.window)}
	a.win.failed = func(c bar.Card) {
		log.Printf("renderer %s: the page didn't call chyron.start within %v", c.Renderer, startFor)
		a.run(func() { a.bar.Failed(c.Serial) })
	}
	a.win.list.WebviewWindow = window("list")
	a.win.sub.WebviewWindow = a.window("sub", "/list.html?sub")
	if rolls {
		a.win.ripple = window("ripple")
	} else {
		a.rippleReady.Store(true)
	}
	a.win.run = func(id, command string) {
		go func() {
			err := runShell(id, command)
			a.run(func() { a.bar.Finished(id, err) })
		}()
	}
	a.bar = bar.New(c.Store, a.win, time.Now)
	a.bar.SetRenderers(a.renderer)
	var pins []bar.SavedPin
	if err := disk.ReadJSON(c.PinsPath, &pins); err != nil {
		log.Println("starting without the pinned cards:", err)
	}
	a.bar.KeepPins(pins, func(pins []bar.SavedPin) {
		if err := disk.WriteJSON(c.PinsPath, pins); err != nil {
			log.Println("save pinned cards:", err)
		}
	})
	var order []string
	if err := disk.ReadJSON(c.OrderPath, &order); err != nil {
		log.Println("starting without the order of the items:", err)
	}
	a.bar.KeepOrder(order, func(ids []string) {
		if err := disk.WriteJSON(c.OrderPath, ids); err != nil {
			log.Println("save the order of the items:", err)
		}
	})
	c.Store.OnChange(func() { a.posted.Store(true); a.bar.Changed(); a.kick() })
	if runtime.GOOS == "darwin" { // without a menu, copy and paste don't work in the settings window
		m := a.wails.Menu.New()
		m.AddRole(application.AppMenu)
		m.AddRole(application.EditMenu)
		m.AddRole(application.WindowMenu)
		a.wails.Menu.SetApplicationMenu(m)
	}
	for _, w := range []*application.WebviewWindow{a.win.bar, a.win.list.WebviewWindow, a.win.sub.WebviewWindow, a.win.dot, a.win.tip, a.win.card.WebviewWindow, a.win.spare[0].WebviewWindow} {
		a.keepOpen(w)
	}
	// Opening the app again is the way back to a hidden bar. Wails would show every hidden window instead.
	a.wails.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		e.Cancel()
		go a.reveal()
	})
	go func() {
		for range c.Show {
			a.reveal()
		}
	}()
	a.wails.Event.OnApplicationEvent(events.Common.SystemDidWake, func(*application.ApplicationEvent) { a.kick() })
	go a.loop()
	return a.wails.Run()
}

func (a *app) window(name, page string) *application.WebviewWindow {
	return a.wails.Window.NewWithOptions(panel(name, page))
}

// keepOpen is for Alt+F4, which must not end a window.
func (a *app) keepOpen(w *application.WebviewWindow) {
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) { e.Cancel() })
}

func (a *app) kick() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// run does something on the loop's goroutine, and waits for it.
func (a *app) run(f func()) {
	done := make(chan struct{})
	a.do <- func() { defer close(done); f() }
	<-done
}

func (a *app) loop() {
	for !a.barReady.Load() || !a.listReady.Load() || !a.subReady.Load() || !a.dotReady.Load() || !a.tipReady.Load() || a.cardsReady.Load() < 2 || !a.rippleReady.Load() || len(a.wails.Screen.GetAll()) == 0 {
		time.Sleep(20 * time.Millisecond)
		a.win.giveBack(a.before) // on Windows, a new web view takes the keyboard
	}
	s := a.live.Get()
	refused := []string{}
	for _, action := range settings.Actions {
		if keys := *s.Keys(action); a.shortcut(action, "", keys) != nil {
			a.live.NoShortcut(action)
			refused = append(refused, pretty(keys))
		}
	}
	if len(refused) > 0 {
		a.Store.Put(topics.Topic{ID: ShortcutTopic, Level: "warn", TTL: topics.MaxTTL,
			Text: "Shortcut " + strings.Join(refused, ", ") + " is taken or not possible. See Settings"})
	}
	a.prepareDot()
	transparent(a.win.spare[0].WebviewWindow)
	a.win.card.ready, a.win.spare[0].ready = true, true
	a.running.Store(true)
	a.show(s)
	a.win.giveBack(a.before)
	var looked time.Time
	timer := time.NewTimer(0)
	for {
		select {
		case f := <-a.do:
			f()
		case <-a.wake:
		case <-timer.C:
		}
		// Wall-clock time: the other kind stands still while a Mac sleeps.
		if now := time.Now().Round(0); now.Sub(looked) >= time.Second {
			looked = now
			a.look()
		}
		wait := a.bar.Tick(pointer)
		if a.posted.Swap(false) { // after the tick, which may have closed a card
			a.win.more()
		}
		if runtime.GOOS == "windows" {
			wait = min(wait, time.Second) // nothing tells when a full-screen app comes or goes
		}
		timer.Reset(wait)
	}
}

// look notices a screen that came, went or changed, and a full-screen app in front.
func (a *app) look() {
	s := a.live.Get()
	screen, ok := bar.Pick(a.allScreens(), s.Screen)
	if !ok {
		return
	}
	a.bar.SetScreen(screen.Rect)
	a.bar.SetCovered(!s.OverFullScreen && covered(screen.Whole))
}

func (a *app) allScreens() []bar.Screen {
	out, screens, names := []bar.Screen{}, a.wails.Screen.GetAll(), []string{}
	for _, s := range screens {
		names = append(names, s.Name)
	}
	names = bar.Distinct(screenNames(names))
	for i, s := range screens {
		rect := func(r application.Rect) bar.Rect { return bar.Rect{X: r.X, Y: r.Y, W: r.Width, H: r.Height} }
		out = append(out, bar.Screen{Name: names[i], Rect: rect(s.WorkArea), Whole: rect(s.Bounds), Main: s.IsPrimary})
	}
	return out
}

func lookOf(s settings.Settings) bar.Look {
	places := map[string]map[string]bar.PluginPlace{}
	for name, p := range s.Plugins {
		places[name] = map[string]bar.PluginPlace{}
		for item, i := range p.Items {
			places[name][item] = bar.PluginPlace{At: i.Place, BesideDot: i.BesideDot}
		}
	}
	return bar.Look{Top: s.Edge == "top", Right: s.Side == "right", Folded: s.Folded, Height: s.Height, Margin: s.Margin, TextSize: s.TextSize, Arrows: rolls, Places: places,
		Stay: s.ShowEmpty, HideUrgent: !s.ShowUrgent, Never: !s.Glow, Once: !s.GlowRepeat, Every: time.Duration(s.GlowEvery) * time.Second}
}

func (a *app) show(s settings.Settings) {
	l := lookOf(s)
	dot := bar.DotRect(bar.Rect{}, l).W
	end := map[string]any{"top": l.Top, "right": l.Right, "bar": l.Height - bar.Gap, "dot": dot, "rolls": rolls, "urgent": s.ShowUrgent, "stay": s.ShowEmpty}
	barRadius, listRadius := radii(l.Height - bar.Gap)
	if l.Margin == 0 { // it fills the corners of the screen
		barRadius = 0
	}
	a.win.list.up, a.win.sub.up = !l.Top, !l.Top
	list, sub := a.win.list.WebviewWindow, a.win.sub.WebviewWindow
	for w, radius := range map[*application.WebviewWindow]int{a.win.bar: barRadius, list: listRadius, sub: listRadius, a.win.dot: dot / 2, a.win.tip: listRadius} {
		call(w, "look", style(s, radius))
		call(w, "side", end)
		if (w == list || w == sub) && rolls { // the page rounds it
			radius = 0
		}
		prepare(w, s.OverFullScreen, radius)
	}
	for _, c := range a.win.allCards() {
		a.lookCard(c, s)
	}
	if w := a.win.ripple; w != nil {
		call(w, "look", style(s, 0))
		prepare(w, s.OverFullScreen, 0)
	}
	if w := a.settings.Load(); w != nil {
		frame(w, s.Theme, a.dark(s.Theme))
	}
	a.bar.SetLook(l)
	a.win.more() // the settings of an item are read with its history
	a.look()
}

// dark says whether a theme is dark now.
func (a *app) dark(theme string) bool {
	return theme == "dark" || theme == "system" && a.wails.Env.IsDarkMode()
}

func (a *app) reveal() {
	a.run(a.bar.Show)
	a.openSettings()
}

func (a *app) toggle() { a.run(a.bar.Toggle) }

// shortcut puts the new one in place before it lets go of the old one.
func (a *app) shortcut(action settings.Action, old, new string) error {
	do := map[settings.Action]func(){
		settings.HideOrShow: a.toggle, settings.Fold: func() { go a.toggleFold() }, settings.OpenSettings: func() { go a.openSettings() }, settings.MarkSeen: func() { go a.run(a.bar.SeenAll) },
	}[action]
	if new != "" {
		if err := a.wails.GlobalShortcut.Register(new, do); err != nil {
			log.Println("shortcut:", err)
			return &shortcutError{new}
		}
	}
	a.Store.Delete(ShortcutTopic)
	if old != "" {
		if err := a.wails.GlobalShortcut.Unregister(old); err != nil {
			log.Println("shortcut:", err)
		}
	}
	return nil
}

type shortcutError struct{ shortcut string }

func (e *shortcutError) Error() string {
	return "the shortcut " + pretty(e.shortcut) + " is taken or not possible"
}

func (a *app) login(on bool) error {
	if on {
		return a.wails.Autostart.Enable()
	}
	return a.wails.Autostart.Disable()
}

// pretty writes a shortcut the way the system does.
func pretty(shortcut string) string {
	if runtime.GOOS == "darwin" {
		return strings.Join(keycaps(shortcut), "")
	}
	return strings.Join(keycaps(shortcut), "+")
}

// keycaps is what is written on the keys of a shortcut.
func keycaps(shortcut string) []string {
	keys := strings.Split(shortcut, "+")
	last := len(keys) - 1
	_, first := utf8.DecodeRuneInString(keys[last]) // 0 if there is no key, as in "Ctrl+"
	keys[last] = strings.ToUpper(keys[last][:first]) + keys[last][first:]
	names := map[string]string{"OptionOrAlt": "Alt", "Super": "Win"}
	if runtime.GOOS == "darwin" {
		names = map[string]string{"Ctrl": "⌃", "OptionOrAlt": "⌥", "Shift": "⇧", "Cmd": "⌘"}
	}
	for i, k := range keys[:last] {
		keys[i] = cmp.Or(names[k], k)
	}
	return keys
}
