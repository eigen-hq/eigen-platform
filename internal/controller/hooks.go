package controller

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/client-go/transport/spdy"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// When a backup hook runs and how it went (E-402).
const (
	hookBefore    = "before"
	hookAfter     = "after"
	hookSucceeded = "Succeeded"
	hookFailed    = "Failed"
	hookSkipped   = "Skipped"
	// hookWaiting: an after hook that cannot run yet. Nobody waits for it, it
	// runs once the app does (E-1444).
	hookWaiting = "Waiting"
	// hookWait is how long a restore waits for the app to run again before it
	// skips its after hooks, and how long one that is owed may fail in a
	// container that just started.
	hookWait = 10 * time.Minute
	// hookAgain is how often an after hook that waits is tried.
	hookAgain = 10 * time.Second
)

// Exec runs command in container of pod and says how it ended. Its output
// is not kept: it may hold a secret.
type Exec func(ctx context.Context, ns, pod, container string, command []string) error

// unreached is why a command never got to its container: its machine does not
// answer, or the container is on its way out.
type unreached struct{ error }

// podWay is the way to a container; it notes whether the connection came about.
type podWay struct {
	http.RoundTripper
	open bool
}

func (w *podWay) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := w.RoundTripper.RoundTrip(req)
	w.open = err == nil && res.StatusCode == http.StatusSwitchingProtocols
	return res, err
}

// PodExec is Exec through the Kubernetes API (pods/exec, as kubectl exec):
// PodRun that keeps none of the output.
func PodExec(cfg *rest.Config) (Exec, error) {
	run, err := PodRun(cfg)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, ns, pod, container string, command []string) error {
		_, err := run(ctx, ns, pod, container, command, 0)
		return err
	}, nil
}

// Run runs command in container of pod and returns at most limit bytes of
// what it wrote to its output (E-420).
type Run func(ctx context.Context, ns, pod, container string, command []string, limit int64) ([]byte, error)

// Logs returns the start of the log of container in pod, at most limit
// bytes; of its run before the last restart when previous (E-420).
type Logs func(ctx context.Context, ns, pod, container string, previous bool, limit int64) ([]byte, error)

// RunInput is Run that gives the command input on its standard input: a
// command and its arguments are part of the request to the Kubernetes API,
// which its logs keep, its input is not (E-635).
type RunInput func(ctx context.Context, ns, pod, container string, command []string, input string, limit int64) ([]byte, error)

// PodRun is Run through the Kubernetes API (pods/exec).
func PodRun(cfg *rest.Config) (Run, error) { return withoutInput(podRun(cfg, false)) }

// PodCommand is PodRun that keeps what the command wrote to its errors
// too, mixed with its output as it came (E-531).
func PodCommand(cfg *rest.Config) (Run, error) { return withoutInput(podRun(cfg, true)) }

// PodCommandInput is PodCommand that gives the command input (E-635).
func PodCommandInput(cfg *rest.Config) (RunInput, error) { return podRun(cfg, true) }

// PodInput is PodCommandInput that leaves out what the command wrote to its
// errors.
func PodInput(cfg *rest.Config) (RunInput, error) { return podRun(cfg, false) }

func withoutInput(run RunInput, err error) (Run, error) {
	return func(ctx context.Context, ns, pod, container string, command []string, limit int64) ([]byte, error) {
		return run(ctx, ns, pod, container, command, "", limit)
	}, err
}

func podRun(cfg *rest.Config, stderr bool) (RunInput, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, ns, pod, container string, command []string, input string, limit int64) ([]byte, error) {
		req := cs.CoreV1().RESTClient().Post().Resource("pods").Namespace(ns).Name(pod).SubResource("exec").
			VersionedParams(&corev1.PodExecOptions{Container: container, Command: command, Stdin: input != "", Stdout: true, Stderr: true}, scheme.ParameterCodec)
		transport, upgrader, err := spdy.RoundTripperFor(cfg)
		if err != nil {
			return nil, err
		}
		there := &podWay{RoundTripper: transport}
		ex, err := remotecommand.NewSPDYExecutorForTransports(there, upgrader, http.MethodPost, req.URL())
		if err != nil {
			return nil, err
		}
		out := &capped{left: limit}
		errs := io.Discard
		if stderr {
			errs = out
		}
		o := remotecommand.StreamOptions{Stdout: out, Stderr: errs}
		if input != "" {
			o.Stdin = strings.NewReader(input)
		}
		if err = ex.StreamWithContext(ctx, o); err != nil && !there.open {
			err = unreached{err}
		}
		return out.buf, err
	}, nil
}

