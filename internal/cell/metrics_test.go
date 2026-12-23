package cell

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// An image counts as unused only while no pod on that machine names it, by
// its digest or its tag; its packed size stands for what it takes on disk.
func TestUnusedImages(t *testing.T) {
	image := func(size int64, names ...string) corev1.ContainerImage {
		return corev1.ContainerImage{Names: names, SizeBytes: size}
	}
	node := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Images: []corev1.ContainerImage{
		image(1000, "ghcr.io/x/app@sha256:new", "ghcr.io/x/app:2"),
		image(200, "ghcr.io/x/app@sha256:old", "ghcr.io/x/app:1"),
		image(3000, "ghcr.io/x/tool:5"),
		image(40, "ghcr.io/x/elsewhere@sha256:else"),
	}}}
	pods := []corev1.Pod{
		{Spec: corev1.PodSpec{NodeName: "m1", InitContainers: []corev1.Container{{Image: "ghcr.io/x/tool:5"}}},
			// The runtime names a running image by its config, the digest is in the ID.
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Image: "sha256:config", ImageID: "mirror.internal/x/app@sha256:new"}}}},
		{Spec: corev1.PodSpec{NodeName: "m2", Containers: []corev1.Container{{Image: "ghcr.io/x/elsewhere@sha256:else"}}}},
	}
	if got := UnusedImages(&node, pods); got != 240*imageOnDisk {
		t.Errorf("unused: %d", got)
	}

	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(raw)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	if err := RecordUnusedImages(context.Background(), srv.URL, []corev1.Node{node}, pods); err != nil || path != "/api/v1/import/prometheus" ||
		body != "cell_disk_unused_images_bytes{node=\"m1\"} 840\n" {
		t.Errorf("%v %s %q", err, path, body)
	}
}
