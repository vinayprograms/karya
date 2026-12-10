// Package pp serves the private local planner.
package pp

import (
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"time"
)

// PlannerReader resolves scoped opaque IDs on each request. Return fs.ErrNotExist
// for an unknown ID. Project returns source-ordered tasks, with occurrences
// projected by the domain parser only inside the inclusive requested window.
type PlannerReader interface {
	Projects() ([]PlannerRef, error)
	Project(id string, first, last time.Time) (PlannerProject, error)
	Document(project, zettel string) (PlannerDocument, error)
}
type PlannerRef struct{ ID, Title string }
type PlannerProject struct {
	PlannerRef
	Zettels               []PlannerRef
	Tasks                 []PlannerTask
	Statuses, Diagnostics []string
}
type PlannerTask struct {
	PlannerRef
	Zettel                                      PlannerRef
	Status, Scheduled, Deadline                 string
	Tags, Assignees                             []string
	Occurrences                                 []PlannerOccurrence
	DeadlineDay                                 string
	Category, ScheduledUrgency, DeadlineUrgency string
	ReadOnly                                    bool
}

// Day and Clock use sortable ISO civil day and 24-hour HH:MM strings. Field is scheduled or deadline.
type PlannerOccurrence struct{ Day, Clock, Field, Label string }
type PlannerDocument struct {
	PlannerRef
	Project     PlannerRef
	Blocks      []PlannerBlock
	Tasks       []PlannerTask
	Diagnostics []string
	ReadOnly    bool
}

// Kind is heading, code, quote, item or paragraph. Text is always escaped.
type PlannerBlock struct{ Kind, Text string }

func (b PlannerBlock) Inline() []readingSpan { return readingInline(b.Text) }

//go:embed templates/planner.html static/planner.css
var plannerFiles embed.FS
var plannerHTML = template.Must(template.ParseFS(plannerFiles, "templates/planner.html"))

type plannerRow struct {
	PlannerTask
	PlannerOccurrence
	Heading bool
}
type plannerPage struct {
	Generation                                                                         string
	Refresh                                                                            string
	Notice                                                                             string
	Kind, Title, Base, DocURL, Prev, Next, Earlier, Later, Today, List, Agenda, Export string
	Q                                                                                  url.Values
	Projects                                                                           []PlannerRef
	Project                                                                            PlannerProject
	Document                                                                           PlannerDocument
	Rows                                                                               []plannerRow
	First, Last                                                                        string
	Count                                                                              int
	Zettels                                                                            []PlannerRef
}

const planPath = "/projects/{p}"

