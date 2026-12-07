package controller

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

const (
	// restoreTestEvery is how often each app's newest backup is restored
	// as a copy and checked (E-275).
	restoreTestEvery = 7 * 24 * time.Hour
	// restoreTestFor is how long the copy has to come up healthy.
	restoreTestFor = time.Hour
	// restoreTestSuffix marks the copy's name and subdomain.
	restoreTestSuffix = "-rtest"
	// restoreTestStarted is when the operator made the copy.
	restoreTestStarted = "cell.internal/restore-test-started"
)

var copyName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// RestoreTester restores each backed-up app's newest backup as a copy once
// a week, checks that the copy comes up healthy and removes it again
// (E-275), a rule and no agent (guardrail 1). One copy at a time across
// the cell, as a copy takes as much memory and disk as its app; none
// starts while the cell is degraded, and an app is tested only while its
// copy fits on a machine below Longhorn's 75 % line. The result
// is the app's status.restoreTest; a failed one warns through the health
// check. A copy reaches only its namespace, DNS and its bucket (E-318), so
// it mails nobody.
type RestoreTester struct {
	Client client.Client
	// Reader reads the health status uncached.
	Reader client.Reader
	Now    func() time.Time
}

func (t *RestoreTester) Start(ctx context.Context) error {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		if err := t.Test(ctx); err != nil {
			ctrl.Log.Error(err, "restore test")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

func (t *RestoreTester) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Test follows the restore test that runs, or starts the most overdue one.
func (t *RestoreTester) Test(ctx context.Context) error {
	var apps cellv1.AppList
	if err := t.Client.List(ctx, &apps); err != nil {
		return err
	}
	if err := t.dropData(ctx, apps.Items); err != nil {
		return err
	}
	for i := range apps.Items {
		if a := &apps.Items[i]; a.Labels[cellv1.LabelRestoreTest] != "" {
			return t.follow(ctx, a)
		}
	}
	now := t.now()
	st, err := health.Load(ctx, t.Reader, now)
	if err != nil {
		return err
	}
	if st.State == health.StateDegraded {
		return nil
	}
	room, longhorn, err := health.Room(ctx, t.Reader)
	if err != nil {
		return err
	}
	var backups cellv1.BackupList
	if err := t.Client.List(ctx, &backups); err != nil {
		return err
	}
	var due *cellv1.App
	var from *cellv1.Backup
	for i := range apps.Items {
		a := &apps.Items[i]
		last := cellv1.NewestCompleted(backups.Items, a.Name)
		// An app on a shared database has no copy (E-372): the schema
		// refuses one, which would change the live data.
		if !a.Backed() || a.Spec.Needs.SharedDatabase != "" || !a.DeletionTimestamp.IsZero() || a.Status.Phase != cellv1.PhaseReady || last == nil ||
			!copyName.MatchString(a.Name+restoreTestSuffix) ||
			a.Status.RestoreTest != nil && now.Sub(a.Status.RestoreTest.At.Time) < restoreTestEvery ||
			longhorn && copySize(a) > room {
			continue
		}
		// The longest untested first; never tested before all.
		if due == nil || a.Status.RestoreTest == nil && due.Status.RestoreTest != nil ||
			a.Status.RestoreTest != nil && due.Status.RestoreTest != nil && a.Status.RestoreTest.At.Before(&due.Status.RestoreTest.At) {
			due, from = a, last
		}
	}
	if due == nil {
		return nil
	}
	cp := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: due.Name + restoreTestSuffix, Labels: map[string]string{cellv1.LabelRestoreTest: due.Name},
			Annotations: map[string]string{restoreTestStarted: now.UTC().Format(time.RFC3339)}},
		Spec: due.CopySpec(from.Name, restoreTestSuffix, "restore test"),
	}
	return client.IgnoreAlreadyExists(t.Client.Create(ctx, cp))
}

