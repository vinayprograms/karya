//go:build linux

package store

import (
	"context"
	"io"
	"os"
	"path/filepath"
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
