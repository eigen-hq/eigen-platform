package controller

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

const (
	// restoreTestEvery is how often each app's newest backup is restored
	// as a copy and checked (E-275).
	restoreTestEvery = 7 * 24 * time.Hour
	// restoreTestAgain is when a test that could not run, or that a backup
	// failed, is tried again: what stood in the way, or the bad backup, is
	// often gone by the next day (E-476).
	restoreTestAgain = 24 * time.Hour
	// restoreTestFor is how long the copy has to be set up, and to come up
	// healthy once its data is back. The restore in between takes as long as
	// its data, a day at most.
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
// starts while the cell is degraded or under planned work (E-421) or a
// change runs or waits for room, and an app is tested only while its copy
// fits: on a machine whose disk keeps a quarter free, and in memory that really
// lies idle (E-909). The result
// is the app's status.restoreTest; a failed one warns through the health
// check. A test that could not run is no result: status.restoreTestHeld
// says what stood in the way (E-476). A copy reaches only its namespace,
// DNS and its bucket (E-318), so it mails nobody, and nobody reaches it.
type RestoreTester struct {
	Client client.Client
	// Reader reads the health status uncached.
	Reader client.Reader
	Now    func() time.Time
	// Early is how long after its data came back a copy that stops again and
	// again has failed; 0: only when its hour is up.
	Early time.Duration
	// began is when this run of the operator first looked: what stood in the
	// way before then may be gone, as after an update of the platform.
	began time.Time
}

func (t *RestoreTester) Start(ctx context.Context) error {
	return again(ctx, 5*time.Minute, "restore test", t.Test)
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
			if a.Annotations[trialDeploy] != "" {
				return nil // a deploy's trial (E-497): one copy at a time
			}
			return t.follow(ctx, a)
		}
	}
	now := t.now()
	if t.began.IsZero() {
		t.began = now
	}
	st, err := health.Load(ctx, t.Reader, now)
	if err != nil {
		return err
	}
	if st.State != health.StateOK {
		return nil
	}
	// What somebody asked for goes first: a test beside it takes the room and
	// the disks' speed from it (E-909). An install that has waited for room for
	// a day may be forgotten: the backups are looked after all the same (E-1243).
	var changes cellv1.ChangeRequestList
	if err := t.Client.List(ctx, &changes); err != nil {
		return err
	}
	for _, c := range changes.Items {
		if c.Status.Phase == cellv1.RunRunning || c.Status.Phase == cellv1.RunPending && c.Status.Code == cellv1.CodeNoRoom && now.Sub(c.CreationTimestamp.Time) < 24*time.Hour {
			return nil
		}
	}
	disk, longhorn, err := health.Room(ctx, t.Reader)
	if err != nil {
		return err
	}
	machines, err := roomNow(ctx, t.Reader)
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
		// refuses one, which would change the live data. An assistant's
		// copy would act with its person's sign-in (E-503).
		if !a.Backed() || a.Spec.Needs.SharedDatabase != "" || a.Spec.IsAssistant() || !a.DeletionTimestamp.IsZero() || a.Status.Phase != cellv1.PhaseReady || last == nil ||
			!copyName.MatchString(a.Name+restoreTestSuffix) || !restoreTestDue(a, now, t.began) {
			continue
		}
		if size := copySize(a); longhorn && size > disk {
			if err := t.hold(ctx, a, fmt.Sprintf("a copy of it needs %s of disk on one machine, and the most any has free for it is %s",
				health.Bytes(size), health.Bytes(max(disk, 0)))); err != nil {
				return err
			}
			continue
		}
		spec := a.CopySpec(last.Name, restoreTestSuffix, "restore test")
		if f := machines.Clone().Judge(room.Wish{Name: a.Name + restoreTestSuffix, Spec: &spec})[0]; f.Fits == room.No && f.Code != room.Disk {
			if err := t.hold(ctx, a, "there is no room for a copy of it right now. "+f.Why); err != nil {
				return err
			}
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
	err = t.Client.Create(ctx, cp)
	if apierrors.IsInvalid(err) {
		// The others get their turn.
		return t.hold(ctx, due, "the platform could not make a copy of it to try. That is a mistake of the platform and says nothing about the backup"+cell.CauseDetails+err.Error())
	}
	return client.IgnoreAlreadyExists(err)
}

// restoreTestDue tells whether the app's next restore test may start: a
// week after one that passed, a day after a failed one or a try that could
// not run, and such a try at once after the operator began anew.
func restoreTestDue(a *cellv1.App, now, began time.Time) bool {
	every := restoreTestEvery
	if t := a.Status.RestoreTest; t != nil && !t.Passed {
		every = restoreTestAgain
	}
	return (a.Status.RestoreTest == nil || now.Sub(a.Status.RestoreTest.At.Time) >= every) &&
		(a.Status.RestoreTestHeld == nil || a.Status.RestoreTestHeld.At.Time.Before(began) || now.Sub(a.Status.RestoreTestHeld.At.Time) >= restoreTestAgain)
}

// hold notes why the app's restore test could not run. The last result
// stays: it is still the last thing known about the app's backups.
func (t *RestoreTester) hold(ctx context.Context, app *cellv1.App, why string) error {
	before := app.DeepCopy()
	app.Status.RestoreTestHeld = &cellv1.RestoreTestHeld{At: metav1.NewTime(t.now()), Message: why}
	return t.Client.Status().Patch(ctx, app, client.MergeFrom(before))
}

