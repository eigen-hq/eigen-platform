package controller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The pods Longhorn's chart gives no request get one from the cell's
// admission policy (E-609); what a container asks for itself stays.
func TestLonghornMemoryPolicy(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("../../deploy/base/storage-longhorn.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for dec := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(raw), 4096); ; {
		u := &unstructured.Unstructured{}
		if err := dec.Decode(&u.Object); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(u.GetAPIVersion(), "admissionregistration.k8s.io/") {
			continue
		}
		if err := k8s.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = k8s.Delete(ctx, u) }()
	}
	if err := k8s.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "longhorn-system"}}); client.IgnoreAlreadyExists(err) != nil {
		t.Fatal(err)
	}
	cpu := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("100m")}
	own := corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("96Mi")}
	// The API server needs a moment to take a new policy.
	eventually(t, func() error {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "im", Namespace: "longhorn-system"}, Spec: corev1.PodSpec{Containers: []corev1.Container{
			{Name: "instance-manager", Image: "im", Resources: corev1.ResourceRequirements{Requests: cpu.DeepCopy()}},
			{Name: "sidecar", Image: "im"},
			{Name: "set", Image: "im", Resources: corev1.ResourceRequirements{Requests: own.DeepCopy()}},
		}}}
		if err := k8s.Create(ctx, pod, client.DryRunAll); err != nil {
			return err
		}
		c := pod.Spec.Containers
		got := fmt.Sprint(c[0].Resources.Requests.Memory(), c[0].Resources.Requests.Cpu(), c[1].Resources.Requests.Memory(), c[2].Resources.Requests.Memory())
		if got != "256Mi 100m 16Mi 96Mi" {
			return fmt.Errorf("requests %s", got)
		}
		return nil
	})
}
