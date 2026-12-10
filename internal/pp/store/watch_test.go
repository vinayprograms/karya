//go:build linux || darwin

package store

import (
	"context"
	"github.com/fsnotify/fsnotify"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func changed(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for directory change")
	}
}
func TestWatchExternal(t *testing.T) {
	s, p, root, _ := setup(t)
	r := must(s.CreateZettel(p, "first"))
	f := must(s.Files(p))[0]
	ch, stop := s.Changes()
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Watch(ctx) }()
	defer func() { cancel(); expect(t, <-done, nil) }()
	changed(t, ch)
	generation := s.Generation()
	base := filepath.Join(root, "alpha", "notes", f.Timestamp)
	ok(os.WriteFile(filepath.Join(base, "attachment"), nil, 0600))
	ok(os.WriteFile(filepath.Join(root, "alpha", "other.md"), nil, 0600))
	ok(os.WriteFile(filepath.Join(root, ".hidden", "hidden"), nil, 0600))
	select {
	case <-ch:
		t.Fatal("out-of-scope hint")
	case <-time.After(180 * time.Millisecond):
	}
	for range 8 {
		ok(os.WriteFile(filepath.Join(base, "draft"), []byte("# replaced"), 0600))
		ok(os.Rename(filepath.Join(base, "draft"), filepath.Join(base, "README.md")))
	}
	changed(t, ch)
	if s.Generation() != generation+1 {
		t.Fatal("burst not coalesced")
	}
	_, e := s.Read(p, r.FileID)
	expect(t, e, ErrNotFound)
	fs := must(s.Files(p))
	if len(fs) != 1 || fs[0].Title != "replaced" {
		t.Fatal(fs)
	}
	ok(os.Rename(filepath.Join(root, "alpha"), filepath.Join(root, "new-project")))
	changed(t, ch)
	_, e = s.Files(p)
	expect(t, e, ErrNotFound)
	ok(os.WriteFile(filepath.Join(root, "new-project", "notes", f.Timestamp, "README.md"), []byte("# again"), 0600))
	changed(t, ch)
}
func TestOverflowReconcilesWithoutEventNames(t *testing.T) {
	s, p, r, _ := setup(t)
	first := must(s.CreateZettel(p, "first"))
	f := must(s.Files(p))[0]
	w := must(fsnotify.NewWatcher())
	ws := &watchSet{w, map[key]watchEntry{}}
	defer func() {
		for k, v := range ws.entries {
			ws.drop(k, v)
		}
		w.Close()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	ch, stop := s.Changes()
	defer stop()
	events := make(chan fsnotify.Event)
	errs := make(chan error)
	done := make(chan error, 1)
	go func() { done <- s.watch(ctx, ws, events, errs) }()
	changed(t, ch)
	ok(os.RemoveAll(filepath.Join(r, "alpha", "notes", f.Timestamp)))
	errs <- fsnotify.ErrEventOverflow
	changed(t, ch)
	_, e := s.Read(p, first.FileID)
	expect(t, e, ErrNotFound)
	cancel()
	expect(t, <-done, nil)
}
