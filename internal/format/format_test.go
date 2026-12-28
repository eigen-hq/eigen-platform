package format

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

var testSteps = [][]Change{
	{Rename("App", "spec.needs.db", "spec.needs.database"), Drop("App", "spec.legacy")},
	{Rename("App", "spec.access.ports[].number", "spec.access.ports[].port"), Default("App", "spec.kind", "web"),
		Value("App", "spec.access.reach", "internal", "company")},
	{Rename(Operation, "getApps", "listApps"), Drop(Operation, "oldTool")},
	{Rename("ConfigMap/cell-budget/budget.json", "month", "monthly"), Rename("ConfigMap/cell-mail-dns", "mail.domain", "mailDomain"),
		Rename("Secret/cell-app-keys/*", "type", "scheme")},
	{Custom("export/people/people.json", []string{"name"}, func(p map[string]any) error {
		if n, ok := p["name"].(string); ok {
			p["names"] = strings.Fields(n)
			delete(p, "name")
		}
		return nil
	})},
}

func same(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := errors.Join(json.Unmarshal(got, &g), yaml.Unmarshal([]byte(want), &w)); err != nil {
		t.Fatal(err)
	}
	if a, b := fmt.Sprint(g), fmt.Sprint(w); a != b {
		t.Errorf("got  %s\nwant %s", a, b)
	}
}

func TestSteps(t *testing.T) {
	old := `
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: wiki}
spec:
  legacy: 1
  needs: {db: {engine: postgres}}
  access: {reach: internal, ports: [{number: 9007199254740993, name: a}, {port: 2}]}
`
	want := `
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: wiki}
spec:
  kind: web
  needs: {database: {engine: postgres}}
  access: {reach: company, ports: [{port: 9007199254740993, name: a}, {port: 2}]}
`
	got, err := appJSON(testSteps, []byte(old))
	if err != nil {
		t.Fatal(err)
	}
	same(t, got, want)
	if !strings.Contains(string(got), "9007199254740993") {
		t.Error("a large number lost digits")
	}
	// Again: a document that has the steps stays as it is.
	if got, err = appJSON(testSteps, got); err != nil {
		t.Fatal(err)
	}
	same(t, got, want)
	// A bare spec, as a repository may hold it.
	if got, err = appJSON(testSteps, []byte("needs: {db: {engine: mysql}}")); err != nil {
		t.Fatal(err)
	}
	same(t, got, "{kind: web, needs: {database: {engine: mysql}}}")

	// A change's patch holds a part of an App: it takes no defaults.
	cr := map[string]any{"spec": map[string]any{"patch": map[string]any{"needs": map[string]any{"db": nil}}, "replace": map[string]any{"legacy": true}}}
	if err := convert(testSteps, "ChangeRequest", cr); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(cr)
	same(t, raw, "{spec: {patch: {needs: {database: null}}, replace: {kind: web}}}")

	agent := map[string]any{"spec": map[string]any{"tools": []any{"getApps", "listApps", "oldTool"}, "withoutTools": []any{"getApps"}}}
	if err := convert(testSteps, "Agent", agent); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(agent)
	same(t, raw, "{spec: {tools: [listApps], withoutTools: [listApps]}}")

	if raw, err = convertJSON(testSteps, "export/people/people.json", []byte(`[{"name":"Ada Lovelace"},{"names":["Bob"]}]`)); err != nil {
		t.Fatal(err)
	}
	same(t, raw, "[{names: [Ada, Lovelace]}, {names: [Bob]}]")

	for _, c := range []struct{ kind, name, data, want string }{
		{"ConfigMap", "cell-budget", `{"budget.json": "{\"month\":5}", "warned": "x"}`, `{"budget.json": "{\"monthly\":5}", "warned": "x"}`},
		{"ConfigMap", "cell-mail-dns", `{"mail.domain": "example.org"}`, `{"mailDomain": "example.org"}`},
		// {"type":"Basic"} and {"scheme":"Basic"}
		{"Secret", "cell-app-keys", `{"wiki.1": "eyJ0eXBlIjoiQmFzaWMifQ=="}`, `{"wiki.1": "eyJzY2hlbWUiOiJCYXNpYyJ9"}`},
	} {
		var obj map[string]any
		if err := json.Unmarshal([]byte(`{"data":`+c.data+`}`), &obj); err != nil {
			t.Fatal(err)
		}
		if err := setting(testSteps, c.kind, c.name, obj); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(obj["data"])
		same(t, raw, c.want)
	}

	_, err = AppJSON([]byte(fmt.Sprintf("metadata: {annotations: {%s: \"%d\"}}\nspec: {}", Annotation, Current+1)))
	if !errors.As(err, new(Newer)) {
		t.Errorf("a manifest of a newer cell: %v", err)
	}
}

// Manifests as they were on 2026-12-22, the catalog's and one of a
// company's own app, read strictly in every later release: exports, backups
// and repositories hold them. Never change the files; a step is missing.
func TestAppsOfFormat2(t *testing.T) {
	files, err := filepath.Glob("testdata/format-2/*.yaml")
	if err != nil || len(files) < 10 {
		t.Fatalf("%v %v", files, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		app, err := App(raw)
		if err != nil {
			t.Errorf("%s: %v", f, err)
		} else if app.Spec.Title == "" || app.Spec.Version == "" {
			t.Errorf("%s: no title or version", f)
		}
	}
}

// A cell that thought with the open model of before E-1560 thinks with one of
// the list after the update; its other providers stay.
func TestOpenModelMovesAlong(t *testing.T) {
	enc := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	raw, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": "cell-agent-llm"}, "data": map[string]any{
		"order": enc("open big"), "open.provider": enc("cell"), "open.model": enc("cell-qwen3-4b-instruct-2507"), "big.provider": enc("openai"), "big.model": enc("large")}})
	o, err := Stored(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, _, _ := unstructured.NestedStringMap(o.Object, "data")
	if data["open.model"] != enc("cell-gemma-4-e2b") || data["big.model"] != enc("large") || data["order"] != enc("open big") {
		t.Errorf("%v", data)
	}
}

// A setting or resource of a lost cell comes in today's form, also one an
// older release wrote.
func TestStored(t *testing.T) {
	steps := [][]Change{{Rename("ConfigMap/cell-places/places.json", "addr", "address"), Rename("Agent", "spec.halted", "spec.paused")}}
	for raw, want := range map[string]string{
		`{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"cell-places"},"data":{"places.json":"{\"addr\":\"1.2.3.4\"}"}}`: `{"apiVersion":"v1","data":{"places.json":"{\"address\":\"1.2.3.4\"}"},"kind":"ConfigMap","metadata":{"name":"cell-places"}}`,
		`{"apiVersion":"cell.internal/v1alpha1","kind":"Agent","metadata":{"name":"ops"},"spec":{"halted":true,"maxTasks":3}}`:     `{"apiVersion":"cell.internal/v1alpha1","kind":"Agent","metadata":{"name":"ops"},"spec":{"maxTasks":3,"paused":true}}`,
	} {
		o, err := storedIn(steps, []byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		js, err := o.MarshalJSON()
		if err != nil || strings.TrimSpace(string(js)) != want {
			t.Errorf("%s\nwant %s\nerr %v", js, want, err)
		}
	}
	for _, raw := range []string{`"text"`, `null`, `[]`, `{"spec":{}}`, `{`} {
		if o, err := storedIn(steps, []byte(raw)); err == nil {
			t.Errorf("%s is no object: %v", raw, o)
		}
	}
}
