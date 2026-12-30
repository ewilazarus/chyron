package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewilazarus/chyron/internal/topics"
)

const secret = "0123456789abcdef0123"

func handler() (*topics.Store, http.Handler) {
	s := topics.New(time.Now)
	return s, Handler(s, func() string { return secret }, func() {})
}

func send(h http.Handler, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr, r.Host = "127.0.0.1:5000", "127.0.0.1:7788"
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestPutListDelete(t *testing.T) {
	_, h := handler()
	if w := send(h, "PUT", "/topics/prs", `{"text":"1 PR","items":[{"text":"#1","url":"https://x.test/1"}]}`, nil); w.Code != 204 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	w := send(h, "GET", "/topics", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"prs"`) || !strings.Contains(w.Body.String(), `"new":true`) {
		t.Errorf("GET: %d %s", w.Code, w.Body)
	}
	if w := send(h, "DELETE", "/topics/prs", "", nil); w.Code != 204 {
		t.Errorf("DELETE: %d", w.Code)
	}
	if w := send(h, "DELETE", "/topics/prs", "", nil); w.Code != 404 {
		t.Errorf("second DELETE: %d", w.Code)
	}
	if w := send(h, "GET", "/topics", "", nil); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("empty list: %s", w.Body)
	}
}

func TestAnEmptyListInJSONRemovesTheTopic(t *testing.T) {
	s, h := handler()
	send(h, "PUT", "/topics/prs", `{"text":"1 PR","items":[{"text":"#1"}]}`, nil)
	if w := send(h, "PUT", "/topics/prs", `{"text":"0 PRs","items":[]}`, nil); w.Code != 204 || len(s.Views()) != 0 {
		t.Errorf("%d, still %v", w.Code, s.Views())
	}
}

func TestBadRequestsSayWhatIsWrong(t *testing.T) {
	s, h := handler()
	for body, says := range map[string]string{
		`{"text":`:                       "JSON",
		`{"text":"x"} {"text":"y"}`:      "JSON",
		`{"txet":"x"}`:                   "txet",
		`{}`:                             "text is required",
		`{"text":"x","level":"loud"}`:    "loud",
		`{"text":"x","url":"file:///x"}`: "file links",
		`{"text":"` + strings.Repeat("x", 1<<20) + `"}`: "large",
	} {
		w := send(h, "PUT", "/topics/a", body, nil)
		if w.Code != 400 || !strings.Contains(w.Body.String(), says) {
			t.Errorf("%.40s: %d %s", body, w.Code, w.Body)
		}
	}
	if len(s.Views()) != 0 {
		t.Error("something was accepted")
	}
}

func TestWhoIsAllowed(t *testing.T) {
	from := func(addr string) func(*http.Request) {
		return func(r *http.Request) { r.RemoteAddr = addr; r.Host = "10.0.10.20:7788" }
	}
	auth := func(value string) func(*http.Request) {
		return func(r *http.Request) { from("10.0.0.33:5000")(r); r.Header.Set("Authorization", value) }
	}
	header := func(k, v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set(k, v) } }
	host := func(h string) func(*http.Request) { return func(r *http.Request) { r.Host = h } }
	for name, c := range map[string]struct {
		change func(*http.Request)
		want   int
	}{
		"this computer":                  {nil, 200},
		"by name":                        {host("localhost:7788"), 200},
		"by IPv6":                        {func(r *http.Request) { r.RemoteAddr = "[::1]:5000"; r.Host = "[::1]:7788" }, 200},
		"by a foreign name":              {host("evil.example"), 403},
		"browser page":                   {header("Origin", "https://evil.example"), 403},
		"browser page, null":             {header("Origin", "null"), 403},
		"browser address bar":            {header("Sec-Fetch-Site", "none"), 403},
		"other machine":                  {from("10.0.0.33:5000"), 403},
		"other machine as localhost":     {func(r *http.Request) { r.RemoteAddr = "10.0.0.33:5000"; r.Host = "localhost" }, 403},
		"other machine, wrong token":     {auth("Bearer nope"), 403},
		"other machine, empty token":     {auth("Bearer "), 403},
		"other machine, token":           {auth("Bearer " + secret), 200},
		"other machine, browser + token": {func(r *http.Request) { auth("Bearer " + secret)(r); r.Header.Set("Origin", "x") }, 403},
	} {
		_, h := handler()
		if w := send(h, "GET", "/topics", "", c.change); w.Code != c.want {
			t.Errorf("%s: %d, want %d", name, w.Code, c.want)
		}
	}
}

func TestWithoutATokenNoOtherMachineGetsIn(t *testing.T) {
	h := Handler(topics.New(time.Now), func() string { return "" }, func() {})
	w := send(h, "GET", "/topics", "", func(r *http.Request) {
		r.RemoteAddr = "10.0.0.33:5000"
		r.Header.Set("Authorization", "Bearer ")
	})
	if w.Code != 403 {
		t.Errorf("got %d", w.Code)
	}
}

func TestOnlyThisComputerCanOpenTheApp(t *testing.T) {
	shown := 0
	h := Handler(topics.New(time.Now), func() string { return secret }, func() { shown++ })
	if w := send(h, "POST", "/show", "", nil); w.Code != 204 || shown != 1 {
		t.Errorf("here: %d, shown %d times", w.Code, shown)
	}
	w := send(h, "POST", "/show", "", func(r *http.Request) {
		r.RemoteAddr = "10.0.0.33:5000"
		r.Header.Set("Authorization", "Bearer "+secret)
	})
	if w.Code != 403 || shown != 1 {
		t.Errorf("other machine: %d, shown %d times", w.Code, shown)
	}
}

func TestShowReachesARunningApp(t *testing.T) {
	shown := make(chan bool, 1)
	s := &Server{Handler: Handler(topics.New(time.Now), func() string { return "" }, func() { shown <- true })}
	defer s.Close()
	port := freePort(t)
	if Show(port) {
		t.Error("nothing runs there")
	}
	if err := s.Listen(port, false); err != nil || !Show(port) || len(shown) != 1 {
		t.Errorf("%v, shown %d times", err, len(shown))
	}
}

func TestCommandsOnlyFromThisComputer(t *testing.T) {
	remote := func(r *http.Request) {
		r.RemoteAddr = "10.0.0.33:5000"
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	for _, body := range []string{`{"text":"x","run":"open -a Notes"}`, `{"text":"x","items":[{"text":"a"},{"text":"b","run":"true"}]}`,
		`{"text":"x","url":"https://x.test","actions":[{"name":"a","run":"true"}]}`,
		`{"text":"x","items":[{"text":"a","url":"https://x.test","actions":[{"name":"a","run":"true"}]}]}`} {
		s, h := handler()
		if w := send(h, "PUT", "/topics/a", body, remote); w.Code != 403 || !strings.Contains(w.Body.String(), "command") || len(s.Views()) != 0 {
			t.Errorf("other machine: %d %s", w.Code, w.Body)
		}
		if w := send(h, "PUT", "/topics/a", body, nil); w.Code != 204 || !s.Views()[0].HasCommand() {
			t.Errorf("here: %d %s", w.Code, w.Body)
		}
		if w := send(h, "GET", "/topics", "", nil); !strings.Contains(w.Body.String(), `"run"`) {
			t.Errorf("list here: %s", w.Body)
		}
		// A command can hold a password, and the way to other machines is not encrypted.
		if w := send(h, "GET", "/topics", "", remote); w.Code != 200 || strings.Contains(w.Body.String(), `"run"`) {
			t.Errorf("list for another machine: %s", w.Body)
		}
		if w := send(h, "GET", "/topics", "", nil); !strings.Contains(w.Body.String(), `"run"`) {
			t.Errorf("that must not take them away here: %s", w.Body)
		}
	}
}

func TestToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x", "token")
	first, err := Token(path)
	if err != nil || len(first) < 20 {
		t.Fatalf("%q, %v", first, err)
	}
	if again, _ := Token(path); again != first {
		t.Error("a second read made another token")
	}
	replaced, err := ReplaceToken(path)
	if now, _ := Token(path); err != nil || replaced == first || now != replaced {
		t.Errorf("replaced %q by %q, read %q, %v", first, replaced, now, err)
	}
	os.WriteFile(path, []byte("\n"), 0o600)
	if filled, _ := Token(path); len(filled) < 20 {
		t.Errorf("an empty file gave the token %q", filled)
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestServerMovesToAnotherPort(t *testing.T) {
	_, h := handler()
	s := &Server{Handler: h}
	defer s.Close()
	one, two := freePort(t), freePort(t)
	if err := s.Listen(one, false); err != nil || !Running(one) {
		t.Fatalf("first port: %v, running %v", err, Running(one))
	}
	if err := s.Listen(two, false); err != nil || !Running(two) || Running(one) {
		t.Errorf("after moving: %v, new %v, old %v", err, Running(two), Running(one))
	}
	if err := s.Listen(two, true); err != nil || !Running(two) { // same port, other address
		t.Errorf("opening to the network: %v", err)
	}
}

func TestATakenPortKeepsTheOldOne(t *testing.T) {
	_, h := handler()
	s := &Server{Handler: h}
	defer s.Close()
	mine := freePort(t)
	if err := s.Listen(mine, false); err != nil {
		t.Fatal(err)
	}
	other, _ := net.Listen("tcp", "127.0.0.1:0")
	defer other.Close()
	taken := other.Addr().(*net.TCPAddr).Port
	if err := s.Listen(taken, false); err == nil || !strings.Contains(err.Error(), "used by another program") {
		t.Errorf("error: %v", err)
	}
	if !Running(mine) {
		t.Error("the old port stopped working")
	}
	if Running(taken) {
		t.Error("another program was taken for chyron")
	}
}

func TestWhyAPortIsNotOpen(t *testing.T) {
	_, h := handler()
	s := &Server{Handler: h}
	defer s.Close()
	if err := s.Listen(70000, false); err == nil || strings.Contains(err.Error(), "used") || !strings.Contains(err.Error(), "can't be opened") {
		t.Errorf("an impossible port: %v", err)
	}
	if s.Listening() {
		t.Error("listening after a failure")
	}
	if err := s.Listen(freePort(t), false); err != nil || !s.Listening() {
		t.Errorf("%v, listening %v", err, s.Listening())
	}
}
