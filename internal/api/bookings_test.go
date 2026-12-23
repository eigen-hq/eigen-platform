package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// fakeHost answers a cell's calls as a host does.
type fakeHost struct {
	*httptest.Server
	machines string
	offer    string
	down     bool
	budget   string
	// used are the requests the host ordered a machine for.
	used map[string]bool
	// lost: the first answer to such a request never arrives.
	lost bool
	// got are the calls that change something, keys left out.
	got []string
	key string
	// ports are what the cell says its apps have open, through the ones the
	// firewall lets through; "404" is a host without one.
	ports   []string
	through string
}

func newFakeHost(t *testing.T) *fakeHost {
	f := &fakeHost{used: map[string]bool{}, machines: `[]`, offer: `{"memory":17179869184,"cpu":4,"disk":257698037760,"price":59,"currency":"EUR"}`}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer the-cells-own-token" || f.down {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch p := strings.TrimPrefix(r.URL.Path, "/cell"); {
		case r.Method == "GET" && p == "/machines":
			_, _ = w.Write([]byte(`{"files":"500Gi","offer":` + f.offer + f.budget + `,"machines":` + f.machines + `}`))
		case r.Method == "POST" && p == "/bookings" && in["withinBudget"] == true:
			if f.budget == "" || strings.Contains(f.budget, `"used":59`) {
				w.WriteHeader(http.StatusConflict)
				return
			}
			f.used[in["request"].(string)] = true
			if len(f.used) == 1 && f.lost {
				f.lost = false
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"b1","expiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `","machine":` + f.offer + `}`))
		case r.Method == "PUT" && p == "/ports":
			if f.through == "404" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			said := []string{}
			for _, v := range in["ports"].([]any) {
				said = append(said, v.(string))
			}
			f.ports = append(f.ports, strings.Join(said, " "))
			_, _ = w.Write([]byte(`{"open":[` + f.through + `]}`))
		case r.Method == "POST" && p == "/budget":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"b9","url":"` + f.URL + `/buy?b=b9","expiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`))
		case r.Method == "DELETE" && p == "/budget":
			f.budget = ""
			w.WriteHeader(http.StatusNoContent)
		case r.Method == "POST" && p == "/bookings":
			f.got = append(f.got, "book")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"b1","url":"` + f.URL + `/buy?b=b1","expiresAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `","machine":` + f.offer + `}`))
		default:
			if k, ok := in["key"].(string); ok {
				f.key = k
				f.got = append(f.got, "key "+p)
			} else {
				f.got = append(f.got, in["state"].(string)+" "+p)
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(f.Close)
	was := bookingClient
	bookingClient = &http.Client{Transport: f.Client().Transport, CheckRedirect: was.CheckRedirect}
	t.Cleanup(func() { bookingClient = was })
	return f
}

func (f *fakeHost) says(state string) {
	f.machines = `[{"id":"m1","booking":"b1","name":"acme-2","state":"` + state + `","memory":17179869184,"cpu":4,"disk":257698037760,"price":59,"currency":"EUR"}]`
}

// A machine somebody buys at the host comes in by itself, and the host hears
// when it joined and when an admin gave it up (E-660).
func TestBookMachine(t *testing.T) {
	ctx := context.Background()
	f := newFakeHost(t)
	h := newHarness(t, node("server", true, true, "203.0.113.1"), config(cell.BookingsConfig, nil), config(cell.MachinesConfig, nil),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": f.URL + "/account", "bookingURL": f.URL + "/cell"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}})
	h.server.Join = &Join{Server: "203.0.113.1", APIHost: "api.cell.example.com"}
	mem := &store.Memory{}
	h.server.Actions = mem
	var last bookingRounds
	pass := func() {
		t.Helper()
		last = bookingRounds{}
		if err := h.server.keepBookings(ctx, &last); err != nil {
			t.Fatal(err)
		}
	}
	state := func(want string) {
		t.Helper()
		_, body := h.do("GET", "/v0/bookings", "viewer", nil)
		got := ""
		if ms, _ := field(body, "machines").([]any); len(ms) > 0 {
			got = field(ms[0], "state").(string)
		}
		if got != want {
			t.Fatalf("the machine is %q, not %q: %v", got, want, body)
		}
	}
	calls := func(want ...string) {
		t.Helper()
		if strings.Join(f.got, ", ") != strings.Join(want, ", ") {
			t.Fatalf("the host heard %q, not %q", f.got, want)
		}
		f.got = nil
	}

	// Nobody here asked: the host cannot put a machine into the cell.
	f.says("booked")
	if err := h.server.keepBookings(ctx, &last); err == nil || !strings.Contains(err.Error(), "nobody here asked for") {
		t.Errorf("a machine nobody asked for: %v", err)
	}
	state("")
	calls()
	// The price and the plan's room for files are the host's.
	if d := configData(t, h, cell.HostingProfile); d["machinePrice"] != "59.00" || d["machineDisk"] != "240Gi" || d["fileStorage"] != "500Gi" {
		t.Errorf("the profile: %v", d)
	}

	if code, _ := h.do("POST", "/v0/bookings", "viewer", nil); code != 403 {
		t.Errorf("a viewer books: %d", code)
	}
	code, body := h.do("POST", "/v0/bookings", "admin", nil)
	if code != 201 || field(body, "url") != f.URL+"/buy?b=b1" || field(body, "machine", "price") != 59.0 {
		t.Fatalf("booking: %d %v", code, body)
	}
	calls("book")

	pass()
	state("booked")
	calls("key /machines/m1/join")
	if len(f.key) != 23 {
		t.Errorf("the key: %q", f.key)
	}
	pass() // one key is enough
	calls()

	f.says("starting")
	pass()
	state("starting")
	n := node("acme-2", false, false, "203.0.113.2")
	n.CreationTimestamp = metav1.NewTime(time.Now().Add(time.Second))
	if err := h.server.Kube.Create(ctx, n); err != nil {
		t.Fatal(err)
	}
	pass()
	pass()
	state("joining")
	calls("joining /machines/m1/state")
	n.Status.Conditions[0].Status = corev1.ConditionTrue
	if err := h.server.Kube.Status().Update(ctx, n); err != nil {
		t.Fatal(err)
	}
	pass()
	pass()
	state("joined")
	calls("joined /machines/m1/state")

	// A Node that is only missing is no reason to tell the host.
	if err := h.server.Kube.Delete(ctx, n); err != nil {
		t.Fatal(err)
	}
	pass()
	state("joined")
	calls()
	n.ResourceVersion = ""
	if err := h.server.Kube.Create(ctx, n); err != nil {
		t.Fatal(err)
	}
	if err := h.server.setLeaving(ctx, "acme-2", "1 anna"); err != nil {
		t.Fatal(err)
	}
	pass()
	state("leaving")
	calls()
	if err := h.server.Kube.Delete(ctx, n); err != nil {
		t.Fatal(err)
	}
	pass()
	state("left")
	calls("left /machines/m1/state")
	f.says("ended")
	pass()
	state("")
	// The key is the platform's own act, in the name of who asked.
	made := 0
	for _, a := range actionsOf(t, mem) {
		if a.Action == "createJoin" && a.Actor == operator && strings.Contains(a.Detail, "admin-user booked at Example Hosting") {
			made++
		}
	}
	if made != 1 {
		t.Errorf("%d keys in the record", made)
	}
}

// What the host answers is checked before anyone sees it (E-660).
func TestBookMachineRefused(t *testing.T) {
	f := newFakeHost(t)
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}}
	h := newHarness(t, node("server", true, true, "203.0.113.1"), secret, config(cell.BookingsConfig, nil),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": "https://other.example/account", "bookingURL": f.URL + "/cell"}))
	h.server.Join = &Join{Server: "203.0.113.1"}
	if code, body := h.do("POST", "/v0/bookings", "admin", nil); code != 502 || !strings.Contains(field(body, "error").(string), "cannot use") {
		t.Errorf("a page elsewhere than the plan: %d %v", code, body)
	}
	f.down = true
	if code, body := h.do("POST", "/v0/bookings", "admin", nil); code != 502 || !strings.Contains(field(body, "error").(string), "does not answer") {
		t.Errorf("a host that refuses: %d %v", code, body)
	}
	if code, _ := newHarness(t).do("POST", "/v0/bookings", "admin", nil); code != 409 {
		t.Errorf("a cell nobody hosts: %d", code)
	}
	var keys corev1.SecretList
	if err := h.server.Kube.List(context.Background(), &keys, client.InNamespace(metav1.NamespaceSystem)); err != nil || len(keys.Items) != 0 {
		t.Errorf("a key without a machine: %v %v", keys.Items, err)
	}
}

// An install that waits for room gets one machine, ordered and recorded once,
// also while the host does not name the machine yet (E-791).
func TestBookItselfForAnInstall(t *testing.T) {
	ctx := context.Background()
	f := newFakeHost(t)
	f.budget = `,"budget":{"limit":118,"used":0,"currency":"EUR"}`
	server := node("server", true, true, "203.0.113.1")
	server.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourceCPU: resource.MustParse("4")}
	at := metav1.Now()
	install := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "traces-install"},
		Spec: cellv1.ChangeRequestSpec{App: "traces", Action: "install", Requester: cellv1.Requester{Kind: "Human", Name: "ada"},
			Patch:    &apiextensionsv1.JSON{Raw: []byte(`{"title":"Traces","version":"1","source":{"image":{"repository":"example/traces","resources":{"requests":{"memory":"12Gi"}}}},"access":{"subdomain":"traces","port":80}}`)},
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: "ada", At: &at}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunPending, Code: cellv1.CodeNoRoom}}
	h := newHarness(t, server, install, config(cell.BookingsConfig, nil), config(cell.MachinesConfig, nil),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": f.URL + "/account", "bookingURL": f.URL + "/cell"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}})
	h.server.Join = &Join{Server: "203.0.113.1", APIHost: "api.cell.example.com"}
	h.server.Actions = &store.Memory{}
	for range 2 {
		if err := h.server.keepBookings(ctx, &bookingRounds{}); err != nil {
			t.Fatal(err)
		}
		if len(f.used) != 1 {
			t.Fatalf("%d machines ordered, not 1", len(f.used))
		}
		if own := configData(t, h, cell.BookingsConfig)[ownKey]; own != "" {
			t.Errorf("an order that is done stays open: %s", own)
		}
	}
}

// Within the budget somebody set at the host, the cell books by itself: once
// it ran short for an hour, one machine at a time, and the same one when an
// answer got lost (E-661).
func TestBookItself(t *testing.T) {
	ctx := context.Background()
	f := newFakeHost(t)
	server := node("server", true, true, "203.0.113.1")
	server.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourceCPU: resource.MustParse("4")}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "wiki-0"}, Spec: corev1.PodSpec{NodeName: "server",
		Containers: []corev1.Container{{Name: "app", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("7Gi")}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	h := newHarness(t, server, pod, installed("wiki", "oidc"), config(cell.BookingsConfig, nil), config(cell.MachinesConfig, nil),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": f.URL + "/account", "bookingURL": f.URL + "/cell"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}})
	h.server.Join = &Join{Server: "203.0.113.1", APIHost: "api.cell.example.com"}
	mem := &store.Memory{}
	h.server.Actions = mem
	now := time.Now()
	h.server.Now = func() time.Time { return now }
	pass := func(later time.Duration, fails bool) map[string]any {
		t.Helper()
		now = now.Add(later)
		if err := h.server.keepBookings(ctx, &bookingRounds{}); (err != nil) != fails {
			t.Fatal(err)
		}
		_, body := h.do("GET", "/v0/bookings", "viewer", nil)
		return body.(map[string]any)
	}
	ordered := func(want int) {
		t.Helper()
		if len(f.used) != want {
			t.Fatalf("%d machines ordered, not %d", len(f.used), want)
		}
	}

	// Short, and no budget: it waits for a person.
	pass(0, false)
	pass(3*time.Hour, false)
	ordered(0)

	if code, _ := h.do("POST", "/v0/bookings/budget", "viewer", nil); code != 403 {
		t.Errorf("a viewer sets a budget: %d", code)
	}
	now = time.Now()
	if code, body := h.do("POST", "/v0/bookings/budget", "admin", nil); code != 201 || field(body, "url") != f.URL+"/buy?b=b9" {
		t.Fatalf("a budget: %d %v", code, body)
	}
	f.budget = `,"budget":{"limit":59,"used":0,"currency":"EUR"}`
	if v := pass(0, false); field(v, "budget", "limit") != 59.0 || field(v, "budget", "over") != false || v["asked"] != nil {
		t.Errorf("with a budget: %v", v)
	}
	pass(30*time.Minute, false)
	ordered(0) // a rollout passes

	f.lost = true
	pass(31*time.Minute, true)
	ordered(1)
	now = time.Now()
	pass(0, false)
	ordered(1)
	made := 0
	for _, a := range actionsOf(t, mem) {
		if a.Action == "bookMachine" && a.Actor == operator && strings.Contains(a.Detail, "59.00 EUR a month at Example Hosting, within the budget of 59.00. Memory: ") {
			made++
		}
	}
	if made != 1 {
		t.Errorf("%d orders in the record", made)
	}
	f.says("booked")
	f.budget = `,"budget":{"limit":59,"used":59,"currency":"EUR"}`
	v := pass(0, false)
	m := field(v, "machines").([]any)[0]
	if field(m, "itself") != true || field(m, "state") != "booked" || !strings.HasPrefix(field(m, "why").(string), "Memory: ") {
		t.Errorf("the machine: %v", m)
	}
	// One on its way is enough.
	pass(2*time.Hour, false)
	pass(2*time.Hour, false)
	ordered(1)

	// Beyond the budget it says so, and asks nobody twice.
	f.machines = `[]`
	pass(0, false)
	if v := pass(2*time.Hour, false); field(v, "budget", "over") != true {
		t.Errorf("beyond the budget: %v", v)
	}
	ordered(1)
	if code, _ := h.do("DELETE", "/v0/bookings/budget", "admin", nil); code != 204 || f.budget != "" {
		t.Errorf("ending the budget: %d", code)
	}
	if v := pass(0, false); v["budget"] != nil {
		t.Errorf("the budget is over: %v", v)
	}
}
