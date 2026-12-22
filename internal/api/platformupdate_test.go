package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin sees when the platform's next release comes, moves it, holds it
// and takes it now, and nobody else sets that (E-750).
func TestPlatformUpdate(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	state := cell.PlatformUpdateState{Looked: now, Latest: "v0.6.0", Behind: now, RunsAt: now.Add(14 * time.Hour)}
	raw, _ := json.Marshal(state)
	h := newHarness(t, config(cell.Updates, nil), config(cell.PlatformUpdates, map[string]string{"state": string(raw)}),
		config("cell-config", map[string]string{"domain": "cell.example.com", "release": "v0.5.0", "releases": "https://example.invalid/releases"}))
	h.server.Now = func() time.Time { return now }
	set := func(who string, in map[string]any, code int, state string) any {
		t.Helper()
		got, body := h.do("PUT", "/v0/platform-update", who, in)
		if got != code || code == 200 && field(body, "state") != state {
			t.Fatalf("%s sets %v: %d %v", who, in, got, body)
		}
		return body
	}
	code, body := h.do("GET", "/v0/platform-update", "viewer", nil)
	if code != 200 || field(body, "state") != "window" || field(body, "latest") != "v0.6.0" || field(body, "runsAt") != "2026-12-11T02:00:00Z" {
		t.Fatalf("a release that waits: %d %v", code, body)
	}
	set("viewer", map[string]any{"do": "hold"}, 403, "")
	set("admin", map[string]any{"do": "later"}, 400, "")
	set("admin", map[string]any{"do": "never"}, 400, "")
	// Two nights later than the one it would run in.
	if b := set("admin", map[string]any{"do": "later", "windows": 2, "reason": "month-end close"}, 200, "postponed"); field(b, "runsAt") != "2026-12-13T01:00:00Z" || field(b, "reason") != "month-end close" {
		t.Errorf("postponed: %v", b)
	}
	if _, body := h.do("GET", "/v0/platform-update", "viewer", nil); field(body, "reason") != nil || field(body, "by") != nil {
		t.Errorf("a viewer reads who moved it and why: %v", body)
	}
	set("admin", map[string]any{"do": "hold"}, 200, "held")
	// Now is one update: the hold stands after it.
	set("admin", map[string]any{"do": "now"}, 200, "waits")
	u, err := cell.ReadPlatformUpdate(context.Background(), h.server.Kube)
	if err != nil || u.Wish.Now != "v0.6.0" || !u.Wish.Hold {
		t.Fatalf("the wish: %+v, %v", u.Wish, err)
	}
	set("admin", map[string]any{"do": "auto"}, 200, "window")

	view := func(change func(*cell.Config, *cell.PlatformUpdate)) platformUpdateView {
		cfg := cell.Config{Release: "v0.5.0"}
		u := cell.PlatformUpdate{State: state}
		change(&cfg, &u)
		return viewPlatformUpdate(cfg, u, cell.DefaultUpdateWindow, now)
	}
	for want, change := range map[string]func(*cell.Config, *cell.PlatformUpdate){
		"byHand":  func(c *cell.Config, _ *cell.PlatformUpdate) { c.Release = "v0.5.0-14-gdeadbeef" },
		"current": func(c *cell.Config, _ *cell.PlatformUpdate) { c.Release = "v0.6.0" },
		"running": func(_ *cell.Config, u *cell.PlatformUpdate) {
			u.Run = &cell.PlatformUpdateRun{Version: "v0.6.0", At: now.Add(-time.Minute)}
		},
		"wentBack": func(_ *cell.Config, u *cell.PlatformUpdate) {
			u.State.WentBack = map[string]string{"v0.6.0": "Sign-in did not start"}
		},
		"stuck": func(_ *cell.Config, u *cell.PlatformUpdate) {
			u.Result = &cell.PlatformUpdateResult{Version: "v0.6.0", State: cell.PlatformStuck}
		},
		"waits": func(_ *cell.Config, u *cell.PlatformUpdate) { u.State.Waits = "a backup of files is running" },
	} {
		if v := view(change); v.State != want || v.Says == "" {
			t.Errorf("%s: %+v", want, v)
		}
	}
	// Held by an admin and tried by hand: they hear that it went back.
	held := view(func(_ *cell.Config, u *cell.PlatformUpdate) {
		u.State.WentBack, u.Wish.Hold = map[string]string{"v0.6.0": "Sign-in did not start"}, true
	})
	if held.State != "held" || !strings.Contains(held.Says, "went back to v0.5.0") {
		t.Errorf("held after it went back: %+v", held)
	}
}

// The host hears which release runs and what went wrong, once per change
// and every hour, and nothing about the company (E-750).
func TestTellHost(t *testing.T) {
	ctx := context.Background()
	var heard []string
	status := http.StatusNoContent
	f := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		raw, _ := json.Marshal(in)
		heard = append(heard, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(raw))
		w.WriteHeader(status)
	}))
	defer f.Close()
	was := bookingClient
	bookingClient = f.Client()
	defer func() { bookingClient = was }()
	result, _ := json.Marshal(cell.PlatformUpdateResult{Version: "v0.6.0", From: "v0.5.0", State: cell.PlatformWentBack, Error: "Sign-in did not start"})
	h := newHarness(t, config("cell-config", map[string]string{"domain": "cell.example.com", "release": "v0.5.0"}),
		config("cell-health", map[string]string{"status.json": `{"state":"ok","checked":"2036-01-01T00:00:00Z"}`}),
		config(cell.PlatformUpdates, map[string]string{"result": string(result)}),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": f.URL + "/account", "bookingURL": f.URL + "/cell"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}})
	now := time.Now()
	h.server.Now = func() time.Time { return now }
	said, err := h.server.tellHost(ctx, "", time.Time{})
	want := `POST /cell/result Bearer the-cells-own-token {"from":"v0.5.0","healthy":true,"release":"v0.5.0","state":"ready","wentBack":{"error":"Sign-in did not start","release":"v0.6.0"}}`
	if err != nil || len(heard) != 1 || heard[0] != want {
		t.Fatalf("the host heard %q, %v", heard, err)
	}
	if again, err := h.server.tellHost(ctx, said, now.Add(-time.Minute)); err != nil || again != "" || len(heard) != 1 {
		t.Errorf("nothing new, and it heard %q, %v", heard, err)
	}
	if again, err := h.server.tellHost(ctx, said, now.Add(-time.Hour)); err != nil || again == "" || len(heard) != 2 {
		t.Errorf("an hour later: %q, %v", heard, err)
	}
	status = http.StatusNotFound
	if again, err := h.server.tellHost(ctx, "", now); err != nil || again == "" {
		t.Errorf("a host that takes no such report: %q, %v", again, err)
	}
}
