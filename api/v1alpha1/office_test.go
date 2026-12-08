package v1alpha1

import (
	"net/netip"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
)

// Once the cell's machines report their IPv6 addresses (E-432, E-435) an
// office device's IPv6 address or a site's range opens; what stays closed
// in IPv4 stays closed in IPv6; before that, and on a cell installed with
// IPv4 only, IPv6 is refused with the reason.
func TestOfficeIPv6(t *testing.T) {
	node := func(addresses6 *string) corev1.Node {
		n := corev1.Node{
			Spec:   corev1.NodeSpec{PodCIDRs: []string{"10.42.0.0/24", "fd42::/64"}},
			Status: corev1.NodeStatus{Addresses: []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: "192.168.1.10"}, {Type: corev1.NodeInternalIP, Address: "fd44::c0a8:10a"}}},
		}
		if addresses6 != nil {
			n.Annotations = map[string]string{Addresses6Annotation: *addresses6}
		}
		return n
	}
	ptr := func(s string) *string { return &s }
	dual := NetworkOf([]corev1.Node{node(ptr("2001:db8:1::10 fd00:9::10 fe80::1 fd44::1 bogus 2001:db8:1::10"))})
	if !dual.IPv6 || !dual.Dual || len(dual.Machines) != 3 || dual.Machines[1] != netip.MustParseAddr("2001:db8:1::10") {
		t.Fatalf("network %+v", dual)
	}
	for address, closed := range map[string]bool{
		"fd00::20": false, "2001:db8:1::20": false, "2001:db8:2::/64": false, "2001:db8:1::/48": false, "192.168.1.20": false,
		"2001:db8:1::/64": true, "2001:db8:1::/120": true, "fd20:ce::254": true, "2002:a00:1::1": true, "2001:0:4136:e378::1": true,
		"2001:db8::/32": true, "2001:db8:1::10": true, "fe80::1": true, "::1": true, "ff02::1": true, "::": true,
		"fd42::5": true, "fd43::/112": true, "fd44::c0a8:10a": true, "::ffff:10.43.0.10": true, "fd00:ec2::254": true, "64:ff9b::a00:1": true, "2001:db8:1::1/64": true,
		"fd00:9::/64": true,
	} {
		if _, why := (Outbound{Address: address}).Office(dual); (why != "") != closed {
			t.Errorf("%s: closed %v, got %q", address, closed, why)
		}
	}
	if got := dual.Closed6(); strings.Join(got, " ") != "2001::/32 2001:db8:1::/48 2002::/16" {
		t.Errorf("closed to the internet over IPv6: %v", got)
	}
	// A machine without IPv6, or one that has not reported yet, keeps
	// IPv6 closed: its site is unknown.
	for name, n := range map[string]Network{
		"none":       NetworkOf([]corev1.Node{node(ptr("none"))}),
		"unreported": NetworkOf([]corev1.Node{node(ptr("2001:db8:1::10")), node(nil)}),
	} {
		if n.IPv6 || !n.Dual {
			t.Errorf("%s: %+v", name, n)
		}
		if _, why := (Outbound{Address: "fd00::20"}).Office(n); !strings.Contains(why, "have none yet") {
			t.Errorf("%s: %q", name, why)
		}
	}
	single := NetworkOf([]corev1.Node{{Spec: corev1.NodeSpec{PodCIDRs: []string{"10.42.0.0/24"}}}})
	if _, why := (Outbound{Address: "fd00::20"}).Office(single); !strings.Contains(why, "IPv4 only") {
		t.Errorf("an IPv4 cell: %q", why)
	}
	if why := (Outbound{Address: "nas.office.lan"}).Checked([]netip.Addr{netip.MustParseAddr("fd00::20")}, single); !strings.Contains(why, "IPv4 only") {
		t.Errorf("a name to IPv6 on an IPv4 cell: %q", why)
	}
}
