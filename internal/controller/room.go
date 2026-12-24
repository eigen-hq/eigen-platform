package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

const (
	// roomFull is the share of a volume in use from which it gets more room.
	// Under health's warning, so nobody hears of what the rule solves.
	roomFull = 0.85
	// roomADay is how often an app gets more within a day: one that fills
	// five times its room in that time may write without end, and someone
	// looks first.
	roomADay = 4
)

// RoomKeeper gives what runs full more room before it stops (E-942): the
// volumes and the database of an app, the mailboxes, the images of own apps
// and the platform's own data. A size in a manifest is a guess from the day of the install, and
// nobody watches it afterwards. Longhorn takes from the disk only what is
// written, so a larger volume costs nothing by itself; the machines' disks
// are the limit, and health warns where they are reached.
//
// An app's room is a change like every other, decided policy:room. The
// platform's own volumes grow in place, as the files' does (FileRoom).
type RoomKeeper struct {
	Client client.Client
	// Reader reads uncached.
	Reader  client.Reader
	Metrics health.Query
}

func (k *RoomKeeper) Start(ctx context.Context) error {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		if err := k.Pass(ctx, time.Now()); err != nil {
			ctrl.Log.Error(err, "making room before volumes run full")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Pass looks once.
func (k *RoomKeeper) Pass(ctx context.Context, now time.Time) error {
	cfg, err := cell.LoadConfig(ctx, k.Reader)
	if err != nil || cfg.Storage != "longhorn" {
		return err // a volume on a machine's own disk has no size of its own
	}
	vols, err := cell.Volumes(ctx, k.Metrics)
	if err != nil {
		return err
	}
	apps := map[string][]cell.Volume{}
	var own []cell.Volume
	for _, v := range vols {
		if v.Full < roomFull {
			continue
		}
		if app, ok := strings.CutPrefix(v.Namespace, "app-"); ok {
			apps[app] = append(apps[app], v)
		} else if (v.Namespace == cell.SystemNamespace && v.Claim != bucketBlock) || v.Namespace == buildNamespace {
			own = append(own, v)
		}
	}
	if len(apps)+len(own) == 0 {
		return nil
	}
	room, ok, err := health.Room(ctx, k.Reader)
	if err != nil || !ok {
		return err
	}
	var errs []error
	for _, v := range own {
		more, err := k.growOwn(ctx, v, room)
		room -= more
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", v.Claim, err))
		}
	}
	if len(apps) == 0 {
		return errors.Join(errs...)
	}
	var changes cellv1.ChangeRequestList
	if err := k.Client.List(ctx, &changes); err != nil {
		return errors.Join(append(errs, err)...)
	}
	for name, full := range apps {
		var app cellv1.App
		if err := k.Client.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
			if !apierrors.IsNotFound(err) {
				errs = append(errs, err)
			}
			continue
		}
		more, err := k.growApp(ctx, &app, full, changes.Items, room, now)
		room -= more
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// larger is the size after size: half as much again in whole GiB, less where
// the disks have less, and size itself where they have none.
func larger(size, room int64) int64 {
	next := (size + max(giB, size/2) + giB - 1) / giB * giB
	return max(size, min(next, (size+room)/giB*giB))
}

// growing tells whether a volume that asks for size is on its way there: its
// filesystem is a little smaller than the volume once it has arrived.
func growing(size resource.Quantity, v cell.Volume) bool {
	return float64(size.Value()) > 1.2*float64(v.Size)
}

// growOwn gives a volume of the platform more room and says how much.
func (k *RoomKeeper) growOwn(ctx context.Context, v cell.Volume, room int64) (int64, error) {
	var claim corev1.PersistentVolumeClaim
	if err := k.Reader.Get(ctx, client.ObjectKey{Namespace: v.Namespace, Name: v.Claim}, &claim); err != nil {
		return 0, client.IgnoreNotFound(err)
	}
	var obj client.Object = &claim
	have := *claim.Spec.Resources.Requests.Storage()
	patch := func(size string) any {
		return map[string]any{"spec": map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": size}}}}
	}
	if name := claim.Labels["cnpg.io/cluster"]; name != "" {
		// CloudNativePG grows the volumes of its database, the standby's too.
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(gvkCluster)
		if err := k.Reader.Get(ctx, client.ObjectKey{Namespace: v.Namespace, Name: name}, u); err != nil {
			return 0, client.IgnoreNotFound(err)
		}
		s, _, _ := unstructured.NestedString(u.Object, "spec", "storage", "size")
		size, err := resource.ParseQuantity(s)
		if err != nil {
			return 0, fmt.Errorf("its size: %w", err)
		}
		obj, have = u, size
		patch = func(size string) any {
			return map[string]any{"spec": map[string]any{"storage": map[string]any{"size": size}}}
		}
	}
	next := larger(have.Value(), room)
	if growing(have, v) || next <= have.Value() {
		return 0, nil
	}
	raw, err := json.Marshal(patch(resource.NewQuantity(next, resource.BinarySI).String()))
	if err != nil {
		return 0, err
	}
	if err := k.Client.Patch(ctx, obj, client.RawPatch("application/merge-patch+json", raw)); err != nil {
		return 0, err
	}
	ctrl.Log.Info("more room before it ran full", "claim", v.Claim, "full", percent(v.Full), "from", have.String(), "to", health.Bytes(next))
	return next - have.Value(), nil
}

func percent(f float64) string { return fmt.Sprintf("%d %%", int(f*100)) }

// growApp records the change that gives app's full volumes more room and says
// how much it takes.
func (k *RoomKeeper) growApp(ctx context.Context, app *cellv1.App, full []cell.Volume, changes []cellv1.ChangeRequest, room int64, now time.Time) (int64, error) {
	if roomNotOurs(app) != "" {
		return 0, nil
	}
	today := 0
	for i := range changes {
		cr := &changes[i]
		if cr.Spec.App != app.Name {
			continue
		}
		if !cr.Status.Phase.Ended() && cr.Spec.Approval.Decision == "Approved" {
			return 0, nil // it may be a larger size already
		}
		if cr.Spec.Approval.By == cellv1.PolicyRoom && now.Sub(cr.CreationTimestamp.Time) < 24*time.Hour {
			today++
		}
	}
	if today >= roomADay {
		return 0, nil
	}
	next := *app.Spec.DeepCopy()
	var said []string
	var more int64
	grow := func(what, has string, size *resource.Quantity, v cell.Volume) {
		was := size.Value()
		to := larger(was, room-more)
		if growing(*size, v) || to <= was {
			return
		}
		more += to - was
		*size = *resource.NewQuantity(to, resource.BinarySI)
		said = append(said, fmt.Sprintf("%s filled %s of %d GB and %s %d GB now", what, percent(v.Full), (was+giB-1)/giB, has, to/giB))
	}
	needs := map[string]any{}
	for _, v := range full {
		if i := slices.IndexFunc(next.Needs.Volumes, func(n cellv1.Volume) bool { return n.Name == v.Claim }); i >= 0 {
			grow("its files ("+v.Claim+")", "have", &next.Needs.Volumes[i].Size, v)
			needs["volumes"] = next.Needs.Volumes
		} else if d := next.Needs.Database; d != nil && needs["database"] == nil &&
			(v.Claim == mysqlName || app.Postgres() && strings.HasPrefix(v.Claim, dbCluster+"-")) {
			size := d.Room()
			grow("its database", "has", &size, v)
			needs["database"] = map[string]any{"size": size}
		}
	}
	if len(said) == 0 {
		return 0, nil
	}
	patch, err := json.Marshal(map[string]any{"needs": needs})
	if err != nil {
		return 0, err
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name: "room-" + app.Name + "-" + now.UTC().Format("20060102-1504"),
			Annotations: map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10),
				cellv1.AnnotationAppUID: string(app.UID)},
		},
		Spec: cellv1.ChangeRequestSpec{
			App: app.Name, Action: actionUpdate, Risk: "low", Patch: &apiextensionsv1.JSON{Raw: patch},
			Requester: cellv1.Requester{Kind: "Operator", Name: operatorName},
			Reason:    fmt.Sprintf("%s was running out of room, so it got more before it stopped: %s.", cmp.Or(app.Spec.Title, app.Name), strings.Join(said, ", ")),
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyRoom, At: ptr(metav1.NewTime(now)),
				AppUID: string(app.UID)},
		},
	}
	return more, k.Client.Create(ctx, cr)
}

// roomNotOurs says why the rule leaves app as it is, "" when it does not: a
// trial of one person must not take the disk the company's apps live on, and
// a copy goes again.
func roomNotOurs(app *cellv1.App) string {
	switch {
	case app.Spec.OwnTrial():
		return "it is one person's own app"
	case app.Spec.CopyOf != nil:
		return "it is a copy"
	}
	return ""
}

// roomPolicy says why the operator's change cr may not run on app, "" when it
// may: it gives the app more room and does nothing else.
func roomPolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	by := cellv1.PolicyRoom
	switch {
	case cr.Spec.Requester.Kind != "Operator" || gone:
		return by + " only gives an installed app more room, for the operator"
	case cr.Spec.Approval.AppUID != string(app.UID):
		return "app " + cr.Spec.App + " was installed again after " + by + " decided"
	case roomNotOurs(app) != "":
		return by + " leaves " + cr.Spec.App + " as it is: " + roomNotOurs(app)
	case !cr.Spec.OnlyGrows(app.Spec):
		return by + " gives more room and changes nothing else"
	case cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > updatesFresh:
		return by + " decided too long ago; the operator looks again"
	}
	return ""
}
