package store

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// userTimeout drops a connection whose sent data stays unanswered for 20
// seconds (TCP_USER_TIMEOUT).
func userTimeout(_, _ string, c syscall.RawConn) error {
	var err error
	if cerr := c.Control(func(fd uintptr) {
		err = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, 20000)
	}); cerr != nil {
		return cerr
	}
	return err
}
