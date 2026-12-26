package keycloak

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An account's preferences are its own when they pass the check, else the
// defaults (E-554).
func TestPreferences(t *testing.T) {
	for raw, want := range map[string]cell.Preferences{
		"": cell.DefaultPreferences,
		`{"length":"short","words":"technical","quietFrom":22,"quietUntil":6,"emergency":"channels"}`: {Length: "short", Words: "technical", QuietFrom: 22, QuietUntil: 6, Emergency: "channels"},
		`{"length":"tiny","words":"plain"}`: cell.DefaultPreferences,
		`not json`:                          cell.DefaultPreferences,
	} {
		u := kuser{Attributes: map[string][]string{}}
		if raw != "" {
			u.Attributes[preferencesAttr] = []string{raw}
		}
		if got := u.view(nil, false, nil).Preferences; got != want {
			t.Errorf("%q: %+v, want %+v", raw, got, want)
		}
	}
	// Their language is the account's own attribute (E-1130), as Keycloak
	// and the browsers write it; one the platform does not speak is none.
	for locale, want := range map[string]string{"de": "de", "de-AT": "de", "en": "en", "fr": "", "": ""} {
		u := kuser{Attributes: map[string][]string{localeAttr: {locale}}}
		if got := u.view(nil, false, nil).Preferences.Language; got != want {
			t.Errorf("locale %q: %q, want %q", locale, got, want)
		}
	}
}

// Whoever sets something else keeps what they said about the morning: an
// assistant that shortens the answers does not start the mails again (E-1140).
func TestSettingsLeaveTheMorning(t *testing.T) {
	account := map[string]any{"id": "u1", "username": "lea", "enabled": true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var out any = []any{}
		switch at := r.URL.Path; {
		case strings.HasSuffix(at, "/token"):
			out = map[string]any{"access_token": "t", "expires_in": 300}
		case strings.HasSuffix(at, "/users"):
			out = []any{account}
		case strings.HasSuffix(at, "/users/u1") && r.Method == http.MethodPut:
			account = nil
			_ = json.NewDecoder(r.Body).Decode(&account)
			w.WriteHeader(http.StatusNoContent)
			return
		case strings.HasSuffix(at, "/users/u1"):
			out = account
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	wants := cell.DefaultPreferences
	for _, step := range []struct{ says, holds string }{{"", cell.MorningOn}, {cell.MorningOff, cell.MorningOff}, {"", cell.MorningOff}, {cell.MorningOn, cell.MorningOn}} {
		wants.Morning = step.says
		if u, err := c.SetPreferences(t.Context(), "lea", wants); err != nil || u.Preferences.Morning != step.holds {
			t.Errorf("saying %q: %q, want %q (%v)", step.says, u.Preferences.Morning, step.holds, err)
		}
	} // The companies they switch to stand beside them, and none is no entry (E-1420).
	want := cell.OtherCompany{Name: "Backhaus Krume", Domain: "bakery.example"}
	if u, err := c.SetCompanies(t.Context(), "lea", []cell.OtherCompany{want}); err != nil || len(u.Companies) != 1 || u.Companies[0] != want || u.Preferences.Morning != cell.MorningOn {
		t.Errorf("with a company: %+v (%v)", u, err)
	}
	if u, err := c.SetCompanies(t.Context(), "lea", nil); err != nil || u.Companies != nil || account["attributes"].(map[string]any)[companiesAttr] != nil {
		t.Errorf("without one again: %+v %v (%v)", u, account, err)
	}
}
