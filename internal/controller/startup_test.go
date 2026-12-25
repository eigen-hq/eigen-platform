package controller

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// What starts is asked every second, and a container that hangs ends no later
// and no earlier than by its own checks (E-1123).
func TestAskOften(t *testing.T) {
	get := func(path string) corev1.ProbeHandler {
		return corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: path, Port: intstr.FromInt32(80)}}
	}
	own := &corev1.Probe{ProbeHandler: get("/start"), PeriodSeconds: 7}
	for name, c := range map[string]struct {
		in   corev1.Container
		want int32 // the seconds a start may take; 0: no check of ours
	}{
		"no check":       {in: corev1.Container{}},
		"ready":          {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: get("/")}}, want: patience},
		"a command":      {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"true"}}}}}},
		"its own start":  {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: get("/")}, StartupProbe: own}},
		"alive the same": {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: get("/")}, LivenessProbe: &corev1.Probe{ProbeHandler: get("/"), PeriodSeconds: 30, FailureThreshold: 5}}, want: 150},
		"by default":     {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: get("/")}, LivenessProbe: &corev1.Probe{ProbeHandler: get("/"), InitialDelaySeconds: 5}}, want: 35},
		"alive another":  {in: corev1.Container{ReadinessProbe: &corev1.Probe{ProbeHandler: get("/")}, LivenessProbe: &corev1.Probe{ProbeHandler: get("/live")}}},
	} {
		d, s := &appsv1.Deployment{}, &appsv1.StatefulSet{}
		d.Spec.Template.Spec.Containers, s.Spec.Template.Spec.Containers = []corev1.Container{*c.in.DeepCopy()}, []corev1.Container{*c.in.DeepCopy()}
		askOften(d)
		askOften(s)
		for _, got := range []*corev1.Probe{d.Spec.Template.Spec.Containers[0].StartupProbe, s.Spec.Template.Spec.Containers[0].StartupProbe} {
			switch {
			case c.want == 0 && got != nil && got.PeriodSeconds != own.PeriodSeconds:
				t.Errorf("%s: a check of ours: %+v", name, got)
			case c.want > 0 && (got == nil || got.PeriodSeconds != 1 || got.FailureThreshold != c.want || got.HTTPGet.Path != "/"):
				t.Errorf("%s: %+v, want %d seconds", name, got, c.want)
			}
		}
	}
}
