package pp

import (
	"errors"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp/store"
	"io/fs"
	"strings"
	"testing"
	"time"
)

type plannerDB struct {
	pe, fe, re error
	body       string
}

func (d plannerDB) Projects() ([]store.Project, error) {
	return []store.Project{{ID: "p", Name: "Garden"}}, d.pe
}
func (d plannerDB) Files(string) ([]store.File, error) {
	return []store.File{{ID: "z", Title: "Bed"}}, d.fe
}
func (d plannerDB) Read(string, string) (store.Document, error) {
	return store.Document{Bytes: []byte(d.body), Revision: "rev"}, d.re
}
func TestStoreReader(t *testing.T) {
	cfg := &config.Config{}
	cfg.Todo.Active = []string{"NEXT"}
	first := time.Date(2026, 6, 2, 0, 0, 0, 0, time.Local)
	last := first.AddDate(0, 0, 6)
	body := "# Heading\n> quote\n- item\n* another\n```\nNEXT: hidden\n```\n~~~\ncode\n~~~\nNEXT: Work @s:2026-06-02T09:00 @d:2026-06-03..2026-06-04 >> me, you\nNEXT: Bad @s:bad!!\nNEXT: No date\nNEXT: Due @d:2026-06-02\n"
	for _, db := range []plannerDB{{body: body}, {pe: store.ErrNotFound}, {fe: store.ErrNotFound}, {re: store.ErrNotFound}, {pe: errors.New("broken")}, {body: strings.Repeat("x", store.MaxBytes+1)}} {
		r := NewStoreReader(db, cfg)
		p, e := r.Project("p", first, last)
		d, de := r.Document("p", "z")
		if db.pe != nil || db.fe != nil || db.re != nil {
			if e == nil || de == nil {
				t.Fatal("expected errors")
			}
			continue
		}
		if e != nil || de != nil {
			t.Fatal(e, de)
		}
		if db.body == body {
			if len(p.Tasks) != 4 || len(d.Tasks) != 4 || len(p.Tasks[0].Occurrences) != 3 || len(p.Diagnostics) != 1 {
				t.Fatalf("%+v", p)
			}
			if p.Tasks[0].Occurrences[2].Label != "Deadline" {
				t.Fatal(p.Tasks[0])
			}
		}
	}
	clipped := NewStoreReader(plannerDB{body: "# Heading\nNEXT: Range @s:2026-06-01..2026-07-01\n"}, cfg)
	if p, e := clipped.Project("p", first, last); e != nil || len(p.Tasks[0].Occurrences) != 7 {
		t.Fatal(p, e)
	}
	r := NewStoreReader(plannerDB{}, cfg)
	if _, e := r.Project("missing", first, last); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal(e)
	}
	if _, e := r.Document("p", "missing"); !errors.Is(e, fs.ErrNotExist) {
		t.Fatal(e)
	}
}
