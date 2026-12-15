package controller

import (
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func workloadPod(t *testing.T, app *cellv1.App) corev1.PodSpec {
	t.Helper()
	for _, o := range imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil) {
		if d, ok := o.(*appsv1.Deployment); ok {
			return d.Spec.Template.Spec
		}
	}
	t.Fatal("no deployment")
	return corev1.PodSpec{}
}

// A person's own app runs in the sandbox without the cluster's token; what
// an admin approved runs as before (E-490).
func TestOwnAppInSandbox(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Owner: "ada"}}
	if p := workloadPod(t, app); p.RuntimeClassName == nil || *p.RuntimeClassName != cell.Sandbox || p.AutomountServiceAccountToken == nil || *p.AutomountServiceAccountToken {
		t.Errorf("own app outside the sandbox, or with a token: %+v", p)
	}
	app.Spec.Owner = ""
	if p := workloadPod(t, app); p.RuntimeClassName != nil {
		t.Errorf("a company app runs in runtime class %s", *p.RuntimeClassName)
	}
}

func TestOwnAppWhy(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Owner: "ada"}}
	for _, c := range []struct{ reason, log, want string }{
		{"Error", "OSError: [Errno 38] Function not implemented", "An admin can run this one as a company app."},
		{"Error", "Error: ENOSYS: function not implemented, futimes", "An admin can run this one as a company app."},
		{"Error", "ioctl /dev/kvm: no such file", "company app"},
		{"OOMKilled", "", "more memory"},
		{"Error", "TypeError: x is not a function", ""},
		{"Error", "[emerg] io_setup() failed (38: Function not implemented)\n[emerg] unknown directive", ""},
	} {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "x-1", Namespace: Namespace("x"), Labels: map[string]string{cellv1.LabelApp: "x"}}}
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "app", LastTerminationState: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: c.reason, Message: c.log}}}}
		// The version before stopped for another reason.
		old := pod.DeepCopy()
		old.Name, old.CreationTimestamp = "x-0", metav1.NewTime(time.Now().Add(-time.Hour))
		old.Status.ContainerStatuses[0].LastTerminationState.Terminated = &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}
		pod.CreationTimestamp = metav1.Now()
		r := &AppReconciler{Client: fakeClient(k8s.Scheme(), pod, old)}
		got, err := r.ownAppWhy(t.Context(), app)
		if err != nil || (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s %q: %q, %v", c.reason, c.log, got, err)
		}
		// The deploy ends with the sentence alone.
		why, _ := plainCause("workload: " + got)
		msg := cell.Failure{What: "The install of x stopped after 3 minutes", Why: "the app did not become healthy, because " + why, State: stayForDiagnosis}.String()
		if in := sandboxStops.FindString(msg); strings.Contains(got, "company app") && in+"." != got {
			t.Errorf("a deploy reads %q of %q", in, got)
		}
	}
}

// Every Job that reads or builds what strangers wrote runs in the sandbox,
// with no exception from the machine's own guards (E-490). What a source
// runs runs only in the build's BuildKit, a pod of its own that never
// reaches the registry; the Job that does sends it the source (E-500).
func TestBuildsInSandbox(t *testing.T) {
	b := &Builder{BuildKit: "bk", Railpack: "rp", Source: "s", Scanner: "sc"}
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "d"}}
	d.Spec.Input = cellv1.DeployInput{Kind: "git", URL: "https://example.com/x.git"}
	d.Spec.Start = &cellv1.DeployStart{Name: "x"}
	d.Status.Source = &cellv1.DeploySource{Artifact: "sources/d@sha256:0"}
	d.Status.Detected = &cellv1.DeployDetected{Kind: "language", Path: "package.json"}
	for _, j := range []corev1.PodSpec{b.fetchJob(d).Spec.Template.Spec, b.buildJob(d, nil).Spec.Template.Spec, b.buildDaemon(d).Spec} {
		if j.RuntimeClassName == nil || *j.RuntimeClassName != cell.Sandbox {
			t.Errorf("a job outside the sandbox: %+v", j)
		}
		for _, c := range slices.Concat(j.InitContainers, j.Containers) {
			// Pod security "baseline" of the namespace refuses a profile that
			// says Unconfined; BuildKit cannot run under the default one.
			s := c.SecurityContext
			if build := c.Name == "buildkit"; s.AppArmorProfile != nil || build != (s.SeccompProfile == nil) || !build && s.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
				t.Errorf("container %s: %+v", c.Name, s)
			}
		}
	}
	build := b.buildJob(d, nil).Spec.Template.Spec.InitContainers
	if c := build[len(build)-1]; c.Image != "bk" || !slices.Contains(c.Command, "tcp://"+daemonHost(d)+".cell-build-daemons.cell-build.svc.cluster.local:1234") || slices.Contains(c.Command, "buildctl-daemonless.sh") {
		t.Errorf("the build runs its own BuildKit: %+v", c)
	}
	if l := b.buildDaemon(d).Labels["app.kubernetes.io/name"]; l != "cell-build-daemon" {
		t.Errorf("the daemon is not under its network policy: %q", l)
	}
}
