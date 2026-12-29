package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app reaches the ports it declared on public addresses, besides 80
// and 443; port 0 opens all of them; a copy reaches none (E-381, E-386).
func TestOutboundPorts(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mail", UID: "u1"}, Spec: cellv1.AppSpec{Owner: "ada", Needs: cellv1.Needs{Outbound: []cellv1.Outbound{
		{Port: 993}, {Port: 3478, Protocol: corev1.ProtocolUDP},
	}}}}
	internet := func(a *cellv1.App) map[string]bool {
		var got map[string]bool
		for _, o := range network(a, cellv1.Network{}, nil) {
			if o.GetName() != appEgress {
				continue
			}
			got = map[string]bool{}
			for _, rule := range o.(*networkingv1.NetworkPolicy).Spec.Egress {
				if len(rule.To) == 1 && rule.To[0].IPBlock != nil {
					for _, p := range rule.Ports {
						proto := corev1.ProtocolTCP
						if p.Protocol != nil {
							proto = *p.Protocol
						}
						got[string(proto)+"/"+p.Port.String()] = true
					}
				}
			}
		}
		return got
	}
	// An own app reaches only these until its owner opens the internet (E-491).
	if got := internet(app); len(got) != 2 || !got["TCP/993"] || !got["UDP/3478"] {
		t.Errorf("an own app reaches: %v", got)
	}
	app.Spec.Needs.Internet = ptr(true)
	got := internet(app)
	for _, want := range []string{"TCP/443", "TCP/80", "TCP/993", "UDP/3478"} {
		if !got[want] {
			t.Errorf("no %s to the internet: %v", want, got)
		}
	}
	if len(got) != 4 {
		t.Errorf("more than declared: %v", got)
	}
	company := app.DeepCopy()
	company.Spec.Owner, company.Spec.Needs.Internet = "", nil
	if got := internet(company); len(got) != 4 || !got["TCP/993"] {
		t.Errorf("a company app reaches: %v", got)
	}
	monitor := company.DeepCopy()
	monitor.Spec.Needs.Outbound = []cellv1.Outbound{{Port: 0}}
	open := false
	for _, o := range network(monitor, cellv1.Network{}, nil) {
		if o.GetName() == appEgress {
			for _, rule := range o.(*networkingv1.NetworkPolicy).Spec.Egress {
				open = open || len(rule.Ports) == 0 && len(rule.To) == 1 && rule.To[0].IPBlock != nil
			}
		}
	}
	if !open || internet(monitor)["TCP/0"] {
		t.Errorf("port 0 does not open every port: %v", internet(monitor))
	}
	copied := company.DeepCopy()
	copied.Spec.CopyOf = &cellv1.CopyOf{App: "x", Backup: "b"}
	if got := internet(copied); len(got) != 0 {
		t.Errorf("a copy reaches the internet: %v", got)
	}

	// The owner decides new ports of their own app, but port 25.
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	change := func(patch string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "mail", Action: actionUpdate, Patch: &apiextensionsv1.JSON{Raw: []byte(patch)},
			Requester: cellv1.Requester{Kind: "Human", Name: "ada"},
			Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyPersonal, At: ptr(metav1.NewTime(now))}}}
	}
	for _, patch := range []string{`{"needs":{"outbound":[{"port":25}]}}`, `{"needs":{"outbound":[{"port":0}]}}`} {
		if why := byPolicy(change(patch), false, app, now); why == "" {
			t.Errorf("the owner opened %s", patch)
		}
	}
	for _, patch := range []string{`{"title":"Mail"}`, `{"needs":{"outbound":[{"port":587},{"port":3478,"protocol":"UDP"}]}}`, `{"needs":{"outbound":null}}`, `{"needs":{"volumes":[{"name":"data","size":"5Gi"}]}}`} {
		if why := byPolicy(change(patch), false, app, now); why != "" {
			t.Errorf("%s: %s", patch, why)
		}
	}
}

