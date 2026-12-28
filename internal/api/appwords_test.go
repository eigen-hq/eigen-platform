package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

const vaultEntry = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: vault
  annotations: {cell.internal/description: Keep passwords., cell.internal/category: IT}
spec:
  title: Vaultwarden
  usedFor: Passwords
  words: {de: {usedFor: Passwörter, description: Passwörter aufheben., guests: Sieht nichts., credentials: {MAP_KEY: {description: Schlüssel für Karten., without: Keine Karten}}}}
  guests: Sees nothing.
  needs: {credentials: [{name: MAP_KEY, description: Key for maps., optional: true, without: No maps}]}
  sealed: true
  version: "2"
  source: {image: {repository: example/vault}}
  access: {subdomain: vault, port: 80, auth: {mode: oidc}}
`

// What an app is for reads in the language of who asks and is found by it in
// any (E-1135). It is the catalog's word that changes: one a person chose, or
// an app of the company's own brings, is theirs.
func TestAppsSpeakTheirLanguage(t *testing.T) {
	app := func(name, image, usedFor string, chosen bool, words map[string]cellv1.Words) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title, a.Spec.UsedFor, a.Spec.Words = "App "+name, usedFor, words
		a.Spec.Source.Image.Repository = image
		if chosen {
			a.Annotations = map[string]string{cellv1.AnnotationChosen: `["title","usedFor"]`}
		}
		return a
	}
	// Only a version that keeps what the sentence says brings it along: keys
	// runs one from before.
	vault, safe := app("vault", "example/vault", "Passwords", false, nil), app("safe", "example/vault", "Passwords", true, nil)
	vault.Spec.Guests, safe.Spec.Guests = "Sees nothing.", "Sees nothing."
	vault.Spec.Needs.Credentials = []cellv1.Credential{{Name: "MAP_KEY", Description: "Key for maps.", Optional: true, Without: "No maps"}}
	vault.Status.Without = []cellv1.Without{{Need: "credential", Name: "MAP_KEY", Message: "No maps: MAP_KEY is not set"}}
	h := newHarness(t, vault, safe, app("keys", "example/vault", "Our keys", false, nil),
		app("times", "example/times", "Time sheets", false, map[string]cellv1.Words{"de": {UsedFor: "Stundenzettel"}}))
	h.server.Catalog = fstest.MapFS{"vault/manifest.yaml": {Data: []byte(vaultEntry)}}
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"none-user", "vault"}: true, {"none-user", "safe"}: true, {"none-user", "keys"}: true, {"none-user", "times"}: true}
	account, own := h.server.Authenticate, ""
	h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
		c, err := account(ctx, token)
		if c != nil {
			c.Language = own
		}
		return c, err
	}
	get := func(who, path, reads string) any {
		t.Helper()
		req, _ := http.NewRequest("GET", h.srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("Accept-Language", reads)
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, err)
		}
		return out
	}
	for _, tc := range []struct{ reads, own, want string }{
		{"de-DE,de;q=0.9", "", "keys: Our keys, safe: Passwords, times: Stundenzettel, vault: Passwörter"},
		{"", "de", "keys: Our keys, safe: Passwords, times: Stundenzettel, vault: Passwörter"},
		{"en", "de", "keys: Our keys, safe: Passwords, times: Time sheets, vault: Passwords"},
		{"fr", "", "keys: Our keys, safe: Passwords, times: Time sheets, vault: Passwords"},
	} {
		own = tc.own
		for _, q := range []struct{ who, path string }{{"none", "/v0/me/apps"}, {"admin", "/v0/apps"}} {
			var says []string
			for _, a := range get(q.who, q.path, tc.reads).([]any) {
				says = append(says, fmt.Sprint(field(a, "name"), ": ", field(a, "usedFor")))
				// A start page calls by its title what the company named (E-1250).
				if named := field(a, "named") == true; named != (field(a, "name") == "safe") {
					t.Errorf("%v: named %v", field(a, "name"), named)
				}
			}
			if slices.Sort(says); strings.Join(says, ", ") != tc.want {
				t.Errorf("%s in %q, on their account %q: %v, want %s", q.path, tc.reads, tc.own, says, tc.want)
			}
		}
	}
	if got := field(get("admin", "/v0/apps/vault", "de"), "usedFor"); got != "Passwörter" {
		t.Errorf("the app alone: %v", got)
	}
	// The keys an admin enters say what they are for in it too.
	for lang, want := range map[string]string{"de": "Schlüssel für Karten.|Keine Karten|Keine Karten: MAP_KEY", "en": "Key for maps.|No maps|No maps: MAP_KEY"} {
		one := get("admin", "/v0/apps/vault", lang)
		key, without := field(one, "credentials").([]any)[0], field(one, "without").([]any)[0]
		if got := fmt.Sprint(field(key, "description"), "|", field(key, "without"), "|", field(without, "message")); !strings.HasPrefix(got, want) {
			t.Errorf("the key in %s: %s, want %s", lang, got, want)
		}
	}
	// What the entry says of the app holds for one installed before it did,
	// and whatever people call it (E-627).
	for _, a := range get("admin", "/v0/apps", "de").([]any) {
		name := field(a, "name").(string)
		if sealed := field(a, "sealed") == true; sealed != (name != "times") || sealed != (field(get("admin", "/v0/apps/"+name, "de"), "sealed") == true) {
			t.Errorf("%s: sealed %v", name, sealed)
		}
		// What someone from outside sees in it (E-1163), also under a name of
		// the company's own.
		want := any("Sieht nichts.")
		if name != "vault" && name != "safe" {
			want = nil
		}
		if one := field(get("admin", "/v0/apps/"+name, "de"), "guests"); field(a, "guests") != want || one != want {
			t.Errorf("%s says of people from outside: %v, alone %v", name, field(a, "guests"), one)
		}
	}
	for _, path := range []string{"/v0/catalog", "/v0/catalog/vault"} {
		got := get("admin", path, "de")
		if path == "/v0/catalog" {
			got = nth(got, 0)
		}
		if field(got, "usedFor") != "Passwörter" || field(got, "description") != "Passwörter aufheben." {
			t.Errorf("%s: %v, %v", path, field(got, "usedFor"), field(got, "description"))
		}
	}
	for asked, want := range map[string]string{"passw%C3%B6rter": "vault", "Zeiten": "", "stundenzettel": "times", "our+keys": "keys", "time": "times"} {
		var got []string
		for _, a := range get("none", "/v0/me/apps?for="+asked, "en").([]any) {
			got = append(got, field(a, "name").(string))
		}
		if strings.Join(got, " ") != want {
			t.Errorf("asked for %s: %v, want %s", asked, got, want)
		}
	}
	if named, err := h.server.calledApps(context.Background(), "Wer kommt an die Stundenzettel?"); err != nil || !slices.Equal(named, []string{"times"}) {
		t.Errorf("named by its word in German: %v %v", named, err)
	}

	// A request goes by the word people know, with the product beside it, and
	// reads as a whole in their language; what a person calls it stays.
	var asks []string
	for _, name := range []string{"vault", "times", "keys"} {
		if code, body := h.do("POST", "/v0/me/requests", "viewer", map[string]any{"kind": "access", "app": name}); code != 201 {
			t.Fatalf("%s: %d %v", name, code, body)
		}
	}
	for _, q := range []struct{ who, path string }{{"viewer", "/v0/me/requests"}, {"admin", "/v0/requests"}} {
		all := get(q.who, q.path, "de")
		if page, ok := all.(map[string]any); ok {
			all = page["items"]
		}
		for _, r := range all.([]any) {
			asks = append(asks, field(r, "title").(string))
			if plan := field(r, "plan"); plan != nil && !strings.HasSuffix(field(r, "title").(string), " "+field(plan, "title").(string)) {
				t.Errorf("its plan: %v", plan)
			}
		}
	}
	slices.Sort(asks)
	if want := []string{"Access to Our keys (App keys)", "Zugriff auf Passwörter (App vault)", "Zugriff auf Stundenzettel (App times)"}; !slices.Equal(slices.Compact(slices.Clone(asks)), want) || len(asks) != 6 {
		t.Errorf("requests: %q, want %q twice", asks, want)
	}

	// A person's word is one for all languages, and what comes from the
	// catalog leaves its words there.
	patchOf := func(code int, body any) (string, string) {
		t.Helper()
		var cr cellv1.ChangeRequest
		if code != 202 || h.kube.Get(context.Background(), client.ObjectKey{Name: field(body, "name").(string)}, &cr) != nil {
			t.Fatalf("%d %v", code, body)
		}
		return string(cr.Spec.Patch.Raw), cr.Spec.Risk
	}
	for _, tc := range []struct{ app, patch, want string }{
		{"times", `{"usedFor":"Hours"}`, `{"usedFor":"Hours","words":null}`},
		{"times", `{"usedFor":"Hours","words":{"de":{"usedFor":"Stunden"}}}`, `{"usedFor":"Hours","words":{"de":{"usedFor":"Stunden"}}}`},
		{"vault", `{"usedFor":"Safe"}`, `{"usedFor":"Safe"}`},
	} {
		got, risk := patchOf(h.do("PATCH", "/v0/apps/"+tc.app, "admin", map[string]any{"patch": json.RawMessage(tc.patch)}))
		if got != tc.want || risk != "low" {
			t.Errorf("%s of %s: %s, risk %s", tc.patch, tc.app, got, risk)
		}
	}
	if got, _ := patchOf(h.do("POST", "/v0/apps", "admin", map[string]any{"catalog": "vault", "name": "second", "subdomain": "second"})); strings.Contains(got, `"words"`) || !strings.Contains(got, `"usedFor":"Passwords"`) {
		t.Errorf("installed with %s", got)
	}
}
