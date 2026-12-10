package pp

import (
	"github.com/vinayprograms/karya/internal/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAuthorHighlight(t *testing.T) {
	cfg := new(config.Config)
	cfg.Todo.Active = []string{"T+"}
	cfg.Todo.InProgress = []string{"W"}
	cfg.Todo.Completed = []string{"D"}
	cfg.Todo.Someday = []string{"S"}
	cfg.Todo.Events = []string{"E"}
	cfg.Todo.SpecialTags = []string{"wow"}
	source := "🙂 T+: W: S: E: [AB-123] #tag! #wow @s:2026-06-01..2026-06-04 @d:2026-05-31 @2027-01-01 >> person\n- D: title #wow @s:bad\nLOG(TODO -> DONE): yesterday\nLOG(due): now\nCLOCK: hello"
	spans := highlightAuthor(cfg, source, time.Date(2026, 6, 4, 0, 0, 0, 0, time.Local))
	var classes, full strings.Builder
	for _, s := range spans {
		full.WriteString(s.Text)
		if s.Class != "" {
			classes.WriteString(s.Class + " ")
		}
	}
	if full.String() != source || classes.String() != "active progress someday event issue tag special current past date assignee markdown complete history history history " {
		t.Fatalf("%+v", spans)
	}
	mux := http.NewServeMux()
	RegisterAuthorRoutes(mux, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/static/author.css", nil))
	if !strings.Contains(w.Body.String(), ".complete") {
		t.Fatal(w.Body.String())
	}
}
