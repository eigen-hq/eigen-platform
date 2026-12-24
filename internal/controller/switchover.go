package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// mailStore is the mail server's volume (deploy/base/mail.yaml).
const mailStore = "mail-store"

// annotationMove is on the mover's pods the move they work for, and on the
// mail server's volume the move it grew for with its size before.
var annotationMove = cellv1.GroupVersion.Group + "/move"

// Switchover runs the mover (deploy/base/mover.yaml) while a company moves
// over from Microsoft or Google (E-960), as the platform API asks for it in
// ConfigMap cell.Switchover: with a volume as large as the mail that comes,
// and with room for that mail in the mail server's. Afterwards both the
// mover and its volume are gone.
type Switchover struct {
	Client client.Client
	// Reader reads the volumes uncached.
	Reader client.Reader
	// idle: no move runs, and nothing of the last one is left.
	idle bool
}

func (s *Switchover) Start(ctx context.Context) error {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		if err := s.Sync(ctx); err != nil {
			ctrl.Log.Error(err, "running the mover")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Sync brings the mover and the volumes to what the API asks for.
func (s *Switchover) Sync(ctx context.Context) error {
	var cm corev1.ConfigMap
	if err := s.Client.Get(ctx, system(cell.Switchover), &cm); client.IgnoreNotFound(err) != nil {
		return err
	}
	var d appsv1.Deployment
	if err := s.Client.Get(ctx, system(cell.Mover), &d); err != nil {
		return client.IgnoreNotFound(err) // the install has not brought it yet
	}
	run := cm.Data[cell.SwitchoverRuns]
	up := d.Spec.Replicas == nil || *d.Spec.Replicas > 0
	// One somebody started by hand goes down again.
	if run == "" && !up && s.idle {
		return nil
	}
	s.idle = false
	if run == "" {
		if up {
			if err := patchService(ctx, s.Client, cell.Mover, `{"spec":{"replicas":0}}`); err != nil {
				return err
			}
		}
		// It goes once the pod has let go of it.
		err := s.Client.Delete(ctx, &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Mover}})
		s.idle = !up && apierrors.IsNotFound(err)
		return client.IgnoreNotFound(err)
	}
	mail, err := strconv.ParseInt(cm.Data[cell.SwitchoverRoom], 10, 64)
	if err != nil || mail < 0 {
		return fmt.Errorf("ConfigMap %s: %s is %q", cell.Switchover, cell.SwitchoverRoom, cm.Data[cell.SwitchoverRoom])
	}
	cfg, err := cell.LoadConfig(ctx, s.Client)
	if err != nil {
		return err
	}
	// Other storage keeps to no size and cannot change one.
	grows := cfg.Storage == "longhorn"
	ready, err := s.moverClaim(ctx, 5*giB+mail, grows)
	if err != nil {
		return err
	}
	if grows && mail > 0 {
		if err := s.growMail(ctx, run, mail); err != nil {
			return err
		}
	}
	if !ready || up && d.Spec.Template.Annotations[annotationMove] == run {
		return nil
	}
	// A move of its own gets a pod of its own: the key it reads at its start
	// is another one.
	return patchService(ctx, s.Client, cell.Mover, fmt.Sprintf(`{"spec":{"replicas":1,"template":{"metadata":{"annotations":{%q:%q}}}}}`, annotationMove, run))
}

// moverClaim makes the mover's volume, or grows it when more people came
// along; not ready while the last move's still goes away.
func (s *Switchover) moverClaim(ctx context.Context, size int64, grows bool) (ready bool, err error) {
	want := *resource.NewQuantity((size+giB-1)/giB*giB, resource.BinarySI)
	var claim corev1.PersistentVolumeClaim
	if err := s.Reader.Get(ctx, system(cell.Mover), &claim); apierrors.IsNotFound(err) {
		return true, createOnce(ctx, s.Client, &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Mover, Labels: map[string]string{"app.kubernetes.io/name": cell.Mover}},
			Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: want}}},
		})
	} else if err != nil {
		return false, err
	}
	if claim.DeletionTimestamp != nil {
		return false, nil
	}
	if !grows || want.Cmp(claim.Spec.Resources.Requests[corev1.ResourceStorage]) <= 0 {
		return true, nil
	}
	return true, s.resize(ctx, &claim, want)
}

// growMail makes the mail server's volume larger by the mail that comes and
// its index, once per move: its size before stays noted on it.
func (s *Switchover) growMail(ctx context.Context, run string, mail int64) error {
	var claim corev1.PersistentVolumeClaim
	if err := s.Reader.Get(ctx, system(mailStore), &claim); err != nil {
		return client.IgnoreNotFound(err) // no mail server of its own
	}
	have := claim.Spec.Resources.Requests[corev1.ResourceStorage]
	before := have.Value()
	if of, size, ok := strings.Cut(claim.Annotations[annotationMove], " "); ok && of == run {
		n, err := strconv.ParseInt(size, 10, 64)
		if err != nil {
			return fmt.Errorf("volume %s: annotation %s: %w", mailStore, annotationMove, err)
		}
		before = n
	}
	want := *resource.NewQuantity((before+mail+mail/4+giB-1)/giB*giB, resource.BinarySI)
	if want.Cmp(have) <= 0 {
		return nil
	}
	if claim.Annotations == nil {
		claim.Annotations = map[string]string{}
	}
	old := claim.DeepCopy()
	claim.Annotations[annotationMove] = fmt.Sprintf("%s %d", run, before)
	claim.Spec.Resources.Requests[corev1.ResourceStorage] = want
	return s.Client.Patch(ctx, &claim, client.MergeFrom(old))
}

func (s *Switchover) resize(ctx context.Context, claim *corev1.PersistentVolumeClaim, to resource.Quantity) error {
	before := claim.DeepCopy()
	claim.Spec.Resources.Requests[corev1.ResourceStorage] = to
	return s.Client.Patch(ctx, claim, client.MergeFrom(before))
}
