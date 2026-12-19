package cell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Series is one answer of the cell's metrics store (E-87).
type Series struct {
	Metric map[string]string `json:"metric"`
	Value  []any             `json:"value"`  // instant query: [unix seconds, "number"]
	Values [][]any           `json:"values"` // range query
}

// QueryMetrics asks the metrics store at base (MetricsURL if empty) in
// PromQL; path is /api/v1/query or /api/v1/query_range.
func QueryMetrics(ctx context.Context, base, path string, params url.Values) ([]Series, error) {
	if base == "" {
		base = MetricsURL
	}
	return queryStore(ctx, "metrics", base, path, params)
}

// queryStore asks a store that answers like the Prometheus query API.
func queryStore(ctx context.Context, store, base, path string, params url.Values) ([]Series, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	var out struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Data   struct {
			Result []Series `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("the %s store answered %d: %w", store, res.StatusCode, err)
	}
	if out.Status != "success" {
		return nil, fmt.Errorf("the %s store answered %d: %s", store, res.StatusCode, out.Error)
	}
	return out.Data.Result, nil
}

// Sample reads one [unix seconds, "number"] pair of the store.
func Sample(p []any) (time.Time, float64, bool) {
	if len(p) != 2 {
		return time.Time{}, 0, false
	}
	at, okT := p[0].(float64)
	text, okV := p[1].(string)
	v, err := strconv.ParseFloat(text, 64)
	if !okT || !okV || err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return time.Time{}, 0, false
	}
	return time.UnixMilli(int64(at * 1000)).UTC(), v, true
}

// The probes of every app (E-310): blackbox_exporter asks the public
// address (ProbePublic, what people reach) and the app's service inside the
// cell (ProbeInside, the app itself). The operator writes the targets into
// ProbeTargetsConfigMap (key targets.json); the collector labels each
// result with app and probe. The same ConfigMap holds, in routers.json,
// each app's routes as the ingress's metrics name them.
const (
	ProbeTargetsConfigMap = "cell-metrics-targets"
	ProbePublic           = "public"
	ProbeInside           = "inside"
	IngressRoutersKey     = "routers.json"
)

// ProbeSelector selects the results of one probe of an app.
func ProbeSelector(app, probe string) string {
	return fmt.Sprintf(`{app=%q,probe=%q}`, app, probe)
}

// IngressMatchers select the ingress's figures of the routes named.
func IngressMatchers(routers []string) string {
	quoted := make([]string, len(routers))
	for i, s := range routers {
		quoted[i] = regexp.QuoteMeta(s)
	}
	return fmt.Sprintf(`router=~%q`, strings.Join(quoted, "|"))
}

// Each machine's filesystems, as the kubelet's cAdvisor sees them from its
// root container (E-266), a series per device.
const (
	FilesystemUsed = `container_fs_usage_bytes{id="/",device=~"/dev/.+"}`
	FilesystemSize = `container_fs_limit_bytes{id="/",device=~"/dev/.+"}`
)

// diskGrowth is how many bytes a second each machine's fullest filesystem
// grew over window (such as 6h or 24h), for machines measured for 12 hours
// at least: a shorter history says nothing of a day's rhythm.
func diskGrowth(window string) string {
	return "deriv((max by (node) (" + FilesystemUsed + "))[" + window + ":5m]) and on (node) (time() - min by (node) (tfirst_over_time(" +
		FilesystemUsed + "[24h])) > 43200)"
}

// DiskGrowth is how many bytes a day each machine's disk grows, by machine
// (E-266): the lower of the last 6 and 24 hours, so neither one large write
// a day ago nor a burst of the last hours reads as a trend.
func DiskGrowth(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error)) (map[string]float64, error) {
	rate := func(window string) (map[string]float64, error) {
		list, err := query(ctx, diskGrowth(window))
		out := map[string]float64{}
		for _, s := range list {
			if _, v, ok := Sample(s.Value); ok {
				out[s.Metric["node"]] = v * 86400
			}
		}
		return out, err
	}
	var long, short map[string]float64
	var longErr, shortErr error
	var wg sync.WaitGroup
	wg.Go(func() { long, longErr = rate("24h") })
	wg.Go(func() { short, shortErr = rate("6h") })
	wg.Wait()
	if err := errors.Join(longErr, shortErr); err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for node, v := range long {
		if w, ok := short[node]; ok {
			out[node] = min(v, w)
		}
	}
	return out, nil
}

// The platform's queries on each PostgreSQL database (E-530, E-534):
// CloudNativePG's exporter, on port DBMetricsPort of each instance, runs
// DBQueries from ConfigMap DBQueriesConfigMap (key DBQueriesKey).
// cell_clients answers, per client address, cnpg_cell_clients_connections
// (open) and cnpg_cell_clients_busy (running a query now): every app that
// shares a database logs in as its owner (E-372), so the address is what
// tells them apart. cell_database answers each database's size as
// cnpg_cell_database_bytes; it runs in the database postgres, as an app
// may revoke the exporter's CONNECT on its own (Nextcloud does), and its
// role pg_monitor may size every database.
const (
	DBQueriesConfigMap = "cell-db-queries"
	DBQueriesKey       = "queries"
	DBMetricsPort      = 9187
	DBQueries          = `cell_clients:
  primary: true
  query: "SELECT pg_catalog.host(client_addr) AS address, pg_catalog.count(*) AS connections, pg_catalog.count(*) FILTER (WHERE state = 'active') AS busy FROM pg_catalog.pg_stat_activity WHERE backend_type = 'client backend' AND client_addr IS NOT NULL GROUP BY 1"
  metrics:
    - address:
        usage: LABEL
        description: The client's address
    - connections:
        usage: GAUGE
        description: Connections open from the address
    - busy:
        usage: GAUGE
        description: Connections from the address running a query
cell_database:
  primary: true
  target_databases: ["postgres"]
  query: "SELECT datname, pg_catalog.pg_database_size(datname) AS bytes FROM pg_catalog.pg_database WHERE NOT datistemplate"
  metrics:
    - datname:
        usage: LABEL
        description: The database
    - bytes:
        usage: GAUGE
        description: The database's size in bytes
`
)
