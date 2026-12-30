package ui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// declared returns the names that a script declares at its top level, where a line isn't indented.
func declared(script string) map[string]bool {
	function, variables := regexp.MustCompile(`^(?:async )?(?:function|class) (\w+)`), regexp.MustCompile(`^(?:const|let|var) (.*)`)
	name := regexp.MustCompile(`^\s*(\w+)\s*(?:=|,|;|$)`)
	inner := regexp.MustCompile(`\([^()]*\)|\{[^{}]*\}|\[[^\[\]]*\]`)
	names := map[string]bool{}
	for _, line := range strings.Split(script, "\n") {
		if m := function.FindStringSubmatch(line); m != nil {
			names[m[1]] = true
		} else if m := variables.FindStringSubmatch(line); m != nil {
			list := m[1]
			for inner.MatchString(list) { // arguments and the like
				list = inner.ReplaceAllString(list, "_")
			}
			for _, part := range strings.Split(list, ",") {
				if m := name.FindStringSubmatch(part); m != nil {
					names[m[1]] = true
				}
			}
		}
	}
	return names
}

// A page whose script declares a name that common.js has too doesn't run at all, and stays empty.
func TestPagesShareNoNamesWithCommon(t *testing.T) {
	read := func(name string) string {
		b, err := files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	common := declared(read("page/common.js"))
	for _, name := range []string{"px", "me", "grown", "ask", "pointer"} {
		if !common[name] {
			t.Errorf("the test doesn't see %s in common.js", name)
		}
	}
	pages, _ := fs.Glob(files, "page/*.html")
	if len(pages) < 6 {
		t.Fatalf("pages: %v", pages)
	}
	script := regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	for _, page := range pages {
		for _, m := range script.FindAllStringSubmatch(read(page), -1) {
			for name := range declared(m[1]) {
				if common[name] {
					t.Errorf("%s declares %s, and so does common.js", page, name)
				}
			}
		}
	}
}
