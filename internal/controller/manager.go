package controller

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Every controller takes one object after the other, and every pass by the
// clock comes after the one before: one that never ends stops the care of all
// the others. What asks another program has a limit of its own; these are the
// net below it (E-1244). A pass that is cut off is a restart of the operator
// for its object: it comes again and goes on from what is written down.
const (
	// reconcileLimit is for one object. The longest step inside one, a
	// command in an app, has two minutes.
	reconcileLimit = 15 * time.Minute
	// hooksLimit is for one object whose app's hooks run inside: eight, five
	// minutes each at most (BackupHook).
	hooksLimit = 45 * time.Minute
	// passLimit is for one pass by the clock. Some go through every app or
	// delete an old archive file by file.
	passLimit = time.Hour
)

// withHooks are the options of a controller that runs apps' hooks.
var withHooks = controller.Options{ReconciliationTimeout: hooksLimit}

// ManagerOptions fit the operator's cache to its rights (E-70). The secret
// and config map watches cover only the system namespace; the types the operator reads
// without watching them come straight from the API server, and a cached read
// of any other type fails instead of starting a cluster-wide watch the
// operator may not hold.
func ManagerOptions(scheme *runtime.Scheme) ctrl.Options {
	return ctrl.Options{
		Scheme:     scheme,
		Controller: config.Controller{ReconciliationTimeout: reconcileLimit},
		Metrics:    metricsserver.Options{BindAddress: "0"},
		Cache: cache.Options{
			ByObject: map[client.Object]cache.ByObject{
				&corev1.Secret{}:    {Namespaces: map[string]cache.Config{cell.SystemNamespace: {}}},
				&corev1.ConfigMap{}: {Namespaces: map[string]cache.Config{cell.SystemNamespace: {}}},
			},
			ReaderFailOnMissingInformer: true,
			// Who set which field fills a sixth of the memory and is read
			// in one place only, past the cache (scaleWorkloads).
			DefaultTransform: cache.TransformStripManagedFields(),
		},
		Client: client.Options{Cache: &client.CacheOptions{DisableFor: []client.Object{
			&corev1.Secret{}, &corev1.ConfigMap{}, &corev1.Pod{}, &corev1.PersistentVolumeClaim{}, &corev1.Namespace{},
			&appsv1.StatefulSet{}, &batchv1.CronJob{}, &networkingv1.Ingress{}, &cellv1.Task{},
			&corev1.Service{}, &networkingv1.NetworkPolicy{},
		}}},
	}
}
