package main

import (
	"strings"
	"testing"
)

func TestColorStates(t *testing.T) {
	got := colorStates("CELL   a.example  (tls acme)\nlogin  ok    warn is a word here\ndisk   FAIL  full\n")
	want := "CELL   a.example  (tls acme)\nlogin  \x1b[32mok\x1b[0m    warn is a word here\ndisk   \x1b[31mFAIL\x1b[0m  full\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if colored(&strings.Builder{}) {
		t.Error("colors where nobody sits at a terminal")
	}
}
