package controller

import (
	"context"
	"fmt"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	// pullRefused is how long a registry may refuse an image before the
	// change ends, a few of the kubelet's tries.
	pullRefused = 5 * time.Minute
	// pullWait is how long a download may take before the change goes on
	// without it.
	pullWait = 30 * time.Minute
)

// pull has the change's new images on the app's machine while the app still
// runs: its old pod stops before the new one starts, so an image nobody can
// download would keep it away for the whole health window (E-1052). Only a
// refused image ends the change. Whatever else goes wrong here stops none:
// it goes on as if there were no such step, and the health check decides.
func (p *changePass) pull(ctx context.Context) (ctrl.Result, error) {
	if p.cr.Status.Backup != "" || p.action != actionUpdate || GateImage == "" {
		return ctrl.Result{}, errNext
	}
	next, ok, err := p.cr.Spec.Next(p.app)
	if err != nil || !ok {
		return ctrl.Result{}, errNext // apply says what is wrong with it
	}
	had := imagesOf(p.app.Name, p.app.Spec)
	images := slices.DeleteFunc(imagesOf(p.app.Name, next), func(i string) bool { return slices.Contains(had, i) })
	if len(images) == 0 {
		return ctrl.Result{}, errNext
	}
	var pods corev1.PodList
	if err := apiReader(p.Reader, p).List(ctx, &pods, client.InNamespace(Namespace(p.app.Name))); err != nil {
		return ctrl.Result{}, err
	}
	at := slices.IndexFunc(pods.Items, func(o corev1.Pod) bool {
		return onMachine(&o) && o.Labels[cellv1.LabelApp] == p.app.Name && !cell.PlatformPod(o.Labels)
	})
	if at < 0 {
		return ctrl.Result{}, errNext // it does not run: nothing stops
	}
	job := pullJob(p.app, p.cr.Name, pods.Items[at].Spec.NodeName, images)
	if ok, err := ensureChild(ctx, p, job, string(p.cr.UID)); apierrors.IsInvalid(err) || apierrors.IsForbidden(err) {
		ctrl.LoggerFrom(ctx).Error(err, "downloading the images ahead", "job", job.Name)
		return ctrl.Result{}, errNext
	} else if err != nil || !ok {
		return ctrl.Result{RequeueAfter: changeWait}, err
	}
	if slices.ContainsFunc(job.Status.Conditions, func(c batchv1.JobCondition) bool {
		return c.Status == corev1.ConditionTrue && (c.Type == batchv1.JobComplete || c.Type == batchv1.JobFailed)
	}) {
		return ctrl.Result{}, errNext
	}
	if made := job.CreationTimestamp; !made.IsZero() && p.now().Sub(made.Time) > pullRefused {
		mine := slices.DeleteFunc(pods.Items, func(o corev1.Pod) bool { return o.Labels[batchv1.JobNameLabel] != job.Name })
		if len(mine) == 0 {
			return ctrl.Result{}, errNext
		}
		for _, o := range mine {
			for _, st := range o.Status.ContainerStatuses {
				if w := st.State.Waiting; w != nil && slices.Contains([]string{"ErrImagePull", "ImagePullBackOff", "InvalidImageName"}, w.Reason) {
					if err := p.deleteDirect(ctx, job); err != nil {
						return ctrl.Result{}, err
					}
					return p.end(ctx, cellv1.RunFailed, cell.Failure{What: subject(p.cr, p.app) + " did not start", Why: "its new version could not be downloaded",
						State: "Nothing changed, and the app ran all the time", Next: "Try it again later, or choose another version", Raw: w.Message}.String())
				}
			}
		}
	}
	return p.set(ctx, cellv1.RunRunning, "downloading the new version", changeWait)
}

// imagesOf are the images an image app of this spec runs; none when a name
// holds what only the running app knows.
func imagesOf(name string, spec cellv1.AppSpec) []string {
	if spec.Source.Image == nil {
		return nil
	}
	src := cellv1.ImageSource{Repository: spec.Source.Image.Repository, Tag: spec.Source.Image.Tag}
	for _, c := range spec.Source.Image.Containers {
		src.Containers = append(src.Containers, cellv1.Container{Name: c.Name, Repository: c.Repository, Tag: c.Tag})
	}
	src, err := cell.Render(src, cell.AppData(name, &spec))
	if err != nil {
		return nil
	}
	var images []string
	for _, o := range imageWorkload(&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, src, "", nil, nil) {
		if d, ok := o.(*appsv1.Deployment); ok {
			for _, c := range d.Spec.Template.Spec.Containers {
				images = append(images, c.Image)
			}
		}
	}
	slices.Sort(images)
	return slices.Compact(images)
}

// images has the machine download what a new app runs while its volumes are
// made and attached, instead of after: a pod asks for its images only once it
// has its volumes (E-1236). The database's come first, since the app waits for
// it. Nothing waits for the Job, and an app that has none installs as well: it
// downloads what is missing itself.
func (p *installPass) images(ctx context.Context) (string, error) {
	if GateImage == "" || !p.fresh() || p.app.Status.ObservedGeneration != 0 || p.app.Spec.CopyOf != nil {
		return "", nil
	}
	images := []string{GateImage}
	add := func(more ...string) {
		for _, i := range more {
			if i != "" && !slices.Contains(images, i) {
				images = append(images, i)
			}
		}
	}
	if p.app.Postgres() {
		add(PostgresImage)
	}
	if p.app.MySQL() {
		add(engineOf(p.app).image)
	}
	if p.app.Spec.Needs.Cache != nil {
		add(CacheImage)
	}
	add(imagesOf(p.app.Name, p.app.Spec)...)
	if proxied(p.app) {
		add(LoginProxyImage)
	}
	if len(images) == 1 {
		return "", nil
	}
	if err := p.Create(ctx, pullJob(p.app, "install", "", images)); err != nil && !apierrors.IsAlreadyExists(err) {
		ctrl.LoggerFrom(ctx).Error(err, "downloading a new app's images ahead", "app", p.app.Name)
	}
	return "", nil
}

// pullJob mounts the images as volumes, one after the other: the kubelet
// downloads them as it does for a container, and nothing in them runs. On node,
// or wherever there is room.
func pullJob(app *cellv1.App, name, node string, images []string) *batchv1.Job {
	c := corev1.Container{Name: "pull", Image: GateImage, Command: []string{"true"}, Resources: *ownWork.DeepCopy()}
	c.Resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("32Mi")}
	pod := corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, NodeName: node, AutomountServiceAccountToken: ptr(false)}
	for i, image := range images {
		v := fmt.Sprintf("image-%d", i)
		pod.Volumes = append(pod.Volumes, corev1.Volume{Name: v, VolumeSource: corev1.VolumeSource{Image: &corev1.ImageVolumeSource{Reference: image}}})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: v, MountPath: "/" + v, ReadOnly: true})
	}
	pod.Containers = []corev1.Container{c}
	return &batchv1.Job{
		ObjectMeta: meta(app, jobName("pull", name)),
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr(int32(0)),
			ActiveDeadlineSeconds:   ptr(int64(pullWait.Seconds())),
			TTLSecondsAfterFinished: ptr(int32(300)),
			Template:                corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: backupPodLabels(app)}, Spec: pod},
		},
	}
}
