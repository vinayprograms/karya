package pp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
)

func TestBoardMove(t *testing.T) {
	const origin = "http://example.org"
	const parent = "TODO: [parent] Plan @custom:keep   #tag >> owner"
	const source = "# Project\r\n" + parent + "\r\n  - TODO: child @d:2026-01-01++1w\r\n"
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"TODO"}
	cfg.Todo.InProgress = []string{"DOING"}
	cfg.Todo.Completed = []string{"DONE"}
	cfg.Todo.Events = []string{"EVENT"}
	m := &authorMemory{Document: store.Document{Bytes: []byte(source), Revision: "rev"}}
	h := Guard(origin, NewPlanner(NewStoreReader(plannerDB{body: source}, cfg), time.Now, func(mux *http.ServeMux) { RegisterAuthorRoutes(mux, NewAuthorBackend(m, cfg)) }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", origin+"/projects/p?view=board", nil))
	body := w.Body.String()
	action := "/projects/p/zettels/z/tasks/" + AuthorTaskID("z", "rev", 2, parent) + "/move"
	token := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(body)
	if w.Code != 200 || len(token) != 2 || !strings.Contains(body, `action="`+action+`"`) || !strings.Contains(body, `name="revision" value="rev"`) {
		t.Fatal(w.Code, body)
	}
	form := regexp.MustCompile(`<form method="post"[^>]*class="board-move"[^>]*>.*?</form>`).FindString(body)
	if !strings.Contains(form, "<option>DOING</option>") || strings.Contains(form, "<option>EVENT</option>") {
		t.Fatal(form)
	}
	cookie := w.Result().Cookies()[0]
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest("GET", origin+action, nil))
	if get.Code != 405 {
		t.Fatal(get.Code)
	}
	for _, tc := range []struct {
		name, status, revision, csrf string
		readonly                     bool
		want                         int
	}{
		{"csrf", "DOING", "rev", "bad", false, 403}, {"readonly", "DOING", "rev", token[1], true, 403}, {"stale revision", "DOING", "old", token[1], false, 409}, {"stale id", "DOING", "rev", token[1], false, 409}, {"invalid", "other", "rev", token[1], false, 422}, {"event", "EVENT", "rev", token[1], false, 422}, {"recurring", "DONE", "rev", token[1], false, 422}, {"pending child", "DONE", "rev", token[1], false, 409}, {"move", "DOING", "rev", token[1], false, 303}} {
		t.Run(tc.name, func(t *testing.T) {
			m.ReadOnly = tc.readonly
			path := action
			if tc.name == "recurring" {
				path = strings.Replace(path, AuthorTaskID("z", "rev", 2, parent), AuthorTaskID("z", "rev", 3, "  - TODO: child @d:2026-01-01++1w"), 1)
			}
			if tc.name == "stale id" {
				path = strings.Replace(path, AuthorTaskID("z", "rev", 2, parent), "obsolete", 1)
			}
			v := url.Values{"status": {tc.status}, "revision": {tc.revision}, "csrf": {tc.csrf}, "source": {"untrusted"}, "title": {"untrusted"}, "change_metadata": {"1"}}
			r := httptest.NewRequest("POST", origin+path, strings.NewReader(v.Encode()))
			r.AddCookie(cookie)
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatal(w.Code, w.Body.String())
			}
			if tc.want == 303 {
				cleaned := regexp.MustCompile(`  \* LOG\(TODO -> DOING\): \d{4}-\d\d-\d\dT\d\d:\d\d\r\n`).ReplaceAllString(string(m.Bytes), "")
				if cleaned == string(m.Bytes) {
					t.Fatal("missing transition log", cleaned)
				}
				if w.Header().Get("Location") != "/projects/p?view=board" || m.writes != 1 || cleaned != strings.Replace(source, "TODO:", "DOING:", 1) {
					t.Fatal(w.Header(), string(m.Bytes))
				}
			} else if m.writes != 0 || string(m.Bytes) != source {
				t.Fatal("unexpected write")
			}
		})
	}
}

func TestBoardMoveFailureBoundaries(t *testing.T) {
	page := plannerPage{CSRF: "token", Project: PlannerProject{MoveStatuses: []string{"TODO"}}}
	row := plannerRow{PlannerTask: PlannerTask{Revision: "rev", Status: "TODO"}}
	if page.BoardMove(row) != nil {
		t.Fatal("offered move with no alternate status")
	}
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"TODO"}
	cfg.Todo.Completed = []string{"DONE"}
	m := &authorMemory{Document: store.Document{Revision: "rev", Bytes: []byte("TODO: untouched")}}
	a := NewAuthorBackend(m, cfg).(*authorService)
	if _, err := a.moveKeyword(m.Document, 0, "changed line", "TODO", "DONE"); err == nil {
		t.Fatal("accepted mismatched keyword")
	}
	r := httptest.NewRequest("POST", "/", nil)
	f := AuthorForm{Status: "TODO", Back: "/projects/p?view=board"}
	if _, code, dest := a.saveBoardMove(r, f, "rev", "DONE: untouched", 2, "DONE"); code != 422 || dest != "" || m.writes != 0 {
		t.Fatalf("invalid log line: %d %q writes=%d", code, dest, m.writes)
	}
	db := &boardConflictStore{authorMemory: m}
	a.db = db
	r.SetPathValue("t", AuthorTaskID("z", "rev", 1, "TODO: untouched"))
	r.SetPathValue("z", "z")
	r.PostForm = url.Values{"status": {"DONE"}, "revision": {"rev"}}
	if _, code, dest := a.SubmitAuthor(r, "move-task"); code != 409 || dest != "" || !db.attempted || string(m.Bytes) != "TODO: untouched" {
		t.Fatalf("write race: %d %q attempted=%v", code, dest, db.attempted)
	}
}

type boardConflictStore struct {
	*authorMemory
	attempted bool
}

func (s *boardConflictStore) Replace(_, _, _ string, _ []byte) (store.Result, error) {
	s.attempted = true
	return store.Result{}, store.ErrConflict
}