// follow ends a restore test once its copy is healthy, its restore failed,
// or its hour is up: the result goes to the app, the copy goes. Only what
// speaks against the backup is a failed test; anything else that kept the
// copy from coming up is a test that could not run.
func (t *RestoreTester) follow(ctx context.Context, cp *cellv1.App) error {
	if !cp.DeletionTimestamp.IsZero() {
		return nil
	}
	v, err := t.verdict(ctx, cp)
	if err != nil || !v.done {
		return err
	}
	result, held, passed := v.result, v.held, v.passed
	var app cellv1.App
	err = t.Client.Get(ctx, client.ObjectKey{Name: cp.Labels[cellv1.LabelRestoreTest]}, &app)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err == nil && cp.Spec.CopyOf != nil {
		if held != "" {
			err = t.hold(ctx, &app, held)
		} else {
			before := app.DeepCopy()
			app.Status.RestoreTest = &cellv1.RestoreTest{At: metav1.NewTime(t.now()), Backup: cp.Spec.CopyOf.Backup, Passed: passed, Message: result}
			app.Status.RestoreTestHeld = nil
			err = t.Client.Status().Patch(ctx, &app, client.MergeFrom(before))
		}
		if err != nil {
			return err
		}
	}
	return client.IgnoreNotFound(t.Client.Delete(ctx, cp, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// verdict is what a copy with a backup's data showed: that it runs, what
// speaks against the backup or the version it runs, or what held it up and
// says nothing about either.
type verdict struct {
	done, passed bool
	result, held string
	// restore says the result is about the restore, not about the app.
	restore bool
}

func (t *RestoreTester) verdict(ctx context.Context, cp *cellv1.App) (v verdict, err error) {
	var restores cellv1.RestoreList
	if err := t.Client.List(ctx, &restores, client.MatchingLabels{cellv1.LabelApp: cp.Name}); err != nil {
		return v, err
	}
	var rs cellv1.RestoreStatus
	if len(restores.Items) > 0 {
		rs = restores.Items[0].Status
	}
	// The copy is up before its data is back, and empty then: only what it
	// does with the data counts.
	restored, since := rs.Phase == cellv1.RunCompleted, started(cp)
	if restored && rs.CompletedAt != nil {
		since = rs.CompletedAt.Time
	}
	switch took := t.now().Sub(since); {
	case restored && cp.Status.Phase == cellv1.PhaseReady:
		v.passed, v.result = true, "the copy came up healthy"
	case rs.Phase == cellv1.RunFailed && rs.Blocked:
		v.held = rs.Message
	case rs.Phase == cellv1.RunFailed:
		v.result, v.restore = cell.DataNotBack+rs.Message, true
	case restored && t.Early > 0 && took > t.Early && took <= restoreTestFor:
		if v.result, _, err = t.unhealthy(ctx, cp); err != nil || v.result == "" {
			return v, err
		}
	case took <= restoreTestFor, rs.Phase == cellv1.RunRunning && took <= restoreTestAgain:
		return v, nil
	case rs.Phase == cellv1.RunRunning:
		// One stuck restore must not keep every other app from its test.
		v.held = "bringing the data back took longer than a day Details: " + rs.Message
	case !restored:
		v.held = "the copy was not ready within an hour Details: " + cpState(cp)
	default:
		if v.result, v.held, err = t.unhealthy(ctx, cp); err != nil {
			return v, err
		}
	}
	v.done = true
	return v, nil
}

// unhealthy says why a copy that has its data back did not come up: failed
// when the app stops again and again on that data or answers with an
// error, held when the cell kept it from running or it still starts.
func (t *RestoreTester) unhealthy(ctx context.Context, cp *cellv1.App) (failed, held string, err error) {
	var pods corev1.PodList
	if err := t.Reader.List(ctx, &pods, client.InNamespace(Namespace(cp.Name))); err != nil {
		return "", "", err
	}
	for _, p := range pods.Items {
		if p.Status.Phase == corev1.PodSucceeded || slices.ContainsFunc(p.OwnerReferences, func(o metav1.OwnerReference) bool { return o.Kind == "Job" }) {
			continue
		}
		for _, c := range p.Status.Conditions {
			if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
				return "", "no machine had room for a copy of the app Details: " + c.Message, nil
			}
		}
		for _, c := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
			if w := c.State.Waiting; w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff") {
				return "", "the app could not be downloaded again to try it Details: image " + c.Image, nil
			}
			end := cmp.Or(c.State.Terminated, c.LastTerminationState.Terminated)
			if c.Ready || end == nil || end.ExitCode == 0 {
				continue
			}
			if end.Reason == "OOMKilled" {
				return "", "the copy ran out of memory", nil
			}
			failed = fmt.Sprintf("the data came back, but the app does not start with it Details: %s stopped %s, last with exit code %d", c.Name, cell.Count(int(max(c.RestartCount, 1)), "time"), end.ExitCode)
		}
	}
	if failed != "" {
		return failed, "", nil
	}
	state := cpState(cp)
	if c := apimeta.FindStatusCondition(cp.Status.Conditions, condReady); c != nil && strings.HasPrefix(c.Message, probeAnswered) {
		return "the data came back, but the app does not work with it Details: " + state, "", nil
	}
	why, err := podWarning(ctx, t.Reader, Namespace(cp.Name), cp.Name)
	return "", "the copy was still starting an hour after its data came back Details: " + cmp.Or(why, state), err
}

// dropData deletes what a removed copy of an app left as retained data. A
// copy's removal takes the namespace made for it along (E-318); only a
// namespace without the copy's mark stays behind for this. A copy
// installed again under the name adopts the namespace first, so the
// delete conflicts and the data stays. Read past the cache: the operator
// only gets namespaces. The apps tested are those installed and those
// removed since, whose backup records stay: an app removed while its copy
// ran left the copy's data.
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