// A key in another case is no way around the admin: the check reads the
// spec as the change controller writes it (E-381).
func TestOpensOutboundCase(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Owner: "ada", Needs: cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 993}}}}}
	base, _ := json.Marshal(app.Spec)
	for _, patch := range []string{
		`{"needs":{"outbound":[{"port":25}],"OUTBOUND":[]}}`, `{"needs":{"OUTBOUND":[{"port":25}]}}`, `{"Needs":{"Outbound":[{"port":25}]}}`,
		`{"needs":{"outbound":[{"port":993,"protocol":"TCP"}]}}`, `{"needs":{"outbound":[{"port":25,"protocol":"UDP"}]}}`, `{"needs":{"outbound":[]}}`,
	} {
		spec, err := patched(base, []byte(patch))
		if err != nil {
			t.Fatal(err)
		}
		opens := slices.ContainsFunc(spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Port == 25 && o.Protocol != corev1.ProtocolUDP })
		cr := cellv1.ChangeRequestSpec{Action: actionUpdate, Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}}
		if got := cr.ForAdmin(app) != ""; got != opens {
			t.Errorf("%s: check %v, the change writes %v", patch, got, spec.Needs.Outbound)
		}
	}
	if cr := (cellv1.ChangeRequestSpec{Action: actionUpdate, Patch: &apiextensionsv1.JSON{Raw: []byte("not json")}}); cr.ForAdmin(app) == "" {
		t.Error("an unreadable patch")
	}
	install := cellv1.ChangeRequestSpec{Action: "install", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"needs":{"outbound":[],"OUTBOUND":[{"port":25}]}}`)}}
	if install.ForAdmin(nil) == "" {
		t.Error("an install with port 25")
	}
}

// A device in the company's network is a rule of its own, never the
// internet; a range opens without the cell's machines and network; what
// stays closed is refused in words; the owner of a personal app waits
// for an admin for every new or moved address (E-419).
func TestOfficeReach(t *testing.T) {
	machine := netip.MustParseAddr("192.168.1.10")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "docs", UID: "u1"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Outbound: []cellv1.Outbound{
		{Address: "192.168.1.20", Port: 445, Purpose: "Office file server"},
		{Address: "192.168.1.0/24", Purpose: "Office network"},
		{Address: "10.0.0.0/8", Port: 636, Purpose: "Office directory"},
		{Address: "169.254.169.254", Port: 80, Purpose: "Metadata"},
	}}}}
	rules := func(a *cellv1.App) map[string]networkingv1.NetworkPolicyEgressRule {
		got := map[string]networkingv1.NetworkPolicyEgressRule{}
		for _, o := range network(a, cellv1.Network{Machines: []netip.Addr{machine}}, nil) {
			if o.GetName() != appEgress {
				continue
			}
			for _, r := range o.(*networkingv1.NetworkPolicy).Spec.Egress {
				if len(r.To) == 1 && r.To[0].IPBlock != nil {
					key := r.To[0].IPBlock.CIDR
					if _, seen := got[key]; seen {
						key += " again"
					}
					got[key] = r
				}
			}
		}
		return got
	}
	got := rules(app)
	if r := got["192.168.1.20/32"]; len(r.Ports) != 1 || r.Ports[0].Port.IntVal != 445 || *r.Ports[0].Protocol != corev1.ProtocolTCP || len(r.To[0].IPBlock.Except) != 0 {
		t.Errorf("the file server: %+v", r)
	}
	if r := got["192.168.1.0/24"]; len(r.Ports) != 0 || !slices.Equal(r.To[0].IPBlock.Except, []string{"192.168.1.10/32"}) {
		t.Errorf("the office network without the machine: %+v", r)
	}
	if r := got["10.0.0.0/8"]; !slices.Equal(r.To[0].IPBlock.Except, []string{"10.42.0.0/16", "10.43.0.0/16"}) {
		t.Errorf("the office range without the cell's network: %+v", r)
	}
	if _, ok := got["169.254.169.254/32"]; ok {
		t.Error("the metadata address opened")
	}
	if r := got["0.0.0.0/0"]; len(r.Ports) != 2 {
		t.Errorf("the internet got the office's ports: %+v", r.Ports)
	}
	if _, ok := got["0.0.0.0/0 again"]; ok {
		t.Error("port 0 to the office opened every port to the internet")
	}
	copied := app.DeepCopy()
	copied.Spec.CopyOf = &cellv1.CopyOf{App: "docs", Backup: "b"}
	if got := rules(copied); len(got) != 0 {
		t.Errorf("a copy reaches the office: %v", got)
	}

	for address, closed := range map[string]bool{
		"192.168.1.20": false, "172.16.5.0/24": false, "10.0.0.0/8": false, "192.168.1.0/24": false,
		"169.254.169.254": true, "127.0.0.1": true, "8.8.8.8": true, "100.64.0.1": true, "0.0.0.0/0": true,
		"10.42.0.7": true, "10.43.0.0/16": true, "192.168.1.10": true, "192.168.1.5/24": true,
		"fd00::1": true, "nas": true, "192.168.1.300": true, "nas.office.lan": false,
	} {
		if _, why := (cellv1.Outbound{Address: address}).Office(cellv1.Network{Machines: []netip.Addr{machine}}); (why != "") != closed {
			t.Errorf("%s: closed %v, got %q", address, closed, why)
		}
	}

	// The owner renames what their app reaches, an admin decides where.
	personal := app.DeepCopy()
	personal.Spec.Owner = "ada"
	personal.Spec.Needs.Outbound = personal.Spec.Needs.Outbound[:1]
	for patch, admin := range map[string]bool{
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":445,"protocol":"TCP","purpose":"The NAS"}]}}`: false,
		`{"needs":{"outbound":[]}}`: false,
		`{"needs":{"outbound":[{"address":"192.168.1.21","port":445,"purpose":"Office file server"}]}}`:                                       true,
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":0,"purpose":"Office file server"}]}}`:                                         true,
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":445,"purpose":"Office file server"},{"address":"192.168.1.30","port":631}]}}`: true,
		`{"needs":{"outbound":[{"address":"192.168.1.20","port":25,"purpose":"Office mail relay"}]}}`:                                         true,
	} {
		cr := cellv1.ChangeRequestSpec{Action: actionUpdate, Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}}
		if got := cr.ForAdmin(personal) != ""; got != admin {
			t.Errorf("%s: for an admin %v, want %v (%s)", patch, got, admin, cr.ForAdmin(personal))
		}
	}
}

