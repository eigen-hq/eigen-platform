package controller

import (
	"cmp"
	"reflect"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// patience is how many seconds a container without a liveness check may take
// to start before it starts over: a day, since nothing ended it before.
const patience = 24 * 60 * 60

// askOften has a part of an app that starts asked every second whether it is
// ready (E-1123). By its own check alone it is asked right after its start,
// when nothing is ready yet, and then every 10 seconds: a person who installs,
// updates or restarts an app waits for the next question, not for the app.
func askOften(o client.Object) {
	var pod *corev1.PodSpec
	switch o := o.(type) {
	case *appsv1.Deployment:
		pod = &o.Spec.Template.Spec
	case *appsv1.StatefulSet:
		pod = &o.Spec.Template.Spec
	default:
		return
	}
	for i := range pod.Containers {
		c := &pod.Containers[i]
		// Not where the check is a command, which costs a process each time.
		if c.StartupProbe != nil || c.ReadinessProbe == nil || c.ReadinessProbe.Exec != nil {
			continue
		}
		start := &corev1.Probe{ProbeHandler: c.ReadinessProbe.ProbeHandler, TimeoutSeconds: c.ReadinessProbe.TimeoutSeconds, PeriodSeconds: 1, FailureThreshold: patience}
		if live := c.LivenessProbe; live != nil {
			// The liveness check rests while a container starts. Where it asks
			// the same, the start ends one that hangs as early; where it asks
			// something else, it stays as the app has it.
			if !reflect.DeepEqual(live.ProbeHandler, c.ReadinessProbe.ProbeHandler) {
				continue
			}
			start.FailureThreshold = live.InitialDelaySeconds + cmp.Or(live.PeriodSeconds, 10)*cmp.Or(live.FailureThreshold, 3)
		}
		c.StartupProbe = start
	}
}
