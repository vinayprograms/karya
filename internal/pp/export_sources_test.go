package pp

import (
	"context"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"testing"
	"time"
)

type snapshotDB struct {
	plannerDB
	rev    string
	cancel context.CancelFunc
}

func (d snapshotDB) SnapshotSources(ctx context.Context, id string) ([]store.File, []store.Document, error) {
	if d.cancel != nil {
		d.cancel()
	}
	return []store.File{{ID: "z", Title: "Bed"}}, []store.Document{{Bytes: []byte("# Bed\nNEXT: Selected\n"), Revision: d.rev}}, d.re
}
func TestExportManifest(t *testing.T) {
	cfg := &config.Config{}
	cfg.Todo.Active = []string{"NEXT"}
	db := snapshotDB{rev: "one"}
	r := NewStoreReader(db, cfg).(ExportPlannerReader)
	p, a, e := r.ExportProject(context.Background(), "p", time.Now(), time.Now())
	if e != nil || len(p.Tasks) != 1 {
		t.Fatal(p, e)
	}
	db.rev = "changed-note-only"
	_, b, e := NewStoreReader(db, cfg).(ExportPlannerReader).ExportProject(context.Background(), "p", time.Now(), time.Now())
	if e != nil || a == b {
		t.Fatal("source revision not bound", e)
	}
	cfg.Todo.Completed = []string{"FINISHED"}
	_, c, e := NewStoreReader(db, cfg).(ExportPlannerReader).ExportProject(context.Background(), "p", time.Now(), time.Now())
	if e != nil || b == c {
		t.Fatal("configuration not bound", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e = r.ExportProject(ctx, "p", time.Now(), time.Now()); e != context.Canceled {
		t.Fatal(e)
	}
	db.cancel = cancel
	ctx, cancel = context.WithCancel(context.Background())
	db.cancel = cancel
	if _, _, e = NewStoreReader(db, cfg).(ExportPlannerReader).ExportProject(ctx, "p", time.Now(), time.Now()); e != context.Canceled {
		t.Fatal(e)
	}
}
