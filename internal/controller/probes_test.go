package controller

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Each container gets the probes its manifest declares, on the app's port
// unless it names one (E-382).
func TestContainerProbes(t *testing.T) {
	src := cellv1.ImageSource{Repository: "example/app",
		Probes:     &cellv1.Probes{Start: &cellv1.Probe{Path: "/health", FailureThreshold: 60}, Live: &cellv1.Probe{TCP: true}},
		Containers: []cellv1.Container{{Name: "worker", Probes: &cellv1.Probes{Live: &cellv1.Probe{Command: []string{"worker", "ping"}, PeriodSeconds: 30}}}, {Name: "cron"}}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Version: "1", Access: cellv1.Access{Port: 8080}}}
	var pod []string
	for _, o := range imageWorkload(app, src, "", nil, nil) {
		if d, ok := o.(*appsv1.Deployment); ok {
			for _, c := range d.Spec.Template.Spec.Containers {
				pod = append(pod, c.Name)
				switch c.Name {
				case "app":
					if s := c.StartupProbe; s == nil || s.HTTPGet == nil || s.HTTPGet.Path != "/health" || s.HTTPGet.Port.IntValue() != 8080 || s.FailureThreshold != 60 || s.PeriodSeconds != 10 {
						t.Errorf("start: %+v", s)
					}
					if l := c.LivenessProbe; l == nil || l.TCPSocket == nil || l.TCPSocket.Port.IntValue() != 8080 || c.ReadinessProbe != nil {
						t.Errorf("live %+v, ready %+v", l, c.ReadinessProbe)
					}
				case "worker":
					if l := c.LivenessProbe; l == nil || l.Exec == nil || l.Exec.Command[1] != "ping" || l.PeriodSeconds != 30 || l.FailureThreshold != 3 {
						t.Errorf("worker live: %+v", l)
					}
				case "cron":
					if c.LivenessProbe != nil || c.ReadinessProbe != nil || c.StartupProbe != nil {
						t.Error("probes nobody declared")
					}
				}
			}
		}
	}
	if len(pod) != 3 {
		t.Fatalf("containers %v", pod)
	}
}

// A probe asks one way only.
func TestProbeAsksOneWay(t *testing.T) {
	spec := cellv1.AppSpec{Version: "1", Access: cellv1.Access{Subdomain: "probe-rule", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}},
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/x", Probes: &cellv1.Probes{Live: &cellv1.Probe{Path: "/", TCP: true}}}}}
	err := k8s.Create(context.Background(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "probe-rule"}, Spec: spec})
	if err == nil || !strings.Contains(err.Error(), "asks one way") {
		t.Errorf("a probe of two ways: %v", err)
	}
}
