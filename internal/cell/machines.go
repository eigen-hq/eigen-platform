package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// MachinesGone is the ConfigMap in the system namespace with the machines
// an admin declared gone (E-229): Node name -> "<unix seconds> <admin>".
// The API adds a machine, the operator moves the apps off it and takes it
// out again once the machine is back or its Node is deleted.
const MachinesGone = "cell-machines-gone"

func NodeReady(n *corev1.Node) bool {
	return slices.ContainsFunc(n.Status.Conditions, func(c corev1.NodeCondition) bool {
		return c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue
	})
}

// MachinesConfig is the ConfigMap in the system namespace with what an
// admin says about each machine (E-350): Node name -> JSON Machine. The
// API writes it, the operator puts it on the Node as labels.
const MachinesConfig = "cell-machines"

// Labels the operator puts on a Node from its Machine entry. A kubelet may
// not set labels under node-restriction.kubernetes.io/ on its own Node
// (NodeRestriction admission), so a machine cannot claim a site or trust
// for itself. The zone is the site as well: Longhorn puts a second copy in
// another zone where it can (E-244).
const (
	LabelSite    = "node-restriction.kubernetes.io/cell-site"
	LabelTrusted = "node-restriction.kubernetes.io/cell-trusted"
)

// Sandbox is the RuntimeClass of the pods that run code nobody reviewed:
// people's own apps and image builds (deploy/base/sandbox.yaml, E-490).
const Sandbox = "cell-sandbox"

// The priorities of the cell's own pods (deploy/base/priority.yaml, E-601):
// the platform's services go after the apps when a machine runs short of
// memory, builds and copies before them, and those wait for room rather
// than take it.
const (
	PriorityPlatform   = "cell-platform"
	PriorityBackground = "cell-background"
)

// Machine is what an admin says about a machine (E-350).
type Machine struct {
	// Site is a short name the admin picks: a country, city, office or hoster.
	Site string `json:"site,omitempty"`
	// Trusted: sensitive apps may run on it, personal apps never do.
	Trusted bool `json:"trusted,omitempty"`
	// Leaving: an admin removes it (E-352), "<unix seconds> <admin>".
	Leaving string `json:"leaving,omitempty"`
	// Planned: an admin's window of planned work on it (E-421). It stays
	// after its end, so the incident that follows can say it ran out.
	Planned *Window `json:"planned,omitempty"`
}

// Window is planned work an admin set for a machine: until when, by whom.
type Window struct {
	Until time.Time `json:"until"`
	By    string    `json:"by"`
}

// MaxPlanned is the longest window: a forgotten one ends by itself.
const MaxPlanned = 24 * time.Hour

// The annotations on a Node for planned work (E-421). The operator puts the
// end of an admin's window on the Node for its watchdog (deploy/node.sh),
// which reads it there: PlannedUntilAnnotation, unix seconds. The watchdog
// says what it sees itself: PlannedAnnotation, "<checked> <kind> <began>"
// (unix seconds; kind packages or shutdown), renewed every minute.
const (
	PlannedUntilAnnotation = "cell.internal/planned-until"
	PlannedAnnotation      = "cell.internal/planned"
)

// RestartAnnotation lets a machine restart now for an update of its system
// (E-1674), until then (unix seconds). The operator puts it on one Node at a
// time and takes it back once something speaks against it; the watchdog
// restarts the machine when it finds nothing against it either.
const RestartAnnotation = "cell.internal/restart-until"

