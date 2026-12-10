//go:build linux || darwin

package store

import (
	"context"
	"fmt"
	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"testing"
)

func TestWatchFailures(t *testing.T) {
	s, p, root, _ := setup(t)
	must(s.CreateZettel(p, "x"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Run("init", func(t *testing.T) {
		defer swap(&newWatcher, func() (*fsnotify.Watcher, error) { return nil, unix.EIO })()
		expect(t, s.Watch(ctx), ErrUnavailable)
	})
	for _, scenario := range []string{"root-handle", "project-vanished", "read-root", "read-notes", "scan-notes", "add-root", "add-project", "add-collection", "add-parent"} {
		t.Run(scenario, func(t *testing.T) {
			switch scenario {
			case "root-handle", "project-vanished":
				count := 0
				defer swap(&openAt, func(fd int, n string, fl int, m uint32) (int, error) {
					if scenario == "root-handle" && n == "." {
						return -1, unix.EIO
					}
					if n == "alpha" {
						count++
						if scenario == "project-vanished" && count == 2 {
							return -1, unix.ENOENT
						}
					}
					return unix.Openat(fd, n, fl, m)
				})()
			case "read-root", "read-notes", "scan-notes":
				count := 0
				failAt := map[string]int{"read-root": 1, "read-notes": 2, "scan-notes": 3}[scenario]
				defer swap(&readNames, func(f *os.File, n int) ([]string, error) {
					count++
					if count == failAt {
						return nil, unix.EIO
					}
					return f.Readdirnames(n)
				})()
			default:
				count := 0
				failAt := map[string]int{"add-root": 1, "add-project": 2, "add-collection": 3, "add-parent": 4}[scenario]
				defer swap(&addWatch, func(w *fsnotify.Watcher, n string) error {
					count++
					if count == failAt {
						return unix.ENOSPC
					}
					return w.Add(n)
				})()
			}
			want := error(ErrUnavailable)
			if scenario == "project-vanished" {
				want = nil
			}
			expect(t, s.Watch(ctx), want)
		})
	}
	_ = root
	s.Close()
	expect(t, s.Watch(ctx), ErrUnavailable)
}
func TestWatchStreamFailures(t *testing.T) {
	for _, scenario := range []string{"events", "errors", "rescan"} {
		t.Run(scenario, func(t *testing.T) {
			s, _, _, _ := setup(t)
			w := must(fsnotify.NewWatcher())
			ws := &watchSet{w, map[key]watchEntry{}}
			defer func() {
				for k, v := range ws.entries {
					ws.drop(k, v)
				}
				w.Close()
			}()
			ch, stop := s.Changes()
			defer stop()
			events := make(chan fsnotify.Event)
			errs := make(chan error)
			done := make(chan error, 1)
			go func() { done <- s.watch(context.Background(), ws, events, errs) }()
			changed(t, ch)
			switch scenario {
			case "events":
				close(events)
			case "errors":
				close(errs)
			default:
				s.Close()
				errs <- fsnotify.ErrEventOverflow
			}
			expect(t, <-done, ErrUnavailable)
		})
	}
	ws := &watchSet{entries: map[key]watchEntry{}}
	for i := 0; i <= 3; i++ {
		path := fmt.Sprintf("/proc/self/fd/%d", i)
		ws.entries[key{0, uint64(i)}] = watchEntry{path: path, roles: 1 << i}
		if !ws.relevant(fsnotify.Event{Name: path}) {
			t.Fatal(path)
		}
	}
	if ws.relevant(fsnotify.Event{Name: "/unknown"}) || !ws.relevant(fsnotify.Event{Name: filepath.Join("/proc/self/fd/2", "12345678901234")}) {
		t.Fatal("scope filters")
	}
}
