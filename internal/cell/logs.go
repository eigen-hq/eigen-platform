package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// LogsURL is the cell's log store (E-317): VictoriaLogs with the apps'
// container logs and the DNS's (E-512), asked in LogsQL. This file is the one place that speaks
// to it.
const LogsURL = "http://cell-logs.cell-system.svc.cluster.local:9428"

// CountLogs counts the log lines of the pods in namespace in [start, end)
// that hold the phrase text in any field of their own, or all of them when
// text is empty, from the log store at base (LogsURL if empty). Any field:
// the collector splits a JSON line into its fields, and an app may write
// the words of an error into "error" rather than its message. Of its own:
// the fields the collector adds (pod, container, namespace, machine,
// stream, time) are dropped first, or a text in the app's name would match
// every line. The namespace is the log stream's, which the collector sets
// from the pod; a JSON line that names the collector's namespace field
// overrides it, so such a line can count for another app (E-317). The
// text is quoted as a LogsQL string, whose escapes are Go's: nothing in it
// is read as a query.
func CountLogs(ctx context.Context, base, namespace, text string, start, end time.Time) (int64, error) {
	if base == "" {
		base = LogsURL
	}
	q := "_stream:{kubernetes.pod_namespace=" + strconv.Quote(namespace) + "}"
	if text != "" {
		q += " | delete kubernetes.*, _stream, _stream_id, _time, output_stream | filter *:" + strconv.Quote(text)
	}
	res, err := queryStore(ctx, "log", base, "/select/logsql/stats_query", url.Values{
		"query": {q + " | stats count() lines"},
		"start": {start.UTC().Format(time.RFC3339Nano)}, "end": {end.UTC().Format(time.RFC3339Nano)}, "time": {end.UTC().Format(time.RFC3339Nano)},
	})
	if err != nil {
		return 0, err
	}
	if len(res) == 0 {
		return 0, nil
	}
	_, v, ok := Sample(res[0].Value)
	if !ok {
		return 0, fmt.Errorf("the log store answered no count: %v", res[0].Value)
	}
	return int64(v), nil
}

// LogLine is a line of the log store: when the machine wrote it, and its
// text.
type LogLine struct {
	Time time.Time `json:"_time"`
	Msg  string    `json:"_msg"`
}

// DNSLinesMax is the most lines DNSLines gives at once.
const DNSLinesMax = 100000

// DNSLines are the lines the cell's DNS (k3s's CoreDNS in kube-system)
// wrote after start and up to end that name an outside lookup, cell-out or
// cell-shut (E-512), oldest first, at most DNSLinesMax, from the log store
// at base (LogsURL if empty). The collector keeps CoreDNS's log for this
// alone, so the API reads no pod in kube-system.
func DNSLines(ctx context.Context, base string, start, end time.Time) ([]LogLine, error) {
	return logLines(ctx, base, `_stream:{kubernetes.pod_namespace="kube-system"} kubernetes.container_name:=coredns ("cell-out" or "cell-shut")`, start, end)
}

// MailLines are the lines the cell's mail server wrote after start and up
// to end about mail handed in, bounces and incoming mail (stalwart.Events,
// E-541, E-566), oldest first, at most DNSLinesMax.
func MailLines(ctx context.Context, base string, start, end time.Time) ([]LogLine, error) {
	return logLines(ctx, base, `_stream:{kubernetes.pod_namespace="cell-system"} kubernetes.container_name:=stalwart ("queue.authenticated-message-queued" or "queue.dsn-queued" or "queue.message-queued" or "message-ingest.ham" or "message-ingest.spam")`, start, end)
}

// logLines are the lines query selects after start and up to end, oldest
// first, at most DNSLinesMax. The query is the platform's own.
func logLines(ctx context.Context, base, query string, start, end time.Time) ([]LogLine, error) {
	if base == "" {
		base = LogsURL
	}
	q := url.Values{
		"query": {query + " | fields _time, _msg | sort by (_time)"},
		"start": {start.Add(time.Nanosecond).UTC().Format(time.RFC3339Nano)}, "end": {end.UTC().Format(time.RFC3339Nano)},
		"limit": {strconv.Itoa(DNSLinesMax)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/select/logsql/query?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return nil, fmt.Errorf("the log store answered %d: %s", res.StatusCode, body)
	}
	var out []LogLine
	d := json.NewDecoder(io.LimitReader(res.Body, 64<<20))
	for d.More() {
		var l LogLine
		if err := d.Decode(&l); err != nil {
			return nil, fmt.Errorf("the log store's lines: %w", err)
		}
		out = append(out, l)
	}
	return out, nil
}

// LogCount is how many lines held one combination of the values a count
// was taken by.
type LogCount struct {
	By map[string]string
	N  int64
}

// countLogsBy counts the lines query selects in [start, end) by the fields
// named, from the log store at base (LogsURL if empty). The query and
// fields are the platform's own, never words of a person or an app.
func countLogsBy(ctx context.Context, base, query string, by []string, start, end time.Time) ([]LogCount, error) {
	if base == "" {
		base = LogsURL
	}
	res, err := queryStore(ctx, "log", base, "/select/logsql/stats_query", url.Values{
		"query": {query + " | stats by (" + strings.Join(by, ", ") + ") count() lines"},
		"start": {start.UTC().Format(time.RFC3339Nano)}, "end": {end.UTC().Format(time.RFC3339Nano)}, "time": {end.UTC().Format(time.RFC3339Nano)},
	})
	if err != nil {
		return nil, err
	}
	out := make([]LogCount, 0, len(res))
	for _, r := range res {
		_, v, ok := Sample(r.Value)
		if !ok {
			return nil, fmt.Errorf("the log store answered no count: %v", r.Value)
		}
		delete(r.Metric, "__name__")
		out = append(out, LogCount{By: r.Metric, N: int64(v)})
	}
	return out, nil
}

// IngressCalls counts the ingress's (Traefik's) access log lines in
// [start, end) by the client's address (ClientHost) and the route
// (RouterName) (E-530). The ingress logs those two fields alone: no path,
// query, header or user.
func IngressCalls(ctx context.Context, base string, start, end time.Time) ([]LogCount, error) {
	return countLogsBy(ctx, base, `_stream:{kubernetes.pod_namespace="kube-system"} kubernetes.container_name:=traefik RouterName:*`,
		[]string{"ClientHost", "RouterName"}, start, end)
}

// ToolCalls counts the MCP gateway's access log lines of tool calls in
// [start, end) by the app (mcp.target), the person whose token called it
// (cell.user) and the client that holds the token (cell.client), a
// person's assistant or an app acting for them (E-530). Calls through the
// API's listener carry no token, so no person: agents' calls are the API's
// own record.
func ToolCalls(ctx context.Context, base string, start, end time.Time) ([]LogCount, error) {
	return countLogsBy(ctx, base, `_stream:{kubernetes.pod_namespace="cell-system"} kubernetes.container_name:=gateway mcp.method.name:="tools/call" cell.user:*`,
		[]string{"mcp.target", "cell.user", "cell.client"}, start, end)
}
