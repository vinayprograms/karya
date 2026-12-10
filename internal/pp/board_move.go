package pp

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vinayprograms/karya/internal/pp/store"
	"github.com/vinayprograms/karya/internal/task"
)

type boardMoveForm struct {
	Action, CSRF, Revision, Title string
	Options                       []string
}

func (v *plannerPage) BoardMove(row plannerRow) *boardMoveForm {
	if row.ReadOnly || row.Category == "event" || row.Revision == "" || v.CSRF == "" {
		return nil
	}
	var opts []string
	for _, s := range v.Project.MoveStatuses {
		if s != row.Status {
			opts = append(opts, s)
		}
	}
	if len(opts) == 0 {
		return nil
	}
	return &boardMoveForm{Action: v.Base + "/zettels/" + row.Zettel.ID + "/tasks/" + row.ID + "/move", CSRF: v.CSRF, Revision: row.Revision, Title: row.Title, Options: opts}
}
func (a *authorService) moveTask(r *http.Request, f AuthorForm, d store.Document, idx int) (AuthorForm, int, string) {
	dest := "/projects/" + r.PathValue("p") + "?view=board"
	f.Back = dest
	status := r.PostForm.Get("status")
	fail := func(n int, msg string) (AuthorForm, int, string) { f.Conflict = true; f.Error = msg; return f, n, "" }
	if d.ReadOnly {
		return fail(403, "This source is read-only.")
	}
	if idx < 0 || d.Revision == "" || d.Revision != r.PostForm.Get("revision") {
		return fail(409, "Source changed. Reload the board before moving this task.")
	}
	if !slices.Contains(f.Statuses, status) || status == f.Status {
		return fail(422, "Choose a different configured status.")
	}
	lines := strings.Split(string(d.Bytes), "\n")
	if task.KeywordStatus(a.cfg, status) == task.Completed {
		parsed := task.ParseLine(a.cfg, lines[idx], "", "", "")
		for _, raw := range []string{parsed.ScheduledAt, parsed.DueAt} {
			if raw != "" {
				schedule, err := task.ParseSchedule(raw)
				if err != nil || schedule.Recurrence != nil {
					return fail(422, "Use todo to complete tasks with repeating or unsupported dates.")
				}
			}
		}
	}
	line, err := a.moveKeyword(d, idx, lines[idx], f.Status, status)
	if err != nil {
		if errors.Is(err, task.ErrPendingChildren) {
			return fail(409, err.Error())
		}
		return fail(422, err.Error())
	}
	lines[idx] = line
	return a.saveBoardMove(r, f, d.Revision, strings.Join(lines, "\n"), idx+1, status)
}

// Write the keyword change and its history together, or leave the source untouched.
func (a *authorService) saveBoardMove(r *http.Request, f AuthorForm, revision, source string, lineNum int, status string) (AuthorForm, int, string) {
	updated, err := task.AppendTransitionLog(source, lineNum, f.Status, status, time.Now())
	if err != nil {
		f.Conflict = true
		f.Error = err.Error()
		return f, 422, ""
	}
	result, err := a.db.Replace(r.PathValue("p"), r.PathValue("z"), revision, []byte(updated))
	if err != nil {
		f, n := authorFailure(f, err)
		return f, n, ""
	}
	f.Notice = strings.TrimSpace("Task moved. " + strings.Join(result.Warnings, "; "))
	return f, 303, f.Back
}
func (a *authorService) moveKeyword(d store.Document, idx int, line, oldStatus, status string) (string, error) {
	bad := errors.New("Unsupported task status transition.")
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
	if item == nil || item.Event(a.cfg) || task.KeywordStatus(a.cfg, status) == task.Events {
		return "", bad
	}
	if task.KeywordStatus(a.cfg, status) == task.Completed && task.PendingChildren(item, a.cfg) > 0 {
		return "", task.ErrPendingChildren
	}
	stripped, prefix := task.StripLinePrefix(line)
	if !strings.HasPrefix(stripped, oldStatus+":") {
		return "", bad
	}
	line = line[:prefix] + status + line[prefix+len(oldStatus):]
	return line, nil
}
