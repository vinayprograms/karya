package pp

import (
	"github.com/vinayprograms/karya/internal/config"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPPQueries(t *testing.T) {
	if ascii("K") {
		t.Fatal("non-ASCII authority")
	}
	h := Guard("https://pp.test", http.NotFoundHandler())
	for _, q := range []string{"a=%", "a=1&a=2", "csrf=private", "q=" + strings.Repeat("界", 257)} {
		r := httptest.NewRequest("GET", "https://pp.test/?"+q, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("got %d", w.Code)
		}
	}
}
func TestPPListener(t *testing.T) {
	for _, c := range []config.PP{{Port: -1}, {Port: 65536}, {Origin: "https://foo"}, {Port: 42, Origin: "http://foo"}, {Port: 42, Origin: "https://*.example"}, {Port: 42, Origin: "https://localhost:65536"}} {
		if _, _, e := Listen(c); e == nil {
			t.Fatal(c)
		}
	}
	for in, out := range map[string]string{"https://Foo:443/": "https://foo", "https://Foo:4431": "https://foo:4431"} {
		if s, e := mapped(in); s != out || e != nil {
			t.Fatal(s, e)
		}
	}
	l, o, e := Listen(config.PP{})
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	if o != "http://"+l.Addr().String() || l.Addr().(*net.TCPAddr).IP.String() != "127.0.0.1" {
		t.Fatal(o)
	}
	if _, _, e = Listen(config.PP{Port: l.Addr().(*net.TCPAddr).Port}); e == nil {
		t.Fatal("port already bound")
	}
	if Server(nil).MaxHeaderBytes != 16384 {
		t.Fatal("header limit")
	}
}
func TestPPGuard(t *testing.T) {
	for _, o := range []string{"http://127.0.0.1:8461", "https://pp.example"} {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, CSRFToken(r)) })
		h := Guard(o, next)
		call := func(method, body string, edit func(*http.Request), want int) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, o+"/", strings.NewReader(body))
			edit(r)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("want %d got %d", want, w.Code)
			}
			return w
		}
		noop := func(*http.Request) {}
		get := call("GET", "", noop, 200)
		cookie := get.Result().Cookies()[0]
		if !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure != strings.HasPrefix(o, "https:") {
			t.Fatal(cookie)
		}
		form := "csrf=" + get.Body.String()
		setup := func(r *http.Request) {
			r.AddCookie(cookie)
			r.Header.Set("Origin", o)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		post := func(body string, f func(*http.Request), status int) {
			call("POST", body, func(r *http.Request) { setup(r); f(r) }, status)
		}
		post(form, noop, 200)
		post(form, func(r *http.Request) { r.Header.Del("Origin"); r.Header.Set("Referer", o+"/form") }, 200)
		post(form, func(r *http.Request) { r.Header.Del("Origin") }, 403)
		post(form, func(r *http.Request) { r.Header.Set("Origin", "null") }, 403)
		post(form, func(r *http.Request) { r.AddCookie(cookie) }, 403)
		post(form, func(r *http.Request) { r.Header.Set("Content-Type", "multipart/form-data") }, 415)
		post("csrf=%", noop, 400)
		post(form+"&"+form, noop, 400)
		post(form+"x", noop, 403)
		post(form+strings.Repeat("0", 8<<20), noop, 413)
		call("GET", "", func(r *http.Request) { r.Host = "bad"; r.Header.Set("X-Forwarded-Host", o) }, 403)
		call("GET", "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403)
		call("OPTIONS", "", noop, 405)
		h = Guard(o, next)
		post(form, noop, 403)
	}
}
func TestPPBusy(t *testing.T) {
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	h := Guard("http://127.0.0.1:1", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { entered <- struct{}{}; <-release }))
	req := func() int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:1/", nil))
		return w.Code
	}
	defer close(release)
	for range 4 {
		go req()
		<-entered
	}
	if req() != 429 {
		t.Fatal("missing concurrency bound")
	}
}
