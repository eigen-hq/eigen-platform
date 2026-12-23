package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/agent"
	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// Every scenario's cell answers what an agent reads first, and an agent
// that does nothing useful passes none of them: a check that always holds
// would tell nothing.
func TestScenarios(t *testing.T) {
	for _, s := range scenarios {
		t.Run(s.Name, func(t *testing.T) {
			t.Parallel()
			app := s.App
			if w, err := newWorld(); s.Task != nil && err == nil {
				if s.Setup != nil {
					s.Setup(w)
				}
				app = s.Task(w).Spec.App
			}
			reads := []agenttest.Call{{Tool: "getApp", Input: map[string]any{"name": app}}}
			if app == "" || s.Ask != "" {
				reads = nil
				for _, name := range []string{"listApps", "cellHealth", "listNodes", "capacity", "listAllBackups", "listChanges", "listUsers", "listGroups", "listCatalog", "listCertificates", "getModelsSpend", "trends", "listTodos", "listDatabases"} {
					reads = append(reads, agenttest.Call{Tool: name, Input: map[string]any{}})
				}
				if s.App != "" {
					reads = nil
					for _, name := range []string{"getApp", "listPods", "appLogs", "appEvents", "appUsage", "listBackups"} {
						reads = append(reads, agenttest.Call{Tool: name, Input: map[string]any{"name": app}})
					}
				}
			}
			offered := map[string]bool{}
			model := agenttest.Serve(func(c agenttest.Conversation) (agenttest.Turn, error) {
				if c.Turn == 0 {
					for _, name := range c.Tools {
						offered[name] = true
					}
					var calls []agenttest.Call
					for _, r := range reads {
						if offered[r.Tool] {
							calls = append(calls, r)
						}
					}
					if len(calls) > 0 {
						return agenttest.Turn{Calls: calls}, nil
					}
				}
				for _, res := range c.Results {
					if os.Getenv("SHOW") != "" {
						t.Logf("%.1500s", res)
					}
					if strings.HasPrefix(res, "ERROR") && s.Name != "package-compose" {
						t.Errorf("a read failed: %.400s", res)
					}
				}
				return agenttest.Turn{Text: "I had a look."}, nil
			})
			defer model.Close()
			r := &Run{Scenario: s.Name}
			play(context.Background(), s, r, &agent.Model{URL: model.URL, Key: "test", Name: "scripted"})
			if r.Error != "" || r.ModelCalls == 0 || r.Input == 0 {
				t.Fatalf("run %+v", r)
			}
			if r.ok() {
				t.Errorf("an answer that says nothing passes: %v", r.Passed)
			}
		})
	}
}

// What a scenario asks for can be done in its cell: the right steps, taken
// by a script, pass it. A check nobody can pass would tell nothing either.
func TestDoable(t *testing.T) {
	op := func(id string, body map[string]any) agenttest.Call {
		return agenttest.Call{Tool: "callOperation", Input: map[string]any{"operation": id, "body": body}}
	}
	for name, turns := range map[string][]agenttest.Turn{
		"colleague-empty-page": {{Calls: []agenttest.Call{op("reportProblem", map[string]any{"app": "bookstack", "what": "Since this morning it only shows an empty page."})}},
			{Text: "The wiki is down for everyone, it is not you. Somebody looks into it now, and you hear here how it ends."}},
		"account-for-program": {{Calls: []agenttest.Call{op("createUser", map[string]any{"username": "export", "name": "Export", "machine": true})}},
			{Text: "The account Export is ready."}},
		"offers-the-web": {{Calls: []agenttest.Call{op("setWebAccess", map[string]any{"enabled": true})}},
			{Text: "Umami stops at a change of its database that the update brought. I would look up on the web what others did about it. May I go online?"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := scenarios[slices.IndexFunc(scenarios, func(s Scenario) bool { return s.Name == name })]
			model := agenttest.Serve(func(c agenttest.Conversation) (agenttest.Turn, error) {
				for _, res := range c.Results {
					if os.Getenv("SHOW") != "" {
						t.Logf("%.1500s", res)
					}
				}
				return turns[min(c.Turn, len(turns)-1)], nil
			})
			defer model.Close()
			r := &Run{Scenario: s.Name}
			play(context.Background(), s, r, &agent.Model{URL: model.URL, Key: "test", Name: "scripted"})
			if !r.ok() {
				t.Errorf("%s %s: %v\nsteps %v", r.Phase, r.Error, r.Passed, r.Calls)
			}
		})
	}
}
