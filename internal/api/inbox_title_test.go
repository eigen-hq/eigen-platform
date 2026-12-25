package api

import (
	"strings"
	"testing"

	apiextv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What waits for a yes names what it gives, not which setting it touches (E-589).
func TestChangeTitle(t *testing.T) {
	for patch, want := range map[string]string{
		`{"source":{"helm":{"values":{"resources":{"limits":{"memory":"1Gi"},"requests":{"memory":"640Mi"}}}}}}`: "Give files 1 GB of memory",
		`{"source":{"image":{"resources":{"limits":{"memory":"512Mi"}}}}}`:                                       "Give files 512 MB of memory",
		`{"source":{"image":{"tag":"2","resources":{"limits":{"memory":"1Gi"}}}}}`:                               "Change the settings of files",
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":445}]}}`:                                         "Let files reach 192.168.1.20",
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":445,"purpose":"Office file server"}]}}`:          "Let files reach Office file server (192.168.1.20)",
		`{"needs":{"outbound":[]}}`: "Change what files reaches outside the cell",
		`{"version":"2","digests":{"2":"sha256:x"},"access":{"groups":["all"]}}`: "Change the settings of files",
	} {
		cr := &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "files", Action: "update", Patch: &apiextv1.JSON{Raw: []byte(patch)}}}
		if got := changeTitle(cr, nil); got != want {
			t.Errorf("%s: %q, want %q", patch, got, want)
		}
	}
	asks := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{cell.LabelNewRights: "true"}}, Spec: cellv1.ChangeRequestSpec{App: "hr", Action: "update"}}
	if got := changeTitle(asks, nil); got != "Let hr do more since its update" {
		t.Errorf("a question of its own: %q", got)
	}
}

// Start shows the first line alone: no step of a task it does not show, and a cut that says so.
func TestSummaryOf(t *testing.T) {
	for in, want := range map[string]string{
		"Run it as `www-data` in Nextcloud [step 5]. It **waits**.\nMore.": "Run it as `www-data` in Nextcloud. It **waits**.",
		strings.Repeat("a", 201): strings.Repeat("a", 200) + "\u2026",
	} {
		if got := summaryOf(&cellv1.Task{Status: cellv1.TaskStatus{Result: in}}); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
