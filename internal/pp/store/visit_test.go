//go:build linux || darwin

package store

import (
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestVisitNotes(t *testing.T) {
	s, p, r, _ := setup(t)
	a := must(s.CreateZettel(p, "a"))
	b := must(s.CreateZettel(p, "b"))
	counter := 0
	old := readSource
	defer swap(&readSource, func(r io.Reader) ([]byte, error) { counter++; return old(r) })()
	var ids []string
	project := must(s.VisitNotes(p, func(f File, d Document) {
		ids = append(ids, f.ID)
		if revision(d.Bytes) != d.Revision {
			t.Fatal("not original bytes")
		}
	}))
	if project.ID != p || project.Name != "alpha" || len(ids) != 2 || ids[0] != b.FileID || ids[1] != a.FileID || counter != 2 {
		t.Fatal(project, ids, counter)
	}
	_, e := s.VisitNotes("/forged", nil)
	expect(t, e, ErrNotFound)
	base := filepath.Join(r, "alpha", "notes")
	first := must(s.Files(p))[0]
	path := filepath.Join(base, first.Timestamp, "README.md")
	ok(os.Remove(path))
	outside := filepath.Join(t.TempDir(), "outside")
	ok(os.Symlink(outside, path))
	ok(os.WriteFile(outside, []byte("# unrelated"), 0600))
	must(s.VisitNotes(p, func(f File, d Document) {
		if f.ID != a.FileID {
			t.Fatal("followed symlink")
		}
	}))
	_, e = s.Read(p, b.FileID)
	expect(t, e, ErrNotFound)
}

// Compare the reader's former Files+Read loop and its streaming equivalent on
// the same already-discovered files, without timing fixture creation.
func BenchmarkCatalogueReads(b *testing.B) {
	root := b.TempDir()
	for i := range 1000 {
		d := filepath.Join(root, "project", "notes", fmt.Sprintf("%014d", i))
		ok(os.MkdirAll(d, 0700))
		ok(os.WriteFile(filepath.Join(d, "README.md"), []byte("# note\n"), 0600))
	}
	s := must(Open(&config.Config{Directories: config.Directories{Projects: root}}))
	defer s.Close()
	p := must(s.Projects())[0].ID
	must(s.Files(p))
	b.Run("list-and-read", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for _, f := range must(s.Files(p)) {
				must(s.Read(p, f.ID))
			}
		}
	})
	b.Run("single-pass", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			must(s.VisitNotes(p, func(File, Document) {}))
		}
	})
}
