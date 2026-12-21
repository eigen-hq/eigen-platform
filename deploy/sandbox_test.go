package deploy

import (
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The pods the operator puts into the sandbox name the RuntimeClass the
// cell has, and only machines node.sh gave gVisor take them (E-490).
func TestSandbox(t *testing.T) {
	var rc map[string]any
	if err := yaml.Unmarshal([]byte(read(t, "base/sandbox.yaml")), &rc); err != nil {
		t.Fatal(err)
	}
	if name := dig(rc, "metadata", "name"); name != cell.Sandbox {
		t.Errorf("RuntimeClass %v, the operator names %s", name, cell.Sandbox)
	}
	handler, _ := rc["handler"].(string)
	node := string(node)
	if !strings.Contains(node, "containerd.runtimes."+handler+`"`) {
		t.Errorf("node.sh gives containerd no runtime %s", handler)
	}
	for label, v := range dig(rc, "scheduling", "nodeSelector").(map[string]any) {
		if !strings.Contains(node, "label --overwrite node \"$node\" "+label+"="+v.(string)) {
			t.Errorf("node.sh does not label a machine %s=%v", label, v)
		}
	}
}

// A sandbox's sentry holds its app's memory outside the containers the
// kubelet caps, so the pods' slice as a whole gets no swap (E-611).
func TestPodsNeverSwap(t *testing.T) {
	for _, want := range []string{"kubepods.slice.d/50-cell-noswap.conf", `MemorySwapMax=0`, "set-property --runtime kubepods.slice MemorySwapMax=0"} {
		if !strings.Contains(string(node), want) {
			t.Errorf("node.sh lacks %s", want)
		}
	}
}
