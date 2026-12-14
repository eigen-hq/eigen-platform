package health

import "testing"

// Data at risk is an emergency by the kind of the warning (E-568).
func TestDataAtRisk(t *testing.T) {
	for id, want := range map[string]bool{"backup/app-wiki": true, "backup-target": true, "disk/node-1": true, "volumes": true,
		"restore-test/app-wiki": false, "dns-records": false, "workloads/cell-system": false} {
		if got := DataAtRisk(id); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
}
