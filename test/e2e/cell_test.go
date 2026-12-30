//go:build e2e

// End-to-end tests against the local cell (make cell-up).
package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sync"
	"testing"

	"github.com/go-logr/logr"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/test/e2e/held"
)

func repoRoot() string {
	_, file, _, _ := goruntime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func kube(t *testing.T) client.Client {
	t.Helper()
	throwaway(t)
	c, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func connect() (client.Client, error) {
	ctrllog.SetLogger(logr.Discard())
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return nil, err
	}
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return nil, err
	}
	if err := cellv1.AddToScheme(scheme); err != nil {
		return nil, err
	}
	return client.New(cfg, client.Options{Scheme: scheme})
}

// cellDomain is the cell's own, asked once a run.
var cellDomain = sync.OnceValues(func() (string, error) {
	c, err := connect()
	if err != nil {
		return "", err
	}
	cfg, err := cell.LoadConfig(context.Background(), c)
	return cfg.Domain, err
})

// throwaway ends a test before it touches a cell where people work (E-1840).
func throwaway(t *testing.T) {
	t.Helper()
	d, err := cellDomain()
	if err != nil {
		t.Fatal(err)
	}
	if why := held.Why(d, t.Name()); why != "" {
		t.Fatal(why)
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = repoRoot()
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// Every base service is healthy and the login page answers.
func TestCellStatus(t *testing.T) {
	t.Log(run(t, "go", "run", "./cmd/cellctl", "status"))
}
