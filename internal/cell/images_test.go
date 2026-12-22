package cell

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// A further container is pinned by digest, unless its tag names the app's
// version: an update changes that alone, and the container comes along
// (E-775).
func TestPinImagesFollowsVersion(t *testing.T) {
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1", Labels: map[string]string{corev1.LabelArchStable: "amd64"}},
		Status: corev1.NodeStatus{NodeInfo: corev1.NodeSystemInfo{Architecture: "amd64"}}}
	digest := "sha256:" + strings.Repeat("a", 64)
	var asked []string
	resolve := func(_ context.Context, ref string) (*oci.Image, error) {
		asked = append(asked, ref)
		return &oci.Image{Digest: digest, Platforms: []string{"linux/amd64"}}, nil
	}
	s := &cellv1.AppSpec{Version: "4.1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/web", Containers: []cellv1.Container{
		{Name: "worker", Repository: "example/worker", Tag: "{{ .app.version }}"},
		{Name: "store", Repository: "example/store", Tag: "26.3"},
	}}}}
	if err := PinImages(t.Context(), fake.NewClientBuilder().WithObjects(node).Build(), resolve, "ai", s); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(asked, " "); got != "example/web:4.1 example/worker:4.1 example/store:26.3" {
		t.Errorf("asked for %s", got)
	}
	c := s.Source.Image.Containers
	if c[0].Tag != "{{ .app.version }}" || c[1].Tag != "26.3@"+digest || s.Digests["4.1"] != cellv1.Digest(digest) {
		t.Errorf("tags %q and %q, digests %v", c[0].Tag, c[1].Tag, s.Digests)
	}
}
