package pp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vinayprograms/karya/internal/pp/store"
)

// ExportPlannerReader adds a cancellable, strict source scan without changing
// PlannerReader. Manifest binds all eligible source revisions and status config,
// including sources whose tasks do not currently match the selected filters.
type ExportPlannerReader interface {
	ExportProject(context.Context, string, time.Time, time.Time) (PlannerProject, string, error)
}
type exportStorage interface {
	SnapshotSources(context.Context, string) ([]store.File, []store.Document, error)
}

func (s *storeReader) ExportProject(ctx context.Context, id string, first, last time.Time) (out PlannerProject, manifest string, err error) {
	if err = ctx.Err(); err != nil {
		return
	}
	// Projects validates the opaque ID; it never grants path authority.
	ps, e := s.Projects()
	if e != nil {
		return out, "", e
	}
	found := false
	for _, p := range ps {
		if p.ID == id {
			out.PlannerRef = p
			found = true
			break
		}
	}
	if !found {
		return out, "", plannerError(store.ErrNotFound)
	}
	db, ok := s.db.(exportStorage)
	if !ok {
		return out, "", fmt.Errorf("strict export storage unavailable")
	}
	files, docs, e := db.SnapshotSources(ctx, id)
	if e != nil {
		return out, "", plannerError(e)
	}
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	for _, xs := range [][]string{s.cfg.Todo.Active, s.cfg.Todo.InProgress, s.cfg.Todo.Completed, s.cfg.Todo.Someday, s.cfg.Todo.Events} {
		out.Statuses = append(out.Statuses, xs...)
		enc.Encode(xs)
	}
	for i, f := range files {
		if e = ctx.Err(); e != nil {
			return out, "", e
		}
		z := PlannerRef{f.ID, f.Title}
		out.Zettels = append(out.Zettels, z)
		enc.Encode(f)
		enc.Encode(docs[i].Revision)
		ts, _, diags := s.parse(z, docs[i], first, last)
		out.Tasks = append(out.Tasks, ts...)
		out.Diagnostics = append(out.Diagnostics, diags...)
	}
	return out, fmt.Sprintf("%x", hash.Sum(nil)), ctx.Err()
}
