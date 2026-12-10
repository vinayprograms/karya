package pp

import (
	"bytes"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAuthorContract(t *testing.T) {
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"TODO"}
	parent := "TODO: parent"
	source := "# Note\r\n" + parent + "\r\n\r\n  - TODO: first\r\nTODO: sibling\r\n"
	m := &authorMemory{Document: store.Document{Bytes: []byte(source), Revision: "rev"}}
	a := NewAuthorBackend(m, cfg)
	r := httptest.NewRequest("POST", "/", nil)
	r.SetPathValue("p", "p")
	r.SetPathValue("z", "z")
	r.PostForm = url.Values{"status": {"TODO"}, "revision": {"rev"}, "title": {"second"}, "task_id": {"a1"}, "tags": {"red blue"}, "assignee": {"Bob"}, "dependencies": {"prior"}, "parent": {AuthorTaskID("z", "rev", 2, parent)}}
	f, n, dest := a.SubmitAuthor(r, "create-task")
	if n != 303 || f.Notice == "" || !strings.HasSuffix(dest, "#line-4") || !strings.Contains(string(m.Bytes), "first\r\n  - TODO: [a1] second ^prior #red #blue >> Bob\r\nTODO: sibling") {
		t.Fatalf("%+v %d %s %q", f, n, dest, m.Bytes)
	}
	r.SetPathValue("t", AuthorTaskID("z", "rev", 2, parent))
	r.PostForm.Set("title", "parent")
	r.PostForm.Set("change_scheduled", "1")
	r.PostForm.Set("scheduled_start", "2026-02-28")
	r.PostForm.Set("change_deadline", "1")
	f, n, _ = a.SubmitAuthor(r, "preview-task")
	var b bytes.Buffer
	if e := authorPage.Execute(&b, f); e != nil {
		t.Fatal(e)
	}
	if n != 200 || !strings.Contains(b.String(), `name="change_scheduled" value="1" checked`) || !strings.Contains(b.String(), `name="change_deadline" value="1" checked`) {
		t.Fatalf("%d %s", n, b.String())
	}
	r.SetPathValue("t", "")
	r.PostForm.Set("source", "# one\ntwo")
	m.Bytes = []byte("# one\rtwo")
	for _, op := range []string{"save-source", "preview-source"} {
		_, n, _ := a.SubmitAuthor(r, op)
		if n != 422 || string(m.Bytes) != "# one\rtwo" {
			t.Fatal(op, n)
		}
	}
	w := httptest.NewRecorder()
	setAuthorNotice(w, r, "/doc#line-1", "saved; warning")
	get := httptest.NewRequest("GET", "/doc", nil)
	get.AddCookie(w.Result().Cookies()[0])
	if takeAuthorNotice(w, get) != "saved; warning" || takeAuthorNotice(w, get) != "" {
		t.Fatal("receipt was lost or replayed")
	}
	f = AuthorForm{Latest: "same\nold", Draft: "same\nnew"}
	if !strings.Contains(f.Difference(), "line 2. Latest: old · Draft: new") {
		t.Fatal(f.Difference())
	}

	if (AuthorForm{}).Difference() != "No textual differences." {
		t.Fatal("identical diff")
	}
	if takeAuthorNotice(w, r) != "" {
		t.Fatal("missing cookie")
	}
	receipts.Lock()
	for i := range 1025 {
		receipts.m[strconv.Itoa(i)] = authorReceipt{expires: time.Now().Add(time.Hour)}
	}
	receipts.m["expired"] = authorReceipt{}
	receipts.Unlock()
	setAuthorNotice(w, r, "/doc", "saved")
	for _, f := range []AuthorForm{{Tags: "two\nlines"}, {TaskID: "bad!"}, {Dependencies: "bad!"}} {
		if _, err := f.newLine(); err == nil {
			t.Fatal(f)
		}
	}
	r.PostForm.Set("tags", "bad!")
	_, n, _ = a.SubmitAuthor(r, "create-task")
	if n != 422 {
		t.Fatal(n)
	}
	svc := a.(*authorService)
	for _, source := range []string{"TODO: first\nTODO: parent\n    commentary\n\nTODO: next", "TODO: first\nTODO: parent"} {
		out, err := svc.child(store.Document{Bytes: []byte(source)}, "z", AuthorTaskID("z", "", 2, parent), "TODO: added", "\n")
		if err != nil || !strings.Contains(out, "  - TODO: added") {
			t.Fatal(out, err)
		}
	}
	for _, source := range []string{"TODO: not the parent", strings.Repeat("a", store.MaxBytes+4)} {
		if _, err := svc.child(store.Document{Bytes: []byte(source)}, "z", "missing", "child", "\n"); err == nil {
			t.Fatal("unexpected parent")
		}
	}

	meta := AuthorForm{ChangeMetadata: true, TaskID: "new", Tags: "red blue", Assignee: "R", Dependencies: "q"}
	original := "  - TODO: [old] ok @d:2026-06-02 ^p #gray >> Sam"
	out, err := svc.metadata(original, meta)
	if err != nil || out != "  - TODO: [new] ok @d:2026-06-02 ^q #red #blue >> R" {
		t.Fatal(out, err)
	}
	for _, raw := range []string{"text", "TODO: ok #repeat #repeat", "TODO: ok #one #oneish", "TODO: ok>>Sam", "TODO: [id]attached"} {
		if _, err := svc.metadata(raw, meta); err == nil {
			t.Fatal(raw)
		}
	}
	meta.Tags = "invalid!"
	if _, err := svc.metadata(original, meta); err == nil {
		t.Fatal("invalid tag accepted")
	}
	meta.Tags = ""
	meta.Assignee = "Sam #extra"
	if _, err := svc.metadata(original, meta); err == nil {
		t.Fatal("ambiguous assignment accepted")
	}
	r.SetPathValue("t", AuthorTaskID("z", "rev", 1, original))
	m.Bytes = []byte(original)
	r.PostForm.Set("change_metadata", "1")
	_, n, _ = a.SubmitAuthor(r, "save-task")
	if n != 422 {
		t.Fatal(n)
	}

	cfg.Colors.AssigneeColor = "3"
	cfg.Colors.AssigneeBgColor = "#ffffff"
	mux := http.NewServeMux()
	RegisterAuthorRoutes(mux, a)
	cw := httptest.NewRecorder()
	mux.ServeHTTP(cw, httptest.NewRequest("GET", "/static/author.css", nil))
	if !strings.Contains(cw.Body.String(), ".assignee{background-color:") {
		t.Fatal("missing mapped assignment palette")
	}
}
