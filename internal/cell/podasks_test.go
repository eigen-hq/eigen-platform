package cell

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// A database's pod asks for the database and for what archives it, which
// starts first and keeps running (found on the test cell: a build began
// without the room for it).
func TestPodAsks(t *testing.T) {
	c := func(name, memory string, stays bool) corev1.Container {
		c := corev1.Container{Name: name, Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)}}}
		if stays {
			always := corev1.ContainerRestartPolicyAlways
			c.RestartPolicy = &always
		}
		return c
	}
	p := &corev1.Pod{Spec: corev1.PodSpec{
		InitContainers: []corev1.Container{c("bootstrap", "200Mi", false), c("plugin-barman-cloud", "128Mi", true)},
		Containers:     []corev1.Container{c("postgres", "128Mi", false)},
	}}
	if got := PodMemory(p) >> 20; got != 256 {
		t.Errorf("a database with its archiver asks for %d MiB, want 256", got)
	}
	p.Spec.InitContainers = p.Spec.InitContainers[:1]
	if got := PodMemory(p) >> 20; got != 200 {
		t.Errorf("a pod whose first container needs the most asks for %d MiB, want 200", got)
	}
}
