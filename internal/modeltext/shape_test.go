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
