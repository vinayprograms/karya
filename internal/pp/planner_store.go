package pp

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"github.com/vinayprograms/karya/internal/task"
)

// PlannerStorage is the read-only subset of the constrained document store.
type PlannerStorage interface {
	Projects() ([]store.Project, error)
	Files(string) ([]store.File, error)
	Read(string, string) (store.Document, error)
}
type storeReader struct {
	db  PlannerStorage
	cfg *config.Config
}

func NewStoreReader(db PlannerStorage, cfg *config.Config) PlannerReader {
	return &storeReader{db, cfg}
}
func plannerError(e error) error {
	if errors.Is(e, store.ErrNotFound) {
		return fs.ErrNotExist
	}
	return e
}
func (s *storeReader) Projects() ([]PlannerRef, error) {
	ps, e := s.db.Projects()
	if e != nil {
		return nil, plannerError(e)
	}
	out := make([]PlannerRef, 0, len(ps))
	for _, p := range ps {
		out = append(out, PlannerRef{p.ID, p.Name})
	}
	return out, nil
}
func (s *storeReader) project(id string) (PlannerRef, []store.File, error) {
	ps, e := s.Projects()
	if e != nil {
		return PlannerRef{}, nil, e
	}
	for _, p := range ps {
		if p.ID == id {
			files, e := s.db.Files(id)
			return p, files, plannerError(e)
		}
	}
	return PlannerRef{}, nil, fs.ErrNotExist
}
func (s *storeReader) Project(id string, first, last time.Time) (PlannerProject, error) {
	var out PlannerProject
	for _, xs := range [][]string{s.cfg.Todo.Active, s.cfg.Todo.InProgress, s.cfg.Todo.Completed, s.cfg.Todo.Someday, s.cfg.Todo.Events} {
		out.Statuses = append(out.Statuses, xs...)
	}
	out.MoveStatuses = out.Statuses[:len(out.Statuses)-len(s.cfg.Todo.Events)]
	visit := func(f store.File, doc store.Document) {
		z := PlannerRef{f.ID, f.Title}
		out.Zettels = append(out.Zettels, z)
		ts, _, diags := s.parse(z, doc, first, last)
		out.Tasks = append(out.Tasks, ts...)
		out.Diagnostics = append(out.Diagnostics, diags...)
	}
	if db, ok := s.db.(interface {
		VisitNotes(string, func(store.File, store.Document)) (store.Project, error)
	}); ok {
		p, e := db.VisitNotes(id, visit)
		out.PlannerRef = PlannerRef{p.ID, p.Name}
		return out, plannerError(e)
	}
	p, files, e := s.project(id)
	out.PlannerRef = p
	if e != nil {
		return out, e
	}
	for _, f := range files {
		doc, e := s.db.Read(id, f.ID)
		if e != nil {
			return out, plannerError(e)
		}
		visit(f, doc)
	}
	return out, nil
}
func (s *storeReader) Document(pid, zid string) (PlannerDocument, error) {
	p, files, e := s.project(pid)
	out := PlannerDocument{Project: p}
	if e != nil {
		return out, e
	}
	for _, f := range files {
		if f.ID != zid {
			continue
		}
		out.PlannerRef = PlannerRef{f.ID, f.Title}
		doc, e := s.db.Read(pid, zid)
		if e != nil {
			return out, plannerError(e)
		}
		out.ReadOnly = doc.ReadOnly
		out.Tasks, out.Blocks, out.Diagnostics = s.parse(out.PlannerRef, doc, time.Time{}, time.Time{})
		return out, nil
	}
	return out, fs.ErrNotExist
}
func (s *storeReader) parse(z PlannerRef, doc store.Document, first, last time.Time) (tasks []PlannerTask, blocks []PlannerBlock, diagnostics []string) {
	if len(doc.Bytes) > store.MaxBytes {
		return nil, nil, []string{"Source exceeds the 2 MiB limit."}
	}
	// Schedule parsing uses time.Local. Map request bounds by civil day, not instant.
	if !first.IsZero() {
		first = time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.Local)
		last = time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.Local)
	}
	var ancestors []int
	fence := ""
	for i, raw := range strings.Split(string(doc.Bytes), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		trim := strings.TrimSpace(line)
		kind := "paragraph"
		text := line
		if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
			marker := trim[:3]
			if fence == "" {
				ancestors = ancestors[:0]
				fence = marker
			} else if fence == marker {
				fence = ""
			}
			blocks = append(blocks, PlannerBlock{"code", line})
			continue
		}
		if fence != "" {
			blocks = append(blocks, PlannerBlock{"code", line})
			continue
		}
		switch {
		case strings.HasPrefix(trim, "#"):
			kind = "heading"
			text = strings.TrimSpace(strings.TrimLeft(trim, "#"))
		case strings.HasPrefix(trim, "> "):
			kind = "quote"
			text = trim[2:]
		case strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* "):
			kind = "item"
			text = trim[2:]
		}
		blocks = append(blocks, PlannerBlock{kind, text})
		if trim == "" {
			continue
		}
		_, level := task.StripLinePrefix(line)
		if kind == "heading" {
			ancestors = ancestors[:0]
		}
		for len(ancestors) > 0 && ancestors[len(ancestors)-1] >= level {
			ancestors = ancestors[:len(ancestors)-1]
		}
		t := task.ParseLine(s.cfg, line, "", "", "")
		if t == nil {
			continue
		}
		v := PlannerTask{PlannerRef: PlannerRef{AuthorTaskID(z.ID, doc.Revision, i+1, line), t.Title}, Zettel: z, Status: t.Keyword, Scheduled: t.ScheduledAt, Deadline: t.DueAt, Tags: t.Tags, Depth: len(ancestors)}
		ancestors = append(ancestors, level)
		v.SourceID, v.Predecessors = t.ID, t.References
		v.ReadOnly = doc.ReadOnly
		v.Revision = doc.Revision
		v.Category = map[task.Status]string{task.Active: "active", task.InProgress: "progress", task.Completed: "complete", task.Someday: "someday", task.Events: "event"}[t.Status(s.cfg)]
		for _, a := range strings.Split(t.Assignee, ",") {
			if a = strings.TrimSpace(a); a != "" {
				v.Assignees = append(v.Assignees, a)
			}
		}
		for _, field := range []struct{ name, raw, label string }{{"scheduled", t.ScheduledAt, "Scheduled"}, {"deadline", t.DueAt, "Due window"}} {
			if field.raw == "" {
				continue
			}
			d, e := task.ParseSchedule(field.raw)
			if e != nil {
				diagnostics = append(diagnostics, fmt.Sprintf("%s line %d: unsupported %s date %q", z.Title, i+1, field.name, field.raw))
				continue
			}
			_, end := d.Bounds()
			if field.name == "deadline" {
				v.DeadlineDay = end.Format(time.DateOnly)
			}
			if first.IsZero() {
				continue
			}
			days := d.ExpandOccurrences(first, last)
			if d.EndDate != nil {
				days = nil
				start, finish := d.Bounds()
				if start.Before(first) {
					start = first
				}
				if finish.After(last) {
					finish = last
				}
				for day := start; !day.After(finish); day = day.AddDate(0, 0, 1) {
					days = append(days, day)
				}
			}
			for _, day := range days {
				o := PlannerOccurrence{Day: day.Format(time.DateOnly), Field: field.name, Label: field.label}
				if d.HasTime {
					o.Clock = day.Format("15:04")
				}
				if field.name == "deadline" && (d.EndDate == nil || o.Day == end.Format(time.DateOnly)) {
					o.Label = "Deadline"
				}
				v.Occurrences = append(v.Occurrences, o)
			}
		}
		tasks = append(tasks, v)
	}
	return
}
