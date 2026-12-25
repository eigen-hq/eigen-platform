package controller

import (
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func TestPlainManifestErrors(t *testing.T) {
	for text, want := range map[string]string{
		"needs:\n  models: llama\n": "the field needs.models holds a text, where a list belongs",
		"titel: x\n":                "the field \"titel\" is not part of an app manifest; check its spelling and indentation",
	} {
		if _, _, err := parseManifest(text); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}

// A rollback held up by a certificate the cell could not get yet says
// nothing needs to be done, not to restore a backup.
func TestNotHealthyEither(t *testing.T) {
	cert := "The update of Memos stopped after 5 minutes: the app did not become healthy, because " + cell.CertNotYet +
		": Let's Encrypt's limit of new certificates for this domain is used up for now. Nothing is wrong with the app or the cell, which asks again by itself on 2026-12-13 05:56 UTC. " + rollingBack
	if got := notHealthyEither(cert, true); strings.Contains(got, "Restore") || !strings.HasSuffix(got, "05:56 UTC. The previous version is back and opens by itself once its certificate is there: nothing needs to be done.") {
		t.Errorf("certificate: %q", got)
	}
	other := "The update of Memos stopped after 5 minutes: the app did not become healthy, because its program did not start. " + rollingBack
	if got := notHealthyEither(other, false); !strings.Contains(got, "Restore the backup from before the change") {
		t.Errorf("program: %q", got)
	}
	if got := notHealthyEither(other, true); strings.Contains(got, "Restore the backup") || !strings.Contains(got, "ask an agent") {
		t.Errorf("program, the data restored: %q", got)
	}
}
