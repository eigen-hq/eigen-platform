package controller

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/remotecommand"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// When a backup hook runs and how it went (E-402).
const (
	hookBefore    = "before"
	hookAfter     = "after"
	hookSucceeded = "Succeeded"
	hookFailed    = "Failed"
	hookSkipped   = "Skipped"
	// hookWait is how long a restore waits for the app to run again
	// before it skips its after hooks.
	hookWait = 10 * time.Minute
)

// Exec runs command in container of pod and says how it ended. Its output
// is not kept: it may hold a secret.
type Exec func(ctx context.Context, ns, pod, container string, command []string) error

// PodExec is Exec through the Kubernetes API (pods/exec, as kubectl exec).
func PodExec(cfg *rest.Config) (Exec, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, ns, pod, container string, command []string) error {
		req := cs.CoreV1().RESTClient().Post().Resource("pods").Namespace(ns).Name(pod).SubResource("exec").
			VersionedParams(&corev1.PodExecOptions{Container: container, Command: command, Stdout: true, Stderr: true}, scheme.ParameterCodec)
		ex, err := remotecommand.NewSPDYExecutor(cfg, "POST", req.URL())
		if err != nil {
			return err
		}
		return ex.StreamWithContext(ctx, remotecommand.StreamOptions{Stdout: io.Discard, Stderr: io.Discard})
	}, nil
}

// hasHooks tells whether the app has hooks that run when.
func hasHooks(app *cellv1.App, when string) bool {
	return slices.ContainsFunc(app.Spec.Backup.Hooks, func(h cellv1.BackupHook) bool { return h.When == when })
}

// runHooks runs the app's hooks of when that have no result in done yet,
// one after the other in a running pod of the app, and saves each result.
// A hook whose container runs in no pod of the app is skipped, unless
// wait: then runHooks reports waiting. failed names a hook that fails the
// backup (onError fail) and failed, and stops there.
// ponytail: the command runs inside the reconcile, at most 300 s each;
// other backups of the cell wait meanwhile. A goroutine per hook if that
// hurts.
func runHooks(ctx context.Context, c client.Reader, exec Exec, app *cellv1.App, when string, done *[]cellv1.HookResult,
	now time.Time, wait bool, save func() error) (failed string, waiting bool, err error) {
	ns := Namespace(app.Name)
	for _, h := range app.Spec.Backup.Hooks {
		if h.When != when {
			continue
		}
		stops := h.OnError != "continue"
		if i := slices.IndexFunc(*done, func(r cellv1.HookResult) bool { return r.Name == h.Name && r.When == when }); i >= 0 {
			if r := (*done)[i]; r.Phase == hookFailed && stops {
				return h.Name + ": " + r.Message, false, nil
			}
			continue
		}
		pod, err := hookPod(ctx, c, ns, h.Container)
		if err != nil {
			return "", false, err
		}
		res := cellv1.HookResult{Name: h.Name, When: when, Phase: hookSucceeded, At: metav1.NewTime(now)}
		if pod == "" {
			if wait {
				return "", true, nil
			}
			res.Phase, res.Message = hookSkipped, "no pod of the app runs container "+h.Container
		} else {
			timeout := time.Duration(cmp.Or(h.TimeoutSeconds, 60)) * time.Second
			hctx, cancel := context.WithTimeout(ctx, timeout)
			err := exec(hctx, ns, pod, h.Container, h.Command)
			late := errors.Is(hctx.Err(), context.DeadlineExceeded)
			cancel()
			switch {
			case err == nil:
			case late:
				res.Phase, res.Message = hookFailed, "did not end within "+timeout.String()
			default:
				res.Phase, res.Message = hookFailed, err.Error()
			}
		}
		*done = append(*done, res)
		if err := save(); err != nil {
			return "", false, err
		}
		if res.Phase == hookFailed && stops {
			return h.Name + ": " + res.Message, false, nil
		}
	}
	return "", false, nil
}

// hookPod is a running pod in ns whose container runs, or "".
func hookPod(ctx context.Context, c client.Reader, ns, container string) (string, error) {
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return "", err
	}
	for _, p := range pods.Items {
		if p.DeletionTimestamp != nil || p.Status.Phase != corev1.PodRunning {
			continue
		}
		for _, st := range p.Status.ContainerStatuses {
			if st.Name == container && st.State.Running != nil {
				return p.Name, nil
			}
		}
	}
	return "", nil
}
