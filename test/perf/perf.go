// Package perf holds what the performance tests share (E-590): the limits,
// how a route is measured, and the report. Run them with make perf.
package perf

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

//go:embed limits.json
var limitsFile []byte

// LimitsPath is where the limits are, for the messages.
const LimitsPath = "test/perf/limits.json"

// limit is what one thing may measure at most, and why.
type limit struct {
	Why string             `json:"why"`
	Max map[string]float64 `json:"max"`
}

// limits are the content of limits.json.
type limits struct {
	// Measures say how each measure is called in the table and in a
	// message, and where to look when it is too high.
	Measures []struct {
		Key, Head, Says, Look string
	} `json:"measures"`
	Sections []struct {
		Key, Title string
		// All holds for everything in the section that has no limit of its own.
		All  limit            `json:"all"`
		Each map[string]limit `json:"each"`
	} `json:"sections"`
}

// Row is what one route, page or file measured, by measure.
type Row struct {
	Section string             `json:"section"`
	Name    string             `json:"name"`
	Got     map[string]float64 `json:"got"`
	// Note says more in the table, such as which route was the slowest.
	Note string `json:"note,omitempty"`
}

// Result is a Row with its limits, for a CI.
type Result struct {
	Row
	Max map[string]float64 `json:"max"`
	OK  bool               `json:"ok"`
}

// Break is one thing over its limit, or without one: what to say about it,
// what was measured and where to look.
type Break struct {
	Name    string `json:"name"`
	Measure string `json:"measure,omitempty"`
	Says    string `json:"says"`
	Look    string `json:"look,omitempty"`
}

// Report is what the whole run measured.
type Report struct {
	At      time.Time `json:"at"`
	OK      bool      `json:"ok"`
	Broken  []Break   `json:"broken"`
	Results []Result  `json:"results"`
}

// Judge holds the rows against the limits.
func Judge(rows []Row) (Report, error) { return judge(limitsFile, rows) }

func judge(file []byte, rows []Row) (Report, error) {
	out := Report{At: time.Now().UTC().Truncate(time.Second), Broken: []Break{}, Results: []Result{}}
	var l limits
	if err := json.Unmarshal(file, &l); err != nil {
		return out, fmt.Errorf("%s: %w", LimitsPath, err)
	}
	for _, sec := range l.Sections {
		seen := map[string]bool{}
		for _, r := range rows {
			if r.Section != sec.Key {
				continue
			}
			seen[r.Name] = true
			own := sec.Each[r.Name]
			res := Result{Row: r, Max: map[string]float64{}, OK: true}
			for _, m := range l.Measures {
				got, ok := r.Got[m.Key]
				if !ok {
					continue
				}
				top, why := own.Max[m.Key], own.Why
				if _, ok := own.Max[m.Key]; !ok {
					if top, ok = sec.All.Max[m.Key]; !ok {
						res.OK = false
						out.Broken = append(out.Broken, Break{Name: r.Name, Measure: m.Says, Says: num(got) + ", and no limit yet", Look: "add one in " + LimitsPath + "."})
						continue
					}
					why = sec.All.Why
				}
				res.Max[m.Key] = top
				if got > top {
					res.OK = false
					says := fmt.Sprintf("%s, at most %s allowed (%s too many). %s", num(got), num(top), num(got-top), why)
					if r.Note != "" {
						says += " Measured: " + r.Note + "."
					}
					out.Broken = append(out.Broken, Break{Name: r.Name, Measure: m.Says, Says: says, Look: m.Look})
				}
			}
			out.Results = append(out.Results, res)
		}
		// A limit nothing is held against protects nothing.
		for _, name := range slices.Sorted(maps.Keys(sec.Each)) {
			if len(seen) > 0 && !seen[name] {
				out.Broken = append(out.Broken, Break{Name: name, Says: "has a limit in " + LimitsPath + " but was not measured. Was it renamed?"})
			}
		}
	}
	if len(out.Results) != len(rows) || len(rows) == 0 {
		out.Broken = append(out.Broken, Break{Name: "the run", Says: fmt.Sprintf("%d of %d measurements belong to a section of %s.", len(out.Results), len(rows), LimitsPath)})
	}
	out.OK = len(out.Broken) == 0
	return out, nil
}

// num is a figure without digits nobody reads.
func num(f float64) string {
	if f >= 10 || f == float64(int(f)) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.1f", f)
}

