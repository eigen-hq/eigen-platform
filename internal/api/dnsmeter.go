package api

import (
	"bufio"
	"cmp"
	"context"
	"io"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

// The cell's DNS: k3s's CoreDNS, which logs each outside name it answers
// with cell-out and each one the own apps' DNS refuses with cell-shut
// (deploy/bootstrap.sh).
const (
	dnsNamespace = "kube-system"
	dnsOut       = "cell-out "
	dnsShut      = "cell-shut "
)

// Sources of lookups: an app, a part of the platform, or an address the
// API ties to no pod it reads.
const (
	sourceApp      = "app/"
	sourcePlatform = "platform/"
	sourceCell     = "cell"
)

// MeterLookups reads, every tick, the lines the cell's DNS logged since the
// last read and keeps them per day, source and name (E-512). It starts
// after the newest lookup kept; lines logged while the API was down are
// read then too, as long as the DNS's log still holds them.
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

// meterLookups records the lines after since and gives the time of the
// newest line read; on an error since stays, and the next tick reads again.
func (s *Server) meterLookups(ctx context.Context, since time.Time) (time.Time, error) {
	if since.IsZero() {
		last, err := s.Lookups.LastLookup(ctx)
		if err != nil {
			return since, err
		}
		since = last
	}
	var dns corev1.PodList
	if err := s.Kube.List(ctx, &dns, client.InNamespace(dnsNamespace), client.MatchingLabels{"k8s-app": "kube-dns"}); err != nil {
		return since, err
	}
	var lines []dnsLine
	for _, p := range dns.Items {
		opts := &corev1.PodLogOptions{Timestamps: true, LimitBytes: new(int64(32 << 20))}
		if !since.IsZero() {
			// The log's own times are to the second: lines up to since are
			// read again and dropped.
			opts.SinceTime = &metav1.Time{Time: since.Add(-time.Second)}
		}
		stream, err := s.Pods.Pods(dnsNamespace).GetLogs(p.Name, opts).Stream(ctx)
		if err != nil {
			continue // it has not started yet
		}
		ls, err := readDNSLog(stream, since)
		_ = stream.Close()
		if err != nil {
			return since, err
		}
		lines = append(lines, ls...)
	}
	newest := since
	for _, l := range lines {
		newest = latest(newest, l.at)
	}
	if !hasLookup(lines) {
		return newest, nil
	}
	sources, err := s.lookupSources(ctx)
	if err != nil {
		return since, err
	}
	if err := s.Lookups.RecordLookups(ctx, foldLookups(lines, sources)); err != nil {
		return since, err
	}
	return newest, nil
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// dnsLine is one line of the DNS's log; host is empty for a line that is
// no outside lookup.
type dnsLine struct {
	at      time.Time
	ip      string
	host    string
	refused bool
}

func hasLookup(ls []dnsLine) bool {
	for _, l := range ls {
		if l.host != "" {
			return true
		}
	}
	return false
}

// readDNSLog reads the lines after since from a log with the kubelet's
// times in front: "<time> [INFO] cell-out <ip> <type> <name> <rcode>".
func readDNSLog(in io.Reader, since time.Time) ([]dnsLine, error) {
	var out []dnsLine
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		stamp, rest, ok := strings.Cut(sc.Text(), " ")
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil || !at.After(since) {
			continue
		}
		l := dnsLine{at: at.UTC()}
		rest = strings.TrimPrefix(rest, "[INFO] ")
		if r, ok := strings.CutPrefix(rest, dnsOut); ok {
			rest = r
		} else if r, ok := strings.CutPrefix(rest, dnsShut); ok {
			rest, l.refused = r, true
		} else {
			out = append(out, l)
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 4 && (f[1] == "A" || f[1] == "AAAA") && (l.refused || f[3] == "NOERROR") {
			l.ip, l.host = f[0], outsideName(f[2])
		}
		out = append(out, l)
	}
	return out, sc.Err()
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
