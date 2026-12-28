package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The platform's Go programs clean up their memory earlier, and Longhorn
// downloads nothing nobody uses (deploy/base/lean.yaml, E-1121); an app's
// pods and Longhorn's volumes stay as they are.
func TestLeanPods(t *testing.T) {
	ctx := context.Background()
	if err := kubectl("apply", "-f", "../../deploy/base/lean.yaml"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kubectl("delete", "-f", "../../deploy/base/lean.yaml"); err != nil {
			t.Error(err)
		}
	})
	for _, ns := range []string{"longhorn-system", "app-lean"} {
		if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	// A pod's containers as "name" or "name=GOGC".
	pod := func(ns string, labels map[string]string, owner string, containers ...string) *corev1.Pod {
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "lean", Labels: labels}}
		if owner != "" {
			p.OwnerReferences = []metav1.OwnerReference{{APIVersion: "x/v1", Kind: owner, Name: "x", UID: "x"}}
		}
		for _, c := range containers {
			name, pace, set := strings.Cut(c, "=")
			c := corev1.Container{Name: name, Image: "x", Env: []corev1.EnvVar{{Name: "OTHER", Value: "1"}}}
			if set {
				c.Env = append(c.Env, corev1.EnvVar{Name: "GOGC", Value: pace})
			}
			p.Spec.Containers = append(p.Spec.Containers, c)
		}
		return p
	}
	for name, c := range map[string]struct {
		pod  *corev1.Pod
		want string
	}{
		"a building block":         {pod("cert-manager", nil, "ReplicaSet", "a", "b"), "a=50 b=50"},
		"one with its own pace":    {pod("cell-system", nil, "", "a=", "b=30", "c"), "a= b=30 c=50"},
		"a job":                    {pod("cell-system", nil, "Job", "a"), "a"},
		"an app":                   {pod("app-lean", nil, "", "a"), "a"},
		"the volumes":              {pod("longhorn-system", map[string]string{"longhorn.io/component": "instance-manager"}, "InstanceManager", "a"), "a"},
		"a download ahead":         {pod("longhorn-system", nil, "DaemonSet", "longhorn-manager", "pre-pull-share-manager-image"), "longhorn-manager=50"},
		"without a download ahead": {pod("longhorn-system", nil, "DaemonSet", "longhorn-manager"), "longhorn-manager=50"},
	} {
		eventually(t, func() error {
			p := c.pod.DeepCopy()
			if err := k8s.Create(ctx, p, client.DryRunAll); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			var got []string
			for _, c := range p.Spec.Containers {
				s := c.Name
				for _, e := range c.Env {
					if e.Name == "GOGC" {
						s += "=" + e.Value
					}
				}
				got = append(got, s)
			}
			if g := strings.Join(got, " "); g != c.want {
				return fmt.Errorf("%s: got %q, want %q", name, g, c.want)
			}
			return nil
		})
	}
}

// Longhorn's helpers elect no leader while each has one pod (E-1127); what has
// more, and what is not Longhorn's, stays as it is.
func TestLeanElections(t *testing.T) {
	ctx := context.Background()
	if err := kubectl("apply", "-f", "../../deploy/base/lean.yaml"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kubectl("delete", "--ignore-not-found", "-f", "../../deploy/base/lean.yaml"); err != nil {
			t.Error(err)
		}
	})
	for _, ns := range []string{"longhorn-system", "app-lean"} {
		if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	const elects = "--v=2 --leader-election --leader-election-namespace=$(POD_NAMESPACE) --kube-api-qps=50"
	for name, c := range map[string]struct {
		ns   string
		pods int32
		args string
		want string
	}{
		"a helper":         {"longhorn-system", 1, elects, "Recreate --v=2 --kube-api-qps=50"},
		"one of several":   {"longhorn-system", 2, elects, "RollingUpdate " + elects},
		"one without":      {"longhorn-system", 1, "--v=2", "RollingUpdate --v=2"},
		"an app's program": {"app-lean", 1, elects, "RollingUpdate " + elects},
	} {
		eventually(t, func() error {
			labels := map[string]string{"app": "x"}
			d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: c.ns, Name: "csi-x"}, Spec: appsv1.DeploymentSpec{
				Replicas: &c.pods, Selector: &metav1.LabelSelector{MatchLabels: labels}, Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: labels},
					Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "x", Image: "x", Args: strings.Fields(c.args)}}},
				}}}
			if err := k8s.Create(ctx, d, client.DryRunAll); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if got := string(d.Spec.Strategy.Type) + " " + strings.Join(d.Spec.Template.Spec.Containers[0].Args, " "); got != c.want {
				return fmt.Errorf("%s: got %q, want %q", name, got, c.want)
			}
			return nil
		})
	}
}

