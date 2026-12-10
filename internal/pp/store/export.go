package store

import (
	"context"
	"errors"
	"os"

	"github.com/vinayprograms/karya/internal/zet"
)

// SnapshotSources is an export-only scan: cancellation is checked before every
// source read and every eligible source must be readable. Unlike discovery it
// never silently skips an unsafe or malformed eligible source.
func (s *Store) SnapshotSources(ctx context.Context, id string) ([]File, []Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	p, d, err := s.project(id)
	if err != nil {
		return nil, nil, err
	}
	defer d.Close()
	a, err := openDirectory(s.root, d, "notes")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, ErrUnavailable
	}
	ns, err := names(a)
	a.Close()
	if err != nil {
		return nil, nil, err
	}
	// Bound scan work independently of selected task count.
	if len(ns) > 10000 {
		return nil, nil, ErrTooLarge
	}
	next := map[string]record{}
	files := []File{}
	docs := []Document{}
	total := 0
	for i := len(ns) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		n := ns[i]
		if !zet.IsValidZettelID(n) {
			continue
		}
		t, err := s.load(d, n)
		if err != nil {
			return nil, nil, err
		}
		total += len(t.doc.Bytes)
		if total > 32<<20 {
			t.close()
			return nil, nil, ErrTooLarge
		}
		r := p.files[n]
		if r.id == "" || r.lineage != t.lineage {
			r = record{s.id(), t.lineage}
		}
		next[n] = r
		files = append(files, File{r.id, n, t.title})
		docs = append(docs, t.doc)
		t.close()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	p.files = next
	return files, docs, nil
}
