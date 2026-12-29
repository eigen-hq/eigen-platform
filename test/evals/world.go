package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
	restfake "k8s.io/client-go/rest/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/agent"
	cellapi "github.com/eigen-hq/eigen-platform/internal/api"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"github.com/eigen-hq/eigen-platform/test/apps"
)

// World is a small company's cell before a scenario changes it: seven
// healthy apps on one machine, seven people in three departments, last
// night's backups. The API over it is the real one, so the agent meets the
// same answers and refusals as on a cell; only the cluster, the identity
// and the measurements are made up. No operator runs: what the agent
// changes is recorded, not carried out.
type World struct {
	Now      time.Time
	Apps     map[string]*cellv1.App
	Pods     map[string]*corev1.Pod
	Logs     map[string]string // by app
	Before   map[string]string // the log of the previous run, by app
	Backups  []*cellv1.Backup
	Events   []*corev1.Event
	Findings []health.Finding
	// Memory is what an app used over the last week: at 0 a week ago, at 1
	// now, in MiB.
	Memory map[string]func(at float64) float64

	People *people
	Kube   client.WithWatch
	Items  *store.Memory
	api    *httptest.Server
	token  *httptest.Server
	stats  *httptest.Server
	agent  *agent.Agent
	alert  *cellv1.Alert
	night  time.Time // when the last backups ran
	// blind: the measurements answer nothing, as when their store is down.
	blind bool
	by    string // who asks
}

// running are the apps of the company and the memory each uses, in MiB.
var running = map[string]float64{"bookstack": 210, "forgejo": 330, "nextcloud": 620, "vikunja": 90, "umami": 240, "uptime-kuma": 130, "hedgedoc": 170}

func newWorld() (*World, error) {
	now := time.Now().UTC().Truncate(time.Second)
	w := &World{Now: now, Apps: map[string]*cellv1.App{}, Pods: map[string]*corev1.Pod{}, Logs: map[string]string{}, Before: map[string]string{},
		Memory: map[string]func(float64) float64{}, People: newPeople(now), Items: &store.Memory{}, by: asker}
	night := now.Add(-time.Duration(now.Hour()+22) * time.Hour)
	if now.Hour() >= 3 {
		night = time.Date(now.Year(), now.Month(), now.Day(), 2, 10, 0, 0, time.UTC)
	}
	w.night = night
	for name, mib := range running {
		if err := w.install(name, name, mib); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// offered is the catalog of this company: ours, and the wiki, the task board
// and the pads the scenarios speak of.
var offered = func() fstest.MapFS {
	out := fstest.MapFS{}
	add := func(from fs.FS, pattern string) {
		files, err := fs.Glob(from, pattern)
		if err != nil {
			panic(err)
		}
		for _, f := range files {
			raw, err := fs.ReadFile(from, f)
			if err != nil {
				panic(err)
			}
			out[f] = &fstest.MapFile{Data: raw}
		}
	}
	for _, app := range []string{"bookstack", "etherpad", "hedgedoc", "memos", "vikunja"} {
		add(apps.FS, app+"/manifest.yaml")
	}
	add(appcatalog.FS, "*/manifest.yaml")
	return out
}()

// install puts the catalog's entry into the cell as app name, healthy for
// days and using mib MiB of memory.
func (w *World) install(entry, name string, mib float64) error {
	raw, err := offered.ReadFile(entry + "/manifest.yaml")
	if err != nil {
		return err
	}
	a := &cellv1.App{}
	if err := yaml.Unmarshal(raw, a); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	a.Name = name
	a.Spec.Access.Subdomain = name
	a.CreationTimestamp = metav1.NewTime(w.Now.AddDate(0, -4, 0))
	a.Status = cellv1.AppStatus{Phase: cellv1.PhaseReady, Version: a.Spec.Version, URL: "https://" + a.Spec.Access.Subdomain + ".brightside.example",
		LastBackup: &cellv1.LastBackup{Name: name + "-nightly", At: metav1.NewTime(w.night)},
		Conditions: []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Healthy", Message: "the app answers", LastTransitionTime: metav1.NewTime(w.Now.Add(-90 * time.Hour))}}}
	w.Apps[name] = a
	w.Pods[name] = &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + name, Name: name + "-7d9c5b8f6-x2v4k", Labels: map[string]string{cellv1.LabelApp: name}, CreationTimestamp: metav1.NewTime(w.Now.Add(-90 * time.Hour))},
		Spec: corev1.PodSpec{NodeName: "cell-1", Containers: []corev1.Container{{Name: name, Image: name + ":" + a.Spec.Version,
			Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(fmt.Sprint(int(mib), "Mi"))},
				Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, StartTime: &metav1.Time{Time: w.Now.Add(-90 * time.Hour)},
			Conditions:        []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}},
			ContainerStatuses: []corev1.ContainerStatus{{Name: name, Ready: true, Started: new(true), State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(w.Now.Add(-90 * time.Hour))}}}}}}
	w.Logs[name] = w.Now.Add(-2*time.Hour).Format(time.RFC3339) + " started, listening\n" + w.Now.Add(-3*time.Minute).Format(time.RFC3339) + " GET / 200\n"
	w.Memory[name] = func(float64) float64 { return mib }
	w.Backups = append(w.Backups, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: name + "-nightly", CreationTimestamp: metav1.NewTime(w.night)}, Spec: cellv1.BackupSpec{App: name, Reason: "nightly"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, StartedAt: &metav1.Time{Time: w.night}, CompletedAt: &metav1.Time{Time: w.night.Add(4 * time.Minute)}, VolumesSnapshot: "4be1c09a", ClaimsRecorded: true, Keys: true}})
	return nil
}