// PodLogs is Logs through the Kubernetes API (pods/log). A container that
// has not started, or had no run before, has no log: nil, no error.
func PodLogs(cfg *rest.Config) (Logs, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, ns, pod, container string, previous bool, limit int64) ([]byte, error) {
		stream, err := cs.CoreV1().Pods(ns).GetLogs(pod, &corev1.PodLogOptions{Container: container, Previous: previous, LimitBytes: &limit}).Stream(ctx)
		if apierrors.IsBadRequest(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		defer func() { _ = stream.Close() }()
		return io.ReadAll(io.LimitReader(stream, limit))
	}, nil
}

// capped keeps the first left bytes written to it and drops the rest.
// Output and errors may write at once.
type capped struct {
	mu   sync.Mutex
	buf  []byte
	left int64
}

func (c *capped) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := min(int64(len(p)), c.left)
	c.buf = append(c.buf, p[:n]...)
	c.left -= n
	return len(p), nil
}

// hasHooks tells whether the app has hooks that run when.
func hasHooks(app *cellv1.App, when string) bool {
	return slices.ContainsFunc(app.Spec.Backup.Hooks, func(h cellv1.BackupHook) bool { return h.When == when })
}

// owed tells whether an after hook that cannot run now runs later, and since
// when its container may have started for that: one that ran before is up, and
// what fails there fails for good.
type owed func(h cellv1.BackupHook) (since time.Time, yes bool)

// undoes is what a copy of the app owes it: what a before hook did in a
// container is undone there. A container no before hook ran in may never run.
func undoes(app *cellv1.App, done []cellv1.HookResult) owed {
	return func(after cellv1.BackupHook) (since time.Time, yes bool) {
		for _, h := range app.Spec.Backup.Hooks {
			if h.When != hookBefore || h.Container != after.Container {
				continue
			}
			for _, r := range done {
				if r.When == hookBefore && r.Name == h.Name && r.Phase != hookSkipped {
					since, yes = r.At.Time, true
				}
			}
		}
		return since, yes
	}
}

// stillOwed tells whether an after hook of the app waits for it to run again.
func stillOwed(app *cellv1.App, done []cellv1.HookResult) bool {
	return slices.ContainsFunc(app.Spec.Backup.Hooks, func(h cellv1.BackupHook) bool {
		return h.When == hookAfter && slices.ContainsFunc(done, func(r cellv1.HookResult) bool {
			return r.When == hookAfter && r.Name == h.Name && r.Phase == hookWaiting
		})
	})
}

// undoLater runs the after hooks in done that wait for the app to run again,
// once nothing else works on it. It tells whether some still wait.
func undoLater(ctx context.Context, c client.Reader, exec Exec, name string, done *[]cellv1.HookResult, now time.Time, save func() error) (bool, error) {
	if !slices.ContainsFunc(*done, func(r cellv1.HookResult) bool { return r.Phase == hookWaiting }) {
		return false, nil
	}
	var app cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if !app.DeletionTimestamp.IsZero() || !stillOwed(&app, *done) {
		return false, nil
	}
	// A new version may be at the app's data right now, and a backup or a
	// restore has after hooks of its own.
	if current := app.Annotations[lockKey]; current != "" {
		if active, err := operationActive(ctx, c, current); err != nil || active {
			return true, err
		}
	}
	if _, err := runHooks(ctx, c, exec, &app, hookAfter, done, now, undoes(&app, *done), save); err != nil {
		return false, err
	}
	return stillOwed(&app, *done), nil
}

// lookAgain is res, soon enough for an after hook that waits.
func lookAgain(res ctrl.Result) ctrl.Result {
	if res.RequeueAfter == 0 || res.RequeueAfter > hookAgain {
		res.RequeueAfter = hookAgain
	}
	return res
}

