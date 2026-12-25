package deploy

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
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

// After a hard stop Longhorn brings a volume back only on a disk with more
// free than this share. The kubelet starts pods down to 5 % free, so at any
// higher share a disk could run the cell and keep its volumes down (E-1053).
func TestLonghornHealsOnAFullDisk(t *testing.T) {
	var chart struct {
		Spec struct{ ValuesContent string } `json:"spec"`
	}
	if err := yaml.Unmarshal([]byte(read(t, "base/storage-longhorn.yaml")), &chart); err != nil {
		t.Fatal(err)
	}
	var values struct {
		DefaultSettings struct{ StorageMinimalAvailablePercentage *int }
	}
	if err := yaml.Unmarshal([]byte(chart.Spec.ValuesContent), &values); err != nil {
		t.Fatal(err)
	}
	kubelet := regexp.MustCompile(`nodefs\.available: (\d+)%`).FindStringSubmatch(read(t, "node.sh"))
	if kubelet == nil {
		t.Fatal("node.sh sets no nodefs.available")
	}
	if n := values.DefaultSettings.StorageMinimalAvailablePercentage; n == nil || strconv.Itoa(*n) != kubelet[1] {
		t.Errorf("storageMinimalAvailablePercentage is not the kubelet's line, %s", kubelet[1])
	}
}

// Each night the space of deleted files goes back to the disk (E-1053), one
// volume at a time, and never with a snapshot somebody took.
func TestVolumesGiveBackWhatIsDeleted(t *testing.T) {
	var job struct {
		Kind string
		Spec struct {
			Name, Task, Cron string
			Groups           []string
			Concurrency      int
		}
	}
	for _, doc := range strings.Split(read(t, "base/storage-longhorn-classes.yaml"), "\n---\n") {
		if err := yaml.Unmarshal([]byte(doc), &job); err != nil {
			t.Fatal(err)
		}
		if job.Kind == "RecurringJob" {
			break
		}
	}
	if s := job.Spec; s.Task != "filesystem-trim" || !slices.Equal(s.Groups, []string{"default"}) || s.Concurrency != 1 || !regexp.MustCompile(`^\d+ [0-4] \* \* \*$`).MatchString(s.Cron) {
		t.Errorf("no nightly trim of every volume: %+v", job)
	}
	if strings.Contains(read(t, "base/storage-longhorn.yaml"), "removeSnapshotsDuringFilesystemTrim") {
		t.Error("the trim would remove snapshots somebody took")
	}
}

// What the collectors keep on the machine while their store is away has an end
// (E-1053): by default it grows until the disk is full.
func TestCollectorsKeepABoundedBuffer(t *testing.T) {
	for _, file := range []string{"base/logs.yaml", "base/metrics.yaml"} {
		s := read(t, file)
		if n := strings.Count(s, "- -remoteWrite.url="); n == 0 || strings.Count(s, "- -remoteWrite.maxDiskUsagePerURL=") != n {
			t.Errorf("%s: %d stores written to, each needs a -remoteWrite.maxDiskUsagePerURL", file, n)
		}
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
