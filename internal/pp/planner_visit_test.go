package pp

import (
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"testing"
	"time"
)

type visitDB struct{ PlannerStorage }

func (visitDB) VisitNotes(_ string, visit func(store.File, store.Document)) (store.Project, error) {
	visit(store.File{ID: "z", Title: "Note"}, store.Document{Bytes: []byte("# Note\nTODO: work")})
	return store.Project{ID: "p", Name: "Work"}, nil
}
func TestProjectUsesSinglePassWhenAvailable(t *testing.T) {
	s := NewStoreReader(visitDB{}, &config.Config{Todo: config.Todo{Active: []string{"TODO"}}})
	p, e := s.Project("p", time.Time{}, time.Time{})
	if e != nil || p.ID != "p" || p.Title != "Work" || len(p.Zettels) != 1 || len(p.Tasks) != 1 || p.Tasks[0].Title != "work" {
		t.Fatal(p, e)
	}
}
