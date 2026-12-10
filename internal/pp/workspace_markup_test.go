package pp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A successful HTTP status alone does not detect an html/template evaluation
// error after headers have been written. Check the view content and final tag.
func TestWorkspaceCompleteMarkup(t *testing.T) {
	h := NewPlanner(plannerFixture{}, func() time.Time { return time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC) })
	for view, want := range map[string][]string{
		"grid":     {"Task grid", "<th>Assignee</th>"},
		"board":    {"Status board", `class="lane"`, `class="card"`},
		"timeline": {"Timeline by day", `class="bar"`, `class="diamond"`, "2026-06-08"},
		"agenda":   {"<h3>2026-06-02</h3>", "09:00"},
		"list":     {"Task list", "Deadline:"},
	} {
		t.Run(view, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/projects/p?view="+view, nil))
			body := w.Body.String()
			for _, text := range append(want, `href="/projects/p/zettels/z/tasks/t/edit"`, `aria-current="page"`, "</body></html>") {
				if !strings.Contains(body, text) {
					t.Errorf("missing %q", text)
				}
			}
			if strings.Contains(body, ` style="`) {
				t.Error("unexpected inline style")
			}
		})
	}
}
