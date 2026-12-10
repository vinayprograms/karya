package pp

import (
	"fmt"
	"html"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vinayprograms/karya/internal/config"
)

func TestWorkspaceProjections(t *testing.T) {
	cfg := &config.Config{}
	cfg.Todo.Active = []string{"OPEN", "WAIT"}
	cfg.Todo.Completed = []string{"DONE"}
	body := "- OPEN: Parent @s:2026-02-26..2026-03-02 @d:2026-03-01\n  - WAIT: Undated >> me\n# Other\n  - OPEN: Future @d:2027-01-01\n"
	start := time.Date(2026, 2, 28, 0, 0, 0, 0, time.FixedZone("east", 9*3600))
	p, e := NewStoreReader(plannerDB{body: body}, cfg).Project("p", start, start.AddDate(0, 0, 6))
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Tasks) != 3 || p.Tasks[1].Depth != 1 || p.Tasks[2].Depth != 0 {
		t.Fatal(p.Tasks)
	}
	for _, tc := range []struct {
		query string
		count int
	}{{"view=grid", 3}, {"view=board", 3}, {"view=grid&field=deadline", 2}, {"view=board&assignee=me", 1}, {"view=list", 1}, {"view=list&scope=all", 3}, {"view=agenda", 4}, {"view=timeline&scope=all", 1}} {
		q, _ := url.ParseQuery(tc.query)
		v := plannerPage{Project: p, Q: q}
		v.collect()
		v.projectWorkspace(start, 7)
		if len(v.Rows) != tc.count || v.Total != 3 {
			t.Fatalf("%s: %+v", tc.query, v.Rows)
		}
		switch tc.query {
		case "view=grid":
			if v.View != "grid" || !v.AllDates {
				t.Fatal(v.View)
			}
		case "view=board":
			if len(v.Columns) != 3 || len(v.Columns[0].Rows) != 2 || len(v.Columns[1].Rows) != 1 || len(v.Columns[2].Rows) != 0 {
				t.Fatal(v.Columns)
			}
		case "view=timeline&scope=all":
			if len(v.Tracks) != 1 || len(v.Days) != 7 || v.Days[0] != "2026-02-28" || v.Days[6] != "2026-03-06" {
				t.Fatal(v.Tracks, v.Days)
			}
			for i, c := range v.Tracks[0].Cells {
				if c.Day != v.Days[i] || c.Scheduled != (i <= 2) || c.Deadline != (i == 1) {
					t.Fatal(c)
				}
			}
		}
	}
}

func TestWorkspaceExportPage(t *testing.T) {
	reader := exportReader{}
	for i := 0; i < 55; i++ {
		task := PlannerTask{PlannerRef: PlannerRef{fmt.Sprint(i), fmt.Sprintf("Task %02d", i)}, Status: "OPEN"}
		if i < 52 {
			task.Deadline = "2026-03-01"
			task.Occurrences = []PlannerOccurrence{{Day: "2026-03-01", Field: "deadline"}}
		}
		reader.project.Tasks = append(reader.project.Tasks, task)
	}
	req := httptest.NewRequest("GET", "/", nil)
	for _, tc := range []struct {
		view      string
		page, all int
	}{{"grid", 5, 55}, {"board", 5, 55}, {"timeline", 2, 52}, {"agenda", 2, 52}, {"list", 2, 52}, {"", 2, 52}} {
		q := url.Values{"view": {tc.view}, "page": {"2"}, "status": {"OPEN"}}
		sel, status, e := selectExport(req, reader, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), q)
		if e != nil || status != 200 || len(sel.Page) != tc.page || len(sel.All) != tc.all || sel.Page[0].Title != "Task 50" {
			t.Fatal(tc, status, sel, e)
		}
		if tc.all == 55 && !strings.Contains(sel.Description, "All dates") {
			t.Fatal(sel.Description)
		}
	}
}

