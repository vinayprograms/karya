//go:build linux || darwin

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

var openSlash = os.Open
var syncDir = (*os.File).Sync
var syncFile = (*os.File).Sync
var openAt = unix.Openat
var makeDir = unix.Mkdirat
var renameAt = unix.Renameat

func fd(f *os.File) int { return int(f.Fd()) }
func at(p *os.File, n string, flags int) (*os.File, error) {
	v, e := openAt(fd(p), n, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(v), filepath.Join(p.Name(), n)), nil
}
func dir(p *os.File, n string) (*os.File, error) { return at(p, n, unix.O_DIRECTORY) }
func openRoot(path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, ErrUnavailable
	}
	for component := range strings.SplitSeq(path, "/") {
		if component == ".." {
			return nil, ErrUnavailable
		}
	}
	path, e := filepath.EvalSymlinks(path)
	if e != nil {
		return nil, e
	}
	f, e := openSlash("/")
	if e != nil {
		return nil, e
	}
	for n := range strings.SplitSeq(path, "/") {
		if n == "" || n == "." {
			continue
		}
		v, e := dir(f, n)
		f.Close()
		if e != nil {
			return nil, e
		}
		f = v
	}
	return f, nil
}
func stat(f *os.File) unix.Stat_t {
	var st unix.Stat_t
	if unix.Fstat(fd(f), &st) != nil {
		panic("invalid owned storage handle")
	}
	return st
}
func identity(f *os.File) key { s := stat(f); return key{uint64(s.Dev), s.Ino} }
func regular(p *os.File, n string) (*os.File, error) {
	f, e := at(p, n, unix.O_RDONLY)
	if e != nil {
		return nil, e
	}
	return checkedRegular(f)
}

func checkedRegular(f *os.File) (*os.File, error) {
	s := stat(f)
	if s.Mode&unix.S_IFMT != unix.S_IFREG || s.Nlink != 1 {
		f.Close()
		return nil, ErrInvalid
	}
	return f, nil
}
func mkdir(p *os.File, n string) error { return makeDir(fd(p), n, 0700) }
func exclusive(p *os.File, n string) (*os.File, error) {
	return at(p, n, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY)
}

// Lock files are persistent: unlinking one would split concurrent lockers.
func lock(project *os.File) (*os.File, error) { return lockDirectory(project, "") }

func lockSource(parent *os.File) (*os.File, error) { return lockDirectory(parent, "source-") }

func lockDirectory(directory *os.File, prefix string) (*os.File, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return nil, e
		}
		base = filepath.Join(home, ".local", "state")
	}
	if !filepath.IsAbs(base) {
		return nil, ErrUnavailable
	}
	base = filepath.Clean(base)
	var suffix []string
	for {
		resolved, e := filepath.EvalSymlinks(base)
		if e == nil {
			base = filepath.Join(append([]string{resolved}, suffix...)...)
			break
		}
		if !errors.Is(e, os.ErrNotExist) {
			return nil, e
		}
		suffix = append([]string{filepath.Base(base)}, suffix...)
		base = filepath.Dir(base)
	}
	f, e := openSlash("/")
	if e != nil {
		return nil, e
	}
	for _, n := range strings.Split(filepath.Join(base, "karya-pp-locks"), "/") {
		if n == "" {
			continue
		}
		q, e := dir(f, n)
		if errors.Is(e, os.ErrNotExist) {
			if e = mkdir(f, n); e == nil || errors.Is(e, os.ErrExist) {
				q, e = dir(f, n)
			}
		}
		f.Close()
		if e != nil {
			return nil, e
		}
		f = q
	}
	defer f.Close()
	st := stat(f)
	if st.Mode&0077 != 0 || st.Uid != uint32(os.Getuid()) {
		return nil, ErrUnavailable
	}
	k := identity(directory)
	name := fmt.Sprintf("%s%x-%x.lock", prefix, k.dev, k.ino)
	g, e := at(f, name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL)
	if errors.Is(e, os.ErrExist) {
		g, e = at(f, name, unix.O_RDWR)
	}
	if e != nil {
		return nil, e
	}
	st = stat(g)
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != uint32(os.Getuid()) || st.Mode&0077 != 0 {
		g.Close()
		return nil, ErrUnavailable
	}
	if e = unix.SetNonblock(fd(g), false); e != nil {
		g.Close()
		return nil, e
	}
	for {
		e = unix.Flock(fd(g), unix.LOCK_EX)
		if e != unix.EINTR {
			break
		}
	}
	if e != nil {
		g.Close()
		return nil, e
	}
	return g, nil
}
func cleanup(d *os.File, n string, k key) {
	f, e := regular(d, n)
	if e == nil {
		defer f.Close()
		if identity(f) == k {
			unix.Unlinkat(fd(d), n, 0)
		}
	}
}
func install(d *os.File, name string, b []byte, mode os.FileMode, check func() error) (key, []string, error) {
	n := ".pp-" + token()
	f, e := exclusive(d, n)
	if e != nil {
		return key{}, nil, ErrUnavailable
	}
	k := identity(f)
	defer cleanup(d, n, k)
	_, e = f.Write(b)
	if e == nil {
		e = f.Chmod(mode)
	}
	if e == nil {
		e = syncFile(f)
	}
	ce := f.Close()
	if e != nil || ce != nil {
		return key{}, nil, ErrUnavailable
	}
	if e = check(); e != nil {
		return key{}, nil, e
	}
	if renameAt(fd(d), n, fd(d), name) != nil {
		return key{}, nil, ErrUnavailable
	}
	if syncDir(d) != nil {
		return k, []string{"source saved; directory sync failed"}, nil
	}
	return k, nil, nil
}
func indexWrite(d *os.File, b []byte) error {
	old, e := regular(d, "README.md")
	missing := errors.Is(e, os.ErrNotExist)
	mode := os.FileMode(0600)
	if !missing {
		if e != nil {
			return ErrUnavailable
		}
		defer old.Close()
		mode = os.FileMode(stat(old).Mode).Perm()
	}
	_, w, e := install(d, "README.md", b, mode, func() error {
		f, e := regular(d, "README.md")
		if e != nil {
			if missing && errors.Is(e, os.ErrNotExist) {
				return nil
			}
			return ErrConflict
		}
		defer f.Close()
		if missing || identity(f) != identity(old) {
			return ErrConflict
		}
		return nil
	})
	if len(w) > 0 {
		return ErrUnavailable
	}
	return e
}

func cleanDirectory(a *os.File, n string, q *os.File) {
	v, e := dir(a, n)
	if e == nil {
		defer v.Close()
		if identity(v) == identity(q) {
			unix.Unlinkat(fd(a), n, unix.AT_REMOVEDIR)
		}
	}
}
