package pp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// ExportSelection is returned by the scoped planner after validating the query,
// scanning matching sources and applying its ordinary stable sort and paging.
// Revision must bind ordered matching membership, source revisions and settings.
type ExportSelection struct {
	Page, All             []ExportRow
	Description, Revision string
	WholeProject          bool
}

// ExportReview is mounted at the project export route behind the local UI
// middleware. Check must validate Host on both methods and provenance and CSRF
// on POST. Select receives only planner query fields; errors carry HTTP status.
type ExportReview struct {
	Key    []byte
	Token  func(*http.Request) string
	Check  func(*http.Request, string) bool
	Select func(*http.Request, url.Values) (ExportSelection, int, error)
}

var reviewTemplate = template.Must(template.New("review").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Export plan</title></head><body><main><h1>Export plan</h1><p>{{.Description}}</p><form method="post" action="{{.Action}}"><input type="hidden" name="filters" value="{{.Filters}}"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="review" value="{{.Review}}"><fieldset><legend>Scope</legend><label><input type="radio" name="scope" value="page" checked>Current page ({{len .Page}} tasks)</label><label><input type="radio" name="scope" value="all">All matching pages ({{len .All}} tasks{{if .WholeProject}}, whole project{{end}})</label></fieldset><fieldset><legend>Fields</legend><p>Task titles and status names are always included.</p><label><input type="checkbox" name="scheduled" value="yes">Scheduled dates</label><label><input type="checkbox" name="deadline" value="yes">Deadlines</label><label><input type="checkbox" name="group" value="yes">Group by zettel title</label></fieldset><p>Titles and status names are copied verbatim and may identify people or contain private information. Review the file before forwarding. Forwarded copies cannot be recalled.</p><button>Download HTML</button> <a href="{{.Cancel}}">Cancel</a></form></main></body></html>`))

func (s ExportReview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	fail := func(n int) { http.Error(w, http.StatusText(n), n) }
	post := r.Method == "POST"
	if !post && r.Method != "GET" {
		w.Header().Set("Allow", "GET, POST")
		fail(405)
		return
	}
	var f url.Values
	if post {
		m, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || m != "application/x-www-form-urlencoded" {
			fail(415)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if e = r.ParseForm(); e != nil {
			var large *http.MaxBytesError
			if errors.As(e, &large) {
				fail(413)
			} else {
				fail(400)
			}
			return
		}
		if len(r.PostForm.Encode()) > 16<<10 {
			fail(413)
			return
		}
		f = r.PostForm
		for k, v := range f {
			if len(v) != 1 {
				fail(422)
				return
			}
			switch k {
			case "csrf", "scope", "review", "filters":
			case "group", "scheduled", "deadline":
				if v[0] != "yes" {
					fail(422)
					return
				}
			default:
				fail(422)
				return
			}
		}
		if f.Get("scope") != "page" && f.Get("scope") != "all" {
			fail(422)
			return
		}
	}
	if !s.Check(r, f.Get("csrf")) {
		fail(403)
		return
	}
	raw := r.URL.RawQuery
	if post {
		raw = f.Get("filters")
	}
	q, e := url.ParseQuery(raw)
	if e != nil {
		fail(400)
		return
	}
	for _, v := range q {
		if len(v) != 1 {
			fail(422)
			return
		}
	}
	sel, status, e := s.Select(r, q)
	if e != nil {
		fail(status)
		return
	}
	if len(s.Key) < 32 {
		fail(500)
		return
	}
	mac := hmac.New(sha256.New, s.Key)
	io.WriteString(mac, r.URL.EscapedPath()+"\x00"+q.Encode()+"\x00"+sel.Revision)
	review := hex.EncodeToString(mac.Sum(nil))
	if !post {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = reviewTemplate.Execute(w, struct {
			ExportSelection
			Token, Review, Cancel, Action, Filters string
		}{sel, s.Token(r), review, strings.TrimSuffix(r.URL.Path, "/export") + "?" + q.Encode(), r.URL.Path, q.Encode()})
		return
	}
	if !hmac.Equal([]byte(review), []byte(f.Get("review"))) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(409)
		fmt.Fprintf(w, `<p>Selection changed. <a href="%s">Refresh export options</a>.</p>`, template.HTMLEscapeString(r.URL.Path+"?"+q.Encode()))
		return
	}
	rows := sel.Page
	if f.Get("scope") == "all" {
		rows = sel.All
	}
	if len(rows) > 10000 {
		http.Error(w, "Narrow the export scope", 413)
		return
	}
	out := append([]ExportRow(nil), rows...)
	for i := range out {
		if f.Get("scheduled") == "" {
			out[i].Scheduled = ""
		}
		if f.Get("deadline") == "" {
			out[i].Deadline = ""
		}
	}
	if e := WriteSnapshot(r.Context(), w, out, f.Get("group") == "yes"); e != nil {
		if errors.Is(e, ErrExportLimit) {
			http.Error(w, "Narrow the export scope", 413)
		} else if w.Header().Get("Content-Disposition") == "" {
			fail(500)
		}
	}
}
