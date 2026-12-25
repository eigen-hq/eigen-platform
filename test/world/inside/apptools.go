package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// playedTool is what a played app offers an AI.
const playedTool = `{"name":"search","description":"Finds what is in the app.","inputSchema":{"type":"object","properties":{"words":{"type":"string"}}},"annotations":{"readOnlyHint":true}}`

// tools is a played app's MCP endpoint, where its manifest names one. It has
// one tool, lets in whom docs/app-manifest.md tells an app to let in, and
// answers a call with who made it and what they asked for. It tells whether
// the request was for it.
func (a *apps) tools(w http.ResponseWriter, r *http.Request, name string) bool {
	var app cellv1.App
	if a.kube.Get(r.Context(), client.ObjectKey{Name: name}, &app) != nil || app.Spec.MCP == nil || r.URL.Path != app.Spec.MCP.Path {
		return false
	}
	who, err := a.person(r, &app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return true
	}
	var in struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return true
	}
	if in.ID == nil {
		w.WriteHeader(http.StatusAccepted) // a notification
		return true
	}
	out := map[string]any{"jsonrpc": "2.0", "id": in.ID}
	switch in.Method {
	case "initialize":
		out["result"] = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": name, "version": app.Status.Version}, "instructions": "Look a name up before you write one down."}
	case "tools/list":
		out["result"] = map[string]any{"tools": []json.RawMessage{json.RawMessage(playedTool)}}
	case "tools/call":
		says := fmt.Sprintf("%s used %s of %s with %s", who, in.Params.Name, name, in.Params.Arguments)
		if t, ok := a.kept(name); ok {
			says = `{"files":[]}`
			if found(t.Title, string(in.Params.Arguments)) {
				is, _ := json.Marshal(map[string]any{"files": []any{map[string]string{"title": t.Title, "url": app.Status.URL + thingPath}}})
				says = string(is)
			}
		}
		out["result"] = map[string]any{"content": []any{map[string]any{"type": "text", "text": says}}}
	default:
		out["error"] = map[string]any{"code": -32601, "message": "no method " + in.Method}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
	return true
}

// found is whether one of the words somebody searches for is in a title.
func found(title, asked string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(asked), func(r rune) bool { return !unicode.IsLetter(r) }), func(w string) bool {
		return len(w) > 4 && w != "words" && strings.Contains(strings.ToLower(title), w)
	})
}

// person is who a request to an app's tools is from: whom the cell's own
// sign-in names, or whom the token names that is meant for this app and comes
// from the cell's gateway.
func (a *apps) person(r *http.Request, app *cellv1.App) (string, error) {
	if app.Spec.Access.Auth.Mode != "oidc" {
		if who := r.Header.Get(cell.UserHeader); who != "" {
			return who, nil
		}
		return "", fmt.Errorf("nobody is signed in")
	}
	id, secret, err := a.login(r.Context(), app)
	if err != nil {
		return "", err
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var got struct {
		Active bool   `json:"active"`
		Client string `json:"azp"`
		Kind   string `json:"typ"`
		Name   string `json:"username"`
	}
	if err := a.introspect(r.Context(), url.Values{"token": {token}, "client_id": {id}, "client_secret": {secret}}, &got); err != nil {
		return "", err
	}
	if !got.Active || got.Client != keycloak.GatewayClient || got.Kind != "Bearer" {
		return "", fmt.Errorf("this token is not for %s: active %v, azp %q, typ %q", app.Name, got.Active, got.Client, got.Kind)
	}
	return got.Name, nil
}

// introspect asks the identity about a token. It says yes only to a client
// the token is meant for.
func (a *apps) introspect(ctx context.Context, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.issuer+"/protocol/openid-connect/token/introspect", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.web.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return json.NewDecoder(resp.Body).Decode(out)
}
