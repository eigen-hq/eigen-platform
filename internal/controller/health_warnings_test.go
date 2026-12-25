package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// An app whose backup failed again goes to the ops agent's diagnose task,
// whose own mail tells IT (E-262, E-265); the checker mails nothing itself.
func TestBackupWarningGoesToAgent(t *testing.T) {
	ctx := context.Background()
	t0 := time.Now().UTC().Truncate(time.Second)
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "c", CreationTimestamp: metav1.NewTime(t0.Add(-48 * time.Hour))}}
	app.Spec.Needs.Bucket = true
	done := metav1.NewTime(t0.Add(-2 * time.Hour))
	failed := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "c-1", CreationTimestamp: done}, Spec: cellv1.BackupSpec{App: "c"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunFailed, Message: "restic: no answer", CompletedAt: &done}}
	failed.Spec.Reason = cellv1.BackupRetry
	c := fakeClient(healthScheme(), append(healthyCell(),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: m.Data()},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
			Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "root": []byte("bkt/cell")}},
		app, failed)...)
	var mails []string
	h := &HealthChecker{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			mails = append(mails, subject+"|"+body)
			return nil
		}}
	for _, at := range []time.Duration{0, time.Minute} {
		if err := h.Check(ctx, t0.Add(at)); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 0 {
		t.Fatalf("mails: %q", mails)
	}
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil || len(tasks.Items) != 1 || tasks.Items[0].Spec.App != "c" ||
		!strings.Contains(tasks.Items[0].Spec.Input, "c has no working backup: the last backup failed, also when tried again: restic: no answer") {
		t.Fatalf("tasks: %v %+v", err, tasks.Items)
	}
	// The next tries, running and failed for another reason, stay with that
	// task (E-633).
	next := failed.DeepCopy()
	next.ObjectMeta = metav1.ObjectMeta{Name: "c-2", CreationTimestamp: metav1.NewTime(t0.Add(time.Minute))}
	next.Status = cellv1.BackupStatus{Phase: cellv1.RunRunning}
	if err := c.Create(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := h.Check(ctx, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	ended := metav1.NewTime(t0.Add(3 * time.Minute))
	next.Status = cellv1.BackupStatus{Phase: cellv1.RunFailed, Message: "no room", CompletedAt: &ended}
	if err := c.Update(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := h.Check(ctx, t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := c.List(ctx, &tasks); err != nil || len(tasks.Items) != 1 || len(mails) != 0 {
		t.Fatalf("after another try: %v, %d tasks, mails %q", err, len(tasks.Items), mails)
	}
}

// What lasts comes again (E-1054): a certificate nobody renews once a week,
// and once more when it ran out, by day and never more often.
func TestLastingIsToldAgain(t *testing.T) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	cert := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{
		"notBefore": t0.Add(-80 * 24 * time.Hour).Format(time.RFC3339), "notAfter": t0.Add(8*24*time.Hour + 14*time.Hour).Format(time.RFC3339)}}}
	cert.SetAPIVersion("cert-manager.io/v1")
	cert.SetKind("Certificate")
	cert.SetNamespace("app-b")
	cert.SetName("b-tls")
	c := fakeClient(healthScheme(), append(healthyCell(),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: m.Data()}, cert)...)
	var mails []string
	check := func(at time.Duration, want ...string) {
		t.Helper()
		mails = nil
		// A checker of its own each time: the operator may have started anew.
		h := &HealthChecker{Client: c, Reader: c,
			Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
			Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
				mails = append(mails, subject+"|"+body)
				return nil
			}}
		if err := h.Check(ctx, t0.Add(at)); err != nil {
			t.Fatal(err)
		}
		if len(want) == 0 && len(mails) == 0 {
			return
		}
		if len(want) == 0 || len(mails) != 1 {
			t.Fatalf("after %s: %q", at, mails)
		}
		for _, w := range want {
			if !strings.Contains(mails[0], w) {
				t.Errorf("after %s no %q in %q", at, w, mails[0])
			}
		}
	}
	const day = 24 * time.Hour
	check(0)
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil || len(tasks.Items) != 1 {
		t.Fatalf("tasks: %v %+v", err, tasks.Items)
	}
	if err := annotate(ctx, c, &tasks.Items[0], WarnedAnnotation, t0.Add(time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	check(6 * day)
	check(7*day+2*time.Hour, "Still there: Certificate b-tls is not renewed|", "since 2026-12-01 09:00 UTC. It proves to browsers", "once a week until it is solved", "/agents/"+tasks.Items[0].Name)
	check(7*day + 3*time.Hour)
	check(8*day + 15*time.Hour) // it ran out in the evening
	check(9*day-time.Hour, "It got worse: Certificate b-tls is not renewed|", "since 2026-12-01 09:00 UTC. It has run out by now")
	check(9 * day)
	check(15 * day)
	check(16*day, "Still there: ")
}

// A default warning goes to the ops agent once per incident (E-260, E-460):
// an app's kill for lack of memory and its memory near the limit as one
// diagnose task, a certificate nobody renewed as its app's. The checker
// itself mails nothing.
func TestDefaultWarningsOpenOneTaskEach(t *testing.T) {
	ctx := context.Background()
	t0 := time.Now().UTC().Truncate(time.Second)
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-a", Name: "a-1"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}, {Name: "side", Resources: corev1.ResourceRequirements{
			Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")}}}}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 1,
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "OOMKilled", FinishedAt: metav1.NewTime(t0.Add(-time.Minute))}}},
			{Name: "side", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(t0.Add(-time.Hour))}}}}}}
	cert := &unstructured.Unstructured{Object: map[string]any{"status": map[string]any{
		"notBefore": t0.Add(-80 * 24 * time.Hour).Format(time.RFC3339), "notAfter": t0.Add(10 * 24 * time.Hour).Format(time.RFC3339)}}}
	cert.SetAPIVersion("cert-manager.io/v1")
	cert.SetKind("Certificate")
	cert.SetNamespace("app-b")
	cert.SetName("b-tls")
	cert.Object["spec"] = map[string]any{"dnsNames": []any{"b.example.com"}}
	challenge := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"dnsName": "b.example.com"}, "status": map[string]any{"reason": "no such host"}}}
	challenge.SetAPIVersion("acme.cert-manager.io/v1")
	challenge.SetKind("Challenge")
	challenge.SetNamespace("app-b")
	challenge.SetName("b-tls-1")
	c := fakeClient(healthScheme(), append(healthyCell(),
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-mail"}, Data: m.Data()},
		pod, cert, challenge)...)
	var mails []string
	used := "524000000"
	h := &HealthChecker{Client: c, Reader: c,
		Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
		Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
			mails = append(mails, subject+"|"+body)
			return nil
		},
		// The app is near its limit too: the same incident, one task, one mail.
		// The machine has room (its peaks answer nothing).
		Metrics: func(_ context.Context, q string) ([]cell.Series, error) {
			if q == health.MemoryPeak || q == health.CPUPeak {
				return nil, nil
			}
			return []cell.Series{{Metric: map[string]string{"namespace": "app-a", "pod": "a-1", "container": "side"}, Value: []any{1.0, used}}}, nil
		}}
	for _, at := range []time.Duration{0, time.Minute, 2 * time.Minute} {
		if err := h.Check(ctx, t0.Add(at)); err != nil {
			t.Fatal(err)
		}
	}
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(tasks.Items, func(a, b cellv1.Task) int { return strings.Compare(a.Spec.App, b.Spec.App) })
	if len(mails) != 0 || len(tasks.Items) != 2 || tasks.Items[1].Spec.App != "b" || tasks.Items[1].Annotations[cellv1.AnnotationFinding] != "cert/app-b/b-tls" ||
		!strings.Contains(tasks.Items[1].Spec.Input, "Certificate b-tls is not renewed: b-tls expires") ||
		!strings.Contains(tasks.Items[1].Spec.Input, "cert-manager has not renewed it: b.example.com: no such host") {
		t.Fatalf("mails %q, tasks %+v", mails, tasks.Items)
	}
	cert1 := tasks.Items[1].Name
	tasks.Items = tasks.Items[:1]
	if tasks.Items[0].Spec.App != "a" || tasks.Items[0].Annotations[WarningAnnotation] == "" ||
		tasks.Items[0].Annotations[WarnedAnnotation] != "" || !strings.HasPrefix(tasks.Items[0].Spec.Input, "Cause: a ran out of memory, found ") ||
		!strings.Contains(tasks.Items[0].Spec.Input, "a-1/app killed at ") {
		t.Fatalf("tasks: %+v", tasks.Items)
	}
	st, err := health.Load(ctx, c, t0.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range st.Findings {
		if f.ID == "cert/app-b/b-tls" && f.Task != cert1 ||
			(f.ID == "oom/app-a" || f.ID == "memory/app-a") && f.Task != tasks.Items[0].Name || f.Warned != "" {
			t.Errorf("task of %s: %q %q", f.ID, f.Task, f.Warned)
		}
	}
	if len(st.Findings) < 3 || !strings.Contains(st.Findings[2].ID+st.Findings[1].ID+st.Findings[0].ID, "memory/app-a") {
		t.Errorf("findings: %+v", st.Findings)
	}
	if st.State != health.StateOK {
		t.Errorf("a warning degrades the cell: %+v", st)
	}
	// The task's own mail went out (E-82): the warning says so.
	if err := annotate(ctx, c, &tasks.Items[0], WarnedAnnotation, "2026-12-05T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := h.Check(ctx, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if st, err = health.Load(ctx, c, t0.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, f := range st.Findings {
		if f.ID == "oom/app-a" && f.Warned != "2026-12-05T12:00:00Z" {
			t.Errorf("the task's mail: %q", f.Warned)
		}
	}

	// The agent ended its task; a kill after is a new incident with a
	// task of its own, even within the hour.
	ended := tasks.Items[0]
	ended.Status.Phase = cellv1.RunSucceeded
	if task := diagnoseOf(&cellv1.TaskList{Items: []cellv1.Task{ended}}, "a", t0.Add(10*time.Minute)); task != nil {
		t.Errorf("an ended task takes up a new warning: %s", task.Name)
	}
	// An hour after the kill and with the memory down it is over; a new
	// kill is a new incident.
	used = "100000000"
	if err := h.Check(ctx, t0.Add(90*time.Minute)); err != nil {
		t.Fatal(err)
	}
	pod.Status.ContainerStatuses[0].LastTerminationState.Terminated.FinishedAt = metav1.NewTime(t0.Add(90 * time.Minute))
	if err := c.Status().Update(ctx, pod); err != nil {
		t.Fatal(err)
	}
	if err := h.Check(ctx, t0.Add(91*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := c.List(ctx, &tasks); err != nil || len(tasks.Items) != 3 || len(mails) != 0 {
		t.Fatalf("a new kill opens a new task: %v %d", err, len(tasks.Items))
	}
}

// An app whose containers warned already opens no second diagnose task
// when its health then fails too long: the outage is the same (E-260).
func TestAskAgentAfterAWarning(t *testing.T) {
	ctx := context.Background()
	since := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	now := since.Add(10 * time.Minute)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "loop"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseNeedsAttention,
		Conditions: []metav1.Condition{{Type: condReady, Status: metav1.ConditionFalse, Reason: "Unhealthy", LastTransitionTime: metav1.NewTime(since)}}}}
	// A memory warning opened the task before the outage; the loop that
	// joined it came during it.
	warned := diagnoseTask("loop", "loop is near its memory limit, found 2026-12-05T11:30:00Z", "", "")
	warned.Annotations[WarningAnnotation] = "restarts/app-loop"
	warned.Annotations[WarningAtAnnotation] = since.Add(2 * time.Minute).Format(time.RFC3339)
	warned.CreationTimestamp = metav1.NewTime(since.Add(-30 * time.Minute))
	r := &AppReconciler{Client: fakeClient(healthScheme(), warned), Now: func() time.Time { return now }}
	count := func() int {
		t.Helper()
		if err := r.askAgent(ctx, app, activity{}); err != nil {
			t.Fatal(err)
		}
		var list cellv1.TaskList
		if err := r.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return len(list.Items)
	}
	if n := count(); n != 1 {
		t.Fatalf("%d tasks, want the warning's only", n)
	}
	// The outage lasts: still the warning's.
	now = since.Add(2 * time.Hour)
	if n := count(); n != 1 {
		t.Fatalf("%d tasks while the outage lasts", n)
	}
	// The kill showed to the health checker a minute before the app's
	// own check failed: the same outage.
	app.Status.Conditions[0].LastTransitionTime = metav1.NewTime(since.Add(3 * time.Minute))
	if n := count(); n != 1 {
		t.Fatalf("%d tasks when the warning came first", n)
	}
	// It recovered and failed again later: a new outage.
	app.Status.Conditions[0].LastTransitionTime = metav1.NewTime(since.Add(5 * time.Minute))
	if n := count(); n != 2 {
		t.Fatalf("%d tasks: a new outage opens the app's own", n)
	}
}

