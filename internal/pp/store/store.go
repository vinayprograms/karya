// Package store grants access only to discovered project zettels.
package store

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/zet"
)

var readSource = io.ReadAll
var readNames = (*os.File).Readdirnames

const MaxBytes = 2 << 20

var (
	ErrUnavailable = errors.New("storage unavailable")
	ErrNotFound    = errors.New("unknown project or file")
	ErrConflict    = errors.New("source changed")
	ErrInvalid     = errors.New("invalid note")
	ErrTooLarge    = errors.New("note exceeds size limit")
)

type Project struct{ ID, Name string }
type File struct{ ID, Timestamp, Title string }
type Document struct {
	Bytes    []byte
	Revision string
	ReadOnly bool
}
type Result struct {
	FileID, Revision string
	Warnings         []string
}
type key struct{ dev, ino uint64 }
type record struct {
	id      string
	lineage [3]key
}
type project struct {
	record
	name  string
	files map[string]record
}
type Store struct {
	generation uint64
	views      map[chan struct{}]bool
	cfg        *config.Config
	secret     string
	mu         sync.Mutex
	root       *os.File
	projects   map[string]*project
	issued     map[string]bool
}

func Open(c *config.Config) (*Store, error) {
	if c == nil {
		return nil, ErrUnavailable
	}
	r, e := openRoot(c.Directories.Projects)
	if e != nil {
		return nil, ErrUnavailable
	}
	s := &Store{cfg: c, secret: token(), root: r, projects: map[string]*project{}, issued: map[string]bool{}}
	if _, e = s.Projects(); e != nil {
		r.Close()
		return nil, e
	}
	return s, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root != nil {
		s.root.Close()
		s.root = nil
	}
	return nil
}
func token() string {
	var b [16]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func (s *Store) id() string {
	for {
		id := token()
		if !s.issued[id] {
			s.issued[id] = true
			return id
		}
	}
}
func names(f *os.File) ([]string, error) {
	d, e := dir(f, ".")
	if e != nil {
		return nil, ErrUnavailable
	}
	defer d.Close()
	n, e := readNames(d, -1)
	if e != nil {
		return nil, ErrUnavailable
	}
	sort.Strings(n)
	return n, nil
}
func (s *Store) Projects() ([]Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listProjects()
}
func (s *Store) listProjects() ([]Project, error) {
	if s.root == nil {
		return nil, ErrUnavailable
	}
	ns, e := names(s.root)
	if e != nil {
		return nil, e
	}
	next := map[string]*project{}
	var out []Project
	for _, n := range ns {
		if strings.HasPrefix(n, ".") {
			continue
		}
		d, e := openDirectory(s.root, s.root, n)
		if e != nil {
			continue
		}
		k := identity(d)
		d.Close()
		p := s.projects[n]
		if p == nil || p.lineage[0] != k {
			p = &project{record: record{id: s.id(), lineage: [3]key{k}}, name: n, files: map[string]record{}}
		}
		next[n] = p
		out = append(out, Project{p.id, n})
	}
	s.projects = next
	return out, nil
}
func (s *Store) project(id string) (*project, *os.File, error) {
	if s.root != nil {
		for n, p := range s.projects {
			if p.id == id {
				d, e := openDirectory(s.root, s.root, n)
				if e == nil {
					if identity(d) == p.lineage[0] {
						return p, d, nil
					}
					d.Close()
				}
				delete(s.projects, n)
				break
			}
		}
	}
	return nil, nil, ErrNotFound
}
func revision(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func title(b []byte) (string, error) {
	if len(b) > MaxBytes {
		return "", ErrTooLarge
	}
	line, _, _ := bytes.Cut(b, []byte("\n"))
	line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
	if !bytes.HasPrefix(line, []byte("# ")) || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", ErrInvalid
	}
	t := strings.TrimSpace(string(line[2:]))
	if t == "" || strings.ContainsRune(t, '\r') {
		return "", ErrInvalid
	}
	return t, nil
}

type target struct {
	notes, parent, leaf *os.File
	destination         *os.File
	name                string
	lineage             [3]key
	doc                 Document
	title               string
}

func (t *target) close() {
	t.leaf.Close()
	if t.destination != t.parent {
		t.destination.Close()
	}
	t.parent.Close()
	t.notes.Close()
}
func (s *Store) load(d *os.File, n string) (*target, error) {
	a, e := openDirectory(s.root, d, "notes")
	if e != nil {
		return nil, ErrNotFound
	}
	p, e := openDirectory(s.root, a, n)
	if e != nil {
		a.Close()
		return nil, ErrNotFound
	}
	f, destination, name, e := openSource(s.root, p, "README.md")
	if e != nil {
		p.Close()
		a.Close()
		return nil, ErrNotFound
	}
	if destination == nil {
		destination = p
	}
	t := &target{notes: a, parent: p, leaf: f, destination: destination, name: name, lineage: [3]key{identity(a), identity(p), identity(f)}}
	b, e := readSource(io.LimitReader(f, MaxBytes+1))
	if e != nil {
		t.close()
		return nil, ErrUnavailable
	}
	t.title, e = title(b)
	if e != nil {
		t.close()
		return nil, e
	}
	st, _ := t.leaf.Stat()
	parent, _ := t.destination.Stat()
	t.doc = Document{Bytes: b, Revision: revision(b), ReadOnly: st.Mode().Perm()&0222 == 0 || parent.Mode().Perm()&0222 == 0}
	return t, nil
}
func (s *Store) scan(p *project, d *os.File) ([]File, error) { return s.scanNotes(p, d, nil) }
func (s *Store) scanNotes(p *project, d *os.File, visit func(File, Document)) ([]File, error) {
	a, e := openDirectory(s.root, d, "notes")
	if errors.Is(e, os.ErrNotExist) {
		p.files = map[string]record{}
		return nil, nil
	}
	if e != nil {
		return nil, ErrUnavailable
	}
	ns, e := names(a)
	a.Close()
	if e != nil {
		return nil, e
	}
	next := map[string]record{}
	var out []File
	for i := len(ns) - 1; i >= 0; i-- {
		n := ns[i]
		if !zet.IsValidZettelID(n) {
			continue
		}
		t, e := s.load(d, n)
		if e != nil {
			continue
		}
		r := p.files[n]
		if r.id == "" || r.lineage != t.lineage {
			r = record{s.id(), t.lineage}
		}
		next[n] = r
		file := File{r.id, n, t.title}
		doc := t.doc
		t.close()
		if visit != nil {
			visit(file, doc)
		} else {
			out = append(out, file)
		}
	}
	p.files = next
	return out, nil
}

// VisitNotes streams eligible documents in catalogue order from one anchored scan.
// visit runs under the store lock; it must not call back into the store.
func (s *Store) VisitNotes(id string, visit func(File, Document)) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(id)
	if e != nil {
		return Project{}, e
	}
	defer d.Close()
	_, e = s.scanNotes(p, d, visit)
	return Project{id, p.name}, e
}
func (s *Store) Files(id string) ([]File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(id)
	if e != nil {
		return nil, e
	}
	defer d.Close()
	return s.scan(p, d)
}
func (s *Store) resolve(p *project, d *os.File, id string) (string, *target, error) {
	for n, r := range p.files {
		if r.id == id {
			t, e := s.load(d, n)
			if e != nil {
				return "", nil, ErrConflict
			}
			if t.lineage != r.lineage {
				t.close()
				return "", nil, ErrConflict
			}
			return n, t, nil
		}
	}
	return "", nil, ErrNotFound
}
func (s *Store) Read(pid, fid string) (Document, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(pid)
	if e != nil {
		return Document{}, e
	}
	defer d.Close()
	_, t, e := s.resolve(p, d, fid)
	if e != nil {
		return Document{}, e
	}
	defer t.close()
	return t.doc, nil
}
func (s *Store) Replace(pid, fid, rev string, b []byte) (Result, error) {
	return s.mutate(pid, fid, rev, func([]byte) ([]byte, error) { return b, nil })
}
func (s *Store) mutate(pid, fid, rev string, change func([]byte) ([]byte, error)) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(pid)
	if e != nil {
		return Result{}, e
	}
	defer d.Close()
	guard, e := lock(d)
	if e != nil {
		return Result{}, ErrUnavailable
	}
	defer guard.Close()
	n, t, e := s.resolve(p, d, fid)
	if e != nil {
		return Result{}, e
	}
	defer t.close()
	sourceGuard, e := lockSource(t.destination)
	if e != nil {
		return Result{}, ErrUnavailable
	}
	defer sourceGuard.Close()
	if t.doc.Revision != rev {
		return Result{}, ErrConflict
	}
	b, e := change(t.doc.Bytes)
	if e != nil {
		return Result{}, e
	}
	nt, e := title(b)
	if e != nil {
		return Result{}, e
	}
	r := Result{FileID: fid, Revision: revision(b)}
	st, _ := t.leaf.Stat()
	check := func() error {
		_, fresh, e := s.project(pid)
		if e != nil {
			return ErrConflict
		}
		defer fresh.Close()
		_, v, e := s.resolve(p, fresh, fid)
		if e != nil {
			return ErrConflict
		}
		defer v.close()
		if v.doc.Revision != rev || v.name != t.name || identity(v.destination) != identity(t.destination) {
			return ErrConflict
		}
		return nil
	}
	if bytes.Equal(t.doc.Bytes, b) {
		if e := check(); e != nil {
			return Result{}, e
		}
		return r, nil
	}
	k, w, e := install(t.destination, t.name, b, st.Mode().Perm(), check)
	if e != nil {
		return Result{}, e
	}
	v := p.files[n]
	v.lineage[2] = k
	p.files[n] = v
	r.Warnings = w
	if nt != t.title {
		s.index(p, d, t.notes, &r)
	}
	s.notify()
	return r, nil
}
func (s *Store) index(p *project, d, a *os.File, r *Result) {
	fs, e := s.scan(p, d)
	if e == nil {
		zs := make([]zet.Zettel, len(fs))
		for i, f := range fs {
			zs[i] = zet.Zettel{ID: f.Timestamp, Title: f.Title}
		}
		e = indexWrite(a, zet.RenderIndex(zs))
	}
	if e != nil {
		r.Warnings = append(r.Warnings, "source saved; rebuild project notes index")
	}
}
func (s *Store) CreateZettel(pid, ttl string) (Result, error) {
	if strings.TrimSpace(ttl) == "" || strings.ContainsAny(ttl, "\r\n") {
		return Result{}, ErrInvalid
	}
	b := []byte("# " + ttl + "\n\n\n")
	if _, e := title(b); e != nil {
		return Result{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(pid)
	if e != nil {
		return Result{}, e
	}
	defer d.Close()
	guard, e := lock(d)
	if e != nil {
		return Result{}, ErrUnavailable
	}
	defer guard.Close()
	if e = mkdir(d, "notes"); e != nil && !errors.Is(e, os.ErrExist) {
		return Result{}, ErrUnavailable
	}
	a, e := openDirectory(s.root, d, "notes")
	if e != nil {
		return Result{}, ErrUnavailable
	}
	defer a.Close()
	now := time.Now().UTC()
	for i := 0; i < 60; i++ {
		n := now.Add(time.Duration(i) * time.Second).Format("20060102150405")
		if e = mkdir(a, n); errors.Is(e, os.ErrExist) {
			continue
		}
		if e != nil {
			return Result{}, ErrUnavailable
		}
		q, e := dir(a, n)
		if e != nil {
			return Result{}, ErrUnavailable
		}
		defer q.Close()
		f, e := exclusive(q, "README.md")
		if e != nil {
			cleanDirectory(a, n, q)
			return Result{}, ErrUnavailable
		}
		k := identity(f)
		_, e = f.Write(b)
		if e == nil {
			e = syncFile(f)
		}
		ce := f.Close()
		if e != nil || ce != nil {
			cleanup(q, "README.md", k)
			cleanDirectory(a, n, q)
			return Result{}, ErrUnavailable
		}
		r := Result{FileID: s.id(), Revision: revision(b)}
		if syncDir(q) != nil || syncDir(a) != nil || syncDir(d) != nil {
			r.Warnings = []string{"source saved; directory sync failed"}
		}
		p.files[n] = record{r.FileID, [3]key{identity(a), identity(q), k}}
		s.index(p, d, a, &r)
		s.notify()
		return r, nil
	}
	return Result{}, ErrConflict
}