// Print writes the report as a table per section, then what is broken.
func (r Report) Print(w io.Writer) error {
	var l limits
	if err := json.Unmarshal(limitsFile, &l); err != nil {
		return err
	}
	for _, sec := range l.Sections {
		rows := slices.DeleteFunc(slices.Clone(r.Results), func(x Result) bool { return x.Section != sec.Key })
		if len(rows) == 0 {
			continue
		}
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		head := []string{sec.Title}
		var keys []string
		for _, m := range l.Measures {
			if slices.ContainsFunc(rows, func(x Result) bool { _, ok := x.Got[m.Key]; return ok }) {
				keys, head = append(keys, m.Key), append(head, m.Head)
			}
		}
		_, _ = fmt.Fprintln(tw, "\n"+strings.Join(head, "\t")+"\t")
		for _, x := range rows {
			line := []string{x.Name}
			for _, k := range keys {
				got, ok := x.Got[k]
				top, has := x.Max[k]
				switch {
				case !ok:
					line = append(line, "-")
				case !has:
					line = append(line, num(got)+" / ?")
				case got > top:
					line = append(line, num(got)+" / "+num(top)+" !")
				default:
					line = append(line, num(got)+" / "+num(top))
				}
			}
			verdict := "ok"
			if !x.OK {
				verdict = "OVER"
			}
			_, _ = fmt.Fprintln(tw, strings.Join(append(line, strings.TrimSpace(verdict+"  "+x.Note)), "\t"))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintln(w, "\nEach figure: measured / at most.")
	if r.OK {
		_, _ = fmt.Fprintf(w, "Everything is within its limits (%s).\n", LimitsPath)
		return nil
	}
	// By measure, so one cause that shows on many routes is told once; in
	// the order of the limits, where a cause comes before what it leads to.
	told := map[string]bool{}
	tell := func(measure, title, look string) {
		for _, b := range r.Broken {
			if b.Measure != measure {
				continue
			}
			if !told[measure] {
				told[measure] = true
				_, _ = fmt.Fprintf(w, "\n%s. Look at: %s\n", title, look)
			}
			_, _ = fmt.Fprintf(w, "  %s: %s\n", b.Name, b.Says)
		}
	}
	for _, m := range l.Measures {
		tell(m.Says, "Too many "+m.Says, m.Look)
	}
	tell("", "The limits do not fit what was measured", LimitsPath+".")
	_, _ = fmt.Fprintf(w, "\n%d over the limit.\n", len(r.Broken))
	return nil
}

// Save writes rows or a report as JSON.
func Save(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Pages are the console's pages whose reads are measured, by the name the
// report gives them.
var Pages = []struct{ Name, Path string }{
	{"Start", "/"}, {"Apps", "/apps"}, {"Changes", "/changes"}, {"Security", "/security"}, {"Team", "/team"}, {"Map", "/map"},
}

// frame is what the console itself reads around every page (App.svelte).
var frame = []string{"/v0/apps", "/v0/tasks", "/v0/health", "/v0/inbox", "/v0/learning", "/v0/hosting"}

// Reads are the routes each of Pages asks for, as the console lists them
// (console/src/lib/api/reads.ts), with those of its frame.
func Reads(root string) (map[string][]string, error) {
	b, err := os.ReadFile(filepath.Join(root, "console/src/lib/api/reads.ts"))
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, m := range regexp.MustCompile(`(?m)^  "(/[^"]*)": (\[.*\]),$`).FindAllSubmatch(b, -1) {
		var routes []string
		if err := json.Unmarshal(m[2], &routes); err != nil {
			return nil, fmt.Errorf("reads.ts, page %s: %w", m[1], err)
		}
		for _, f := range frame {
			if !slices.Contains(routes, f) {
				routes = append(routes, f)
			}
		}
		out[string(m[1])] = routes
	}
	for _, p := range Pages {
		if out[p.Path] == nil {
			return nil, fmt.Errorf("reads.ts has no reads of page %s", p.Path)
		}
	}
	return out, nil
}

// Cell is the API that is measured.
type Cell struct {
	// Base is its address, Token what it is asked with.
	Base, Token string
	// Header is what each call carries besides, as an agent's does.
	Header http.Header
	// Runs is how often each thing is measured.
	Runs int
	// Pause is the wait per request, so a live cell's limit of calls
	// (E-437) is not reached.
	Pause time.Duration
	// Reset starts counting the calls the API makes itself, Count is what
	// it counted since; nil on a live cell.
	Reset func()
	Count func() map[string]float64

	http *http.Client
	// tags are what the last answer of each route is known by.
	tags sync.Map
}

// NewCell is the API at base.
func NewCell(base, token string, runs int) *Cell {
	// DisableCompression: the size counted is the one on the wire.
	return &Cell{Base: strings.TrimSuffix(base, "/"), Token: token, Runs: runs, http: &http.Client{Timeout: time.Minute,
		// A redirect could carry the token elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{DisableCompression: true, MaxIdleConnsPerHost: 100, ForceAttemptHTTP2: true, Proxy: http.ProxyFromEnvironment}}}
}

// Get reads one route as the console does and returns the kB on the wire
// and the time to the last byte. Only GET exists here, so a run changes
// nothing. Anything but 200 is an error: a route that fails is fast.
func (c *Cell) Get(ctx context.Context, route string) (kB float64, took time.Duration, err error) {
	return c.get(ctx, route, "")
}

// Again is how many kB routes take together when they are asked again and
// nothing changed since: who has an answer gets it once (E-1230).
func (c *Cell) Again(ctx context.Context, routes []string) (kB float64, err error) {
	for _, r := range routes {
		tag, _ := c.tags.Load(r)
		known, _ := tag.(string)
		n, _, err := c.get(ctx, r, known)
		if err != nil {
			return 0, err
		}
		kB += n
	}
	return kB, nil
}

func (c *Cell) get(ctx context.Context, route, known string) (kB float64, took time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+route, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("GET %s: the address is not one", route)
	}
	maps.Copy(req.Header, c.Header)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept-Encoding", "gzip")
	if known != "" {
		req.Header.Set("If-None-Match", known)
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("GET %s: %s", route, c.nameless(err))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	took = time.Since(start)
	if err != nil {
		return 0, took, fmt.Errorf("GET %s: %s", route, c.nameless(err))
	}
	if known != "" && resp.StatusCode == http.StatusNotModified {
		return 0, took, nil
	}
	c.tags.Store(route, resp.Header.Get("ETag"))
	if resp.StatusCode != http.StatusOK {
		return 0, took, fmt.Errorf("GET %s answered %d: %.300s", route, resp.StatusCode, body)
	}
	return float64(len(body)) / 1024, took, nil
}

// nameless is why a request failed, without the cell's address: what a run
// prints may end up in a CI's log.
func (c *Cell) nameless(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	var op *net.OpError
	if errors.As(err, &op) {
		err = op.Err
	}
	text := err.Error()
	if b, err := url.Parse(c.Base); err == nil && b.Hostname() != "" {
		text = strings.ReplaceAll(text, b.Hostname(), "the cell")
	}
	return text
}

// All asks for routes at the same moment, as a page does that opens. took
// is the time to the last answer, slowest the route that gave it.
func (c *Cell) All(ctx context.Context, routes []string) (kB float64, took time.Duration, slowest string, err error) {
	type answer struct {
		kB   float64
		took time.Duration
		err  error
	}
	got := make([]answer, len(routes))
	var wg sync.WaitGroup
	for i, r := range routes {
		wg.Go(func() { got[i].kB, got[i].took, got[i].err = c.Get(ctx, r) })
	}
	wg.Wait()
	for i, a := range got {
		if a.err != nil {
			return 0, 0, "", a.err
		}
		kB += a.kB
		if a.took > took {
			took, slowest = a.took, routes[i]
		}
	}
	return kB, took, slowest, nil
}

// Measure asks for routes together, once unmeasured and then Runs times,
// and keeps the median and the slowest time and the highest of the rest. Of
// the calls in a row it keeps the fewest: calls made at once may miss each
// other on a busy machine, calls in a row are so every time.
func (c *Cell) Measure(ctx context.Context, section, name string, routes []string) (Row, error) {
	row := Row{Section: section, Name: name, Got: map[string]float64{}}
	var times []time.Duration
	last := map[string]int{}
	for i := range c.Runs + 1 {
		if c.Reset != nil {
			c.Reset()
		}
		kB, took, slowest, err := c.All(ctx, routes)
		if err != nil {
			return row, err
		}
		time.Sleep(c.Pause * time.Duration(len(routes)))
		if i == 0 {
			continue
		}
		times = append(times, took)
		last[slowest]++
		row.Got["kB"] = max(row.Got["kB"], kB)
		if c.Count != nil {
			for k, n := range c.Count() {
				had, again := row.Got[k]
				switch {
				case !again:
				case k == "row":
					n = min(n, had)
				default:
					n = max(n, had)
				}
				row.Got[k] = n
			}
		}
	}
	Times(&row, times)
	kB, err := c.Again(ctx, routes)
	if err != nil {
		return row, err
	}
	row.Got["again"] = kB
	if len(routes) > 1 {
		delete(row.Got, "row") // of routes asked at once, the routes' own say it
		row.Note = "slowest " + slices.MaxFunc(slices.Sorted(maps.Keys(last)), func(a, b string) int { return cmp.Compare(last[a], last[b]) })
	}
	return row, nil
}

// Times puts the median and the slowest of times into row, in ms.
func Times(row *Row, times []time.Duration) {
	slices.Sort(times)
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	row.Got["median"], row.Got["slowest"] = ms(times[len(times)/2]), ms(times[len(times)-1])
}

// Routes measures every route of reads by itself, then each page's all at
// once. The pages go to section pages, the routes to section routes.
func (c *Cell) Routes(ctx context.Context, reads map[string][]string, routes, pages string) ([]Row, error) {
	all := map[string]bool{}
	for _, p := range Pages {
		for _, r := range reads[p.Path] {
			all[r] = true
		}
	}
	var out []Row
	for _, r := range slices.Sorted(maps.Keys(all)) {
		row, err := c.Measure(ctx, routes, r, []string{r})
		if err != nil {
			return out, err
		}
		out = append(out, row)
	}
	for _, p := range Pages {
		row, err := c.Measure(ctx, pages, p.Name+" page", reads[p.Path])
		if err != nil {
			return out, err
		}
		out = append(out, row)
	}
	return out, nil
}
