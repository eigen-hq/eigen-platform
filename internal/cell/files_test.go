package cell

import "testing"

func TestFilesRoom(t *testing.T) {
	const gb = int64(1) << 30
	disk := func(free, volume int64, plan int64) Files {
		return Files{DiskSize: 1000 * gb, DiskFree: free * gb, Volume: volume, Plan: plan * gb, Buckets: map[string]int64{"a": 100 * gb, "b": 50 * gb}}
	}
	for name, tc := range map[string]struct {
		f                      Files
		own                    int64
		limit, auto, max, free int64
	}{
		"half of the disk":             {disk(800, -1, 0), 0, 500, 500, 700, 350},
		"an admin's own":               {disk(800, -1, 0), 600, 600, 500, 700, 450},
		"never above the most":         {disk(800, -1, 0), 900, 700, 500, 700, 550},
		"less than they take":          {disk(800, -1, 0), 100, 100, 500, 700, 0},
		"the plan's room":              {disk(800, -1, 300), 0, 300, 300, 300, 150},
		"a plan above the disk":        {disk(800, -1, 5000), 0, 700, 700, 700, 550},
		"a quarter of the disk stays":  {disk(300, -1, 0), 0, 500, 500, 700, 50},
		"a disk that others filled":    {disk(200, -1, 0), 0, 500, 500, 700, 0},
		"a volume that is still small": {disk(800, 20*gb, 0), 0, 500, 500, 700, 20},
	} {
		r := tc.f.Room(tc.own * gb)
		if near(r.Limit) != tc.limit || near(r.Auto) != tc.auto || near(r.Max) != tc.max || near(r.Free) != tc.free || near(r.Used) != 150 {
			t.Errorf("%s: limit %d auto %d max %d free %d used %d", name, near(r.Limit), near(r.Auto), near(r.Max), near(r.Free), near(r.Used))
		}
	}
}

// near is n in GiB, rounded.
func near(n int64) int64 { return (n + 1<<29) >> 30 }
