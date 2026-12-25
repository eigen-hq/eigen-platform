package mailcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/names"
)

// Ports is what a check from outside the cell found (E-538): which of its
// public ports the internet reaches, each said in words.
type Ports struct {
	Checked time.Time `json:"checked"`
	// From is the checker outside the cell; Address what it reached, the
	// address the cell's traffic leaves with.
	From    string `json:"from"`
	Address string `json:"address"`
	Ports   []Port `json:"ports"`
}

// Port is one public port of the cell as the internet sees it.
type Port struct {
	Port int    `json:"port"`
	For  string `json:"for" said:"platform"`
	// State: open; blocked (nothing answered: a firewall on the way drops
	// it); closed (the address refused it); down (the mail server does not
	// run); unknown (the check cannot tell).
	State    string `json:"state"`
	Says     string `json:"says" said:"platform"`
	Next     string `json:"next,omitempty" said:"platform"`
	Greeting string `json:"greeting,omitempty"`
}

// Port states.
const (
	PortOpen    = "open"
	PortBlocked = "blocked"
	PortClosed  = "closed"
	PortDown    = "down"
	PortUnknown = "unknown"
)

// portFor says what each checked port serves; the mail server's ports are
// the ones Mail marks.
var portFor = map[int]struct {
	what string
	mail bool
}{
	25: {"mail from other mail servers", true}, 465: {"mail apps sending mail", true}, 993: {"mail apps reading mail", true},
	80: {"certificates and web links (HTTP)", false}, 443: {"the console and the apps (HTTPS)", false},
}

// Bad tells whether the port is one people miss: blocked, closed or down.
func (p Port) Bad() bool {
	return p.State == PortBlocked || p.State == PortClosed || p.State == PortDown
}

// OutsidePorts asks the naming service at base which of the cell's ports
// reach it from outside. web is the address people reach the cell on,
// mail its mail server's ("" on a cell without one), machine the cell's
// own address and mailUp whether the mail server runs.
func OutsidePorts(ctx context.Context, fetch Fetch, base, web, mail, machine string, mailUp bool, now time.Time) (*Ports, error) {
	if fetch == nil {
		fetch = get
	}
	body, err := fetch(ctx, base+"/v0/ports")
	if err != nil {
		return nil, err
	}
	var a names.PortsAnswer
	if err := json.Unmarshal(body, &a); err != nil {
		return nil, fmt.Errorf("the naming service's answer: %w", err)
	}
	from := base
	if u, err := url.Parse(base); err == nil && u.Host != "" {
		from = u.Host
	}
	return Explain(a, from, web, mail, machine, mailUp, now), nil
}

// Explain says each port of a in words.
func Explain(a names.PortsAnswer, from, web, mail, machine string, mailUp bool, now time.Time) *Ports {
	out := &Ports{Checked: now, From: from, Address: a.Address, Ports: []Port{}}
	for _, s := range a.Ports {
		f, ok := portFor[s.Port]
		if !ok || f.mail && mail == "" {
			continue
		}
		want := web
		if f.mail {
			want = mail
		}
		p := Port{Port: s.Port, For: f.what, Greeting: s.Greeting}
		n := fmt.Sprint(s.Port)
		switch {
		case !same(a.Address, want):
			p.State = PortUnknown
			p.Says = fmt.Sprintf("The check reached %s, not %s: the cell's traffic leaves from another address, so it cannot tell how port %s stands.", a.Address, want, n)
		case s.State == names.PortOpen:
			p.State = PortOpen
			p.Says = fmt.Sprintf("Port %s reaches the cell from the internet.", n)
		case f.mail && !mailUp:
			p.State = PortDown
			p.Says = fmt.Sprintf("The cell's mail server is not running, so nothing takes port %s.", n)
			p.Next = "Ask the ops agent why the mail server does not start."
		case s.State == names.PortSilent:
			p.State = PortBlocked
			p.Says = fmt.Sprintf("Port %s is blocked before your cell: nothing answered at %s within 5 seconds, so a firewall on the way drops it.", n, a.Address)
			p.Next = fmt.Sprintf("Open port %s (TCP) towards the cell on your firewall or router, or ask your hosting provider to unblock it.", n)
		case s.State == names.PortClosed:
			p.State = PortClosed
			p.Says = fmt.Sprintf("%s refused port %s: something answers at that address, but nothing takes the port there.", a.Address, n)
			p.Next = "Check the firewall on the cell's machine, or ask the ops agent."
			if machine != "" && !same(machine, a.Address) {
				p.Next = fmt.Sprintf("Forward port %s (TCP) on your router to the cell's machine %s.", n, machine)
			}
		default:
			p.State = PortUnknown
			p.Says = fmt.Sprintf("The checker cannot tell how port %s stands: its own way out on that port is not proven.", n)
			p.Next = "Try again later."
		}
		out.Ports = append(out.Ports, p)
	}
	return out
}

// same tells whether two addresses are one.
func same(a, b string) bool {
	x, err1 := netip.ParseAddr(a)
	y, err2 := netip.ParseAddr(b)
	return err1 == nil && err2 == nil && x.Unmap() == y.Unmap()
}