// The cluster takes the policy a range renders: each except lies strictly
// inside its range (E-419).
func TestOfficePolicyValid(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "docs", UID: "u1"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Outbound: []cellv1.Outbound{
		{Address: "192.168.1.0/24", Purpose: "Office network"}, {Address: "10.0.0.0/8", Port: 636, Purpose: "Office directory"}, {Address: "192.168.1.20", Port: 445, Purpose: "NAS"},
		{Address: "2001:db8:1::/48", Port: 445, Purpose: "Office site over IPv6"}, {Address: "fd00::20", Port: 445, Purpose: "NAS over IPv6"},
	}}}}
	// A machine in an IPv6 range is carved out of it with its /64 (E-432);
	// the internet over IPv6 leaves out the machines' site and the tunnels
	// (E-435).
	cellNet := cellv1.Network{Machines: []netip.Addr{netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("192.168.1.10"), netip.MustParseAddr("2001:db8:1::10"), netip.MustParseAddr("2001:db8:1::11")}, Dual: true, IPv6: true}
	for _, o := range network(app, cellNet, nil) {
		if o.GetName() != appEgress {
			continue
		}
		np := o.(*networkingv1.NetworkPolicy)
		if !slices.ContainsFunc(np.Spec.Egress, func(r networkingv1.NetworkPolicyEgressRule) bool {
			return len(r.To) == 1 && r.To[0].IPBlock != nil && r.To[0].IPBlock.CIDR == "2001:db8:1::/48" && slices.Equal(r.To[0].IPBlock.Except, []string{"2001:db8:1::/64"})
		}) {
			t.Errorf("the IPv6 range: %+v", np.Spec.Egress)
		}
		if !slices.ContainsFunc(np.Spec.Egress, func(r networkingv1.NetworkPolicyEgressRule) bool {
			return slices.ContainsFunc(r.To, func(p networkingv1.NetworkPolicyPeer) bool {
				return p.IPBlock != nil && p.IPBlock.CIDR == "2000::/3" && slices.Equal(p.IPBlock.Except, []string{"2001::/32", "2001:db8:1::/48", "2002::/16"})
			})
		}) {
			t.Errorf("the internet over IPv6: %+v", np.Spec.Egress)
		}
		np.Namespace, np.OwnerReferences = "default", nil
		if err := k8s.Create(context.Background(), np, client.DryRunAll); err != nil {
			t.Fatal(err)
		}
		// The cluster does check them: an except as wide as its range fails.
		bad := np.DeepCopy()
		bad.Spec.Egress = []networkingv1.NetworkPolicyEgressRule{{To: []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{CIDR: "192.168.1.20/32", Except: []string{"192.168.1.20/32"}}}}}}
		if err := k8s.Create(context.Background(), bad, client.DryRunAll); err == nil {
			t.Error("an except as wide as its range passed")
		}
	}
}

