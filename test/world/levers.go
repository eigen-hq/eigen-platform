package world

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/controller"
	"github.com/eigen-hq/eigen-platform/internal/passon"
)

// Break lets a workload of a namespace fall over, and keeps it down until it
// is healed: an app that does not start, a Job that fails, a sign-in or a
// database that is gone. Without a workload it is the whole namespace. Healed
// at once, it has started again.
func (w *World) Break(ctx context.Context, namespace, name string) error {
	w.lever(namespace, name, "broken")
	var pods corev1.PodList
	if err := w.seen.List(ctx, &pods, client.InNamespace(namespace)); err != nil {
		return err
	}
	for i := range pods.Items {
		if p := &pods.Items[i]; w.runsReal(p) && w.is("broken", namespace, workload(p)) {
			_, _ = docker(ctx, "kill", containerOf(p, "")) // one that is down already is down
		}
	}
	return nil
}

// Hold lets what starts there go on starting until it is healed, so that a
// test sees the time in between. What runs for real does not wait.
func (w *World) Hold(namespace, workload string) { w.lever(namespace, workload, "held") }

// Heal ends what Break or Hold began, without a workload all of it in the
// namespace.
func (w *World) Heal(namespace, workload string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	maps.DeleteFunc(w.levers, func(at, _ string) bool {
		return at == namespace+"/"+workload || workload == "" && strings.HasPrefix(at, namespace+"/")
	})
}

// Real lets an app that somebody else made run for real from its next start
// on, with its database, instead of being played: only then does a test see
// what its own version does with its data. Its image comes from a registry, so
// from then on the registries answer the cell, too.
func (w *World) Real(ctx context.Context, namespace string) error {
	w.mu.Lock()
	w.real[namespace] = true
	w.mu.Unlock()
	return w.ask(ctx, http.MethodPost, "/registries", nil)
}

// Update brings the apps that update themselves what the catalog has for
// them, as the next night does: the operator's own rule under the operator's
// name, with its backup before and its way back. Only the ten minutes it keeps an eye on each app
// afterwards are left out.
func (w *World) Update(ctx context.Context) error {
	window, err := cell.ReadUpdateWindow(ctx, w.kube)
	if err != nil {
		return err
	}
	night := time.Now()
	for !window.Open(night) {
		night = night.Add(time.Hour)
	}
	operator, err := w.operator()
	if err != nil {
		return err
	}
	return (&controller.Updater{Client: atOnce{operator}, Reader: w.kube, Catalog: catalog.FS}).Update(ctx, night)
}

// Monday lets the agents' round through the cell begin that comes by itself in
// the morning (E-891): the operator's own rule, eight days ahead.
func (w *World) Monday(ctx context.Context) error {
	operator, err := w.operator()
	if err != nil {
		return err
	}
	return (&controller.Rounds{Client: another{operator}, Reader: w.kube}).Look(ctx, time.Now().AddDate(0, 0, 8))
}

// another gives each round a name of its own: one a morning has the day's.
type another struct{ client.Client }

func (c another) Create(ctx context.Context, o client.Object, opts ...client.CreateOption) error {
	o.SetName(o.GetName() + "-" + strconv.FormatInt(time.Now().Unix(), 36))
	return c.Client.Create(ctx, o, opts...)
}

// operator is the cluster as the cell's operator may use it.
func (w *World) operator() (client.Client, error) {
	cfg, err := w.access()
	if err != nil {
		return nil, err
	}
	cfg.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:cell-system:cell-operator", Groups: []string{"system:serviceaccounts", "system:serviceaccounts:cell-system", "system:authenticated"}}
	return client.New(cfg, client.Options{})
}

// atOnce records a change of tonight as one that runs now.
type atOnce struct{ client.Client }

