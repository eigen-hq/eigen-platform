package keycloak

import (
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An account's preferences are its own when they pass the check, else the
// defaults (E-554).
func TestPreferences(t *testing.T) {
	for raw, want := range map[string]cell.Preferences{
		"": cell.DefaultPreferences,
		`{"length":"short","words":"technical","quietFrom":22,"quietUntil":6}`: {Length: "short", Words: "technical", QuietFrom: 22, QuietUntil: 6},
		`{"length":"tiny","words":"plain"}`:                                    cell.DefaultPreferences,
		`not json`:                                                             cell.DefaultPreferences,
	} {
		u := kuser{Attributes: map[string][]string{}}
		if raw != "" {
			u.Attributes[preferencesAttr] = []string{raw}
		}
		if got := u.view(nil, false, nil).Preferences; got != want {
			t.Errorf("%q: %+v, want %+v", raw, got, want)
		}
	}
}
