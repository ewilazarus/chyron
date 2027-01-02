package plugins

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shop is a stand-in for GitHub with one plugin. Its latest version can be changed.
func shop(t *testing.T) (i *Installer, latest *string, files map[string]string) {
	latest, files = new(string), map[string]string{}
	*latest = "v0.1.0"
	for _, v := range []string{"0.1.0", "0.2.0"} {
		files["/me/chart/v"+v+"/plugin.json"] = strings.Replace(good, "0.1.0", v, 1)
		files["/me/chart/v"+v+"/line.html"] = "<p>" + v
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me/chart/releases/latest" {
			http.Redirect(w, r, "/me/chart/releases/tag/"+*latest, http.StatusFound)
		} else if text, ok := files[r.URL.Path]; ok {
			w.Write([]byte(text))
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	i = &Installer{Dir: filepath.Join(t.TempDir(), "plugins"), Set: &Set{}, Known: []Known{{Name: "chart", Repo: "me/chart"}}, site: s.URL, raw: s.URL}
	return i, latest, files
}

func TestInstall(t *testing.T) {
	i, latest, _ := shop(t)
	if err := i.Install("chart"); err != nil {
		t.Fatal(err)
	}
	page := func(s *Set) string {
		r, _ := s.Find("chart/line")
		b, _ := r.Page()
		return string(b)
	}
	if got := page(i.Set); got != "<p>0.1.0" {
		t.Errorf("at once: %q", got)
	}
	if v, newer, err := i.Check("chart"); v != "0.1.0" || newer || err != nil {
		t.Error(v, newer, err)
	}
	*latest = "v0.2.0"
	if v, newer, err := i.Check("chart"); v != "0.2.0" || !newer || err != nil {
		t.Error(v, newer, err)
	}
	if err := i.Install("chart"); err != nil || page(i.Set) != "<p>0.2.0" {
		t.Errorf("update: %v %q", err, page(i.Set))
	}
	again := &Installer{Dir: i.Dir, Set: &Set{}, Known: i.Known}
	if err := again.Load(); err != nil || page(again.Set) != "<p>0.2.0" || !again.Set.Plugins()[0].Installed {
		t.Errorf("after a restart: %v %q", err, page(again.Set))
	}
	if err := i.Remove("chart"); err != nil || len(i.Set.Plugins()) != 0 {
		t.Errorf("remove: %v %v", err, i.Set.Plugins())
	}
	if left, _ := os.ReadDir(i.Dir); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
}

func TestAnInstallThatFailsChangesNothing(t *testing.T) {
	i, latest, files := shop(t)
	if err := i.Install("chart"); err != nil {
		t.Fatal(err)
	}
	*latest = "v0.2.0"
	manifest := files["/me/chart/v0.2.0/plugin.json"]
	for name, text := range map[string]string{
		"no JSON":         "{",
		"another name":    strings.Replace(manifest, `"chart"`, `"other"`, 1),
		"another version": strings.Replace(manifest, "0.2.0", "0.3.0", 1),
		"no page":         strings.Replace(manifest, "line.html", "gone.html", 1),
		"a page outside":  strings.Replace(manifest, "line.html", "../line.html", 1),
		"too new":         strings.Replace(manifest, `"api": 1`, `"api": 2`, 1),
	} {
		files["/me/chart/v0.2.0/plugin.json"] = text
		if err := i.Install("chart"); err == nil {
			t.Errorf("%s: it was installed", name)
		}
		if p := i.Set.Plugins(); len(p) != 1 || p[0].Version != "0.1.0" {
			t.Errorf("%s: %+v", name, p)
		}
		if left, _ := os.ReadDir(i.Dir); len(left) != 1 {
			t.Errorf("%s: left %v", name, left)
		}
	}
	if err := i.Install("unknown"); err == nil {
		t.Error("a plugin that isn't in the list was installed")
	}
}

func TestAFolderGivenByHandWins(t *testing.T) {
	i, _, _ := shop(t)
	if err := i.Install("chart"); err != nil {
		t.Fatal(err)
	}
	mine, err := Load([]string{folder(t, strings.Replace(good, "0.1.0", "9", 1))})
	if err != nil {
		t.Fatal(err)
	}
	i.Set = mine
	if err := i.Load(); err != nil {
		t.Error(err)
	}
	if p := mine.Plugins(); len(p) != 1 || p[0].Version != "9" || p[0].Installed {
		t.Errorf("%+v", p)
	}
	if i.Install("chart") == nil || i.Remove("chart") == nil {
		t.Error("the one given by hand was replaced")
	}
}

func TestTheListIsValid(t *testing.T) {
	for _, k := range List {
		if CheckName(k.Name+"/x") != nil || k.Title == "" || k.About == "" || strings.Count(k.Repo, "/") != 1 {
			t.Errorf("%+v", k)
		}
	}
}
