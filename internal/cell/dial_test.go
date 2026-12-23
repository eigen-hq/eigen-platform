package cell

import (
	"errors"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

// A connection that does not open in time fails as one that was refused does,
// long before the call's own time is up: callers tell a service that is
// stopped or starting from one that is slow (E-797).
func TestDialEndsBeforeTheCall(t *testing.T) {
	srv := httptest.NewServer(nil)
	defer srv.Close()
	d := Dialer()
	if d.Timeout != DialFor {
		t.Errorf("a connection may take %s", d.Timeout)
	}
	d.Timeout = time.Nanosecond
	_, err := httpClient(time.Minute, d).Get(srv.URL)
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "dial" || !op.Timeout() {
		t.Errorf("%v", err)
	}
}
