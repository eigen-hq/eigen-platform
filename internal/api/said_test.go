package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// What the platform says comes in the language of the page that asks, and the
// answer names it (E-1134). Assistants and agents read English, and a failure
// of which not all is known stays English and names no language.
func TestSaid(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ask := func(method, path, token, reads string) *http.Response {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, method, h.srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept-Language", reads)
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if !slices.Contains(resp.Header.Values("Vary"), "Accept-Language") {
			t.Errorf("%s %s keeps no languages apart on the way: Vary %q", method, path, resp.Header.Values("Vary"))
		}
		return resp
	}
	const german, english = "Einen Ort „nowhere“ gibt es nicht", `There is no place "nowhere"`
	for _, x := range []struct{ path, token, reads, says, in string }{
		{"/v0/places/nowhere", "admin", "de-AT,de;q=0.9,en;q=0.5", german, "de"},
		{"/v0/places/nowhere", "admin", "en-GB,de;q=0.5", english, ""},
		{"/v0/places/nowhere", "admin", "", english, ""},
		{"/v0/places/nowhere", "assistant", "de", english, ""},
		{"/v0/places/nowhere?min=x", "agent", "de", "", ""},
	} {
		resp := ask("DELETE", x.path, x.token, x.reads)
		body, _ := io.ReadAll(resp.Body)
		var e struct{ Error string }
		if err := json.Unmarshal(body, &e); err != nil || x.says != "" && e.Error != x.says {
			t.Errorf("%s reads %q: %s", x.token, x.reads, body)
		}
		if got := resp.Header.Get("Content-Language"); got != x.in {
			t.Errorf("%s reads %q: the answer is in %q, want %q", x.token, x.reads, got, x.in)
		}
	}
	// This one is from before E-730, for whoever writes a program.
	resp := ask("GET", "/v0/vulnerabilities?min=x", "admin", "de")
	if body, _ := io.ReadAll(resp.Body); resp.Header.Get("Content-Language") != "" || !strings.Contains(string(body), "is no severity") {
		t.Errorf("a failure nobody can say in German: %q %s", resp.Header.Get("Content-Language"), body)
	}
	// The stream says the same as the list.
	app := installed("notes", "oidc")
	for i := range app.Status.Conditions {
		app.Status.Conditions[i].Message = "The app stays on the version it runs."
	}
	events := ask("GET", "/v0/events", "admin", "de")
	if got := events.Header.Get("Content-Language"); got != "de" {
		t.Errorf("the stream is in %q", got)
	}
	if err := h.kube.Create(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	for lines := bufio.NewScanner(events.Body); lines.Scan(); {
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			if !strings.Contains(data, "Die App bleibt auf ihrer jetzigen Version.") {
				t.Errorf("the stream says %s", data)
			}
			return
		}
	}
	t.Error("the stream said nothing")
}
