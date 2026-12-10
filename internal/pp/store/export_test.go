//go:build linux || darwin

package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStrictSnapshot(t *testing.T) {
	s, p, root, _ := setup(t)
	must(s.CreateZettel(p, "one"))
	must(s.CreateZettel(p, "two"))
	files, docs, e := s.SnapshotSources(context.Background(), p)
	if e != nil || len(files) != 2 || len(docs) != 2 {
		t.Fatal(files, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e = s.SnapshotSources(ctx, p); e != context.Canceled {
		t.Fatal(e)
	}
	old := readSource
	defer func() { readSource = old }()
	count := 0
	ctx, cancel = context.WithCancel(context.Background())
	readSource = func(r io.Reader) ([]byte, error) { count++; b, e := old(r); cancel(); return b, e }
	_, _, e = s.SnapshotSources(ctx, p)
	if e != context.Canceled || count != 1 {
		t.Fatal(e, count)
	}
	readSource = old
	fs := must(s.Files(p))
	os.Remove(filepath.Join(root, "alpha", "notes", fs[0].Timestamp, "README.md"))
	if _, _, e = s.SnapshotSources(context.Background(), p); e == nil {
		t.Fatal("missing source silently omitted")
	}
}

type exportCancelContext struct {
	context.Context
	calls, after int
}

func (c *exportCancelContext) Err() error {
	c.calls++
	if c.calls >= c.after {
		return context.Canceled
	}
	return nil
}
func TestSnapshotBranches(t *testing.T) {
	s, p, root, _ := setup(t)
	if _, _, e := s.SnapshotSources(context.Background(), "unknown"); e == nil {
		t.Fatal("unknown")
	}
	if _, _, e := s.SnapshotSources(context.Background(), p); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.SnapshotSources(&exportCancelContext{Context: context.Background(), after: 2}, p); e != context.Canceled {
		t.Fatal(e)
	}
	notes := filepath.Join(root, "alpha", "notes")
	ok(os.WriteFile(notes, []byte("not directory"), 0600))
	if _, _, e := s.SnapshotSources(context.Background(), p); e == nil {
		t.Fatal("unsafe notes")
	}
	ok(os.Remove(notes))
	ok(os.Mkdir(notes, 0700))
	old := readNames
	readNames = func(*os.File, int) ([]string, error) { return nil, errors.New("read") }
	if _, _, e := s.SnapshotSources(context.Background(), p); e == nil {
		t.Fatal("names error")
	}
	readNames = old
	readNames = func(*os.File, int) ([]string, error) { return make([]string, 10001), nil }
	if _, _, e := s.SnapshotSources(context.Background(), p); e != ErrTooLarge {
		t.Fatal(e)
	}
	readNames = old
	ok(os.Mkdir(filepath.Join(notes, "irrelevant"), 0700))
	if _, _, e := s.SnapshotSources(&exportCancelContext{Context: context.Background(), after: 4}, p); e != context.Canceled {
		t.Fatal(e)
	}
	for i := 0; i < 17; i++ {
		d := filepath.Join(notes, fmt.Sprintf("20260101%06d", i))
		ok(os.Mkdir(d, 0700))
		ok(os.WriteFile(filepath.Join(d, "README.md"), []byte("# Title\n"+strings.Repeat("x", (2<<20)-8)), 0600))
	}
	if _, _, e := s.SnapshotSources(context.Background(), p); e != ErrTooLarge {
		t.Fatal(e)
	}
}
