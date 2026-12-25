package controller

import (
	"context"
	"slices"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The new images are on the app's machine before the app stops: one the
// registry refuses ends the change with the app untouched, and whatever else
// goes wrong with it stops no change (E-1052).
func TestImagesComeBeforeTheAppStops(t *testing.T) {
	ctx := context.Background()
	was := GateImage
	GateImage = "busybox:gate"
	t.Cleanup(func() { GateImage = was })
	start := time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)
	spec := cellv1.AppSpec{Title: "Shop", Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x/shop", Tag: "v{{ .app.version }}",
		Env:        []corev1.EnvVar{{Name: "DB", Value: "{{ .database.host }}"}},
		Containers: []cellv1.Container{{Name: "worker"}, {Name: "web", Repository: "x/web", Tag: "9"}}}}}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: "pull-u"}}
	// at looks at an update by patch, first when it starts and then after so
	// long, with what stands in the Job's way by then.
	at := func(t *testing.T, patch any, app *corev1.Pod, after time.Duration, ended batchv1.JobConditionType, pods ...client.Object) (cr *cellv1.ChangeRequest, made bool) {
		t.Helper()
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop", UID: "a1", Generation: 1, Annotations: map[string]string{lockKey: "ChangeRequest/u"}}, Spec: spec}
		cr = &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "u", UID: "c1", Finalizers: []string{changeFinalizer}},
			Spec:   cellv1.ChangeRequestSpec{App: "shop", Patch: rawJSON(t, patch)},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning, Message: "backing up", AppUID: "a1"}}
		objs := append(pods, a, cr)
		if app != nil {
			objs = append(objs, app)
		}
		c := fakeClient(k8s.Scheme(), objs...)
		look := func(now time.Time) {
			t.Helper()
			r := &ChangeReconciler{Client: c, Now: func() time.Time { return now }}
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(cr)}); err != nil {
				t.Fatal(err)
			}
			if err := c.Get(ctx, client.ObjectKeyFromObject(cr), cr); err != nil {
				t.Fatal(err)
			}
		}
		look(start)
		var j batchv1.Job
		if err := c.Get(ctx, client.ObjectKeyFromObject(job), &j); apierrors.IsNotFound(err) {
			return cr, false
		} else if err != nil {
			t.Fatal(err)
		}
		if cr.Status.Message != "downloading the new version" || cr.Status.Backup != "" {
			t.Errorf("while it downloads: %q, backup %q", cr.Status.Message, cr.Status.Backup)
		}
		var images []string
		for _, v := range j.Spec.Template.Spec.Volumes {
			images = append(images, v.Image.Reference)
		}
		if !slices.Equal(images, []string{"x/shop:v2"}) || j.Spec.Template.Spec.NodeName != "m1" {
			t.Errorf("images %v on %q", images, j.Spec.Template.Spec.NodeName)
		}
		j.CreationTimestamp = metav1.NewTime(start)
		if ended != "" {
			j.Status.Conditions = []batchv1.JobCondition{{Type: ended, Status: corev1.ConditionTrue}}
		}
		if err := c.Delete(ctx, &j); err != nil {
			t.Fatal(err)
		}
		j.ResourceVersion = ""
		if err := c.Create(ctx, &j); err != nil {
			t.Fatal(err)
		}
		look(start.Add(after))
		if err := c.Get(ctx, client.ObjectKeyFromObject(a), a); err != nil || a.Spec.Version != "1" {
			t.Fatalf("the app: %s %v", a.Spec.Version, err)
		}
		if cr.Status.Phase == cellv1.RunFailed {
			if err := c.Get(ctx, client.ObjectKeyFromObject(job), &j); !apierrors.IsNotFound(err) || a.Annotations[lockKey] != "" {
				t.Errorf("left behind: %v, held by %q", err, a.Annotations[lockKey])
			}
		}
		return cr, true
	}
	runs := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: "shop-1", Labels: map[string]string{cellv1.LabelApp: "shop"}},
		Spec: corev1.PodSpec{NodeName: "m1"}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	pulls := func(reason string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: "pull-u-x", Labels: map[string]string{batchv1.JobNameLabel: "pull-u"}},
			Spec: corev1.PodSpec{NodeName: "m1"}, Status: corev1.PodStatus{Phase: corev1.PodPending,
				ContainerStatuses: []corev1.ContainerStatus{{Name: "pull", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason, Message: "manifest unknown"}}}}}}
	}
	version := map[string]string{"version": "2"}

	if cr, _ := at(t, version, runs, 6*time.Minute, "", pulls("ImagePullBackOff")); cr.Status.Phase != cellv1.RunFailed ||
		cr.Status.Message != "The update of Shop did not start: its new version could not be downloaded. Nothing changed, and the app ran all the time. Try it again later, or choose another version. Details: manifest unknown." {
		t.Errorf("refused: %s %q", cr.Status.Phase, cr.Status.Message)
	}
	for name, tc := range map[string]struct {
		after  time.Duration
		ended  batchv1.JobConditionType
		pod    []client.Object
		goesOn bool
	}{
		"refused once":         {time.Minute, "", []client.Object{pulls("ErrImagePull")}, false},
		"a large image":        {20 * time.Minute, "", []client.Object{pulls("ContainerCreating")}, false},
		"it is here":           {time.Minute, batchv1.JobComplete, nil, true},
		"it took too long":     {pullWait, batchv1.JobFailed, []client.Object{pulls("ContainerCreating")}, true},
		"no pod could be made": {6 * time.Minute, "", nil, true},
	} {
		if cr, made := at(t, version, runs, tc.after, tc.ended, tc.pod...); !made || cr.Status.Phase != cellv1.RunRunning || (cr.Status.Backup != "") != tc.goesOn {
			t.Errorf("%s: made %v, %s %q, backup %q", name, made, cr.Status.Phase, cr.Status.Message, cr.Status.Backup)
		}
	}
	if _, made := at(t, map[string]string{"title": "Store"}, runs, 0, ""); made {
		t.Error("downloads for a change of the title")
	}
	if _, made := at(t, version, nil, 0, ""); made {
		t.Error("downloads for an app that does not run")
	}

	// The API server takes the Job as it is.
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "pulled"}}
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-pulled", Labels: map[string]string{"pod-security.kubernetes.io/enforce": "baseline"}}}); err != nil {
		t.Fatal(err)
	}
	j := pullJob(&cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "u"}}, app, "m1", []string{"x/shop:v2@sha256:" + string(slices.Repeat([]byte("a"), 64)), "x/web:9"})
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-pulled", Name: "p"}, Spec: j.Spec.Template.Spec}
	if err := k8s.Create(ctx, j); err != nil {
		t.Error(err)
	}
	if err := k8s.Create(ctx, pod); err != nil || len(pod.Spec.Volumes) != 2 || pod.Spec.Volumes[0].Image == nil {
		t.Errorf("the pod: %v %+v", err, pod.Spec.Volumes)
	}
}
