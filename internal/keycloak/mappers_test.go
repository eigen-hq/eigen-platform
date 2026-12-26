package keycloak

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// A person's groups are always a list: every mapper of them says so, else
// tokens made at the same moment hold one group as text or none (E-1250). A
// scope an older release made gets it too, and what is right stays untouched.
func TestGroupsAreAlwaysAList(t *testing.T) {
	const scope = "client-scopes/s1/protocol-mappers/models"
	mappers := []claimMapper{{ID: "m1", Name: "group paths", Kind: "oidc-group-membership-mapper", Config: map[string]string{"claim.name": GroupPathsClaim, "full.path": "true"}}}
	writes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/admin/realms/"+Realm+"/")
		answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case r.Method == http.MethodGet && p == "client-scopes":
			answer([]role{{ID: "s1", Name: AppToolsScope}})
		case r.Method == http.MethodGet && p == "clients":
			answer([]map[string]string{{"id": "c1", "clientId": "crm"}})
		case r.Method == http.MethodGet && p == scope:
			answer(mappers)
		case strings.HasPrefix(p, scope):
			var m claimMapper
			_ = json.NewDecoder(r.Body).Decode(&m)
			writes++
			mappers = append(slices.DeleteFunc(mappers, func(o claimMapper) bool { return o.Name == m.Name }), m)
			w.Header().Set("Location", "/x/"+m.Name)
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPut && p == "clients/c1/optional-client-scopes/s1":
		default:
			http.Error(w, "unexpected "+r.Method+" "+p, http.StatusTeapot)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	for range 2 {
		if err := c.optionalScope(t.Context(), "crm", AppToolsScope, true, appToolsMappers("cell-gateway")...); err != nil {
			t.Fatal(err)
		}
	}
	if writes != 2 || len(mappers) != 2 {
		t.Errorf("%d writes, want the audience made and the groups set right, once: %+v", writes, mappers)
	}
	for _, m := range mappers {
		if m.Name == "group paths" && (m.ID != "m1" || m.Config["multivalued"] != "true") {
			t.Errorf("an older cell's group paths: %+v", m)
		}
	}
	if config := groupsMapper["config"].(map[string]string); config["multivalued"] != "true" {
		t.Errorf("the groups: %v", config)
	}
}

// What the page for an assistant's rights says is a key of the sign-in pages'
// words, so it is in the person's language (E-1288). A cell from before gets
// it too, and once it has it the scope stays untouched.
func TestScopeSaysItInTheirLanguage(t *testing.T) {
	attrs := map[string]string{"display.on.consent.screen": "true", "consent.screen.text": "Work with the cell in your name"}
	writes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/client-scopes/s1") {
			var x struct{ Attributes map[string]string }
			_ = json.NewDecoder(r.Body).Decode(&x)
			attrs = x.Attributes
			writes++
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"id": "s1", "name": assistantScope, "attributes": attrs}})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour)}
	want := map[string]string{"display.on.consent.screen": "true", "consent.screen.text": "${assistantScopeConsentText}"}
	for range 2 {
		if id, err := c.ensureScope(t.Context(), assistantScope, want); err != nil || id != "s1" {
			t.Fatal(id, err)
		}
	}
	if writes != 1 || !maps.Equal(attrs, want) {
		t.Errorf("%d writes, now %v", writes, attrs)
	}
}