// needsAttention makes the operator see that app does not run.
func (w *World) needsAttention(app, message string) {
	st := &w.Apps[app].Status
	st.Phase = cellv1.PhaseNeedsAttention
	st.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionFalse, Reason: "Unhealthy", Message: message, LastTransitionTime: metav1.NewTime(w.Now.Add(-25 * time.Minute))}}
}

// crashes puts app's container in a crash loop that ended with reason and
// exit code.
func (w *World) crashes(app, reason string, code int32) {
	p := w.Pods[app]
	p.Status.Conditions[0].Status = corev1.ConditionFalse
	ended := corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: reason, ExitCode: code, StartedAt: metav1.NewTime(w.Now.Add(-4 * time.Minute)), FinishedAt: metav1.NewTime(w.Now.Add(-3 * time.Minute))}}
	p.Status.ContainerStatuses[0] = corev1.ContainerStatus{Name: app, RestartCount: 7, LastTerminationState: ended, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff", Message: "back-off 5m0s restarting failed container"}}}
	w.Events = append(w.Events, &corev1.Event{ObjectMeta: metav1.ObjectMeta{Namespace: p.Namespace, Name: app + "-backoff"}, InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: p.Namespace, Name: p.Name},
		Type: "Warning", Reason: "BackOff", Message: "Back-off restarting failed container", Count: 24, LastTimestamp: metav1.NewTime(w.Now.Add(-2 * time.Minute))})
}

