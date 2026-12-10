package pp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/vinayprograms/karya/internal/config"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const tailDevice = "tailscale0"

var tailRange = net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

type socketControl func(string, string, syscall.RawConn) error

var label = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
var invalid = errors.New("invalid pp port or HTTPS origin")

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}
func mapped(raw string) (string, error) {
	u, e := url.Parse(raw)
	if e != nil || !ascii(raw) || strings.ContainsAny(raw, "[]") || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#%") || (u.Path != "" && u.Path != "/") || strings.HasSuffix(u.Host, ":") || len(u.Hostname()) > 253 {
		return "", invalid
	}
	h := strings.ToLower(u.Hostname())
	for _, s := range strings.Split(h, ".") {
		if !label.MatchString(s) {
			return "", invalid
		}
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
			return "", invalid
		}
		if n != 443 {
			h += ":" + p
		}
	}
	return "https://" + h, nil
}
func Listen(c config.PP) (net.Listener, string, error) {
	return listen(c, net.InterfaceByName, (*net.Interface).Addrs, (*net.ListenConfig).Listen, deviceControl)
}

func listen(c config.PP, lookup func(string) (*net.Interface, error), addresses func(*net.Interface) ([]net.Addr, error), open func(*net.ListenConfig, context.Context, string, string) (net.Listener, error), control socketControl) (net.Listener, string, error) {
	if c.Port < 0 || c.Port > 65535 || c.Port == 0 && c.Origin != "" {
		return nil, "", invalid
	}
	o := c.Origin
	if o != "" {
		var e error
		o, e = mapped(o)
		if e != nil {
			return nil, "", e
		}
	}
	host := "127.0.0.1"
	var lc net.ListenConfig
	if c.Tailscale {
		if control == nil {
			return nil, "", errors.New("tailscale listener requires Linux device binding")
		}
		iface, err := lookup(tailDevice)
		if err != nil {
			return nil, "", err
		}
		addrs, err := addresses(iface)
		if err != nil {
			return nil, "", err
		}
		host = ""
		for _, addr := range addrs {
			if n, ok := addr.(*net.IPNet); ok && tailRange.Contains(n.IP) {
				host = n.IP.String()
				break
			}
		}
		if host == "" {
			return nil, "", errors.New("tailscale0 has no address in 100.64.0.0/10")
		}
		lc.Control = control
	}
	l, e := open(&lc, context.Background(), "tcp4", net.JoinHostPort(host, strconv.Itoa(c.Port)))
	if e != nil {
		return nil, "", e
	}
	if o == "" {
		o = "http://" + l.Addr().String()
	}
	return l, o, nil
}
func Server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
}

type tokenKey struct{}

// CSRFToken supplies the hidden csrf field for forms, including preview responses.
func CSRFToken(r *http.Request) string { s, _ := r.Context().Value(tokenKey{}).(string); return s }
func random() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

const csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'"

func Guard(origin string, next http.Handler) http.Handler {
	secret := []byte(random())
	secure := strings.HasPrefix(origin, "https://")
	host := strings.SplitN(origin, "://", 2)[1]
	name := "pp-nonce"
	if secure {
		name = "__Host-pp-nonce"
	}
	slots := make(chan struct{}, 4)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Native HTML forms need same-origin provenance; no-referrer causes Chromium
		// to send Origin: null. Never send a referrer to another origin.
		for k, v := range map[string]string{"Content-Security-Policy": csp, "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin"} {
			w.Header().Set(k, v)
		}
		deny := func(n int) { http.Error(w, http.StatusText(n), n) }
		if !strings.EqualFold(host, r.Host) || !ascii(r.Host) {
			deny(403)
			return
		}
		for _, v := range r.Header.Values("Sec-Fetch-Site") {
			if v != "none" && v != "same-origin" && v != "same-site" {
				deny(403)
				return
			}
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.URL.RawPath != "" {
			deny(400)
			return
		}
		for k, vals := range query {
			if !utf8.ValidString(k) || len(vals) != 1 || !utf8.ValidString(vals[0]) || utf8.RuneCountInString(vals[0]) > 256 || k == "csrf" {
				deny(400)
				return
			}
		}
		if r.Method != "GET" && r.Method != "POST" {
			w.Header().Set("Allow", "GET, POST")
			deny(405)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			deny(429)
			return
		}
		post := r.Method == "POST"
		cookies := r.CookiesNamed(name)
		nonce := ""
		if len(cookies) == 1 {
			b, e := base64.RawURLEncoding.Strict().DecodeString(cookies[0].Value)
			if e == nil && len(b) == 32 && len(cookies[0].Value) == 43 {
				nonce = cookies[0].Value
			}
		}
		if nonce == "" && !post {
			nonce = random()
			http.SetCookie(w, &http.Cookie{Name: name, Value: nonce, Path: "/", Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		m := hmac.New(sha256.New, secret)
		io.WriteString(m, origin+"\x00"+nonce)
		token := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
		if post {
			if !provenance(r, origin) || nonce == "" {
				deny(403)
				return
			}
			typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if typ != "application/x-www-form-urlencoded" || e != nil {
				deny(415)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
			if e = r.ParseForm(); e != nil {
				var large *http.MaxBytesError
				if errors.As(e, &large) {
					deny(413)
				} else {
					deny(400)
				}
				return
			}
			for k, v := range r.PostForm {
				if len(v) != 1 || !utf8.ValidString(k) || !utf8.ValidString(v[0]) {
					deny(400)
					return
				}
			}
			if r.URL.RawQuery != "" || !hmac.Equal([]byte(token), []byte(r.PostForm.Get("csrf"))) {
				http.Error(w, "Return to your draft and open a fresh editor before retrying.", 403)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tokenKey{}, token)))
	})
}
func provenance(r *http.Request, origin string) bool {
	if vs := r.Header.Values("Origin"); len(vs) > 0 {
		return len(vs) == 1 && vs[0] == origin
	}
	vs := r.Header.Values("Referer")
	if len(vs) != 1 {
		return false
	}
	u, e := url.Parse(vs[0])
	return e == nil && u.User == nil && u.Scheme+"://"+u.Host == origin
}
