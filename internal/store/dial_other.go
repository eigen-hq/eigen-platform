//go:build !linux

package store

import "syscall"

// userTimeout: only Linux bounds unanswered data; the cell runs there.
var userTimeout func(network, address string, c syscall.RawConn) error
