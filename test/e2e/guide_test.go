//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// The platform explains itself (E-406): the guide is in the context index
// with this cell's addresses, and the cell's own agent, on the cell's real
// model, answers how to use the platform from it after searching it: with
// this cell's exact values, or with the section itself as a Guide block,
// which shows them (E-412). A cell without a model provider skips.
func TestGuideAnswers(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	mcp := "https://mcp." + tc.cfg.Domain + "/mcp"

	var section any
	for _, e := range admin.do(t, http.MethodGet, "/v0/context?q=guide+assistant", nil, http.StatusOK).([]any) {
		if field(e, "kind") == "guide" && field(e, "externalId") == "assistant" {
			section = admin.do(t, http.MethodGet, "/v0/context/"+field(e, "id").(string), nil, http.StatusOK)
		}
	}
	if body, _ := field(section, "body").(string); field(section, "owner") != "platform" || field(section, "mine") != false || !strings.Contains(body, "claude mcp add --transport http cell "+mcp) {
		t.Fatalf("the guide's section on assistants: %v", section)
	}
	// The entry of each page, by its file name, found by its title's words.
	titles := map[string]string{"assistant": "connect+assistant", "people": "add+person", "restore": "restore+data", "machines": "add+machine"}
	entry := func(slug string) string {
		for _, e := range admin.do(t, http.MethodGet, "/v0/context?limit=20&q=guide+"+titles[slug], nil, http.StatusOK).([]any) {
			if field(e, "kind") == "guide" && field(e, "externalId") == slug {
				return field(e, "id").(string)
			}
		}
		t.Fatalf("no guide section %s in the index", slug)
		return ""
	}
	if field(admin.do(t, http.MethodGet, "/v0/models", nil, http.StatusOK), "configured") != true {
		t.Skip("the cell has no model provider: its agents take no task")
	}
	notInWorld(t, "a model answers there what it was told to")

	asks := []struct {
		question, section string
		want              []string
	}{
		{"How do I connect Claude Code to this cell?", "assistant", []string{mcp, "claude mcp add --transport http cell " + mcp}},
		{"How do I invite someone to the cell?", "people", []string{"Add a person|/organization"}},
		{"Where do I restore a backup of an app?", "restore", []string{"Bring back|restoreApp"}},
		{"How do I add another machine to the cell?", "machines", []string{"Add a machine|/v0/nodes/join.sh"}},
	}
	tasks := make([]string, len(asks))
	for i, a := range asks {
		tasks[i] = field(admin.do(t, http.MethodPost, "/v0/tasks", map[string]any{"kind": "ask", "input": a.question}, http.StatusCreated), "name").(string)
	}
	for i, a := range asks {
		var done any
		waitFor(t, 15*time.Minute, func() error {
			done = admin.do(t, http.MethodGet, "/v0/tasks/"+tasks[i], nil, http.StatusOK)
			if p := field(done, "phase"); p != "Succeeded" && p != "Failed" {
				return fmt.Errorf("task %s for %q is %v", tasks[i], a.question, p)
			}
			return nil
		})
		answer, err := json.Marshal([]any{field(done, "result"), field(done, "answer")})
		if err != nil {
			t.Fatal(err)
		}
		searched := false
		if _, ok := field(done, "steps").([]any); ok {
			searched = slices.ContainsFunc(calls(done), func(c string) bool { return strings.HasPrefix(c, "GET /v0/context") })
		}
		// The section as a block, else the exact values or any of the
		// words a right answer names.
		id := entry(a.section)
		shown := false
		blocks, _ := field(done, "answer", "blocks").([]any)
		for _, b := range blocks {
			shown = shown || field(b, "component") == "Guide" && field(b, "read", "params", "id") == id
		}
		missing := slices.DeleteFunc(slices.Clone(a.want), func(w string) bool {
			return shown || slices.ContainsFunc(strings.Split(w, "|"), func(alt string) bool { return strings.Contains(string(answer), alt) })
		})
		if field(done, "phase") != "Succeeded" || !searched || len(missing) > 0 {
			t.Errorf("%q (task %s): searched the guide %t, the answer misses %q: %s", a.question, tasks[i], searched, missing, answer)
			continue
		}
		t.Logf("%q (section as a block %t): %s", a.question, shown, field(done, "result"))
	}
}
