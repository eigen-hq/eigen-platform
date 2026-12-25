package api

import (
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// InWords is what an operation does, in a sentence for a person: the first of
// its description, without the decisions that names and without a full stop.
func InWords(description string) string {
	s := strings.Join(strings.Fields(modeltext.Description(description)), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}