// The building blocks are asked every second until they are ready for the
// first time, and then as their projects say (E-1226).
func TestEarlyReady(t *testing.T) {
	ctx := context.Background()
	if err := kubectl("apply", "-f", "../../deploy/base/lean.yaml"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kubectl("delete", "--ignore-not-found", "-f", "../../deploy/base/lean.yaml"); err != nil {
			t.Error(err)
		}
	})
	for _, ns := range []string{"longhorn-system", "app-lean"} {
		if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	web := corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/healthz", Port: intstr.FromInt32(9502), Scheme: corev1.URISchemeHTTPS}}
	seldom := &corev1.Probe{ProbeHandler: web, InitialDelaySeconds: 10, PeriodSeconds: 10, TimeoutSeconds: 5}
	for name, c := range map[string]struct {
		ns   string
		c    corev1.Container
		want string
	}{
		"a building block":       {"longhorn-system", corev1.Container{ReadinessProbe: seldom}, "start 0/1/600 t5 /healthz ready 0/10"},
		"one with a port only":   {"longhorn-system", corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString("x")}}, InitialDelaySeconds: 10, PeriodSeconds: 10}}, "start 0/1/600 t1 x ready 0/10"},
		"one that asks at start": {"longhorn-system", corev1.Container{ReadinessProbe: seldom, StartupProbe: &corev1.Probe{ProbeHandler: web, PeriodSeconds: 3, FailureThreshold: 9}}, "start 0/3/9 t1 /healthz ready 10/10"},
		"one that says nothing":  {"longhorn-system", corev1.Container{}, ""},
		"a command":              {"longhorn-system", corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"x"}}}, PeriodSeconds: 10}}, "ready 0/10"},
		"an app":                 {"app-lean", corev1.Container{ReadinessProbe: seldom}, "ready 10/10"},
	} {
		eventually(t, func() error {
			c.c.Name, c.c.Image = "x", "x"
			p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: c.ns, Name: "early"}, Spec: corev1.PodSpec{Containers: []corev1.Container{*c.c.DeepCopy(), {Name: "y", Image: "y"}}}}
			if err := k8s.Create(ctx, p, client.DryRunAll); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			var got []string
			if s := p.Spec.Containers[0].StartupProbe; s != nil {
				at := ""
				if s.HTTPGet != nil && s.HTTPGet.Port.IntValue() == 9502 && s.HTTPGet.Scheme == corev1.URISchemeHTTPS {
					at = s.HTTPGet.Path
				} else if s.TCPSocket != nil {
					at = s.TCPSocket.Port.String()
				}
				got = append(got, fmt.Sprintf("start %d/%d/%d t%d %s", s.InitialDelaySeconds, s.PeriodSeconds, s.FailureThreshold, s.TimeoutSeconds, at))
			}
			if r := p.Spec.Containers[0].ReadinessProbe; r != nil {
				got = append(got, fmt.Sprintf("ready %d/%d", r.InitialDelaySeconds, r.PeriodSeconds))
			}
			if g := strings.Join(got, " "); g != c.want {
				return fmt.Errorf("%s: got %q, want %q", name, g, c.want)
			}
			return nil
		})
	}
}

// Longhorn's pod that only brings its program to the machine is asked by a
// command once a minute, not twenty-four times (E-1470); its volumes' own
// pods, and one like it elsewhere, stay as they are.
func TestLeanEngine(t *testing.T) {
	ctx := context.Background()
	if err := kubectl("apply", "-f", "../../deploy/base/lean.yaml"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kubectl("delete", "--ignore-not-found", "-f", "../../deploy/base/lean.yaml"); err != nil {
			t.Error(err)
		}
	})
	for _, ns := range []string{"longhorn-system", "app-lean"} {
		if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
	asks := func(command string) *corev1.Probe {
		return &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"sh", "-c", command}}},
			InitialDelaySeconds: 3, TimeoutSeconds: 4, PeriodSeconds: 5, FailureThreshold: 3}
	}
	for name, c := range map[string]struct{ ns, component, want string }{
		"the program's pod": {"longhorn-system", "engine-image", "start ready 0/1/600 t4, ready 0/60/3 t4, live 0/60/3 t4"},
		"the volumes' pod":  {"longhorn-system", "instance-manager", "ready 3/5/3 t4, live 3/5/3 t4"},
		"an app's":          {"app-lean", "engine-image", "ready 3/5/3 t4, live 3/5/3 t4"},
	} {
		eventually(t, func() error {
			p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: c.ns, Name: "engine", Labels: map[string]string{"longhorn.io/component": c.component}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "x", Image: "x", ReadinessProbe: asks("ready"), LivenessProbe: asks("live")}}}}
			if err := k8s.Create(ctx, p, client.DryRunAll); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			var got []string
			one := p.Spec.Containers[0]
			for i, probe := range []*corev1.Probe{one.StartupProbe, one.ReadinessProbe, one.LivenessProbe} {
				if probe != nil {
					got = append(got, fmt.Sprintf("%s%s %d/%d/%d t%d", []string{"start ", "", ""}[i], probe.Exec.Command[2],
						probe.InitialDelaySeconds, probe.PeriodSeconds, probe.FailureThreshold, probe.TimeoutSeconds))
				}
			}
			if g := strings.Join(got, ", "); g != c.want {
				return fmt.Errorf("%s: got %q, want %q", name, g, c.want)
			}
			return nil
		})
	}
}
