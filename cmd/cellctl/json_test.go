package main

import (
	"strings"
	"testing"
	"time"
)

func TestJSON(t *testing.T) {
	args, asJSON := takeJSON([]string{"planned", "--json", "m1", "end"})
	if !asJSON || strings.Join(args, " ") != "planned m1 end" {
		t.Errorf("arguments: %v %v", args, asJSON)
	}
	if args, asJSON := takeJSON([]string{"status"}); asJSON || len(args) != 1 {
		t.Errorf("without it: %v %v", args, asJSON)
	}
	var b strings.Builder
	o := output{&b, true}
	if code := planned(t.Context(), nil, []string{"m1", "soon"}, o, time.Time{}); code != 2 {
		t.Errorf("a wrong time ends with %d", code)
	}
	want := `{"error":"\"soon\": say how long, up to 24h, such as 2h or 90m, or end","retry":false,"state":"failed"}` + "\n"
	if b.String() != want {
		t.Errorf("got %s, want %s", b.String(), want)
	}
}
