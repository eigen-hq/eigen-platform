package api

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/yaml"
)

// An AI gets a list of apps in short, also when it calls it by its name: what
// a look over all needs, and where the rest is (E-1201).
func TestToldInShort(t *testing.T) {
	body := []byte(`[{"name":"notes","phase":"Ready","groups":[],"open":false,"spec":{"image":"` + strings.Repeat("x", 4000) + `"},"uid":"1"},{"name":"wiki","phase":"Failed","trouble":{"says":"It does not start"}}]`)
	want := `[in short, without what is empty or no: getApp has all of one]` + "\n[2 in this list]\n" + `[{"name":"notes","phase":"Ready"},{"name":"wiki","phase":"Failed","trouble":{"says":"It does not start"}}]`
	for _, path := range []string{"/v0/apps", "/v0/apps?for=notes", "/v0/operations/listApps"} {
		if got := Told("GET", path, body, 1<<20, nil); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := Told("GET", "/v0/apps/notes", []byte(`{"spec":{}}`), 1<<20, nil); got != `{"spec":{}}` {
		t.Errorf("one app: %s", got)
	}
	if got := Told("GET", "/v0/apps", []byte(`{"error":"no"}`), 1<<20, nil); got != `{"error":"no"}` {
		t.Errorf("a refusal: %s", got)
	}
	// What it recorded, wherever in the contract it stands, not the manifest.
	change := []byte(`{"name":"notes-install-1","app":"notes","phase":"Pending","message":"","patch":{"source":{}},"approval":{"required":false}}`)
	want = `[in short, without what is empty or no: getChange has all of one]` + "\n" + `{"name":"notes-install-1","app":"notes","phase":"Pending","approval":{"required":false}}`
	for _, at := range [][2]string{{"POST", "/v0/apps"}, {"POST", "/v0/apps/notes/restart"}, {"POST", "/v0/operations/installApp"}} {
		if got := Told(at[0], at[1], change, 1<<20, nil); got != want {
			t.Errorf("%s %s: %s", at[0], at[1], got)
		}
	}
	if got := Told("POST", "/v0/apps", []byte(`{"error":"no","name":"notes"}`), 1<<20, nil); got != `{"error":"no","name":"notes"}` {
		t.Errorf("a refused change: %s", got)
	}
	// A record in pages: the page's own fields and those of its entries.
	page := []byte(`{"actions":[{"id":"7","actorKind":"person","actor":"anna","action":"restartApp","targets":["app/notes"],"outcome":"succeeded","startedAt":"2026-12-25T08:28:40Z","endedAt":"2026-12-25T08:28:41Z"}],"next":"7"}`)
	want = "[in short, without what is empty or no]\n" + `{"actions":[{"id":"7","actor":"anna","action":"restartApp","targets":["app/notes"],"outcome":"succeeded","startedAt":"2026-12-25T08:28:40Z","endedAt":"2026-12-25T08:28:41Z"}],"next":"7"}`
	if got := Told("GET", "/v0/actions?limit=1", page, 1<<20, nil); got != want {
		t.Errorf("a page: %s", got)
	}
	// Every other answer loses what holds nothing, once that is worth saying.
	one := `{"name":"notes","ports":[],"hosts":[],"aliases":[],"clients":[],"downloads":[],"credentials":[],"open":false,"auth":"\u003cwithheld\u003e"}`
	want = "[without the fields that hold nothing]\n" + `{"name":"notes","open":false,"auth":"<withheld>"}`
	if got := Told("GET", "/v0/apps/notes", []byte(one), 1<<20, nil); got != want {
		t.Errorf("one app with nothing in most fields: %s", got)
	}
	if got := Told("GET", "/v0/apps?for=trello", []byte(`[]`), 1<<20, nil); !strings.Contains(got, "nothing found with for=trello") {
		t.Errorf("nothing found: %s", got)
	}
}

// A long inbox names everything that waits, and a short one comes whole
// (E-1497): with its middle cut out, the agent said that nothing was to be
// removed while one removal waited (F87).
func TestToldLongInbox(t *testing.T) {
	inbox := func(n int) []byte {
		var items []map[string]any
		for i := range n {
			title := "Update app " + strconv.Itoa(i)
			if i == n/2 {
				title = "Remove Old wiki and delete its data"
			}
			items = append(items, map[string]any{"id": "change:" + strconv.Itoa(i), "kind": "change", "title": title, "why": strings.Repeat("because ", 60),
				"by": map[string]any{"kind": "agent", "name": "ops"}, "at": "2026-12-27T09:00:00Z", "actions": []any{map[string]any{"answer": "yes", "label": "Approve", "operation": "approveChange"}}})
		}
		raw, err := json.Marshal(map[string]any{"count": n, "items": items, "later": []any{}, "unreached": []any{}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, path := range []string{"/v0/inbox", "/v0/operations/listInbox"} {
		got := Told("GET", path, inbox(90), 30000, nil)
		if strings.Count(got, `"title"`) != 90 || !strings.Contains(got, "Remove Old wiki") || strings.Contains(got, "bytes left out") || !strings.HasPrefix(got, "[too long, so every entry is here in short: listInbox has all of one]\n[90 in items]") {
			t.Errorf("%s, a long one: %s", path, got)
		}
		if got := Told("GET", path, inbox(3), 30000, nil); strings.Count(got, "approveChange") != 3 || strings.Contains(got, "in short") {
			t.Errorf("%s, a short one: %s", path, got)
		}
	}
}

// Times and sizes read as the person's own: by the company's clock and as people
// say sizes. Nobody has to convert them, and both go back as they came
// (E-1285).
func TestToldInTheirWords(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ method, path, body, want string }{
		{"GET", "/v0/nodes", `[{"name":"one","disk":257698037760,"cpu":8,"calls":[]}]`, `[{"name":"one","disk":"240 GB","cpu":8,"calls":[]}]`},
		{"GET", "/v0/actions", `{"actions":[{"id":"7","startedAt":"2026-12-25T21:13:05Z"}],"next":"7"}`, `{"actions":[{"id":"7","startedAt":"2026-12-25T22:13:05+01:00"}],"next":"7"}`},
		{"GET", "/v0/capacity", `{"enough":true,"memory":{"size":8589934592,"reserved":1503238553.6},"cpu":{"size":4,"reserved":1.5},"disk":{"growth":-3145728}}`, `{"enough":true,"memory":{"size":"8 GB","reserved":"1.4 GB"},"cpu":{"size":4,"reserved":1.5},"disk":{"growth":"-3 MB"}}`},
		// In a sentence, in summer.
		{"GET", "/v0/apps/notes/backups", `{"message":"The last one ran at 2026-07-01 22:30 UTC."}`, `{"message":"The last one ran at 2026-07-02 00:30 CEST (2026-07-01 22:30 UTC)."}`},
		// What somebody else wrote stays as it is: it may go back into a file.
		{"GET", "/v0/deploys/notes/files", `{"text":"built 2026-12-25 21:13 UTC, 2026-12-25T21:13:05Z"}`, `{"text":"built 2026-12-25 21:13 UTC, 2026-12-25T21:13:05Z"}`},
	} {
		if got := Told(c.method, c.path, []byte(c.body), 1<<20, berlin); !strings.HasSuffix(got, c.want) {
			t.Errorf("%s: %s, want %s", c.path, got, c.want)
		}
	}
	piece := `n":"one","disk":257698037760,"cpu":8,"createdAt":"2026-12-25T21:13:05Z"},{"na`
	if got := ToldPiece(piece, false, berlin); got != strings.Replace(piece, "21:13:05Z", "22:13:05+01:00", 1) {
		t.Errorf("a piece: %s", got)
	}
	if got := ToldPiece(piece, true, berlin); !strings.Contains(got, `"disk":"240 GB","cpu":"8 bytes","createdAt":"2026-12-25T22:13:05+01:00"`) {
		t.Errorf("a piece with sizes: %s", got)
	}
}

// Every size in the contract is marked as one, or a model reads bare bytes.
func TestSizesAreMarked(t *testing.T) {
	var doc any
	if err := yaml.Unmarshal(OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	mixed := []string{"Check.max", "CheckResult.observed", "AppDataQuery.offset"} // in the unit of its kind, and a place in a text
	bytes := regexp.MustCompile(`(?i)\bbytes\b`)
	var look func(at string, v any)
	look = func(at string, v any) {
		switch v := v.(type) {
		case []any:
			for _, x := range v {
				look(at, x)
			}
		case map[string]any:
			for name, x := range v {
				in := at
				if name != "schemas" && strings.HasSuffix(at, "schemas") {
					in = name
				} else if at == "" || at == "components" {
					in = name
				}
				look(in, x)
				props, _ := x.(map[string]any)
				for field, f := range props {
					f, _ := f.(map[string]any)
					says, _ := f["description"].(string)
					if name == "properties" && f["type"] == "integer" && f["x-unit"] == nil && (bytes.MatchString(says) || strings.HasSuffix(strings.ToLower(field), "bytes")) && !slices.Contains(mixed, at+"."+field) {
						t.Errorf("%s of %s is in bytes: say so with x-unit: bytes", field, at)
					}
				}
			}
		}
	}
	look("", doc)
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
			if got := Told("POST", path, []byte(c.body), 1<<20, nil); got != c.want {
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
