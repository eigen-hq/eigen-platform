package cell

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Whatever part of an app is not ready, people read which. The parts are read
// from the source, so a new one cannot be left out.
func TestEveryPartHasItsWords(t *testing.T) {
	src, err := os.ReadFile("cause.go")
	if err != nil {
		t.Fatal(err)
	}
	parts := regexp.MustCompile(`(?m)^\t[pP]art\w+ +Part = "(.+)"$`).FindAllStringSubmatch(string(src), -1)
	if len(parts) < 15 {
		t.Fatalf("found %d parts", len(parts))
	}
	for _, p := range parts {
		if why, raw := PlainCause(Part(p[1]).Waits("x")); why == "it did not get ready" || strings.Contains(raw, p[1]) {
			t.Errorf("%s: people read %q, %q", p[1], why, raw)
		}
	}
	if why, _ := PlainCause("something new: x"); why != "it did not get ready" {
		t.Errorf("a part nobody knows: %q", why)
	}
}

// A chart the cluster refuses (E-1075) is told in words, with what was
// refused beside it.
func TestPlainCauseOfAChart(t *testing.T) {
	said := `workload: Helm install failed: services "web" is forbidden: ValidatingAdmissionPolicy 'cell-chart-fence' with binding 'cell-chart-fence' denied request: a chart opens no port of the machine`
	why, raw := PlainCause(said)
	if !strings.Contains(why, "no app gets") || strings.Contains(why, "Validating") || !strings.HasSuffix(raw, "opens no port of the machine") {
		t.Errorf("%q, %q", why, raw)
	}
}