// Follow the actual page link through Guard: a view switch or stale page must
// never silently broaden what the page-default disclosure form offers.
func TestWorkspaceReviewLinks(t *testing.T) {
	clock := func() time.Time { return time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC) }
	r := exportReader{}
	for i := 0; i < 53; i++ {
		t := PlannerTask{PlannerRef: PlannerRef{ID: fmt.Sprint(i), Title: fmt.Sprintf("Task %d", i)}, Status: "GO"}
		if i < 51 {
			t.Occurrences = []PlannerOccurrence{{Day: "2026-03-01", Field: "scheduled"}}
		}
		r.project.Tasks = append(r.project.Tasks, t)
	}
	origin := "http://127.0.0.1:4321"
	h := Guard(origin, NewPlanner(r, clock, MountExport(r, clock)))
	for _, tc := range []struct {
		view string
		want int
	}{{"grid", 3}, {"board", 3}, {"timeline", 1}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", origin+"/projects/p?page=2&status=GO&view="+tc.view, nil))
		link := regexp.MustCompile(`href="([^"]+/export[^"]*)"`).FindStringSubmatch(w.Body.String())
		if len(link) != 2 {
			t.Fatal("missing export review link", tc.view)
		}
		review := httptest.NewRecorder()
		h.ServeHTTP(review, httptest.NewRequest("GET", origin+html.UnescapeString(link[1]), nil))
		if review.Code != 200 || review.Header().Get("Content-Disposition") != "" || !strings.Contains(review.Body.String(), fmt.Sprintf("Current page (%d tasks)", tc.want)) || !strings.Contains(review.Body.String(), "status: GO") {
			t.Fatalf("view %s status %d: %s", tc.view, review.Code, review.Body.String())
		}
	}
}

func TestWorkspaceUnknownViewUsesAgenda(t *testing.T) {
	if got := workspaceView("unrecognized"); got != "agenda" {
		t.Fatalf("unknown view selected %q, want legacy agenda", got)
	}
}

func TestTimelineExcludesAdjacentDayMarkers(t *testing.T) {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	row := plannerRow{PlannerTask: PlannerTask{Occurrences: []PlannerOccurrence{{Day: "2026-02-28", Field: "deadline"}, {Day: "2026-03-01", Field: "scheduled"}, {Day: "2026-03-02", Field: "deadline"}}}}
	v := plannerPage{Rows: []plannerRow{row}}
	v.View = "timeline"
	v.projectWorkspace(start, 1)
	want := workspaceCell{Day: "2026-03-01", Scheduled: true}
	if len(v.Tracks) != 1 || len(v.Tracks[0].Cells) != 1 || v.Tracks[0].Cells[0] != want {
		t.Fatalf("adjacent deadline must not appear inside day window: %+v", v.Tracks)
	}
}

func TestProgramNavigation(t *testing.T) {
	clock := func() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }
	h := NewPlanner(exportReader{}, clock)
	render := func(query string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/projects/p?"+query, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return html.UnescapeString(w.Body.String())
	}
	body := render("status=OPEN&window=quarter&date=2026-04-01&sort=deadline&page=9")
	for _, want := range []string{"Program schedule", "2026-06-30", "date=2026-07-01&status=OPEN&window=quarter", "date=2025-12-31&status=OPEN&window=quarter", "date=2026-03-01&status=OPEN&window=quarter", `href="/projects/p?date=2026-04-01&status=OPEN&view=grid"`, "</body></html>"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, stale := range []string{"sort=deadline", "page=9", "/export?"} {
		if strings.Contains(body, stale) {
			t.Errorf("program retained %q", stale)
		}
	}
	if body := render(""); !strings.Contains(body, "2026-03-28") || !strings.Contains(body, "Program schedule") {
		t.Error("expected four-week program by default")
	}
	_, status, _ := selectExport(httptest.NewRequest("GET", "/", nil), exportReader{}, clock(), url.Values{"view": {"program"}})
	if status != 422 {
		t.Errorf("unsupported program export status %d", status)
	}
}
