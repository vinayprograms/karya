package pp

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type plannerFixture struct {
	err   error
	empty bool
}

func (f plannerFixture) Projects() ([]PlannerRef, error) { return []PlannerRef{{"p", "Garden"}}, f.err }
func (f plannerFixture) Document(p, z string) (PlannerDocument, error) {
	return PlannerDocument{PlannerRef: PlannerRef{z, "Bed"}, Project: PlannerRef{p, "Garden"}, Blocks: []PlannerBlock{{"heading", "Heading"}, {"code", "<script>"}, {"quote", "Quote"}, {"item", "Item"}, {"paragraph", "Prose"}}, Tasks: []PlannerTask{{PlannerRef: PlannerRef{"t", "Task"}}}}, f.err
}
func (f plannerFixture) Project(id string, a, b time.Time) (PlannerProject, error) {
	p := PlannerProject{PlannerRef: PlannerRef{id, "Garden"}, Zettels: []PlannerRef{}, Statuses: []string{"NEXT"}, Diagnostics: []string{"Diagnostic"}}
	if !f.empty {
		for i := 0; i < 101; i++ {
			p.Zettels = append(p.Zettels, PlannerRef{"z", "Bed"})
			p.Tasks = append(p.Tasks, PlannerTask{PlannerRef: PlannerRef{"t", "Task"}, Zettel: PlannerRef{"z", "Bed"}, Status: "NEXT", Scheduled: "2026-06-02", Deadline: "2026-06-03", Tags: []string{"tag"}, Assignees: []string{"me"}, Occurrences: []PlannerOccurrence{{"2026-06-02", "09:00", "scheduled", "Scheduled"}, {"2026-06-03", "", "deadline", "Deadline"}}})
		}
	}
	return p, f.err
}
func TestPlannerRoutes(t *testing.T) {
	clock := func() time.Time { return time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC) }
	h := NewPlanner(plannerFixture{}, clock, func(m *http.ServeMux) {
		m.HandleFunc("POST /extension", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	})
	for _, x := range []struct {
		method, path string
		status       int
		want         string
	}{{"GET", "/", 200, "Garden"}, {"GET", "/static/planner.css", 200, "color-scheme"}, {"GET", "/projects/p", 200, "aria-current=\"page\">Program"}, {"GET", "/projects/p?view=agenda", 200, "2026-06-08"}, {"GET", "/projects/p?view=grid&page=2", 200, "Previous page"}, {"GET", "/projects/p?view=grid&page=999", 200, "Next page"}, {"GET", "/projects/p?window=day&date=2026-06-02&view=list&sort=deadline&scope=all&zettel=z&status=NEXT&tag=tag&assignee=me&field=deadline", 200, "All dates including undated"}, {"GET", "/projects/p?date=no", 400, "Invalid calendar date"}, {"GET", "/projects/p/zettels", 200, "New zettel"}, {"GET", "/projects/p/zettels?page=2", 200, "Previous page"}, {"GET", "/projects/p/zettels/z", 200, "&lt;script&gt;"}, {"POST", "/projects/p", 405, "Method Not Allowed"}, {"POST", "/extension", 204, ""}, {"GET", "/unknown", 404, "404"}} {
		t.Run(x.path+x.method, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(x.method, x.path, nil))
			if w.Code != x.status || !strings.Contains(w.Body.String(), x.want) {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	for _, err := range []error{fs.ErrNotExist, errors.New("private path")} {
		w := httptest.NewRecorder()
		NewPlanner(plannerFixture{err: err}, clock).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != 404 && w.Code != 500 {
			t.Fatal(w.Code)
		}
		if strings.Contains(w.Body.String(), "private path") {
			t.Fatal("leaked error")
		}
	}
	for _, path := range []string{"/projects/p", "/projects/p/zettels"} {
		w := httptest.NewRecorder()
		NewPlanner(plannerFixture{empty: true}, clock).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
}
func TestPlannerCollect(t *testing.T) {
	base := PlannerTask{PlannerRef: PlannerRef{"t", "One"}, Zettel: PlannerRef{"z", "Zettel"}, Status: "NEXT", Tags: []string{"x"}, Assignees: []string{"me"}, Scheduled: "s", Deadline: "d", DeadlineDay: "2026-06-03", Occurrences: []PlannerOccurrence{{"2026-06-03", "", "scheduled", "Scheduled"}, {"2026-06-04", "", "deadline", "Deadline"}}}
	for _, raw := range []string{"zettel=other", "status=other", "tag=other", "assignee=other", "field=other", "view=list", "view=list&scope=all", "view=list&scope=all&field=scheduled", "view=list&scope=all&field=deadline", "view=list&sort=deadline", "view=list&sort=deadline&scope=all"} {
		q, _ := url.ParseQuery(raw)
		other := base
		other.DeadlineDay = ""
		other.Occurrences = nil
		earlier := base
		earlier.DeadlineDay = "2026-06-01"
		v := plannerPage{Q: q, Project: PlannerProject{Tasks: []PlannerTask{base, other, earlier}}}
		v.collect()
		if strings.Contains(raw, "other") && len(v.Rows) != 0 {
			t.Fatal(raw, v.Rows)
		}
	}
}
