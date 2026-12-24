package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Updater updates apps to the newest version the catalog lets them take while
// the cell's update window is open (E-380): the entry's own, or a release of
// its image the entry's rule follows (E-640, look). In the window an app that asks for it
// (autoUpdate), runs Ready with nothing else under way, is no personal app,
// copy or chart, comes from the catalog (E-636), and whose image the catalog has in a newer version gets an
// update of its version and digest, decided policy:updates, which the change
// controller checks again before it runs (byPolicy). The change backs the
// app up first and changes nothing when that fails; it rolls back with the
// backup when the app is not healthy. One try per app a night; a version
// that rolled back is left to a person.
type Updater struct {
	Client client.Client
	// Reader reads the window uncached.
	Reader  client.Reader
	Catalog fs.FS
	// Tags and Resolve ask the images' registries; nil: the public ones.
	Tags    func(ctx context.Context, repo string) ([]string, error)
	Resolve cell.Resolve
}

func (u *Updater) Start(ctx context.Context) error {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		if err := u.look(ctx, time.Now()); err != nil {
			ctrl.Log.Error(err, "looking for new releases of the catalog's apps")
		}
		if err := u.Update(ctx, time.Now()); err != nil {
			ctrl.Log.Error(err, "updating apps from the catalog")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Update records the updates due at now.
func (u *Updater) Update(ctx context.Context, now time.Time) error {
	w, err := cell.ReadUpdateWindow(ctx, u.Reader)
	if err != nil || !w.Open(now) {
		return err
	}
	// The platform first, the apps after it (E-750).
	if runs, err := platformUpdateRuns(ctx, u.Reader, now); err != nil || runs {
		return err
	}
	entries, err := followedEntries(ctx, u.Reader, u.Catalog, now)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	var changes cellv1.ChangeRequestList
	var deploys cellv1.DeployList
	if err := u.Client.List(ctx, &apps); err != nil {
		return err
	}
	if err := u.Client.List(ctx, &deploys); err != nil {
		return err
	}
	if err := u.Client.List(ctx, &changes); err != nil {
		return err
	}
	postponed, err := cell.ReadPostponed(ctx, u.Reader)
	if err != nil {
		return err
	}
	target, err := loadTarget(ctx, u.Reader)
	nowhere := err == nil && target == nil
	for i := range apps.Items {
		app := &apps.Items[i]
		// Without a place for its backup the update cannot start: it waits
		// for one instead of failing every night (E-910).
		if nowhere && app.Backed() {
			continue
		}
		if p, ok := postponed[app.Name]; ok && now.Before(p.Until) {
			continue
		}
		entry := cell.CatalogUpdate(app, deploys.Items, entries)
		if entry == nil || !cell.UpdateDue(app, entry.Spec.Version, changes.Items) {
			continue
		}
		if err := u.record(ctx, app, entry, now, w.Night(now)); err != nil {
			return err
		}
	}
	return nil
}

func (u *Updater) record(ctx context.Context, app, entry *cellv1.App, now time.Time, night string) error {
	v := entry.Spec.Version
	patch, err := json.Marshal(map[string]any{"version": v, "digests": map[string]any{v: entry.Spec.Digests[v]}})
	if err != nil {
		return err
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "update-" + app.Name + "-" + night,
			Labels: map[string]string{cell.LabelUpdateTo: v},
			Annotations: map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10),
				cellv1.AnnotationAppUID: string(app.UID)},
		},
		Spec: cellv1.ChangeRequestSpec{
			App: app.Name, Action: actionUpdate, Risk: "medium", Patch: &apiextensionsv1.JSON{Raw: patch},
			Requester: cellv1.Requester{Kind: "Operator", Name: operatorName},
			Reason: fmt.Sprintf("Update %s from %s to %s, the newest version of its image the catalog lets it take, in the cell's update window (E-380). "+
				"It backs the app up first and rolls back with that backup if the app is not healthy.", app.Name, app.Spec.Version, v),
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyUpdates, At: ptr(metav1.NewTime(now)),
				AppUID: string(app.UID)},
		},
	}
	// The name holds the night, in the cell's time zone: one try per app.
	if err := u.Client.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("update of %s: %w", app.Name, err)
	}
	return nil
}

// updatesFresh is how long an update by policy:updates holds: one that
// waited longer runs another night.
const updatesFresh = time.Hour

// updatePolicy says why the operator's update cr may not run on app, ""
// when it may: app still asks for it, and cr changes its version alone.
func updatePolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	by := cellv1.PolicyUpdates
	var patch map[string]json.RawMessage
	if cr.Spec.Patch != nil && json.Unmarshal(cr.Spec.Patch.Raw, &patch) != nil {
		patch = nil
	}
	_, hasVersion := patch["version"]
	switch {
	case cr.Spec.Requester.Kind != "Operator" || cr.Spec.Action != actionUpdate || gone:
		return by + " only updates an installed app, for the operator"
	case cr.Spec.Approval.AppUID != string(app.UID):
		return "app " + cr.Spec.App + " was installed again after " + by + " decided"
	case !app.Spec.AutoUpdate || app.Spec.OwnTrial() || app.Spec.CopyOf != nil || app.Spec.Source.Image == nil:
		return "app " + cr.Spec.App + " no longer updates itself: a person decides"
	case !hasVersion || len(patch) > 2 || len(patch) == 2 && patch["digests"] == nil:
		return by + " changes the version and its digest alone"
	case cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > updatesFresh:
		return by + " decided too long ago; the update runs another night"
	}
	return ""
}
