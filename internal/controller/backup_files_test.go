package controller

import "testing"

// restic's --include takes a pattern: a file's own brackets, stars and
// question marks are escaped, so the pattern names that one file (E-570).
func TestRestoreInclude(t *testing.T) {
	for rel, want := range map[string]string{
		"docs/Offer.docx":        "/docs/Offer.docx",
		"docs/Offer [final].pdf": `/docs/Offer \[final].pdf`,
		`a*b?c\d`:                `/a\*b\?c\\d`,
	} {
		if got := restoreInclude(rel); got != want {
			t.Errorf("restoreInclude(%q) = %q, want %q", rel, got, want)
		}
	}
}
