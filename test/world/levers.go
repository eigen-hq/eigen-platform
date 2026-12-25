package world

import (
	"context"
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
	"strings"
	"time"
)

// Break lets a workload of a namespace fall over, and keeps it down until it
// is healed: an app that does not start, a Job that fails, a sign-in or a
// database that is gone. Without a workload it is the whole namespace.
func (w *World) Break(namespace, workload string) { w.lever(namespace, workload, "broken") }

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
		"WORLD_OUTSIDE=" + w.Outside, "WORLD_INSIDE=" + w.Inside, "WORLD_CONTROL=" + w.control,
	}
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
	pull := func(do func(string, string)) http.HandlerFunc {
		return func(rw http.ResponseWriter, r *http.Request) {
			if r.FormValue("namespace") == "" {
				http.Error(rw, "which namespace?", http.StatusBadRequest)
				return
			}
			do(r.FormValue("namespace"), r.FormValue("workload"))
		}
	}
	mux.HandleFunc("GET /{$}", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("POST /break", pull(w.Break))
	mux.HandleFunc("POST /hold", pull(w.Hold))
	mux.HandleFunc("POST /heal", pull(w.Heal))
	mux.HandleFunc("POST /renew", func(rw http.ResponseWriter, r *http.Request) {
		if err := w.Renew(r.Context()); err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
		}
	})
	inside, err := url.Parse(w.Inside)
	if err != nil {
		return err
	}
	for _, path := range []string{"/mails", "/model"} {
		mux.Handle(path, httputil.NewSingleHostReverseProxy(inside))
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
