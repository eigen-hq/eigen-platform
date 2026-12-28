package controller

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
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
// backup when the app is not healthy. One try a night for the same update, and
// a newer one waits for none (E-1608); a version that rolled back is left to a person. The app takes with it, or without a
// newer version, what else the catalog's entry brings it by now, as far as
// that gives it nothing new (E-1170; a person's assistant E-944); for the
// rest it asks an admin (newrights.go).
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
	return again(ctx, 5*time.Minute, "updating apps from the catalog", func(ctx context.Context) error {
		return errors.Join(u.look(ctx, time.Now()), u.Update(ctx, time.Now()), u.askRights(ctx, time.Now()))
	})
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
	if restarts, err := machineRestarts(ctx, u.Reader, now); err != nil || restarts {
		return err
	}
	entries, err := followedEntries(ctx, u.Reader, u.Catalog, now)
	if err != nil {
		return err
	}
	shipped, err := catalog.Entries(u.Catalog)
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
		// What is down right now waits for a later look (E-1458): the new
		// version would take the blame for what broke before it, and one that
		// went back never comes by itself again.
		if apimeta.IsStatusConditionFalse(app.Status.Conditions, condReady) {
			continue
		}
		if app.Spec.IsAssistant() && cell.CatalogOf(app, deploys.Items, shipped) == nil {
			log.FromContext(ctx).Info("an assistant is in no entry of the catalog, so it takes no updates", "app", app.Name)
		}
		entry := cell.NextUpdate(app, deploys.Items, entries, shipped, changes.Items)
		if entry == nil {
			continue
		}
		form, name := cell.Form(app, entry, deploys.Items, changes.Items)
		if err := u.record(ctx, app, entry, form, name, now, w.Night(now)); err != nil {
			return err
		}
	}
	return nil
}

func (u *Updater) record(ctx context.Context, app, entry *cellv1.App, form json.RawMessage, name string, now time.Time, night string) error {
	if form != nil {
		fits, err := u.fits(ctx, app, form)
		if err != nil {
			return err
		}
		if !fits {
			form = nil
		}
	}
	patch, labels, err := cell.UpdatePatch(app, entry, form, name)
	if err != nil || patch == nil {
		return err
	}
	reason := fmt.Sprintf("Update %s from %s to %s, the newest version of its image the catalog lets it take, in the cell's update window. ", app.Name, app.Spec.Version, entry.Spec.Version)
	if entry.Spec.Version == app.Spec.Version {
		reason = fmt.Sprintf("Run %s the way the catalog runs it by now, in the cell's update window. Its data and what people set stay. ", app.Name)
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:   updateName(app.Name, night, patch),
			Labels: labels,
			Annotations: map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10),
				cellv1.AnnotationAppUID: string(app.UID)},
		},
		Spec: cellv1.ChangeRequestSpec{
			App: app.Name, Action: actionUpdate, Risk: "medium", Patch: &apiextensionsv1.JSON{Raw: patch},
			Requester: cellv1.Requester{Kind: "Operator", Name: operatorName},
			Reason:    reason + "It backs the app up first and rolls back with that backup if the app is not healthy, or crashes within ten minutes.",
			Checks:    []cellv1.Check{updateWatch},
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyUpdates, At: ptr(metav1.NewTime(now)),
				AppUID: string(app.UID)},
		},
	}
	// It ran this night already, or is about to.
	if err := u.Client.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("update of %s: %w", app.Name, err)
	}
	return nil
}

// updateName is the update of app that makes patch on night, a day in the
// cell's time zone: one that failed waits for the next night, and another one
// is a change of its own, with a backup of its own. Short enough for a label
// at the longest name of an app (runLabels).
func updateName(app, night string, patch []byte) string {
	sum := sha256.Sum256(patch)
	return fmt.Sprintf("update-%s-%s-%x", app, night, sum[:3])
}

// fits tells whether the cluster takes app with form: an update goes without
// it otherwise.
func (u *Updater) fits(ctx context.Context, app *cellv1.App, form json.RawMessage) (bool, error) {
	next := app.DeepCopy()
	var err error
	if next.Spec, _, err = (cellv1.ChangeRequestSpec{Patch: &apiextensionsv1.JSON{Raw: form}}).Next(app); err != nil {
		return false, err
	}
	err = u.Client.Update(ctx, next, client.DryRunAll)
	if apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
		log.FromContext(ctx).Info("the catalog's form does not fit the app", "app", app.Name, "why", err.Error())
		return false, nil
	}
	return err == nil, client.IgnoreNotFound(err)
}

// updateWatch is what the operator's own update has to hold before it counts:
// an app that crashes a few minutes after its first healthy probe goes back
// too (E-1052). The app is held meanwhile, no other one waits for it.
var updateWatch = cellv1.Check{Kind: checkRestarts, For: 600}

// updatesFresh is how long an update by policy:updates holds: one that
// waited longer runs another night.
const updatesFresh = time.Hour

// updatePolicy says why the operator's update cr may not run on app, ""
// when it may: app still asks for it, and cr brings nothing beyond what an
// update from the catalog does by itself (E-1170).
func updatePolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	next, ok, err := cr.Spec.Next(app)
	switch {
	case cr.Spec.Requester.Kind != "Operator" || cr.Spec.Action != actionUpdate || gone:
		return "only an app that is installed updates by itself"
	case cr.Spec.Approval.AppUID != string(app.UID):
		return "app " + cr.Spec.App + " was installed again since this was decided"
	case !app.Spec.AutoUpdate || app.Spec.OwnTrial() || app.Spec.CopyOf != nil || app.Spec.Source.Image == nil:
		return "app " + cr.Spec.App + " no longer updates itself: a person decides"
	case !ok || err != nil:
		return "what the update changes cannot be read"
	case app.BeyondCatalog(next) != "":
		return "this update does not come by itself: " + app.BeyondCatalog(next)
	case cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > updatesFresh:
		return "this was decided too long ago; the update runs another night"
	}
	return ""
}
