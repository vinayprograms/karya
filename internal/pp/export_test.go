package pp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSnapshot(t *testing.T) {
	rows := []ExportRow{{Title: `<script>https://secret.invalid/</script>`, Status: `A&B`, Scheduled: "2030-03-01", Deadline: "2030-03-02", GroupTitle: `<private>`, GroupKey: 1}, {Title: "second", Status: "done", GroupTitle: "<private>", GroupKey: 2}}
	for _, grouped := range []bool{false, true} {
		w := httptest.NewRecorder()
		if e := WriteSnapshot(context.Background(), w, rows, grouped); e != nil {
			t.Fatal(e)
		}
		body := w.Body.String()
		for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Content-Disposition": `attachment; filename="plan.html"`, "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer"} {
			if w.Header().Get(k) != v {
				t.Errorf("%s: %s", k, w.Header().Get(k))
			}
		}
		if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") || strings.Count(body, "second") != 2 {
			t.Fatal(body)
		}
		css := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindStringSubmatch(body)[1]
		sum := sha256.Sum256([]byte(css))
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), base64.StdEncoding.EncodeToString(sum[:])) {
			t.Fatal("CSP hash mismatch")
		}
		if strings.Index(body, "Content-Security-Policy") > strings.Index(body, "<style>") {
			t.Fatal("late CSP")
		}
		again := httptest.NewRecorder()
		WriteSnapshot(context.Background(), again, rows, grouped)
		if again.Body.String() != body {
			t.Fatal("nondeterminism")
		}
	}
	for _, tt := range []struct {
		name   string
		rows   []ExportRow
		cancel bool
	}{{"row limit", make([]ExportRow, 10001), false}, {"encoded limit", []ExportRow{{Title: strings.Repeat("<", 2<<20)}}, false}, {"cancel", rows, true}} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancel {
				cancel()
			}
			w := httptest.NewRecorder()
			if WriteSnapshot(ctx, w, tt.rows, false) == nil || w.Body.Len() != 0 || w.Header().Get("Content-Disposition") != "" {
				t.Fatal("partial success")
			}
		})
	}
	w := httptest.NewRecorder()
	WriteSnapshot(context.Background(), w, nil, false)
	if !strings.Contains(w.Body.String(), "No tasks match") {
		t.Fatal(w.Body.String())
	}
}
func TestReview(t *testing.T) {
	revision := "one"
	sel := ExportSelection{Page: []ExportRow{{Title: "selected", Status: "custom", Scheduled: "schedule-canary", Deadline: "deadline-canary"}}, All: []ExportRow{{Title: "selected", Status: "custom"}, {Title: "offpage-canary", Status: "custom"}}}
	h := ExportReview{Key: []byte(strings.Repeat("k", 32)), Token: func(*http.Request) string { return "secret" }, Check: func(r *http.Request, s string) bool { return r.Method == "GET" || s == "secret" }, Select: func(*http.Request, url.Values) (ExportSelection, int, error) {
		sel.Revision = revision
		return sel, 200, nil
	}}
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest("GET", "/projects/opaque/export", nil))
	if get.Header().Get("Content-Disposition") != "" || !strings.Contains(get.Body.String(), "Current page (1 tasks)") {
		t.Fatal(get.Body.String())
	}
	review := html.UnescapeString(regexp.MustCompile(`name="review" value="([^"]+)"`).FindStringSubmatch(get.Body.String())[1])
	base := url.Values{"csrf": {"secret"}, "scope": {"page"}, "review": {review}, "filters": {""}}
	for _, tt := range []struct {
		name  string
		scope string
		opt   string
		code  int
	}{{"default", "page", "", 200}, {"all", "all", "", 200}, {"scheduled", "page", "scheduled", 200}, {"deadline", "page", "deadline", 200}, {"group", "page", "group", 200}, {"missing", "", "", 422}, {"invalid", "project", "", 422}} {
		t.Run(tt.name, func(t *testing.T) {
			v := url.Values{}
			for k, x := range base {
				v[k] = append([]string(nil), x...)
			}
			v.Set("scope", tt.scope)
			if tt.opt != "" {
				v.Set(tt.opt, "yes")
			}
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/projects/opaque/export", strings.NewReader(v.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			h.ServeHTTP(w, r)
			if w.Code != tt.code {
				t.Fatal(w.Code, w.Body.String())
			}
			if tt.code == 200 {
				b := w.Body.String()
				if strings.Contains(b, "offpage-canary") != (tt.scope == "all") {
					t.Fatal("scope")
				}
				if strings.Contains(b, "schedule-canary") != (tt.opt == "scheduled") {
					t.Fatal("scheduled disclosure")
				}
				if strings.Contains(b, "deadline-canary") != (tt.opt == "deadline") {
					t.Fatal("deadline disclosure")
				}
				if strings.Contains(b, "secret") || strings.Contains(b, "opaque") {
					t.Fatal("secret leaked")
				}
			}
		})
	}
	for _, tt := range []struct {
		name, method, body, media string
		code                      int
	}{{"method", "PUT", "", "", 405}, {"media", "POST", base.Encode(), "text/plain", 415}, {"duplicate", "POST", base.Encode() + "&scope=page", "application/x-www-form-urlencoded", 422}, {"unknown", "POST", base.Encode() + "&extra=yes", "application/x-www-form-urlencoded", 422}, {"checkbox", "POST", base.Encode() + "&group=no", "application/x-www-form-urlencoded", 422}, {"token", "POST", strings.Replace(base.Encode(), "secret", "wrong", 1), "application/x-www-form-urlencoded", 403}, {"malformed", "POST", "%", "application/x-www-form-urlencoded", 400}, {"limit", "POST", strings.Repeat("a", 17000), "application/x-www-form-urlencoded", 413}} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tt.method, "/projects/p/export", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.media)
			h.ServeHTTP(w, r)
			if w.Code != tt.code || w.Header().Get("Content-Disposition") != "" {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	revision = "two"
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/projects/opaque/export", strings.NewReader(base.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h.ServeHTTP(w, r)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Refresh export options") {
		t.Fatal(w.Code)
	}
}

