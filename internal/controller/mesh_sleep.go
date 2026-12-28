package controller

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// meshRouterName is the cell's own place in the mesh.
const meshRouterName = "cell-mesh-router"

// MeshMembers is how many are in the mesh, the cell's own router included.
type MeshMembers func(ctx context.Context) (int, error)

// CountMesh reads the members from the mesh's own figures at url.
func CountMesh(url string, hc *http.Client) MeshMembers {
	return func(ctx context.Context) (int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return 0, err
		}
		res, err := hc.Do(req)
		if err != nil {
			return 0, err
		}
		defer func() { _ = res.Body.Close() }()
		for lines := bufio.NewScanner(res.Body); lines.Scan(); {
			var n float64
			if v, ok := strings.CutPrefix(lines.Text(), "headscale_nodestore_nodes "); ok {
				_, err := fmt.Sscan(v, &n)
				return int(n), err
			}
		}
		return 0, fmt.Errorf("%s: %s, and no number of members", url, res.Status)
	}
}

// syncMesh runs the mesh and the cell's router in it only while a device is
// in it or wants to come in (E-1468), and returns when to look again. The mesh
// itself says how many are in it: with the router alone nobody misses it.
// Anything it does not say keeps it running.
func (r *IdleReconciler) syncMesh(ctx context.Context, now time.Time) (time.Duration, error) {
	var d appsv1.Deployment
	if err := r.Get(ctx, system(meshName), &d); err != nil || r.Mesh == nil {
		return 0, client.IgnoreNotFound(err)
	}
	var use corev1.ConfigMap
	if err := r.Get(ctx, system(cell.MeshUse), &use); client.IgnoreNotFound(err) != nil {
		return 0, err
	}
	at, err := time.Parse(time.RFC3339, use.Data[cell.MeshWanted])
	wanted := err == nil && at.Add(cell.MeshWish).After(now)
	paused := d.Spec.Replicas != nil && *d.Spec.Replicas == 0
	switch since, marked := d.Annotations[idleSince]; {
	case paused && !wanted:
		return 0, nil
	case paused:
		ctrl.LoggerFrom(ctx).Info("starting the mesh: a device wants to come in")
		// The mesh last: it says whether both woke.
		for _, name := range []string{meshRouterName, meshName} {
			if err := wake(ctx, r.Client, name); err != nil {
				return 0, err
			}
		}
		return at.Add(cell.MeshWish).Sub(now), nil
	case wanted:
		return at.Add(cell.MeshWish).Sub(now), nil
	case !marked:
		return idleGrace, patchService(ctx, r.Client, meshName, fmt.Sprintf(`{"metadata":{"annotations":{%q:%q}}}`, idleSince, now.UTC().Format(time.RFC3339)))
	default:
		if from, err := time.Parse(time.RFC3339, since); err == nil && from.Add(idleGrace).After(now) {
			return from.Add(idleGrace).Sub(now), nil
		}
	}
	// This runs with every change of an app; the mesh is asked now and then.
	if left := r.meshAsk.Sub(now); left > 0 {
		return left, nil
	}
	r.meshAsk = now.Add(time.Hour)
	n, err := r.Mesh(ctx)
	if err != nil {
		ctrl.LoggerFrom(ctx).Info("the mesh stays: it does not say who is in it", "error", err.Error())
	}
	// The one in it is the router, as long as that runs: it ends when it cannot come in.
	var router appsv1.Deployment
	if err := r.Get(ctx, system(meshRouterName), &router); err != nil {
		return 0, client.IgnoreNotFound(err)
	}
	if err != nil || n != 1 || router.Status.AvailableReplicas == 0 {
		return time.Hour, nil
	}
	ctrl.LoggerFrom(ctx).Info("stopping the mesh: no device is in it")
	for _, name := range []string{meshName, meshRouterName} {
		if err := patchService(ctx, r.Client, name, `{"spec":{"replicas":0}}`); err != nil {
			return 0, err
		}
	}
	return 0, nil
}
