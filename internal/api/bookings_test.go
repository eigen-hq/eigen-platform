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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// fakeHost answers a cell's calls as a host does.
type fakeHost struct {
	*httptest.Server
	machines string
	offer    string
	down     bool
	// got are the calls that change something, keys left out.
	got []string
	key string
}

func newFakeHost(t *testing.T) *fakeHost {
	f := &fakeHost{machines: `[]`, offer: `{"memory":17179869184,"cpu":4,"disk":257698037760,"price":59,"currency":"EUR"}`}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer the-cells-own-token" || f.down {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch p := strings.TrimPrefix(r.URL.Path, "/cell"); {
		case r.Method == "GET" && p == "/machines":
			_, _ = w.Write([]byte(`{"files":"500Gi","offer":` + f.offer + `,"machines":` + f.machines + `}`))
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
	var looked time.Time
	pass := func() {
		t.Helper()
		looked = time.Time{}
		if err := h.server.keepBookings(ctx, &looked); err != nil {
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
	if err := h.server.keepBookings(ctx, &looked); err == nil || !strings.Contains(err.Error(), "nobody here asked for") {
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
	state("joining")
	calls()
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
