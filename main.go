// Chyron: a news ticker for your own information.
//
// THROWAWAY PROTOTYPE. It exists to try the feel of the bar on a real screen: no tests, nothing
// is saved, and the real version starts from a design.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed ui
var ui embed.FS

const (
	menuWidth   = 460
	rowHeight   = 34
	maxRows     = 10
	menuGrace   = 500 * time.Millisecond // how long the pointer may be outside before the menu closes
	pointerTick = 33 * time.Millisecond
)

type Item struct {
	Icon string `json:"icon,omitempty"`
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
	Note string `json:"note,omitempty"`
}

type Topic struct {
	Icon  string `json:"icon,omitempty"` // a Nerd Font character, or its code such as "f09b"
	ID    string `json:"id"`
	Text  string `json:"text"`
	URL   string `json:"url,omitempty"`
	Level string `json:"level,omitempty"` // info (default), good, warn, urgent
	Items []Item `json:"items,omitempty"`
}

// Store keeps the topics in the order they first appeared.
type Store struct {
	mu     sync.Mutex
	topics []Topic
}

func (s *Store) Put(t Topic) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.topics {
		if s.topics[i].ID == t.ID {
			s.topics[i] = t
			return
		}
	}
	s.topics = append(s.topics, t)
}

func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := []Topic{}
	for _, t := range s.topics {
		if t.ID != id {
			kept = append(kept, t)
		}
	}
	s.topics = kept
}

func (s *Store) All() []Topic {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Topic{}, s.topics...)
}

func (s *Store) Get(id string) (Topic, bool) {
	for _, t := range s.All() {
		if t.ID == id {
			return t, true
		}
	}
	return Topic{}, false
}

// openable refuses links that could run something or read a local file.
func openable(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "file", "javascript", "data", "vbscript":
		return false
	}
	return true
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// networkToken returns the password other machines must send, making one on first use.
func networkToken() (token, path string, err error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, "chyron", "token")
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b)), path, nil
	}
	token = rand.Text()
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		err = os.WriteFile(path, []byte(token+"\n"), 0o600)
	}
	return token, path, err
}

// allowed lets this computer in without a password, and other machines only with it.
func allowed(r *http.Request, token string) bool {
	// A web page open on this computer can reach localhost too: refuse anything a browser sent.
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		return false
	}
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	if from.Addr().Unmap().IsLoopback() {
		// The name must be local as well, or a site whose name points here would pass.
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	sent := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return token != "" && subtle.ConstantTimeCompare([]byte(sent), []byte(token)) == 1
}

