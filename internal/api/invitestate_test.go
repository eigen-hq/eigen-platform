package api

import (
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

func TestViewInvite(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	sent := now.Add(-48 * time.Hour)
	in := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	for name, c := range map[string]struct {
		note *keycloak.InviteNote
		last *time.Time
		want string
	}{
		"none":     {nil, nil, ""},
		"pending":  {&keycloak.InviteNote{At: sent, Expires: now.Add(5 * 24 * time.Hour)}, nil, "pending"},
		"password": {&keycloak.InviteNote{At: sent}, in(-72 * time.Hour), "pending"},
		"expired":  {&keycloak.InviteNote{At: sent, Expires: now.Add(-time.Hour)}, nil, "expired"},
		"accepted": {&keycloak.InviteNote{At: sent, Expires: now.Add(-time.Hour)}, in(-time.Hour), "accepted"},
	} {
		v := viewInvite(c.note, c.last, now)
		got := ""
		if v != nil {
			got = v.State
		}
		if got != c.want {
			t.Errorf("%s: state %q, want %q", name, got, c.want)
		}
	}
}
