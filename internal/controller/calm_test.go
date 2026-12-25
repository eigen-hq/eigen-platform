package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// What a whole pass over an app that is well asks the cluster for. It may
// only fall: every healthy app costs this every calmFor.
const wholePass = 88

// requests notes what a client asks the cluster for, but for what the
// operator reads from memory (ManagerOptions).
type requests struct {
	http.RoundTripper
	mu    sync.Mutex
	calls []string
}

var fromMemory = regexp.MustCompile(`^GET .*/(apps|changerequests|backups|restores|deployments|nodes|clusters|helmreleases|certificates)(/[^/]+)?$`)

func (q *requests) RoundTrip(r *http.Request) (*http.Response, error) {
	if call := r.Method + " " + r.URL.Path; !fromMemory.MatchString(call) {
		q.mu.Lock()
		q.calls = append(q.calls, call)
		q.mu.Unlock()
	}
	return q.RoundTripper.RoundTrip(r)
}

func (q *requests) taken() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.calls
	q.calls = nil
	return out
}

// An app that is well and that nothing happened to gets a glance, not a whole
// pass (E-991): the operator asks the app whether it answers, and the cluster
// for nothing but what people entered. Whatever happens to the app brings the
// whole pass back at once, and so do five minutes.
func TestCalmApp(t *testing.T) {
	ctx := context.Background()
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("calm", "")},
		Data: map[string][]byte{"TOKEN": []byte("one")}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "calm"}, Spec: cellv1.AppSpec{
		Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/calm"}},
		Access: cellv1.Access{Subdomain: "calm", Port: 80, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}},
		Needs:  cellv1.Needs{Secrets: []string{"key"}, Credentials: []cellv1.Credential{{Name: "TOKEN"}}},
	}}
	for _, o := range []client.Object{store, app} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = k8s.Delete(ctx, o) })
	}
	healthy.Store("calm", true)
	kubelet(t, "app-calm", "calm")
	issued(t, "calm", "calm.cell.localhost")
	phase(t, "calm", cellv1.PhaseReady)

	// A second operator beside the suite's, so that only its requests count.
	asked := &requests{}
	cfg := as(operatorAccount)
	cfg.Wrap(func(rt http.RoundTripper) http.RoundTripper { asked.RoundTripper = rt; return asked })
	c, err := client.New(cfg, client.Options{Scheme: k8s.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	now, answers, probes := time.Now(), error(nil), 0
	r := &AppReconciler{Client: c, Identity: ident, Buckets: nil, SystemCAs: []byte("SYSTEM ROOTS"), BridgeImage: "bridge:test", calm: &calm{},
		Probe: func(context.Context, string, string) error { probes++; return answers },
		Now:   func() time.Time { return now }}
	look := func() []string {
		t.Helper()
		for {
			asked.taken()
			_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(app)})
			if apierrors.IsConflict(err) {
				continue // the suite's operator wrote at the same time
			}
			if err != nil {
				t.Fatal(err)
			}
			return asked.taken()
		}
	}
	whole := func(why string) {
		t.Helper()
		if n := len(look()); n < 10 {
			t.Errorf("%s: %d requests, want a whole pass", why, n)
		}
		kubelet(t, "app-calm", "calm") // a new credential starts it anew
		look()
		probes = 0
		if got := look(); len(got) != 1 || !strings.Contains(got[0], "/"+cell.CredentialsNamespace+"/") || probes != 1 {
			t.Errorf("then: %d probes and %v, want a glance", probes, got)
		}
	}

	if calls := look(); len(calls) > wholePass {
		slices.Sort(calls)
		t.Errorf("a whole pass asks the cluster %d times, at most %d:\n%s", len(calls), wholePass, strings.Join(calls, "\n"))
	}
	r.calm.stir("calm")
	whole("something happened to the app")
	now = now.Add(calmFor)
	whole("after five minutes")
	r.calm.by("calm", now.Add(time.Minute))
	now = now.Add(time.Minute)
	whole("what it waited for is due")
	store.Data["TOKEN"] = []byte("two")
	if err := k8s.Update(ctx, store); err != nil {
		t.Fatal(err)
	}
	whole("someone entered a credential anew")

	// An app that stops answering shows it with the next look, not after five
	// minutes. It is the real time again: an operator ahead of the suite's
	// would find the app ill for long at once.
	now = time.Now()
	answers = errors.New("connection refused")
	healthy.Store("calm", false) // the suite's operator finds the same
	look()
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), &a); err != nil {
			return err
		}
		for _, c := range a.Status.Conditions {
			if c.Type == condReady && strings.Contains(c.Message, "connection refused") {
				return nil
			}
		}
		return fmt.Errorf("conditions %+v", a.Status.Conditions)
	})
	if n := len(look()); n < 10 {
		t.Errorf("an app that does not answer: %d requests, want a whole pass", n)
	}
	// Ill for longer than it may, it gets a glance between two whole passes,
	// and a whole one as soon as it answers again.
	now = now.Add(10 * time.Minute)
	if n := len(look()); n < 10 {
		t.Errorf("an app ill for long: %d requests, want a whole pass now and then", n)
	}
	now = now.Add(illEvery)
	if got := look(); len(got) >= 10 {
		t.Errorf("an app ill for long: %d requests, want a glance", len(got))
	}
	answers = nil
	if n := len(look()); n < 10 {
		t.Errorf("an app that answers again: %d requests, want a whole pass", n)
	}
}

