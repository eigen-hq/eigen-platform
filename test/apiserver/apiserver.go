// Package apiserver starts the real API server some tests ask (envtest).
package apiserver

import (
	"os"
	"testing"

	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// For starts one with these CRDs for a test. Where none is installed the
// test is skipped.
func For(t testing.TB, crds ...string) *rest.Config {
	t.Helper()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg sets it)")
	}
	env := &envtest.Environment{CRDDirectoryPaths: crds, ErrorIfCRDPathMissing: true}
	t.Cleanup(func() { _ = env.Stop() })
	cfg, err := Start(env)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// Start starts env. envtest looks for a free port and listens on it a moment
// later. When something else took it in between, all five of its tries ask
// for the same one: what did not start gets other ports.
func Start(env *envtest.Environment) (*rest.Config, error) {
	for try := 1; ; try++ {
		cfg, err := env.Start()
		if err == nil || try == 3 {
			return cfg, err
		}
		_ = env.Stop()
		env.ControlPlane = envtest.ControlPlane{}
	}
}
