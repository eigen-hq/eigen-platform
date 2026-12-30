package health

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// TestLiveDiskGrowth replays courses of a disk of 75 GiB in the real metrics
// store (test/live.sh): what is worked out there no stand-in can tell. A burst
// alarms nobody, whatever the disk did a week ago (E-1253, found on the test
// cell at 69 %), and a disk that runs full is said in time.
func TestLiveDiskGrowth(t *testing.T) {
	base := os.Getenv("METRICS_TEST_URL")
	if base == "" {
		t.Skip("METRICS_TEST_URL is not set (test/live.sh)")
	}
	const size, gib = 75.0, 1 << 30
	// since is how much of a write that began so many days ago and took so many
	// is done, by days before now.
	since := func(ago, began, took float64) float64 { return min(1, max(0, (began-ago)/took)) }
	courses := map[string]struct {
		holds func(ago float64) float64 // GiB
		short bool
	}{
		"quiet, and today a burst":                 {func(ago float64) float64 { return 48 + 4*since(ago, 0.4, 0.4) }, false},
		"17 GiB a week ago, and today a burst":     {func(ago float64) float64 { return 32 + 17*since(ago, 7.5, 0.2) + 3*since(ago, 0.3, 0.3) }, false},
		"every day a burst that goes again":        {func(ago float64) float64 { return 49 + 3*max(0, math.Sin(2*math.Pi*(ago+0.4))) }, false},
		"two weeks of growth, full in twelve days": {func(ago float64) float64 { return 52 - 1.9*ago }, true},
		"growth in working hours, and it is evening": {func(ago float64) float64 {
			ago += 0.6
			return 52 - 1.9*(math.Ceil(ago)-since(ago, math.Ceil(ago), 0.4))
		}, true},
		"3 GiB a day for five days":                  {func(ago float64) float64 { return 42 + 3*max(0, 5-ago) }, true},
		"a log without end since the morning":        {func(ago float64) float64 { return 48 + 20*max(0, 0.6-ago) }, true},
		"14 GiB of images nothing uses, and a burst": {func(ago float64) float64 { return 56 + 4*since(ago, 0.4, 0.4) }, false},
	}
	// What else a machine has mounted says nothing of its disk: the boot
	// partition, an app's full volume, and one larger than the disk it lies on (E-1254).
	type filesystem struct {
		device     string
		used, size float64
	}
	others := []filesystem{{"/dev/sda15", 0.01, 0.24}, {"/dev/longhorn/pvc-full", 0.95, 1}, {"/dev/longhorn/pvc-large", 1, 200}}
	now := time.Now().Truncate(time.Minute)
	var b strings.Builder
	for name, c := range courses {
		for at := now.AddDate(0, 0, -20); !at.After(now); at = at.Add(5 * time.Minute) {
			ms, used := at.UnixMilli(), min(size, c.holds(now.Sub(at).Hours()/24))
			for _, d := range append(others, filesystem{"/dev/sda1", used, size}) {
				fmt.Fprintf(&b, "container_fs_usage_bytes{id=\"/\",device=%q,node=%q} %d %d\n", d.device, name, int64(d.used*gib), ms)
				fmt.Fprintf(&b, "container_fs_limit_bytes{id=\"/\",device=%q,node=%q} %d %d\n", d.device, name, int64(d.size*gib), ms)
			}
			// The file system keeps 3.75 GiB for the system alone; a collector
			// that writes to another disk says nothing of this one (E-1826).
			switch name {
			case "quiet, and today a burst":
				fmt.Fprintf(&b, "cell_disk_kept_bytes{device=\"/dev/sda1\",node=%q} %d %d\n", name, int64(3.75*gib), ms)
			case "3 GiB a day for five days":
				fmt.Fprintf(&b, "cell_disk_kept_bytes{device=\"/dev/sdb1\",node=%q} %d %d\n", name, int64(3.75*gib), ms)
			}
			if strings.Contains(name, "images") {
				fmt.Fprintf(&b, "cell_disk_unused_images_bytes{node=%q} %d %d\n", name, int64(14*gib), ms)
			}
		}
	}
	for _, step := range []struct{ path, body string }{{"/api/v1/import/prometheus", b.String()}, {"/internal/force_flush", ""}} {
		res, err := http.Post(base+step.path, "text/plain", strings.NewReader(step.body))
		if err != nil || res.StatusCode >= 300 {
			t.Fatalf("%s: %v %v", step.path, res, err)
		}
		_ = res.Body.Close()
	}
	kept, err := cell.DiskKept(t.Context(), StoreQuery(base))
	if err != nil || len(kept) != 1 || kept["quiet, and today a burst"]>>20 != 3840 {
		t.Errorf("what is kept for the system: %v %v", kept, err)
	}
	growth, err := cell.DiskGrowth(t.Context(), StoreQuery(base))
	if err != nil || len(growth) != len(courses) {
		t.Fatalf("%d of %d disks: %v %v", len(growth), len(courses), growth, err)
	}
	for name, c := range courses {
		used := int64(c.holds(0) * gib)
		if short, _ := DiskShort(size*gib, used, 0, growth[name]); short != c.short {
			t.Errorf("%s: short %v at %d%% with %.1f GiB a day", name, short, used*100/(size*gib), growth[name]/gib)
		}
	}
}
