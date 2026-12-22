package formattest

import (
	"fmt"
	"testing"
)

func TestCompare(t *testing.T) {
	was := Shape{"spec": "object", "spec.a": "string", "spec.b": "object", "spec.b.c": "string", "spec.e": "string enum=x|y", "spec.n": "integer", "spec.l": "array", "spec.l[]": "string"}
	now := Shape{"spec": "object", "spec.a": "string", "spec.e": "string enum=x|z", "spec.n": "string", "spec.l": "array", "spec.l[]": "string",
		"spec.new": "string required", "spec.o": "object", "spec.o.p": "string required", "spec.q": "string"}
	var got []string
	for _, p := range compare("App", was, now) {
		got = append(got, p.what)
	}
	want := []string{"spec.b of App is gone.", `spec.e of App no longer takes "y".`, "spec.n of App was integer and is string now.",
		"spec.new of App must be there now, and stored ones may lack it."}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if ps := compare("App", was, was); len(ps) != 0 {
		t.Errorf("the same shape: %v", ps)
	}
	// A new format has nothing stored.
	if ps := compare("App", Shape{}, Shape{"spec": "object", "spec.a": "string required"}); len(ps) != 0 {
		t.Errorf("a new format: %v", ps)
	}
}

func TestType(t *testing.T) {
	type inner struct {
		X []int `json:"x"`
	}
	got := Type([]struct {
		inner
		M map[string]inner `json:"m,omitempty"`
		N any              `json:"-"`
	}{})
	want := Shape{"x": "array", "x[]": "integer", "m": "object", "m{}": "object", "m{}.x": "array", "m{}.x[]": "integer"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
