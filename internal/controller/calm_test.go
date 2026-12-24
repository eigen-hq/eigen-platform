package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
		asked.taken()
		if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(app)}); err != nil {
			t.Fatal(err)
		}
		return asked.taken()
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
	// minutes.
	answers = errors.New("connection refused")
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
		"an assistant":       {Spec: cellv1.AppSpec{Owner: "ada", Assistant: &cellv1.AssistantSettings{}}},
		"a copy":             {Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{}}},
		"a name on its way":  {Status: cellv1.AppStatus{Domain: &cellv1.DomainStatus{State: cellv1.DomainIssuing}}},
		"an alias":           {Status: cellv1.AppStatus{Aliases: []cellv1.DomainStatus{{State: cellv1.DomainLive}, {State: cellv1.DomainWaiting}}}},
		"a host's name":      {Status: cellv1.AppStatus{Hosts: []cellv1.HostStatus{{Domain: &cellv1.DomainStatus{State: cellv1.DomainWaiting}}}}},
		"a port":             {Status: cellv1.AppStatus{Ports: []cellv1.PortStatus{{State: cellv1.PortWaiting}}}},
		"accesses from away": {Status: cellv1.AppStatus{Outside: &cellv1.OutsideStatus{State: cellv1.PortWaiting}}},
		"a missing need":     {Status: cellv1.AppStatus{Without: []cellv1.Without{{Need: "mail"}}}},
		"a device's name":    {Status: cellv1.AppStatus{OfficeNames: []cellv1.OfficeName{{Name: "printer.lan"}}}},
	} {
		if !expects(&app) {
			t.Errorf("%s changes without a word, but gets a glance", name)
		}
	}
	if expects(&cellv1.App{Status: cellv1.AppStatus{Domain: &cellv1.DomainStatus{State: cellv1.DomainLive}, Ports: []cellv1.PortStatus{{State: cellv1.PortOpen}}}}) {
		t.Error("an app that waits for nothing gets no glance")
	}
}
