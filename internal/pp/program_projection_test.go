package pp

import (
	"strings"
	"testing"
	"time"
)

func TestProgramCivilWindowAndDeadline(t *testing.T) {
	loc, e := time.LoadLocation("America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []struct {
		first, last, finish, due string
		days                     int
	}{{"2024-02-29", "2024-03-27", "2024-03-02", "2024-03-27", 28}, {"2024-10-31", "2025-01-29", "2024-11-02", "2025-01-29", 91}} {
		first, e := time.ParseInLocation(time.DateOnly, v.first, loc)
		if e != nil {
			t.Fatal(e)
		}
		z := PlannerRef{"z", "Stream"}
		tasks := []PlannerTask{{PlannerRef: PlannerRef{"1", "Range"}, Zettel: z, Scheduled: first.AddDate(0, 0, -3).Format(time.DateOnly) + ".." + v.finish, Deadline: v.due}, {PlannerRef: PlannerRef{"2", "Backlog"}, Zettel: z, Depth: 1, Deadline: v.first}, {PlannerRef: PlannerRef{"3", "Outside"}, Zettel: z, Scheduled: first.AddDate(0, 0, v.days).Format(time.DateOnly)}}
		m := buildProgram(PlannerProject{Tasks: tasks}, first, v.days, first.AddDate(0, 0, 2))
		g := m.Workstreams[0]
		r := g.Rows[0]
		if len(m.Days) != v.days || m.End != v.last || m.TodayColumn != 3 || r.Column != 1 || r.Width != 3 || r.DeadlineColumn != v.days || g.Rows[2].Width != 0 || g.Width != v.days || len(m.Backlog) != 1 || m.Backlog[0].WBS != "1.1.1" || m.Backlog[0].DeadlineColumn != 1 || m.Backlog[0].Width != 0 {
			t.Fatalf("unexpected projection %+v", m)
		}
	}
}
func TestProgramFilteredDependencies(t *testing.T) {
	z := PlannerRef{"z", "Build"}
	p := PlannerTask{PlannerRef: PlannerRef{"opaque1", "Design"}, Zettel: z, SourceID: "design", Scheduled: "2024-03-01..2024-03-12"}
	s := PlannerTask{PlannerRef: PlannerRef{"opaque2", "Ship"}, Zettel: z, Depth: 1, Predecessors: []string{"design", "absent"}, Scheduled: "2024-03-10", Deadline: "2024-03-09"}
	full := PlannerProject{Tasks: []PlannerTask{p, s}}
	sel := PlannerProject{Tasks: []PlannerTask{s}}
	m := buildProgram(sel, time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC), 28, time.Time{}, full)
	r := m.Workstreams[0].Rows[0]
	w := strings.Join(r.Warnings, ";")
	if len(r.Handoffs) != 1 || !strings.Contains(w, "Handoff slip") || !strings.Contains(w, "Unresolved predecessor ^absent") || !strings.Contains(w, "past deadline") || r.WBS != "1.1.1" || m.Workstreams[0].Width != 1 {
		t.Fatalf("bad filtered projection %+v", m)
	}
}

func TestProgramNestedSummaryWithFilteredChildren(t *testing.T) {
	z := PlannerRef{"z", "Release"}
	work := []PlannerTask{
		{PlannerRef: PlannerRef{ID: "parent"}, Zettel: z, Deadline: "2026-05-31"},
		{PlannerRef: PlannerRef{ID: "package"}, Zettel: z, Depth: 1},
		{PlannerRef: PlannerRef{ID: "first"}, Zettel: z, Depth: 2, Scheduled: "2026-05-05..2026-05-08"},
		{PlannerRef: PlannerRef{ID: "last"}, Zettel: z, Depth: 1, Scheduled: "2026-05-12"},
		{PlannerRef: PlannerRef{ID: "sibling"}, Zettel: z, Scheduled: "2026-05-18"},
	}
	all := PlannerProject{Tasks: work}
	m := buildProgram(PlannerProject{Tasks: work[:2]}, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 28, time.Time{}, all)
	g := m.Workstreams[0]
	if len(g.Rows) != 2 || len(m.Backlog) != 0 {
		t.Fatalf("incorrect selection %+v", m)
	}
	parent, nested := g.Rows[0], g.Rows[1]
	if !parent.Summary || parent.Task.Scheduled != "" || parent.Column != 5 || parent.Width != 8 || parent.Deadline != "2026-05-31" || !nested.Summary || nested.Width != 4 || len(parent.Marks) != 1 || g.End != "2026-05-12" {
		t.Fatalf("bad recursive summary %+v", g)
	}
}
func TestProgramRecurringBoundedMarks(t *testing.T) {
	z := PlannerRef{"z", "Cycle"}
	p := PlannerProject{Tasks: []PlannerTask{{PlannerRef: PlannerRef{ID: "x"}, Zettel: z, Scheduled: "2024-02-25+1w", Deadline: "monday"}}}
	start := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	m := buildProgram(p, start, 28, time.Time{})
	r := m.Workstreams[0].Rows[0]
	if len(r.Marks) != 4 || r.Marks[0] != (ProgramMark{4, 1}) || r.Marks[3] != (ProgramMark{25, 1}) || len(r.DeadlineColumns) != 4 || r.DeadlineColumns[0] != 5 {
		t.Fatalf("bad recurring marks %+v", r)
	}
}

func TestProgramChartMarkRejectsInvalidSpans(t *testing.T) {
	const first, last = "2024-03-01", "2024-03-03"
	cols := map[string]int{first: 1, "2024-03-02": 2, last: 3}
	for _, span := range [][2]string{{last, first}, {"2024-03-01T14:00", last}} {
		if got := programChartMark(span[0], span[1], first, last, cols); got != (ProgramMark{}) {
			t.Errorf("invalid span %v produced %+v", span, got)
		}
	}
}
func TestProgramUndatedPredecessorHandoff(t *testing.T) {
	z := PlannerRef{"z", "Release"}
	p := PlannerProject{Tasks: []PlannerTask{{PlannerRef: PlannerRef{"1", "Review"}, Zettel: z, SourceID: "review"}, {PlannerRef: PlannerRef{"2", "Ship"}, Zettel: z, Scheduled: "2024-03-01", Predecessors: []string{"review"}}}}
	first := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	r := buildProgram(p, first, 28, first).Workstreams[0].Rows[0]
	if len(r.Warnings) != 1 || r.Warnings[0] != "Handoff date uncertain: Review (^review)" || len(r.Handoffs) != 1 {
		t.Fatalf("undated predecessor should resolve without inventing a slip: %+v", r)
	}
}
