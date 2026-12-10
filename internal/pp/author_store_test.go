package pp

import (
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

type authorMemory struct {
	store.Document
	writes int
	err    error
}

func (m *authorMemory) Files(string) ([]store.File, error)          { return nil, m.err }
func (m *authorMemory) Read(string, string) (store.Document, error) { return m.Document, m.err }
func (m *authorMemory) Replace(_, _, _ string, b []byte) (store.Result, error) {
	m.writes++
	m.Bytes = b
	return store.Result{}, m.err
}
func (m *authorMemory) CreateZettel(_, title string) (store.Result, error) {
	if title == "" {
		return store.Result{}, store.ErrInvalid
	}
	m.writes++
	return store.Result{FileID: "created"}, m.err
}
func TestProgramSchedulingEditor(t *testing.T) {
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"TODO"}
	before := "TODO: one @s:2026-03-01 @d:2026-05-01 #release"
	m := &authorMemory{Document: store.Document{Bytes: []byte(before), Revision: "rev"}}
	a := NewAuthorBackend(m, cfg)
	r := httptest.NewRequest("GET", "/?from=program", nil)
	r.SetPathValue("p", "p")
	r.SetPathValue("z", "z")
	r.SetPathValue("t", AuthorTaskID("z", "rev", 1, before))
	f, status := a.OpenAuthor(r, "edit-task")
	if status != 200 || f.ScheduledStart != "2026-03-01" || f.ChangeScheduled || f.ProgramURL != "/projects/p?view=program" || !strings.HasSuffix(f.Preview, "?from=program") || m.writes != 0 {
		t.Fatalf("open: %+v, status %d, writes %d", f, status, m.writes)
	}
	r.Method = "POST"
	r.PostForm = url.Values{"revision": {"rev"}, "title": {f.Title}, "status": {f.Status}, "change_scheduled": {"1"}, "scheduled_start": {"2026-04-01"}}
	want := strings.Replace(before, "2026-03-01", "2026-04-01", 1)
	preview, status, _ := a.SubmitAuthor(r, "preview-task")
	if status != 200 || preview.Draft != want || m.writes != 0 {
		t.Fatalf("preview: %+v, writes %d", preview, m.writes)
	}
	_, status, dest := a.SubmitAuthor(r, "save-task")
	if status != 303 || dest != f.ProgramURL || string(m.Bytes) != want || m.writes != 1 {
		t.Fatalf("save: %d %q %q", status, dest, m.Bytes)
	}
}

func TestAuthorStore(t *testing.T) {
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"TODO"}
	cfg.Todo.Completed = []string{"DONE"}
	m := new(authorMemory)
	m.Revision = "rev"
	a := NewAuthorBackend(m, cfg).(*authorService)
	r := httptest.NewRequest("POST", "/", nil)
	r.SetPathValue("p", "p")
	r.SetPathValue("z", "z")
	v := url.Values{}
	r.PostForm = v
	open := func(op string, n int) AuthorForm {
		t.Helper()
		f, s := a.OpenAuthor(r, op)
		if s != n {
			t.Fatalf("%s: %d %+v", op, s, f)
		}
		return f
	}
	post := func(op string, n int) AuthorForm {
		t.Helper()
		f, s, _ := a.SubmitAuthor(r, op)
		if s != n {
			t.Fatalf("%s: expected %d got %d %+v", op, n, s, f)
		}
		return f
	}
	for i := range 1024 {
		a.tickets[strconv.Itoa(i)] = ""
	}
	f := open("new-zettel", 200)
	post("create-zettel", 409)
	v.Set("nonce", f.Nonce)
	post("create-zettel", 422)
	v.Set("title", "note")
	post("create-zettel", 303)
	post("create-zettel", 303)
	if m.writes != 1 {
		t.Fatal("duplicate create")
	}
	m.err = store.ErrNotFound
	open("edit-source", 404)
	post("save-source", 404)
	m.err = nil
	m.Bytes = []byte("# note\r\n")
	open("edit-source", 200)
	v.Set("source", "# draft\r\n\r\n")
	if post("save-source", 409).Draft != v.Get("source") {
		t.Fatal("lost stale draft")
	}
	v.Set("revision", "rev")
	post("preview-source", 200)
	post("save-source", 303)
	if string(m.Bytes) != v.Get("source") {
		t.Fatal("lost CRLF")
	}
	m.Bytes = append(m.Bytes, '\n')
	post("save-source", 422)
	m.Bytes = nil
	v.Set("source", strings.Repeat("x", store.MaxBytes+1))
	post("preview-source", 413)
	m.Bytes = []byte("# note")
	open("new-task", 200)
	v.Set("title", "one\ntwo")
	v.Set("status", "TODO")
	post("create-task", 422)
	v.Set("title", "one")
	v.Set("deadline_end", "impossible")
	post("preview-new-task", 422)
	v.Set("deadline_end", "2026-01-01")
	post("preview-new-task", 422)
	v.Set("deadline_start", "2025-12-30")
	post("create-task", 303)
	if string(m.Bytes) != "# note\nTODO: one @d:2025-12-30..2026-01-01\n" {
		t.Fatal(string(m.Bytes))
	}
	raw := "TODO: one @s:2025-01-01 @d:2026-03-01"
	m.Bytes = []byte("# note\r\n" + raw + "\r\n  - TODO: child\r\n")
	r.SetPathValue("t", "wrong")
	post("save-task", 409)
	r.SetPathValue("t", AuthorTaskID("z", "rev", 2, raw+"\r"))
	open("edit-task", 200)
	v.Set("status", "DONE")
	post("save-task", 409)
	v.Set("status", "TODO")
	v.Set("title", "two")
	v.Set("change_scheduled", "1")
	post("save-task", 303)
	if string(m.Bytes) != "# note\r\nTODO: two @d:2026-03-01\r\n  - TODO: child\r\n" {
		t.Fatal(string(m.Bytes))
	}
	r.SetPathValue("t", AuthorTaskID("z", "rev", 3, "  - TODO: child\r"))
	v.Set("status", "DONE")
	v.Set("title", "child")
	post("save-task", 303)

	m.err = store.ErrInvalid
	open("edit-source", 422)
	m.err = nil
	r.SetPathValue("t", "")
	post("create-task", 303)
	for _, c := range []struct {
		source, oldTitle, status string
		change                   bool
	}{
		{"TODO: one\n" + strings.Repeat("a", store.MaxBytes+3), "one", "DONE", false}, {"text", "one", "DONE", false}, {"TODO: one one", "one", "TODO", false}, {"TODO: x", "TODO", "TODO", false}, {"TODO: one @s:2026-01-01 @s:2027-01-01", "one", "TODO", true}} {
		f := AuthorForm{Title: "new", Status: c.status, Statuses: []string{"TODO", "DONE"}}
		if c.change {
			v.Set("change_scheduled", "1")
		}
		if _, err := a.patch(&f, store.Document{Bytes: []byte(c.source)}, 0, c.oldTitle, "TODO", r); err == nil {
			t.Fatal("expected ambiguous edit to fail")
		}
	}
}
