//go:build linux || darwin

package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlannerReadOnlyMetadata(t *testing.T) {
	s, p, root, _ := setup(t)
	r := must(s.CreateZettel(p, "Permissions"))
	f := must(s.Files(p))[0]
	path := filepath.Join(root, "alpha", "notes", f.Timestamp, "README.md")
	if must(s.Read(p, r.FileID)).ReadOnly {
		t.Fatal("writable source marked read only")
	}
	ok(os.Chmod(path, 0444))
	if !must(s.Read(p, r.FileID)).ReadOnly {
		t.Fatal("read-only source not reported")
	}
	ok(os.Chmod(path, 0600))
	ok(os.Chmod(filepath.Dir(path), 0500))
	defer func() { ok(os.Chmod(filepath.Dir(path), 0700)) }()
	if !must(s.Read(p, r.FileID)).ReadOnly {
		t.Fatal("read-only directory not reported")
	}
}
