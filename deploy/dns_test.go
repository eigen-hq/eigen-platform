package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	from, to := strings.Index(script, "\nsearched=\n"), strings.Index(script, "\n# Cluster DNS stays with the platform")
	if from < 0 || to < from {
		t.Fatal("bootstrap.sh: no cluster DNS step")
	}
	// The machine's own search domains, as its provider or router sets them.
	resolv := filepath.Join(t.TempDir(), "resolv.conf")
	if err := os.WriteFile(resolv, []byte("nameserver 192.0.2.1\nsearch office.example abc.cloud.example .\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", "-euc", `kubectl() { cat; }
CELL_DOMAIN=cell.example domain_re='cell\.example' ptr=
`+strings.Replace(script[from:to], "//p' /etc/resolv.conf", "//p' "+resolv, 1)+`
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

// A name of the cell with a search domain behind it is answered inside: the
// machine's own search domain would send it outside, and without an answer
// from there many images take the name itself for unreachable (E-1058).
func TestSearchedNamesStayInside(t *testing.T) {
	block := regexp.MustCompile(`(?s)search\.override: \|\n(.*?)\n  \S`).FindStringSubmatch(clusterDNS(t))
	if block == nil {
		t.Fatal("no answer for searched names")
	}
	var inside []*regexp.Regexp
	for _, m := range regexp.MustCompile(`match (\S+)`).FindAllStringSubmatch(block[1], -1) {
		inside = append(inside, regexp.MustCompile(m[1]))
	}
	for name, want := range map[string]bool{
		"db-rw.app-shop.svc.cluster.local.office.example.": true,
		"auth.cell.example.office.example.":                true,
		"cell.example.abc.cloud.example.":                  true,
		"db-rw.app-shop.svc.cluster.local.":                false,
		"auth.cell.example.":                               false,
		"files.cell.example.s3.provider.example.":          false, // a bucket named after the company
		"my-cell.example.office.example.":                  false,
	} {
		if got := slices.ContainsFunc(inside, func(re *regexp.Regexp) bool { return re.MatchString(name) }); got != want {
			t.Errorf("%s: answered inside %v, want %v", name, got, want)
		}
	}
}
