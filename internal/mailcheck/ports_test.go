package mailcheck

import (
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/names"
)

// Each port in words (E-538): blocked before the cell when nothing
// answered, a forward missing on the router when the address refused it,
// the mail server down when it does not run, and nothing told when the
// check reached another address than the one in question.
func TestExplain(t *testing.T) {
	a := names.PortsAnswer{Address: "203.0.113.5", Ports: []names.PortState{
		{Port: 25, State: names.PortSilent}, {Port: 80, State: names.PortOpen}, {Port: 443, State: names.PortClosed},
		{Port: 465, State: names.PortOpen}, {Port: 993, State: names.PortUnknown}}}
	now := time.Now()
	got := map[int]Port{}
	for _, p := range Explain(a, "names.example.net", "203.0.113.5", "203.0.113.5", "192.168.1.10", true, now).Ports {
		got[p.Port] = p
	}
	if p := got[25]; p.State != PortBlocked || !strings.Contains(p.Says, "blocked before your cell") || !strings.Contains(p.Next, "Open port 25") {
		t.Errorf("25: %+v", p)
	}
	if p := got[443]; p.State != PortClosed || !strings.Contains(p.Next, "Forward port 443 (TCP) on your router to the cell's machine 192.168.1.10") {
		t.Errorf("443: %+v", p)
	}
	if got[80].State != PortOpen || got[993].State != PortUnknown || !got[25].Bad() || got[80].Bad() {
		t.Errorf("ports: %+v", got)
	}
	for _, p := range Explain(a, "", "203.0.113.5", "203.0.113.5", "203.0.113.5", false, now).Ports {
		if p.Port == 25 && p.State != PortDown {
			t.Errorf("mail server down: %+v", p)
		}
	}
	other := Explain(a, "", "203.0.113.5", "198.51.100.9", "", true, now)
	for _, p := range other.Ports {
		if p.Port == 25 && (p.State != PortUnknown || !strings.Contains(p.Says, "not 198.51.100.9")) {
			t.Errorf("another address: %+v", p)
		}
	}
	if n := len(Explain(a, "", "203.0.113.5", "", "", false, now).Ports); n != 2 {
		t.Errorf("a cell without a mail server: %d ports", n)
	}
}

// The cell's address joins an SPF record that exists, before what it names.
func TestSPFWith(t *testing.T) {
	if got := SPFWith("v=spf1 include:_spf.google.com ~all", "203.0.113.5"); got != "v=spf1 ip4:203.0.113.5 include:_spf.google.com ~all" {
		t.Error(got)
	}
	if got := SPFWith("v=spf1 ip4:203.0.113.5 -all", "203.0.113.5"); got != "v=spf1 ip4:203.0.113.5 -all" {
		t.Error(got)
	}
}
