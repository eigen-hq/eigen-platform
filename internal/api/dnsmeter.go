package api

import (
	"cmp"
	"context"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Lookups keeps the outside names the cell's DNS answered (E-512).
type Lookups interface {
	RecordLookups(ctx context.Context, ls []store.Lookup) error
	Lookups(ctx context.Context, since time.Time) ([]store.Lookup, error)
	LastLookup(ctx context.Context) (time.Time, error)
	ExpectedHosts(ctx context.Context) (map[string][]string, error)
	SetExpectedHosts(ctx context.Context, app string, hosts []string, by string) error
}

// The cell's DNS, k3s's CoreDNS, logs each outside name it answers with
// cell-out and each one the own apps' DNS refuses with cell-shut
// (deploy/bootstrap.sh); the log store keeps those lines (E-512).
const (
	dnsOut  = "cell-out "
	dnsShut = "cell-shut "
	// dnsLag is how long a line may take from the machine to the log
	// store: the meter reads up to this long ago.
	dnsLag = 30 * time.Second
)

// Sources of lookups: an app, a part of the platform, or an address the
// API ties to no pod it reads.
const (
	sourceApp      = "app/"
	sourcePlatform = "platform/"
	sourceCell     = "cell"
)

// MeterLookups reads, every tick, the lines the cell's DNS logged since
// the last read from the log store and keeps them per day, source and name
// (E-512). It starts after the newest lookup kept, so lines logged while
// the API was down are read then too, as long as the store holds them.
func (s *Server) MeterLookups(ctx context.Context, every time.Duration) {
	var since time.Time
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if s.Lookups != nil {
			if next, err := s.meterLookups(ctx, since); err != nil {
				s.log().Error("DNS meter", "err", err)
			} else {
				since = next
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// meterLookups records the lines after since and gives where the next read
// starts; on an error since stays, and the next tick reads again.
func (s *Server) meterLookups(ctx context.Context, since time.Time) (time.Time, error) {
	end := s.now().UTC().Add(-dnsLag)
	if since.IsZero() {
		last, err := s.Lookups.LastLookup(ctx)
		if err != nil {
			return since, err
		}
		since = last
		if since.IsZero() {
			since = end.Add(-time.Hour)
		}
	}
	if !end.After(since) {
		return since, nil
	}
	got, err := cell.DNSLines(ctx, s.Logs, since, end)
	if err != nil {
		return since, err
	}
	if len(got) == cell.DNSLinesMax {
		end = got[len(got)-1].Time
	}
	var lines []dnsLine
	for _, g := range got {
		if l := readDNSLine(g.Time, g.Msg); l.host != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return end, nil
	}
	sources, err := s.lookupSources(ctx)
	if err != nil {
		return since, err
	}
	if err := s.Lookups.RecordLookups(ctx, foldLookups(lines, sources)); err != nil {
		return since, err
	}
	return end, nil
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// dnsLine is an outside lookup in the DNS's log; host is empty for a line
// that is none.
type dnsLine struct {
	at      time.Time
	ip      string
	host    string
	refused bool
}

// readDNSLine reads a line "[INFO] cell-out <ip> <type> <name> <rcode>"
// the DNS wrote at at.
func readDNSLine(at time.Time, msg string) dnsLine {
	l := dnsLine{at: at.UTC()}
	rest := strings.TrimPrefix(strings.TrimSpace(msg), "[INFO] ")
	if r, ok := strings.CutPrefix(rest, dnsOut); ok {
		rest = r
	} else if r, ok := strings.CutPrefix(rest, dnsShut); ok {
		rest, l.refused = r, true
	} else {
		return l
	}
	f := strings.Fields(rest)
	if len(f) == 4 && (f[1] == "A" || f[1] == "AAAA") && (l.refused || f[3] == "NOERROR") {
		l.ip, l.host = f[0], outsideName(f[2])
	}
	return l
}

// hostname is a name of letters, digits, hyphens and underscores, in
// labels of at most 63; an app chooses the names it looks up, and they
// reach people's screens and agents' questions.
var hostname = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?$`)

// outsideName is name as people read it, or empty for one inside the cell,
// of one label, which no outside server has, or no hostname at all.
func outsideName(name string) string {
	n := strings.ToLower(strings.TrimSuffix(name, "."))
	if len(n) > 253 || !hostname.MatchString(n) || strings.HasSuffix(n, ".cluster.local") || strings.HasSuffix(n, ".arpa") || strings.HasSuffix(n, ".local") {
		return ""
	}
	return n
}

// lookupSources ties the addresses of the pods the API reads to what they
// are: each app's namespace and the platform's. A pod on the machine's own
// network has the machine's address and is left out.
func (s *Server) lookupSources(ctx context.Context) (map[string]string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	out := map[string]string{}
	namespaces := []string{cell.SystemNamespace}
	for _, a := range apps.Items {
		namespaces = append(namespaces, "app-"+a.Name)
	}
	for _, ns := range namespaces {
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace(ns)); err != nil {
			// A new app's namespace may not let the API in yet.
			s.log().Warn("DNS meter cannot read pods", "namespace", ns, "error", err)
			continue
		}
		for _, p := range pods.Items {
			// A finished pod keeps its address, which a new pod may have now.
			if p.Spec.HostNetwork || p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
				continue
			}
			src := sourceApp + strings.TrimPrefix(ns, "app-")
			if ns == cell.SystemNamespace {
				src = sourcePlatform + cmp.Or(p.Labels["app.kubernetes.io/name"], p.Labels["app"], "other")
			}
			for _, ip := range p.Status.PodIPs {
				out[ip.IP] = src
			}
		}
	}
	return out, nil
}

// foldLookups sums the lines per UTC day, source and name.
func foldLookups(lines []dnsLine, sources map[string]string) []store.Lookup {
	type key struct {
		day          time.Time
		source, host string
		refused      bool
	}
	by := map[key]*store.Lookup{}
	var order []key
	for _, l := range lines {
		if l.host == "" {
			continue
		}
		k := key{l.at.Truncate(24 * time.Hour), cmp.Or(sources[l.ip], sourceCell), l.host, l.refused}
		x := by[k]
		if x == nil {
			x = &store.Lookup{Day: k.day, Source: k.source, Host: k.host, Refused: k.refused, First: l.at, Last: l.at}
			by[k] = x
			order = append(order, k)
		}
		x.Lookups++
		if l.at.Before(x.First) {
			x.First = l.at
		}
		x.Last = latest(x.Last, l.at)
	}
	out := make([]store.Lookup, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	return out
}