// api is what sources talk to.
func api(s *Store, token string, quit func()) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /topics", func(w http.ResponseWriter, r *http.Request) { reply(w, s.All()) })
	mux.HandleFunc("PUT /topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		var t Topic
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&t); err != nil {
			http.Error(w, "bad JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		t.ID = r.PathValue("id")
		if t.Text == "" {
			http.Error(w, "text is required", http.StatusBadRequest)
			return
		}
		links := []string{t.URL}
		for _, it := range t.Items {
			links = append(links, it.URL)
		}
		for _, l := range links {
			if l != "" && !openable(l) {
				http.Error(w, "link not allowed: "+l, http.StatusBadRequest)
				return
			}
		}
		s.Put(t)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.Delete(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go quit()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			http.Error(w, "refused: browsers can't use this, and other machines need the token", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

type App struct {
	store     *Store
	bar, menu *application.WebviewWindow

	mu       sync.Mutex
	screen   application.Rect
	top      bool
	height   int
	menuID   string
	menuRect application.Rect
	hidden   bool
}

func (a *App) barRect() application.Rect {
	y := a.screen.Y
	if !a.top {
		y += a.screen.Height - a.height
	}
	return application.Rect{X: a.screen.X, Y: y, Width: a.screen.Width, Height: a.height}
}

func place(w *application.WebviewWindow, r application.Rect) {
	w.SetSize(r.Width, r.Height)
	w.SetPosition(r.X, r.Y)
}

// openMenu shows the topic's list next to the bar, or closes it if it was already open.
func (a *App) openMenu(id string, x int) {
	t, ok := a.store.Get(id)
	a.mu.Lock()
	same := a.menuID == id
	a.mu.Unlock()
	if !ok || same {
		a.closeMenu()
		return
	}
	bar := a.barRect()
	r := application.Rect{Width: menuWidth, Height: min(len(t.Items), maxRows)*rowHeight + 10}
	r.X = max(bar.X, min(bar.X+x, bar.X+bar.Width-r.Width))
	r.Y = bar.Y - r.Height
	if a.top {
		r.Y = bar.Y + bar.Height
	}
	a.mu.Lock()
	a.menuID, a.menuRect = id, r
	a.mu.Unlock()
	data, _ := json.Marshal(t)
	a.menu.ExecJS(fmt.Sprintf("render(%s)", data))
	place(a.menu, r)
	a.menu.Show()
	a.bar.ExecJS(fmt.Sprintf("menuOpen(%q)", id))
}

func (a *App) closeMenu() {
	a.mu.Lock()
	open := a.menuID != ""
	a.menuID = ""
	a.mu.Unlock()
	if open {
		a.menu.Hide()
		a.bar.ExecJS("menuOpen('')")
	}
}

func (a *App) toggle() {
	a.closeMenu()
	a.mu.Lock()
	a.hidden = !a.hidden
	hidden := a.hidden
	a.mu.Unlock()
	if hidden {
		a.bar.Hide()
	} else {
		a.bar.Show()
	}
}

func inside(r application.Rect, x, y int) bool {
	return x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

// watchPointer tells the windows where the pointer is. The browser's own hover only works in a focused
// window, and the bar must never take focus.
func (a *App) watchPointer() {
	var wasBar, wasMenu bool
	var lastX, lastY int
	var leftAt time.Time
	for {
		if os.Getenv("CHYRON_NOPOINTER") != "" {
			time.Sleep(time.Second)
			continue
		}
		x, y := pointer()
		a.mu.Lock()
		bar, menu, open, hidden := a.barRect(), a.menuRect, a.menuID != "", a.hidden
		a.mu.Unlock()
		if near := inside(application.Rect{X: bar.X, Y: bar.Y - 150, Width: bar.Width, Height: bar.Height + 300}, x, y); near || open {
			time.Sleep(pointerTick)
		} else {
			time.Sleep(4 * pointerTick)
		}
		inBar, inMenu := !hidden && inside(bar, x, y), open && inside(menu, x, y)
		moved := x != lastX || y != lastY
		lastX, lastY = x, y
		if inBar && (moved || !wasBar) {
			a.bar.ExecJS(fmt.Sprintf("pointer(%d,%d)", x-bar.X, y-bar.Y))
		} else if !inBar && wasBar {
			a.bar.ExecJS("pointer(-1,-1)")
		}
		if inMenu && (moved || !wasMenu) {
			a.menu.ExecJS(fmt.Sprintf("pointer(%d,%d)", x-menu.X, y-menu.Y))
		} else if !inMenu && wasMenu {
			a.menu.ExecJS("pointer(-1,-1)")
		}
		wasBar, wasMenu = inBar, inMenu
		if inBar || inMenu || !open {
			leftAt = time.Time{}
		} else if leftAt.IsZero() {
			leftAt = time.Now()
		} else if time.Since(leftAt) > menuGrace {
			a.closeMenu()
		}
	}
}

// assets serves the pages and the few calls they make. Only the two windows can reach it.
func (a *App) assets(speed, fps int) http.Handler {
	files, _ := fs.Sub(ui, "ui")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(files))
	mux.HandleFunc("/ui/state", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"topics": a.store.All(), "speed": speed, "fps": fps, "top": a.top})
	})
	mux.HandleFunc("/ui/menu", func(w http.ResponseWriter, r *http.Request) {
		var x int
		fmt.Sscan(r.URL.Query().Get("x"), &x)
		a.openMenu(r.URL.Query().Get("id"), x)
	})
	mux.HandleFunc("/ui/open", func(w http.ResponseWriter, r *http.Request) {
		a.closeMenu()
		if link := r.URL.Query().Get("url"); openable(link) {
			log.Println("open", link)
			if err := openURL(link); err != nil {
				log.Println("open failed:", err)
			}
		}
	})
	return mux
}

func window(name, page string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name: name, Title: "chyron", URL: page,
		Width: menuWidth, Height: 60,
		// Nothing of the system's own: no title bar, buttons, border, shadow or round corners.
		Frameless: true, DisableResize: true, AlwaysOnTop: true,
		Hidden: true, ShowInactive: true, DefaultContextMenuDisabled: true,
		BackgroundColour: application.NewRGB(0x16, 0x16, 0x1e),
		Mac: application.MacWindow{
			WindowClass:      application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true, FloatingPanel: true, BecomesKeyOnlyIfNeeded: true},
			WindowLevel:      application.MacWindowLevelStatus,
			CollectionBehavior: application.MacWindowCollectionBehaviorCanJoinAllSpaces |
				application.MacWindowCollectionBehaviorFullScreenAuxiliary |
				application.MacWindowCollectionBehaviorStationary |
				application.MacWindowCollectionBehaviorIgnoresCycle,
			DisableShadow: true,
			CornerType:    application.MacWindowCornerTypeSquare,
		},
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true, HiddenOnTaskbar: true, DisableIcon: true, DisableMenu: true,
		},
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7788", "where the API listens; 0.0.0.0:7788 lets other machines post, with the token")
	edge := flag.String("edge", "bottom", "top or bottom")
	display := flag.String("screen", "", "part of the screen's name (default: the main screen)")
	height := flag.Int("height", 32, "height of the bar")
	speed := flag.Int("speed", 60, "pixels per second")
	fps := flag.Int("fps", 0, "steps per second; 0 is the smoothest")
	demo := flag.Bool("demo", false, "start with made-up topics")
	debug := flag.Bool("debug", false, "add POST /debug/menu?id=..., which opens a list without a click")
	flag.Parse()

	token := ""
	if host, _, err := net.SplitHostPort(*addr); err != nil {
		log.Fatal("addr: ", err)
	} else if ip, err := netip.ParseAddr(host); host != "localhost" && (err != nil || !ip.IsLoopback()) {
		var path string
		if token, path, err = networkToken(); err != nil {
			log.Fatal("token: ", err)
		}
		log.Println("open to the network; other machines need the token in", path)
	}

	store := &Store{}
	if *demo {
		addDemo(store)
	}
	a := &App{store: store, top: *edge == "top", height: *height}
	app := application.New(application.Options{
		Name:   "chyron",
		Assets: application.AssetOptions{Handler: a.assets(*speed, *fps), DisableLogging: true},
		Mac:    application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
	})
	a.bar = app.Window.NewWithOptions(window("bar", "/bar.html"))
	a.menu = app.Window.NewWithOptions(window("menu", "/menu.html"))

	handler := api(store, token, app.Quit)
	if *debug {
		inner := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/debug/menu" {
				a.openMenu(r.URL.Query().Get("id"), 200)
				return
			}
			if r.URL.Path == "/debug/toggle" {
				a.toggle()
				return
			}
			if r.URL.Path == "/debug/hover" { // pretend the pointer is at x on the bar; x=-1 takes it away
				var x int
				fmt.Sscan(r.URL.Query().Get("x"), &x)
				a.bar.ExecJS(fmt.Sprintf("pointer(%d,16)", x))
				return
			}
			inner.ServeHTTP(w, r)
		})
	}
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil {
			log.Println("API:", err)
			os.Exit(1)
		}
	}()
	go func() {
		// The screens are known only once the app is running.
		for len(app.Screen.GetAll()) == 0 {
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		chosen := app.Screen.GetPrimary()
		for _, s := range app.Screen.GetAll() {
			log.Printf("screen %q %+v primary=%v", s.Name, s.Bounds, s.IsPrimary)
			if *display != "" && strings.Contains(strings.ToLower(s.Name), strings.ToLower(*display)) {
				chosen = s
			}
		}
		a.mu.Lock()
		a.screen = chosen.Bounds
		a.mu.Unlock()
		allowFirstClick()
		place(a.bar, a.barRect())
		a.bar.Show()
		log.Printf("bar on %q at %+v, window says %+v", chosen.Name, a.barRect(), a.bar.Bounds())
		if err := app.GlobalShortcut.Register("Ctrl+OptionOrAlt+Shift+T", a.toggle); err != nil {
			log.Println("shortcut:", err)
		}
		a.watchPointer()
	}()
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func addDemo(s *Store) {
	s.Put(Topic{ID: "question", Icon: "f059", Text: "An agent is waiting for your answer", Level: "urgent", URL: "https://example.com/agent"})
	s.Put(Topic{ID: "prs", Icon: "f09b", Text: "3 PRs for review", Items: []Item{
		{Text: "#114 Fix token refresh", URL: "https://example.com/pr/114", Note: "2h"},
		{Text: "#117 Add export endpoint", URL: "https://example.com/pr/117", Note: "5h"},
		{Text: "#120 Bump Postgres client", URL: "https://example.com/pr/120", Note: "1d"}}})
	s.Put(Topic{ID: "daily-log", Icon: "f02d", Text: "Daily log: partial, GitHub CLI is logged out", Level: "warn", URL: "https://example.com/daily"})
	s.Put(Topic{ID: "backup", Icon: "f0a0", Text: "Weekly backup finished", Level: "good", URL: "https://example.com/backup"})
	s.Put(Topic{ID: "updates", Icon: "f0ed", Text: "2 lab updates waiting", Items: []Item{
		{Text: "Komodo Core 2.4.0", URL: "https://example.com/komodo", Note: "major"},
		{Text: "Memos 26.12.0", URL: "https://example.com/memos", Note: "minor"}}})
}
