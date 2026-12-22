package deploy

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// In a copy of an app the original's names inside the cell are the copy's
// own (E-476): what an app wrote into its data (Nextcloud's config.php)
// leads to the copy's database. The DNS step runs as the installer runs
// it, with a kubectl that prints what it would apply.
func TestCopiesFindTheirOwnDatabase(t *testing.T) {
	out := clusterDNS(t)
	rules := regexp.MustCompile(`(?s)cluster\.local:53 \{\s+view (\S+) \{\s+expr ([^\n]+)\n.*?rewrite name regex (\S+) (\S+) answer auto`).FindAllStringSubmatch(out, -1)
	if len(rules) != 2 {
		t.Fatalf("%d rules for copies in:\n%s", len(rules), out)
	}
	for i, s := range []string{"copy", "rtest"} {
		// Only a copy's own pods, and only for its original's names.
		if want := `metadata('kubernetes/client-namespace') matches '^app-.+-` + s + `$' && name() endsWith '.' + trimSuffix(metadata('kubernetes/client-namespace'), '-` + s + `') + '.svc.cluster.local.'`; rules[i][2] != want {
			t.Errorf("%s: view %s, want %s", s, rules[i][2], want)
		}
		re := regexp.MustCompile(rules[i][3])
		to := strings.NewReplacer("{1}", "${1}", "{2}", "${2}").Replace(rules[i][4])
		for name, want := range map[string]string{
			"db-rw.app-nextcloud.svc.cluster.local.": "db-rw.app-nextcloud-" + s + ".svc.cluster.local",
			"web.0.app-a-b.svc.cluster.local.":       "web.0.app-a-b-" + s + ".svc.cluster.local",
		} {
			if got := re.ReplaceAllString(name, to); got != want {
				t.Errorf("%s: %s becomes %s, want %s", s, name, got, want)
			}
		}
	}
}

// clusterDNS is what the installer's DNS step applies.
func clusterDNS(t *testing.T) string {
	t.Helper()
	script := read(t, "bootstrap.sh")
	from, to := strings.Index(script, "\ncopies=\n"), strings.Index(script, "\n# Cluster DNS stays with the platform")
	if from < 0 || to < from {
		t.Fatal("bootstrap.sh: no cluster DNS step")
	}
	out, err := exec.Command("bash", "-euc", `kubectl() { cat; }
CELL_DOMAIN=cell.example domain_re='cell\.example' ptr=
`+script[from:to]+`
printf '%s' "$dns"`).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return string(out)
}

// The cell answers only the addresses of the hosts it serves: the MX and
// SPF of a domain an app answers on come from public DNS (E-634). The block
// for them comes before the one with the hosts, which has no view.
func TestServedHostsAnswerAddressesOnly(t *testing.T) {
	blocks := regexp.MustCompile(`(?s)\n    cell\.example:53 \{\n(.*?)\n    \}`).FindAllStringSubmatch(clusterDNS(t), -1)
	if len(blocks) != 4 {
		t.Fatalf("%d blocks for the cell's domain", len(blocks))
	}
	records, served := blocks[2][1], blocks[3][1]
	if !strings.Contains(records, "expr !(type() in ['A', 'AAAA', 'HTTPS', 'SVCB'])") || strings.Contains(records, "hosts ") || !strings.Contains(records, "forward . /etc/resolv.conf") {
		t.Errorf("every other type:\n%s", records)
	}
	if strings.Contains(served, "view ") || !strings.Contains(served, "hosts /etc/coredns/custom/served.hosts") {
		t.Errorf("served hosts:\n%s", served)
	}
}
