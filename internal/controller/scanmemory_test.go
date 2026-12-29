package controller

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Every container of every build Job asks for memory and has a limit, so
// its pod has one (E-613); an image's read asks for all it may take.
func TestJobsHaveMemory(t *testing.T) {
	b := &Builder{Source: "platform", Scanner: "scanner", Trivy: "trivy", BuildKit: "buildkit", Railpack: "railpack"}
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "deploy-m"},
		Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/o/r.git"}, Start: &cellv1.DeployStart{Name: "notes"}},
		Status: cellv1.DeployStatus{Source: &cellv1.DeploySource{Artifact: "sources/deploy-m@" + testDigest},
			Detected: &cellv1.DeployDetected{Kind: "language"}}}
	image := b.imageJob("", "read", "docker.io/made/up@"+testDigest, scanMemory, scanMemory)
	for _, job := range []*batchv1.Job{b.fetchJob(d), b.buildJob(d, nil), b.listJob(d, "list"), image} {
		spec := job.Spec.Template.Spec
		for _, c := range append(spec.InitContainers, spec.Containers...) {
			if c.Resources.Requests.Memory().IsZero() || c.Resources.Limits.Memory().IsZero() {
				t.Errorf("%s: %s has no memory request or limit: %+v", job.Name, c.Name, c.Resources)
			}
		}
	}
	spec := image.Spec.Template.Spec
	for _, c := range append(spec.InitContainers, spec.Containers...) {
		if c.Resources.Requests.Memory().Value() != scanMemory || c.Resources.Limits.Memory().Value() != scanMemory {
			t.Errorf("%s does not ask for all it may take: %+v", c.Name, c.Resources)
		}
		for _, e := range c.Env {
			if e.Name == "GOMEMLIMIT" && e.Value != "435MiB" {
				t.Errorf("%s keeps %s", c.Name, e.Value)
			}
		}
	}
}

