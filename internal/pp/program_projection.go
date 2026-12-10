package pp

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vinayprograms/karya/internal/task"
)

// Use civil dates, not elapsed 24-hour periods: both DST transitions can
// otherwise move marks to the wrong column.
func buildProgram(project PlannerProject, start time.Time, days int, today time.Time, full ...PlannerProject) programModel {
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)
	days = max(1, min(91, days))
	last := start.AddDate(0, 0, days-1)
	m := programModel{Start: start.Format(time.DateOnly), End: last.Format(time.DateOnly)}
	cols := make(map[string]int, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i).Format(time.DateOnly)
		cols[d] = i + 1
		m.Days = append(m.Days, d)
	}
	m.TodayColumn = cols[today.Format(time.DateOnly)]
	mark := func(a, b string) ProgramMark {
		return programChartMark(a, b, m.Start, m.End, cols)
	}
	all := project
	if len(full) > 0 {
		all = full[0]
	}
	bySource := map[string][]ProgramRow{}
	selected := map[string]bool{}
	for _, t := range project.Tasks {
		selected[t.ID] = true
	}
	groups := map[string][]PlannerTask{}
	zs := append([]PlannerRef(nil), all.Zettels...)
	known := map[string]bool{}
	for _, z := range zs {
		known[z.ID] = true
	}
	for _, t := range all.Tasks {
		groups[t.Zettel.ID] = append(groups[t.Zettel.ID], t)
		if !known[t.Zettel.ID] {
			zs = append(zs, t.Zettel)
			known[t.Zettel.ID] = true
		}
	}
	for i, z := range zs {
		g := ProgramWorkstream{Zettel: z, WBS: strconv.Itoa(i + 1)}
		var levels, stack, parents []int
		var rows []ProgramRow
		var scheduled []bool

		for _, t := range groups[z.ID] {
			depth := max(0, min(t.Depth, len(levels)))
			if depth == len(levels) {
				levels = append(levels, 1)
			} else {
				levels = levels[:depth+1]
				levels[depth]++
			}

			var path strings.Builder
			path.WriteString(g.WBS)
			for _, n := range levels {
				fmt.Fprintf(&path, ".%d", n)
			}
			r, dated := projectProgramRow(t, depth, path.String(), start, last, cols, mark)
			stack = stack[:depth]
			parent := -1
			if depth > 0 {
				parent = stack[depth-1]
			}
			parents = append(parents, parent)
			stack = append(stack, len(rows))
			rows = append(rows, r)
			scheduled = append(scheduled, dated)
		}
		// Roll up before filtering: a parent keeps its actual span even if a child is hidden.
		for j := len(rows) - 1; j >= 0; j-- {
			child := rows[j]
			if p := parents[j]; p >= 0 && scheduled[j] {
				par := &rows[p]
				par.Summary = true
				par.Recurring = par.Recurring || child.Recurring
				scheduled[p] = true
				includeProgramSpan(&par.Start, &par.End, child.Start, child.End)
			}
		}
		for j, r := range rows {
			if r.fixedDeadline && !r.Recurring && r.End > r.Deadline {
				r.Warnings = append(r.Warnings, "Schedule slips past deadline "+r.Deadline)
			}
			if id := r.Task.SourceID; id != "" {
				bySource[id] = append(bySource[id], r)
			}
			if !selected[r.Task.ID] {
				continue
			}
			if r.Summary {
				m := mark(r.Start, r.End)
				r.Column, r.Width = m.Column, m.Width
				r.Marks = nil
				if m.Width > 0 {
					r.Marks = []ProgramMark{m}
				}
			}
			includeProgramSpan(&g.Start, &g.End, r.Start, r.End)
			if !scheduled[j] {
				m.Backlog = append(m.Backlog, r)
			}
			if scheduled[j] || r.Deadline != "" || len(r.DeadlineColumns) > 0 {
				g.Rows = append(g.Rows, r)
			}
		}
		if len(g.Rows) > 0 {
			b := mark(g.Start, g.End)
			g.Column, g.Width = b.Column, b.Width
			m.Workstreams = append(m.Workstreams, g)
		}
	}
	// All workstreams must be indexed before checking cross-zettel handoffs.
	for i := range m.Workstreams {
		for j := range m.Workstreams[i].Rows {
			programHandoffs(&m.Workstreams[i].Rows[j], bySource)
		}
	}
	for i := range m.Backlog {
		programHandoffs(&m.Backlog[i], bySource)
	}
	return m
}

