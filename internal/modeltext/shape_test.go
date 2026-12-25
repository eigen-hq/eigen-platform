package modeltext

import (
	"encoding/json"
	"testing"
)

func TestShape(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"required":["title"],"properties":{
		"mode":{"type":"string","enum":["auto","on"]},
		"title":{"type":"string","maxLength":80,"description":"What people call it (E-12). They read it everywhere."},
		"groups":{"type":"array","items":{"type":"string"}},
		"port":{"type":"integer","format":"int32","minimum":1,"maximum":65535,"default":80},
		"database":{"type":"object","required":["use"],"properties":{"use":{"type":"boolean"},"engine":{"type":"string","description":"Which one, postgres when left out."}}},
		"cache":{"type":"object","required":["use"],"properties":{"use":{"type":"boolean"},"engine":{"type":"string","description":"Which one, postgres when left out."}}},
		"values":{"type":"object","additionalProperties":{"type":"string"}},
		"who":{"oneOf":[{"type":"string"},{"type":"null"}]},
		"any":{}
	}}`), &schema); err != nil {
		t.Fatal(err)
	}
	const whole = `{title: string /* What people call it. They read it everywhere */, any?: any, cache?: {use: boolean, engine?: string /* Which one, postgres when left out */}, database?: same as cache, ` +
		`groups?: string[], mode?: 'auto' | 'on', port?: integer /* 80 by default; 1 to 65535 */, values?: {[name]: string}, who?: string | null}`
	if got, cut := Shape(schema, 0); got != whole || cut {
		t.Errorf("whole, cut %t:\n%s\n%s", cut, got, whole)
	}
	const short = `{title: string /* What people call it. They read it everywhere */, any?: any, cache?: {…}, database?: {…}, ` +
		`groups?: string[], mode?: 'auto' | 'on', port?: integer /* 80 by default; 1 to 65535 */, values?: {[name]: string}, who?: string | null}`
	if got, cut := Shape(schema, 260); got != short || !cut {
		t.Errorf("short, cut %t:\n%s\n%s", cut, got, short)
	}
}

func TestStart(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Short.\n One line.", "Short. One line."},
		{"The first sentence. The second one is too long to stay.", "The first sentence. …"},
		{"No sentence ends anywhere near here", "No sentence ends …"},
	} {
		if got := Start(c.in, 24); got != c.want {
			t.Errorf("%q: %q", c.in, got)
		}
	}
}

// The arguments of a tool keep what a model writes by; what only the API
// checks goes, and a text of several properties stands once.
func TestLean(t *testing.T) {
	long := "The variable the app reads it from, such as DATABASE_URL or REDIS_URL for a cache, by default the usual one."
	block := `{"type":"object","additionalProperties":false,"required":["use"],"properties":{"use":{"type":"boolean"},"env":{"type":"string","description":"` + long + `"}}}`
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"type":"object","additionalProperties":false,"required":["title"],"properties":{
		"title":{"type":"string","minLength":1,"maxLength":120,"description":"What to do."},
		"pattern":{"type":"string","pattern":"^[a-z]+$","maxLength":63},
		"name":{"type":"string","pattern":"^[a-z]+$","description":"Its name."},
		"since":{"type":"string","format":"date-time","default":"now"},
		"hours":{"type":"integer","format":"int64","minimum":1,"maximum":720},
		"labels":{"type":"object","additionalProperties":{"type":"string","minLength":1}},
		"kinds":{"type":"array","uniqueItems":true,"minItems":1,"maxItems":8,"items":{"type":"string","enum":["a","b"],"maxLength":5}},
		"cache":`+block+`,"database":`+block+`}}`), &schema); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(Lean(schema))
	var want any
	if err := json.Unmarshal([]byte(`{"type":"object","required":["title"],"properties":{
		"title":{"type":"string","maxLength":120,"description":"What to do."},
		"pattern":{"type":"string","pattern":"^[a-z]+$"},
		"name":{"type":"string","description":"Its name."},
		"since":{"type":"string","format":"date-time","default":"now"},
		"hours":{"type":"integer","minimum":1,"maximum":720},
		"labels":{"type":"object","additionalProperties":{"type":"string"}},
		"kinds":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"string","enum":["a","b"]}},
		"cache":{"type":"object","required":["use"],"properties":{"use":{"type":"boolean"},"env":{"type":"string","description":"`+long+`"}}},
		"database":{"type":"object","required":["use"],"properties":{"use":{"type":"boolean"},"env":{"type":"string"}}}}}`), &want); err != nil {
		t.Fatal(err)
	}
	if w, _ := json.Marshal(want); string(got) != string(w) {
		t.Errorf("got  %s\nwant %s", got, w)
	}
}

func TestPlace(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{
		"companyId":{"type":"integer"},"title":{"type":"string"},
		"lines":{"type":"array","items":{"type":"object","properties":{"price":{"type":"number"},"note":{"type":"string"}}}},
		"change":{"type":"object","properties":{"seller":{"type":"object","properties":{"city":{"type":"string"},"note":{"type":"string"}}}}}}}`), &schema); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"company_id": "companyId", "company": "companyId", "titel": "title", "price": "lines[].price", "city": "change.seller.city", "note": "change.seller.note or lines[].note", "colour": ""} {
		if at := Place(schema, name); at != want {
			t.Errorf("%s stands at %q, not at %q", name, at, want)
		}
	}
}
