package deploy

import (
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