func (c atOnce) Create(ctx context.Context, o client.Object, opts ...client.CreateOption) error {
	if cr, ok := o.(*cellv1.ChangeRequest); ok {
		now := metav1.Now()
		cr.Name += "-" + strconv.FormatInt(now.Unix(), 36)
		cr.Spec.Checks, cr.Spec.Approval.At = nil, &now
	}
	return c.Client.Create(ctx, o, opts...)
}

func (w *World) isReal(namespace string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.real[namespace]
}

func (w *World) lever(namespace, workload, how string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.levers[namespace+"/"+workload] = how
}

// is whether a test has made a workload so: broken or held.
func (w *World) is(how, namespace, workload string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.levers[namespace+"/"+workload] == how || w.levers[namespace+"/"] == how
}

// Env is what a test needs to know of the world, as environment variables.
func (w *World) Env() []string {
	return []string{
		"KUBECONFIG=" + filepath.Join(w.dir, "kubeconfig"), "WORLD_DOMAIN=" + Domain, "WORLD_LINK=" + w.Link,
		"WORLD_OUTSIDE=" + w.Outside, "WORLD_INSIDE=" + w.Inside, "WORLD_CONTROL=" + w.control, "WORLD_FILES=" + filepath.Join(w.dir, "claims"),
	}
}

// Host makes the cell one that somebody hosts, with what the host offers.
func (w *World) Host(ctx context.Context, offers map[string]string) error {
	if _, err := cell.ReadHosting(offers); err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}}
	if err := client.IgnoreNotFound(w.kube.Delete(ctx, cm)); err != nil || len(offers) == 0 {
		return err
	}
	cm.Data = offers
	return w.kube.Create(ctx, cm)
}

// Looked makes newest the newest version the cell found when it last asked
// where the app's image comes from: a moment ago, so for an hour it does not
// ask the real registry, which knows other versions.
func (w *World) Looked(ctx context.Context, app, newest string) error {
	found, err := cell.ReadReleases(ctx, w.kube)
	if err != nil {
		return err
	}
	found[app] = cell.Followed{LookedAt: time.Now().UTC(), Newest: newest}
	says, err := json.Marshal(found)
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Releases}, Data: map[string]string{cell.ReleasesKey: string(says)}}
	if err := w.kube.Update(ctx, cm); !apierrors.IsNotFound(err) {
		return err
	}
	return w.kube.Create(ctx, cm)
}

