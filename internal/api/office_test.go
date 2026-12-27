package api

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An address that stays closed whatever a manifest says is refused with
// the reason, before anyone approves it (E-419).
func TestOfficeRefused(t *testing.T) {
	machine := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.168.1.10"}}}}
	h := newHarness(t, installed("docs", "oidc"), machine)
	reach := func(address string) (int, string) {
		code, body := h.do("PATCH", "/v0/apps/docs", "admin", map[string]any{"patch": map[string]any{"needs": map[string]any{"outbound": []any{
			map[string]any{"address": address, "port": 445, "purpose": "Office file server"}}}}})
		return code, fmt.Sprint(body)
	}
	for address, want := range map[string]string{"169.254.169.254": "link-local", "192.168.1.10": "one of the cell's own machines", "10.43.0.10": "the cell's own network", "8.8.8.8": "leave the address out"} {
		if code, body := reach(address); code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", address, code, body)
		}
	}
	if code, body := reach("192.168.1.20"); code != 202 {
		t.Errorf("the office's file server: %d %s", code, body)
	}
}

// A device's name is looked up when someone asks: one that does not
// resolve, or resolves to what stays closed, is refused with the reason;
// an IPv4 cell refuses IPv6 and looks up IPv4 only (E-424, E-432).
func TestOfficeNames(t *testing.T) {
	machine := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.168.1.10"}}}}
	h := newHarness(t, installed("docs", "oidc"), machine)
	dns := map[string]string{"nas.office.lan.": "192.168.1.20", "meta.office.lan.": "169.254.169.254", "cell.office.lan.": "192.168.1.10"}
	h.server.Lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip4" {
			t.Errorf("looked up %s", network)
		}
		if a, ok := dns[host]; ok {
			return []netip.Addr{netip.MustParseAddr(a)}, nil
		}
		return nil, errors.New("no such host")
	}
	reach := func(address string) (int, string) {
		code, body := h.do("PATCH", "/v0/apps/docs", "admin", map[string]any{"patch": map[string]any{"needs": map[string]any{"outbound": []any{
			map[string]any{"address": address, "port": 445, "purpose": "Office file server"}}}}})
		return code, fmt.Sprint(body)
	}
	for address, want := range map[string]string{
		"meta.office.lan": "resolves to 169.254.169.254, and 169.254.169.254 is link-local", "cell.office.lan": "one of the cell's own machines",
		"gone.office.lan": "does not resolve in the cell's DNS", "nas.local": "come from the devices themselves", "fd00::20": "IPv4 only", "nas": "full name",
		"db.app-docs.svc.cluster.local": "inside the cell",
	} {
		if code, body := reach(address); code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", address, code, body)
		}
	}
	if code, body := reach("nas.office.lan"); code != 202 {
		t.Errorf("the NAS by its name: %d %s", code, body)
	}
	// A name public DNS leads to the device too is its zone owner's to
	// point elsewhere (E-538); one public DNS cannot be asked about waits.
	h.server.Public = func(_ context.Context, name string) ([]netip.Addr, error) {
		if name == "nas.office.lan" {
			return []netip.Addr{netip.MustParseAddr("192.168.1.20")}, nil
		}
		return nil, errors.New("i/o timeout")
	}
	h.server.Lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("192.168.1.20")}, nil
	}
	if code, body := reach("nas.office.lan"); code != 400 || !strings.Contains(body, "public name") || !strings.Contains(body, "outbound-public-name") {
		t.Errorf("a public name: %d %s", code, body)
	}
	if code, body := reach("printer.office.lan"); code != 502 || !strings.Contains(body, "outbound-name-unchecked") {
		t.Errorf("public DNS out of reach: %d %s", code, body)
	}
}

// A cell that runs IPv6 takes a device's IPv6 address and looks names up
// in both families (E-432).
func TestOfficeIPv6(t *testing.T) {
	// The node shows its fixed IPv6 node address, the machine's own comes
	// from its watchdog (E-435).
	machine := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1", Annotations: map[string]string{cellv1.Addresses6Annotation: "2001:db8:1::10"}},
		Spec:   corev1.NodeSpec{PodCIDRs: []string{"10.42.0.0/24", "fd42::/64"}},
		Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.168.1.10"}, {Type: corev1.NodeInternalIP, Address: "fd44::c0a8:10a"}}}}
	h := newHarness(t, installed("docs", "oidc"), machine)
	h.server.Lookup = func(_ context.Context, network, host string) ([]netip.Addr, error) {
		if network != "ip" {
			t.Errorf("looked up %s", network)
		}
		return map[string][]netip.Addr{"nas.office.lan.": {netip.MustParseAddr("fd00::20")}, "cell.office.lan.": {netip.MustParseAddr("2001:db8:1::10")}}[host], nil
	}
	reach := func(address string) (int, string) {
		code, body := h.do("PATCH", "/v0/apps/docs", "admin", map[string]any{"patch": map[string]any{"needs": map[string]any{"outbound": []any{
			map[string]any{"address": address, "port": 445, "purpose": "Office file server"}}}}})
		return code, fmt.Sprint(body)
	}
	for address, want := range map[string]string{"2001:db8:1::10": "one of the cell's own machines", "cell.office.lan": "one of the cell's own machines", "2001:db8::/32": "more than one company's site"} {
		if code, body := reach(address); code != 400 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", address, code, body)
		}
	}
	for _, address := range []string{"fd00::20", "nas.office.lan"} {
		if code, body := reach(address); code != 202 {
			t.Errorf("%s: %d %s", address, code, body)
		}
	}
}

// A name the app reaches already is not looked up again: while the
// office's DNS is down, other changes to the app still go through (E-424).
func TestOfficeNameDownKeepsChanges(t *testing.T) {
	app := installed("docs", "oidc")
	app.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "nas.office.lan", Port: 445, Purpose: "Office file server"}}
	h := newHarness(t, app)
	h.server.Lookup = func(context.Context, string, string) ([]netip.Addr, error) { return nil, errors.New("no such host") }
	if code, body := h.do("PATCH", "/v0/apps/docs", "admin", map[string]any{"patch": map[string]any{"title": "Docs"}}); code != 202 {
		t.Errorf("a title while the office DNS is down: %d %v", code, body)
	}
}
