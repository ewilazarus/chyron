package plugins

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ewilazarus/chyron/internal/update"
)

// Known is a plugin that can be installed.
type Known struct{ Name, Title, About, Repo string } // Repo is owner/name on GitHub

// List is all of them. What is in it gets installed without a checksum, so each has to be from somebody who could as well
// change Chyron.
var List = []Known{
	{"timeseries", "Time series", "The latest readings, what is left of each limit, and a chart", "ewilazarus/chyron-timeseries"},
}

// Installer puts the latest release of a known plugin into a folder of its own in Dir.
type Installer struct {
	Dir   string
	Set   *Set
	Known []Known

	mu        sync.Mutex // one thing at a time
	site, raw string     // other ones than GitHub, for tests
}

func (i *Installer) known(name string) (Known, error) {
	for _, k := range i.Known {
		if k.Name == name {
			return k, nil
		}
	}
	return Known{}, fmt.Errorf("there is no plugin called %q to install", name)
}

// Load adds what was installed before. A plugin that is there already stays: it was given by hand.
func (i *Installer) Load() error {
	wrong := []error{}
	for _, k := range i.Known {
		dir := filepath.Join(i.Dir, k.Name)
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, there := i.Set.plugin(k.Name); there {
			continue
		}
		if err := i.use(dir); err != nil {
			wrong = append(wrong, fmt.Errorf("plugin in %s: %w", dir, err))
		}
	}
	return errors.Join(wrong...)
}

func (i *Installer) use(dir string) error {
	p, err := read(dir)
	if err == nil {
		p.Installed = true
		i.Set.put(p)
	}
	return err
}

func (i *Installer) latest(k Known) (string, error) {
	tag, err := update.Latest(cmp.Or(i.site, "https://github.com") + "/" + k.Repo + "/releases/latest")
	if err != nil {
		return "", fmt.Errorf("can't find the latest release: %w", err)
	}
	return tag, nil
}

// Check finds the latest version, and says whether it is newer than the one that is there.
func (i *Installer) Check(name string) (latest string, newer bool, err error) {
	k, err := i.known(name)
	if err != nil {
		return "", false, err
	}
	tag, err := i.latest(k)
	if err != nil {
		return "", false, err
	}
	p, _ := i.Set.plugin(name)
	return strings.TrimPrefix(tag, "v"), update.Older("v"+p.Version, tag), nil
}

var errByHand = errors.New("this plugin was loaded with --plugin. Start Chyron without that first")

// Install is also for an update. If it fails, everything stays as it was.
func (i *Installer) Install(name string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	k, err := i.known(name)
	if err != nil {
		return err
	}
	if p, there := i.Set.plugin(name); there && !p.Installed {
		return errByHand
	}
	tag, err := i.latest(k)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(i.Dir, 0o700); err != nil {
		return err
	}
	fresh, err := os.MkdirTemp(i.Dir, "."+name+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	if err := i.download(k, tag, fresh); err != nil {
		return fmt.Errorf("%s %s can't be installed: %w", name, tag, err)
	}
	dir, old := filepath.Join(i.Dir, name), fresh+"-old"
	if err := os.Rename(dir, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	defer os.RemoveAll(old)
	if err := os.Rename(fresh, dir); err != nil {
		return errors.Join(err, undo(old, dir))
	}
	return i.use(dir)
}

func undo(old, dir string) error {
	if err := os.Rename(old, dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// download gets the manifest and the pages it names, and checks that they work.
func (i *Installer) download(k Known, tag, dir string) error {
	get := func(name string) error {
		address, err := url.JoinPath(cmp.Or(i.raw, "https://raw.githubusercontent.com"), k.Repo, tag, name)
		if err != nil {
			return err
		}
		data, err := update.Get(address)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o600)
	}
	if err := get("plugin.json"); err != nil {
		return err
	}
	m, err := readManifest(dir)
	if err != nil {
		return err
	}
	for _, r := range m.Renderers {
		page := r.Page
		if !filepath.IsLocal(filepath.FromSlash(page)) {
			return fmt.Errorf("the page %s is outside of the plugin", page)
		}
		if err := get(page); err != nil {
			return err
		}
	}
	p, err := read(dir)
	switch {
	case err != nil:
		return err
	case p.Name != k.Name || "v"+p.Version != tag: // with another version, it would offer updates for ever
		return fmt.Errorf("its plugin.json says %s %s", p.Name, p.Version)
	}
	return nil
}

// Remove takes the plugin away, but not what the user has set for its items.
func (i *Installer) Remove(name string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if _, err := i.known(name); err != nil {
		return err
	}
	if p, there := i.Set.plugin(name); there && !p.Installed {
		return errByHand
	}
	if err := os.RemoveAll(filepath.Join(i.Dir, name)); err != nil {
		return err
	}
	i.Set.drop(name)
	return nil
}
