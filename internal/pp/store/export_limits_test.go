//go:build linux || darwin

package store

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Cancel at a specific API checkpoint, without depending on scheduler timing.
type checkpoint struct {
	context.Context
	remaining int
}

func (c *checkpoint) Err() error {
	c.remaining--
	if c.remaining <= 0 {
		return context.Canceled
	}
	return nil
}
func TestSnapshotBoundsAndRetirement(t *testing.T) {
	s, p, r, _ := setup(t)
	ctx := context.Background()
	scan := func(c context.Context, id string) error { _, _, e := s.SnapshotSources(c, id); return e }
	expect(t, scan(ctx, "unknown"), ErrNotFound)
	expect(t, scan(&checkpoint{ctx, 2}, p), context.Canceled)
	expect(t, scan(ctx, p), nil)
	a := filepath.Join(r, "alpha", "notes")
	ok(os.Symlink(t.TempDir(), a))
	expect(t, scan(ctx, p), ErrUnavailable)
	ok(os.Remove(a))
	ok(os.Mkdir(a, 0700))
	expect(t, scan(&checkpoint{ctx, 3}, p), context.Canceled)
	t.Run("unreadable", func(t *testing.T) {
		defer swap(&readNames, func(*os.File, int) ([]string, error) { return nil, os.ErrPermission })()
		expect(t, scan(ctx, p), ErrUnavailable)
	})
	t.Run("directory cap", func(t *testing.T) {
		defer swap(&readNames, func(*os.File, int) ([]string, error) { return make([]string, 10001), nil })()
		expect(t, scan(ctx, p), ErrTooLarge)
	})
	for i := range 17 {
		d := filepath.Join(a, fmt.Sprintf("%014d", i))
		ok(os.Mkdir(d, 0700))
		ok(os.WriteFile(filepath.Join(d, "README.md"), []byte("# note"), 0600))
	}
	expect(t, scan(ctx, p), nil)
	t.Run("aggregate byte cap", func(t *testing.T) {
		b := bytes.Repeat([]byte("x"), MaxBytes)
		copy(b, "# x\n")
		defer swap(&readSource, func(io.Reader) ([]byte, error) { return b, nil })()
		expect(t, scan(ctx, p), ErrTooLarge)
	})
}
