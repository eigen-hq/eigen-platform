package api

import (
	"encoding/json"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// An AI gets a list of apps in short, also when it calls it by its name: what
// a look over all needs, and where the rest is (E-1201).
func TestToldInShort(t *testing.T) {
	body := []byte(`[{"name":"notes","phase":"Ready","groups":[],"open":false,"spec":{"image":"` + strings.Repeat("x", 4000) + `"},"uid":"1"},{"name":"wiki","phase":"Failed","trouble":{"says":"It does not start"}}]`)
	want := `[in short, without what is empty or no: getApp has all of one]` + "\n[2 in this list]\n" + `[{"name":"notes","phase":"Ready"},{"name":"wiki","phase":"Failed","trouble":{"says":"It does not start"}}]`
	for _, path := range []string{"/v0/apps", "/v0/apps?for=notes", "/v0/operations/listApps"} {
		if got := Told("GET", path, body, 1<<20); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := Told("GET", "/v0/apps/notes", []byte(`{"spec":{}}`), 1<<20); got != `{"spec":{}}` {
		t.Errorf("one app: %s", got)
	}
	if got := Told("GET", "/v0/apps", []byte(`{"error":"no"}`), 1<<20); got != `{"error":"no"}` {
		t.Errorf("a refusal: %s", got)
	}
	// What it recorded, wherever in the contract it stands, not the manifest.
	change := []byte(`{"name":"notes-install-1","app":"notes","phase":"Pending","message":"","patch":{"source":{}},"approval":{"required":false}}`)
	want = `[in short, without what is empty or no: getChange has all of one]` + "\n" + `{"name":"notes-install-1","app":"notes","phase":"Pending","approval":{"required":false}}`
	for _, at := range [][2]string{{"POST", "/v0/apps"}, {"POST", "/v0/apps/notes/restart"}, {"POST", "/v0/operations/installApp"}} {
		if got := Told(at[0], at[1], change, 1<<20); got != want {
			t.Errorf("%s %s: %s", at[0], at[1], got)
		}
	}
	if got := Told("POST", "/v0/apps", []byte(`{"error":"no","name":"notes"}`), 1<<20); got != `{"error":"no","name":"notes"}` {
		t.Errorf("a refused change: %s", got)
	}
	// A record in pages: the page's own fields and those of its entries.
	page := []byte(`{"actions":[{"id":"7","actorKind":"person","actor":"anna","action":"restartApp","targets":["app/notes"],"outcome":"succeeded","startedAt":"2026-12-25T08:28:40Z","endedAt":"2026-12-25T08:28:41Z"}],"next":"7"}`)
	want = "[in short, without what is empty or no]\n" + `{"actions":[{"id":"7","actor":"anna","action":"restartApp","targets":["app/notes"],"outcome":"succeeded","startedAt":"2026-12-25T08:28:40Z","endedAt":"2026-12-25T08:28:41Z"}],"next":"7"}`
	if got := Told("GET", "/v0/actions?limit=1", page, 1<<20); got != want {
		t.Errorf("a page: %s", got)
	}
	// Every other answer loses what holds nothing, once that is worth saying.
	one := `{"name":"notes","ports":[],"hosts":[],"aliases":[],"clients":[],"downloads":[],"credentials":[],"open":false,"auth":"\u003cwithheld\u003e"}`
	want = "[without the fields that hold nothing]\n" + `{"name":"notes","open":false,"auth":"<withheld>"}`
	if got := Told("GET", "/v0/apps/notes", []byte(one), 1<<20); got != want {
		t.Errorf("one app with nothing in most fields: %s", got)
	}
	if got := Told("GET", "/v0/apps?for=trello", []byte(`[]`), 1<<20); !strings.Contains(got, "nothing found with for=trello") {
		t.Errorf("nothing found: %s", got)
	}
}

// A tool of an app says its data twice, beside its text and in it: a model
// reads it once, counted like any other list, and hears when it failed.
func TestToldOfATool(t *testing.T) {
	list := `{"items":[1,2,3,4,5]}`
	text := func(s string) string {
		raw, _ := json.Marshal(s)
		return `{"type":"text","text":` + string(raw) + `}`
	}
	for _, c := range []struct{ why, body, want string }{
		{"data twice", `{"resultType":"complete","content":[` + text(list) + `],"structuredContent":` + list + `,"_meta":{"a":1}}`, "[5 in items]\n" + list},
		{"only text", `{"content":[` + text("Two rooms are free.") + `]}`, "Two rooms are free."},
		{"text beside its data", `{"content":[` + text("Five of them:") + `],"structuredContent":{"n":5}}`, "Five of them:\n" + `{"n":5}`},
		{"a picture", `{"content":[{"type":"image","mimeType":"image/png","data":"AAAA"}]}`, "[image, image/png: not shown here]"},
		{"a no", `{"content":[` + text(`{"error":"Nobody is called that."}`) + `],"isError":true}`, "[the tool did not do it, and says why]\n" + `{"error":"Nobody is called that."}`},
		{"nothing", `{"content":[]}`, "[done; the tool says nothing more]"},
		{"a refusal of ours", `{"error":"no","next":[]}`, `{"error":"no","next":[]}`},
	} {
		for _, path := range []string{"/v0/apps/erp/tools/listPapers", "/v0/mcp-servers/github/tools/search", "/v0/operations/callAppTool"} {
			if got := Told("POST", path, []byte(c.body), 1<<20); got != c.want {
				t.Errorf("%s at %s: %s", c.why, path, got)
			}
		}
	}
}

// What x-brief keeps are fields of the answer or of its entries, and whole is
// an operation.
func TestBriefNamesFields(t *testing.T) {
	var doc map[string]any
	if err := yaml.Unmarshal(OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	type schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Items      json.RawMessage            `json:"items"`
	}
	// has tells whether at has the field, itself or in each of its entries.
	var has func(at json.RawMessage, field string) bool
	has = func(at json.RawMessage, field string) bool {
		var s schema
		if json.Unmarshal(at, &s) != nil {
			return false
		}
		if s.Items != nil {
			return has(s.Items, field)
		}
		head, rest, deeper := strings.Cut(field, ".")
		return s.Properties[head] != nil && (!deeper || has(s.Properties[head], rest))
	}
	check := func(at string, brief, answer any) {
		var b Brief
		raw, _ := json.Marshal(brief)
		if err := json.Unmarshal(raw, &b); err != nil {
			t.Fatal(err)
		}
		if b.Whole != "" && !strings.Contains(string(OpenAPI), "operationId: "+b.Whole+"\n") {
			t.Errorf("%s: there is no operation %q", at, b.Whole)
		}
		answer, err := Inline(doc, answer, 0)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ = json.Marshal(answer)
		var of struct {
			Content map[string]struct {
				Schema json.RawMessage `json:"schema"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &of); err != nil {
			t.Fatal(err)
		}
		for _, k := range b.Keep {
			if !has(of.Content["application/json"].Schema, k) {
				t.Errorf("%s: the answer has no %q", at, k)
			}
		}
	}
	n := 0
	for path, item := range doc["paths"].(map[string]any) {
		get, _ := item.(map[string]any)["get"].(map[string]any)
		if get["x-brief"] != nil {
			n++
			check(path, get["x-brief"], get["responses"].(map[string]any)["200"])
		}
	}
	for name, answer := range doc["components"].(map[string]any)["responses"].(map[string]any) {
		if b := answer.(map[string]any)["x-brief"]; b != nil {
			n++
			check(name, b, answer)
		}
	}
	if n < 3 {
		t.Errorf("only %d answers have x-brief", n)
	}
}
