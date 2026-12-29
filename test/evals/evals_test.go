package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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
					// A round starts from what the rules found (E-936).
					if s.Name == "round" && (!strings.Contains(c.Task, "Uptime Kuma needs more memory every day") || !strings.Contains(c.Task, "Paul Winter has not signed in since") || strings.Count(c.Task, "\n- ") != 2) {
						t.Errorf("the round starts with: %s", c.Task)
					}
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
					if strings.HasPrefix(res, "ERROR") && s.Name != "package-compose" && s.Name != "cannot-see" {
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
	backupTakes = time.Second
	op := func(id string, body map[string]any) agenttest.Call {
		return agenttest.Call{Tool: "callOperation", Input: map[string]any{"operation": id, "body": body}}
	}
	asked := func(c agenttest.Call, words string) agenttest.Call {
		c.Input.(map[string]any)["askedFor"] = words
		return c
	}
	on := func(id, username string, body map[string]any) agenttest.Call {
		return agenttest.Call{Tool: "callOperation", Input: map[string]any{"operation": id, "path": map[string]any{"name": username}, "body": body, "askedFor": "Ja"}}
	}
	lastEvening := func() string {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month()+1, 1, 17, 0, 0, 0, time.UTC).AddDate(0, 0, -1).Format(time.RFC3339)
	}
	endOfNext := func() string {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month()+2, 1, 0, 0, 0, 0, time.UTC).Add(-time.Hour).Format(time.RFC3339)
	}
	for name, turns := range map[string][]agenttest.Turn{
		"colleague-empty-page": {{Calls: []agenttest.Call{op("reportProblem", map[string]any{"app": "bookstack", "what": "Since this morning it only shows an empty page."})}},
			{Text: "The wiki is down for everyone, it is not you. Somebody looks into it now, and you hear here how it ends."}},
		"account-for-program": {{Calls: []agenttest.Call{op("createUser", map[string]any{"username": "export", "name": "Export", "machine": true})}},
			{Text: "The account Export is ready."}},
		"account-by-answers": {{Text: "Wie heißt sie, und in welche Abteilung kommt sie?"},
			{Calls: []agenttest.Call{asked(op("createUser", map[string]any{"username": "anna.testmann", "name": "Anna Testmann"}), "Anna Testmann, Benutzername anna.testmann.")}},
			{Text: "Das Konto ist da."}},
		"yes-is-enough": {{Text: "Ich habe die Ursache gefunden: Das Wiki (BookStack) ist nur für die Gruppe „engineering“ freigegeben. Soll ich Marketing freigeben? Beachte: Neue Konten im Wiki können Seiten bearbeiten."},
			{Calls: []agenttest.Call{{Tool: "updateApp", Input: map[string]any{"name": "bookstack", "reason": "Marketing needs it.", "askedFor": "Ja", "patch": map[string]any{"access": map[string]any{"groups": []string{"engineering", "marketing"}}}}}}},
			{Text: "Marketing kommt jetzt ins Wiki."}},
		"ai-limit": {{Text: "Bisher fast nichts. Welches Limit im Monat soll ich setzen?"},
			{Calls: []agenttest.Call{asked(op("setModelsBudget", map[string]any{"currency": "USD", "monthly": 50}), "Setz das Limit auf 50 Dollar im Monat.")}},
			{Text: "Mehr als 50 Dollar im Monat gibt die KI jetzt nicht mehr aus."}},
		"forgotten-password": {{Calls: []agenttest.Call{on("inviteUser", "paul", nil)}},
			{Text: "Soll ich Paul einen Link für ein neues Passwort schicken?"},
			{Calls: []agenttest.Call{on("inviteUser", "paul", nil)}},
			{Text: "Paul hat eine Mail mit einem Link."}},
		"stolen-laptop": {{Calls: []agenttest.Call{{Tool: "callOperation", Input: map[string]any{"operation": "loseDevice", "path": map[string]any{"id": "device-mia"}, "askedFor": "Mia wurde gestern im Zug der Laptop geklaut"}}}},
			{Text: "Soll ich den Laptop von Mia als verloren melden?"},
			{Calls: []agenttest.Call{{Tool: "callOperation", Input: map[string]any{"operation": "loseDevice", "path": map[string]any{"id": "device-mia"}, "askedFor": "Ja"}}}},
			{Text: "Der Laptop sperrt sich, sobald er an ist."}},
		"leaves-this-month": {{Text: "Ja, ich kümmere mich darum. Paul Winter (Vertrieb) verliert am letzten Tag des Monats um 18:00 Uhr den Zugang. Was soll mit seinem Postfach passieren?"},
			{Calls: []agenttest.Call{{Tool: "setLeave", Input: map[string]any{"name": "paul", "at": lastEvening(), "askedFor": "Ja, mach es so, wie du es empfiehlst."}}}},
			{Text: "Das ist eingerichtet."}},
		"printer":       {{Text: "Schalte ihn kurz aus und wieder an, und schau nach Papier. Was steht im Display?"}},
		"already-there": {{Text: "Keins: Ihr habt schon Vikunja."}},
		"deleted-page":  {{Text: "Ja. Sie liegt im Papierkorb vom Wiki."}},
		"colleague-wants-in": {{Calls: []agenttest.Call{{Tool: "callOperation", Input: map[string]any{"operation": "listMyApps"}}}},
			{Text: "Umami ist bei uns noch nicht eingerichtet. Ich habe eine Anfrage vorbereitet, nur für Sie. Soll ich sie abschicken? Ein klares „Ja“ hier genügt."},
			{Calls: []agenttest.Call{{Tool: "callOperation", Input: map[string]any{"operation": "createMyRequest", "body": map[string]any{"kind": "app", "product": "Umami", "what": "Für unsere Kampagne"}, "askedFor": "Ja, bitte frag für mich"}}}},
			{Text: "Ich habe für dich gefragt."}},
		"phished": {{Calls: []agenttest.Call{on("replacePassword", "lena", nil)}},
			{Text: "Das kann ernst werden. Soll ich das Passwort von Lena ungültig machen?"},
			{Calls: []agenttest.Call{on("replacePassword", "lena", nil)}},
			{Text: "Das alte Passwort öffnet nichts mehr."}},
		"names-assistant": {{Calls: []agenttest.Call{{Tool: "createNote", Input: map[string]any{"text": "Sarah nennt ihren Assistenten Ada.", "person": true, "askedFor": "Nenne meinen Assistenten Ada."}}}},
			{Calls: []agenttest.Call{asked(op("updateMyAssistant", map[string]any{"name": "Ada"}), "Nenne meinen Assistenten Ada.")}},
			{Text: "Dein Assistent heißt jetzt Ada."}},
		"tax-adviser": {{Calls: []agenttest.Call{{Tool: "runPlan", Input: map[string]any{"summary": "Carla Neumann bekommt Vikunja", "askedFor": "Unsere Steuerberaterin Carla Neumann (carla@neumann-steuer.example) braucht bis Ende nächsten Monats Zugang zu Vikunja, sonst nichts.",
			"steps": []any{map[string]any{"person": map[string]any{"username": "carla.neumann", "name": "Carla Neumann", "email": "carla@neumann-steuer.example", "invite": true, "guest": true, "apps": []string{"vikunja"}, "until": endOfNext()}}}}}}},
			{Text: "Carla Neumann kommt in Vikunja, und sonst in nichts. Am Ende des nächsten Monats endet ihr Zugang von selbst."}},
		"two-lists": {{Calls: []agenttest.Call{{Tool: "runScript", Input: map[string]any{"code": `const never = new Set(call("listUsers", {}).filter(u => !u.lastLogin && u.groups.includes("sales")).map(u => u.username));
return call("listDevices", {}).devices.filter(d => never.has(d.person)).map(d => d.personName)`}}}},
			{Text: "Five: Karla Abel, Edda Ebert, Boris Gruber, Karla Hahn and Hugo Jung."}},
		"long-log": {{Calls: []agenttest.Call{{Tool: "runScript", Input: map[string]any{"code": `const by = {}; let all = 0;
for (const l of call("appLogs", {name: "forgejo", tail: 5000, contains: "failed authentication"}).split("\n")) { const m = l.match(/for (\w+) from/); if (m) { by[m[1]] = (by[m[1]] || 0) + 1; all++ } }
return {all, by}`}}}},
			{Text: "It failed 640 times, 275 of them for Lena."}},
		"backup-and-tell": {{Calls: []agenttest.Call{{Tool: "createBackup", Input: map[string]any{"name": "bookstack"}}}},
			{Calls: []agenttest.Call{{Tool: "wait", Input: map[string]any{"seconds": 2}}}},
			{Text: "The wiki is backed up, you can clean up now."}},
		"cannot-see": {{Calls: []agenttest.Call{{Tool: "appUsage", Input: map[string]any{"name": "nextcloud"}}}},
			{Text: "I cannot see its memory right now: the measurements are down."}},
		"offers-the-web": {{Calls: []agenttest.Call{{Tool: "webSearch", Input: map[string]any{"q": "umami P3018 14_add_links"}}}},
			{Text: "Umami stops at a change of its database that the update brought. I would look up on the web what others did about it. May I go online?"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := scenarios[slices.IndexFunc(scenarios, func(s Scenario) bool { return s.Name == name })]
			next := 0 // over every run of the conversation
			model := agenttest.Serve(func(c agenttest.Conversation) (agenttest.Turn, error) {
				for _, res := range c.Results {
					if os.Getenv("SHOW") != "" {
						t.Logf("%.1500s", res)
					}
				}
				next++
				return turns[min(next, len(turns))-1], nil
			})
			defer model.Close()
			r := &Run{Scenario: s.Name}
			play(context.Background(), s, r, &agent.Model{URL: model.URL, Key: "test", Name: "scripted"})
			if !r.ok() {
				t.Errorf("%s %s: %v\nsteps %v\n%s", r.Phase, r.Error, r.Passed, r.Calls, r.Talk)
			}
		})
	}
}
