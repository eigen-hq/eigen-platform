package cell

import (
	"context"
	"slices"
	"strings"
)

// Volume is how full the volume behind a claim is (E-942), as the kubelet of
// the machine that has it mounted measured it last.
type Volume struct {
	Namespace, Claim string
	// Size and Free are bytes of its filesystem, a little less than the claim
	// asks for.
	Size, Free int64
	// Full is the share in use, from 0 to 1: of its bytes, or of its files
	// where those run out first.
	Full float64
}

const volumeStats = `last_over_time({__name__=~"kubelet_volume_stats_(capacity_bytes|available_bytes|inodes|inodes_free)"}[15m]) keep_metric_names`

// Volumes are the volumes something has mounted now, measured within the last
// 15 minutes. One nothing uses is not measured and does not fill either.
func Volumes(ctx context.Context, query func(ctx context.Context, promql string) ([]Series, error)) ([]Volume, error) {
	list, err := query(ctx, volumeStats)
	if err != nil {
		return nil, err
	}
	// A volume that moved to another machine has figures from both.
	type at struct{ node, ns, claim string }
	got := map[at]map[string]float64{}
	for _, s := range list {
		k := at{s.Metric["node"], s.Metric["namespace"], s.Metric["persistentvolumeclaim"]}
		if _, v, ok := Sample(s.Value); ok && k.claim != "" {
			if got[k] == nil {
				got[k] = map[string]float64{}
			}
			got[k][strings.TrimPrefix(s.Metric["__name__"], "kubelet_volume_stats_")] = v
		}
	}
	fullest := map[[2]string]Volume{}
	for k, f := range got {
		free, known := f["available_bytes"]
		if !known || f["capacity_bytes"] <= 0 {
			continue
		}
		v := Volume{Namespace: k.ns, Claim: k.claim, Size: int64(f["capacity_bytes"]), Free: int64(free), Full: 1 - free/f["capacity_bytes"]}
		if left, known := f["inodes_free"]; known && f["inodes"] > 0 {
			v.Full = max(v.Full, 1-left/f["inodes"])
		}
		if was, ok := fullest[[2]string{k.ns, k.claim}]; !ok || v.Full > was.Full {
			fullest[[2]string{k.ns, k.claim}] = v
		}
	}
	out := make([]Volume, 0, len(fullest))
	for _, v := range fullest {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Volume) int {
		return strings.Compare(a.Namespace+"/"+a.Claim, b.Namespace+"/"+b.Claim)
	})
	return out, nil
}
