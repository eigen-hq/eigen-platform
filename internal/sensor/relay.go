package sensor

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Relay takes the hits of both watchers, counts the same hit once per
// flush, and posts them to the platform API with the sensor's key.
type Relay struct {
	API, Key string
	HTTP     *http.Client
	Log      *slog.Logger

	mu      sync.Mutex
	pending map[string]*Hit
	dropped int
	fan     fan
}

// maxPending is the most distinct hits one flush holds: an app that names
// each of its programs anew must not fill the sensor's memory.
const maxPending = 2000

// Found queues h; a connection counts towards fan-out.
func (r *Relay) Found(h Hit) {
	if h.Rule == RuleFanOut && h.Count == 0 {
		r.fan.saw(h)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending == nil {
		r.pending = map[string]*Hit{}
	}
	// What an app runs names its programs and files, so it sets their
	// length: cut them, so no hit outgrows a post.
	for _, f := range []*string{&h.Container, &h.Namespace, &h.Pod, &h.Program, &h.Command, &h.Parent, &h.File, &h.Connection} {
		*f = cut(*f)
	}
	key := h.Rule + "\x00" + h.Container + "\x00" + h.Program + "\x00" + h.File
	if h.Rule == RuleReverseShell {
		// A server's visitors must not hide where else it hands itself to.
		key += fmt.Sprint("\x00", h.Connection, "\x00", h.Answers)
	}
	if p, ok := r.pending[key]; ok {
		p.Count += max(h.Count, 1)
		return
	}
	if len(r.pending) >= maxPending {
		r.dropped++
		return
	}
	h.Count = max(h.Count, 1)
	r.pending[key] = &h
}

// Run posts what is queued every interval until ctx ends. A post that fails
// keeps its hits for the next.
func (r *Relay) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		r.flush(ctx)
	}
}

// flush posts what is queued; the hits the API did not take go back into
// the queue, the ones it took do not.
func (r *Relay) flush(ctx context.Context) {
	for _, h := range r.fan.due(time.Now()) {
		r.Found(h)
	}
	r.mu.Lock()
	hits := make([]Hit, 0, len(r.pending))
	for _, h := range r.pending {
		hits = append(hits, *h)
	}
	dropped := r.dropped
	r.pending, r.dropped = nil, 0
	r.mu.Unlock()
	if dropped > 0 {
		r.Log.Warn("hits dropped: too many different ones at once", "dropped", dropped)
	}
	if len(hits) == 0 {
		return
	}
	if rest, err := r.post(ctx, hits); err != nil {
		r.Log.Warn("posting hits", "error", err, "hits", len(rest))
		for _, h := range rest {
			r.Found(h)
		}
	}
}

// maxField is the longest a hit's text gets; maxBatch the most hits and
// maxBody the most bytes one post carries, below the API's 1 MiB.
const (
	maxField = 512
	maxBatch = 500
	maxBody  = 900 << 10
)

func cut(s string) string {
	if len(s) > maxField {
		return s[:maxField]
	}
	return s
}

// post sends hits in batches the API takes; on an error it answers the hits
// not yet sent.
func (r *Relay) post(ctx context.Context, hits []Hit) ([]Hit, error) {
	for len(hits) > 0 {
		body := []byte{'['}
		n := 0
		for n < len(hits) && n < maxBatch {
			one, err := json.Marshal(hits[n])
			if err != nil {
				return hits, err
			}
			if n > 0 && len(body)+len(one)+2 > maxBody {
				break
			}
			if n > 0 {
				body = append(body, ',')
			}
			body = append(body, one...)
			n++
		}
		body = append(body, ']')
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.API+"/v0/sensor/hits", bytes.NewReader(body))
		if err != nil {
			return hits, err
		}
		req.Header.Set("Authorization", "Bearer "+r.Key)
		req.Header.Set("Content-Type", "application/json")
		resp, err := r.HTTP.Do(req)
		if err != nil {
			return hits, err
		}
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			return hits, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
		}
		hits = hits[n:]
	}
	return nil, nil
}

