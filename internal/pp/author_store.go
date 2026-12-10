package pp

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"github.com/vinayprograms/karya/internal/task"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

type AuthorStorage interface {
	Read(string, string) (store.Document, error)
	Replace(string, string, string, []byte) (store.Result, error)
	CreateZettel(string, string) (store.Result, error)
	Files(string) ([]store.File, error)
}
type authorService struct {
	db      AuthorStorage
	cfg     *config.Config
	mu      sync.Mutex
	tickets map[string]string
}

func NewAuthorBackend(db AuthorStorage, c *config.Config) AuthorBackend {
	return &authorService{db: db, cfg: c, tickets: map[string]string{}}
}

// AuthorTaskID binds a read-view action to this exact line and revision (line is 1-based, without LF).
func AuthorTaskID(z, revision string, line int, raw string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%s", z, revision, line, strings.TrimSuffix(raw, "\r")))))
}
func authorFailure(f AuthorForm, e error) (AuthorForm, int) {
	n := 500
	switch {
	case errors.Is(e, store.ErrNotFound):
		n = 404
	case errors.Is(e, store.ErrConflict):
		n = 409
	case errors.Is(e, store.ErrInvalid):
		n = 422
	case errors.Is(e, store.ErrTooLarge):
		n = 413
	}
	f.Error = e.Error()
	f.Conflict = true
	return f, n
}
func (a *authorService) form(r *http.Request, op string) (AuthorForm, store.Document, int, int) {
	p, z, t := r.PathValue("p"), r.PathValue("z"), r.PathValue("t")
	coll := "/projects/" + p + "/zettels"
	base := coll + "/" + z
	f := AuthorForm{CSRF: CSRFToken(r), Back: base, Heading: "Edit Markdown source", Context: "Project " + p + " · zettel " + z + " · README.md", Save: base + "/save", Preview: base + "/preview"}
	var d store.Document
	var e error
	idx := -1
	if op == "new-zettel" || op == "create-zettel" {
		f.Create = true
		f.Heading = "New zettel"
		f.Context = "Project " + p
		f.Back = coll
		f.Save = coll
		f.Preview = ""
		_, e = a.db.Files(p)
	} else {
		d, e = a.db.Read(p, z)
	}
	if e != nil {
		f, n := authorFailure(f, e)
		return f, d, idx, n
	}
	if f.Create {
		return f, d, idx, 200
	}
	f.Revision = d.Revision
	f.Draft = string(d.Bytes)
	if !strings.Contains(op, "task") {
		f.Source = true
		return f, d, idx, 200
	}
	f.Task = true
	f.Parent = r.URL.Query().Get("parent")
	if r.Method == http.MethodPost {
		f.Parent = r.PostForm.Get("parent")
	}
	f.Heading = "Add task"
	f.Save = base + "/tasks"
	f.Preview = f.Save + "/preview"
	c := a.cfg.Todo
	f.Statuses = slices.Concat(c.Active, c.InProgress, c.Completed, c.Someday, c.Events)
	if t != "" {
		f.Existing = true
		f.Heading = "Edit task"
		f.Save = base + "/tasks/" + t + "/save"
		f.Preview = base + "/tasks/" + t + "/preview"
		for i, line := range strings.Split(f.Draft, "\n") {
			if AuthorTaskID(z, d.Revision, i+1, line) != t {
				continue
			}
			x := task.ParseLine(a.cfg, line, "", "", "")
			if x != nil {
				idx = i
				f.TaskID = x.ID
				f.Assignee = x.Assignee
				f.Tags = strings.Join(x.Tags, " ")
				f.Dependencies = strings.Join(x.References, " ")
				f.Status = x.Keyword
				f.Title = x.Title
				f.ScheduledStart, f.ScheduledEnd, _ = strings.Cut(x.ScheduledAt, "..")
				f.DeadlineStart, f.DeadlineEnd, _ = strings.Cut(x.DueAt, "..")
				f.Context += fmt.Sprintf(" · line %d: %s", i+1, line)
				break
			}
		}
		if idx < 0 {
			f, n := authorFailure(f, store.ErrConflict)
			return f, d, idx, n
		}
	}
	return f, d, idx, 200
}
func (a *authorService) OpenAuthor(r *http.Request, op string) (AuthorForm, int) {
	f, _, _, n := a.form(r, op)
	if f.Create && n == 200 {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.tickets) >= 1024 {
			clear(a.tickets)
		}
		f.Nonce = random()
		a.tickets[f.CSRF+":"+r.PathValue("p")+":"+f.Nonce] = ""
	}
	return f, n
}
func (a *authorService) SubmitAuthor(r *http.Request, op string) (AuthorForm, int, string) {
	f, d, idx, n := a.form(r, op)
	v := r.PostForm
	f.ChangeMetadata = v.Get("change_metadata") == "1"
	f.ChangeScheduled = v.Get("change_scheduled") == "1"
	f.ChangeDeadline = v.Get("change_deadline") == "1"
	p, z := r.PathValue("p"), r.PathValue("z")
	f.TaskID = v.Get("task_id")
	f.Tags = v.Get("tags")
	f.Dependencies = v.Get("dependencies")
	f.Assignee = v.Get("assignee")
	oldTitle, oldStatus := f.Title, f.Status
	f.Latest = string(d.Bytes)
	f.Title = v.Get("title")
	f.Status = v.Get("status")
	f.Draft = v.Get("source")
	if f.Task {
		f.Draft = f.Status + ": " + f.Title
	}
	if n != 200 {
		return f, n, ""
	}
	f.Nonce = v.Get("nonce")
	var result store.Result
	var e error
	if f.Create {
		a.mu.Lock()
		defer a.mu.Unlock()
		key := f.CSRF + ":" + p + ":" + f.Nonce
		dest, ok := a.tickets[key]
		if !ok {
			f.Error = "Creation form expired; open a fresh form."
			return f, 409, ""
		}
		if dest != "" {
			return f, 303, dest
		}
		result, e = a.db.CreateZettel(p, f.Title)
		if e == nil {
			dest = f.Save + "/" + result.FileID
			f.Notice = strings.TrimSpace("Zettel created. " + strings.Join(result.Warnings, "; "))
			a.tickets[key] = dest
			return f, 303, dest
		}
	} else if f.Revision != v.Get("revision") {
		e = store.ErrConflict
	} else {
		b := f.Draft
		if f.Task {
			b, e = a.patch(&f, d, idx, oldTitle, oldStatus, r)
			if e != nil {
				f.Error = e.Error()
				if errors.Is(e, task.ErrPendingChildren) || errors.Is(e, store.ErrConflict) {
					return f, 409, ""
				}
				return f, 422, ""
			}
			f.Draft = b
		} else {
			if strings.Contains(strings.ReplaceAll(string(d.Bytes), "\r\n", ""), "\r") || strings.Contains(strings.ReplaceAll(b, "\r\n", ""), "\r") {
				f.Error = "Bare carriage returns cannot round-trip through a browser editor. Use a local editor."
				return f, 422, ""
			}
			b = strings.ReplaceAll(b, "\r\n", "\n")
			if strings.Contains(string(d.Bytes), "\r\n") {
				if strings.Contains(strings.ReplaceAll(string(d.Bytes), "\r\n", ""), "\n") {
					f.Error = "Mixed line endings; use a local editor."
					return f, 422, ""
				}
				b = strings.ReplaceAll(b, "\n", "\r\n")
			}
		}
		if len(b) > store.MaxBytes {
			e = store.ErrTooLarge
		} else if strings.HasPrefix(op, "preview") {
			f.ShowPreview = true
			f.Spans = highlightAuthor(a.cfg, f.Draft, time.Now())
			_, f.Blocks, _ = (&storeReader{cfg: a.cfg}).parse(PlannerRef{}, store.Document{Bytes: []byte(b)}, time.Time{}, time.Time{})
			return f, 200, ""
		} else {
			result, e = a.db.Replace(p, z, f.Revision, []byte(b))
			if e == nil {
				f.Notice = strings.TrimSpace("Changes saved. " + strings.Join(result.Warnings, "; "))
				return f, 303, fmt.Sprintf("%s#line-%d", f.Back, changedLine(string(d.Bytes), b))
			}
		}
	}
	if errors.Is(e, store.ErrConflict) {
		if latest, err := a.db.Read(p, z); err == nil {
			f.Latest = string(latest.Bytes)
		}
	}
	if errors.Is(e, store.ErrInvalid) {
		f.Error = e.Error()
		return f, 422, ""
	}
	f, n = authorFailure(f, e)
	return f, n, ""
}
func (a *authorService) patch(f *AuthorForm, d store.Document, idx int, oldTitle, oldStatus string, r *http.Request) (string, error) {
	bad := errors.New("Invalid or ambiguous task fields; use Edit source for unsupported syntax.")
	if strings.TrimSpace(f.Title) == "" || strings.ContainsAny(f.Title, "\r\n\x00") || !slices.Contains(f.Statuses, f.Status) {
		return "", bad
	}
	v := r.PostForm
	lines := strings.Split(string(d.Bytes), "\n")
	line := f.Status + ": " + f.Title
	if idx < 0 {
		var err error
		line, err = f.newLine()
		if err != nil {
			return "", err
		}
	}
	cr := ""
	if idx >= 0 {
		line = lines[idx]
		if strings.HasSuffix(line, "\r") {
			cr = "\r"
			line = strings.TrimSuffix(line, cr)
		}
		if f.ChangeMetadata {
			var err error
			line, err = a.metadata(line, *f)
			if err != nil {
				return "", err
			}
		}
		if f.Status != oldStatus {
			items, err := task.ParseSource(a.cfg, strings.NewReader(string(d.Bytes)), "", "", "")
			if err != nil {
				return "", bad
			}
			var item *task.Task
			for _, x := range items {
				if x.LineNum == idx+1 {
					item = x
					break
				}
			}
			if item == nil || item.Event(a.cfg) || task.KeywordStatus(a.cfg, f.Status) == task.Events {
				return "", bad
			}
			if task.KeywordStatus(a.cfg, f.Status) == task.Completed && task.PendingChildren(item, a.cfg) > 0 {
				return "", task.ErrPendingChildren
			}
			_, prefix := task.StripLinePrefix(line)
			line = line[:prefix] + f.Status + line[prefix+len(oldStatus):]
		}
		if f.Title != oldTitle {
			if oldTitle == "" || strings.Count(line, oldTitle) != 1 {
				return "", bad
			}
			i := strings.Index(line, oldTitle)
			if i <= strings.Index(line, oldStatus+":") {
				return "", bad
			}
			line = line[:i] + f.Title + line[i+len(oldTitle):]
		}
	}
	f.ScheduledStart = v.Get("scheduled_start")
	f.ScheduledEnd = v.Get("scheduled_end")
	f.DeadlineStart = v.Get("deadline_start")
	f.DeadlineEnd = v.Get("deadline_end")
	for _, field := range []string{"scheduled", "deadline"} {
		if idx >= 0 && v.Get("change_"+field) != "1" {
			continue
		}
		start, end := v.Get(field+"_start"), v.Get(field+"_end")
		for _, s := range []string{start, end} {
			if s != "" {
				if _, e := time.Parse(time.DateOnly, s); e != nil {
					return "", bad
				}
			}
		}
		if end != "" && (start == "" || end < start) {
			return "", bad
		}
		value := start
		if end != "" {
			value += ".." + end
		}
		var err error
		if field == "scheduled" {
			line, err = task.EditDateTokens(line, value, "", value == "", false)
		} else {
			line, err = task.EditDateTokens(line, "", value, false, value == "")
		}
		if err != nil {
			return "", err
		}
	}
	if idx >= 0 {
		lines[idx] = line + cr
		return strings.Join(lines, "\n"), nil
	}
	sep := "\n"
	if strings.Contains(string(d.Bytes), "\r\n") {
		sep = "\r\n"
	}
	if f.Parent != "" {
		return a.child(d, r.PathValue("z"), f.Parent, line, sep)
	}
	source := string(d.Bytes)
	if !strings.HasSuffix(source, "\n") {
		source += sep
	}
	return source + line + sep, nil
}
