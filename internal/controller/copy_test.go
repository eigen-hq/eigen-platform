package controller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A copy starts like the app on a new cell, with keys of its own, and fills
// itself, its original's keys included (E-501), from the backup it names by
// a restore of its own, which goes with it (E-318). Its copyOf never changes.
func TestCopyOfApp(t *testing.T) {
	ctx := context.Background()
	orig := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-abacus"}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-abacus", Name: "secret-key"}, Data: map[string][]byte{"password": []byte("the-original-key")}}
	spec := cellv1.AppSpec{
		Version: "1.0",
		Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/abacus"}},
		Needs:   cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}}, Secrets: []string{"key"}},
		Access:  cellv1.Access{Subdomain: "abacus", Port: 8080, Auth: cellv1.Auth{Mode: "none"}},
		Backup:  cellv1.BackupPolicy{Schedule: "none"},
	}
	original := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "abacus"}, Spec: spec}
	for _, o := range []client.Object{orig, secret, original} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { removeApp(t, original) })
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "abacus-copy"}, Spec: *spec.DeepCopy()}
	app.Spec.CopyOf = &cellv1.CopyOf{App: "abacus", Backup: "abacus-1"}
	app.Spec.Access.Subdomain = "abacus-copy"
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeApp(t, app) })

	eventually(t, func() error {
		var s corev1.Secret
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-abacus-copy", Name: "secret-key"}, &s); err != nil {
			var a cellv1.App
			_ = k8s.Get(ctx, client.ObjectKeyFromObject(app), &a)
			return fmt.Errorf("%v; app %s %+v", err, a.Status.Phase, a.Status.Conditions)
		}
		if v := string(s.Data["password"]); v == "" || v == "the-original-key" {
			return fmt.Errorf("copy's secret %q", v)
		}
		return nil
	})
	// Its namespace names its original: its removal takes it along.
	var ns corev1.Namespace
	if err := k8s.Get(ctx, client.ObjectKey{Name: "app-abacus-copy"}, &ns); err != nil || ns.Annotations[cellv1.AnnotationCopyOf] != "abacus" {
		t.Errorf("copy's namespace: %v %v", err, ns.Annotations)
	}
	eventually(t, func() error {
		var list cellv1.RestoreList
		if err := k8s.List(ctx, &list); err != nil {
			return err
		}
		for _, rs := range list.Items {
			if rs.Spec.App == app.Name {
				if rs.Spec.Backup != "abacus-1" || len(rs.OwnerReferences) != 1 || rs.OwnerReferences[0].Name != app.Name {
					return fmt.Errorf("restore %+v %v", rs.Spec, rs.OwnerReferences)
				}
				return nil
			}
		}
		return fmt.Errorf("no restore of the copy yet")
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
		t.Fatal(err)
	}
	app.Spec.CopyOf.App = "other"
	if err := k8s.Update(ctx, app); err == nil {
		t.Error("copyOf changed")
	}
}

// A copy, also one of a database of the cell, never starts in a namespace
// another app left behind: its removal would delete it (E-318).
func TestCopyForeignNamespace(t *testing.T) {
	ctx := context.Background()
	left := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ledger-copy", Labels: map[string]string{cellv1.LabelRetained: "true"}}}
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-config"}, Data: map[string]string{"domain": "cell.test"}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "ledger-copy"}, Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "ledger", Backup: "ledger-1"},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	r := &AppReconciler{Client: fakeClient(k8s.Scheme(), left, config)}
	if _, wait, err := r.install(ctx, app, nil); err != nil || !strings.Contains(wait, "left behind") {
		t.Errorf("wait %q, err %v", wait, err)
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(left), left); err != nil || left.Annotations[cellv1.AnnotationCopyOf] != "" {
		t.Errorf("the namespace was taken over: %v %v", err, left.Annotations)
	}
}

