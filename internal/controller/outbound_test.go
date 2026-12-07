package controller

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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
		for _, o := range network(a) {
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
	company.Spec.Owner = ""
	if got := internet(company); len(got) != 4 || !got["TCP/993"] {
		t.Errorf("a company app reaches: %v", got)
	}
	monitor := company.DeepCopy()
	monitor.Spec.Needs.Outbound = []cellv1.Outbound{{Port: 0}}
	open := false
	for _, o := range network(monitor) {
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
