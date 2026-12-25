package cell

import (
	"encoding/json"
	"fmt"
	"strconv"

	corev1 "k8s.io/api/core/v1"
)

// The room for the files apps keep in the cell's object storage (E-642).
// ConfigMap FilesConfig holds the admin's own limit (FilesLimitKey, bytes;
// without it the rule decides) and what the operator measured
// (FilesStatusKey).
const (
	FilesConfig    = "cell-files"
	FilesLimitKey  = "limit"
	FilesStatusKey = "status"
	// FilesLimitMin is the least an admin may set.
	FilesLimitMin = 1 << 30
)

// Files is what the operator measured: the disk the object storage lies
// on, what the host's plan includes and what each bucket holds.
type Files struct {
	// DiskSize and DiskFree are the machine's disk; zero size: not measured,
	// and nothing is limited.
	DiskSize int64 `json:"diskSize"`
	DiskFree int64 `json:"diskFree"`
	// Machine is the one whose disk it is.
	Machine string `json:"machine,omitempty"`
	// Plan is what the host's plan includes; 0 without one.
	Plan int64 `json:"plan,omitempty"`
	// Volume is what the volume can still take; -1 while it does not run.
	Volume int64 `json:"volume"`
	// Buckets are the bytes in each bucket, by its name.
	Buckets map[string]int64 `json:"buckets,omitempty"`
}

// FilesRoom is how much room the files have.
type FilesRoom struct {
	// Limit is what the files may take together; Auto what the rule gives,
	// Max the most an admin may set.
	Limit, Auto, Max int64
	// Used is what they take, Free what still fits now: up to the limit,
	// and never into the last quarter of the disk.
	Used, Free int64
}

// Room applies the rule: half of the disk, or what the plan includes, or
// the admin's own limit; at most 70 % of the disk, below the 75 % past which
// the cell puts nothing new there. Whatever the limit, a quarter of the
// disk stays free for the system and the databases.
func (f Files) Room(own int64) FilesRoom {
	r := FilesRoom{Max: f.DiskSize / 100 * 70}
	if f.Plan > 0 {
		r.Max = min(r.Max, f.Plan)
	}
	r.Auto = min(f.DiskSize/2, r.Max)
	if f.Plan > 0 {
		r.Auto = r.Max
	}
	r.Limit = r.Auto
	if own > 0 {
		r.Limit = min(own, r.Max)
	}
	for _, b := range f.Buckets {
		r.Used += b
	}
	r.Free = min(r.Limit-r.Used, f.DiskFree-f.DiskSize/4)
	if f.Volume >= 0 {
		r.Free = min(r.Free, f.Volume)
	}
	r.Free = max(r.Free, 0)
	return r
}

// ReadFiles reads FilesConfig: what was measured (nil before the first
// time) and the admin's own limit (0: the rule decides).
func ReadFiles(cm *corev1.ConfigMap) (*Files, int64, error) {
	if cm == nil {
		return nil, 0, nil
	}
	own := int64(0)
	if v := cm.Data[FilesLimitKey]; v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < FilesLimitMin {
			return nil, 0, fmt.Errorf("ConfigMap %s: %s is %q, not a number of bytes from %d", FilesConfig, FilesLimitKey, v, int64(FilesLimitMin))
		}
		own = n
	}
	raw := cm.Data[FilesStatusKey]
	if raw == "" {
		return nil, own, nil
	}
	f := &Files{}
	if err := json.Unmarshal([]byte(raw), f); err != nil {
		return nil, own, fmt.Errorf("ConfigMap %s: %s: %w", FilesConfig, FilesStatusKey, err)
	}
	return f, own, nil
}
