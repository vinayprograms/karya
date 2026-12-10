//go:build linux || darwin

package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRebuildAndHints(t *testing.T) {
	s, p, r, _ := setup(t)
	ch, stop := s.Changes()
	defer stop()
	expect(t, s.RebuildIndex("?"), ErrNotFound)
	expect(t, s.RebuildIndex(p), ErrUnavailable)
	t.Run("state unavailable", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "relative")
		expect(t, s.RebuildIndex(p), ErrUnavailable)
	})
	must(s.CreateZettel(p, "ok"))
	idx := filepath.Join(r, "alpha", "notes", "README.md")
	if mode := must(os.Stat(idx)).Mode().Perm(); mode != 0600 {
		t.Fatalf("new index mode %o", mode)
	}
	ok(os.Chmod(idx, 0640))
	ok(s.RebuildIndex(p))
	if mode := must(os.Stat(idx)).Mode().Perm(); mode != 0640 {
		t.Fatalf("existing index mode %o", mode)
	}
	ok(os.Remove(idx))
	ok(os.Mkdir(idx, 0700))
	expect(t, s.RebuildIndex(p), ErrUnavailable)
	ok(os.Remove(idx))
	ok(s.RebuildIndex(p))
	if !strings.Contains(string(must(os.ReadFile(idx))), " - ok\n") {
		t.Fatal("index not repaired")
	}
	select {
	case <-ch:
	default:
		t.Fatal("no notification")
	}
	stop()
}
