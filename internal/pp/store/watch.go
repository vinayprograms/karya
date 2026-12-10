package store

import (
	"context"
	"fmt"
	"github.com/fsnotify/fsnotify"
	"github.com/vinayprograms/karya/internal/zet"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Generation is an invalidation hint, not a document revision or write precondition.
func (s *Store) Generation() uint64 { s.mu.Lock(); defer s.mu.Unlock(); return s.generation }

var newWatcher = fsnotify.NewWatcher
var addWatch = (*fsnotify.Watcher).Add

type watchEntry struct {
	f      *os.File
	path   string
	roles  uint8
	leaves map[string]bool
}
type watchSet struct {
	w       *fsnotify.Watcher
	entries map[key]watchEntry
}

func (w *watchSet) add(f *os.File, depth int, next map[key]watchEntry) error {
	k := identity(f)
	var role uint8
	if depth >= 0 {
		role = 1 << depth
	}
	if v, ok := next[k]; ok {
		v.roles |= role
		next[k] = v
		f.Close()
		return nil
	}
	path := f.Name()
	if v, ok := w.entries[k]; ok {
		if runtime.GOOS == "linux" || path == v.path {
			v.roles, v.leaves = role, nil
			next[k] = v
			f.Close()
			return nil
		}
		w.drop(k, v)
	}
	if runtime.GOOS == "linux" {
		path = fmt.Sprintf("/proc/self/fd/%d", f.Fd())
	} else {
		opened, err := f.Stat()
		current, pathErr := os.Stat(path)
		if err != nil || pathErr != nil || !os.SameFile(opened, current) {
			f.Close()
			return ErrUnavailable
		}
		for key, entry := range w.entries {
			if entry.path == path {
				w.drop(key, entry)
				break
			}
		}
	}
	if e := addWatch(w.w, path); e != nil {
		f.Close()
		return ErrUnavailable
	}
	v := watchEntry{f: f, path: path, roles: role}
	w.entries[k] = v
	next[k] = v
	return nil
}
func (w *watchSet) drop(k key, v watchEntry) { w.w.Remove(v.path); v.f.Close(); delete(w.entries, k) }

// Register parents before enumerating their children. Names from events are
// filters only; all discovery and content reads use anchored no-follow opens.
func (s *Store) reconcile(w *watchSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.root == nil {
		return ErrUnavailable
	}
	next := map[key]watchEntry{}
	root, e := dir(s.root, ".")
	if e != nil {
		return ErrUnavailable
	}
	if e = w.add(root, 0, next); e != nil {
		return e
	}
	ps, e := s.listProjects()
	if e != nil {
		return e
	}
	for _, ref := range ps {
		p, d, e := s.project(ref.ID)
		if e != nil {
			continue
		}
		k := identity(d)
		if e = w.add(d, 1, next); e != nil {
			return e
		}
		d = next[k].f
		a, e := openDirectory(s.root, d, "notes")
		if e != nil {
			p.files = map[string]record{}
			continue
		}
		k = identity(a)
		if e = w.add(a, 2, next); e != nil {
			return e
		}
		a = next[k].f
		ns, e := names(a)
		if e != nil {
			return e
		}
		for _, n := range ns {
			if !zet.IsValidZettelID(n) {
				continue
			}
			q, e := openDirectory(s.root, a, n)
			if e != nil {
				continue
			}
			_, linkErr := readSourceLink(q)
			if linkErr == nil {
				leaf, destination, name, err := openSource(s.root, q, "README.md")
				if err == nil {
					leaf.Close()
					if destination != nil {
						key := identity(destination)
						if e = w.add(destination, -1, next); e != nil {
							q.Close()
							return e
						}
						entry := next[key]
						if entry.leaves == nil {
							entry.leaves = map[string]bool{}
						}
						entry.leaves[name] = true
						next[key] = entry
					}
				}
			}
			if e = w.add(q, 3, next); e != nil {
				return e
			}
		}
		if _, e = s.scan(p, d); e != nil {
			return e
		}
	}
	for k, v := range w.entries {
		if _, ok := next[k]; !ok {
			w.drop(k, v)
		}
	}
	w.entries = next
	return nil
}
func (w *watchSet) relevant(event fsnotify.Event) bool {
	for _, v := range w.entries {
		if event.Name == v.path {
			return true
		}
		if filepath.Dir(event.Name) != v.path {
			continue
		}
		n := filepath.Base(event.Name)
		if v.leaves[n] {
			return true
		}
		if v.roles&1 != 0 && !strings.HasPrefix(n, ".") ||
			v.roles&2 != 0 && n == "notes" ||
			v.roles&4 != 0 && zet.IsValidZettelID(n) ||
			v.roles&8 != 0 && n == "README.md" {
			return true
		}
	}
	return false
}

// Watch monitors the authorized directory hierarchy until ctx is canceled.
// Every error on the event stream (including overflow) triggers full discovery.
func (s *Store) Watch(ctx context.Context) error {
	w, e := newWatcher()
	if e != nil {
		return ErrUnavailable
	}
	defer w.Close()
	ws := &watchSet{w, map[key]watchEntry{}}
	defer func() {
		for k, v := range ws.entries {
			ws.drop(k, v)
		}
	}()
	return s.watch(ctx, ws, w.Events, w.Errors)
}
func (s *Store) watch(ctx context.Context, w *watchSet, events <-chan fsnotify.Event, errs <-chan error) error {
	if e := s.reconcile(w); e != nil {
		return e
	}
	s.mu.Lock()
	s.notify()
	s.mu.Unlock()
	var tick <-chan time.Time
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-events:
			if !ok {
				return ErrUnavailable
			}
			if !w.relevant(ev) {
				continue
			}
		case _, ok := <-errs:
			if !ok {
				return ErrUnavailable
			}
		case <-tick:
			tick = nil
			e := s.reconcile(w)
			s.mu.Lock()
			s.notify()
			s.mu.Unlock()
			if e != nil {
				return e
			}
			continue
		}
		if tick == nil {
			timer.Reset(100 * time.Millisecond)
			tick = timer.C
		}
	}
}
