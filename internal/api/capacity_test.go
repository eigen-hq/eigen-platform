package api

import (
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Viewers and agents read the cell's room; reservations count the pods of
// the apps on ready machines.
func TestCapacity(t *testing.T) {
	n := node("server", true, true, "203.0.113.1")
	n.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi"), corev1.ResourceCPU: resource.MustParse("4")}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "wiki-0"}, Spec: corev1.PodSpec{NodeName: "server",
		Containers: []corev1.Container{{Name: "app", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("7Gi")}}}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning}}
	h := newHarness(t, n, node("away", false, false, "203.0.113.2"), installed("wiki", "oidc"), pod)
	status, body := h.do("GET", "/v0/capacity", "agent", nil)
	v, _ := body.(map[string]any)
	if status != 200 || v["enough"] != false || !strings.HasPrefix(fmt.Sprint(v["summary"]), "Add a machine with at least 1 GB of memory.") {
		t.Errorf("%d %v", status, body)
	}
	if status, _ := h.do("GET", "/v0/capacity", "none", nil); status != 403 {
		t.Errorf("no role: %d", status)
	}
}
