package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A device's first question wakes the network that sleeps, and waits for its
// answer (E-1468). What the network answers comes to the device as it is.
func TestADeviceWakesTheMesh(t *testing.T) {
	var asked atomic.Int32
	mesh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.String() == "/key?v=1":
			http.Error(w, "unsupported client version", http.StatusBadRequest)
		case asked.Add(1) == 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"publicKey":"mkey:1"}`))
		}
	}))
	defer mesh.Close()
	use := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MeshUse}}
	kube := fakeCell().WithObjects(use).Build()
	s := &Server{Kube: kube, Mesh: &Mesh{Host: "mesh.x", URL: mesh.URL, HTTP: mesh.Client()}}
	h := s.Handler()
	get := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		return w
	}
	wanted := func() string {
		if err := kube.Get(context.Background(), client.ObjectKeyFromObject(use), use); err != nil {
			t.Fatal(err)
		}
		return use.Data[cell.MeshWanted]
	}
	if w := get("https://mesh.x/key?v=1"); w.Code != http.StatusBadRequest || wanted() != "" {
		t.Errorf("one too old: %d, wanted %q", w.Code, wanted())
	}
	if w := get("https://mesh.x/key?v=130"); w.Code != http.StatusOK || w.Body.String() != `{"publicKey":"mkey:1"}` || wanted() == "" {
		t.Errorf("the key: %d %s, wanted %q", w.Code, w.Body, wanted())
	}
	// One that finds it awake holds it too, while its person signs in.
	use.Data = nil
	if err := kube.Update(context.Background(), use); err != nil {
		t.Fatal(err)
	}
	s.Mesh.noted.Store(0)
	if w := get("https://mesh.x/key?v=130"); w.Code != http.StatusOK || wanted() == "" {
		t.Errorf("the key of one that runs: %d, wanted %q", w.Code, wanted())
	}
	if w := get("https://api.x/key?v=130"); w.Code != http.StatusNotFound {
		t.Errorf("on another host: %d", w.Code)
	}
}
