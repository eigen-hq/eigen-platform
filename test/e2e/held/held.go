// Package held says which cells the end-to-end tests may work on (E-1840).
// They delete apps by name, bring apps back from old backups and change how
// everybody signs in, so a cell where people work is none for them.
package held

import (
	"fmt"
	"slices"
	"strings"
)

// nobodys are the endings that never lead anywhere on the internet (RFC 2606,
// RFC 6761). A cell people reach has another one, wherever it runs and
// whatever it is called, so nobody has to mark it.
var nobodys = []string{"test", "example", "invalid", "localhost"}

// besidePeople are the tests that also run where people work: they change
// nothing that is not their own, no app, no person and no setting of the cell.
var besidePeople = []string{"TestGuideAnswers"}

// Why says why test must not run on the cell with this domain, "" when it may.
func Why(domain, test string) string {
	name, _, _ := strings.Cut(test, "/") // a subtest is its test's
	ending := domain[strings.LastIndex(domain, ".")+1:]
	if slices.Contains(nobodys, strings.ToLower(ending)) || slices.Contains(besidePeople, name) {
		return ""
	}
	return fmt.Sprintf("the cell %q has an address people reach, and %s could delete or change what is theirs: run it on a throwaway cell (docs/testing.md); nothing was touched", domain, name)
}
