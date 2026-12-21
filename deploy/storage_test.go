package deploy

import (
	"encoding/json"
	"testing"

	"sigs.k8s.io/yaml"
)

// Longhorn's UI stays off: its nginx proxies the manager API without a
// sign-in, so any pod of the cell could delete or detach any volume (E-240).
func TestLonghornUIOff(t *testing.T) {
	var chart struct {
		Spec struct{ ValuesContent string } `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(read(t, "base/storage-longhorn.yaml")), &chart); err != nil {
		t.Fatal(err)
	}
	var values struct {
		LonghornUI struct{ Replicas *int } `json:"longhornUI"`
	}
	if err := yaml.Unmarshal([]byte(chart.Spec.ValuesContent), &values); err != nil {
		t.Fatal(err)
	}
	if r := values.LonghornUI.Replicas; r == nil || *r != 0 {
		t.Errorf("longhornUI.replicas = %v, want 0", r)
	}
}

// Longhorn's controllers ask for memory (E-609). The CSI components' requests
// are one JSON setting, which Longhorn refuses whole when it does not parse.
func TestLonghornAsksForMemory(t *testing.T) {
	var chart struct {
		Spec struct{ ValuesContent string } `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(read(t, "base/storage-longhorn.yaml")), &chart); err != nil {
		t.Fatal(err)
	}
	type asks struct{ Requests struct{ Memory string } }
	var values struct {
		LonghornManager, LonghornGlobalManager struct{ Resources asks }
		DefaultSettings                        struct{ SystemManagedCSIComponentsResourceLimits, PriorityClass string }
	}
	if err := yaml.Unmarshal([]byte(chart.Spec.ValuesContent), &values); err != nil {
		t.Fatal(err)
	}
	var csi map[string]asks
	if err := json.Unmarshal([]byte(values.DefaultSettings.SystemManagedCSIComponentsResourceLimits), &csi); err != nil {
		t.Fatal(err)
	}
	csi["longhorn-manager"], csi["longhorn-global-manager"] = values.LonghornManager.Resources, values.LonghornGlobalManager.Resources
	for _, name := range []string{"longhorn-manager", "longhorn-global-manager", "csi-attacher", "csi-provisioner", "csi-resizer", "csi-snapshotter", "longhorn-csi-plugin", "node-driver-registrar", "longhorn-liveness-probe"} {
		if csi[name].Requests.Memory == "" {
			t.Errorf("%s asks for no memory", name)
		}
	}
	// The instance manager asks for none: its class keeps it (E-611).
	if values.DefaultSettings.PriorityClass != "system-node-critical" {
		t.Errorf("the parts Longhorn starts itself are %q, not system-node-critical", values.DefaultSettings.PriorityClass)
	}
}
