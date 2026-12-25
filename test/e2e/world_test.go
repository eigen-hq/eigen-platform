//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Tests that need no server of their own, such as what the API, the gateway
// and the identity do together, also run in the whole cell on one computer
// (make e2e-world, test/world). It is reached through two proxies: as somebody
// outside, and as one of its pods. Nothing there enforces a network policy.
var inWorld = os.Getenv("WORLD_CONTROL") != ""

func init() {
	if inWorld {
		os.Setenv("HTTPS_PROXY", os.Getenv("WORLD_OUTSIDE"))
		os.Setenv("HTTP_PROXY", os.Getenv("WORLD_INSIDE"))
		os.Setenv("SSL_CERT_FILE", filepath.Join(filepath.Dir(os.Getenv("WORLD_FILES")), "ca.crt"))
		for _, name := range []string{"NO_PROXY", "no_proxy"} {
			os.Unsetenv(name)
		}
	}
}

// notInWorld skips a test there which shows what only a machine or a real
// model does.
func notInWorld(t *testing.T, why string) {
	t.Helper()
	if inWorld {
		t.Skip("not in the world on one computer: " + why)
	}
}

// forReal lets the app an install request is for run as it is; the world plays
// what others made, unless a test needs it.
func forReal(t *testing.T, install any) {
	t.Helper()
	if !inWorld {
		return
	}
	app, _ := field(install, "name").(string)
	if text, _ := field(install, "manifestYaml").(string); app == "" {
		var m cellv1.App
		if err := yaml.Unmarshal([]byte(text), &m); err != nil {
			t.Fatal(err)
		}
		app = m.Name
	}
	resp, err := http.Post(os.Getenv("WORLD_CONTROL")+"/real?namespace="+url.QueryEscape("app-"+app), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode/100 != 2 {
		t.Fatalf("%s for real: HTTP %d %s", app, resp.StatusCode, body)
	}
}