// An app that stays ill gets its whole passes less and less often, one a
// minute in the end, and is asked every ten seconds whether it answers again
// (E-1117). Whatever happens to it starts over.
func TestCalmIll(t *testing.T) {
	ctx, start, answers := context.Background(), time.Now(), errors.New("connection refused")
	now := start
	r := &AppReconciler{calm: &calm{}, Now: func() time.Time { return now },
		Probe: func(context.Context, string, string) error { return answers }}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "a"}}
	// passes are the seconds of the whole passes until end.
	passes := func(silent bool, end time.Duration) (at []int) {
		t.Helper()
		for start = now; now.Sub(start) <= end; {
			wait, err := r.glance(ctx, app)
			if err != nil {
				t.Fatal(err)
			}
			if wait == 0 {
				at, wait = append(at, int(now.Sub(start).Seconds())), illEvery
				news := r.calm.heard("a")
				r.calm.begin("a", now)
				r.calm.change("a", func(a *calmApp) { a.url, a.silent = "http://a", silent })
				r.calm.sick("a", news, now)
			}
			now = now.Add(wait)
		}
		return at
	}
	if got := passes(true, 4*time.Minute); !slices.Equal(got, []int{0, 20, 60, 120, 180, 240}) {
		t.Errorf("whole passes at %v", got)
	}
	r.calm.stir("a")
	if got := passes(true, time.Minute); !slices.Equal(got, []int{0, 20, 60}) {
		t.Errorf("after something happened, whole passes at %v", got)
	}
	r.calm.by("a", now)
	if got, _ := r.glance(ctx, app); got != 0 {
		t.Error("what the app waits for is due, and it gets no whole pass")
	}
	r.calm.stir("a")
	passes(true, 0)
	if got, _ := r.glance(ctx, app); got == 0 {
		t.Error("nothing changed, and it gets a whole pass")
	}
	answers = nil
	if got, _ := r.glance(ctx, app); got != 0 {
		t.Error("the app answers again, and nobody looks")
	}
	// One that answers and is ill for another reason: no use in asking it.
	r.calm.stir("a")
	if got := passes(false, time.Minute); !slices.Equal(got, []int{0, 20, 60}) {
		t.Errorf("an app that answers and is ill, whole passes at %v", got)
	}
}

// What happens to an app while a pass goes over it is not lost: the next pass
// is a whole one too. What may change without a word keeps them whole.
func TestCalmKnowsWhatItMissed(t *testing.T) {
	now := time.Now()
	c := &calm{}
	news := c.heard("a")
	c.begin("a", now)
	c.stir("a")
	c.well("a", news)
	if _, ok := c.of("a", now); ok {
		t.Error("what happened during the pass was lost")
	}
	news = c.heard("a")
	c.begin("a", now)
	c.well("a", news)
	if _, ok := c.of("a", now); !ok {
		t.Error("nothing happened, but no glance")
	}
	c.forget("a")
	if _, ok := c.of("a", now); ok {
		t.Error("a new app of the name counts as seen")
	}
	var none *calm
	none.stir("a")
	none.well("a", none.heard("a"))
	if _, ok := none.of("a", now); ok {
		t.Error("an operator without watches takes a glance for enough")
	}

	for name, app := range map[string]cellv1.App{
		"a copy":             {Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{}}},
		"a name on its way":  {Status: cellv1.AppStatus{Domain: &cellv1.DomainStatus{State: cellv1.DomainIssuing}}},
		"an alias":           {Status: cellv1.AppStatus{Aliases: []cellv1.DomainStatus{{State: cellv1.DomainLive}, {State: cellv1.DomainIssuing}}}},
		"a host's name":      {Status: cellv1.AppStatus{Hosts: []cellv1.HostStatus{{Domain: &cellv1.DomainStatus{State: cellv1.DomainIssuing}}}}},
		"a port":             {Status: cellv1.AppStatus{Ports: []cellv1.PortStatus{{State: cellv1.PortWaiting}}}},
		"accesses from away": {Status: cellv1.AppStatus{Outside: &cellv1.OutsideStatus{State: cellv1.PortWaiting}}},
	} {
		if !expects(&app) {
			t.Errorf("%s changes without a word, but gets a glance", name)
		}
	}
	if expects(&cellv1.App{Status: cellv1.AppStatus{Domain: &cellv1.DomainStatus{State: cellv1.DomainLive}, Ports: []cellv1.PortStatus{{State: cellv1.PortOpen}}}}) {
		t.Error("an app that waits for nothing gets no glance")
	}
}

