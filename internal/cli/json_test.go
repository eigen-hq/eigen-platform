package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/eigen-hq/eigen-platform/api"
)

// calls is how a program calls each command there is. One that is not here
// fails the test: a new command answers a program too, or says why not.
var calls = map[string][]string{
	"status":          {""},
	"ask":             {"Is everything running?"},
	"inbox":           {"", "@inbox"},
	"deploy":          {"https://git.example.com/anna/wiki --for me"},
	"apps list":       {""},
	"apps view":       {"wiki"},
	"apps open":       {"wiki"},
	"apps install":    {"wiki"},
	"apps update":     {"", "wiki --version 2", "--all"},
	"apps restart":    {"wiki", "wiki --no-wait"},
	"apps logs":       {"wiki"},
	"apps access":     {"wiki", "wiki --add anna", "wiki --everyone"},
	"apps pause":      {"wiki"},
	"apps resume":     {"wiki"},
	"apps remove":     {"wiki --delete-data --yes"},
	"apps catalog":    {""},
	"backups list":    {"", "wiki"},
	"backups create":  {"", "wiki"},
	"backups restore": {"wiki --backup latest --yes"},
	"changes list":    {""},
	"changes view":    {"wiki"},
	"changes approve": {"wiki --revision 5b1c9e"},
	"changes reject":  {"wiki"},
	"changes undo":    {"wiki"},
	"people list":     {""},
	"people view":     {"anna"},
	"people invite":   {"anna@example.com --name Anna"},
	"people lock":     {"anna --yes"},
	"people unlock":   {"anna"},
	"people remove":   {"anna --yes"},
	"groups list":     {""},
	"groups add":      {"sales anna"},
	"groups remove":   {"sales anna"},
	"machines list":   {""},
	"machines view":   {"wiki"},
	"machines plan":   {"wiki --yes"},
	"login":           {"@cell --account ci"},
	"logout":          {"", "@cell"},
	"whoami":          {""},
	"switch":          {"", "@cell"},
	"api":             {"listApps", "/v0/apps", "restartApp name=wiki"},
	"api find":        {"backup"},
	"api show":        {"listApps"},
	"update":          {""},
	"completion":      nil, // a script for the shell
}

