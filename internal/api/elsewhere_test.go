package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

type namedDNS struct {
	fakeDNS
	ns map[string]string
}

func (n namedDNS) LookupNS(_ context.Context, name string) ([]*net.NS, error) {
	if h, ok := n.ns[name]; ok {
		return []*net.NS{{Host: h}}, nil
	}
	return nil, errors.New("no such host")
}

// A step at another company's site comes with the cell's own values and what
// the internet sees now, and says by itself when it is done (E-1880).
func TestStepElsewhere(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "cell.example.com", "tls": "acme", "address": "203.0.113.5"}})
	ns := map[string]string{"example.com": "ns1.keeper.net.", "example.org": "ns1.keeper.net.", "2.0.192.in-addr.arpa": "ns.host.net."}
	h.server.DNS = namedDNS{fakeDNS{}, ns}
	get := func(path string) (int, map[string]any) {
		t.Helper()
		code, body := h.do("GET", "/v0/steps-elsewhere/"+path, "admin", nil)
		m, _ := body.(map[string]any)
		return code, m
	}
	if code, body := get("address"); code != 200 || field(body, "state") != "missing" || field(body, "keeper") != "keeper.net" ||
		field(body, "asks", "question") != "Where is console.cell.example.com?" || field(body, "asks", "should") != "203.0.113.5" {
		t.Errorf("address: %d %v", code, body)
	}
	if code, _ := get("nothing"); code != http.StatusNotFound {
		t.Errorf("no such step: %d", code)
	}
	if code, _ := get("reverse-dns"); code != http.StatusConflict {
		t.Errorf("without a mail server of its own: %d", code)
	}
	if err := h.kube.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}); err != nil {
		t.Fatal(err)
	}
	h.server.DNS = namedDNS{fakeDNS{"ptr:192.0.2.1": {"static.1.host.net."}, "example.org": {"v=spf1 include:_spf.other.net -all"}}, ns}
	if code, body := get("reverse-dns"); code != 200 || field(body, "state") != "wrong" || field(body, "keeper") != "host.net" ||
		field(body, "asks", "should") != "mail.example.org" || field(body, "asks", "now").([]any)[0] != "static.1.host.net" {
		t.Errorf("reverse DNS: %d %v", code, body)
	}
	code, body := get("mail-records")
	if code != 200 || field(body, "state") != "wrong" {
		t.Errorf("mail records: %d %v", code, body)
	}
	var spf, mx string
	for _, e := range field(body, "entries").([]any) {
		var all []string
		for _, f := range field(e, "fields").([]any) {
			all = append(all, field(f, "value").(string))
		}
		switch line := strings.Join(all, "|"); all[0] {
		case "MX":
			mx = line
		case "TXT":
			if all[1] == "@" {
				spf = line
			}
		}
	}
	// A second SPF record breaks both, so the new sender joins the one there.
	if !strings.Contains(spf, "include:_spf.other.net") || !strings.Contains(spf, "ip4:192.0.2.1") || mx != "MX|@|mail.example.org|10" {
		t.Errorf("SPF %q, MX %q", spf, mx)
	}
	// The file to import holds only what adds: no second SPF record, and not the MX, which moves the mail.
	if file, _ := field(body, "file").(string); strings.Count(file, "\n") != 3 || !strings.Contains(file, "mail._domainkey.example.org.\t300\tIN\tTXT\t\"v=DKIM1; k=rsa; p=KEY\"\n") || strings.Contains(file, "spf1") || strings.Contains(file, "MX") {
		t.Errorf("file %q", file)
	}
	h.server.DNS = namedDNS{fakeDNS{"ptr:192.0.2.1": {"mail.example.org."}}, ns}
	if code, body := get("reverse-dns"); code != 200 || field(body, "state") != "done" || field(body, "asks", "now") != nil {
		t.Errorf("reverse DNS once it is set: %d %v", code, body)
	}
	if code, body := get("ports"); code != 200 || len(field(body, "entries").([]any)) < 4 {
		t.Errorf("ports: %d %v", code, body)
	}
	// Only a mail server that could answer and does not says that the port is closed.
	h.server.CheckDelivery = func(_ context.Context, d []string) error {
		return map[string]error{"nobody.example": errNoMailServer, "closed.example": errors.New("no answer")}[d[0]]
	}
	for _, c := range [][2]string{{"nobody", "unknown"}, {"closed", "missing"}, {"open", "done"}} {
		h.do("POST", "/v0/users", "admin", map[string]any{"username": c[0], "name": c[0], "email": "a@" + c[0] + ".example"})
		if code, body := get("mail-port"); code != 200 || field(body, "state") != c[1] {
			t.Errorf("port 25 once %s.example is there: %d %v, want %s", c[0], code, body, c[1])
		}
	}
	// In a move the same steps are about the new server.
	for path, want := range map[string]string{"address": "203.0.113.20", "mail-port": "203.0.113.20", "reverse-dns": "203.0.113.20"} {
		code, body := get(path + "?server=203.0.113.20")
		if all := fmt.Sprint(field(body, "entries")); code != 200 || field(body, "state") == "done" || !strings.Contains(all, want) || strings.Contains(all, "192.0.2.1") || strings.Contains(all, "203.0.113.5") {
			t.Errorf("%s of the new server: %d %v", path, code, body)
		}
	}
	if code, _ := get("address?server=10.0.0.1"); code != http.StatusBadRequest {
		t.Errorf("a private address: %d", code)
	}
	if code, body := get("backup-storage"); code != 200 || len(field(body, "bring").([]any)) != 3 {
		t.Errorf("storage: %d %v", code, body)
	}
}
