package names

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The naming service runs outside every customer's cell, so it sees a
// cell's ports as the internet does (E-538). It checks only the caller's
// own address, as the ingress names it (E-436), and only the ports a cell
// opens: it is no port scanner for anyone else.

// CheckedPorts are the ports a cell opens to the internet over TCP: web,
// and its mail server's.
var CheckedPorts = []int{25, 80, 443, 465, 993}

// Port states.
const (
	PortOpen    = "open"    // it connected
	PortClosed  = "closed"  // the address refused it: nothing takes the port there
	PortSilent  = "silent"  // nothing answered in time: a firewall on the way drops it
	PortUnknown = "unknown" // the checker cannot tell: its own way out on the port is not proven
)

// PortState is how one port answered.
type PortState struct {
	Port  int    `json:"port"`
	State string `json:"state"`
	// Greeting is the first line an SMTP server sends on port 25.
	Greeting string `json:"greeting,omitempty"`
}

// PortsAnswer is what the check found at Address.
type PortsAnswer struct {
	Address string      `json:"address"`
	Ports   []PortState `json:"ports"`
}

const (
	portWait  = 5 * time.Second
	portEvery = 10 * time.Second
)

// Ports checks from outside.
type Ports struct {
	// Control is host:port of a server known to take port 25. Many hosting
	// providers block mail's port on the way out: only when the checker
	// reaches Control is a silent 25 the caller's; without it, unknown.
	Control string
	Dial    func(ctx context.Context, network, addr string) (net.Conn, error)

	// ponytail: one map for all callers, swept on each call; fine for a
	// few cells a minute.
	mu   sync.Mutex
	seen map[netip.Addr]time.Time
}

func (p *Ports) dial(ctx context.Context, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, portWait)
	defer cancel()
	if p.Dial != nil {
		return p.Dial(ctx, "tcp", addr)
	}
	var d net.Dialer
	return d.DialContext(ctx, "tcp", addr)
}

// ServeHTTP answers GET /v0/ports for the caller's address.
func (p *Ports) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip, err := netip.ParseAddr(r.Header.Get("X-Real-Ip"))
	if err != nil {
		fail(w, http.StatusBadGateway, "the ingress named no address of the caller")
		return
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		fail(w, http.StatusBadRequest, "the check reaches only addresses on the internet; "+ip.String()+" is not one")
		return
	}
	now := time.Now()
	p.mu.Lock()
	if p.seen == nil {
		p.seen = map[netip.Addr]time.Time{}
	}
	for a, t := range p.seen {
		if now.Sub(t) > portEvery {
			delete(p.seen, a)
		}
	}
	_, busy := p.seen[ip]
	if !busy {
		p.seen[ip] = now
	}
	p.mu.Unlock()
	if busy {
		w.Header().Set("Retry-After", strconv.Itoa(int(portEvery.Seconds())))
		fail(w, http.StatusTooManyRequests, "one check per address every 10 seconds")
		return
	}
	writeJSON(w, http.StatusOK, p.Check(r.Context(), ip))
}

// Check checks every port of ip at once.
func (p *Ports) Check(ctx context.Context, ip netip.Addr) PortsAnswer {
	a := PortsAnswer{Address: ip.String(), Ports: make([]PortState, len(CheckedPorts))}
	var wg sync.WaitGroup
	for i, port := range CheckedPorts {
		wg.Go(func() { a.Ports[i] = p.check(ctx, ip, port) })
	}
	wg.Wait()
	return a
}

func (p *Ports) check(ctx context.Context, ip netip.Addr, port int) PortState {
	s := PortState{Port: port, State: PortOpen}
	c, err := p.dial(ctx, netip.AddrPortFrom(ip, uint16(port)).String())
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		s.State = PortClosed
	case err != nil:
		s.State = PortSilent
		if port == 25 && !p.outOn25(ctx) {
			s.State = PortUnknown
		}
	case port == 25:
		_ = c.SetReadDeadline(time.Now().Add(portWait))
		line, _ := bufio.NewReader(c).ReadString('\n')
		s.Greeting = strings.TrimSpace(line)
	}
	if c != nil {
		_ = c.Close()
	}
	return s
}

// outOn25 tells whether the checker itself gets out on port 25.
func (p *Ports) outOn25(ctx context.Context) bool {
	if p.Control == "" {
		return false
	}
	c, err := p.dial(ctx, p.Control)
	if err == nil {
		_ = c.Close()
	}
	return err == nil
}
