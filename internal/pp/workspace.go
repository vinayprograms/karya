package pp

import (
	"net/url"
	"time"
)

type workspaceModel struct {
	View, Grid, Board, Timeline string
	AllDates                    bool
	Total                       int
	Columns                     []workspaceColumn
	Days                        []string
	Tracks                      []workspaceTrack
}
type workspaceColumn struct {
	Status string
	Rows   []plannerRow
}
type workspaceTrack struct {
	Row   plannerRow
	Cells []workspaceCell
}
type workspaceCell struct {
	Day                 string
	Scheduled, Deadline bool
}

func workspaceView(view string) string {
	switch view {
	case "":
		return "program"
	case "program", "grid", "agenda", "list", "board", "timeline":
		return view
	}
	// Unknown view names historically displayed the dated Agenda.
	return "agenda"
}

// Build the view from the paged selection so Board, Grid and export agree on membership.
func (v *plannerPage) projectWorkspace(start time.Time, n int) {
	switch v.View {
	case "board":
		indices := map[string]int{}
		column := func(s string) int {
			if i, ok := indices[s]; ok {
				return i
			}
			i := len(v.Columns)
			indices[s] = i
			v.Columns = append(v.Columns, workspaceColumn{Status: s})
			return i
		}
		for _, s := range v.Project.Statuses {
			column(s)
		}
		for _, r := range v.Rows {
			i := column(r.Status)
			v.Columns[i].Rows = append(v.Columns[i].Rows, r)
		}
	case "timeline":
		index := map[string]int{}
		for i := 0; i < n; i++ {
			day := start.AddDate(0, 0, i).Format(time.DateOnly)
			index[day] = i
			v.Days = append(v.Days, day)
		}
		for _, r := range v.Rows {
			track := workspaceTrack{Row: r, Cells: make([]workspaceCell, n)}
			for i, day := range v.Days {
				track.Cells[i].Day = day
			}
			for _, o := range r.Occurrences {
				i, ok := index[o.Day]
				if !ok {
					continue
				}
				switch o.Field {
				case "scheduled":
					track.Cells[i].Scheduled = true
				case "deadline":
					track.Cells[i].Deadline = true
				}
			}
			v.Tracks = append(v.Tracks, track)
		}
	}
}

// Drop incompatible controls when switching between schedule and task views.
func normalizeWorkspaceQuery(q url.Values) {
	if workspaceView(q.Get("view")) == "program" {
		for _, k := range []string{"page", "field", "sort", "scope"} {
			q.Del(k)
		}
		if q.Get("window") != "quarter" && q.Get("window") != "multiweek" {
			q.Del("window")
		}
	} else if q.Get("window") == "quarter" || q.Get("window") == "multiweek" {
		q.Del("window")
	}
}