type exportReader struct{ project PlannerProject }

func (e exportReader) Projects() ([]PlannerRef, error) { return nil, nil }
func (e exportReader) Project(string, time.Time, time.Time) (PlannerProject, error) {
	return e.project, nil
}
func (e exportReader) Document(string, string) (PlannerDocument, error) {
	return PlannerDocument{}, nil
}
func TestExportSelection(t *testing.T) {
	p := PlannerProject{}
	for i := 0; i < 55; i++ {
		p.Tasks = append(p.Tasks, PlannerTask{PlannerRef: PlannerRef{ID: fmt.Sprint(i), Title: fmt.Sprintf("task-%02d", i)}, Zettel: PlannerRef{ID: "z", Title: "same"}, Status: "custom", Occurrences: []PlannerOccurrence{{Day: "2030-01-01", Field: "scheduled"}, {Day: "2030-01-02", Field: "deadline"}}})
	}
	r := httptest.NewRequest("GET", "/", nil)
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	s, code, err := selectExport(r, exportReader{p}, now, url.Values{"view": {"list"}, "page": {"2"}})
	if err != nil || code != 200 || len(s.Page) != 5 || len(s.All) != 55 || s.Page[0].Title != "task-50" {
		t.Fatal(s, code, err)
	}
	s, _, err = selectExport(r, exportReader{p}, now, url.Values{})
	if err != nil || len(s.All) != 55 || len(s.Page) != 50 {
		t.Fatal("occurrences not deduplicated", len(s.All), len(s.Page), err)
	}
	for _, q := range []url.Values{{"page": {"999999999999999999999"}}, {"page": {"3"}, "view": {"list"}}, {"sort": {"wrong"}}, {"date": {"wrong"}}, {"search": {"private"}}, {"status": {"a\n"}}} {
		_, code, err = selectExport(r, exportReader{p}, now, q)
		if code != 422 || err == nil {
			t.Fatal(q, code, err)
		}
	}
	s, _, err = selectExport(r, exportReader{p}, now, url.Values{"status": {"missing"}})
	if err != nil || len(s.All) != 0 {
		t.Fatal(s, err)
	}
}

