package deploy

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// On a cell with an address from the naming service, a platform host gets
// its certificate only with an ACME-DNS account, which bootstrap.sh
// registers: every host of an Ingress or Certificate in base/ needs one.
// names.yaml runs only in the cell that serves the naming service, which
// cannot get its own certificate through itself.
func TestNamesAccountsCoverPlatformHosts(t *testing.T) {
	line := regexp.MustCompile(`(?m)^\s*accounts=\$\(names_accounts_manifest ([a-z0-9 "-]+)\)`).FindStringSubmatch(read(t, "bootstrap.sh"))
	if line == nil {
		t.Fatal("bootstrap.sh: no names_accounts_manifest line")
	}
	accounts := strings.Fields(line[1])
	const domain = "cell.example"
	host := regexp.MustCompile(`^([a-z0-9-]+)\.` + regexp.QuoteMeta(domain) + `$`)
	files, err := filepath.Glob("base/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, f := range files {
		if f == filepath.Join("base", "names.yaml") {
			continue
		}
		rendered := os.Expand(read(t, f), func(k string) string {
			if k == "CELL_DOMAIN" {
				return domain
			}
			return "x"
		})
		for d := range strings.SplitSeq(rendered, "\n---\n") {
			var o struct {
				Kind string
				Spec struct {
					DNSNames []string `json:"dnsNames"`
					TLS      []struct{ Hosts []string }
				}
			}
			if err := yaml.Unmarshal([]byte(d), &o); err != nil {
				continue
			}
			var hosts []string
			switch o.Kind {
			case "Certificate":
				hosts = o.Spec.DNSNames
			case "Ingress":
				for _, tls := range o.Spec.TLS {
					hosts = append(hosts, tls.Hosts...)
				}
			}
			for _, h := range hosts {
				m := host.FindStringSubmatch(h)
				if h == "*."+domain {
					// The wildcard's challenge is the cell domain's own (E-422).
					m = []string{h, `""`}
				}
				if m == nil {
					continue
				}
				found++
				if !slices.Contains(accounts, m[1]) {
					t.Errorf("%s: %s needs an ACME-DNS account in bootstrap.sh's names_accounts_manifest line", f, h)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("no platform hosts found in base/")
	}
}
