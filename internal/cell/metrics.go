package cell

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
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

// storeClient asks the metrics store and the log store. Each ends a question
// by itself after 30 seconds: whoever still waits then waits for a store that
// hangs, and with them the page or the pass that asked (E-1244).
var storeClient = &http.Client{Timeout: 30 * time.Second}

// queryStore asks a store that answers like the Prometheus query API.
func queryStore(ctx context.Context, store, base, path string, params url.Values) ([]Series, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := storeClient.Do(req)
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

// unusedImages is what UnusedImages counted per machine, written to the store
// by the operator's health check every minute.
const unusedImages = "cell_disk_unused_images_bytes"

// diskPace asks for how many bytes a second each machine's fullest filesystem
// grows, as pace works it out of what it holds, for machines measured for so
// many hours of known at least: a shorter history says nothing of a day's
// rhythm. Images nothing uses are left out, since the machine removes them
// itself (E-104); one whose images are not measured that long grows by all it
// writes.
func diskPace(pace func(holds string) string, known string, hours int) string {
	const used = "max by (node) (" + FilesystemUsed + ")"
	of := func(holds, since string) string {
		return fmt.Sprintf("(%s and on (node) (time() - min by (node) (tfirst_over_time(%s[%s])) > %d))", pace(holds), since, known, hours*3600)
	}
	return of("("+used+" - on (node) max by (node) ("+unusedImages+"))", unusedImages) + " or on (node) " + of(used, FilesystemUsed)
}

// steepness is the pace over a window such as 6h or 24h.
func steepness(window string) func(string) string {
	return func(holds string) string { return fmt.Sprintf("deriv(%s[%s:5m])", holds, window) }
}

// usualDay is what the filesystem grows by on the middle one of the last seven
// days, each against the same hour of the day before: a burst, and one large
// write however long ago, are single days and move it by nothing.
func usualDay(holds string) string {
	return fmt.Sprintf("median_over_time((%s - (%s offset 1d))[7d:1h]) / 86400", holds, holds)
}

// imageOnDisk is what an image takes on disk for each byte of its packed
// size, the one the kubelet tells: the packed layers stay and the unpacked
// ones come on top. Measured on a machine that removed 35 images: 3.6.
const imageOnDisk = 3.5

// UnusedImages is about how many bytes the images on machine n take that none
// of pods uses. The kubelet removes them past its line or after a week.
func UnusedImages(n *corev1.Node, pods []corev1.Pod) int64 {
	digest := func(ref string) string {
		if _, d, ok := strings.Cut(ref, "@"); ok {
			return d
		}
		return ref
	}
	used := map[string]bool{}
	for _, p := range pods {
		if p.Spec.NodeName != n.Name {
			continue
		}
		for _, c := range slices.Concat(p.Spec.InitContainers, p.Spec.Containers) {
			used[digest(c.Image)] = true
		}
		for _, c := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses, p.Status.EphemeralContainerStatuses) {
			used[digest(c.ImageID)], used[digest(c.Image)] = true, true
		}
	}
	var packed int64
	for _, img := range n.Status.Images {
		if !slices.ContainsFunc(img.Names, func(name string) bool { return used[digest(name)] }) {
			packed += img.SizeBytes
		}
	}
	return int64(imageOnDisk * float64(packed))
}

// RecordUnusedImages writes what UnusedImages counts to the store at base
// (MetricsURL if empty), which has no other source for it.
func RecordUnusedImages(ctx context.Context, base string, nodes []corev1.Node, pods []corev1.Pod) error {
	var body strings.Builder
	for i := range nodes {
		fmt.Fprintf(&body, "%s{node=%q} %d\n", unusedImages, nodes[i].Name, UnusedImages(&nodes[i], pods))
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second) // the checks wait for it
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cmp.Or(base, MetricsURL)+"/api/v1/import/prometheus", strings.NewReader(body.String()))
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 300 {
		return fmt.Errorf("the metrics store answered %d", res.StatusCode)
	}
	return nil
}

// DiskImages is what UnusedImages last counted on each machine, by machine;
// empty where nobody counted within ten minutes.
func DiskImages(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error)) (map[string]int64, error) {
	return byNode(ctx, query, "max by (node) (last_over_time("+unusedImages+"[10m]))")
}

// diskKept asks for how many bytes of each machine's disk its file system keeps
// for the system alone, a twentieth by default on ext4 (E-1826). What is more
// than a tenth is no such reserve: the collector then writes to another disk.
const diskKept = "((" + diskFree + " - on (node) max by (node) (last_over_time(cell_disk_usable_bytes[10m]))) > 0)" +
	" <= on (node) (0.1 * max by (node) (" + FilesystemSize + " and on (node, device) topk by (node) (1, " + FilesystemUsed + ")))"

// DiskKept is how many bytes of what Longhorn and the kubelet call free on each
// machine's disk no program may use, by machine; a machine nobody measured is
// left out.
func DiskKept(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error)) (map[string]int64, error) {
	return byNode(ctx, query, diskKept)
}

func byNode(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error), promql string) (map[string]int64, error) {
	list, err := query(ctx, promql)
	out := map[string]int64{}
	for _, s := range list {
		if _, v, ok := Sample(s.Value); ok {
			out[s.Metric["node"]] = int64(v)
		}
	}
	return out, err
}

// diskSoon is within how many days a disk has to be full by what it writes
// now for its usual growth not to count.
const diskSoon = 2

// diskRoom is how many bytes each machine's fullest filesystem has left, with
// those of the images nothing uses.
const diskRoom = "((" + diskFree + " + on (node) max by (node) (" + unusedImages + ")) or on (node) " + diskFree + ")"

// diskFree asks the filesystem that holds the most, the one diskPace follows. A
// machine has others: the boot partition has 0.2 GB left for good, and a volume
// of an app may be larger than the disk it lies on (E-1254).
const diskFree = "max by (node) ((" + FilesystemSize + " - on (node, device) " + FilesystemUsed + ") and on (node, device) topk by (node) (1, " + FilesystemUsed + "))"

// DiskGrowth is how many bytes a day each machine's disk grows, by machine
// (E-266), without images nothing uses: the lower of the last 6 and 24 hours,
// so neither one large write a day ago nor a burst of the last hours reads as
// a trend. Busy days are no trend either (E-1467, E-1253): what the disk grows
// by on a usual day of the last week counts where that is lower, unless the
// disk would be full within diskSoon days as it goes now.
func DiskGrowth(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error)) (map[string]float64, error) {
	const day = 86400
	// One question for all of it, each part told by its label.
	part := func(name, promql string) string { return fmt.Sprintf("label_set(%s, %q, %q)", promql, "part", name) }
	list, err := query(ctx, "union("+strings.Join([]string{
		part("long", diskPace(steepness("24h"), "24h", 12)),
		part("short", diskPace(steepness("6h"), "24h", 12)),
		part("usual", diskPace(usualDay, "7d", 4*24)),
		part("room", diskRoom),
	}, ", ")+")")
	if err != nil {
		return nil, err
	}
	read := map[string]map[string]float64{"long": {}, "short": {}, "usual": {}, "room": {}}
	for _, s := range list {
		if _, v, ok := Sample(s.Value); ok && read[s.Metric["part"]] != nil {
			read[s.Metric["part"]][s.Metric["node"]] = v
		}
	}
	out := map[string]float64{}
	for node, v := range read["long"] {
		if w, ok := read["short"][node]; ok {
			now := min(v, w)
			room, known := read["room"][node]
			if u, ok := read["usual"][node]; ok && (!known || room > diskSoon*day*now) {
				now = min(now, u)
			}
			out[node] = now * day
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
