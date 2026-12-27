package apiserver

import (
	"net"
	"net/url"
	"os"
	"testing"

	"k8s.io/client-go/discovery"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestStartPortTaken(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./test/apiserver runs this)")
	}
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	env := &envtest.Environment{ControlPlane: envtest.ControlPlane{Etcd: &envtest.Etcd{URL: &url.URL{Scheme: "http", Host: other.Addr().String()}}}}
	defer func() { _ = env.Stop() }()
	cfg, err := Start(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := discovery.NewDiscoveryClientForConfigOrDie(cfg).ServerVersion(); err != nil {
		t.Error(err)
	}
}
