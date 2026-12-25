package api

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Traffic keeps who uses which app (E-530): the calls through the ingress,
// the tool calls of people's assistants and the connections to the
// databases apps share, per hour, and the actions of agents.
type Traffic interface {
	RecordTraffic(ctx context.Context, ts []store.Traffic) error
	TrafficSince(ctx context.Context, since time.Time) ([]store.Traffic, error)
	TrafficReadTo(ctx context.Context, kind string) (time.Time, error)
	AgentWork(ctx context.Context, since time.Time) ([]store.Work, error)
	// The size of each app's database, a sample a day (E-534).
	RecordDatabaseSizes(ctx context.Context, sizes []store.DatabaseSize) error
	DatabaseSizes(ctx context.Context, since time.Time) ([]store.DatabaseSize, error)
}

// sourcePerson is a person's own assistant, by their username.
const sourcePerson = "person/"

// meterTraffic records the calls through the ingress and the apps' calls of
// other apps' tools through the MCP gateway since the last read, from their access logs in the
// log store, and the connections to each database apps share as they are now
// (E-530). Each log is read on from where its last recorded read ended, so
// lines logged while the API was down count then, as long as the store holds
// them.
func (s *Server) meterTraffic(ctx context.Context, since map[string]time.Time) error {
	if s.Traffic == nil {
		return nil
	}
	sources, err := s.lookupSources(ctx)
	if err != nil {
		return err
	}
	var errs []error
	// Where this pass ends: were it now each time, there would always be a
	// moment more to read.
	end := s.now().UTC().Add(-dnsLag)
	for _, kind := range []string{store.TrafficCalls, store.TrafficTools} {
		// A read covers an hour at most: after a pause, read on until the
		// end, at most the store's week.
		for range 24 * 8 {
			next, err := s.meterLog(ctx, kind, since[kind], end, sources)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", kind, err))
				break
			}
			if next.Equal(since[kind]) {
				break
			}
			since[kind] = next
		}
	}
	if err := s.meterConnections(ctx, sources); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", store.TrafficConnections, err))
	}
	// The databases' sizes once an hour (E-534).
	if s.now().Sub(since[sizesRead]) >= time.Hour {
		if err := s.meterSizes(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", sizesRead, err))
		} else {
			since[sizesRead] = s.now()
		}
	}
	return errors.Join(errs...)
}

// usedTool notes that c's assistant called a tool of app: the gateway's log
// holds the API's calls without the person they are for (E-1204).
func (s *Server) usedTool(ctx context.Context, c *Caller, app string) {
	if c.Via != ViaAssistant || s.Traffic == nil {
		return
	}
	if err := s.Traffic.RecordTraffic(ctx, []store.Traffic{{Hour: s.now(), Source: sourcePerson + c.Username, Target: sourceApp + app, Kind: store.TrafficTools, N: 1}}); err != nil {
		s.log().Warn("a call of a tool is not counted", "app", app, "err", err)
	}
}

// sizesRead keys when the meter last read the databases' sizes.
const sizesRead = "sizes"

// dbSizeLine is the exporter's line with a database's size
// (cell.DBQueries).
var dbSizeLine = regexp.MustCompile(`^cnpg_cell_database_bytes\{(?:[^}]*,)?datname="([^"]*)"[^}]*\} (\S+)$`)

// meterSizes records the size of each app's PostgreSQL database as it is
// now, read from its exporter. MariaDB and MySQL have none.
func (s *Server) meterSizes(ctx context.Context) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	now := s.now().UTC()
	var sizes []store.DatabaseSize
	for _, a := range apps.Items {
		if !a.Postgres() || !a.DeletionTimestamp.IsZero() || a.Hidden() {
			continue
		}
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+a.Name), client.MatchingLabels{"cnpg.io/cluster": "db"}); err != nil {
			s.log().Warn("traffic meter cannot read the database's pods", "app", a.Name, "error", err)
			continue
		}
		i := slices.IndexFunc(pods.Items, func(p corev1.Pod) bool { return p.Status.Phase == corev1.PodRunning && p.Status.PodIP != "" })
		if i < 0 {
			continue
		}
		db := a.DatabaseName()
		err := s.dbMetrics(ctx, pods.Items[i].Status.PodIP, func(line string) {
			if m := dbSizeLine.FindStringSubmatch(line); m != nil && m[1] == db {
				if v, err := strconv.ParseFloat(m[2], 64); err == nil {
					sizes = append(sizes, store.DatabaseSize{App: a.Name, Bytes: int64(v), At: now})
				}
			}
		})
		if err != nil {
			s.log().Warn("traffic meter cannot read the database's size", "app", a.Name, "error", err)
		}
	}
	if len(sizes) == 0 {
		return nil
	}
	return s.Traffic.RecordDatabaseSizes(ctx, sizes)
}

