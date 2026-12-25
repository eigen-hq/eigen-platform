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
		if got := Told(path, body, 1<<20); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := Told("/v0/apps/notes", []byte(`{"spec":{}}`), 1<<20); got != `{"spec":{}}` {
		t.Errorf("one app: %s", got)
	}
	if got := Told("/v0/apps", []byte(`{"error":"no"}`), 1<<20); got != `{"error":"no"}` {
		t.Errorf("a refusal: %s", got)
	}
	if got := Told("/v0/apps?for=trello", []byte(`[]`), 1<<20); !strings.Contains(got, "nothing found with for=trello") {
		t.Errorf("nothing found: %s", got)
	}
}

// What x-brief keeps are fields of the list's entries, and whole is an
// operation.
func TestBriefNamesFields(t *testing.T) {
	var doc map[string]any
	if err := yaml.Unmarshal(OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	contract, n := string(OpenAPI), 0
	for path, item := range doc["paths"].(map[string]any) {
		get, _ := item.(map[string]any)["get"].(map[string]any)
		if get["x-brief"] == nil {
			continue
		}
		n++
		b := briefs()[path]
		if !strings.Contains(contract, "operationId: "+b.Whole+"\n") {
			t.Errorf("%s: there is no operation %q", path, b.Whole)
		}
		answer, err := Inline(doc, get["responses"].(map[string]any)["200"], 0)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(answer)
		var of struct {
			Content map[string]struct {
				Schema struct {
					Items struct {
						Properties map[string]any `json:"properties"`
					} `json:"items"`
				} `json:"schema"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &of); err != nil {
			t.Fatal(err)
		}
		for _, k := range b.Keep {
			if of.Content["application/json"].Schema.Items.Properties[k] == nil {
				t.Errorf("%s: an entry has no %q", path, k)
			}
		}
	}
	if n == 0 {
		t.Error("no list has x-brief")
	}
}
