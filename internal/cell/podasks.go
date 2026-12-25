package cell

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/component-helpers/resource"
)

// PodAsks is what the scheduler holds for p on its machine, by its own
// calculation: containers that start first and keep running beside the others,
// as the one that archives a database does, count on top.
func PodAsks(p *corev1.Pod) corev1.ResourceList {
	return resource.PodRequests(p, resource.PodResourcesOptions{})
}

// PodMemory is the memory of it, in bytes.
func PodMemory(p *corev1.Pod) int64 {
	asks := PodAsks(p)
	return asks.Memory().Value()
}