// serve offers the levers, the mails and what the model says over HTTP, for
// tests that are not written in Go.
func (w *World) serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	w.control = "http://" + ln.Addr().String()
	mux := http.NewServeMux()
	pull := func(do func(ctx context.Context, namespace, workload string) error) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			if r.FormValue("namespace") == "" {
				http.Error(rw, "which namespace?", http.StatusBadRequest)
			} else if err := do(r.Context(), r.FormValue("namespace"), r.FormValue("workload")); err != nil {
				http.Error(rw, err.Error(), http.StatusInternalServerError)
			}
		}
	}
	quiet := func(do func(string, string)) http.HandlerFunc {
		return pull(func(_ context.Context, namespace, workload string) error { do(namespace, workload); return nil })
	}
	mux.HandleFunc("GET /{$}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /break", pull(w.Break))
	mux.HandleFunc("POST /hold", quiet(w.Hold))
	mux.HandleFunc("POST /heal", quiet(w.Heal))
	mux.HandleFunc("POST /real", pull(func(ctx context.Context, namespace, _ string) error { return w.Real(ctx, namespace) }))
	for path, do := range map[string]func(context.Context) error{"POST /renew": w.Renew, "POST /release": w.Release, "POST /update": w.Update, "POST /monday": w.Monday} {
		mux.HandleFunc(path, func(rw http.ResponseWriter, r *http.Request) {
			if err := do(r.Context()); err != nil {
				http.Error(rw, err.Error(), http.StatusInternalServerError)
			}
		})
	}
	// How large the machine is (Machine) and how full an app's volumes are
	// (Fill), such as memory=8Gi&disk=40Gi and namespace=app-nextcloud&percent=90.
	mux.HandleFunc("POST /machine", func(rw http.ResponseWriter, r *http.Request) {
		var size [2]int64
		for i, of := range []string{"memory", "disk"} {
			if r.FormValue(of) == "" {
				continue
			}
			q, err := resource.ParseQuantity(r.FormValue(of))
			if err != nil {
				http.Error(rw, of+": "+err.Error(), http.StatusBadRequest)
				return
			}
			size[i] = q.Value()
		}
		if err := w.Machine(r.Context(), size[0], size[1]); err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
		}
	})
	mux.HandleFunc("POST /fill", func(rw http.ResponseWriter, r *http.Request) {
		percent, err := strconv.ParseInt(r.FormValue("percent"), 10, 64)
		if err == nil {
			err = w.Fill(r.Context(), r.FormValue("namespace"), percent)
		}
		if err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
		}
	})
	mux.HandleFunc("POST /looked", func(rw http.ResponseWriter, r *http.Request) {
		if err := w.Looked(r.Context(), r.FormValue("app"), r.FormValue("newest")); err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
		}
	})
	// What the cell's host offers, as the installer writes it (cell.Hosting),
	// such as planName=...&planURL=...; without a word the cell has no host.
	mux.HandleFunc("POST /host", func(rw http.ResponseWriter, r *http.Request) {
		says := map[string]string{}
		if err := r.ParseForm(); err == nil {
			for k := range r.Form {
				says[k] = r.Form.Get(k)
			}
		}
		if err := w.Host(r.Context(), says); err != nil {
			http.Error(rw, err.Error(), http.StatusBadRequest)
		}
	})
	inside, err := url.Parse(w.Inside)
	if err != nil {
		return err
	}
	through := httputil.NewSingleHostReverseProxy(inside)
	for _, path := range []string{"/mails", "/model", "/model/", "/microsoft", "/entry", "/keep", "/registries"} {
		mux.HandleFunc(path, func(rw http.ResponseWriter, r *http.Request) { passon.Whole(through, rw, r) })
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	return nil
}

func envFile(root string) string { return filepath.Join(root, "bin", "world", "env") }

// Stay leaves the way to this world in a file, so that what is started later
// runs in it (Running) instead of bringing up its own.
func (w *World) Stay() error {
	return os.WriteFile(envFile(w.root), []byte(strings.Join(w.Env(), "\n")+"\n"), 0o600)
}

// Running is the environment of the world that stays up for this checkout
// (make world), nil without one. While another is up on this computer it
// waits: that one is about to stay, or has to end before the next comes up.
func Running(ctx context.Context, root string) []string {
	for said := false; ; sleep(ctx, time.Second) {
		data, _ := os.ReadFile(envFile(root))
		env := strings.Split(strings.TrimSpace(string(data)), "\n")
		for _, e := range env {
			if at, ok := strings.CutPrefix(e, "WORLD_CONTROL="); ok && ask(ctx, 2*time.Second, http.MethodGet, at) == nil {
				return env
			}
		}
		if ctx.Err() != nil || !taken() {
			return nil
		}
		if !said {
			said = true
			slog.Info("another world is up on this computer or comes up: waiting for it")
		}
	}
}

// Renewed brings what changed in this checkout since into the running world
// that env leads to (Renew).
func Renewed(ctx context.Context, env []string) error {
	for _, e := range env {
		if at, ok := strings.CutPrefix(e, "WORLD_CONTROL="); ok {
			return ask(ctx, 5*time.Minute, http.MethodPost, at+"/renew")
		}
	}
	return errors.New("no way to the running world")
}

// ask asks the levers of a running world.
func ask(ctx context.Context, patience time.Duration, method, at string) error {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, at, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	said, _ := io.ReadAll(resp.Body)
	if err := resp.Body.Close(); err != nil || resp.StatusCode != http.StatusOK {
		return errors.Join(err, fmt.Errorf("the world answers %s: %s", resp.Status, strings.TrimSpace(string(said))))
	}
	return nil
}