// A device's name opens the addresses it resolves to, each checked as an
// address of its own; a failed lookup keeps the ones it had, a closed one
// opens none; a copy looks nothing up (E-424).
func TestOfficeNames(t *testing.T) {
	machine := netip.MustParseAddr("192.168.1.10")
	dns := map[string][]string{"nas.office.lan.": {"192.168.1.21", "192.168.1.20"}, "meta.office.lan.": {"169.254.169.254"}}
	public := map[string]string{}
	r := &AppReconciler{Lookup: func(_ context.Context, _, host string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range dns[host] {
			out = append(out, netip.MustParseAddr(a))
		}
		if len(out) == 0 {
			return nil, errors.New("no such host")
		}
		return out, nil
	}, Public: func(_ context.Context, name string) ([]netip.Addr, error) {
		if a, ok := public[name]; ok {
			return []netip.Addr{netip.MustParseAddr(a)}, nil
		}
		return nil, nil
	}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "docs", UID: "u1"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Outbound: []cellv1.Outbound{
		{Address: "nas.office.lan", Port: 445, Purpose: "NAS"}, {Address: "nas.office.lan", Port: 139, Purpose: "NAS"},
		{Address: "meta.office.lan", Port: 80, Purpose: "Metadata"}, {Address: "gone.office.lan", Port: 631, Purpose: "Printer"},
	}}}}
	app.Status.OfficeNames = r.officeNames(context.Background(), app, cellv1.Network{Machines: []netip.Addr{machine}})
	got := map[string]cellv1.OfficeName{}
	for _, n := range app.Status.OfficeNames {
		got[n.Name] = n
	}
	if n := got["nas.office.lan"]; !slices.Equal(n.Addresses, []string{"192.168.1.20", "192.168.1.21"}) || n.Message != "" || len(got) != 3 {
		t.Errorf("names: %+v", app.Status.OfficeNames)
	}
	if n := got["meta.office.lan"]; len(n.Addresses) != 0 || !strings.Contains(n.Message, "link-local") {
		t.Errorf("a name of a closed address: %+v", n)
	}
	if n := got["gone.office.lan"]; len(n.Addresses) != 0 || !strings.Contains(n.Message, "does not resolve") {
		t.Errorf("a name that does not resolve: %+v", n)
	}
	var peers []string
	for _, o := range network(app, cellv1.Network{Machines: []netip.Addr{machine}}, nil) {
		if o.GetName() != appEgress {
			continue
		}
		for _, rule := range o.(*networkingv1.NetworkPolicy).Spec.Egress {
			for _, to := range rule.To {
				if to.IPBlock != nil && to.IPBlock.CIDR != "0.0.0.0/0" {
					peers = append(peers, fmt.Sprint(to.IPBlock.CIDR, rule.Ports[0].Port.IntVal))
				}
			}
		}
	}
	if want := []string{"192.168.1.20/32445", "192.168.1.21/32445", "192.168.1.20/32139", "192.168.1.21/32139"}; !slices.Equal(peers, want) {
		t.Errorf("rules %v, want %v", peers, want)
	}
	// The DNS fails a while: the app reaches the NAS where it was last.
	delete(dns, "nas.office.lan.")
	app.Status.OfficeNames = r.officeNames(context.Background(), app, cellv1.Network{Machines: []netip.Addr{machine}})
	if n := app.Status.OfficeNames[0]; !slices.Equal(n.Addresses, []string{"192.168.1.20", "192.168.1.21"}) || !strings.Contains(n.Message, "cannot be found right now") {
		t.Errorf("a failed lookup: %+v", n)
	}
	// After a power cut the NAS has another address: followed, as public
	// DNS does not know its name.
	dns["nas.office.lan."] = []string{"192.168.1.35"}
	app.Status.OfficeNames = r.officeNames(context.Background(), app, cellv1.Network{Machines: []netip.Addr{machine}})
	if n := app.Status.OfficeNames[0]; !slices.Equal(n.Addresses, []string{"192.168.1.35"}) || n.Message != "" {
		t.Errorf("a NAS that moved: %+v", n)
	}
	// Public DNS leads the name to another office device: it holds where
	// it was (E-538).
	dns["nas.office.lan."] = []string{"192.168.1.1"}
	public["nas.office.lan"] = "192.168.1.1"
	app.Status.OfficeNames = r.officeNames(context.Background(), app, cellv1.Network{Machines: []netip.Addr{machine}})
	if n := app.Status.OfficeNames[0]; !slices.Equal(n.Addresses, []string{"192.168.1.35"}) || !strings.Contains(n.Message, "public name") {
		t.Errorf("a name made public: %+v", n)
	}
	copied := app.DeepCopy()
	copied.Spec.CopyOf = &cellv1.CopyOf{App: "docs", Backup: "b"}
	if n := r.officeNames(context.Background(), copied, cellv1.Network{}); n != nil {
		t.Errorf("a copy looked up %+v", n)
	}
}

// The cluster DNS answers only the hosts the cell serves with the ingress
// (E-538): not the mail server's name, wildcards, or names of other domains.
func TestServedHostsFile(t *testing.T) {
	got := ServedHostsFile("10.43.0.10", "example.com", []string{"console.example.com", "wiki.example.com.", "Wiki.example.com",
		"mail.example.com", "*.example.com", "shop.example.org", "example.com", "notexample.com"})
	want := "# The hosts the cell serves, at its ingress (E-538); the operator writes this.\n"
	for _, h := range []string{"api.", "assistant.", "auth.", "console.", "", "mcp.", "mesh.", "models.", "start.", "wiki."} {
		want += "10.43.0.10 " + h + "example.com\n"
	}
	if got != want {
		t.Errorf("got\n%s", got)
	}
}