// Every command answers a program with one document on stdout, and with
// nothing beside it.
func TestEveryCommandAnswersPrograms(t *testing.T) {
	var leaves []string
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		name := strings.TrimPrefix(c.CommandPath(), Name+" ")
		if !c.Hidden && c.HasParent() && (!c.HasSubCommands() || calls[name] != nil) {
			leaves = append(leaves, name)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk((&app{}).root())
	for name := range calls {
		if !slices.Contains(leaves, name) {
			t.Errorf("there is no %s any more", name)
		}
	}
	for _, name := range leaves {
		ways, known := calls[name]
		if !known {
			t.Errorf("%s is new: add to calls how a program calls it", name)
		}
		for _, way := range ways {
			t.Run(name+" "+way, func(t *testing.T) {
				m := signedIn(t, nil)
				m.answers = fromContract(t)
				if name == "apps access" { // nobody's own
					m.answers["GET /v0/apps/wiki"] = `{"name":"wiki"}`
				}
				if name == "backups create" { // what was left out is its own test
					m.answers["POST /v0/backups"] = `202 {"batch":"b","backups":[{"name":"s1","app":"wiki","phase":"Completed"}],"skipped":[]}`
				}
				in := ""
				if name == "login" || name == "logout" || name == "switch" {
					t.Setenv("EIGEN_TOKEN", "")
					t.Setenv("EIGEN_COMPANY", "")
					in = "app-password\n"
				}
				way := strings.NewReplacer("@cell", m.URL, "@inbox", m.item(t)).Replace(way)
				if name == "logout" || name == "switch" {
					if code, out, _ := m.run(t, in, "login", m.URL, "--account", "ci"); code != 0 {
						t.Fatalf("login: %s", out)
					}
				}
				args := append(strings.Fields(name), strings.Fields(way)...)
				if name == "ask" {
					args = []string{"ask", way}
				}
				code, out, errs := m.run(t, in, append(args, "--json")...)
				docs := []string{out}
				if name == "apps logs" { // the one whose course is the answer
					docs = strings.Split(strings.TrimSpace(out), "\n")
				}
				valid := !slices.ContainsFunc(docs, func(d string) bool { return !json.Valid([]byte(d)) })
				if code != 0 || errs != "" || !valid {
					t.Errorf("ends with %d\n%s\n%s", code, out, errs)
				}
			})
		}
	}
}

// What goes wrong is one document too, on stdout, with error in it and what
// the command had reached beside it.
func TestFailuresAnswerPrograms(t *testing.T) {
	m := signedIn(t, map[string]string{
		"GET /v0/apps/wiki":          `{"name":"wiki","title":"Wiki","phase":"Ready"}`,
		"GET /v0/apps/wiki/removal":  `{"says":"Its data stays.","deletesData":false}`,
		"POST /v0/apps/wiki/restart": `202 {"name":"c","app":"wiki","action":"restart","phase":"RolledBack","message":"It did not come up."}`,
	})
	for want, args := range map[int][]string{
		exitUsage:  {"apps", "remove", "wiki", "--json"},
		exitFailed: {"apps", "restart", "wiki", "--json"},
	} {
		code, out, errs := m.run(t, "", args...)
		var f struct {
			Error  string
			Code   string
			Result struct{ Phase string }
		}
		if err := json.Unmarshal([]byte(out), &f); err != nil || code != want || f.Error == "" || f.Code == "" || errs != "" {
			t.Errorf("%v: %d %v\n%s\n%s", args, code, err, out, errs)
		}
		if want == exitFailed && f.Result.Phase != "RolledBack" {
			t.Errorf("without the change: %s", out)
		}
	}
	for _, args := range [][]string{{"--json", "apps", "list", "--nope"}, {"apps", "list", "--nope", "--json"}, {"aps", "--json"}} {
		if code, out, errs := m.run(t, "", args...); code != exitUsage || !json.Valid([]byte(out)) || errs != "" {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
	// A filter's output holds only what it lets through.
	if code, out, errs := m.run(t, "", "apps", "restart", "wiki", "--jq", ".phase"); code != exitFailed || out != "" || !json.Valid([]byte(errs)) {
		t.Errorf("--jq: %d %q %q", code, out, errs)
	}
	// --json never asks, not even somebody at a terminal.
	if code, _, _ := m.as(t, somebody, "", "apps", "remove", "wiki", "--json"); code != exitUsage {
		t.Errorf("it asked: %d", code)
	}
	if code, out, _ := m.run(t, "", "--help", "--json"); code != 0 || !json.Valid([]byte(out)) || !strings.Contains(out, "apps install") {
		t.Errorf("--help --json: %d %.300s", code, out)
	}
}

func (m *madeUp) item(t *testing.T) string {
	var box inbox
	if err := json.Unmarshal([]byte(m.answers["GET /v0/inbox"]), &box); err != nil || len(box.Items) == 0 {
		t.Fatalf("no item in the inbox: %v", err)
	}
	return box.Items[0].ID
}

type node = map[string]any

func contractOf(t *testing.T) node {
	t.Helper()
	b, err := api.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc node
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func resolved(doc, s node) node {
	for {
		ref, ok := s["$ref"].(string)
		if !ok {
			return s
		}
		at := any(doc)
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			at = at.(node)[part]
		}
		s = at.(node)
	}
}

// answersOf calls f with every operation and the schema of what it answers.
func answersOf(doc node, f func(method, path, id string, schema node)) {
	for path, ms := range doc["paths"].(node) {
		for method, op := range ms.(node) {
			o, ok := op.(node)
			if !ok || o["operationId"] == nil {
				continue
			}
			for _, status := range []string{"200", "201", "202"} {
				r, ok := o["responses"].(node)[status].(node)
				if !ok {
					continue
				}
				c, _ := resolved(doc, r)["content"].(node)
				if j, ok := c["application/json"].(node); ok {
					f(strings.ToUpper(method), path, o["operationId"].(string), j["schema"].(node))
				} else {
					f(strings.ToUpper(method), path, o["operationId"].(string), nil)
				}
				break
			}
		}
	}
}

// fromContract is an answer for every call, made from what the contract says
// of it: everything went well.
func fromContract(t *testing.T) map[string]string {
	doc := contractOf(t)
	out := map[string]string{}
	answersOf(doc, func(method, path, _ string, s node) {
		b := []byte("two\nlines\n")
		if s != nil {
			b, _ = json.Marshal(example(doc, s, "", 0))
		}
		for old, name := range map[string]string{"/apps/{name}": "/apps/wiki", "/changes/{name}": "/changes/wiki", "/users/{name}": "/users/anna", "/groups/{name}": "/groups/sales", "/nodes/{name}": "/nodes/wiki", "/tasks/{name}": "/tasks/wiki", "/deploys/{name}": "/deploys/wiki"} {
			path = strings.Replace(path, old, name, 1)
		}
		out[method+" "+path] = string(b)
	})
	return out
}

func example(doc, s node, field string, deep int) any {
	s = resolved(doc, s)
	if all, ok := s["allOf"].([]any); ok {
		out := node{}
		for _, x := range all {
			v := example(doc, x.(node), field, deep)
			m, ok := v.(node)
			if !ok {
				return v
			}
			for k, x := range m {
				out[k] = x
			}
		}
		return out
	}
	for _, some := range []string{"oneOf", "anyOf"} {
		if any, ok := s[some].([]any); ok {
			return example(doc, any[0].(node), field, deep)
		}
	}
	if can, ok := s["enum"].([]any); ok {
		for _, well := range []string{"Succeeded", "Completed", "Ready", "Done"} {
			if slices.Contains(can, any(well)) {
				return well
			}
		}
		return can[0]
	}
	kind := s["type"]
	if kinds, ok := kind.([]any); ok {
		kind = kinds[0]
	}
	switch kind {
	case "array":
		if deep > 6 {
			return []any{}
		}
		return []any{example(doc, s["items"].(node), field, deep+1)}
	case "integer", "number":
		return 1
	case "boolean":
		return true
	case "string":
		if s["format"] == "date-time" {
			return "2026-12-30T10:00:00Z"
		}
		switch field {
		case "name", "app":
			return "wiki"
		case "username":
			return "anna"
		case "operation":
			return "approveChange"
		case "url":
			return "https://wiki.example.com"
		}
		return field
	}
	out := node{}
	props, _ := s["properties"].(node)
	for k, p := range props {
		if deep < 7 {
			out[k] = example(doc, p.(node), k, deep+1)
		}
	}
	return out
}

// Scripts and AIs read these fields. One that goes, or becomes something
// else, fails here, so that nobody does it unnoticed; new ones are noted by
// the test itself. Meant? Delete the line in testdata/fields.txt.
func TestFieldsStay(t *testing.T) {
	doc := contractOf(t)
	used := map[string]bool{}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, op := range strings.Fields(c.Annotations["ops"]) {
			used[op] = true
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk((&app{}).root())
	have := map[string]bool{}
	var note func(at string, s node, deep int)
	note = func(at string, s node, deep int) {
		s = resolved(doc, s)
		for _, x := range []string{"allOf", "oneOf", "anyOf"} {
			for _, part := range list(s[x]) {
				note(at, part.(node), deep)
			}
		}
		kind, _ := json.Marshal(s["type"])
		if items, ok := s["items"].(node); ok {
			note(at+"[]", items, deep)
			return
		}
		props, _ := s["properties"].(node)
		if props == nil && s["type"] != nil {
			have[at+" "+strings.Trim(string(kind), `"`)] = true
		}
		for k, p := range props {
			if deep < 2 {
				note(at+"."+k, p.(node), deep+1)
			}
		}
	}
	answersOf(doc, func(_, _, id string, s node) {
		if used[id] && s != nil {
			note(id, s, 0)
		}
	})
	const file = "testdata/fields.txt"
	b, _ := os.ReadFile(file)
	kept := strings.Fields(strings.ReplaceAll(string(b), " ", "\x00"))
	for _, l := range kept {
		if l = strings.ReplaceAll(l, "\x00", " "); !have[l] {
			t.Errorf("%s is gone: scripts that read it break", l)
		}
	}
	if t.Failed() || len(have) == len(kept) {
		return
	}
	var all []string
	for l := range have {
		all = append(all, l)
	}
	slices.Sort(all)
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(strings.Join(all, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("noted %s new fields in %s: commit it", strconv.Itoa(len(have)-len(kept)), file)
}

func list(v any) []any { l, _ := v.([]any); return l }
