package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
// that rolled back is left to a person. A person's assistant takes with it,
// or without a newer version, how the catalog runs it by now (E-944).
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
		return errors.Join(u.look(ctx, time.Now()), u.Update(ctx, time.Now()))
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
		if entry == nil {
			entry = cell.FormUpdate(app, deploys.Items, entries, changes.Items)
		} else if !cell.UpdateDue(app, entry.Spec.Version, changes.Items) {
			entry = nil
		}
		if entry == nil {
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
	what := map[string]any{}
	labels := map[string]string{}
	reason := fmt.Sprintf("Update %s from %s to %s, the newest version of its image the catalog lets it take, in the cell's update window (E-380). ", app.Name, app.Spec.Version, v)
	if v == app.Spec.Version {
		reason = fmt.Sprintf("Run %s the way the catalog runs it by now, in the cell's update window (E-944). What it knows and what its person set stay. ", app.Name)
	} else {
		what["version"], what["digests"] = v, map[string]any{v: entry.Spec.Digests[v]}
		labels[cell.LabelUpdateTo] = v
	}
	if form, name := cell.AssistantForm(app, entry); form != nil {
		what["source"], labels[cell.LabelUpdateForm] = form, name
	}
	patch, err := json.Marshal(what)
	if err != nil {
		return err
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "update-" + app.Name + "-" + night,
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
	// The name holds the night, in the cell's time zone: one try per app.
	if err := u.Client.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("update of %s: %w", app.Name, err)
	}
	return nil
}

// updateWatch is what the operator's own update has to hold before it counts:
// an app that crashes a few minutes after its first healthy probe goes back
// too (E-1052). The app is held meanwhile, no other one waits for it.
var updateWatch = cellv1.Check{Kind: checkRestarts, For: 600}

// updatesFresh is how long an update by policy:updates holds: one that
// waited longer runs another night.
const updatesFresh = time.Hour

// updatePolicy says why the operator's update cr may not run on app, ""
// when it may: app still asks for it, and cr changes its version alone, on
// a person's assistant also how it runs (E-944).
func updatePolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	by := cellv1.PolicyUpdates
	var patch map[string]json.RawMessage
	if cr.Spec.Patch != nil && json.Unmarshal(cr.Spec.Patch.Raw, &patch) != nil {
		patch = nil
	}
	_, hasVersion := patch["version"]
	_, hasForm := patch["source"]
	for _, k := range []string{"version", "digests", "source"} {
		delete(patch, k)
	}
	switch {
	case cr.Spec.Requester.Kind != "Operator" || cr.Spec.Action != actionUpdate || gone:
		return by + " only updates an installed app, for the operator"
	case cr.Spec.Approval.AppUID != string(app.UID):
		return "app " + cr.Spec.App + " was installed again after " + by + " decided"
	case !app.Spec.AutoUpdate || app.Spec.OwnTrial() || app.Spec.CopyOf != nil || app.Spec.Source.Image == nil:
		return "app " + cr.Spec.App + " no longer updates itself: a person decides"
	case !hasVersion && !hasForm || len(patch) > 0 || hasForm && !app.Spec.IsAssistant():
		return by + " changes the version and its digest alone"
	case cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > updatesFresh:
		return by + " decided too long ago; the update runs another night"
	}
	return ""
}
