//go:build linux

package store

import (
	"errors"
	"github.com/vinayprograms/karya/internal/config"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func must[T any](v T, e error) T {
	if e != nil {
		panic(e)
	}
	return v
}
func ok(e error) {
	if e != nil {
		panic(e)
	}
}
func expect(t *testing.T, e, want error) {
	t.Helper()
	if !errors.Is(e, want) {
		t.Fatalf("got %v, want %v", e, want)
	}
}
func setup(t *testing.T) (*Store, string, string, *config.Config) {
	r := t.TempDir()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, n := range []string{"alpha", "beta", ".hidden"} {
		ok(os.Mkdir(filepath.Join(r, n), 0700))
	}
	c := &config.Config{Directories: config.Directories{Projects: r}, Todo: config.Todo{Active: []string{"TODO"}, Completed: []string{"DONE"}}}
	s := must(Open(c))
	t.Cleanup(func() { s.Close() })
	ps := must(s.Projects())
	if len(ps) != 2 || ps[0].Name != "alpha" {
		t.Fatal(ps)
	}
	return s, ps[0].ID, r, c
}
func TestProtectedSave(t *testing.T) {
	s, p, root, c := setup(t)
	if len(must(s.Files(p))) != 0 {
		t.Fatal("not empty")
	}
	r := must(s.CreateZettel(p, "one"))
	f := must(s.Files(p))[0]
	if f.ID != r.FileID || f.Title != "one" {
		t.Fatal(f, r)
	}
	b := []byte("\xef\xbb\xbf# title\r\n\r\nbody")
	path := filepath.Join(root, "alpha", "notes", f.Timestamp, "README.md")
	ok(os.Chmod(path, 0640))
	r = must(s.Replace(p, f.ID, r.Revision, b))
	d := must(s.Read(p, f.ID))
	if string(d.Bytes) != string(b) || d.Revision != r.Revision || must(os.Stat(path)).Mode().Perm() != 0640 {
		t.Fatal(d)
	}
	before := must(os.Stat(path))
	must(s.Replace(p, f.ID, r.Revision, b))
	if !os.SameFile(before, must(os.Stat(path))) {
		t.Fatal("no-op replaced inode")
	}
	ok(os.WriteFile(path, append(b, 'x'), 0640))
	ok(os.Chtimes(path, before.ModTime(), before.ModTime()))
	_, e := s.Replace(p, f.ID, r.Revision, b)
	expect(t, e, ErrConflict)
	other := must(s.Projects())[1]
	_, e = s.Read(other.ID, f.ID)
	expect(t, e, ErrNotFound)
	s2 := must(Open(c))
	defer s2.Close()
	p2 := must(s2.Projects())[0].ID
	f2 := must(s2.Files(p2))[0]
	if f2.ID == f.ID {
		t.Fatal("restart reused ID")
	}
	rev := must(s.Read(p, f.ID)).Revision
	ch := make(chan error, 2)
	go func() { _, e := s.Replace(p, f.ID, rev, []byte("# A")); ch <- e }()
	go func() { _, e := s2.Replace(p2, f2.ID, rev, []byte("# B")); ch <- e }()
	a, z := <-ch, <-ch
	if a == nil {
		expect(t, z, ErrConflict)
	} else {
		expect(t, a, ErrConflict)
		expect(t, z, nil)
	}
	f = must(s.Files(p))[0]
	r.Revision = must(s.Read(p, f.ID)).Revision
	index := filepath.Join(root, "alpha", "notes", "README.md")
	ok(os.Remove(index))
	ok(os.Symlink(path, index))
	r = must(s.Replace(p, f.ID, r.Revision, []byte("# New")))
	if len(r.Warnings) == 0 {
		t.Fatal("missing index warning")
	}
	ok(os.Remove(path))
	_, e = s.Replace(p, f.ID, r.Revision, b)
	expect(t, e, ErrConflict)
	must(s.Files(p))
	_, e = s.Read(p, f.ID)
	expect(t, e, ErrNotFound)
}
func TestDiscovery(t *testing.T) {
	s, p, r, _ := setup(t)
	notes := filepath.Join(r, "alpha", "notes")
	for i, n := range []string{"01000000000000", "02000000000000", "03000000000000", "04000000000000", "05000000000000", "other"} {
		d := filepath.Join(notes, n)
		ok(os.MkdirAll(d, 0700))
		f := filepath.Join(d, "README.md")
		switch i {
		case 0, 1, 5:
			ok(os.WriteFile(f, []byte("# OK"), 0600))
		case 2:
			ok(os.Symlink(filepath.Join(notes, "01000000000000", "README.md"), f))
		case 3:
			ok(os.WriteFile(f, []byte("prose"), 0600))
		case 4:
			ok(os.WriteFile(f, []byte("# hard"), 0600))
			ok(os.Link(f, filepath.Join(notes, "hard")))
		}
	}
	ok(os.Symlink(filepath.Join(notes, "01000000000000"), filepath.Join(notes, "06000000000000")))
	ok(os.Symlink(filepath.Join(r, "alpha"), filepath.Join(r, "alias")))
	ok(os.WriteFile(filepath.Join(notes, "README.md"), []byte("/forged/path"), 0600))
	if ps := must(s.Projects()); len(ps) != 2 {
		t.Fatal(ps)
	}
	fs := must(s.Files(p))
	if len(fs) != 2 || fs[0].Timestamp != "02000000000000" {
		t.Fatal(fs)
	}
	ok(os.Rename(filepath.Join(r, "alpha"), filepath.Join(r, ".old")))
	ok(os.Mkdir(filepath.Join(r, "alpha"), 0700))
	_, e := s.Files(p)
	expect(t, e, ErrNotFound)
	p = must(s.Projects())[0].ID
	ok(os.Symlink(notes+"-other", notes))
	_, e = s.Files(p)
	expect(t, e, ErrUnavailable)
	_, e = s.CreateZettel(p, "x")
	expect(t, e, ErrUnavailable)
	s.Close()
	s.Close()
	_, e = s.Projects()
	expect(t, e, ErrUnavailable)
	_, e = s.Files(p)
	expect(t, e, ErrNotFound)
}
func TestValidation(t *testing.T) {
	s, p, _, _ := setup(t)
	for _, v := range []string{" ", "x\ny", "a\r", "\xff", "\x00"} {
		_, e := s.CreateZettel(p, v)
		expect(t, e, ErrInvalid)
	}
	_, e := s.CreateZettel(p, strings.Repeat("a", MaxBytes))
	expect(t, e, ErrTooLarge)
	_, e = Open(nil)
	expect(t, e, ErrUnavailable)
	for _, path := range []string{"relative", t.TempDir() + "/missing", t.TempDir() + "/../other"} {
		_, e = Open(&config.Config{Directories: config.Directories{Projects: path}})
		expect(t, e, ErrUnavailable)
	}
	_, e = s.CreateZettel("unknown", "x")
	expect(t, e, ErrNotFound)
	r := must(s.CreateZettel(p, "ok"))
	_, e = s.Replace(p, r.FileID, r.Revision, []byte("# \n"))
	expect(t, e, ErrInvalid)
	_, e = s.Replace("?", r.FileID, r.Revision, nil)
	expect(t, e, ErrNotFound)
	_, e = s.Replace(p, "?", r.Revision, nil)
	expect(t, e, ErrNotFound)
	for _, v := range []string{"# \x00", "# \xff", "bad", "# a\rb"} {
		_, e = title([]byte(v))
		expect(t, e, ErrInvalid)
	}
}
func str(s string) *string { return &s }
func TestTasks(t *testing.T) {
	s, p, _, _ := setup(t)
	r := must(s.CreateZettel(p, "note"))
	z := r.FileID
	r = must(s.Replace(p, z, r.Revision, []byte("# note\r\n- TODO: Parent\r\n  - TODO: duplicate #tag\r\n  - TODO: duplicate #tag")))
	ts := must(s.Tasks(p, z, r.Revision))
	if len(ts) != 3 || ts[1].ID == ts[2].ID {
		t.Fatal(ts)
	}
	_, e := s.EditTask(p, z, r.Revision, ts[0].ID, TaskFields{Keyword: str("DONE")})
	expect(t, e, ErrConflict)
	r = must(s.EditTask(p, z, r.Revision, ts[2].ID, TaskFields{Keyword: str("DONE"), Scheduled: str("2026-10-12"), Due: str("2026-10-13"), Title: str("changed")}))
	b := string(must(s.Read(p, z)).Bytes)
	if !strings.Contains(b, "TODO: duplicate #tag\r\n  - DONE: changed @s:2026-10-12 @d:2026-10-13 #tag") {
		t.Fatal(b)
	}
	_, e = s.EditTask(p, z, r.Revision, ts[2].ID, TaskFields{})
	expect(t, e, ErrNotFound)
	f := TaskFields{Keyword: str("TODO"), Title: str("new")}
	r = must(s.AppendTask(p, z, r.Revision, f))
	if !strings.HasSuffix(string(must(s.Read(p, z)).Bytes), "\r\nTODO: new") {
		t.Fatal("newline changed")
	}
	_, e = s.Tasks(p, z, "old")
	expect(t, e, ErrConflict)
	_, e = s.Tasks(p, "?", r.Revision)
	expect(t, e, ErrNotFound)
	for _, v := range []TaskFields{{}, {Title: str(" ")}, {Keyword: str("unknown")}, {Scheduled: str("not a date!")}, {Due: str("line\nbreak")}} {
		_, e = s.AppendTask(p, z, r.Revision, v)
		expect(t, e, ErrInvalid)
	}
	_, e = s.EditTask(p, z, r.Revision, "?", TaskFields{Keyword: str("bad")})
	expect(t, e, ErrInvalid)
	r = must(s.Replace(p, z, r.Revision, []byte("# x\n")))
	must(s.AppendTask(p, z, r.Revision, f))
	_, e = s.AppendTask(p, z, r.Revision, f)
	expect(t, e, ErrConflict)
}
func TestTickets(t *testing.T) {
	s, p, _, _ := setup(t)
	f := NewForms()
	now := time.Now()
	f.now = func() time.Time { return now }
	id := must(f.Issue("browser", p))
	for _, key := range [][3]string{{"x", p, id}, {"browser", "x", id}, {"browser", p, "x"}} {
		_, e := f.Create(s, key[0], key[1], key[2], "title")
		expect(t, e, ErrConflict)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 10)
	for range 10 {
		wg.Add(1)
		go func() { defer wg.Done(); ids <- must(f.Create(s, "browser", p, id, "ok")).FileID }()
	}
	wg.Wait()
	close(ids)
	fs := must(s.Files(p))
	if len(fs) != 1 {
		t.Fatal(fs)
	}
	for id := range ids {
		if id != fs[0].ID {
			t.Fatal(id)
		}
	}
	for range 127 {
		must(f.Issue("browser", p))
	}
	_, e := f.Issue("browser", p)
	expect(t, e, ErrUnavailable)
	now = now.Add(10 * time.Minute)
	_, e = f.Create(s, "browser", p, id, "title")
	expect(t, e, ErrConflict)
	must(f.Issue("browser", p))
	if len(f.tickets) != 1 {
		t.Fatal("expired tickets retained")
	}
}
