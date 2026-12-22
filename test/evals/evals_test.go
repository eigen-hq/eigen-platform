package main

import (
	"context"
	"os"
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
			if s.Ask != "" {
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