func programDates(s *task.Schedule) (string, string) {
	if s.Rule != "" {
		return "", ""
	}
	a, b := s.Bounds()
	return a.Format(time.DateOnly), b.Format(time.DateOnly)
}

func projectProgramRow(t PlannerTask, depth int, wbs string, start, last time.Time, cols map[string]int, mark func(string, string) ProgramMark) (ProgramRow, bool) {
	r := ProgramRow{Task: t, Depth: depth, WBS: wbs}
	s, err := task.ParseSchedule(t.Scheduled)
	if err == nil {
		r.Start, r.End = programDates(s)
		if s.Rule != "" || s.Recurrence != nil {
			r.Recurring = true
			r.Start, r.End = "", "" // An unbounded series has no single overall span. Summarize visible occurrences only.
			for _, day := range s.ExpandOccurrences(start, last) {
				d := day.Format(time.DateOnly)
				if c := cols[d]; c != 0 {
					r.Marks = append(r.Marks, ProgramMark{c, 1})
					if r.Start == "" || d < r.Start {
						r.Start = d
					}
					r.End = max(r.End, d)
				}
			}
		} else if b := mark(r.Start, r.End); b.Width > 0 {
			r.Marks = []ProgramMark{b}
		}
		if len(r.Marks) > 0 {
			r.Column, r.Width = r.Marks[0].Column, r.Marks[0].Width
		}

	}

	if d, e := task.ParseSchedule(t.Deadline); e == nil {
		r.fixedDeadline = d.Rule == "" && d.Recurrence == nil
		_, r.Deadline = programDates(d)
		if d.Rule != "" || d.Recurrence != nil {
			r.Deadline = ""
			for _, v := range d.ExpandOccurrences(start, last) {
				day := v.Format(time.DateOnly)
				if c := cols[day]; c != 0 {
					r.DeadlineColumns = append(r.DeadlineColumns, c)
					if r.Deadline == "" {
						r.Deadline = day
					}
				}
			}
		} else if c := cols[r.Deadline]; c != 0 {
			r.DeadlineColumns = []int{c}
		}
		if len(r.DeadlineColumns) > 0 {
			r.DeadlineColumn = r.DeadlineColumns[0]
		}
	}
	return r, err == nil
}

func programHandoffs(r *ProgramRow, bySource map[string][]ProgramRow) {
	t := r.Task
	for _, id := range t.Predecessors {
		deps := bySource[id]
		switch len(deps) {
		case 0:
			r.Warnings = append(r.Warnings, "Unresolved predecessor ^"+id)
		case 1:
			pred := deps[0]
			dep := pred.Task
			r.CablePredecessors = append(r.CablePredecessors, id)
			label := dep.Title + " (^" + id + ")"
			r.Handoffs = append(r.Handoffs, label)
			if !dep.ReadOnly && dep.ID != t.ID {
				r.Links = append(r.Links, ProgramLink{label, dep.Zettel.ID, dep.ID})
			}

			if dep.ID == t.ID {
				r.Warnings = append(r.Warnings, "Self dependency: "+label)
			} else if pred.End == "" || r.Start == "" || pred.Recurring || r.Recurring {
				r.Warnings = append(r.Warnings, "Handoff date uncertain: "+label)
			} else if end := pred.End; end > r.Start {
				r.Warnings = append(r.Warnings, "Handoff slip: "+label+" finishes "+end+" after start "+r.Start)
			}
		default:
			r.Warnings = append(r.Warnings, "Ambiguous predecessor ^"+id)
		}
	}
}

func includeProgramSpan(start, end *string, a, b string) {
	if a != "" && (*start == "" || a < *start) {
		*start = a
	}
	*end = max(*end, b)
}

// programChartMark clips an inclusive span to the visible civil-day columns.
func programChartMark(a, b, first, last string, cols map[string]int) ProgramMark {
	if a == "" || b == "" || b < first || a > last {
		return ProgramMark{}
	}
	c, e := cols[max(a, first)], cols[min(b, last)]
	if c == 0 || e < c {
		return ProgramMark{}
	}
	return ProgramMark{c, e - c + 1}
}