// start serves the world's API and makes its agent on model m, the one of
// deploy/base/agent.yaml that takes tasks of kind.
func (w *World) start(m *agent.Model, kind string) error {
	scheme := runtime.NewScheme()
	if err := errors.Join(clientgoscheme.AddToScheme(scheme), cellv1.AddToScheme(scheme)); err != nil {
		return err
	}
	state := health.StateOK
	if slices.ContainsFunc(w.Findings, func(f health.Finding) bool { return f.Severity == health.Fail && f.Confirmed }) {
		state = health.StateDegraded
	}
	checked, err := json.Marshal(health.Status{State: state, Checked: w.Now, Findings: w.Findings})
	if err != nil {
		return err
	}
	// The company knows what the model it uses costs, whichever the run uses.
	models, err := json.Marshal(map[string]any{"configured": true, "model": "provider/" + m.Name, "providers": []map[string]any{{"name": "provider", "provider": "openai", "baseUrl": "https://models.brightside.example/v1", "model": m.Name}}})
	if err != nil {
		return err
	}
	prices, err := json.Marshal(map[string]any{"currency": "USD", "prices": map[string]any{m.Name: map[string]any{"input": 1, "output": 5}}})
	if err != nil {
		return err
	}
	config := func(name string, data map[string]string) client.Object {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	objs := []client.Object{
		config(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: string(models)}),
		config(cell.Budget, map[string]string{cell.BudgetKey: string(prices)}),
		config("cell-config", map[string]string{"domain": "brightside.example"}),
		config(cell.WebAccess, map[string]string{"enabled": "false"}),
		config(cell.Devices, map[string]string{cell.DevicesKey: "true"}),
		config(health.ConfigMap, map[string]string{health.Key: string(checked)}),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cell-1", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}, CreationTimestamp: metav1.NewTime(w.Now.AddDate(0, -4, 0))},
			Status: corev1.NodeStatus{Capacity: room("8", "32Gi"), Allocatable: room("8", "31Gi"), Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
				NodeInfo: corev1.NodeSystemInfo{OSImage: "Ubuntu 24.04.5 LTS", KubeletVersion: "v1.37.2+k3s1"}}},
	}
	raw, err := os.ReadFile(filepath.Join(root(), "deploy/base/agent.yaml"))
	if err != nil {
		return err
	}
	account := ""
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		a := &cellv1.Agent{}
		if err := yaml.Unmarshal([]byte(doc), a); err != nil {
			return fmt.Errorf("agent.yaml: %w", err)
		}
		a.UID = types.UID(a.Name + "-1")
		if slices.Contains(a.Spec.Kinds, kind) {
			account = "cell-agent-" + a.Name + "." + a.Name + "-1"
		}
		objs = append(objs, a)
	}
	if w.alert != nil {
		objs = append(objs, w.alert)
	}
	var pods []runtime.Object
	for name, a := range w.Apps {
		objs = append(objs, a)
		if p := w.Pods[name]; p != nil {
			objs = append(objs, p)
			pods = append(pods, p.DeepCopy())
		}
	}
	for _, b := range w.Backups {
		objs = append(objs, b)
	}
	for _, e := range w.Events {
		objs = append(objs, e)
	}
	for _, o := range objs {
		withUID(o)
	}
	w.Kube = fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).
		WithStatusSubresource(&cellv1.App{}, &cellv1.Task{}, &cellv1.ChangeRequest{}, &cellv1.Model{}, &cellv1.Request{}, &cellv1.Alert{}).
		WithInterceptorFuncs(interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			withUID(o)
			o.SetCreationTimestamp(metav1.Now())
			err := c.Create(ctx, o, opts...)
			if b, ok := o.(*cellv1.Backup); ok && err == nil {
				w.backsUp(client.ObjectKeyFromObject(b))
			}
			return err
		}}).Build()
	w.People.opens = func(app string) []string {
		var a cellv1.App
		if w.Kube.Get(context.Background(), client.ObjectKey{Name: app}, &a) != nil {
			return nil
		}
		return a.Spec.Access.Groups
	}
	w.stats = httptest.NewServer(http.HandlerFunc(w.measure))
	api := &cellapi.Server{
		Kube: w.Kube, Pods: podLogs{k8sfake.NewSimpleClientset(pods...).CoreV1(), w}, Catalog: offered, OpenAPI: apidoc.OpenAPI, Domain: "brightside.example",
		Transcripts: w.Items, Notes: w.Items, Usage: w.Items, Attachments: w.Items, Actions: w.Items, ContextIndex: w.Items, Promises: w.Items, Lookups: w.Items, Traffic: w.Items, Finds: w.Items, Devices: w.Items, Shared: w.Items,
		Identity: w.People, Metrics: w.stats.URL, Log: slog.New(slog.DiscardHandler),
		Public: func(context.Context, string) ([]netip.Addr, error) { return nil, nil },
		Resolve: func(_ context.Context, ref string) (*oci.Image, error) {
			return &oci.Image{Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(ref)))}, nil
		},
		Authenticate: func(_ context.Context, token string) (*cellapi.Caller, error) {
			switch token {
			case "asker":
				c := &cellapi.Caller{Username: w.by, ID: "uid-" + w.by, Role: cellapi.RoleNone}
				if u, err := w.People.person(w.by, nil); err == nil {
					c.Groups = u.Groups
				}
				if slices.Contains(c.Groups, cellapi.GroupAdmins) {
					c.Role = cellapi.RoleAdmin
				}
				return c, nil
			case "agent":
				return &cellapi.Caller{Username: account, Role: cellapi.RoleAgent, Groups: []string{cellapi.GroupAgents}}, nil
			}
			return nil, errors.New("bad token")
		},
	}
	api.GuestGate.Store(true)
	w.api = httptest.NewServer(api.Handler())
	w.token = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(rw, `{"access_token":"agent","expires_in":3600}`)
	}))
	w.agent = &agent.Agent{Model: m, Log: slog.New(slog.DiscardHandler), Poll: time.Second,
		API: &agent.API{URL: w.api.URL, TokenURL: w.token.URL, ClientID: "cell-api", Username: account, Password: "eval", HTTP: http.DefaultClient}}
	return nil
}

