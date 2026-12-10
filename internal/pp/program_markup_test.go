package pp

import (
	"bytes"
	"strings"
	"testing"
)

func TestProgramWorkbenchMarkup(t *testing.T) {
	row := ProgramRow{CablePredecessors: []string{"build"}, Task: PlannerTask{PlannerRef: PlannerRef{ID: "task-key", Title: "Ship build"}, Zettel: PlannerRef{ID: "release"}, SourceID: "ship", Predecessors: []string{"build"}}, WBS: "1.2", Marks: []ProgramMark{{Column: 11, Width: 5}}, DeadlineColumns: []int{16}, Links: []ProgramLink{{Title: "Build it", ZettelID: "release", TaskID: "build-key"}}}
	phase := ProgramRow{Summary: true, Depth: 1, WBS: "1.1", Marks: []ProgramMark{{Column: 1, Width: 17}}}
	page := map[string]any{"Base": "/projects/demo", "Program": programModel{Days: []string{"2026-12-31", "2027-01-01"}, TodayColumn: 2, Workstreams: []ProgramWorkstream{{Rows: []ProgramRow{phase, row}}}}}
	var out bytes.Buffer
	if err := plannerHTML.ExecuteTemplate(&out, "program", page); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<details class="pg-lane" open>`, `data-gantt-canvas`, `data-source-id="ship"`, `data-predecessors="build "`, `December 2026`, `January 2027`, `pg-today col-2`, `pg-bracket pg-task-summary`, `col-1 span-17`, `col-11 span-5`, `pg-diamond col-16`, `/projects/demo/zettels/release/tasks/build-key/edit?from=program#schedule`, `/projects/demo/zettels/release/tasks/task-key/edit?from=program#schedule`, `Predecessor: Build it`, `Unscheduled backlog`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out.String(), `style=`) || strings.Contains(out.String(), `<style`) {
		t.Error("Program must render without inline styles")
	}
}
