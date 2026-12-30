package v1alpha1

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A field that is in the Go types alone is lost in a cell without a word:
// Kubernetes keeps only what deploy/crd names, and a fake client in a test
// keeps everything (E-1669).
func TestGenerated(t *testing.T) {
	crds, code := t.TempDir(), t.TempDir()
	if out, err := exec.Command("go", "tool", "controller-gen", "object", "crd", "paths=.",
		"output:crd:artifacts:config="+crds, "output:object:dir="+code).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for from, to := range map[string]string{crds: "../../deploy/crd", code: "."} {
		made, err := filepath.Glob(filepath.Join(from, "*"))
		if err != nil || len(made) == 0 {
			t.Fatalf("nothing was generated for %s: %v", to, err)
		}
		for _, f := range made {
			want, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			at := filepath.Join(to, filepath.Base(f))
			if got, err := os.ReadFile(at); err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s is not what the types say: run make generate and commit it (%v)", at, err)
			}
		}
	}
}
