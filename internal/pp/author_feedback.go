package pp

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type authorReceipt struct {
	scope, message string
	expires        time.Time
}

var receipts = struct {
	sync.Mutex
	m map[string]authorReceipt
}{m: map[string]authorReceipt{}}

func setAuthorNotice(w http.ResponseWriter, r *http.Request, dest, message string) {
	path, _, _ := strings.Cut(dest, "#")
	path, _, _ = strings.Cut(path, "?")
	key := random()
	receipts.Lock()
	defer receipts.Unlock()
	for k, v := range receipts.m {
		if time.Now().After(v.expires) {
			delete(receipts.m, k)
		}
	}
	if len(receipts.m) >= 1024 {
		clear(receipts.m)
	}
	receipts.m[key] = authorReceipt{CSRFToken(r) + ":" + path, message, time.Now().Add(time.Minute)}
	http.SetCookie(w, &http.Cookie{Name: "pp-result", Value: key, Path: path, MaxAge: 60, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
}
func takeAuthorNotice(w http.ResponseWriter, r *http.Request) string {
	c, e := r.Cookie("pp-result")
	if e != nil {
		return ""
	}
	receipts.Lock()
	defer receipts.Unlock()
	v := receipts.m[c.Value]
	if v.scope != CSRFToken(r)+":"+r.URL.Path || time.Now().After(v.expires) {
		return ""
	}
	delete(receipts.m, c.Value)
	http.SetCookie(w, &http.Cookie{Name: "pp-result", Path: r.URL.Path, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
	return v.message
}
func changedLine(before, after string) int {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b)-1)
}
func (f AuthorForm) Difference() string {
	if f.Latest == f.Draft {
		return "No textual differences."
	}
	i := changedLine(f.Latest, f.Draft)
	a, b := strings.Split(f.Latest, "\n"), strings.Split(f.Draft, "\n")
	i = min(i, len(a)-1, len(b)-1)
	return fmt.Sprintf("First difference at line %d. Latest: %s · Draft: %s", i+1, a[i], b[i])
}