// meterLog records kind's lines after since, at most until end, and gives
// where the next read starts: since itself once there is no more to read, and
// on an error, so the next pass reads again. A read stays inside one UTC
// hour, the hour its lines count for.
func (s *Server) meterLog(ctx context.Context, kind string, since, end time.Time, sources map[string]string) (time.Time, error) {
	if since.IsZero() {
		last, err := s.Traffic.TrafficReadTo(ctx, kind)
		if err != nil {
			return since, err
		}
		since = last
		if since.IsZero() {
			since = end.Add(-time.Hour)
		}
	}
	// The log store keeps a week (E-317): before it, there is nothing.
	if kept := end.Add(-logsKeep); since.Before(kept) {
		since = kept
	}
	if h := since.Truncate(time.Hour).Add(time.Hour); end.After(h) {
		end = h
	}
	if !end.After(since) {
		return since, nil
	}
	var ts []store.Traffic
	add := func(source, target string, n int64) {
		if source == "" || target == "" || source == target {
			return
		}
		ts = append(ts, store.Traffic{Hour: since.Truncate(time.Hour), Source: source, Target: target, Kind: kind, N: n, ReadTo: end})
	}
	start := since.Add(time.Nanosecond)
	switch kind {
	case store.TrafficCalls:
		counts, err := cell.IngressCalls(ctx, s.Logs, start, end)
		if err != nil {
			return since, err
		}
		routers, err := s.routers(ctx)
		if err != nil {
			return since, err
		}
		appOf := map[string]string{}
		for app, rs := range routers {
			for _, r := range rs {
				appOf[r] = sourceApp + app
			}
		}
		for _, c := range counts {
			add(sources[c.By["ClientHost"]], appOf[c.By["RouterName"]], c.N)
		}
	case store.TrafficTools:
		counts, err := cell.ToolCalls(ctx, s.Logs, start, end)
		if err != nil {
			return since, err
		}
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return since, err
		}
		installed := map[string]bool{}
		for _, a := range apps.Items {
			installed[a.Name] = true
		}
		// The token an app's client holds makes the call that app's, for a
		// person (E-529). An app's own log line can pose as the gateway's
		// (E-317): only installed apps count, so no other words reach people
		// and agents. What an assistant calls the API counts (usedTool).
		for _, c := range counts {
			if app, by := c.By["mcp.target"], c.By["cell.client"]; installed[app] && installed[by] {
				add(sourceApp+by, sourceApp+app, c.N)
			}
		}
	}
	if len(ts) > 0 {
		if err := s.Traffic.RecordTraffic(ctx, foldTraffic(ts)); err != nil {
			return since, err
		}
	}
	return end, nil
}

// logsKeep is how long the log store keeps lines (deploy/base/logs.yaml).
const logsKeep = 7 * 24 * time.Hour

// foldTraffic sums ts per hour, source, target and kind: two addresses
// can be one app's, and the connections of both are open at once.
func foldTraffic(ts []store.Traffic) []store.Traffic {
	var out []store.Traffic
	for _, t := range ts {
		i := -1
		for j, o := range out {
			if o.Hour.Equal(t.Hour) && o.Source == t.Source && o.Target == t.Target && o.Kind == t.Kind {
				i = j
				break
			}
		}
		if i < 0 {
			out = append(out, t)
			continue
		}
		out[i].N += t.N
		out[i].Peak += t.Peak
	}
	return out
}

// dbClientLine is a line of the database exporter with the connections of
// one client address (cell.DBQueries).
var dbClientLine = regexp.MustCompile(`^cnpg_cell_clients_(connections|busy)\{(?:[^}]*,)?address="([^"]*)"[^}]*\} (\S+)$`)

// meterConnections records the connections open now to each PostgreSQL
// database apps share, per app at the client's address: how many, and how
// many run a query. Shared MariaDB and MySQL are not counted.
func (s *Server) meterConnections(ctx context.Context, sources map[string]string) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	now := s.now().UTC()
	var ts []store.Traffic
	for _, a := range apps.Items {
		if !a.Block() || !a.Postgres() || !a.DeletionTimestamp.IsZero() {
			continue
		}
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+a.Name), client.MatchingLabels{"cnpg.io/cluster": "db"}); err != nil {
			s.log().Warn("traffic meter cannot read the database's pods", "app", a.Name, "error", err)
			continue
		}
		for _, p := range pods.Items {
			if p.Status.Phase != corev1.PodRunning || p.Status.PodIP == "" {
				continue
			}
			clients, err := s.dbConnections(ctx, p.Status.PodIP)
			if err != nil {
				s.log().Warn("traffic meter cannot read the database's connections", "app", a.Name, "pod", p.Name, "error", err)
				continue
			}
			for addr, c := range clients {
				src := cmp.Or(sources[addr], sourceCell)
				if src == sourceApp+a.Name {
					continue
				}
				ts = append(ts, store.Traffic{Hour: now.Truncate(time.Hour), Source: src, Target: sourceApp + a.Name,
					Kind: store.TrafficConnections, N: c.busy, Peak: c.open, ReadTo: now})
			}
		}
	}
	if len(ts) == 0 {
		return nil
	}
	return s.Traffic.RecordTraffic(ctx, foldTraffic(ts))
}

type dbClient struct{ open, busy int64 }

// dbConnections reads the connections per client address from the exporter of
// the database instance at ip.
func (s *Server) dbConnections(ctx context.Context, ip string) (map[string]dbClient, error) {
	out := map[string]dbClient{}
	err := s.dbMetrics(ctx, ip, func(line string) {
		m := dbClientLine.FindStringSubmatch(line)
		if m == nil {
			return
		}
		v, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			return
		}
		c := out[m[2]]
		if m[1] == "connections" {
			c.open = int64(v)
		} else {
			c.busy = int64(v)
		}
		out[m[2]] = c
	})
	return out, err
}

// dbMetrics hands each line of the exporter of the database instance at ip
// to each.
func (s *Server) dbMetrics(ctx context.Context, ip string, each func(line string)) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	base := "http://" + net.JoinHostPort(ip, strconv.Itoa(cell.DBMetricsPort))
	if s.DBMetrics != "" {
		base = s.DBMetrics
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/metrics", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the database's exporter answered %d", res.StatusCode)
	}
	sc := bufio.NewScanner(io.LimitReader(res.Body, 16<<20))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		each(sc.Text())
	}
	return sc.Err()
}