// follow ends a restore test once its copy is healthy, its restore failed,
// or its hour is up: the result goes to the app, the copy goes.
func (t *RestoreTester) follow(ctx context.Context, cp *cellv1.App) error {
	if !cp.DeletionTimestamp.IsZero() {
		return nil
	}
	now := t.now()
	var result string
	passed := false
	var restores cellv1.RestoreList
	if err := t.Client.List(ctx, &restores, client.MatchingLabels{cellv1.LabelApp: cp.Name}); err != nil {
		return err
	}
	switch {
	case cp.Status.Phase == cellv1.PhaseReady:
		passed, result = true, "the copy came up healthy"
	case len(restores.Items) > 0 && restores.Items[0].Status.Phase == cellv1.RunFailed:
		result = "the restore failed: " + restores.Items[0].Status.Message
	case now.Sub(started(cp)) > restoreTestFor:
		result = fmt.Sprintf("the copy was not healthy within %s: %s", restoreTestFor, cpState(cp))
	default:
		return nil
	}
	var app cellv1.App
	err := t.Client.Get(ctx, client.ObjectKey{Name: cp.Labels[cellv1.LabelRestoreTest]}, &app)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err == nil && cp.Spec.CopyOf != nil {
		before := app.DeepCopy()
		app.Status.RestoreTest = &cellv1.RestoreTest{At: metav1.NewTime(now), Backup: cp.Spec.CopyOf.Backup, Passed: passed, Message: result}
		if err := t.Client.Status().Patch(ctx, &app, client.MergeFrom(before)); err != nil {
			return err
		}
	}
	return client.IgnoreNotFound(t.Client.Delete(ctx, cp, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// dropData deletes what a removed copy of an app left: an app's removal
// keeps its namespace with its volumes and database as retained data,
// which for a copy nobody else deletes. A copy installed again under the
// name adopts the namespace first, so the delete conflicts and the data
// stays. Read past the cache: the operator only gets namespaces. The
// apps tested are those installed and those removed since, whose backup
// records stay: an app removed while its copy ran left the copy's data.
// ponytail: a copy's bucket stays; drop it as a removal with deleteData
// does once an app with a bucket is restore-tested.
func (t *RestoreTester) dropData(ctx context.Context, apps []cellv1.App) error {
	var backups cellv1.BackupList
	if err := t.Client.List(ctx, &backups); err != nil {
		return err
	}
	tested := map[string]bool{}
	for _, a := range apps {
		tested[a.Name] = true
	}
	for _, b := range backups.Items {
		tested[b.Spec.App] = true
	}
	for name := range tested {
		var ns corev1.Namespace
		err := t.Reader.Get(ctx, client.ObjectKey{Name: Namespace(name + restoreTestSuffix)}, &ns)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if ns.Labels[cellv1.LabelRestoreTest] != name || ns.Labels[cellv1.LabelRetained] != "true" || !ns.DeletionTimestamp.IsZero() {
			continue
		}
		err = t.Client.Delete(ctx, &ns, client.Preconditions{UID: &ns.UID, ResourceVersion: &ns.ResourceVersion})
		if client.IgnoreNotFound(err) != nil && !apierrors.IsConflict(err) {
			return err
		}
	}
	return nil
}

// copySize is what a copy of the app asks for on disk: what its volume
// claims ask for together, also those its chart makes, or its volumes and
// database as declared while it has none yet.
// ponytail: one disk's room for all of it; with several replicas on
// several machines, check each machine Longhorn would place one on.
func copySize(a *cellv1.App) int64 {
	var n int64
	for _, v := range a.Spec.Needs.Volumes {
		n += v.Size.Value()
	}
	if db := a.Spec.Needs.Database; db != nil {
		n += db.Size.Value()
	}
	if a.Status.Data != nil {
		n = max(n, a.Status.Data.Size.Value())
	}
	return n
}

// started is when the restore test of a copy started.
func started(cp *cellv1.App) time.Time {
	if at, err := time.Parse(time.RFC3339, cp.Annotations[restoreTestStarted]); err == nil {
		return at
	}
	return cp.CreationTimestamp.Time
}

// cpState says where a copy stands: its phase and why.
func cpState(a *cellv1.App) string {
	state := cmp.Or(string(a.Status.Phase), "not started")
	for _, c := range a.Status.Conditions {
		if c.Status == metav1.ConditionFalse && c.Message != "" {
			return state + ", " + c.Message
		}
	}
	return state
}
