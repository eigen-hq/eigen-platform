package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// output is where a command says its result: text for a person, or with --json
// one document for a program (E-1871).
type output struct {
	w    io.Writer
	json bool
}

// takeJSON takes --json out of the arguments, wherever it stands.
func takeJSON(args []string) ([]string, bool) {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" })
	return rest, len(rest) < len(args)
}

// document prints v and returns the exit code: 1 if it could not be written.
func (o output) document(v any, code int) int {
	if err := json.NewEncoder(o.w).Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, "write the result:", err)
		return 1
	}
	return code
}

// fail says what did not work, in the form of the platform API (E-519), and
// returns the exit code: 2 says that trying again does not help.
func (o output) fail(code int, format string, a ...any) int {
	text := fmt.Sprintf(format, a...)
	if o.json {
		return o.document(map[string]any{"state": "failed", "error": strings.TrimSpace(text), "retry": code != 2}, code)
	}
	fmt.Fprintln(os.Stderr, strings.TrimRight(text, "\n"))
	return code
}
