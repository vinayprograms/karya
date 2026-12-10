package pp

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Exercise both network boundaries. The private DNS mapping is confined to the
// test client; it never alters host DNS or connects to a non-loopback address.
func TestDedicatedPlannerProxy(t *testing.T) {
	var logs bytes.Buffer
	proxy := httptest.NewUnstartedServer(nil)
	defer proxy.Close()
	authority := "example.com:" + strconv.Itoa(proxy.Listener.Addr().(*net.TCPAddr).Port)
	origin := "https://" + authority
	reserve, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := reserve.Addr().(*net.TCPAddr).Port
	reserve.Close()
	backend, canonical, e := Listen(config.PP{Port: port, Origin: origin})
	if e != nil {
		t.Fatal(e)
	}
	if canonical != origin {
		t.Fatal("incorrect mapped origin")
	}
	for _, l := range []net.Listener{backend, proxy.Listener} {
		if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
			t.Fatal("non-loopback listener")
		}
	}
	const privateQuery = "PRIVATE-QUERY-TEST"
	external := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Referer(), authority) || strings.Contains(r.Referer(), privateQuery) || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" || r.URL.Path == "/" && r.Referer() != "" {
			t.Error("cross-origin information disclosure")
		}
		io.WriteString(w, "external-ok")
	}))
	defer external.Close()
	const private = privateQuery
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-Host") != "" {
			t.Error("forwarding headers reached application")
		}
		if r.Method == "POST" {
			io.WriteString(w, "submitted")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<form method="post" action="/"><input type="hidden" name="csrf" value="%s"><button>Save</button></form><a href="%s">External</a>`, CSRFToken(r), external.URL)
	})
	srv := Server(Guard(canonical, app))
	srv.ErrorLog = log.New(&logs, "", 0)
	go srv.Serve(backend)
	defer srv.Close()
	dest, _ := url.Parse("http://" + backend.Addr().String())
	rp := &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) { p.SetURL(dest); p.Out.Host = p.In.Host }, ErrorLog: log.New(&logs, "", 0)}
	proxy.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != authority {
			http.Error(w, "Forbidden", 403)
			return
		}
		rp.ServeHTTP(w, r)
	})
	proxy.StartTLS()
	pool := x509.NewCertPool()
	pool.AddCert(proxy.Certificate())
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}, DialContext: func(ctx context.Context, n, a string) (net.Conn, error) {
		if a != authority {
			return nil, fmt.Errorf("unmapped address")
		}
		return (&net.Dialer{}).DialContext(ctx, n, proxy.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport}
	get := func(host string) (*http.Response, string) {
		r, _ := http.NewRequest("GET", origin+"/?q="+private, nil)
		r.Host = host
		r.Header.Set("Forwarded", "host=spoof")
		r.Header.Set("X-Forwarded-Host", authority)
		resp, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, e := io.ReadAll(resp.Body)
		if e != nil {
			t.Fatal(e)
		}
		return resp, string(b)
	}
	resp, body := get("wrong.test")
	if resp.StatusCode != 403 || strings.Contains(body, "csrf") || len(resp.Cookies()) != 0 {
		t.Fatal("proxy disclosed application response")
	}
	// The backend rejects an unexpected Host independently of the proxy.
	direct := http.Client{Transport: &http.Transport{Proxy: nil}}
	r, _ := http.NewRequest("GET", dest.String(), nil)
	r.Host = "wrong.test"
	r.Header.Set("X-Forwarded-Host", authority)
	dr, de := direct.Do(r)
	if de != nil {
		t.Fatal(de)
	}
	db, _ := io.ReadAll(dr.Body)
	dr.Body.Close()
	if dr.StatusCode != 403 || strings.Contains(string(db), "csrf") || len(dr.Cookies()) != 0 {
		t.Fatal("backend trusted forwarding header")
	}
	resp, body = get(authority)
	if resp.StatusCode != 200 || resp.Header.Get("Referrer-Policy") != "same-origin" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("invalid private response")
	}
	cs := resp.Cookies()
	if len(cs) != 1 || cs[0].Name != "__Host-pp-nonce" || !cs[0].Secure || !cs[0].HttpOnly || cs[0].Domain != "" || cs[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid HTTPS cookie scope")
	}
	token := strings.Split(strings.Split(body, `name="csrf" value="`)[1], `"`)[0]
	for _, provenance := range []string{origin, "null", "https://wrong.test"} {
		r, _ := http.NewRequest("POST", origin+"/", strings.NewReader(url.Values{"csrf": {token}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", provenance)
		r.AddCookie(cs[0])
		res, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		want := 403
		if provenance == origin {
			want = 200
		}
		if res.StatusCode != want {
			t.Fatal("invalid POST provenance result")
		}
		if strings.Contains(string(b), token) || strings.Contains(string(b), cs[0].Value) || strings.Contains(string(b), private) {
			t.Fatal("response leaked private data")
		}
	}
	if os.Getenv("PP_PROXY_BROWSER") == "1" {
		cmd := exec.Command("node", "testdata/release/proxy.cjs", origin)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("browser probe: %v: %s", e, out)
		} else {
			t.Log(strings.TrimSpace(string(out)))
		}
	}
	if logs.Len() != 0 {
		t.Fatal("unexpected request logging")
	}
}
