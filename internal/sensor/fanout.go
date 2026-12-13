package sensor

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// RuleFanOut: an app reached very many servers on the internet in a
// minute, as a scan or a flood does and an app at its work does not
// (E-541). The sensor sees each connection; the watcher counts the servers
// per container and minute and reports a container past FanOutReport; the
// API cuts the app off past the cell's own number.
const RuleFanOut = "fan-out"

// FanOutReport is the fewest servers a minute the watcher reports: below
// any number the cell may set.
const FanOutReport = 100

// fanOutMax bounds what one minute holds: per container, and containers.
const (
	fanOutMaxAddrs      = 50000
	fanOutMaxContainers = 2000
)

// fan counts the servers each container reaches in a minute.
type fan struct {
	mu    sync.Mutex
	start time.Time
	seen  map[string]*fanSeen
}

type fanSeen struct {
	hit   Hit
	addrs map[netip.Addr]bool
}

// saw counts h's connection, an address with or without its port.
func (f *fan) saw(h Hit) {
	a, ok := public(h.Connection)
	if !ok || h.Container == "" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil {
		f.seen, f.start = map[string]*fanSeen{}, time.Now()
	}
	s := f.seen[h.Container]
	if s == nil {
		if len(f.seen) >= fanOutMaxContainers {
			return
		}
		s = &fanSeen{hit: h, addrs: map[netip.Addr]bool{}}
		f.seen[h.Container] = s
	}
	if len(s.addrs) < fanOutMaxAddrs {
		s.addrs[a] = true
	}
}

// due are the containers past FanOutReport once a minute has gone by,
// and starts the next minute.
func (f *fan) due(now time.Time) []Hit {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil || now.Sub(f.start) < time.Minute {
		return nil
	}
	var out []Hit
	for _, s := range f.seen {
		if len(s.addrs) < FanOutReport {
			continue
		}
		some := slices.SortedFunc(maps.Keys(s.addrs), func(a, b netip.Addr) int { return a.Compare(b) })
		some = some[:min(5, len(some))]
		var names []string
		for _, a := range some {
			names = append(names, a.String())
		}
		h := s.hit
		h.Rule, h.At, h.Count = RuleFanOut, now.UTC(), len(s.addrs)
		h.Connection = fmt.Sprintf("%d servers in a minute, such as %s", len(s.addrs), strings.Join(names, ", "))
		out = append(out, h)
	}
	f.seen = nil
	return out
}

// public is the address of a connection's other end when it is on the
// internet: not the cell, a private network, the machine or a link.
func public(conn string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(conn)
	if err != nil {
		ap, err := netip.ParseAddrPort(conn)
		if err != nil {
			return netip.Addr{}, false
		}
		a = ap.Addr()
	}
	a = a.Unmap()
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
	return a, a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}
