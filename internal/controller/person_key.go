package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// PersonKeyReconciler has an app make a person a key for its API, by the
// command its manifest names (access.auth.personKey, E-1196), when the API
// asks for one in Secret cell.AppKeys.
type PersonKeyReconciler struct {
	client.Client
	// Reader reads past the cache: what the API asked for a moment ago.
	Reader client.Reader
	// Input runs the command and returns its output, without its errors.
	Input RunInput
}

// personKeyTime is how long the command may take: some apps start a whole
// Python with all their code for it.
const personKeyTime = time.Minute

func (r *PersonKeyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("person-keys").
		For(&corev1.Secret{}, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && o.GetName() == cell.AppKeys
		}))).
		Complete(r)
}

func (r *PersonKeyReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	var sec corev1.Secret
	if err := r.Reader.Get(ctx, system(cell.AppKeys), &sec); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	// Side by side: an app that hangs keeps nobody waiting for another.
	var all sync.WaitGroup
	errs := make(chan error, len(sec.Data))
	for name, raw := range sec.Data {
		var k cell.AppKey
		if json.Unmarshal(raw, &k) != nil || k.For == nil || k.Key != "" || k.Problem != "" || k.Unknown {
			continue
		}
		app, _, _ := strings.Cut(name, ".")
		all.Go(func() {
			r.make(ctx, app, &k)
			errs <- r.answer(ctx, name, raw, k)
		})
	}
	all.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, nil
}

// make fills in k what came of it: the key, that the app does not know the
// person, or why there is none.
func (r *PersonKeyReconciler) make(ctx context.Context, name string, k *cell.AppKey) {
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		k.Problem = "the app is not there"
		if !apierrors.IsNotFound(err) {
			k.Problem = err.Error()
		}
		return
	}
	how := app.Spec.Access.Auth.PersonKey
	if how == nil {
		k.Problem = "the app's manifest names no way to make a key"
		return
	}
	container := cmp.Or(how.Container, "app")
	pod, err := hookPod(ctx, r.Reader, Namespace(name), container)
	if err != nil || pod == "" {
		k.Problem = "the app is not running"
		return
	}
	run, cancel := context.WithTimeout(ctx, personKeyTime)
	defer cancel()
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") + "\n" }
	out, err := r.Input(run, Namespace(name), pod, container, how.Command, line(k.For.Username)+line(k.For.Email)+line(k.For.Name), commandOutput)
	if err != nil {
		k.Problem = "the app's command for it failed: " + exitWhy(err, run, personKeyTime)
		return
	}
	key := strings.TrimSpace(string(out))
	key = strings.TrimSpace(key[strings.LastIndex(key, "\n")+1:])
	switch {
	case key == "":
		k.Unknown = true
	case len(key) > 4096 || strings.ContainsFunc(key, func(c rune) bool { return !unicode.IsPrint(c) || c == ' ' }):
		k.Problem = "the app's command for it printed something else than a key"
	default:
		k.Key = key
	}
}

// answer writes k where the API asked for it, unless it asks anew or no more.
func (r *PersonKeyReconciler) answer(ctx context.Context, name string, asked []byte, k cell.AppKey) error {
	if k.Problem != "" {
		log.FromContext(ctx).Info("an app made no key for a person", "entry", name, "why", k.Problem)
	}
	raw, err := json.Marshal(k)
	if err != nil {
		return err
	}
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var sec corev1.Secret
		if err := r.Reader.Get(ctx, system(cell.AppKeys), &sec); err != nil {
			return err
		}
		if string(sec.Data[name]) != string(asked) {
			return nil
		}
		before := sec.DeepCopy()
		sec.Data[name] = raw
		return r.Patch(ctx, &sec, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
	})
	if err != nil {
		return fmt.Errorf("keep a person's key: %w", err)
	}
	return nil
}
