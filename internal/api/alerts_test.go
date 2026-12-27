package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/sensor"
)

// What the sensor saw becomes one alert per app and rule that acts, and per
// program otherwise; only Ops' task for an alert sorts it, an admin's verdict
// wins, and what an admin allows for good is not kept (E-516 to E-518).
func TestSensorAlerts(t *testing.T) {
	pod := func(name string, labels map[string]string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: name, Labels: labels}}
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{Title: "Shop", Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}}
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Sensor}, Data: map[string][]byte{"key": []byte("sensor-key")}}
	allowed := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Sensor}}
	sandboxed := pod("shop-2", nil)
	sandboxed.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: "app", ContainerID: "containerd://c0ffee"}}
	h := newHarness(t, app, key, allowed, pod("shop-1", nil), sandboxed, pod("shop-db-1", map[string]string{"cnpg.io/cluster": "shop-db"}))
	ctx := context.Background()

	hit := func(rule, pod, program string) sensor.Hit {
		return sensor.Hit{Rule: rule, Namespace: "app-shop", Pod: pod, Program: program, Command: program + " -i"}
	}
	if code, _ := h.do("POST", "/v0/sensor/hits", "admin", []sensor.Hit{hit(sensor.RuleShell, "shop-1", "/bin/sh")}); code != 401 {
		t.Errorf("hits with a person's token: %d", code)
	}
	hits := []sensor.Hit{
		hit(sensor.RuleReverseShell, "shop-1", "/usr/bin/python3"), // the dup
		hit(sensor.RuleReverseShell, "shop-1", "/bin/sh"),          // the shell it starts
		hit(sensor.RuleShell, "shop-1", "/bin/sh"),
		hit(sensor.RuleShell, "shop-db-1", "/bin/sh"), // the platform's database
		{Rule: sensor.RuleMiner, Namespace: "kube-system", Pod: "coredns", Program: "xmrig"},
	}
	if code, body := h.do("POST", "/v0/sensor/hits", "sensor-key", hits); code != 204 {
		t.Fatalf("hits: %d %v", code, body)
	}
	alerts := func() map[string]cellv1.Alert {
		var l cellv1.AlertList
		if err := h.kube.List(ctx, &l); err != nil {
			t.Fatal(err)
		}
		m := map[string]cellv1.Alert{}
		for _, a := range l.Items {
			m[a.Spec.Rule] = a
		}
		return m
	}
	got := alerts()
	if len(got) != 2 || got[sensor.RuleReverseShell].Status.Count != 2 || got[sensor.RuleShell].Status.Count != 1 || got[sensor.RuleShell].Spec.AppUID != "uid-shop" {
		t.Fatalf("alerts %+v", got)
	}
	code, body := h.do("GET", "/v0/alerts", "auditor", nil)
	if code != 200 || len(field(body, "alerts").([]any)) != 2 || field(field(body, "alerts").([]any)[0], "state") != "sorting" {
		t.Fatalf("list: %d %v", code, body)
	}

	// Ops sorts in the alert's own task alone.
	shell := got[sensor.RuleShell]
	shell.Status.Task = "shell-task"
	if err := h.kube.Status().Update(ctx, &shell); err != nil {
		t.Fatal(err)
	}
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "shell-task"}, Spec: cellv1.TaskSpec{Kind: cellv1.TaskAlert, App: "shop", Requester: cellv1.Requester{Kind: "Operator", Name: "sensor"}}}
	withUID(task)
	if err := h.kube.Create(ctx, task); err != nil {
		t.Fatal(err)
	}
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	if err := h.kube.Status().Update(ctx, task); err != nil {
		t.Fatal(err)
	}
	var ops cellv1.Agent
	if err := h.kube.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil {
		t.Fatal(err)
	}
	ops.Spec.Kinds = append(ops.Spec.Kinds, cellv1.TaskAlert)
	if err := h.kube.Update(ctx, &ops); err != nil {
		t.Fatal(err)
	}
	verdict := map[string]any{"verdict": "unsure", "reason": "It may be a plugin."}
	if code, body := h.do("POST", "/v0/alerts/"+shell.Name+"/sort", "agent", verdict); code != 403 {
		t.Errorf("sorted from another task: %d %v", code, body)
	}
	h.agentTask = "shell-task"
	if code, body := h.do("POST", "/v0/apps/shop/restart", "agent", nil); code != 403 {
		t.Errorf("the alert's task restarted the app: %d %v", code, body)
	}
	// Named after the app, it hears which alert is its own (E-795).
	with := map[string]any{"POST": verdict}
	for _, c := range [][2]string{{"POST", "/v0/alerts/shop/sort"}, {"GET", "/v0/alerts/shop"}} {
		if code, body := h.do(c[0], c[1], "agent", with[c[0]]); code != 404 || field(body, "code") != "no-alert" || !strings.Contains(fmt.Sprint(field(body, "next")), shell.Name) {
			t.Errorf("%v: %d %v", c, code, body)
		}
	}
	if code, body := h.do("GET", "/v0/alerts/shop", "admin", nil); code != 404 || !strings.Contains(fmt.Sprint(body), "no warning with this name") {
		t.Errorf("a person's: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/alerts/"+shell.Name+"/sort", "agent", verdict); code != 200 || field(body, "state") != "unsure" {
		t.Fatalf("sort: %d %v", code, body)
	}

	// An admin decides; then Ops' verdict changes nothing.
	harmless := map[string]any{"verdict": "harmless", "reason": "Our import runs a shell."}
	for _, who := range []string{"agent", "viewer", "auditor"} {
		if code, body := h.do("POST", "/v0/alerts/"+shell.Name+"/decide", who, harmless); code != 403 {
			t.Errorf("%s decided: %d %v", who, code, body)
		}
	}
	if code, body := h.do("POST", "/v0/alerts/"+shell.Name+"/decide", "admin", harmless); code != 200 || field(body, "state") != "harmless" || field(body, "decidedBy") != "admin-user" {
		t.Fatalf("decide: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/alerts/"+shell.Name+"/sort", "agent", verdict); code != 409 {
		t.Errorf("sorted after the admin: %d %v", code, body)
	}

	// Malicious cuts the app off at once, in the admin's name.
	rs := got[sensor.RuleReverseShell]
	code, body = h.do("POST", "/v0/alerts/"+rs.Name+"/decide", "admin", map[string]any{"verdict": "malicious"})
	if code != 200 || field(body, "cut") == nil || field(body, "state") != "cut" {
		t.Fatalf("malicious: %d %v", code, body)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(ctx, client.ObjectKey{Name: field(body, "cut").(string)}, &cr); err != nil || cr.Spec.Action != "isolate" || cr.Spec.Approval.By != "admin-user" || cr.Spec.Approval.AppUID != "uid-shop" {
		t.Fatalf("cut: %v %+v", err, cr.Spec)
	}

	// The cut took effect and an admin put the app back: the next time is a
	// new alert, which cuts it off again. The sandbox names only its
	// container.
	now := metav1.Now()
	cr.Status.AppliedAt = &now
	if err := h.kube.Update(ctx, &cr); err != nil { // the harness keeps no status apart
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/alerts/"+rs.Name, "admin", nil); code != 200 || field(body, "alert", "state") != "back" {
		t.Errorf("after the cut, back on the network: %d %v", code, body)
	}
	again := sensor.Hit{Rule: sensor.RuleReverseShell, Container: "c0ffee", Program: "/bin/sh", Sandboxed: true, At: time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC)}
	if code, _ := h.do("POST", "/v0/sensor/hits", "sensor-key", []sensor.Hit{again}); code != 204 {
		t.Fatal(code)
	}
	var l cellv1.AlertList
	if err := h.kube.List(ctx, &l); err != nil {
		t.Fatal(err)
	}
	fresh := 0
	for _, a := range l.Items {
		if a.Spec.Rule == sensor.RuleReverseShell && a.Name != rs.Name && a.Spec.Pod == "shop-2" && a.Spec.Sandboxed {
			fresh++
		}
	}
	if fresh != 1 {
		t.Errorf("no new alert after the app came back: %+v", l.Items)
	}

	// Allowed for good: no new alert of it for this app.
	if code, body := h.do("PUT", "/v0/apps/shop/sensor", "agent", map[string]any{"allowed": []string{"shell"}}); code != 403 {
		t.Errorf("an agent allowed: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/shop/sensor", "admin", map[string]any{"allowed": []string{"bash"}}); code != 400 {
		t.Errorf("no such rule: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/shop/sensor", "admin", map[string]any{"allowed": []string{"new-program", "shell"}}); code != 200 {
		t.Fatalf("allow: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/sensor/hits", "sensor-key", []sensor.Hit{hit(sensor.RuleShell, "shop-1", "/bin/bash")}); code != 204 {
		t.Fatal(code)
	}
	if got := alerts(); got[sensor.RuleShell].Name != shell.Name {
		t.Errorf("a new alert of an allowed rule: %+v", got[sensor.RuleShell])
	}
	code, body = h.do("GET", "/v0/alerts?app=shop", "admin", nil)
	if code != 200 || len(field(body, "allowed").([]any)) != 1 {
		t.Fatalf("allowed: %d %v", code, body)
	}
	for _, a := range field(body, "alerts").([]any) {
		if field(a, "rule") == "shell" && field(a, "state") != "allowed" {
			t.Errorf("allowed alert: %v", a)
		}
	}
}

// A small web server puts each visitor's connection in place of its input
// and output. On the app's own port that is its work; anywhere else, or by a
// program that runs what it is told, it is an attack (E-1500).
func TestSensorVisitor(t *testing.T) {
	hit := func(program, connection string, answers bool) sensor.Hit {
		return sensor.Hit{Rule: sensor.RuleReverseShell, Namespace: "app-shop", Pod: "shop-1", Program: program, Connection: connection, Answers: answers}
	}
	for name, c := range map[string]struct {
		hit  sensor.Hit
		want int
	}{
		"a visitor":                 {hit("/bin/httpd", "10.42.1.167:8080", true), 0},
		"a visitor over IPv6":       {hit("/bin/httpd", "fd00::7:8080", true), 0},
		"a mapped address":          {hit("/bin/httpd", "::ffff:10.42.1.167:8080", true), 0},
		"another port of the app":   {hit("/bin/httpd", "10.42.1.167:4444", true), 1},
		"someone outside":           {hit("/bin/httpd", "203.0.113.7:8080", true), 1},
		"a check from inside":       {hit("/bin/httpd", "127.0.0.1:8080", true), 0},
		"a connection to itself":    {hit("/bin/httpd", "127.0.0.1:4444", true), 1},
		"runs what it is told":      {hit("/usr/bin/python3", "10.42.1.167:8080", false), 1},
		"a shell, no address known": {hit("/bin/sh", "", false), 1},
	} {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shop", Name: "shop-1"},
			Spec:   corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Ports: []corev1.ContainerPort{{ContainerPort: 8080}}}}},
			Status: corev1.PodStatus{PodIPs: []corev1.PodIP{{IP: "10.42.1.167"}, {IP: "fd00::7"}}}}
		h := newHarness(t, pod,
			&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}}}},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Sensor}, Data: map[string][]byte{"key": []byte("sensor-key")}},
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Sensor}})
		if code, body := h.do("POST", "/v0/sensor/hits", "sensor-key", []sensor.Hit{c.hit}); code != 204 {
			t.Fatalf("%s: %d %v", name, code, body)
		}
		var l cellv1.AlertList
		if err := h.kube.List(context.Background(), &l); err != nil || len(l.Items) != c.want {
			t.Errorf("%s: %v, %d alerts, want %d", name, err, len(l.Items), c.want)
		}
		if name != "another port of the app" {
			continue
		}
		// The agent found it harmless: the same again counts up, a shell to
		// someone outside is an alert of its own.
		l.Items[0].Status.Verdict = cellv1.VerdictHarmless
		if err := h.kube.Status().Update(context.Background(), &l.Items[0]); err != nil {
			t.Fatal(err)
		}
		shell := hit("/bin/sh", "203.0.113.7:4444", false)
		shell.At = time.Now().Add(time.Minute)
		for _, again := range []sensor.Hit{c.hit, shell, shell, c.hit} {
			h.do("POST", "/v0/sensor/hits", "sensor-key", []sensor.Hit{again})
		}
		if err := h.kube.List(context.Background(), &l); err != nil || len(l.Items) != 2 || l.Items[0].Status.Count+l.Items[1].Status.Count != 5 {
			t.Errorf("after the all-clear: %v %+v", err, l.Items)
		}
	}
}
