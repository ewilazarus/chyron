// Chyron is a bar on the edge of the screen for whatever your scripts have to say.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ewilazarus/chyron/internal/api"
	"github.com/ewilazarus/chyron/internal/command"
	"github.com/ewilazarus/chyron/internal/plugins"
	"github.com/ewilazarus/chyron/internal/settings"
	"github.com/ewilazarus/chyron/internal/topics"
	"github.com/ewilazarus/chyron/internal/ui"
	"github.com/ewilazarus/chyron/internal/update"
)

// portTopic tells the user on the bar itself that nothing can be posted.
const portTopic = "chyron/port"

// version is set by build.sh for a release, such as 1.2.3.
var version string

func main() {
	attachConsole()
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "chyron:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 { // these work without the app or its settings
		switch args[0] {
		case "update":
			return update.Run(version, os.Stdout, os.Stderr)
		case "version":
			fmt.Println(cmp.Or(version, "built from source"))
			return nil
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(base, "chyron")
	settingsPath, tokenPath, topicsPath := filepath.Join(dir, "settings.json"), filepath.Join(dir, "token"), filepath.Join(dir, "topics.json")
	stored, settingsErr := settings.Load(settingsPath)
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		err := command.Run(args, stored.Port, os.Stdout)
		if err != nil && settingsErr != nil { // then the port may be the wrong one
			return errors.Join(err, settingsErr)
		}
		return err
	}
	used, dirs, err := flags(args, stored)
	if err != nil {
		return err
	}

	allowFocus()
	if api.Show(used.Port) {
		if len(dirs) > 0 {
			return errors.New("chyron is already running: quit it first, or the plugin isn't loaded")
		}
		fmt.Println("chyron is already running; opened its settings")
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if f, err := os.OpenFile(filepath.Join(dir, "chyron.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	if settingsErr != nil {
		log.Println("using defaults for what is wrong in the settings:", errors.Join(settingsErr, settings.KeepAside(settingsPath)))
	}
	store, err := topics.Load(topicsPath, time.Now)
	if err != nil {
		log.Println("starting without the saved topics:", err)
	}
	store.Delete(portTopic)
	store.Delete(ui.ShortcutTopic)
	loaded, err := plugins.Load(dirs)
	if err != nil {
		log.Println(err)
	}
	installer := &plugins.Installer{Dir: filepath.Join(dir, "plugins"), Set: loaded, Known: plugins.List}
	if err := installer.Load(); err != nil {
		log.Println(err)
	}
	stopHistory := store.KeepHistory(filepath.Join(dir, "history"), loaded.Find, time.Second, func(err error) {
		if err != nil {
			log.Println("history:", err)
		}
	})
	show := make(chan struct{}, 1)

	var token atomic.Pointer[string] // empty while only this computer may post
	token.Store(new(string))
	server := &api.Server{Handler: api.Handler(store, func() string { return *token.Load() }, func() {
		select {
		case show <- struct{}{}:
		default:
		}
	})}
	listen := func(port int, network bool) error {
		secret := ""
		if network {
			var err error
			if secret, err = api.Token(tokenPath); err != nil {
				return err
			}
		}
		if err := server.Listen(port, network); err != nil {
			return err
		}
		token.Store(&secret)
		store.Delete(portTopic)
		return nil
	}
	if err := listen(used.Port, used.Network); err != nil {
		log.Println(err)
		store.Put(topics.Topic{ID: portTopic, Level: "warn", TTL: topics.MaxTTL,
			Text: fmt.Sprintf("Can't receive: %v. See Settings", err)})
	}
	stopTopics := store.KeepSaved(topicsPath, time.Second, func(err error) {
		if err != nil {
			log.Println("save topics:", err)
		}
	})
	stop := func() { stopTopics(); stopHistory() }
	defer server.Close()
	return ui.Run(ui.Config{
		Store: store, Plugins: loaded, Installer: installer, Path: settingsPath, PinsPath: filepath.Join(dir, "pins.json"), OrderPath: filepath.Join(dir, "order.json"), Version: version, Stored: stored, Used: used, Listen: listen, Listening: server.Listening, Show: show, Stopped: stop,
		Token: func() string { return *token.Load() },
		ReplaceToken: func() error {
			secret, err := api.ReplaceToken(tokenPath)
			if err == nil {
				token.Store(&secret)
			}
			return err
		},
	})
}

// flags changes the settings for this run only, and says which plugins to load.
func flags(args []string, s settings.Settings) (used settings.Settings, dirs []string, err error) {
	f := flag.NewFlagSet("chyron", flag.ContinueOnError)
	f.Usage = func() { fmt.Fprintln(f.Output(), command.Usage+"\n\nfor this run only:"); f.PrintDefaults() }
	addr := f.String("addr", "", "where to listen, such as 127.0.0.1:7788; 0.0.0.0:7788 lets other machines post, with the token")
	f.StringVar(&s.Edge, "edge", s.Edge, "top or bottom")
	f.StringVar(&s.Screen, "screen", s.Screen, "part of the screen's name; empty is the main one")
	f.IntVar(&s.Height, "height", s.Height, "height of the bar")
	f.Func("plugin", "the folder of a plugin to load; can be repeated", func(dir string) error { dirs = append(dirs, dir); return nil })
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		return s, dirs, err
	}
	if *addr != "" {
		host, port, err := net.SplitHostPort(*addr)
		if err != nil {
			return s, dirs, err
		}
		switch host {
		case "127.0.0.1", "localhost":
			s.Network = false
		case "0.0.0.0":
			s.Network = true
		default:
			return s, dirs, fmt.Errorf("can listen on 127.0.0.1 or 0.0.0.0, not %q", host)
		}
		if s.Port, err = strconv.Atoi(port); err != nil {
			return s, dirs, fmt.Errorf("bad port %q", port)
		}
	}
	return s, dirs, s.Check()
}
