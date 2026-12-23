package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A bucket lets its burst through at once, then one call per share of the
// window, and keeps callers apart.
func TestLimiter(t *testing.T) {
	var lm limiter
	l := limit{"tries", 1, time.Second, 2}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for range 2 {
		if lm.take(l, "a", now) != 0 {
			t.Fatal("burst refused")
		}
	}
	if wait := lm.take(l, "a", now); wait <= 0 || wait > time.Second {
		t.Errorf("third call waits %v, want up to 1s", wait)
	}
	if lm.take(l, "b", now) != 0 {
		t.Error("another caller shares the bucket")
	}
	if lm.take(l, "a", now.Add(time.Second)) != 0 {
		t.Error("a second later the bucket is still empty")
	}
}

// The ingress's address counts, an IPv6 one by its /64.
func TestClientAddress(t *testing.T) {
	for _, tc := range []struct{ real, remote, want string }{
		{"203.0.113.7", "10.42.0.9:443", "203.0.113.7"},
		{"2001:db8:1:2:aaaa::1", "10.42.0.9:443", "2001:db8:1:2::/64"},
		{"::ffff:203.0.113.7", "", "203.0.113.7"},
		{"", "10.42.0.9:5555", "10.42.0.9"},
	} {
		r := &http.Request{Header: http.Header{}, RemoteAddr: tc.remote}
		if tc.real != "" {
			r.Header.Set("X-Real-Ip", tc.real)
		}
		if got := clientAddress(r); got != tc.want {
			t.Errorf("%q %q: %q, want %q", tc.real, tc.remote, got, tc.want)
		}
	}
}

// An open registration past its limit answers 429 in plain words with how
// long to wait.
func TestRegistrationLimit(t *testing.T) {
	h := newHarness(t)
	h.server.RateLimits = true
	body := map[string]any{"client_name": "Codex", "redirect_uris": []string{"http://127.0.0.1:1455/cb"}}
	for i := range costly["POST "+RegistrationPath].burst {
		if code, b := h.do("POST", RegistrationPath, "", body); code != 201 {
			t.Fatalf("registration %d: %d %v", i, code, b)
		}
	}
	code, b := h.do("POST", RegistrationPath, "", body)
	if msg, _ := field(b, "detail").(string); code != http.StatusTooManyRequests || field(b, "code") != "rate-limited" || !strings.Contains(msg, "30 an hour.") || !strings.Contains(fmt.Sprint(field(b, "next")), "Try again in") {
		t.Errorf("past the limit: %d %v", code, b)
	}
}

// Only what gives an agent work counts as a task: an outside agent that asks
// how one stands takes nothing from what its person may start.
func TestAskingHowATaskStandsIsNoTask(t *testing.T) {
	h := a2aHarness(t)
	h.server.RateLimits = true
	tasks := costly["POST /v0/tasks"]
	for range tasks.burst + 5 {
		if got := rpcCode(h.rpc("ops", "admin", "GetTask", map[string]any{"id": "gone"})); got == nil {
			t.Fatal("a task that is not there")
		}
	}
	send := func() (int, any) {
		return h.do("POST", "/v0/agents/ops/a2a", "admin", map[string]any{"jsonrpc": "2.0", "id": 7, "method": "SendMessage",
			"params": map[string]any{"message": message("which machine is fullest?"), "configuration": map[string]any{"returnImmediately": true}}})
	}
	if code, body := send(); code != 200 || field(body, "error") != nil {
		t.Fatalf("a message after many looks: %d %v", code, body)
	}
	// Messages and tasks of the console share one limit, as before.
	for range tasks.burst {
		send()
	}
	if code, body := send(); code != http.StatusTooManyRequests || field(body, "error") != "Too many tasks for agents" {
		t.Errorf("messages past the limit: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": "And now?"}); code != http.StatusTooManyRequests {
		t.Errorf("a task past the limit: %d", code)
	}
}
