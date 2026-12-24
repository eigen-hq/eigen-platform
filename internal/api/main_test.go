package api

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
)

// Tests ask no name server and so reach nothing outside. The cell's own names
// (*.svc.cluster.local) exist on no developer's machine, and a Mac takes five
// seconds to say so, longer than a test waits.
func TestMain(m *testing.M) {
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return nil, errors.New("no name server in tests")
	}}
	os.Exit(m.Run())
}