// The install of an app that starts with data from a backup ends once the
// app runs with it, however long the data takes, and its own time starts
// only then (E-908). A certificate on its way counts against no app.
func TestInstallWithData(t *testing.T) {
	ctx, start := context.Background(), time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *metav1.Time { return ptr(metav1.NewTime(start.Add(d))) }
	const uid = "ab85aeed-0000"
	coming, dead, ok := certPrefix+beingIssued, "health check: connection refused", ""
	restore := func(phase cellv1.RunPhase, msg string, done *metav1.Time) *cellv1.RestoreStatus {
		return &cellv1.RestoreStatus{Phase: phase, Message: msg, CompletedAt: done}
	}
	for name, tc := range map[string]struct {
		plain  bool // no copy: an app that starts empty
		moved  bool // no copy: an app a move brought in, with its only data
		rs     *cellv1.RestoreStatus
		ready  string // why the app is not ready, "" when it is
		from   *metav1.Time
		after  time.Duration
		phase  cellv1.RunPhase
		says   string
		window *metav1.Time // where the health window starts then
		never  bool         // the app's settings name what the cell does not have
		remove bool         // someone removes the app meanwhile
	}{
		"empty and healthy":            {ready: ok, after: time.Minute, phase: cellv1.RunRunning, says: "setting the app up"},
		"the data takes hours":         {rs: restore(cellv1.RunRunning, "restoring volumes", nil), ready: dead, after: 5 * time.Hour, phase: cellv1.RunRunning, says: "bringing the data back"},
		"back and healthy":             {rs: restore(cellv1.RunCompleted, "", at(5*time.Hour)), ready: ok, after: 5*time.Hour + time.Minute, phase: cellv1.RunSucceeded, says: "healthy"},
		"back, its certificate coming": {rs: restore(cellv1.RunCompleted, "", at(time.Hour)), ready: coming, from: at(time.Hour), after: time.Hour + 9*time.Minute, phase: cellv1.RunRunning},
		"back, the certificate just came": {rs: restore(cellv1.RunCompleted, "", at(time.Hour)), ready: dead, after: time.Hour + 9*time.Minute, phase: cellv1.RunRunning,
			window: at(time.Hour + 9*time.Minute)},
		"back, no certificate for long": {rs: restore(cellv1.RunCompleted, "", at(time.Hour)), ready: coming, from: at(time.Hour + 10*time.Minute), after: time.Hour + 16*time.Minute, phase: cellv1.RunFailed,
			says: "its certificate is not there yet. Shop itself was not touched.", window: at(time.Hour + 10*time.Minute)},
		"the data did not come": {rs: restore(cellv1.RunFailed, "volumes: no space left", at(time.Hour)), ready: dead, after: time.Hour, phase: cellv1.RunFailed,
			says: "The install of Shop (copy) stopped: the data did not come back from the backup. Shop itself was not touched. The copy stays, so an agent can find out why; remove it to try again. Details: volumes: no space left."},
		"never set up": {rs: restore(cellv1.RunPending, "waiting for the app to be set up", nil), ready: "database: starting", after: 16 * time.Minute, phase: cellv1.RunFailed, says: "Shop itself was not touched"},
		"cannot run": {rs: restore(cellv1.RunPending, "waiting for the app to be set up", nil), never: true, ready: "workload: " + unfilled, after: 5 * time.Second, phase: cellv1.RunFailed,
			says: "The install of Shop (copy) stopped: " + unfilled + ". Shop itself was not touched. The copy stays, so an agent can find out why; remove it to try again. Details: placeholder"},
		"removed before its data comes":             {ready: "database: starting", remove: true, after: time.Minute, phase: cellv1.RunFailed, says: "The install stopped, because someone removes Shop (copy) again."},
		"removed while its data comes":              {rs: restore(cellv1.RunRunning, "restoring volumes", nil), ready: dead, remove: true, after: time.Minute, phase: cellv1.RunFailed, says: "someone removes Shop (copy) again"},
		"moved in, removed while its data comes":    {moved: true, rs: restore(cellv1.RunRunning, "restoring volumes", nil), ready: dead, remove: true, after: time.Minute, phase: cellv1.RunRunning, says: "bringing the data back"},
		"removed before it runs":                    {plain: true, ready: dead, remove: true, from: at(5 * time.Second), after: time.Minute, phase: cellv1.RunFailed, says: "someone removes", window: at(5 * time.Second)},
		"an empty app, certificate":                 {plain: true, ready: coming, from: at(5 * time.Second), after: 5*time.Minute + 10*time.Second, phase: cellv1.RunRunning},
		"an empty app, Let's Encrypt has a problem": {plain: true, ready: certPrefix + problemOfTheirs + " on 2026-12-24 08:06 UTC", from: at(5 * time.Second), after: 5*time.Minute + 10*time.Second, phase: cellv1.RunRunning},
		"an empty app, dead":                        {plain: true, ready: dead, from: at(5 * time.Second), after: 5*time.Minute + 10*time.Second, phase: cellv1.RunFailed, says: "stays installed", window: at(5 * time.Second)},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop-copy", UID: uid, Generation: 1}, Spec: cellv1.AppSpec{Title: "Shop (copy)", Source: cellv1.Source{Image: &cellv1.ImageSource{}},
			Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data"}}}}}
		if tc.moved {
			app.Annotations = map[string]string{cellv1.AnnotationMovedIn: cell.MovedInBackups, cellv1.AnnotationMovedInBackup: "shop-1"}
		} else if !tc.plain {
			app.Spec.CopyOf = &cellv1.CopyOf{App: "shop", Backup: "shop-1"}
		}
		app.Status.ObservedGeneration, app.Status.WorkloadGeneration = 1, 1
		cond := metav1.Condition{Type: condReady, Status: metav1.ConditionTrue, ObservedGeneration: 1}
		if tc.ready != "" {
			cond.Status, cond.Message = metav1.ConditionFalse, tc.ready
		}
		app.Status.Conditions = []metav1.Condition{cond}
		if tc.never {
			app.Status.Conditions = append(app.Status.Conditions, metav1.Condition{Type: condWorkload, Status: metav1.ConditionFalse, Reason: reasonUnfilled, ObservedGeneration: 1,
				Message: unfilled + cell.CauseDetails + "placeholder"})
		}
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "in"}, Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: actionInstall},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, AppUID: uid, AppliedAt: at(0), AppliedGeneration: 1, HealthFrom: tc.from}}
		objs := []client.Object{cr}
		if tc.remove {
			objs = append(objs, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "out"}, Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: actionRemove}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunPending}})
		}
		if tc.rs != nil {
			objs = append(objs, &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: fillName(app)}, Status: *tc.rs})
		}
		r := &ChangeReconciler{Client: fakeClient(k8s.Scheme(), objs...), Now: func() time.Time { return start.Add(tc.after) }}
		if err := r.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
			t.Fatal(err)
		}
		var phase cellv1.RunPhase
		var says string
		_, err := r.installed(ctx, cr, app, func(_ context.Context, p cellv1.RunPhase, msg string, _ time.Duration) (ctrl.Result, error) {
			phase, says = p, msg
			return ctrl.Result{}, nil
		}, func(_ context.Context, p cellv1.RunPhase, msg string) (ctrl.Result, error) {
			phase, says = p, msg
			return ctrl.Result{}, nil
		})
		if err != nil || phase != tc.phase || !strings.Contains(says, tc.says) || !cr.Status.HealthFrom.Equal(tc.window) {
			t.Errorf("%s: %s %q, window from %v, %v", name, phase, says, cr.Status.HealthFrom, err)
		}
	}

	// The restore that fills a removed copy ends in any step, one that brings
	// an app's own data back only before it touches the data.
	for step, stays := range map[string]bool{stepLookup: false, stepKeys: false, stepVolumes: true, stepDatabase: true} {
		for _, copied := range []bool{true, false} {
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop-copy", UID: uid}}
			if copied {
				app.Spec.CopyOf = &cellv1.CopyOf{App: "shop", Backup: "shop-1"}
			}
			rs := &cellv1.Restore{ObjectMeta: metav1.ObjectMeta{Name: "fill"}, Spec: cellv1.RestoreSpec{App: app.Name}, Status: cellv1.RestoreStatus{Phase: cellv1.RunRunning, Step: step, AppUID: uid}}
			c := fakeClient(k8s.Scheme(), app, rs)
			p := &restorePass{RestoreReconciler: &RestoreReconciler{Client: c}, rs: rs, app: app, holder: "Restore/fill", removing: true}
			_, err := p.sameApp(ctx)
			if goesOn := errors.Is(err, errNext); goesOn != (stays && !copied) || !goesOn && (err != nil || rs.Status.Phase != cellv1.RunFailed) {
				t.Errorf("removed at %s, copy %v: %s, %v", step, copied, rs.Status.Phase, err)
			}
		}
	}

	// The data comes back while the app's own install still holds it, and
	// under nothing else; a chart's once its volumes are there.
	for name, tc := range map[string]struct {
		holder, uid string
		helm, up    bool
		want        bool
	}{
		"its install":              {holder: "ChangeRequest/in", uid: uid, want: true},
		"another app's install":    {holder: "ChangeRequest/in", uid: "other"},
		"a backup":                 {holder: "Backup/b", uid: uid},
		"a chart still installing": {holder: "ChangeRequest/in", uid: uid, helm: true},
		"a chart that runs":        {holder: "ChangeRequest/in", uid: uid, helm: true, up: true, want: true},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop-copy", UID: uid}}
		if tc.helm {
			app.Spec.Source.Helm = &cellv1.HelmSource{}
		}
		if tc.up {
			app.Status.Conditions = []metav1.Condition{{Type: condWorkload, Status: metav1.ConditionTrue}}
		}
		c := fakeClient(k8s.Scheme(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "in"}, Spec: cellv1.ChangeRequestSpec{Action: actionInstall},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, AppUID: tc.uid}})
		if got, err := fillsUnder(ctx, c, app, tc.holder); err != nil || got != tc.want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
}
