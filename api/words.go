package api

import (
	"regexp"
	"strings"
)

// recorded is what a description notes for those who build the platform:
// "(E-359)", "(admins, E-359)".
var recorded = regexp.MustCompile(`\s*\((?:[^()]*\b)?E-\d+[^()]*\)`)

// InWords is what an operation does, in a sentence for a person: the first of
// its description, without the decisions that names and without a full stop.
func InWords(description string) string {
	s := strings.Join(strings.Fields(recorded.ReplaceAllString(description, "")), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}
