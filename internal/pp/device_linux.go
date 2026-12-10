package pp

import "syscall"

var deviceControl = bindDevice(syscall.SetsockoptString)

// net.ListenConfig invokes Control before bind/listen. Binding the IP alone
// would also admit packets addressed to that IP arriving on a LAN interface.
func bindDevice(set func(int, int, int, string) error) socketControl {
	return func(_, _ string, raw syscall.RawConn) error {
		var bindErr error
		if err := raw.Control(func(fd uintptr) {
			bindErr = set(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, tailDevice)
		}); err != nil {
			return err
		}
		return bindErr
	}
}
