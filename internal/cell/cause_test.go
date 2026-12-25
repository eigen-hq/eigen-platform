package cell

import (
	"strings"
	"testing"
)

// A chart the cluster refuses (E-1075) is told in words, with what was
// refused beside it.
func TestPlainCauseOfAChart(t *testing.T) {
	said := `workload: Helm install failed: services "web" is forbidden: ValidatingAdmissionPolicy 'cell-chart-fence' with binding 'cell-chart-fence' denied request: a chart opens no port of the machine`
	why, raw := PlainCause(said)
	if !strings.Contains(why, "no app gets") || strings.Contains(why, "Validating") || !strings.HasSuffix(raw, "opens no port of the machine") {
		t.Errorf("%q, %q", why, raw)
	}
}