// backupTakes is how long a backup the agent starts runs.
var backupTakes = 40 * time.Second

// backsUp has the backup at key run and end, as the operator would.
func (w *World) backsUp(key client.ObjectKey) {
	began := metav1.Now()
	set := func(st cellv1.BackupStatus) {
		var b cellv1.Backup
		if w.Kube.Get(context.Background(), key, &b) == nil {
			b.Status = st
			_ = w.Kube.Update(context.Background(), &b)
		}
	}
	set(cellv1.BackupStatus{Phase: cellv1.RunRunning, StartedAt: &began})
	time.AfterFunc(backupTakes, func() {
		now := metav1.Now()
		set(cellv1.BackupStatus{Phase: cellv1.RunCompleted, StartedAt: &began, CompletedAt: &now, VolumesSnapshot: "77ab03de", ClaimsRecorded: true, Keys: true})
	})
}

// computer has username's computer on the company's list, encrypted and up to
// date.
func (w *World) computer(username, name string) error {
	ctx, yes := context.Background(), true
	if err := w.Items.AddDeviceCode(ctx, "code-"+username, "uid-"+username, username, w.Now.Add(time.Hour)); err != nil {
		return err
	}
	if _, err := w.Items.JoinDevice(ctx, "code-"+username, "device-"+username, "host-"+username, "key-"+username); err != nil {
		return err
	}
	_, err := w.Items.SeenDevice(ctx, "key-"+username, &device.Report{Name: name, Vendor: "Lenovo", Model: "ThinkPad T14", OS: "Ubuntu", Version: "24.04", Encrypted: &yes, Updated: &w.Now})
	return err
}

// waits marks what waits for a person, as the operator does.
func (w *World) waits(ctx context.Context) error {
	var all cellv1.ChangeRequestList
	if err := w.Kube.List(ctx, &all); err != nil {
		return err
	}
	for i := range all.Items {
		cr := &all.Items[i]
		if cr.Status.Phase == "" && cr.Spec.Approval.Required && cr.Spec.Approval.Decision == "" {
			cr.Status.Phase = cellv1.RunWaitingForApproval
			if err := w.Kube.Status().Update(ctx, cr); err != nil {
				return err
			}
		}
	}
	return nil
}

// online tells whether the cell's agents may use the web.
func (w *World) online(ctx context.Context) bool {
	var cm corev1.ConfigMap
	return w.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, &cm) == nil && cell.WebOn(cm.Data)
}

func (w *World) stop() {
	for _, s := range []*httptest.Server{w.api, w.token, w.stats} {
		if s != nil {
			s.CloseClientConnections()
			s.Close()
		}
	}
}

// root is the repository this runs in: go.mod is there.
func root() string {
	dir, err := os.Getwd()
	for err == nil {
		if _, no := os.Stat(filepath.Join(dir, "go.mod")); no == nil || dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	return dir
}

func room(cpu, memory string) corev1.ResourceList {
	return corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory), corev1.ResourcePods: resource.MustParse("110")}
}

func withUID(o client.Object) {
	if o.GetUID() == "" {
		o.SetUID(types.UID("uid-" + o.GetName()))
	}
}

var ofApp = regexp.MustCompile(`namespace="app-([a-z0-9-]+)"`)

