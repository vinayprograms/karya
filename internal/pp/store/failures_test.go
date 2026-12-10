//go:build linux || darwin

package store

import (
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Inject failures at syscall boundaries instead of depending on disk quotas,
// root privileges, or timing races against the final revision recheck.
func swap[T any](p *T, v T) func() { old := *p; *p = v; return func() { *p = old } }
func TestFaults(t *testing.T) {
	s, p, root, c := setup(t)
	r := must(s.CreateZettel(p, "initial"))
	f := must(s.Files(p))[0]
	base := filepath.Join(root, "alpha")
	notes := filepath.Join(base, "notes")
	note := filepath.Join(notes, f.Timestamp, "README.md")
	fail := unix.EIO
	t.Run("enumeration", func(t *testing.T) {
		defer swap(&readNames, func(*os.File, int) ([]string, error) { return nil, fail })()
		_, e := Open(c)
		expect(t, e, ErrUnavailable)
		_, e = s.Files(p)
		expect(t, e, ErrUnavailable)
	})
	t.Run("open-directory", func(t *testing.T) {
		defer swap(&openAt, func(fd int, n string, fl int, m uint32) (int, error) {
			if n == "." {
				return -1, fail
			}
			return unix.Openat(fd, n, fl, m)
		})()
		_, e := s.Projects()
		expect(t, e, ErrUnavailable)
	})
	t.Run("read", func(t *testing.T) {
		defer swap(&readSource, func(io.Reader) ([]byte, error) { return nil, fail })()
		_, e := s.Read(p, f.ID)
		expect(t, e, ErrConflict)
	})
	_, e := s.Read("?", f.ID)
	expect(t, e, ErrNotFound)
	t.Run("lock", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "relative")
		_, e := s.Replace(p, f.ID, r.Revision, nil)
		expect(t, e, ErrUnavailable)
		_, e = s.CreateZettel(p, "x")
		expect(t, e, ErrUnavailable)
	})
	for _, name := range []string{"exclusive-temp", "sync-temp", "rename", "recheck-project", "recheck-file", "recheck-hash"} {
		t.Run(name, func(t *testing.T) {
			switch name {
			case "exclusive-temp":
				defer swap(&openAt, func(fd int, n string, fl int, m uint32) (int, error) {
					if strings.HasPrefix(n, ".pp-") {
						return -1, fail
					}
					return unix.Openat(fd, n, fl, m)
				})()
			case "sync-temp":
				defer swap(&syncFile, func(*os.File) error { return fail })()
			case "rename":
				defer swap(&renameAt, func(int, string, int, string) error { return fail })()
			default:
				defer swap(&syncFile, func(fp *os.File) error {
					switch name {
					case "recheck-project":
						ok(os.Rename(base, base+".away"))
					case "recheck-file":
						ok(os.Rename(note, note+".away"))
					case "recheck-hash":
						ok(os.WriteFile(note, []byte("# changed"), 0600))
					}
					return fp.Sync()
				})()
				defer func() {
					switch name {
					case "recheck-project":
						ok(os.Rename(base+".away", base))
						p = must(s.Projects())[0].ID
						f = must(s.Files(p))[0]
					case "recheck-file":
						ok(os.Rename(note+".away", note))
					case "recheck-hash":
						ok(os.WriteFile(note, []byte("# initial\n\n\n"), 0600))
					}
				}()
			}
			_, e := s.Replace(p, f.ID, r.Revision, []byte("# new"))
			if strings.HasPrefix(name, "recheck") {
				expect(t, e, ErrConflict)
			} else {
				expect(t, e, ErrUnavailable)
				if string(must(os.ReadFile(note))) != "# initial\n\n\n" {
					t.Fatal("pre-rename failure damaged note")
				}
			}
		})
	}
	t.Run("durability", func(t *testing.T) {
		defer swap(&syncDir, func(*os.File) error { return fail })()
		r = must(s.Replace(p, f.ID, r.Revision, []byte("# renamed")))
		if len(r.Warnings) != 2 {
			t.Fatal(r)
		}
		rr := must(s.CreateZettel(p, "new"))
		if len(rr.Warnings) != 2 {
			t.Fatal(rr)
		}
	})
	for _, step := range []string{"notes", "id", "open-id", "open-leaf", "sync-leaf"} {
		t.Run(step, func(t *testing.T) {
			switch step {
			case "notes", "id":
				defer swap(&makeDir, func(fd int, n string, m uint32) error {
					if (step == "notes") == (n == "notes") {
						return fail
					}
					return unix.Mkdirat(fd, n, m)
				})()
			case "open-id", "open-leaf":
				defer swap(&openAt, func(fd int, n string, fl int, m uint32) (int, error) {
					if step == "open-id" && len(n) == 14 && n[0] >= '0' && n[0] <= '9' || step == "open-leaf" && n == "README.md" && fl&unix.O_EXCL != 0 {
						return -1, fail
					}
					return unix.Openat(fd, n, fl, m)
				})()
			default:
				defer swap(&syncFile, func(*os.File) error { return fail })()
			}
			_, e := s.CreateZettel(p, "new")
			expect(t, e, ErrUnavailable)
		})
	}
	t.Run("full-minute", func(t *testing.T) {
		now := time.Now().UTC()
		for i := 0; i < 62; i++ {
			ok(os.MkdirAll(filepath.Join(notes, now.Add(time.Duration(i)*time.Second).Format("20060102150405")), 0700))
		}
		_, e := s.CreateZettel(p, "new")
		expect(t, e, ErrConflict)
	})
	ok(os.Rename(notes, notes+".away"))
	_, e = s.Read(p, f.ID)
	expect(t, e, ErrConflict)
}
func TestLocksAndIndexRaces(t *testing.T) {
	s, _, root, _ := setup(t)
	project := must(os.Open(filepath.Join(root, "alpha")))
	defer project.Close()
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	_, e := lock(project)
	if e == nil {
		t.Fatal("no home")
	}
	t.Setenv("HOME", root)
	must(lock(project)).Close()
	t.Run("unavailable-root", func(t *testing.T) {
		defer swap(&openSlash, func(string) (*os.File, error) { return nil, unix.EIO })()
		_, e := openRoot(root)
		expect(t, e, unix.EIO)
		_, e = lock(project)
		expect(t, e, unix.EIO)
	})
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	ok(os.WriteFile(os.Getenv("XDG_STATE_HOME"), nil, 0600))
	_, e = lock(project)
	if e == nil {
		t.Fatal("regular state")
	}
	ok(os.Remove(os.Getenv("XDG_STATE_HOME")))
	ld := filepath.Join(os.Getenv("XDG_STATE_HOME"), "karya-pp-locks")
	ok(os.MkdirAll(ld, 0755))
	ok(os.Chmod(ld, 0755))
	_, e = lock(project)
	expect(t, e, ErrUnavailable)
	ok(os.Chmod(ld, 0700))
	k := identity(project)
	n := filepath.Join(ld, fmt.Sprintf("%x-%x.lock", k.dev, k.ino))
	ok(os.Symlink(root, n))
	_, e = lock(project)
	if e == nil {
		t.Fatal("symlink lock")
	}
	ok(os.Remove(n))
	ok(os.WriteFile(n, nil, 0644))
	ok(os.Chmod(n, 0644))
	_, e = lock(project)
	expect(t, e, ErrUnavailable)
	idx := filepath.Join(root, "alpha", "README.md")
	for _, scenario := range []string{"missing", "replaced", "appeared"} {
		if scenario != "appeared" {
			ok(os.WriteFile(idx, []byte("old"), 0644))
		}
		t.Run(scenario, func(t *testing.T) {
			defer swap(&syncFile, func(f *os.File) error {
				if scenario != "appeared" {
					ok(os.Rename(idx, idx+".old"))
				}
				if scenario != "missing" {
					ok(os.WriteFile(idx, []byte("other"), 0600))
				}
				return f.Sync()
			})()
			expect(t, indexWrite(project, []byte("# Index")), ErrConflict)
		})
		os.Remove(idx)
	}
	dead := must(os.Open(root))
	dead.Close()
	defer func() {
		if recover() == nil {
			t.Error("invalid owned handle")
		}
	}()
	_ = s
	stat(dead)
}
func TestAmbiguousEdits(t *testing.T) {
	s, p, _, _ := setup(t)
	r := must(s.CreateZettel(p, "ok"))
	f := TaskFields{Keyword: str("TODO"), Title: str("x @s:2026-01-01 @s:2026-01-02"), Scheduled: str("2026-01-03")}
	_, e := s.AppendTask(p, r.FileID, r.Revision, f)
	expect(t, e, ErrInvalid)
	r = must(s.Replace(p, r.FileID, r.Revision, []byte("# x\nTODO: x @s:2026-01-01 @s:2026-01-02\nTODO: phrase #phrase")))
	ts := must(s.Tasks(p, r.FileID, r.Revision))
	_, e = s.EditTask(p, r.FileID, r.Revision, ts[0].ID, TaskFields{Scheduled: f.Scheduled})
	expect(t, e, ErrInvalid)
	_, e = s.EditTask(p, r.FileID, r.Revision, ts[1].ID, TaskFields{Title: str("new")})
	expect(t, e, ErrInvalid)
}
