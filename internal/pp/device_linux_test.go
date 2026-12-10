package pp

import (
	"errors"
	"syscall"
	"testing"
)

type tailRaw struct {
	syscall.RawConn
	err error
}

func (r tailRaw) Control(f func(uintptr)) error {
	if r.err == nil {
		f(37)
	}
	return r.err
}
func TestTailDeviceControl(t *testing.T) {
	fail := errors.New("failed")
	for _, tc := range []struct {
		raw, set error
		called   bool
	}{{nil, nil, true}, {nil, fail, true}, {fail, nil, false}} {
		called := false
		ctl := bindDevice(func(fd, level, opt int, name string) error {
			called = true
			if fd != 37 || level != syscall.SOL_SOCKET || opt != syscall.SO_BINDTODEVICE || name != "tailscale0" {
				t.Fatal(fd, level, opt, name)
			}
			return tc.set
		})
		if err := ctl("tcp4", "", tailRaw{err: tc.raw}); called != tc.called || err != tc.raw && err != tc.set || err == nil && (tc.raw != nil || tc.set != nil) {
			t.Fatal(err, called)
		}
	}
}
