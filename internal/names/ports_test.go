package names

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"syscall"
	"testing"
)

// The naming service checks a cell's ports from outside (E-538): only the
// caller's own public address, once per 10 seconds, and a silent port 25
// counts only while the checker gets out on 25 itself.
func TestPorts(t *testing.T) {
	control := true
	p := &Ports{Control: "mx.example.net:25", Dial: func(_ context.Context, _, addr string) (net.Conn, error) {
		switch addr {
		case "203.0.113.5:25":
			server, client := net.Pipe()
			go func() { _, _ = server.Write([]byte("220 mail.example.com ESMTP\r\n")); _ = server.Close() }()
			return client, nil
		case "203.0.113.5:443", "203.0.113.5:993":
			c, _ := net.Pipe()
			return c, nil
		case "203.0.113.5:80":
			return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
		case "mx.example.net:25":
			if control {
				c, _ := net.Pipe()
				return c, nil
			}
		}
		return nil, context.DeadlineExceeded
	}}
	got := map[int]PortState{}
	for _, s := range p.Check(context.Background(), netip.MustParseAddr("203.0.113.5")).Ports {
		got[s.Port] = s
	}
	if got[25].State != PortOpen || got[25].Greeting != "220 mail.example.com ESMTP" || got[80].State != PortClosed ||
		got[443].State != PortOpen || got[465].State != PortSilent {
		t.Errorf("ports: %+v", got)
	}
	// 25 silent: unknown while the checker itself does not get out on 25.
	p.Dial = func(_ context.Context, _, addr string) (net.Conn, error) {
		if addr == "mx.example.net:25" && control {
			c, _ := net.Pipe()
			return c, nil
		}
		return nil, errors.New("i/o timeout")
	}
	if s := p.check(context.Background(), netip.MustParseAddr("203.0.113.5"), 25); s.State != PortSilent {
		t.Errorf("25 with a control: %+v", s)
	}
	control = false
	if s := p.check(context.Background(), netip.MustParseAddr("203.0.113.5"), 25); s.State != PortUnknown {
		t.Errorf("25 without a way out: %+v", s)
	}

	h := (&Server{Ports: p}).Handler()
	call := func(from string) int {
		r := httptest.NewRequest("GET", "/v0/ports", nil)
		r.Header.Set("X-Real-Ip", from)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == http.StatusOK {
			var a PortsAnswer
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil || a.Address != from || len(a.Ports) != len(CheckedPorts) {
				t.Errorf("answer %s: %v", w.Body, err)
			}
		}
		return w.Code
	}
	for _, private := range []string{"192.168.1.10", "10.0.0.5", "100.64.0.1", "127.0.0.1", "fd00::1"} {
		if code := call(private); code != http.StatusBadRequest {
			t.Errorf("%s: %d", private, code)
		}
	}
	if code := call("198.51.100.7"); code != http.StatusOK {
		t.Errorf("first check: %d", code)
	}
	if code := call("198.51.100.7"); code != http.StatusTooManyRequests {
		t.Errorf("second check at once: %d", code)
	}
}
