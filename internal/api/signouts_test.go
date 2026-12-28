package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Who signs out at a computer others use too is out at once, in every tab and
// on every page: a token of that sign-in, checked a moment ago, counts no more
// (E-1146). The identity says so before it ends the sign-in, so what it still
// calls good meanwhile is not remembered either.
func TestASignOutCountsAtOnce(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	open := map[string]bool{"anna-1": true, "anna-2": true}
	asked := 0
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		sid := r.PostFormValue("token")
		_ = json.NewEncoder(w).Encode(map[string]any{"active": open[sid], "typ": "Bearer", "sub": "u-anna", "preferred_username": "anna", "sid": sid, "azp": keycloak.StartClient,
			"auth_time": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "aud": keycloak.PlatformClient})
	}))
	defer identity.Close()
	h := newHarness(t)
	h.server.Now = func() time.Time { return now }
	tokens := &Tokens{Introspect: identity.URL, ClientIDs: []string{keycloak.StartClient}, HTTP: identity.Client(), TTL: 30 * time.Second, Now: h.server.Now}
	h.server.Authenticate, h.server.SignInEnded, h.server.SignOutsKey = tokens.Check, tokens.Ended, "k"
	h.server.RateLimits = true
	key := "k"
	calls := func(sid string, want int) {
		t.Helper()
		if code, body := h.do("GET", "/v0/whoami", sid, nil); code != want {
			t.Errorf("%s: %d %v, want %d", sid, code, body, want)
		}
	}
	says := func(token string) int {
		t.Helper()
		resp, err := http.PostForm(h.srv.URL+cell.SignOutsPath+"?key="+key, url.Values{"logout_token": {token}})
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	calls("anna-1", 200)
	calls("anna-2", 200)
	calls("anna-1", 200)
	if asked != 2 {
		t.Fatalf("the identity was asked %d times", asked)
	}
	word := "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"u-anna","sid":"anna-1"}`)) + ".c2ln"
	key = "guessed"
	if code := says(word); code != 403 {
		t.Errorf("a stranger's word: %d", code)
	}
	calls("anna-1", 200)
	if key = "k"; asked != 2 {
		t.Error("a stranger's word was heard")
	}
	stream := func(sid string) context.Context {
		ctx, done := h.server.following(t.Context(), &Caller{Session: sid})
		t.Cleanup(done)
		return ctx
	}
	hers, other := stream("anna-1"), stream("anna-2")
	// Many leave at once, and every word comes from the identity's address.
	for range 100 {
		if code := says(word); code != 200 {
			t.Fatalf("the word of a sign-out: %d", code)
		}
	}
	select {
	case <-hers.Done():
	case <-time.After(5 * time.Second):
		t.Error("a page that was open still hears what happens")
	}
	if other.Err() != nil {
		t.Error("the page of their other sign-in heard it too")
	}
	// The identity has yet to end it, and may take longer than an answer is remembered.
	calls("anna-1", 200)
	now = now.Add(31 * time.Second)
	calls("anna-1", 200)
	calls("anna-2", 200)
	open["anna-1"] = false
	calls("anna-1", 401)
	// Their other sign-in goes on, and nobody asks about it again.
	asked = 0
	calls("anna-2", 200)
	if asked != 0 {
		t.Error("the other sign-in was asked about too")
	}
	for _, token := range []string{"", "x", "a.b.c", "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"sid":"a b"}`)) + ".x"} {
		if code := says(token); code != 400 {
			t.Errorf("%q: %d", token, code)
		}
	}
}
