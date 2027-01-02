package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A frame or an image can ask for any address of the app, but it can't add a header.
func TestInternalCallsNeedTheHeader(t *testing.T) {
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		path, header string
		want         int
	}{
		{"/ui/settings", "", http.StatusForbidden},
		{"/ui/settings", "1", http.StatusOK},
		{"/ui/settings/change?json={}", "", http.StatusForbidden},
		{"/ui/../ui/settings", "", http.StatusForbidden},
		{"//ui/settings", "", http.StatusForbidden},
		{"/card.html", "", http.StatusOK},
		{"/wails/runtime.js", "", http.StatusOK},
		{"/wails/custom.js", "", http.StatusOK},      // runtime.js looks for it
		{"/wails/runtime", "", http.StatusForbidden}, // opens links, reads the clipboard, moves windows
		{"/wails/runtime", "1", http.StatusForbidden},
		{"/wails/stream/x", "", http.StatusForbidden},
	} {
		r := httptest.NewRequest("GET", "http://wails.localhost/", nil)
		r.URL.Path, r.URL.RawQuery, _ = strings.Cut(c.path, "?")
		if c.header != "" {
			r.Header.Set("X-Chyron", c.header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s with header %q: %d, want %d", c.path, c.header, w.Code, c.want)
		}
	}
}

func TestOurPagesSendTheHeader(t *testing.T) {
	b, err := files.ReadFile("page/common.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "'X-Chyron'") {
		t.Error("ask in common.js doesn't send X-Chyron, so every call would be refused")
	}
}

// On a Mac a sandboxed frame can add any header. What it asks for says that it comes from nowhere.
func TestAFrameIsRefusedWhateverItSends(t *testing.T) {
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, path := range []string{"/ui/settings", "/card.html", "/common.js", "/wails/runtime.js"} {
		r := httptest.NewRequest("GET", "http://wails.localhost"+path, nil)
		r.Header.Set("X-Chyron", "1")
		r.Header.Set("Origin", "null")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}
