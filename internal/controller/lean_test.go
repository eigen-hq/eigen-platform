package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