// NewPlanner registers the read-only pages and then mounts optional authoring and export routes.
func NewPlanner(reader PlannerReader, now func() time.Time, extensions ...func(*http.ServeMux)) http.Handler {
	mux := http.NewServeMux()
	generation := registerRefresh(mux, reader)
	mux.HandleFunc("GET /static/planner.css", func(w http.ResponseWriter, r *http.Request) {
		b, _ := plannerFiles.ReadFile("static/planner.css")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(b)
		if themed, ok := reader.(interface{ PlannerTheme() string }); ok {
			w.Write([]byte(themed.PlannerTheme()))
		}
	})
	for kind, path := range map[string]string{"chooser": "/{$}", "plan": planPath, "zettels": planPath + "/zettels", "document": planPath + "/zettels/{z}"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			p, z := r.PathValue("p"), r.PathValue("z")
			v := plannerPage{Generation: generation(), Kind: kind, Title: "Projects", Base: "/projects/" + p}
			v.Refresh = r.URL.Path
			refreshQuery := url.Values{}
			for _, key := range []string{"date", "window", "view", "scope", "zettel", "status", "tag", "assignee", "field", "sort", "page"} {
				if value := r.URL.Query().Get(key); value != "" {
					refreshQuery.Set(key, value)
				}
			}
			if len(refreshQuery) > 0 {
				v.Refresh += "?" + refreshQuery.Encode()
			}
			var err error
			switch kind {
			case "chooser":
				v.Projects, err = reader.Projects()
			case "document":
				v.DocURL = v.Base + "/zettels/" + z
				v.Document, err = reader.Document(p, z)
				v.Title = v.Document.Title
			default:
				q := url.Values{}
				for _, key := range []string{"date", "window", "view", "scope", "zettel", "status", "tag", "assignee", "field", "sort", "page"} {
					if s := r.URL.Query().Get(key); s != "" {
						q.Set(key, s)
					}
				}
				v.Q = q
				today := now()
				day := q.Get("date")
				if day == "" {
					day = today.Format(time.DateOnly)
				}
				start, e := time.ParseInLocation(time.DateOnly, day, today.Location())
				if e != nil {
					http.Error(w, "Invalid calendar date", 400)
					return
				}
				n := 7
				if q.Get("window") == "day" {
					n = 1
				}
				end := start.AddDate(0, 0, n-1)
				v.First = day
				v.Last = end.Format(time.DateOnly)
				v.Project, err = reader.Project(p, start, end)
				v.Title = v.Project.Title
				link := func(key, val string) string {
					u := url.Values{}
					for k, x := range q {
						u[k] = x
					}
					u.Del("page")
					u.Set(key, val)
					return v.Base + "?" + u.Encode()
				}
				v.Earlier = link("date", start.AddDate(0, 0, -n).Format(time.DateOnly))
				v.Later = link("date", start.AddDate(0, 0, n).Format(time.DateOnly))
				v.Today = link("date", today.Format(time.DateOnly))
				v.List = link("view", "list")
				v.Agenda = link("view", "agenda")
				v.Export = v.Base + "/export?" + q.Encode()
				if kind == "plan" {
					for i := range v.Project.Tasks {
						t := &v.Project.Tasks[i]
						t.ScheduledUrgency = dateUrgency(t.Scheduled, "schedule", today)
						t.DeadlineUrgency = dateUrgency(t.Deadline, "deadline", today)
					}
					v.collect()
					v.Count = len(v.Rows)
				} else {
					v.Count = len(v.Project.Zettels)
				}
				page, _ := strconv.Atoi(q.Get("page"))
				if page < 1 || page > (v.Count+49)/50 {
					page = 1
				}
				lo := (page - 1) * 50
				hi := min(lo+50, v.Count)
				if page > 1 {
					v.Prev = r.URL.Path + link("page", strconv.Itoa(page-1))[len(v.Base):]
				}
				if hi < v.Count {
					v.Next = r.URL.Path + link("page", strconv.Itoa(page+1))[len(v.Base):]
				}
				if kind == "plan" {
					v.Rows = v.Rows[lo:hi]
					for i := range v.Rows {
						v.Rows[i].Heading = v.Rows[i].Day != "" && (i == 0 || v.Rows[i-1].Day != v.Rows[i].Day)
					}
				} else {
					v.Zettels = v.Project.Zettels[lo:hi]
				}
			}
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					http.NotFound(w, r)
				} else {
					http.Error(w, "Planner source could not be read", 500)
				}
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if kind == "document" {
				v.Notice = takeAuthorNotice(w, r)
			}
			plannerHTML.Execute(w, v)
		})
	}
	for _, mount := range extensions {
		mount(mux)
	}
	return mux
}
func (v *plannerPage) collect() {
	q := v.Q
	list := q.Get("view") == "list"
	f := q.Get("field")
	for _, t := range v.Project.Tasks {
		if s := q.Get("zettel"); s != "" && s != t.Zettel.ID {
			continue
		}
		if s := q.Get("status"); s != "" && s != t.Status {
			continue
		}
		if s := q.Get("tag"); s != "" && !slices.Contains(t.Tags, s) {
			continue
		}
		if s := q.Get("assignee"); s != "" && !slices.Contains(t.Assignees, s) {
			continue
		}
		matched := false
		for _, o := range t.Occurrences {
			if f != "" && f != o.Field {
				continue
			}
			matched = true
			if !list {
				v.Rows = append(v.Rows, plannerRow{PlannerTask: t, PlannerOccurrence: o})
			}
		}
		if list && (matched || q.Get("scope") == "all" && (f == "" || f == "scheduled" && t.Scheduled != "" || f == "deadline" && t.Deadline != "")) {
			v.Rows = append(v.Rows, plannerRow{PlannerTask: t})
		}
	}
	sort.SliceStable(v.Rows, func(i, j int) bool {
		a, b := v.Rows[i], v.Rows[j]
		if list {
			return q.Get("sort") == "deadline" && a.DeadlineDay != "" && (b.DeadlineDay == "" || a.DeadlineDay < b.DeadlineDay)
		}
		return a.Day+a.Clock < b.Day+b.Clock
	})
}
