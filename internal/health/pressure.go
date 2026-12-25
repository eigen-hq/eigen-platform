package health

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A machine short of memory, and the pods the kubelet stopped for room
// (E-601). The kubelet holds memory back for k3s and stops pods, the
// lowest priority first, from about 8 % free on (deploy/node.sh): these
// warnings say so before and after, which app took the memory and what
// was done, and hand it to the ops agent.
const (
	// pressureRaise and pressureHold are the share of a machine's memory
	// in use all through the last 10 minutes.
	pressureRaise = 0.85
	pressureHold  = 0.80
	// evictedRaise: a pod stopped for room this recent raises the
	// warning, evictedHold keeps it.
	evictedRaise = 10 * time.Minute
	evictedHold  = time.Hour
)

// machineLow is the least each machine had in use over 10 minutes: a
// level, not a spike.
const machineLow = `min_over_time(node_memory_working_set_bytes[10m])`

// usersNow is what each app and part of the cell uses on each machine.
const usersNow = `sum by (node, namespace) (container_memory_working_set_bytes{container!=""})`

// checkPressure warns of a machine whose kubelet reports memory pressure
// (it stops pods now) or that used most of its memory for 10 minutes, and
// names what uses the most there. Without the metrics store only the
// kubelet's report counts.
func checkPressure(ctx context.Context, nodes []corev1.Node, query Query) []Result {
	used := map[string]float64{}
	users := map[string][]cell.Series{}
	if query != nil {
		if low, err := query(ctx, machineLow); err == nil {
			for _, s := range low {
				if _, v, ok := cell.Sample(s.Value); ok {
					used[s.Metric["node"]] = v
				}
			}
		}
		if all, err := query(ctx, usersNow); err == nil {
			for _, s := range all {
				users[s.Metric["node"]] = append(users[s.Metric["node"]], s)
			}
		}
	}
	var out []Result
	for _, n := range nodes {
		pressed := slices.ContainsFunc(n.Status.Conditions, func(c corev1.NodeCondition) bool {
			return c.Type == corev1.NodeMemoryPressure && c.Status == corev1.ConditionTrue
		})
		size := n.Status.Capacity.Memory().Value()
		share := 0.0
		if size > 0 {
			share = used[n.Name] / float64(size)
		}
		if !pressed && share < pressureHold {
			continue
		}
		var parts []string
		if share > 0 {
			parts = append(parts, fmt.Sprintf("%s of %s in use for 10 minutes (%.0f %%)", Bytes(int64(used[n.Name])), Bytes(size), 100*share))
		}
		if pressed {
			parts = append(parts, "it runs short now: the cell stops apps that use more than they asked for, the platform last")
		}
		if top := topUsers(users[n.Name]); top != "" {
			parts = append(parts, top)
		}
		out = append(out, Result{ID: "pressure/" + n.Name, Layer: Machine, Component: n.Name, Severity: Warn,
			Detail: strings.Join(parts, "; "), Hold: !pressed && share < pressureRaise, Notify: true})
	}
	return out
}

// topUsers says which three apps or parts of the cell use the most, in one
// sentence per number of them, so each is said in the person's language.
func topUsers(series []cell.Series) string {
	type user struct {
		who string
		n   float64
	}
	var all []user
	for _, s := range series {
		if _, v, ok := cell.Sample(s.Value); ok && v > 0 {
			all = append(all, user{whoIs(s.Metric["namespace"]), v})
		}
	}
	slices.SortFunc(all, func(a, b user) int { return cmp.Or(cmp.Compare(b.n, a.n), strings.Compare(a.who, b.who)) })
	of := func(i int) (who, bytes string) { return all[i].who, Bytes(int64(all[i].n)) }
	switch len(all) {
	case 0:
		return ""
	case 1:
		who, bytes := of(0)
		return fmt.Sprintf("the most: %s %s", who, bytes)
	case 2:
		who, bytes := of(0)
		who2, bytes2 := of(1)
		return fmt.Sprintf("the most: %s %s, %s %s", who, bytes, who2, bytes2)
	}
	who, bytes := of(0)
	who2, bytes2 := of(1)
	who3, bytes3 := of(2)
	return fmt.Sprintf("the most: %s %s, %s %s, %s %s", who, bytes, who2, bytes2, who3, bytes3)
}

// whoIs names what runs in namespace ns as people know it: an app by its
// name, the platform's own parts by what they are.
func whoIs(ns string) string {
	if app, ok := strings.CutPrefix(ns, "app-"); ok {
		return app
	}
	switch ns {
	case cell.SystemNamespace:
		return "the platform"
	case "cell-build":
		return "app builds"
	case "longhorn-system":
		return "storage"
	}
	return ns
}

// evictedFor reads the kubelet's own message of a pod it stopped for room:
// which resource ran short and, when it names one, the container that
// used the most past its request. Only the kubelet writes a pod's status.
var evictedFor = regexp.MustCompile(`^The node was low on resource: (memory|ephemeral-storage|inodes)\.(?: Threshold quantity: \S+, available: \S+\.)?(?: Container ([a-z0-9][-a-z0-9]{0,62}) was using ([0-9.]+[a-zA-Z]{0,2}), request is ([0-9.]+[a-zA-Z]{0,2}),)?`)

// checkEvicted warns of pods the kubelet stopped because their machine ran
// short of memory or disk, one warning per namespace.
func checkEvicted(pods []corev1.Pod, now time.Time) []Result {
	stopped := newPerNamespace("evicted")
	for _, p := range pods {
		if p.Status.Phase != corev1.PodFailed || p.Status.Reason != "Evicted" {
			continue
		}
		at := evictedAt(&p)
		ago := now.Sub(at)
		if at.IsZero() || ago > evictedHold {
			continue
		}
		short, what := "memory or disk", ""
		if m := evictedFor.FindStringSubmatch(p.Status.Message); m != nil {
			short = map[string]string{"memory": "memory", "ephemeral-storage": "disk", "inodes": "room for more files on its disk"}[m[1]]
			used, err1 := resource.ParseQuantity(m[3])
			asked, err2 := resource.ParseQuantity(m[4])
			if m[2] != "" && err1 == nil && err2 == nil {
				what = fmt.Sprintf("; %s used %s and asked for %s", m[2], Bytes(used.Value()), Bytes(asked.Value()))
			}
		}
		stopped.add(p.Namespace, fmt.Sprintf("%s stopped on %s at %s: the machine ran short of %s%s",
			p.Name, p.Spec.NodeName, at.UTC().Format(cell.Stamp), short, what), ago <= evictedRaise)
	}
	return stopped.results()
}

// EvictedSpent tells whether the kubelet stopped p for room so long ago that
// its warning cleared (E-611): nothing reads it any more, and its container
// would show as failed for as long as Kubernetes keeps it (12500 ended pods).
func EvictedSpent(p *corev1.Pod, now time.Time) bool {
	if p.Status.Phase != corev1.PodFailed || p.Status.Reason != "Evicted" {
		return false
	}
	at := evictedAt(p)
	return !at.IsZero() && now.Sub(at) > evictedHold
}

// evictedAt is when the kubelet stopped p: its DisruptionTarget condition,
// else when its last container ended.
func evictedAt(p *corev1.Pod) time.Time {
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.DisruptionTarget {
			return c.LastTransitionTime.Time
		}
	}
	var at time.Time
	for _, cs := range p.Status.ContainerStatuses {
		if t := cs.State.Terminated; t != nil && t.FinishedAt.After(at) {
			at = t.FinishedAt.Time
		}
	}
	return at
}