// The app's own diagnose task of an outage takes up a warning during it,
// also once the agent ended it: one task, one mail (E-260).
func TestWarningJoinsTheOutagesTask(t *testing.T) {
	ctx := context.Background()
	t0 := time.Now().UTC().Truncate(time.Second)
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "a"}}
	own := diagnoseTask("a", "health checks fail since then", "", "")
	own.CreationTimestamp = metav1.NewTime(t0.Add(-4 * time.Minute))
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-a", Name: "a-1"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: "app", RestartCount: 1,
			LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "OOMKilled", FinishedAt: metav1.NewTime(t0.Add(-time.Minute))}}}}}}
	c := fakeClient(healthScheme(), append(healthyCell(), app, own, pod,
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}})...)
	app.Status.Conditions = []metav1.Condition{{Type: condReady, Status: metav1.ConditionFalse, Reason: "Unhealthy", LastTransitionTime: metav1.NewTime(t0.Add(-5 * time.Minute))}}
	if err := c.Status().Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	own.Status.Phase = cellv1.RunSucceeded
	if err := c.Update(ctx, own); err != nil {
		t.Fatal(err)
	}
	h := &HealthChecker{Client: c, Reader: c}
	if err := h.Check(ctx, t0); err != nil {
		t.Fatal(err)
	}
	var tasks cellv1.TaskList
	if err := c.List(ctx, &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks.Items) != 1 || tasks.Items[0].Annotations[WarningAnnotation] != "oom/app-a" {
		t.Fatalf("tasks: %+v", tasks.Items)
	}
	// Without a task of the outage yet, the warning opens the one the
	// app's health would: the same name, never two.
	if err := c.Delete(ctx, &tasks.Items[0]); err != nil {
		t.Fatal(err)
	}
	h2 := &HealthChecker{Client: c, Reader: c}
	if err := c.Delete(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap}}); err != nil {
		t.Fatal(err)
	}
	if err := h2.Check(ctx, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := c.List(ctx, &tasks); err != nil {
		t.Fatal(err)
	}
	want := diagnoseTask("a", healthCause(t0.Add(-5*time.Minute)), "", "").Name
	if len(tasks.Items) != 1 || tasks.Items[0].Name != want {
		t.Fatalf("tasks: %+v, want %s", tasks.Items, want)
	}
}

