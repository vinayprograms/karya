package pp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinayprograms/karya/internal/pp/store"
	"github.com/vinayprograms/karya/internal/task"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MountExport mounts review and download under Guard, using the same planner
// collection and ordering as the local screen. It has no filesystem API.
func MountExport(reader PlannerReader, now func() time.Time) func(*http.ServeMux) {
	review := ExportReview{Key: []byte(random()), Token: CSRFToken, Check: func(r *http.Request, t string) bool {
		return CSRFToken(r) != "" && (r.Method == "GET" || hmac.Equal([]byte(CSRFToken(r)), []byte(t)))
	}, Select: func(r *http.Request, q url.Values) (ExportSelection, int, error) {
		return selectExport(r, reader, now(), q)
	}}
	return func(m *http.ServeMux) { m.Handle(planPath+"/export", review) }
}
func selectExport(r *http.Request, reader PlannerReader, now time.Time, q url.Values) (s ExportSelection, status int, err error) {
	invalid := errors.New("invalid selection")
	page := 1
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	opts := map[string][]string{"view": {"", "list", "agenda", "board", "timeline", "grid"}, "scope": {"", "all", "window"}, "sort": {"", "deadline"}, "field": {"", "scheduled", "deadline"}, "window": {"", "day", "week"}}
	for k, v := range q {
		if len(v) != 1 || !utf8.ValidString(v[0]) || len(v[0]) > 1024 || strings.ContainsAny(v[0], "\r\n\x00") {
			return s, 422, invalid
		}
		if allowed, ok := opts[k]; ok {
			if !slices.Contains(allowed, v[0]) {
				return s, 422, invalid
			}
			continue
		}
		switch k {
		case "date":
			start, err = time.ParseInLocation(time.DateOnly, v[0], now.Location())
			if err != nil {
				return s, 422, invalid
			}
		case "page":
			page, err = strconv.Atoi(v[0])
			if err != nil || page < 1 || strconv.Itoa(page) != v[0] {
				return s, 422, invalid
			}
		case "zettel", "status", "tag", "assignee":
		default:
			return s, 422, invalid
		}
	}
	end := start
	if q.Get("window") != "day" {
		end = start.AddDate(0, 0, 6)
	}
	var p PlannerProject
	var e error
	manifest := ""
	if strict, ok := reader.(ExportPlannerReader); ok {
		p, manifest, e = strict.ExportProject(r.Context(), r.PathValue("p"), start, end)
	} else {
		p, e = reader.Project(r.PathValue("p"), start, end)
	}
	if errors.Is(e, store.ErrTooLarge) {
		return s, 413, e
	}
	if errors.Is(e, fs.ErrNotExist) {
		return s, 404, e
	}
	if e != nil {
		return s, 500, e
	}
	// A bare legacy review URL describes the dated Agenda. Workspace links
	// always identify the selected exportable task view explicitly.
	selection := q
	if q.Get("view") == "" {
		selection = url.Values{}
		for key, val := range q {
			selection[key] = val
		}
		selection.Set("view", "agenda")
	}
	v := plannerPage{Project: p, Q: selection}
	v.collect()
	if page > max(1, (len(v.Rows)+49)/50) {
		return s, 422, invalid
	}
	lo := (page - 1) * 50
	hi := min(lo+50, len(v.Rows))
	groups := map[string]int{}
	seen := map[[2]string]bool{}
	onPage := map[[2]string]bool{}
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	enc.Encode(start.Format(time.DateOnly))
	enc.Encode(manifest)
	for i, item := range v.Rows {
		t := item.PlannerTask
		k := [2]string{t.Zettel.ID, t.ID}
		g, ok := groups[k[0]]
		if !ok {
			g = len(groups) + 1
			groups[k[0]] = g
		}
		row := ExportRow{Title: t.Title, Status: t.Status, Scheduled: exportDate(t.Scheduled), Deadline: exportDate(t.Deadline), GroupTitle: t.Zettel.Title, GroupKey: g}
		enc.Encode(item)
		if !seen[k] {
			seen[k] = true
			s.All = append(s.All, row)
		}
		if i >= lo && i < hi && !onPage[k] {
			onPage[k] = true
			s.Page = append(s.Page, row)
		}
	}
	s.WholeProject = len(s.All) == len(p.Tasks)
	s.Revision = fmt.Sprintf("%x", hash.Sum(nil))
	s.Description = fmt.Sprintf("Window: %s through %s. Page %d.", start.Format(time.DateOnly), end.Format(time.DateOnly), page)
	if v.AllDates {
		s.Description = fmt.Sprintf("All dates including undated work. Page %d.", page)
	}
	s.Description = "Project: " + p.Title + ". " + s.Description
	for _, k := range []string{"view", "scope", "sort", "field", "zettel", "status", "tag", "assignee"} {
		if val := q.Get(k); val != "" {
			s.Description += " " + k + ": " + val + "."
		}
	}
	return s, 200, nil
}

func exportDate(s string) string {
	if s == "" {
		return ""
	}
	if _, err := task.ParseSchedule(s); err != nil {
		return "Unrecognized date"
	}
	return s
}
