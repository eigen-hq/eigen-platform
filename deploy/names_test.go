package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/yaml"
)

// certDoc is what the tests read of a manifest's document.
type certDoc struct {
	Kind     string
	Metadata struct {
		Name        string
		Annotations map[string]string
	}
	Spec struct {
		DNSNames []string `json:"dnsNames"`
		// An Ingress's entries, or an IngressRouteTCP's one.
		TLS             any `json:"tls"`
		Rules           []networkingv1.IngressRule
		NameConstraints struct {
			Permitted struct {
				DNSDomains []string `json:"dnsDomains"`
			}
		} `json:"nameConstraints"`
	}
}

// block is a variable alone on its line, which bootstrap.sh fills with a
// mapping or the items of a list.
var block = regexp.MustCompile(`(?m)^\s*\$\{([A-Z][A-Z0-9_]*)\}\s*$`)

// renderBase renders deploy/base/<f> as bootstrap.sh's render does, with
// env for the variables it names and "x" for every other, or nothing for
// another alone on its line.
func renderBase(t *testing.T, f string, env map[string]string) []certDoc {
	t.Helper()
	raw := block.ReplaceAllStringFunc(read(t, f), func(l string) string {
		if _, ok := env[block.FindStringSubmatch(l)[1]]; ok {
			return l
		}
		return ""
	})
	rendered := os.Expand(raw, func(k string) string {
		k, word, dflt := strings.Cut(k, ":-")
		v, ok := env[k]
		if !ok {
			v = "x"
		}
		if v == "" && dflt {
			return word
		}
		return v
	})
	var out []certDoc
	for d := range strings.SplitSeq(rendered, "\n---\n") {
		var o certDoc
		if err := yaml.Unmarshal([]byte(d), &o); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out = append(out, o)
	}
	return out
}

// secretsOf are the Secrets a document's TLS names.
func secretsOf(o certDoc) []string {
	var out []string
	switch tls := o.Spec.TLS.(type) {
	case []any:
		for _, e := range tls {
			m, _ := e.(map[string]any)
			s, _ := m["secretName"].(string)
			out = append(out, s)
		}
	case map[string]any:
		s, _ := tls["secretName"].(string)
		out = append(out, s)
	}
	return out
}

// On a cell with a name from the naming service the platform's services
// serve the wildcard, so the cell asks Let's Encrypt for one certificate
// (E-604). Rendered as bootstrap.sh renders it there, no Ingress of base/
// asks cert-manager for a certificate, every TLS names the wildcard's
// Secret, and the wildcard is the only Certificate: its challenge is the
// cell domain's own ACME-DNS account, the one bootstrap.sh registers.
// tls-service.yaml (own_cert) is applied only where the wildcard does not
// serve, names.yaml only in the cell that serves the naming service, which
// cannot get its certificate through itself. Elsewhere every service asks
// for its own: each Ingress names the issuer and a Secret of its own.
func TestOneCertificateOnNamedCells(t *testing.T) {
	line := regexp.MustCompile(`(?m)^\s*accounts=\$\(names_accounts_manifest ([a-z0-9 "-]+)\)`).FindStringSubmatch(read(t, "bootstrap.sh"))
	if line == nil || strings.TrimSpace(line[1]) != `""` {
		t.Fatalf("bootstrap.sh: names_accounts_manifest should register the cell domain's own account alone, got %q", line)
	}
	const domain = "cell.example"
	files, err := filepath.Glob("base/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]string{"CELL_DOMAIN": domain, "CELL_SERVICE_TLS": "cell-wildcard", "CELL_SERVICE_ISSUER": ""}
	own := map[string]string{"CELL_DOMAIN": domain, "CELL_SERVICE_TLS": "", "CELL_SERVICE_ISSUER": "cert-manager.io/cluster-issuer: cell"}
	ingresses, wildcards := 0, 0
	for _, f := range files {
		// The CA of a self-signed cell is not a cell with a name either.
		skip := f == filepath.Join("base", "names.yaml") || f == filepath.Join("base", "tls-service.yaml") || f == filepath.Join("base", "issuer-selfsigned.yaml")
		if !skip {
			for _, o := range renderBase(t, f, named) {
				switch o.Kind {
				case "Certificate":
					if o.Metadata.Name != "cell-wildcard" || !slices.Equal(o.Spec.DNSNames, []string{"*." + domain}) {
						t.Errorf("%s: Certificate %s %v on a cell with the wildcard", f, o.Metadata.Name, o.Spec.DNSNames)
					}
					wildcards++
				case "Ingress", "IngressRouteTCP":
					if _, ok := o.Metadata.Annotations["cert-manager.io/cluster-issuer"]; ok {
						t.Errorf("%s: %s %s asks cert-manager for a certificate of its own", f, o.Kind, o.Metadata.Name)
					}
					for _, s := range secretsOf(o) {
						if s != "cell-wildcard" {
							t.Errorf("%s: %s %s serves Secret %q, not the wildcard", f, o.Kind, o.Metadata.Name, s)
						}
					}
				}
			}
			if regexp.MustCompile(`secretName: [a-z]+-tls\b`).MatchString(os.Expand(read(t, f), func(k string) string {
				if k, _, _ := strings.Cut(k, ":-"); k == "CELL_SERVICE_TLS" {
					return "cell-wildcard"
				}
				return "x"
			})) {
				t.Errorf("%s: names a service's own Secret on a cell with the wildcard", f)
			}
		}
		for _, o := range renderBase(t, f, own) {
			if o.Kind != "Ingress" || o.Spec.TLS == nil {
				continue
			}
			ingresses++
			if o.Metadata.Annotations["cert-manager.io/cluster-issuer"] != "cell" {
				t.Errorf("%s: Ingress %s asks for no certificate on a cell without the wildcard", f, o.Metadata.Name)
			}
			for _, s := range secretsOf(o) {
				if s == "cell-wildcard" || !strings.HasSuffix(s, "-tls") {
					t.Errorf("%s: Ingress %s serves %q on a cell without the wildcard", f, o.Metadata.Name, s)
				}
			}
		}
	}
	if wildcards != 1 || ingresses == 0 {
		t.Fatalf("found %d wildcard certificates and %d Ingresses with TLS in base/", wildcards, ingresses)
	}
}

// The CA of a cell that signs its own certificates signs for the cell's domain
// and for the one of people's own apps, where there is one (E-1446). Never for
// an empty name: that is every name.
func TestOwnCASignsForTheCellsDomains(t *testing.T) {
	line := regexp.MustCompile(`(?m)^export CELL_DOMAINS=.*$`).FindString(read(t, "bootstrap.sh"))
	for second, want := range map[string][]string{"": {"cell.example"}, "example-apps.com": {"cell.example", "example-apps.com"}} {
		cmd := exec.Command("bash", "-euc", line+`; printf %s "$CELL_DOMAINS"`)
		cmd.Env = append(os.Environ(), "CELL_DOMAIN=cell.example", "CELL_APPS_DOMAIN="+second)
		domains, err := cmd.Output()
		if err != nil {
			t.Fatalf("bootstrap.sh: %q: %v", line, err)
		}
		var got []string
		for _, o := range renderBase(t, filepath.Join("base", "issuer-selfsigned.yaml"), map[string]string{"CELL_DOMAIN": "cell.example", "CELL_DOMAINS": string(domains)}) {
			got = append(got, o.Spec.NameConstraints.Permitted.DNSDomains...)
		}
		if !slices.Equal(got, want) {
			t.Errorf("second domain %q: the CA signs for %q, want %q", second, got, want)
		}
	}
}