// fakeTeams are groups with their departments.
type fakeTeams map[string]string

func (f fakeTeams) GroupParents(context.Context) (map[string]string, error) {
	if f == nil {
		return nil, errors.New("the identity does not answer")
	}
	return f, nil
}

// What nothing tells the operator of, a glance asks again: the same answers
// are enough, another one or none brings the whole pass at once (E-996).
func TestGlanceAsksAgain(t *testing.T) {
	ctx := context.Background()
	teams, people, mail := fakeTeams{"sales-north": "sales"}, fakePeople{{Username: "ada", Name: "Ada"}}, &fakeAppMail{}
	device, record := []netip.Addr{netip.MustParseAddr("10.1.0.5")}, []string(nil)
	c := fakeClient(k8s.Scheme(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ConfigName}, Data: map[string]string{"domain": "cell.example.com"}})
	r := &AppReconciler{Client: c, Mail: mail, calm: &calm{},
		Lookup:     func(context.Context, string, string) ([]netip.Addr, error) { return device, nil },
		LookupHost: func(context.Context, string) ([]string, error) { return record, nil }}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "a"}, Spec: cellv1.AppSpec{Owner: "ada", Assistant: &cellv1.AssistantSettings{},
		Needs: cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 631, Address: "printer.lan"}}}}}
	pass := func() {
		t.Helper()
		r.Teams, r.People = teams, people
		news := r.calm.heard("a")
		r.calm.begin("a", r.now())
		if got, err := r.teamsOf(ctx, "a", []string{"sales"}); err != nil || !slices.Contains(got, "sales") {
			t.Fatal(got, err)
		}
		if _, err := r.personOf(ctx, app, "example.com"); err != nil {
			t.Fatal(err)
		}
		app.Status.OfficeNames = []cellv1.OfficeName{{Name: "printer.lan", Addresses: []string{device[0].String()}}}
		r.ensureOfficeNames(ctx, app, cellv1.Network{})
		cfg := cell.Config{Domain: "cell.example.com", PublicAddress: "203.0.113.10"}
		if st, err := r.serveName(ctx, app, cfg, "shop.example.org", &challenges{}); err != nil || st.State != cellv1.DomainWaiting {
			t.Fatalf("%+v %v", st, err)
		}
		r.calm.well("a", news)
	}
	enough := func() bool {
		t.Helper()
		r.Teams, r.People = teams, people
		again, err := r.glance(ctx, app)
		if err != nil {
			t.Fatal(err)
		}
		return again > 0
	}
	for _, x := range []struct {
		what   string
		change func()
	}{
		{"a new team of the department", func() { teams = fakeTeams{"sales-north": "sales", "sales-south": "sales"} }},
		{"an identity that does not answer", func() { teams = nil }},
		{"another address of the person", func() { people = fakePeople{{Username: "ada", Name: "Ada", Email: "ada@home.example"}} }},
		{"another name of the person", func() { people = fakePeople{{Username: "ada", Name: "Ada Lovelace", Email: "ada@home.example"}} }},
		{"a mailbox for the person", func() { mail.boxes = []stalwart.Mailbox{{Name: "ada"}} }},
		{"a device that moved", func() { device = []netip.Addr{netip.MustParseAddr("10.1.0.6")} }},
		{"a record at the provider", func() { record = []string{"198.51.100.7"} }},
	} {
		pass()
		if !enough() {
			t.Fatalf("before %s: the same answers are not enough", x.what)
		}
		was := teams
		x.change()
		if enough() {
			t.Errorf("%s: no whole pass", x.what)
		}
		if teams == nil {
			teams = was
		}
	}
}

// The machine opens ports of its own all the time: only the apps a report
// is about hear of it, those with one of these ports or one not open yet.
func TestPortApps(t *testing.T) {
	app := func(name, state string, ports ...cellv1.Port) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Access: cellv1.Access{Ports: ports}}}
		for _, p := range ports {
			a.Status.Ports = append(a.Status.Ports, cellv1.PortStatus{Name: p.Name, State: state})
		}
		return a
	}
	ssh := cellv1.Port{Name: "ssh", Port: 2222, Protocol: corev1.ProtocolTCP}
	c := fakeClient(k8s.Scheme(), app("wiki", ""), app("forge", cellv1.PortOpen, ssh), app("game", cellv1.PortWaiting, cellv1.Port{Name: "game", Port: 7000, Protocol: corev1.ProtocolUDP}))
	for ports, want := range map[string]string{"tcp/22 udp/40123 udp/2222": "game", "tcp/22 tcp/2222": "forge game"} {
		var got []string
		for _, q := range portApps(c)(context.Background(), &corev1.ConfigMap{Data: map[string]string{"ports": ports}}) {
			got = append(got, q.Name)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: wakes %v, want %s", ports, got, want)
		}
	}
}
