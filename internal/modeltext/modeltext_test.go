package modeltext

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// A long tool result keeps its start and, more of it, its end, cut on
// whole characters, with a marker that says how many bytes it left out.
func TestCut(t *testing.T) {
	marker := regexp.MustCompile(`\n\[(\d+) bytes left out\]\n`)
	for _, s := range []string{"", "abc", strings.Repeat("x", 60), strings.Repeat("a", 100) + strings.Repeat("b", 100),
		strings.Repeat("ä", 100), "a" + strings.Repeat("€", 70) + "b"} {
		got := Cut(s, 60)
		if len(s) <= 60 {
			if got != s {
				t.Errorf("Cut(%q) = %q, want it whole", s, got)
			}
			continue
		}
		loc := marker.FindStringSubmatchIndex(got)
		if len(got) > 60 || !utf8.ValidString(got) || loc == nil {
			t.Errorf("Cut(%q) = %q: %d bytes, valid %v", s, got, len(got), utf8.ValidString(got))
			continue
		}
		head, tail := got[:loc[0]], got[loc[1]:]
		left, _ := strconv.Atoi(got[loc[2]:loc[3]])
		if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) || left != len(s)-len(head)-len(tail) || len(tail) <= len(head) || head == "" {
			t.Errorf("Cut(%q) = %q: head %q, tail %q, left %d", s, got, head, tail, left)
		}
	}
}

// A list says how many it holds, and one too long for the model keeps every
// entry: it loses its largest fields, never apps from its middle.
func TestAnswer(t *testing.T) {
	if got := Answer([]byte(`[{"name":"wiki"},{"name":"chat"}]`), 100); got != "[2 in this list]\n"+`[{"name":"wiki"},{"name":"chat"}]` {
		t.Errorf("a short list: %q", got)
	}
	if got := Answer([]byte(`[]`), 100); got != "[0 in this list]\n[]" {
		t.Errorf("an empty list: %q", got)
	}
	for _, s := range []string{`{"name":"wiki"}`, "null", "a log line"} {
		if got := Answer([]byte(s), 100); got != s {
			t.Errorf("no list: %q", got)
		}
	}
	if got := Answer([]byte(`{"on":true,"devices":[1,2,3,4,5],"asks":[]}`), 100); !strings.HasPrefix(got, "[5 in devices]\n{") {
		t.Errorf("lists of an object: %q", got)
	}
	var apps []map[string]string
	for i := range 7 {
		apps = append(apps, map[string]string{"name": "app-" + strconv.Itoa(i), "phase": "Ready", "spec": strings.Repeat("x", 500)})
	}
	body, err := json.Marshal(apps)
	if err != nil {
		t.Fatal(err)
	}
	got := Answer(body, 1000)
	if !strings.HasPrefix(got, "[7 in this list]\n") || !strings.Contains(got, "without: spec.") || strings.Contains(got, "left out]") || strings.Count(got, `"phase":"Ready"`) != 7 {
		t.Errorf("a long list: %q", got)
	}
}

// Nothing found with a filter is not nothing there (E-845).
func TestNone(t *testing.T) {
	if got := None("/v0/apps?for=our+notes", []byte(`[]`)); !strings.Contains(got, "for=our notes") || !strings.Contains(got, "look through all") {
		t.Errorf("an empty search: %q", got)
	}
	for path, body := range map[string]string{"/v0/apps": `[]`, "/v0/apps?for=a": `[{"name":"a"}]`, "/v0/inbox?x=1": `{"items":[]}`, "/v0/apps?for=b": `null`} {
		if got := None(path, []byte(body)); got != "" {
			t.Errorf("%s %s: %q", path, body, got)
		}
	}
}

// The numbers of decisions stay with those who build the platform.
func TestDescription(t *testing.T) {
	for in, want := range map[string]string{
		"Lists the apps (admins, E-359).":                         "Lists the apps.",
		"Reads it (E-1, E-22) and says so (in the cell).":         "Reads it and says so (in the cell).",
		"What waits for a person (an update, a request).\n\nX.\n": "What waits for a person (an update, a request).\n\nX.",
	} {
		if got := Description(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A list or an object some models write as text is the one they mean (E-937).
func TestArgs(t *testing.T) {
	schema := map[string]any{"properties": map[string]any{
		"unchecked": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"findings":  map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"body":      map[string]any{"type": "object"},
		"summary":   map[string]any{"type": "string"},
	}}
	for args, want := range map[string]string{
		`{"summary":"x","unchecked":"the mail server"}`:    `{"summary":"x","unchecked":["the mail server"]}`,
		`{"summary":"x","unchecked":"[\"a\",\"b\"]"}`:      `{"summary":"x","unchecked":["a","b"]}`,
		`{"summary":"x","unchecked":"","findings":"[]"}`:   `{"findings":[],"summary":"x","unchecked":[]}`,
		`{"summary":"x","findings":"it is broken"}`:        `{"summary":"x","findings":"it is broken"}`,
		`{"summary":"[1]","unchecked":["y"],"more":"[2]"}`: `{"summary":"[1]","unchecked":["y"],"more":"[2]"}`,
		`{"body":"{\"name\":\"Sales\"}"}`:                  `{"body":{"name":"Sales"}}`,
		`{"body":""}`:                                      `{"body":{}}`,
		`{"body":"Sales"}`:                                 `{"body":"Sales"}`,
		`{"body":"[1]"}`:                                   `{"body":"[1]"}`,
		`not JSON`:                                         `not JSON`,
	} {
		if got := string(Args(schema, json.RawMessage(args))); got != want {
			t.Errorf("%s: %s, want %s", args, got, want)
		}
	}
}

// An answer comes without what holds nothing, in its own order; false, 0 and
// what stands in a list are answers.
func TestLight(t *testing.T) {
	for in, want := range map[string]string{
		`{"name":"erp","groups":[],"open":false,"count":0,"answer":null,"placement":{},"note":"","in":{"b":[],"a":{"c":null}}}`: `{"name":"erp","open":false,"count":0}`,
		`[{"z":1,"a":null},{},null,"",[]]`:                            `[{"z":1},{},null,"",[]]`,
		`{"secret":"\u003cwithheld\u003e","id":12345678901234567890}`: `{"secret":"<withheld>","id":12345678901234567890}`,
		`{"groups":[]}`:   `{}`,
		`{"a":1} {"b":2}`: "", `{"a":`: "", `not JSON`: "", ``: "", `"text"`: "", `{"a":1}`: "",
	} {
		same := want == ""
		if same {
			want = in
		}
		got, left := Light([]byte(in), nil)
		if string(got) != want || left != (!same && !strings.Contains(in, "withheld")) {
			t.Errorf("%s: %s, %v", in, got, left)
		}
	}

	in := `{"next":"7","actions":[{"id":"1","actor":"anna","app":{"name":"erp","at":1,"open":false},"paused":false,"why":{"asked":false,"by":[]}}]}`
	want := `{"actions":[{"actor":"anna","app":{"name":"erp"},"why":{"asked":false}}]}`
	if got, left := Light([]byte(in), Keep([]string{"actions.actor", "actions.app.name", "actions.app.open", "actions.paused", "actions.why"})); string(got) != want || !left {
		t.Errorf("kept %s", got)
	}
}