func TestExportBranches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := snapshotBuffer{ctx: ctx}
	if _, e := b.Write([]byte("x")); e == nil {
		t.Fatal("cancel ignored")
	}
	for _, s := range []string{"2030-01-01", "bad!!", ""} {
		got := exportDate(s)
		if s == "bad!!" && got != "Unrecognized date" {
			t.Fatal(got)
		}
	}
	reader := exportReader{}
	mux := http.NewServeMux()
	MountExport(reader, func() time.Time { return time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) })(mux)
	r := httptest.NewRequest("GET", "/projects/p/export", nil)
	r = r.WithContext(context.WithValue(r.Context(), tokenKey{}, "token"))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	for _, e := range []error{fs.ErrNotExist, errors.New("io")} {
		_, code, err := selectExport(httptest.NewRequest("GET", "/", nil), badExportReader{e}, time.Now(), nil)
		if err == nil || (code != 404 && code != 500) {
			t.Fatal(code)
		}
	}
	for _, tt := range []struct {
		name, query string
		key         int
		sel         ExportSelection
		status      int
		err         error
		want        int
	}{{"bad query", "%", 32, ExportSelection{}, 0, nil, 400}, {"duplicate query", "view=list&view=list", 32, ExportSelection{}, 0, nil, 422}, {"selection error", "", 32, ExportSelection{}, 404, fs.ErrNotExist, 404}, {"key", "", 1, ExportSelection{}, 200, nil, 500}, {"rows", "", 32, ExportSelection{Page: make([]ExportRow, 10001)}, 200, nil, 413}, {"output", "", 32, ExportSelection{Page: []ExportRow{{Title: strings.Repeat("<", 2<<20)}}}, 200, nil, 413}, {"cancel", "", 32, ExportSelection{Page: []ExportRow{{Title: "x"}}}, 200, nil, 500}, {"preparsed large", "", 32, ExportSelection{}, 200, nil, 413}} {
		t.Run(tt.name, func(t *testing.T) {
			h := ExportReview{Key: []byte(strings.Repeat("k", tt.key)), Token: func(*http.Request) string { return "token" }, Check: func(*http.Request, string) bool { return true }, Select: func(*http.Request, url.Values) (ExportSelection, int, error) { return tt.sel, tt.status, tt.err }}
			get := httptest.NewRecorder()
			h.ServeHTTP(get, httptest.NewRequest("GET", "/projects/p/export?"+tt.query, nil))
			if tt.want != 413 && tt.name != "cancel" {
				if get.Code != tt.want {
					t.Fatal(get.Code)
				}
				return
			}
			review := regexp.MustCompile(`name="review" value="([^"]+)"`).FindStringSubmatch(get.Body.String())[1]
			v := url.Values{"scope": {"page"}, "review": {review}}
			req := httptest.NewRequest("POST", "/projects/p/export", strings.NewReader(v.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tt.name == "cancel" {
				req = req.WithContext(ctx)
			}
			if tt.name == "preparsed large" {
				req.PostForm = url.Values{"x": {strings.Repeat("x", 17000)}}
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tt.want || res.Header().Get("Content-Disposition") != "" {
				t.Fatal(res.Code, res.Body.String())
			}
		})
	}
}

type badExportReader struct{ err error }

func (e badExportReader) Projects() ([]PlannerRef, error) { return nil, e.err }
func (e badExportReader) Project(string, time.Time, time.Time) (PlannerProject, error) {
	return PlannerProject{}, e.err
}
func (e badExportReader) Document(string, string) (PlannerDocument, error) {
	return PlannerDocument{}, e.err
}