// An image whose read runs short is read again at once with twice the
// memory, up to the cap; at the cap it is not read again and says why. One
// that waits too long for room gives up and keeps its size (E-613).
func TestScanMemory(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	hex := strings.TrimPrefix(testDigest, "sha256:")
	ref := "docker.io/made/up@sha256:" + hex
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "big", UID: types.UID("big")}, Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "app-big"}, Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "web", Image: "x:1", ImageID: ref}}}}
	raw, _ := json.Marshal(cell.MalwareState{Refreshed: now, Tried: now})
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MalwareStatus}, Data: map[string]string{cell.MalwareStatusKey: string(raw)}}
	c := fakeClient(app, pod, cm)
	f := files{}
	f.index(t, now)
	m := &MalwareChecker{Client: c, Reader: c, Now: func() time.Time { return now }, Builder: &Builder{Source: "platform", Scanner: "scanner", Trivy: "trivy", Registry: f.serve(t, nil)}}
	name := "cell-malware-" + hex[:20]
	run := func() (*batchv1.Job, cell.MalwareState) {
		t.Helper()
		if err := m.Run(ctx); err != nil {
			t.Fatal(err)
		}
		st, err := cell.ReadMalwareState(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		var job batchv1.Job
		if err := c.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: name}, &job); err != nil {
			return nil, st
		}
		return &job, st
	}
	// end gives the Job's pod a status: an init container that ran out of
	// memory, or none placed.
	end := func(job *batchv1.Job, oom bool) {
		t.Helper()
		_ = c.Delete(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: "read"}})
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "read", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": string(job.UID)}}}
		if oom {
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}
			if err := c.Status().Update(ctx, job); err != nil {
				t.Fatal(err)
			}
			p.Status.InitContainerStatuses = []corev1.ContainerStatus{{Name: "scan", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}}}}
		} else {
			p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: corev1.PodReasonUnschedulable, Message: "0/1 nodes are available: 1 Insufficient memory.", LastTransitionTime: metav1.NewTime(now)}}
		}
		if err := c.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	job, _ := run()
	for _, want := range []int64{scanMemory, 2 * scanMemory, scanCap} {
		if job == nil || jobMemory(job) != want {
			t.Fatalf("read with %v, want %d", job, want)
		}
		end(job, true)
		job, _ = run()
	}
	job, st := run()
	if u := st.Unread[ref]; job != nil || u.Cap != scanCap || !strings.Contains(u.Why, "more than the 2 GB a scan may take") {
		t.Fatalf("after the cap: job %v, unread %+v", job != nil, u)
	}
	var a cellv1.App
	if err := c.Get(ctx, client.ObjectKey{Name: "big"}, &a); err != nil || a.Status.Malware == nil || len(a.Status.Malware.Unread) != 1 {
		t.Fatalf("the app's check: %v %+v", err, a.Status.Malware)
	}
	now = now.Add(48 * time.Hour)
	if job, _ = run(); job != nil {
		t.Fatal("read again at the same cap a day later")
	}

	// A smaller cap of an older release: tried again a day later, and it
	// waits for room with the size it needs.
	st.Unread[ref] = cell.UnreadImage{Why: "earlier", At: now.Add(-48 * time.Hour), Cap: scanMemory}
	st.Sizes = map[string]int64{ref: 2 * scanMemory}
	raw, _ = json.Marshal(st)
	if err := c.Get(ctx, client.ObjectKeyFromObject(cm), cm); err != nil {
		t.Fatal(err)
	}
	cm.Data[cell.MalwareStatusKey] = string(raw)
	if err := c.Update(ctx, cm); err != nil {
		t.Fatal(err)
	}
	if job, _ = run(); job == nil || jobMemory(job) != 2*scanMemory {
		t.Fatalf("not read again with the size it needs: %v", job)
	}
	end(job, false)
	if job, _ = run(); job == nil {
		t.Fatal("gave up before it waited")
	}
	now = now.Add(roomWait + time.Minute)
	job, st = run()
	if u := st.Unread[ref]; job != nil || !strings.Contains(u.Why, "it needs 1 GB of memory, and no machine had that much free") || st.Sizes[ref] != 2*scanMemory {
		t.Fatalf("after waiting: job %v, unread %+v, sizes %v", job != nil, u, st.Sizes)
	}
	// Memory comes and goes: it is tried again within the hour.
	now = now.Add(time.Hour)
	if job, _ = run(); job == nil || jobMemory(job) != 2*scanMemory {
		t.Fatalf("not tried again an hour later: %v", job)
	}
}

// A Job whose container ran out of memory says so, though its container
// left no message.
func TestJobResultOutOfMemory(t *testing.T) {
	ctx := context.Background()
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "read", Namespace: buildNamespace, UID: "u1"},
		Status: batchv1.JobStatus{Conditions: []batchv1.JobCondition{{Type: batchv1.JobFailed, Status: corev1.ConditionTrue}}}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "read-1", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": "u1"}},
		Status: corev1.PodStatus{InitContainerStatuses: []corev1.ContainerStatus{{Name: "scan", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}}}}}}
	c := fakeClient(pod)
	done, msg, err := jobResult(ctx, c, job)
	if !done || msg != "scan: it ran out of memory" || !errors.Is(err, errOutOfMemory) {
		t.Fatalf("%v %q %v", done, msg, err)
	}
}

// What a Job's pod says counts before Kubernetes has written it under the Job.
func TestJobResultFromItsPod(t *testing.T) {
	ctx := context.Background()
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "copy", Namespace: buildNamespace, UID: "u1"}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "copy-1", Namespace: buildNamespace, Labels: map[string]string{"batch.kubernetes.io/controller-uid": "u1"}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{Name: "restic", State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: "saved"}}}}}}
	c := fakeClient(pod)
	if done, msg, err := jobResult(ctx, c, job); done || err != nil {
		t.Fatalf("while its pod runs: %v %q %v", done, msg, err)
	}
	pod.Status.Phase = corev1.PodSucceeded
	if err := c.Status().Update(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if done, msg, err := jobResult(ctx, c, job); !done || msg != "saved" || err != nil {
		t.Fatalf("after it: %v %q %v", done, msg, err)
	}
}
