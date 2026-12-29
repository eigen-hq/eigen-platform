package modeltext

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArgs(t *testing.T) {
	schema := map[string]any{"properties": map[string]any{
		"unchecked": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"findings":  map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
		"body":      map[string]any{"type": "object"},
		"summary":   map[string]any{"type": "string"},
		"half":      map[string]any{"type": "boolean"},
		"until":     map[string]any{"type": []any{"string", "null"}},
		"zip":       map[string]any{"type": "string"},
		"disk":      map[string]any{"type": "integer"},
		"lines": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
			"qty": map[string]any{"type": "number"}, "note": map[string]any{"type": "string"}}}},
	}, "required": []any{"summary"}}
	for args, want := range map[string]string{
		// A size goes back as an answer said it (E-1285).
		`{"disk":"240 GB","summary":"8 GB"}`:               `{"disk":257698037760,"summary":"8 GB"}`,
		`{"disk":"1.5Gi","summary":"x"}`:                   `{"disk":1610612736,"summary":"x"}`,
		`{"disk":"2 people","summary":"x"}`:                `{"disk":"2 people","summary":"x"}`,
		`{"summary":"x","unchecked":"the mail server"}`:    `{"summary":"x","unchecked":["the mail server"]}`,
		`{"summary":"x","unchecked":"[\"a\",\"b\"]"}`:      `{"summary":"x","unchecked":["a","b"]}`,
		`{"summary":"x","unchecked":"","findings":"[]"}`:   `{"findings":[],"summary":"x","unchecked":[]}`,
		`{"summary":"x","findings":"it is broken"}`:        `{"summary":"x","findings":"it is broken"}`,
		`{"summary":"[1]","unchecked":["y"],"more":"[2]"}`: `{"summary":"[1]","unchecked":["y"],"more":"[2]"}`,
		`{"body":"{\"name\":\"Sales\"}"}`:                  `{"body":{"name":"Sales"}}`,
		`{"body":""}`:                                      `{"body":{}}`,
		`{"body":"Sales"}`:                                 `{"body":"Sales"}`,
		`{"body":"[1]"}`:                                   `{"body":"[1]"}`,
		// At every depth, and only what can mean one thing.
		`{"lines":[{"qty":"2","note":null}],"half":"true"}`: `{"half":true,"lines":[{"qty":2}]}`,
		`{"lines":{"qty":12345678901234567890}}`:            `{"lines":[{"qty":12345678901234567890}]}`,
		`{"lines":"[{\"qty\":\"2\"}]"}`:                     `{"lines":[{"qty":2}]}`,
		`{"lines":[{"qty":"1.200"}],"zip":1067}`:            `{"lines":[{"qty":"1.200"}],"zip":1067}`,
		`{"summary":null,"until":null,"else":null}`:         `{"summary":null,"until":null,"else":null}`,
		`not JSON`: `not JSON`,
	} {
		if got := string(Args(schema, json.RawMessage(args))); got != want {
			t.Errorf("%s: %s, want %s", args, got, want)
		}
	}
}

// The words to look for under another of their names (E-1215).
func TestArgsWords(t *testing.T) {
	text := map[string]any{"type": "string"}
	customer := func(required ...any) map[string]any {
		return map[string]any{"type": "object", "properties": map[string]any{"name": text, "city": text}, "required": required}
	}
	for _, c := range []struct {
		takes      map[string]any
		args, want string
	}{
		{map[string]any{"q": text, "limit": map[string]any{"type": "integer"}}, `{"query":"Weber","limit":"5"}`, `{"limit":5,"q":"Weber"}`},
		{map[string]any{"query": text}, `{"q":["Weber"]}`, `{"query":["Weber"]}`},
		// Two that could be meant, one given already, one that takes no text, or a name of something else.
		{map[string]any{"text": text, "words": text}, `{"q":"Weber"}`, `{"q":"Weber"}`},
		{map[string]any{"query": text}, `{"q":"Weber","query":"Adler"}`, `{"q":"Weber","query":"Adler"}`},
		{map[string]any{"text": map[string]any{"type": "boolean"}}, `{"q":"Weber"}`, `{"q":"Weber"}`},
		{map[string]any{"query": text}, `{"name":"Weber"}`, `{"name":"Weber"}`},
		// A name alone is the thing, where nothing else has to be known of it.
		{map[string]any{"customer": customer()}, `{"customer":"Hotel Adler"}`, `{"customer":{"name":"Hotel Adler"}}`},
		{map[string]any{"customer": customer("name")}, `{"customer":"Hotel Adler"}`, `{"customer":{"name":"Hotel Adler"}}`},
		{map[string]any{"customer": customer("name", "city")}, `{"customer":"Hotel Adler"}`, `{"customer":"Hotel Adler"}`},
	} {
		if got := string(Args(map[string]any{"properties": c.takes}, json.RawMessage(c.args))); got != c.want {
			t.Errorf("%s: %s, want %s", c.args, got, c.want)
		}
	}
}

