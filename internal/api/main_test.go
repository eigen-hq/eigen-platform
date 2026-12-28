package api

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// Tests ask no name server and so reach nothing outside. The cell's own names
// (*.svc.cluster.local) exist on no developer's machine, and a Mac takes five
// seconds to say so, longer than a test waits.
func TestMain(m *testing.M) {
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return nil, errors.New("no name server in tests")
	}}
	// Nobody carries out a command here, so nobody waits long for one either.
	commandWait, commandLook = 200*time.Millisecond, 10*time.Millisecond
	// Nor for what one's own assistant answers. Set here and not in its test:
	// what waits in the background may still read it when the test is over.
	talkLook, readSoon = 20*time.Millisecond, 50*time.Millisecond
	os.Exit(m.Run())
}
