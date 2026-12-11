package api

import (
	"context"
	"net/http"
	"net/url"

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
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return nil, err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	pods, err := s.cellPods(ctx)
	if err != nil {
		return nil, err
	}
	machines := health.Loads(nodes.Items, said, pods)
	memPeak, cpuPeak := s.peaks(ctx)
	var disk *health.DiskRoom
	if disks, ok := s.disks(ctx); ok {
		disk = &health.DiskRoom{}
		for _, m := range machines {
			disk.Size += disks[m.Name].Size
			disk.Used += disks[m.Name].Size - disks[m.Name].Free
		}
		growth, err := cell.DiskGrowth(ctx, func(ctx context.Context, q string) ([]cell.Series, error) {
			return s.query(ctx, "/api/v1/query", url.Values{"query": {q}})
		})
		if err != nil {
			s.log().Warn("no disk growth from the metrics store", "error", err)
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