// The platform's own tools call the words of a job for.
// A field under a name that is nearly its own (E-1642).
func TestArgsNearlyNamed(t *testing.T) {
	text := map[string]any{"type": "string"}
	for _, c := range []struct {
		takes      map[string]any
		needs      []any
		closed     bool
		args, want string
	}{
		{map[string]any{"thread": text}, []any{"thread"}, false, `{"thread_id":"t1"}`, `{"thread":"t1"}`},
		{map[string]any{"companyId": map[string]any{"type": "integer"}}, []any{"companyId"}, false, `{"company":7}`, `{"companyId":7}`},
		{map[string]any{"thread_id": text}, nil, true, `{"threadId":"t1"}`, `{"thread_id":"t1"}`},
		// A name for an id, one the tool may know without naming it, one given already, another kind, two that could be meant, another thing.
		{map[string]any{"companyId": text}, []any{"companyId"}, false, `{"company":"Weber"}`, `{"company":"Weber"}`},
		{map[string]any{"thread": text}, nil, false, `{"thread_id":"t1"}`, `{"thread_id":"t1"}`},
		{map[string]any{"thread": text}, []any{"thread"}, false, `{"thread":"t1","thread_id":"t2"}`, `{"thread":"t1","thread_id":"t2"}`},
		{map[string]any{"thread": map[string]any{"type": "boolean"}}, []any{"thread"}, false, `{"thread_id":1}`, `{"thread_id":1}`},
		{map[string]any{"thread": text}, []any{"thread"}, false, `{"threadId":"t1","thread_id":"t2"}`, `{"threadId":"t1","thread_id":"t2"}`},
		{map[string]any{"pa": text}, []any{"pa"}, false, `{"paid":"x"}`, `{"paid":"x"}`},
	} {
		schema := map[string]any{"properties": c.takes, "required": c.needs}
		if c.closed {
			schema["additionalProperties"] = false
		}
		if got := string(Args(schema, json.RawMessage(c.args))); got != c.want {
			t.Errorf("%s: %s, want %s", c.args, got, c.want)
		}
	}
}

func TestOwnArgs(t *testing.T) {
	job := map[string]any{"for": map[string]any{"type": "string"}, "operation": map[string]any{"type": "string"}}
	thing := map[string]any{"name": map[string]any{"type": "string", "description": "The app's name"}}
	for _, c := range []struct {
		takes      map[string]any
		args, want string
	}{
		{job, `{"query":"send invoices"}`, `{"for":"send invoices"}`},
		{job, `{"for":"a","query":"b"}`, `{"for":"a","query":"b"}`},
		{job, `{"operation":"restartApp"}`, `{"operation":"restartApp"}`},
		{thing, `{"app":"erp"}`, `{"name":"erp"}`},
		{thing, `{"app":"erp","name":"crm"}`, `{"app":"erp","name":"crm"}`},
		{thing, `{"reason":"erp"}`, `{"reason":"erp"}`},
		{map[string]any{"for": map[string]any{"type": "string", "enum": []any{"move", "leave"}}}, `{"q":"move"}`, `{"q":"move"}`},
		{map[string]any{"for": map[string]any{"type": "string"}, "q": map[string]any{"type": "string"}}, `{"query":"x"}`, `{"q":"x"}`},
	} {
		if got := string(OwnArgs(map[string]any{"properties": c.takes}, json.RawMessage(c.args))); got != c.want {
			t.Errorf("%s: %s, want %s", c.args, got, c.want)
		}
	}
}

// Fields that belong into the one thing a tool needs go in there.
func TestArgsWrapped(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"required":["change"],"properties":{"id":{"type":"integer"},
		"change":{"type":"object","properties":{"name":{"type":"string"},"rate":{"type":"number"}}}}}`), &schema); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"id":3,"name":"Roof","rate":"68"}`:   `{"change":{"name":"Roof","rate":68},"id":3}`,
		`{"id":3,"title":"Roof","rate":68}`:    `{"id":3,"title":"Roof","rate":68}`, // which of them is title?
		`{"change":{"name":"Roof"},"rate":68}`: `{"change":{"name":"Roof"},"rate":68}`,
		`{"id":3}`:                             `{"id":3}`,
	} {
		if got := string(Args(schema, json.RawMessage(args))); got != want {
			t.Errorf("%s: %s, want %s", args, got, want)
		}
	}
}

func TestMisfits(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"required":["kind","customer"],"properties":{
		"kind":{"enum":["invoice","quote"]},
		"customer":{"type":"object","additionalProperties":false,"properties":{"id":{"type":"integer"},"name":{"type":"string"}}},
		"lines":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["title"],"properties":{"title":{"type":"string"},"qty":{"type":"number"},"price":{"type":"number"}}}},
		"due":{"anyOf":[{"type":"string"},{"type":"null"}]},
		"of":{"oneOf":[{"type":"string"},{"type":"object","required":["app"]}]},
		"free":{"type":"object"}}}`), &schema); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"kind":"quote","customer":{"name":"Adler"},"lines":[{"title":"Oven","qty":2,"price":80.5}],"due":null,"free":{"x":[1]},"of":"a"}`: "",
		`{"kind":"quote","customer":"Hotel Adler"}`: "customer is text, not an object",
		`{"customer":{"id":1.5}}`:                   "kind is missing; customer.id is a number, not a whole number",
		`{"kind":"offer","customer":{}}`:            "kind is 'offer', not one of 'invoice', 'quote'",
		`{"kind":"quote","customer":{"title":"A"},"lines":[{"titel":"Oven","price":"80 euros"}]}`: "there is no customer.title; lines[0].title is missing; " +
			"lines[0].price is text, not a number; there is no lines[0].titel (did you mean lines[0].title?)",
		`{"kind":"quote","customer":{},"due":3,"of":{}}`: "due is a whole number, not text or null; of.app is missing",
		`{"kind":"quote","customer":{},"price":3}`:       "there is no price (did you mean lines[].price?)",
		`["quote"]`: "this is a list, not an object",
		`{"kind":"quote","customer":{},"lines":[{},{},{},{},{},{},{},{}]}`: "lines[0].title is missing; lines[1].title is missing; lines[2].title is missing; lines[3].title is missing; lines[4].title is missing; lines[5].title is missing; and 2 more",
	} {
		if got := strings.Join(Misfits(schema, json.RawMessage(args)), "; "); got != want {
			t.Errorf("%s:\n got %s\nwant %s", args, got, want)
		}
	}
}
