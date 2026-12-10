package pp

// buildProgram(project PlannerProject, start time.Time, days int, today time.Time, full ...PlannerProject) programModel
// Pass full unfiltered project as fifth argument for dependency lookup.
// All coordinates are 1-based day columns; zero denotes no visible mark.
type programModel struct {
	Start, End  string
	Days        []string // ISO civil dates, inclusive
	Workstreams []ProgramWorkstream
	Backlog     []ProgramRow // no valid schedule; deadline-only tasks retain their marker
	TodayColumn int
}
type ProgramWorkstream struct {
	Zettel          PlannerRef
	WBS, Start, End string // summary of selected scheduled work only
	Column, Width   int
	Rows            []ProgramRow
}
type ProgramLink struct{ Title, ZettelID, TaskID string }
type ProgramRow struct {
	Recurring, fixedDeadline             bool
	Summary                              bool // Marks is the rolled-up span; Task.Scheduled preserves the source token.
	Links                                []ProgramLink
	Task                                 PlannerTask
	WBS, Start, End, Deadline            string
	Depth, Column, Width, DeadlineColumn int
	Handoffs, Warnings                   []string
	CablePredecessors                    []string      // Globally unambiguous source IDs.
	Marks                                []ProgramMark // visible scheduled occurrences/ranges
	DeadlineColumns                      []int         // visible deadline occurrences (including recurrences)
}
type ProgramMark struct{ Column, Width int }