// MayRestart is until when n may restart (RestartAnnotation), or could before.
func MayRestart(n *corev1.Node) time.Time {
	s, err := strconv.ParseInt(n.Annotations[RestartAnnotation], 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(s, 0)
}

// WaitsForRestart is since when an update of n's system waits for a restart,
// as its watchdog says (SystemAnnotation); zero for none.
func WaitsForRestart(n *corev1.Node) time.Time {
	says := strings.Split(n.Annotations[SystemAnnotation], " ")
	if len(says) < 2 {
		return time.Time{}
	}
	since, err := strconv.ParseInt(says[1], 10, 64)
	if err != nil || since <= 0 {
		return time.Time{}
	}
	return time.Unix(since, 0)
}

// SystemAnnotation is what a machine's watchdog says of the machine's own
// system (E-1053): "<updates> <since> <clock>", whether it installs security
// updates by itself (on, off or unknown), since when one waits for a restart
// (unix seconds, 0 for none), and whether anything sets its clock (E-1063: set,
// alone or unknown).
const SystemAnnotation = "cell.internal/system"

// DisksAnnotation is what a machine's watchdog says is wrong with the
// machine's disks (E-1066), "none" or, space-separated: raid:<array> lost a
// disk that nothing rebuilds, errors:<disk>:<unix seconds> the file system met
// damage, the last time then, readonly:<folder> the system stopped writing to
// it, failing:<disk> the disk says it is about to fail.
const DisksAnnotation = "cell.internal/disks"

// Planned work holds the healing only this long: a mark not renewed (a
// machine that does not come back from its reboot), or a package manager
// at work for longer (an upgrade left at a prompt), counts no more.
const (
	PlannedFresh    = 10 * time.Minute
	PlannedPackages = 2 * time.Hour
)

// Work is planned work on a machine now (E-421).
type Work struct {
	// Kind: window (an admin set it), packages (a package manager holds
	// its lock), shutdown (the machine shuts down or reboots).
	Kind  string    `json:"kind"`
	Since time.Time `json:"since,omitzero"`
	Until time.Time `json:"until,omitzero"`
	By    string    `json:"by,omitempty"`
}

// PlannedWork is the planned work on node n, which an admin described as
// m, at now; nil when there is none. What the machine says of itself holds
// only its own failures, which its kubelet reports anyway; an admin's
// window alone holds the cell's while it is away (health.hold).
func PlannedWork(n *corev1.Node, m Machine, now time.Time) *Work {
	if w := m.Planned; w != nil && w.Until.After(now) {
		return &Work{Kind: "window", Until: w.Until, By: w.By}
	}
	// The machine writes the mark: only its own words in their own shape.
	parts := strings.Fields(n.Annotations[PlannedAnnotation])
	if len(parts) != 3 || parts[1] != "packages" && parts[1] != "shutdown" {
		return nil
	}
	checked, err1 := strconv.ParseInt(parts[0], 10, 64)
	began, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || now.Sub(time.Unix(checked, 0)) > PlannedFresh ||
		parts[1] == "packages" && now.Sub(time.Unix(began, 0)) > PlannedPackages {
		return nil
	}
	// A machine back from its reboot is done with what it said before:
	// its watchdog runs only 10 minutes after a boot.
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue && c.LastTransitionTime.After(time.Unix(checked, 0)) {
			return nil
		}
	}
	return &Work{Kind: parts[1], Since: time.Unix(began, 0).UTC()}
}

// PutMachine writes what an admin says about machine name.
func PutMachine(ctx context.Context, c client.Writer, name string, m Machine) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	patch, err := json.Marshal(map[string]any{"data": map[string]string{name: string(raw)}})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: SystemNamespace, Name: MachinesConfig}}
	return c.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch))
}

// Labels of a machine an admin removes (E-352): the operator sets leaving
// while it moves everything off, leave once nothing is left, which starts
// the cell-leave pod there that stops k3s.
const (
	LabelLeaving = "node-restriction.kubernetes.io/cell-leaving"
	LabelLeave   = "node-restriction.kubernetes.io/cell-leave"
)

// ReadMachines reads what admins said about the machines, by Node name.
func ReadMachines(ctx context.Context, rd client.Reader) (map[string]Machine, error) {
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: MachinesConfig}, &cm); err != nil {
		return map[string]Machine{}, client.IgnoreNotFound(err)
	}
	out := make(map[string]Machine, len(cm.Data))
	for name, raw := range cm.Data {
		var m Machine
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			return nil, fmt.Errorf("%s: machine %s: %w", MachinesConfig, name, err)
		}
		out[name] = m
	}
	return out, nil
}

// Allows tells whether an app of spec (owner: a personal app) may run on
// node n, which an admin described as m: its architecture, its site, a
// trusted machine for a sensitive app, never one for a personal app.
func Allows(spec *cellv1.AppSpec, n *corev1.Node, m Machine) bool {
	arch := cellv1.Architecture(n.Labels[corev1.LabelArchStable])
	p := spec.Placement
	return (len(spec.Architectures) == 0 || slices.Contains(spec.Architectures, arch)) &&
		(p.Site == "" || p.Site == m.Site) &&
		(!p.Sensitive || m.Trusted) && (spec.Owner == "" || !m.Trusted)
}

// Machines counts the ready, schedulable machines an app of spec may run on.
func Machines(ctx context.Context, rd client.Reader, spec *cellv1.AppSpec) (int, error) {
	n, _, err := Places(ctx, rd, spec)
	return n, err
}

// Places counts as Machines does, and all the machines the app may run on,
// those that are down or on their way out too.
func Places(ctx context.Context, rd client.Reader, spec *cellv1.AppSpec) (ready, all int, err error) {
	var nodes corev1.NodeList
	if err := rd.List(ctx, &nodes); err != nil {
		return 0, 0, err
	}
	said, err := ReadMachines(ctx, rd)
	if err != nil {
		return 0, 0, err
	}
	for _, node := range nodes.Items {
		m := said[node.Name]
		if !Allows(spec, &node, m) {
			continue
		}
		all++
		if NodeReady(&node) && !node.Spec.Unschedulable && m.Leaving == "" {
			ready++
		}
	}
	return ready, all, nil
}