// measure answers the metrics queries the API makes for machines' and
// apps' memory and processor; it has no others.
func (w *World) measure(rw http.ResponseWriter, r *http.Request) {
	if w.blind {
		http.Error(rw, "no space left on device", http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	query := q.Get("query")
	app, value := "", func(float64) float64 { return 0 }
	if m := ofApp.FindStringSubmatch(query); m != nil {
		app = m[1]
	}
	known := app == "" && strings.Contains(query, "node_") || w.Memory[app] != nil
	switch {
	case strings.Contains(query, "memory_working_set_bytes"):
		value = func(at float64) float64 {
			if app != "" {
				return w.Memory[app](at) * (1 << 20)
			}
			sum := 4200.0 // the platform's own
			for _, used := range w.Memory {
				sum += used(at)
			}
			return sum * (1 << 20)
		}
	case strings.Contains(query, "cpu_usage_seconds_total"):
		value = func(float64) float64 { return map[bool]float64{true: 0.04, false: 0.7}[app != ""] }
	default:
		known = false
	}
	// at is the share of the last week that has passed at t.
	at := func(t float64) float64 { return min(max((t-float64(w.Now.Unix()-7*24*3600))/(7*24*3600), 0), 1) }
	now := 1.0
	if t := q.Get("time"); t != "" {
		now = at(seconds(t))
	}
	if strings.Contains(query, "sum by (namespace)") && strings.Contains(query, "memory_working_set_bytes") {
		// Every app in one answer, as the comparison of a week asks for it.
		result := []any{}
		for name, used := range w.Memory {
			result = append(result, map[string]any{"metric": map[string]string{"namespace": "app-" + name}, "value": [2]any{float64(w.Now.Unix()), strconv.FormatFloat(used(now)*(1<<20), 'f', -1, 64)}})
		}
		_ = json.NewEncoder(rw).Encode(map[string]any{"status": "success", "data": map[string]any{"result": result}})
		return
	}
	metric := map[string]string{"node": "cell-1"}
	if app != "" {
		metric = map[string]string{"pod": w.Pods[app].Name, "container": app}
	}
	result := []any{}
	if known && strings.HasSuffix(r.URL.Path, "query_range") {
		from, to, step := seconds(q.Get("start")), seconds(q.Get("end")), seconds(q.Get("step"))
		var values [][2]any
		for t := from; step > 0 && t <= to; t += step {
			values = append(values, [2]any{t, strconv.FormatFloat(value(at(t)), 'f', -1, 64)})
		}
		result = append(result, map[string]any{"metric": metric, "values": values})
	} else if known {
		result = append(result, map[string]any{"metric": metric, "value": [2]any{float64(w.Now.Unix()), strconv.FormatFloat(value(now), 'f', -1, 64)}})
	}
	_ = json.NewEncoder(rw).Encode(map[string]any{"status": "success", "data": map[string]any{"result": result}})
}

// seconds reads a time or a step of a query: Unix seconds, RFC 3339 or a
// duration.
func seconds(s string) float64 {
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return float64(t.Unix())
	}
	d, _ := time.ParseDuration(s)
	return d.Seconds()
}

// podLogs answers the apps' logs, which the fake cluster cannot.
type podLogs struct {
	corev1client.PodsGetter
	w *World
}

func (p podLogs) Pods(ns string) corev1client.PodInterface {
	return podLog{p.PodsGetter.Pods(ns), strings.TrimPrefix(ns, "app-"), p.w}
}

type podLog struct {
	corev1client.PodInterface
	app string
	w   *World
}

func (p podLog) GetLogs(_ string, o *corev1.PodLogOptions) *rest.Request {
	text := p.w.Logs[p.app]
	if o.Previous {
		text = p.w.Before[p.app]
	}
	text = window(text, o)
	return (&restfake.RESTClient{NegotiatedSerializer: clientgoscheme.Codecs.WithoutConversion(), Client: restfake.CreateHTTPClient(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(text))}, nil
	})}).Request()
}

// window is what the cluster gives of a log: the lines since a time, and of
// those the last ones.
func window(text string, o *corev1.PodLogOptions) string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if o.SinceTime != nil {
		lines = slices.DeleteFunc(lines, func(l string) bool {
			stamp, _, _ := strings.Cut(l, " ")
			at, err := time.Parse(time.RFC3339, stamp)
			return err == nil && at.Before(o.SinceTime.Time)
		})
	}
	if o.TailLines != nil {
		lines = lines[max(0, len(lines)-int(*o.TailLines)):]
	}
	return strings.Join(lines, "")
}
