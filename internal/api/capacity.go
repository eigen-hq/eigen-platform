package api

import (
	"context"
	"net/http"

	corev1 "k8s.io/api/core/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// capacity answers whether the cell has room and what to add if not
// (E-357); the rule is health.Judge.
func (s *Server) capacity(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	c, err := s.judge(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

// judge weighs what the machines have against what runs.
func (s *Server) judge(ctx context.Context) (*health.Capacity, error) {
	var nodes corev1.NodeList
	var said map[string]cell.Machine
	var pods []corev1.Pod
	var memPeak, cpuPeak *float64
	var disks map[string]disk
	var longhorn bool
	var growth map[string]float64
	var images map[string]int64
	if err := sideBySide(ctx,
		func(ctx context.Context) error { return s.Kube.List(ctx, &nodes) },
		func(ctx context.Context) (err error) { said, err = cell.ReadMachines(ctx, s.Kube); return },
		func(ctx context.Context) (err error) { pods, err = s.cellPods(ctx); return },
		func(ctx context.Context) error { memPeak, cpuPeak = s.peaks(ctx); return nil },
		func(ctx context.Context) error {
			if disks, longhorn = s.usableDisks(ctx); longhorn {
				growth, images = s.diskGrowth(ctx)
			}
			return nil
		},
	); err != nil {
		return nil, err
	}
	machines := health.Loads(nodes.Items, said, pods)
	var disk *health.DiskRoom
	if longhorn {
		disk = &health.DiskRoom{}
		for _, m := range machines {
			disk.Size += disks[m.Name].Size
			used := disks[m.Name].Size - disks[m.Name].Free
			disk.Used += used
			disk.Images += min(images[m.Name], used)
		}
		for _, m := range machines {
			disk.Growth += int64(max(0, growth[m.Name]))
		}
	}
	c := health.Judge(machines, memPeak, cpuPeak, disk)
	return &c, nil
}

// peaks are the most memory (bytes) and processor (cores) the machines
// used at once over the last 7 days; nil without the metrics store.
func (s *Server) peaks(ctx context.Context) (memory, cpu *float64) {
	v, err := s.current(ctx, func(map[string]string) string { return "" },
		health.MemoryPeak, health.CPUPeak)
	if err != nil {
		s.log().Warn("no peaks from the metrics store", "error", err)
		return nil, nil
	}
	if m, ok := v[0][""]; ok {
		memory = &m
	}
	if c, ok := v[1][""]; ok {
		cpu = &c
	}
	return memory, cpu
}