// Each finished check calls the ping address (E-1054), also when something in
// it failed, and the next one notes how the call went.
func TestCheckPings(t *testing.T) {
	ctx := context.Background()
	calls, status := 0, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(status)
	}))
	defer srv.Close()
	defer func(c types.HTTPClient) { notify.HTTPClient = c }(notify.HTTPClient)
	notify.HTTPClient = srv.Client()
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: notify.PingSecret}, Data: map[string][]byte{notify.PingKey: []byte(srv.URL)}}
	c := fakeClient(healthScheme(), append(healthyCell(), secret)...)
	h := &HealthChecker{Client: c, Reader: c}
	now := time.Now().UTC()
	noted := func() string {
		t.Helper()
		now = now.Add(time.Minute)
		if err := h.Check(ctx, now); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(health.ConfigMap), &cm); err != nil {
			t.Fatal(err)
		}
		return cm.Data[notify.PingState]
	}
	if got := noted(); calls != 1 || got != "" {
		t.Fatalf("the first check: %d calls, %q", calls, got)
	}
	status = http.StatusNotFound
	if got := noted(); calls != 2 || !strings.HasPrefix(got, `{"host":"127.0.0.1","at":"`) || strings.Contains(got, "error") {
		t.Fatalf("the second: %d calls, %q", calls, got)
	}
	if got := noted(); calls != 3 || !strings.Contains(got, `"error":"it answered 404 Not Found"`) {
		t.Fatalf("a call nobody took: %d calls, %q", calls, got)
	}
	if err := c.Delete(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if noted(); calls != 3 {
		t.Fatalf("without an address: %d calls", calls)
	}
}
