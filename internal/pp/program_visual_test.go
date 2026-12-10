package pp

import (
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
)

type programDemo struct{}

func (programDemo) Projects() ([]store.Project, error) {
	return []store.Project{{ID: "atlas", Name: "Atlas · ingestion migration"}}, nil
}
func (programDemo) Files(string) ([]store.File, error) {
	return []store.File{{ID: "discovery", Title: "Discovery and design"}, {ID: "delivery", Title: "Platform delivery"}, {ID: "release", Title: "Cutover and operations"}}, nil
}
func (d programDemo) Read(_, id string) (store.Document, error) {
	files, _ := d.Files("")
	for _, f := range files {
		if f.ID == id {
			b, e := os.ReadFile(filepath.Join("testdata", "release", "program", id+".md"))
			return store.Document{Bytes: b, Revision: "fixture"}, e
		}
	}
	return store.Document{}, fs.ErrNotExist
}

// Exercise the real Markdown reader, project handler, templates and stylesheet routes, without a listener.
func TestProgramVisualFixture(t *testing.T) {
	cfg := &config.Config{}
	cfg.Todo.Active = []string{"NEXT"}
	cfg.Todo.InProgress = []string{"ACTIVE"}
	cfg.Todo.Completed = []string{"DONE"}
	h := NewPlanner(NewStoreReader(programDemo{}, cfg), func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) })
	render := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	html := render("/projects/atlas")
	for _, want := range []string{"pg-scroll", "pg-warning", "pg-diamond", "pg-bracket", "Schedule retrospective", "Implement ingestion adapter"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, name := range []string{"planner.css", "program.css"} {
		link := `<link rel="stylesheet" href="/static/` + name + `">`
		if !strings.Contains(html, link) {
			t.Fatalf("missing stylesheet %s", name)
		}
		html = strings.Replace(html, link, "<style>"+render("/static/"+name)+"</style>", 1)
	}
	// A static preview must never poll the live refresh endpoint.
	html = strings.Replace(html, `<script defer src="/static/refresh.js" data-generation="0"></script>`, "", 1)
	html = strings.Replace(html, `<script src="/static/program-links.js" defer></script>`, `<script>`+render("/static/program-links.js")+`</script>`, 1)
	if strings.Contains(html, `src="/static/`) {
		t.Fatal("unexpected external asset in offline preview")
	}
	if dir := os.Getenv("PROGRAM_QA_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "program.html"), []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
