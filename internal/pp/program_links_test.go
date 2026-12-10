package pp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProgramLinksModuleServed(t *testing.T) {
	w := httptest.NewRecorder()
	NewPlanner(nil, time.Now).ServeHTTP(w, httptest.NewRequest("GET", "/static/program-links.js", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") || w.Body.String() != string(programLinksScript) {
		t.Fatalf("module response: %d %s", w.Code, w.Header())
	}
}

func TestProgramCablePredecessorsExcludeAmbiguous(t *testing.T) {
	row := ProgramRow{Task: PlannerTask{Predecessors: []string{"duplicate", "missing", "unique"}}}
	programHandoffs(&row, map[string][]ProgramRow{"duplicate": {{}, {}}, "unique": {{}}})
	if len(row.CablePredecessors) != 1 || row.CablePredecessors[0] != "unique" {
		t.Fatalf("cable predecessors: %v", row.CablePredecessors)
	}
}