// falcoEvent is what Falco's http_output posts for each event.
type falcoEvent struct {
	Rule   string         `json:"rule"`
	Time   time.Time      `json:"time"`
	Tags   []string       `json:"tags"`
	Fields map[string]any `json:"output_fields"`
}

// Falco takes Falco's events: the rule is in a tag of ours, cell.<rule>.
func (r *Relay) Falco(w http.ResponseWriter, req *http.Request) {
	var e falcoEvent
	if err := json.NewDecoder(io.LimitReader(req.Body, 1<<20)).Decode(&e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if h, ok := FromFalco(e); ok {
		r.Found(h)
	}
	w.WriteHeader(http.StatusNoContent)
}

// FromFalco is the hit of a Falco event of our rules.
func FromFalco(e falcoEvent) (Hit, bool) {
	str := func(k string) string {
		s, _ := e.Fields[k].(string)
		if s == "<NA>" {
			return ""
		}
		return s
	}
	yes := func(k string) bool { b, ok := e.Fields[k].(bool); return b || !ok }
	h := Hit{Container: str("container.id"), Namespace: str("k8s.ns.name"), Pod: str("k8s.pod.name"),
		Program: cmp.Or(str("proc.exepath"), str("proc.name")), Command: str("proc.cmdline"), Parent: str("proc.pname"), At: e.Time}
	for _, t := range e.Tags {
		if rule, ok := strings.CutPrefix(t, "cell."); ok {
			h.Rule = rule
		}
	}
	switch h.Rule {
	case RuleSecrets:
		h.File = str("fd.name")
	case RuleReverseShell:
		// Its own end, an arrow, the other end.
		_, peer, _ := strings.Cut(str("fd.name"), "->")
		h.Connection = peer
		// By every name it has: a link or a new name in the process list
		// hides none. BusyBox says what it is by how it was called or in its
		// first argument.
		first, _, _ := strings.Cut(strings.TrimSpace(str("proc.args")), " ")
		called := str("proc.exe")
		h.Answers = peer != "" && called != "" && str("proc.exepath") != "" && !yes("proc.is_exe_upper_layer") && !yes("proc.is_exe_from_memfd") &&
			!takesCommands(str("proc.name"), str("proc.exepath"), called, first)
	case RuleFanOut:
		h.Connection = str("fd.sip")
	}
	return h, h.Rule != "" && h.Container != ""
}

// Reattach has every sandbox that runs report to the socket again: a
// sandbox connects once, when it starts, so after the sensor restarted they
// would stay silent (gVisor's remote sink does not reconnect). runscs are
// the installed releases of gVisor, root is containerd's state of runsc.
func Reattach(ctx context.Context, runscs []string, root, config string, log *slog.Logger) {
	for _, runsc := range runscs {
		out, err := exec.CommandContext(ctx, runsc, "--root", root, "list", "-quiet").Output()
		if err != nil {
			log.Warn("listing sandboxes", "runsc", runsc, "error", err)
			continue
		}
		for _, id := range strings.Fields(string(out)) {
			// Containers of a sandbox other than its first are refused: the
			// sandbox's own ID is the one that counts.
			if out, err := exec.CommandContext(ctx, runsc, "--root", root, "trace", "create", "--force", "--config", config, id).CombinedOutput(); err == nil {
				log.Info("sandbox reports again", "sandbox", id)
			} else if !strings.Contains(string(out), "doesn't belong to a sandbox") {
				log.Warn("a sandbox does not report", "sandbox", id, "error", strings.TrimSpace(string(out)))
			}
		}
	}
}

// Runscs are the runsc binaries of the gVisor releases under dir.
func Runscs(dir string) []string {
	found, _ := filepath.Glob(filepath.Join(dir, "*", "runsc")) // only a bad pattern errs
	var out []string
	for _, f := range found {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			out = append(out, f)
		}
	}
	return out
}
