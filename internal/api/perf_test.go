package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"github.com/eigen-hq/eigen-platform/test/apiserver"
	"github.com/eigen-hq/eigen-platform/test/perf"
)

// TestPerformance measures the API as the console asks it, on a cell with
// about what the test cell holds (E-590): how many calls each route makes
// to the cluster, the identity and the rest, how many of them one after the
// other, the size of its answer and its time. It only measures; make perf
// holds the figures against test/perf/limits.json.
func TestPerformance(t *testing.T) {
	dir := os.Getenv("CELL_PERF")
	if dir == "" {
		t.Skip("CELL_PERF is not set (make perf runs this)")
	}
	cfg := apiserver.For(t, "../../deploy/crd")
	cfg.QPS = -1 // as ctrl.GetConfig gives it to the API
	seed(t, cfg)

	w := &waits{}
	counted := rest.CopyConfig(cfg)
	counted.Wrap(func(next http.RoundTripper) http.RoundTripper {
		return roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("watch") != "" {
				return next.RoundTrip(r) // open for hours, nobody waits for it
			}
			defer w.wait("cluster", 3*time.Millisecond)()
			return next.RoundTrip(r)
		})
	})
	identity := w.serve(t, "identity", 10*time.Millisecond, fakeRealm())
	detection := w.serve(t, "other", 20*time.Millisecond, fakeDetection())
	metrics := w.serve(t, "other", 5*time.Millisecond, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"success","data":{"result":[]}}`)
	}))
	pods, err := kubernetes.NewForConfig(counted)
	if err != nil {
		t.Fatal(err)
	}
	boxes := &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	for i := range seedPeople {
		name := fmt.Sprintf("person-%02d", i)
		boxes.boxes[name] = &stalwart.Mailbox{Name: name, Address: name + "@cell.test", Passwords: []stalwart.Password{}}
	}
	mem := &store.Memory{}

	// start is an API that just started, as internal/program/api starts it.
	start := func() *perf.Cell {
		h := newHarness(t)
		s := h.server
		kube, err := Keep(t.Context(), slog.New(slog.DiscardHandler), counted, h.kube.Scheme())
		if err != nil {
			t.Fatal(err)
		}
		s.Kube, s.Pods, s.Now = kube, pods.CoreV1(), nil
		s.Log = slog.New(slog.NewTextHandler(t.Output(), nil))
		s.Identity = &keycloak.Client{BaseURL: identity, HTTP: &http.Client{}}
		s.CrowdSec = &CrowdSec{URL: detection, HTTP: &http.Client{}}
		s.Metrics, s.Catalog, s.Mailboxes, s.DNS = metrics, appcatalog.FS, boxes, fakeDNS{}
		s.Transcripts, s.Notes, s.Usage, s.Actions, s.ContextIndex, s.Attachments, s.Finds, s.Lookups, s.Traffic = mem, mem, mem, mem, mem, mem, mem, mem, mem
		fill, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		if !Filled(fill, kube) {
			t.Fatal("the memory never filled")
		}
		// A cell looks every minute; the pages read what it noted (signInRules).
		if err := s.watchPolicy(fill, new(*unlike)); err != nil {
			t.Fatal(err)
		}
		c := perf.NewCell(h.srv.URL, "admin", 7)
		c.Reset, c.Count = w.reset, w.count
		return c
	}
	reads, err := perf.Reads("../..")
	if err != nil {
		t.Fatal(err)
	}

	// The first answers of an API that just started: nothing is known of the
	// identity and the past days are not counted yet. internal/program/api counts them
	// while it starts; here the page is faster than that. And a stream that
	// opens then tells nothing: what it tells makes the page read again.
	var first []perf.Row
	var c *perf.Cell
	for _, f := range []struct {
		name   string
		routes []string
	}{{"Start page, API just started", reads["/"]}, {"/v0/protection, API just started", []string{"/v0/protection"}}} {
		row := perf.Row{Section: "first", Name: f.name, Got: map[string]float64{}}
		var times []time.Duration
		for range 3 {
			c = start()
			row.Got["kB"] = max(row.Got["kB"], listen(t, c))
			w.reset()
			_, took, slowest, err := c.All(t.Context(), f.routes)
			if err != nil {
				t.Fatal(err)
			}
			times = append(times, took)
			n := w.count()
			for _, k := range []string{"cluster", "identity", "other"} {
				row.Got[k] = max(row.Got[k], n[k])
			}
			if len(f.routes) == 1 {
				row.Got["row"] = min(n["row"], cmp.Or(row.Got["row"], n["row"]))
			} else {
				row.Note = "slowest " + slowest
			}
		}
		perf.Times(&row, times)
		first = append(first, row)
	}

	rows, err := c.Routes(t.Context(), reads, "routes", "pages")
	if err != nil {
		t.Fatal(err)
	}

	// An agent reads an app for the person it works for.
	c.Token, c.Header = agentAtWork(t, cfg)
	row, err := c.Measure(t.Context(), "routes", "/v0/apps/{name}, by an agent for a person", []string{"/v0/apps/app00"})
	if err != nil {
		t.Fatal(err)
	}
	rows = append(rows, row)
	c.Token, c.Header = "admin", nil

	rows = append(rows, perf.Row{Section: "routes", Name: "/v0/events, nothing moves", Got: map[string]float64{"kB": listen(t, c)}})
	if err := perf.Save(filepath.Join(dir, "api.json"), append(first, rows...)); err != nil {
		t.Fatal(err)
	}
}

// agentAtWork starts a task of a seeded agent, in a conversation with a
// seeded person, and returns the token and the headers of its calls.
func agentAtWork(t *testing.T, cfg *rest.Config) (string, http.Header) {
	t.Helper()
	kube, err := client.New(cfg, client.Options{Scheme: newHarness(t).kube.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	var a cellv1.Agent
	if err := kube.Get(t.Context(), client.ObjectKey{Name: "agent-0"}, &a); err != nil {
		t.Fatal(err)
	}
	account := "cell-agent-" + a.Name + "." + string(a.UID)
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "task-running", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec: cellv1.TaskSpec{Kind: "ask", Input: "How is it?", Requester: cellv1.Requester{Kind: "Human", Name: "person-01", ID: "u1"}}}
	if err := kube.Create(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: account, StartedAt: &metav1.Time{Time: time.Now()}}
	if err := kube.Status().Update(t.Context(), task); err != nil {
		t.Fatal(err)
	}
	return "account:" + account, http.Header{TaskHeader: {task.Name}, AttemptHeader: {"0"}}
}

// listen is how many kB the event stream sends in its first half second.
func listen(t *testing.T, c *perf.Cell) float64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/v0/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	told, _ := io.ReadAll(resp.Body) // ends with the context
	if resp.StatusCode != http.StatusOK || ctx.Err() == nil {
		t.Fatalf("the event stream ended: %d %.200s", resp.StatusCode, told)
	}
	return float64(len(told)) / 1024
}

// waits are the calls the API makes to answer: to whom, from when to when.
type waits struct {
	mu  sync.Mutex
	all []waited
}

type waited struct {
	kind     string
	from, to time.Time
}

// wait starts a call that takes at least d, as on a cell: calls one after
// the other then take the time they take there, and calls at once overlap.
func (w *waits) wait(kind string, d time.Duration) func() {
	from := time.Now()
	time.Sleep(d)
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.all = append(w.all, waited{kind, from, time.Now()})
	}
}

func (w *waits) reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.all = nil
}

// count is how many calls went to each, and how many of them at least
// waited for one before them ("row").
func (w *waits) count() map[string]float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[string]float64{"cluster": 0, "identity": 0, "other": 0, "row": 0}
	slices.SortFunc(w.all, func(a, b waited) int { return a.to.Compare(b.to) })
	var end time.Time
	for _, c := range w.all {
		out[c.kind]++
		if !c.from.Before(end) {
			out["row"]++
			end = c.to
		}
	}
	return out
}

func (w *waits) serve(t *testing.T, kind string, d time.Duration, h http.Handler) string {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		defer w.wait(kind, d)()
		h.ServeHTTP(rw, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// How much the seeded cell holds, after the test cell of December 2026.
const (
	seedPeople, seedMachines   = 22, 6
	seedGroups                 = 12
	seedApps, seedChanges      = 20, 1000
	seedTasks, seedAlerts      = 400, 60
	seedBackups, seedDeploys   = 280, 30
	alertsADay, alertKilobytes = 200, 6
)

// fakeRealm answers the identity's admin API for a company.
func fakeRealm() http.Handler {
	var users, groups []map[string]any
	for i := range seedPeople {
		users = append(users, map[string]any{"id": fmt.Sprint("u", i), "username": fmt.Sprintf("person-%02d", i), "firstName": "Person", "lastName": fmt.Sprint("Number ", i), "enabled": true,
			"totp": i%4 > 0})
	}
	for i := range seedMachines {
		users = append(users, map[string]any{"id": fmt.Sprint("a", i), "username": fmt.Sprint("cell-agent-", i), "enabled": true, "attributes": map[string][]string{"cell-machine": {"true"}}})
	}
	for i := range seedGroups {
		groups = append(groups, map[string]any{"id": fmt.Sprint("g", i), "name": fmt.Sprint("team-", i), "subGroupCount": 0})
	}
	groups[0]["name"] = GroupAdmins
	flows := []map[string]any{{"alias": "cell-app"}}
	for i := range seedApps {
		flows = append(flows, map[string]any{"alias": fmt.Sprintf("cell-app%02d", i)})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		path := strings.TrimPrefix(r.URL.Path, "/admin/realms/cell/")
		last := path[strings.LastIndex(path, "/")+1:]
		var v any = []any{}
		switch {
		case last == "token":
			v = map[string]any{"access_token": "t", "expires_in": 3600}
		case path == "":
			v = map[string]any{"passwordPolicy": "length(12)", "adminEventsEnabled": true}
		case path == "users":
			v = users
		case path == "groups":
			v = groups
		case last == "members":
			v = users[:5]
		case path == "users/u1": // whose conversation the agent works in
			v = users[1]
		case path == "users/u1/groups":
			v = groups
		case last == "credentials":
			v = []map[string]any{{"id": "p", "type": "password"}, {"id": "k", "type": "webauthn"}}
		case last == "consents" && len(path) == len("users/u0/consents"): // ten of them use an assistant
			v = []map[string]any{{"clientId": keycloak.AssistantPrefix + "desk", "createdDate": 1000}}
		case path == "clients":
			v = []map[string]any{{"id": "c", "clientId": q.Get("clientId")}}
		case last == "executions":
			v = []map[string]any{
				{"level": 0, "requirement": "CONDITIONAL", "authenticationFlow": true},
				{"level": 1, "requirement": "DISABLED", "providerId": "conditional-user-configured"},
				{"level": 1, "requirement": "REQUIRED", "providerId": "auth-otp-form"},
			}
		case path == "authentication/flows":
			v = flows
		case path == "events" && q.Get("user") != "":
			v = []map[string]any{{"time": time.Now().UnixMilli(), "type": "LOGIN", "userId": q.Get("user")}}
		case path == "events":
			var events []map[string]any
			for i := range 100 {
				events = append(events, map[string]any{"time": time.Now().UnixMilli(), "type": "LOGIN", "userId": fmt.Sprint("u", i%seedPeople), "clientId": q.Get("client")})
			}
			v = events
		}
		writeJSON(w, http.StatusOK, v)
	})
}

// fakeDetection answers with a day's alerts, whichever is asked for.
func fakeDetection() http.Handler {
	ev := map[string]any{"meta": []map[string]string{{"key": "http_path", "value": strings.Repeat("/wp-admin", alertKilobytes*1024/9)}}}
	var alerts []map[string]any
	for i := range alertsADay {
		alerts = append(alerts, map[string]any{"id": i, "scenario": "crowdsecurity/http-probing", "created_at": time.Now().UTC(), "events_count": 10,
			"source": map[string]string{"ip": fmt.Sprint("203.0.113.", i)}, "events": []any{ev}})
	}
	body, err := json.Marshal(alerts)
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/login") {
			writeJSON(w, http.StatusOK, map[string]any{"token": "t", "expire": time.Now().Add(time.Hour)})
			return
		}
		_, _ = w.Write(body)
	})
}

// seed fills the cluster. The API server adds managedFields to each write
// itself, as on a cell. The text is made up from a fixed start, so each run
// seeds the same.
func seed(t *testing.T, cfg *rest.Config) {
	t.Helper()
	begin := time.Now()
	kube, err := client.New(cfg, client.Options{Scheme: newHarness(t).kube.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(588, 1))
	text := func(words int) string {
		var b strings.Builder
		for range words {
			for range 1 + rnd.IntN(3) {
				b.WriteString([]string{"ba", "ke", "lo", "mi", "nu", "ra", "se", "ti", "vo", "wen", "zu", "cha", "for", "gre", "pla"}[rnd.IntN(15)])
			}
			b.WriteByte(' ')
		}
		return b.String()
	}
	digest := func() string {
		return fmt.Sprintf("sha256:%016x%016x%016x%016x", rnd.Uint64(), rnd.Uint64(), rnd.Uint64(), rnd.Uint64())
	}
	ago := func(i int) *metav1.Time { return &metav1.Time{Time: begin.Add(-time.Duration(i) * 40 * time.Minute)} }
	raw := func(v any) *apiextensionsv1.JSON {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return &apiextensionsv1.JSON{Raw: b}
	}
	person := cellv1.Requester{Kind: "Human", Name: "person-01", ID: "u1"}
	ops := cellv1.Requester{Kind: "Agent", Name: "ops"}

	entries, err := (&Server{Catalog: appcatalog.FS}).catalog()
	if err != nil {
		t.Fatal(err)
	}
	before := []client.Object{
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.SystemNamespace}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}},
		ownMailConfig(), mailboxOwners(), sharedMailboxes(),
	}
	var objs []client.Object
	for i := range 3 {
		objs = append(objs, node(fmt.Sprint("m", i+1), i == 0, true, fmt.Sprint("203.0.113.", i+1)))
	}
	for i := range 4 {
		objs = append(objs, &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprint("agent-", i)}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose", "ask"}, Apps: []string{"*"}, Tools: []string{"*"}, Instructions: text(100)}})
	}
	var apps []*cellv1.App
	for i := range seedApps {
		e := entries[i%len(entries)].DeepCopy()
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("app%02d", i)}, Spec: e.Spec}
		a.Spec.Access.Subdomain = a.Name
		a.Status = installed(a.Name, "oidc").Status
		apps = append(apps, a)
		before = append(before, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-" + a.Name}})
		objs = append(objs, a, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + a.Name, Name: a.Name + "-0", Labels: map[string]string{cellv1.LabelApp: a.Name}},
			Spec:   corev1.PodSpec{NodeName: "m1", Containers: []corev1.Container{{Name: "app", Image: "example/app"}}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning}})
	}
	for i := range seedChanges {
		a := apps[i%len(apps)]
		spec := a.Spec.DeepCopy()
		spec.Digests = map[string]cellv1.Digest{spec.Version: cellv1.Digest(digest())}
		c := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-%04d", a.Name, i)},
			Spec:   cellv1.ChangeRequestSpec{App: a.Name, Requester: ops, Reason: text(20), Risk: "low", Approval: cellv1.Approval{Required: true, Decision: "Approved", By: "policy:low-risk", At: ago(i)}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, Message: text(8), StartedAt: ago(i), FinishedAt: ago(i), AppliedAt: ago(i), AppUID: "uid-" + a.Name}}
		switch i % 5 {
		case 0:
			c.Spec.Action, c.Spec.Patch = "install", raw(spec)
		case 1, 2:
			c.Spec.Action, c.Spec.Patch = "update", raw(map[string]any{"version": spec.Version, "digests": spec.Digests})
			c.Status.PreviousSpec = raw(spec)
		case 3:
			c.Spec.Action = "restart"
		case 4:
			c.Spec.Action, c.Spec.Command = "command", &cellv1.ChangeCommand{Argv: []string{"app", "status"}, Effect: "read"}
			c.Status.Output = text(150)
		}
		objs = append(objs, c)
	}
	for i := range seedTasks {
		objs = append(objs, &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("task-%04d", i)},
			Spec: cellv1.TaskSpec{Kind: "diagnose", App: apps[i%len(apps)].Name, Input: text(60), Requester: person},
			Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, StartedAt: ago(i), FinishedAt: ago(i), Result: text(250),
				Answer: &cellv1.TaskAnswer{Summary: text(40), Understood: text(20), Findings: []cellv1.TaskFinding{{Claim: text(15), Status: "confirmed"}, {Claim: text(15), Status: "ruledOut"}}}}})
	}
	for i := range seedAlerts {
		a := apps[i%len(apps)]
		objs = append(objs, &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("alert-%03d", i), Labels: map[string]string{cellv1.LabelApp: a.Name}},
			Spec:   cellv1.AlertSpec{App: a.Name, AppUID: "uid-" + a.Name, Rule: "new-program", Program: "/usr/bin/" + strings.TrimSpace(text(1)), Command: text(12)},
			Status: cellv1.AlertStatus{Count: 3, FirstAt: ago(i), LastAt: ago(i), Verdict: "harmless", Reason: text(25), SortedAt: ago(i)}})
	}
	for i := range seedBackups {
		a := apps[i%len(apps)]
		objs = append(objs, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-nightly-%03d", a.Name, i)}, Spec: cellv1.BackupSpec{App: a.Name, Reason: "nightly"},
			Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, StartedAt: ago(i), CompletedAt: ago(i), VolumesSnapshot: digest(), Claims: []string{"data"}, ClaimsRecorded: true}})
	}
	for i := range seedDeploys {
		a := apps[i%len(apps)]
		objs = append(objs, &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("deploy-%02d", i)}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "image", URL: "example/app"}, Requester: person},
			Status: cellv1.DeployStatus{Stage: "Ready", Summary: text(40), Name: a.Name, App: a.Name, Manifest: raw(a.Spec)}})
	}

	put := func(objs []client.Object) {
		g, ctx := errgroup.WithContext(t.Context())
		g.SetLimit(16)
		for _, o := range objs {
			g.Go(func() error {
				// A create answers without the status it was given.
				with := o.DeepCopyObject().(client.Object)
				if err := kube.Create(ctx, o); err != nil {
					return fmt.Errorf("seeding %T: %w", o, err)
				}
				switch o.(type) {
				case *corev1.Namespace, *corev1.ConfigMap, *cellv1.Agent:
					return nil
				}
				with.SetResourceVersion(o.GetResourceVersion())
				with.SetUID(o.GetUID())
				if err := kube.Status().Update(ctx, with); err != nil {
					return fmt.Errorf("seeding the status of %T %s: %w", o, o.GetName(), err)
				}
				return nil
			})
		}
		if err := g.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	put(before)
	put(objs)
	var list cellv1.ChangeRequestList
	if err := kube.List(t.Context(), &list); err != nil {
		t.Fatal(err)
	}
	size, _ := json.Marshal(list)
	t.Logf("seeded %d objects in %s, the change log is %d kB", len(before)+len(objs), time.Since(begin).Round(time.Second), len(size)/1024)
}