// runHooks runs the app's hooks of when that have no result in done yet, or
// wait, one after the other, and saves each result. One that cannot run now
// and is owed waits, and those after it in its container with it; any other is
// skipped. failed names a hook that fails the backup (onError fail) and failed,
// and stops there: none after it runs, now or later.
// ponytail: the command runs inside the reconcile, at most 300 s each;
// other backups of the cell wait meanwhile. A goroutine per hook if that
// hurts.
func runHooks(ctx context.Context, c client.Reader, exec Exec, app *cellv1.App, when string, done *[]cellv1.HookResult,
	now time.Time, later owed, save func() error) (failed string, err error) {
	result := func(h cellv1.BackupHook) int {
		return slices.IndexFunc(*done, func(r cellv1.HookResult) bool { return r.Name == h.Name && r.When == when })
	}
	held := map[string]bool{} // containers where one waits that the rest may not overtake
	for n, h := range app.Spec.Backup.Hooks {
		if h.When != when {
			continue
		}
		stops := h.OnError != "continue"
		i := result(h)
		if i >= 0 && (*done)[i].Phase != hookWaiting {
			if r := (*done)[i]; r.Phase == hookFailed && stops {
				return h.Name + ": " + r.Message, nil
			}
			continue
		}
		res := cellv1.HookResult{Name: h.Name, When: h.When, Phase: hookWaiting}
		if !held[h.Container] {
			var up time.Time
			if res, up, err = runHook(ctx, c, exec, app, h); err != nil {
				return "", err
			}
			if res.Phase != hookSucceeded && later != nil {
				if since, yes := later(h); yes && (up.IsZero() || up.After(since) && now.Sub(up) < hookWait) {
					res.Phase = hookWaiting
				}
			}
		}
		if res.Phase == hookWaiting {
			res.Message = "waits until this part of the app runs again"
			held[h.Container] = held[h.Container] || stops
		}
		res.At = metav1.NewTime(now)
		if i < 0 {
			*done = append(*done, res)
		} else if res.Phase == hookWaiting {
			continue
		} else {
			(*done)[i] = res
		}
		if res.Phase == hookFailed && stops {
			failed = h.Name + ": " + res.Message
			for _, after := range app.Spec.Backup.Hooks[n+1:] {
				if j := result(after); j >= 0 && (*done)[j].Phase == hookWaiting {
					(*done)[j].Phase, (*done)[j].Message = hookSkipped, "skipped: "+h.Name+" before it failed"
				}
			}
		}
		if err := save(); err != nil || failed != "" {
			return failed, err
		}
	}
	return "", nil
}

// runHook runs h in a running pod of the app. up is since when its container
// runs, nothing when none runs or nobody reaches it.
func runHook(ctx context.Context, c client.Reader, exec Exec, app *cellv1.App, h cellv1.BackupHook) (res cellv1.HookResult, up time.Time, err error) {
	ns := Namespace(app.Name)
	res = cellv1.HookResult{Name: h.Name, When: h.When, Phase: hookSucceeded}
	pod, up, err := hookPodSince(ctx, c, ns, h.Container)
	if err != nil {
		return res, up, err
	}
	if pod == "" {
		res.Phase, res.Message = hookSkipped, "skipped: this part of the app does not run"
		return res, up, nil
	}
	timeout := time.Duration(cmp.Or(h.TimeoutSeconds, 60)) * time.Second
	hctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	failed := exec(hctx, ns, pod, h.Container, h.Command)
	if failed == nil {
		return res, up, nil
	}
	res.Phase, res.Message = hookFailed, failed.Error()
	if errors.As(failed, new(unreached)) {
		up = time.Time{}
	} else if errors.Is(hctx.Err(), context.DeadlineExceeded) {
		res.Message = "did not end within " + cell.Took(timeout)
	}
	return res, up, nil
}

// hookPod is a running pod in ns whose container runs, or "".
func hookPod(ctx context.Context, c client.Reader, ns, container string) (string, error) {
	pod, _, err := hookPodSince(ctx, c, ns, container)
	return pod, err
}

// hookPodSince is hookPod with the moment the container started.
func hookPodSince(ctx context.Context, c client.Reader, ns, container string) (pod string, up time.Time, err error) {
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return "", time.Time{}, err
	}
	for _, p := range pods.Items {
		// Only the app's own pods: never the platform's database, cache,
		// backup or login proxy next to it.
		if p.DeletionTimestamp != nil || p.Status.Phase != corev1.PodRunning || cell.PlatformPod(p.Labels) {
			continue
		}
		for _, st := range p.Status.ContainerStatuses {
			if st.Name == container && st.State.Running != nil {
				return p.Name, st.State.Running.StartedAt.Time, nil
			}
		}
	}
	return "", time.Time{}, nil
}
