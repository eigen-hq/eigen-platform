package cell

import (
	"testing"
	"time"
)

// Deleting a cell with everything takes the exports of its own domain, never
// those of a neighbor in the same storage (E-1430).
func TestExportOf(t *testing.T) {
	at := time.Date(2026, 12, 26, 9, 5, 0, 0, time.UTC)
	if f := ExportFolder("Example.org", at); !ExportOf(f, "example.org") {
		t.Errorf("%s is not of example.org", f)
	}
	for _, other := range []string{"shop.example.org", "example.org-shop", "example.organic", "other.org"} {
		if f := ExportFolder(other, at); ExportOf(f, "example.org") {
			t.Errorf("%s counts as of example.org", f)
		}
	}
	if ExportOf("example.org-old copies", "example.org") || ExportOf("example.org-", "example.org") {
		t.Error("a folder a person made counts as an export")
	}
}
