package world

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The cell's storage is Longhorn, as in nearly every cell, and only played:
// the machine's disk with a volume for every claim, the backups of the
// databases, and what the machine measures of itself. A copy of an app's files
// is real: restic makes it, through the cell's gateway, at a provider.

const (
	gib = int64(1) << 30
	// usualMemory and usualDisk are the machine's, unless a test makes it a
	// smaller one (Machine).
	usualMemory, usualDisk = 32 * gib, 480 * gib
	// system is what the machine's system, the platform and the images take of
	// the disk. It grows by aDay, as on a machine people work on.
	system, aDay = 30 * gib, gib
	longhorn     = "longhorn-system"
	// changes is the machine's own figure among the cell's: how many times a
	// test changed it (known).
	changes = "world_changes"
)

// theirs is a kind of Longhorn's.
func theirs(kind string) schema.GroupVersionKind {
	return schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: kind}
}

// storage makes the cell one with Longhorn, once it is installed: the
// installer would fetch it and wait for its programs.
func (w *World) storage(ctx context.Context) error {
	// Its programs do nothing; the cell looks whether they are up.
	kinds := `apiVersion: apps/v1
kind: Deployment
metadata: {name: longhorn-manager, namespace: ` + longhorn + `}
spec:
  selector: {matchLabels: {app: longhorn-manager}}
  template:
    metadata: {labels: {app: longhorn-manager}}
    spec: {containers: [{name: longhorn-manager, image: longhornio/longhorn-manager}]}
`
	for _, k := range [][3]string{
		{"longhorn.io/v1beta2", "Node", "Namespaced"}, {"longhorn.io/v1beta2", "Volume", "Namespaced"}, {"longhorn.io/v1beta2", "Replica", "Namespaced"}, {"longhorn.io/v1beta2", "RecurringJob", "Namespaced"},
		{"snapshot.storage.k8s.io/v1", "VolumeSnapshotClass", "Cluster"},
	} {
		group, version, _ := strings.Cut(k[0], "/")
		one := strings.ToLower(k[1])
		many := strings.TrimSuffix(one, "s") + map[bool]string{true: "ses", false: "s"}[strings.HasSuffix(one, "s")]
		kinds += fmt.Sprintf(`---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: %[1]s.%[2]s
  annotations: {api-approved.kubernetes.io: "unapproved, only played"}
spec:
  group: %[2]s
  names: {kind: %[3]s, plural: %[1]s, singular: %[4]s, listKind: %[3]sList}
  scope: %[5]s
  versions: [{name: %[6]s, served: true, storage: true, schema: {openAPIV3Schema: {type: object, x-kubernetes-preserve-unknown-fields: true}}}]
`, many, group, k[1], one, k[2], version)
	}
	classes, err := os.ReadFile(filepath.Join(w.root, "deploy", "base", "storage-longhorn-classes.yaml"))
	if err != nil {
		return err
	}
	kubectl := func(in string, args ...string) error {
		cmd := exec.CommandContext(ctx, filepath.Join(w.root, "bin", "kubectl"), args...)
		cmd.Env, cmd.Stdin = append(os.Environ(), "KUBECONFIG="+filepath.Join(w.dir, "kubeconfig")), strings.NewReader(in)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("the storage: kubectl %s: %w: %s", strings.Join(args[:2], " "), err, out)
		}
		return nil
	}
	for _, do := range []func() error{
		func() error { return kubectl("", "create", "namespace", longhorn) },
		func() error { return kubectl(kinds, "apply", "-f", "-") },
		func() error {
			return kubectl("", "wait", "--for=condition=Established", "--timeout=20s", "crd", "--all")
		},
		func() error { return kubectl(string(classes), "apply", "-f", "-") },
		func() error {
			return kubectl("", "patch", "storageclass", "local-path", "-p", `{"allowVolumeExpansion":true}`)
		},
		func() error {
			return kubectl("", "wait", "--for=condition=Available", "--timeout=20s", "deployment/longhorn-manager", "-n", longhorn)
		},
	} {
		if err := do(); err != nil {
			return err
		}
	}
	w.mu.Lock()
	w.stores = true
	w.mu.Unlock()
	// The cell learns of it once the disks are there.
	node := &unstructured.Unstructured{}
	node.SetGroupVersionKind(theirs("Node"))
	for end := time.Now().Add(20 * time.Second); w.seen.Get(ctx, client.ObjectKey{Namespace: longhorn, Name: machineName}, node) != nil; sleep(ctx, 100*time.Millisecond) {
		if time.Now().After(end) || ctx.Err() != nil {
			return errors.New("the storage: the machine's disk does not show up")
		}
	}
	return kubectl("", "patch", "configmap", "cell-config", "-n", cell.SystemNamespace, "-p", `{"data":{"storage":"longhorn"}}`)
}

// Machine makes the machine a smaller or larger one, 0 the usual: how much
// memory and disk it has.
func (w *World) Machine(ctx context.Context, memory, disk int64) error {
	w.mu.Lock()
	w.memory, w.disk = cmp.Or(memory, usualMemory), cmp.Or(disk, usualDisk)
	w.changed++
	w.mu.Unlock()
	return w.known(ctx)
}

// known returns once the cell's metrics answer with what a test made of the
// machine: whatever looks at them from now on sees it.
func (w *World) known(ctx context.Context) error {
	w.mu.Lock()
	change := w.changed
	w.mu.Unlock()
	knows := func() bool {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cell.MetricsURL+"/api/v1/query?query="+url.QueryEscape("last_over_time("+changes+"[5m])"), nil)
		if err != nil {
			return false
		}
		resp, err := w.probes.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		var says struct {
			Data struct {
				Result []struct {
					Value [2]any `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if json.NewDecoder(resp.Body).Decode(&says) != nil || len(says.Data.Result) == 0 {
			return false
		}
		n, err := strconv.Atoi(fmt.Sprint(says.Data.Result[0].Value[1]))
		return err == nil && n >= change
	}
	for end := time.Now().Add(20 * time.Second); !knows(); sleep(ctx, 200*time.Millisecond) {
		if ctx.Err() != nil || time.Now().After(end) {
			return errors.New("the cell's metrics do not take what the machine says")
		}
	}
	return nil
}

// size is how much memory and disk the machine has.
func (w *World) size() (memory, disk int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.memory, w.disk
}

// hasStorage is whether the cell keeps its volumes in Longhorn by now.
func (w *World) hasStorage() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stores
}

// Fill writes the volumes of a namespace full, to so many percent of what
// they have room for now. What is written stays when a volume gets more room,
// until Fill with 0 takes it out again.
func (w *World) Fill(ctx context.Context, namespace string, percent int64) error {
	var claims corev1.PersistentVolumeClaimList
	if err := w.seen.List(ctx, &claims, client.InNamespace(namespace)); err != nil {
		return err
	}
	if len(claims.Items) == 0 {
		return fmt.Errorf("%s keeps nothing", namespace)
	}
	w.mu.Lock()
	for _, c := range claims.Items {
		delete(w.written, c.Namespace+"/"+c.Name)
		if percent > 0 {
			w.written[c.Namespace+"/"+c.Name] = c.Status.Capacity.Storage().Value() / 100 * percent
		}
	}
	w.changed++
	w.mu.Unlock()
	return w.known(ctx)
}

// holds is how much is written into a claim's volume: a twentieth, unless a
// test filled it.
func (w *World) holds(c *corev1.PersistentVolumeClaim) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return cmp.Or(w.written[c.Namespace+"/"+c.Name], c.Spec.Resources.Requests.Storage().Value()/20)
}

// files is what an app that is only played keeps: the company's papers. What
// a person would do with them in the app, a test does in the volume itself,
// at WORLD_FILES/<namespace>/<claim>.
var files = map[string]string{
	"Angebote/2026/Haus Huber.txt":      "Angebot Haus Huber: 312.400 Euro\n",
	"Angebote/2026/Halle Krämer.txt":    "Angebot Halle Krämer: 1.180.000 Euro\n",
	"Baustellen/Lindenweg/Mängel.txt":   "Fenster im ersten Stock klemmt\n",
	"Baustellen/Lindenweg/Zeitplan.txt": "Rohbau bis 14. März\n",
	"Notizen.txt":                       "Kran ab Montag\n",
}

// keep writes the company's papers into the volumes of an app that starts for
// the first time.
func (m *machine) keep(p *corev1.Pod) error {
	if !strings.HasPrefix(p.Namespace, "app-") {
		return nil
	}
	for _, v := range p.Spec.Volumes {
		if v.PersistentVolumeClaim == nil {
			continue
		}
		at := m.volume(p, "", v.Name)
		if err := os.MkdirAll(at, 0o755); err != nil {
			return err
		}
		if in, err := os.ReadDir(at); err != nil {
			return err
		} else if len(in) > 0 {
			continue
		}
		for name, text := range files {
			if err := write(filepath.Join(at, name), []byte(text)); err != nil {
				return err
			}
		}
	}
	return nil
}

// disks is Longhorn: a volume with its one copy for every claim, and how full
// the machine's disk is with them.
func (a *around) disks(ctx context.Context) error {
	if !a.w.hasStorage() {
		return nil
	}
	var claims corev1.PersistentVolumeClaimList
	if err := a.seen.List(ctx, &claims); err != nil {
		return err
	}
	_, size := a.w.size()
	used, promised, there := system, int64(0), map[string]bool{}
	for i := range claims.Items {
		c := &claims.Items[i]
		if c.Status.Phase != corev1.ClaimBound {
			continue
		}
		name, asks, holds := c.Spec.VolumeName, c.Spec.Resources.Requests.Storage().Value(), a.w.holds(c)
		used, promised, there[name] = used+holds, promised+asks, true
		if err := a.put(ctx, "Volume", name, map[string]any{
			"spec":   map[string]any{"numberOfReplicas": int64(1), "size": fmt.Sprint(asks)},
			"status": map[string]any{"state": "attached", "robustness": "healthy", "currentNodeID": machineName, "actualSize": holds, "kubernetesStatus": map[string]any{"namespace": c.Namespace, "pvcName": c.Name, "pvName": name}},
		}); err != nil {
			return err
		}
		if err := a.put(ctx, "Replica", name, map[string]any{"spec": map[string]any{"volumeName": name, "nodeID": machineName, "healthyAt": c.CreationTimestamp.UTC().Format(time.RFC3339), "failedAt": ""}}); err != nil {
			return err
		}
	}
	for _, kind := range []string{"Volume", "Replica"} {
		have, err := a.list(ctx, theirs(kind))
		if err != nil {
			return err
		}
		for i := range have {
			if !there[have[i].GetName()] {
				if err := a.kube.Delete(ctx, &have[i]); client.IgnoreNotFound(err) != nil {
					return err
				}
			}
		}
	}
	return a.put(ctx, "Node", machineName, map[string]any{
		"spec":   map[string]any{"allowScheduling": true, "disks": map[string]any{"default": map[string]any{"path": "/var/lib/longhorn", "allowScheduling": true, "storageReserved": int64(0)}}},
		"status": map[string]any{"diskStatus": map[string]any{"default": map[string]any{"storageMaximum": size, "storageAvailable": max(0, size-used), "storageScheduled": promised}}},
	})
}

// put keeps one of Longhorn's objects as it should be; what else the platform
// wrote into it stays.
func (a *around) put(ctx context.Context, kind, name string, want map[string]any) error {
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(theirs(kind))
	err := a.seen.Get(ctx, client.ObjectKey{Namespace: longhorn, Name: name}, o)
	if apierrors.IsNotFound(err) {
		o.Object = maps.Clone(want)
		o.SetGroupVersionKind(theirs(kind))
		o.SetNamespace(longhorn)
		o.SetName(name)
		return client.IgnoreAlreadyExists(a.kube.Create(ctx, o))
	} else if err != nil {
		return err
	}
	was := o.DeepCopy()
	merge(o.Object, want)
	if equality.Semantic.DeepEqual(was.Object, o.Object) {
		return nil
	}
	return a.kube.Patch(ctx, o, client.MergeFrom(was))
}

// merge writes what is in from into into.
func merge(into, from map[string]any) {
	for k, v := range from {
		have, isMap := into[k].(map[string]any)
		if next, ok := v.(map[string]any); ok && isMap {
			merge(have, next)
		} else {
			into[k] = v
		}
	}
}

// copies is what CloudNativePG and its plugin do for the backups of a
// database: its changes reach the archive, and a copy that is asked for is
// there at once. Nothing is kept of either, but for the copies of an app that
// runs for real (Real): they lie in the world's archive, and a database starts
// from one (databases).
func (a *around) copies(ctx context.Context) error {
	dbs, err := a.list(ctx, clusters)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	whose, archives := map[string]string{}, map[string]string{}
	for i := range dbs {
		c := &dbs[i]
		whose[c.GetNamespace()+"/"+c.GetName()] = string(c.GetUID())
		plugins, _, _ := unstructured.NestedSlice(c.Object, "spec", "plugins")
		if len(plugins) == 0 {
			continue
		}
		plugin, _ := plugins[0].(map[string]any)
		into, _, _ := unstructured.NestedString(plugin, "parameters", "barmanObjectName")
		as, _, _ := unstructured.NestedString(plugin, "parameters", "serverName")
		archives[c.GetNamespace()+"/"+c.GetName()] = as
		store := &unstructured.Unstructured{}
		store.SetGroupVersionKind(schema.GroupVersionKind{Group: "barmancloud.cnpg.io", Version: "v1", Kind: "ObjectStore"})
		if err := a.seen.Get(ctx, client.ObjectKey{Namespace: c.GetNamespace(), Name: into}, store); apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		if first, _, _ := unstructured.NestedString(store.Object, "status", "serverRecoveryWindow", as, "firstRecoverabilityPoint"); first == "" {
			was := store.DeepCopy()
			merge(store.Object, map[string]any{"status": map[string]any{"serverRecoveryWindow": map[string]any{as: map[string]any{"firstRecoverabilityPoint": now, "lastSuccessfulBackupTime": now}}}})
			if err := a.kube.Status().Patch(ctx, store, client.MergeFrom(was)); err != nil {
				return err
			}
		}
		said, _, _ := unstructured.NestedSlice(c.Object, "status", "conditions")
		if !slices.ContainsFunc(said, func(s any) bool { m, _ := s.(map[string]any); return m["type"] == "ContinuousArchiving" }) {
			was := c.DeepCopy()
			for _, t := range []string{"ContinuousArchiving", "LastBackupSucceeded"} {
				said = append(said, map[string]any{"type": t, "status": "True", "reason": t, "message": "", "lastTransitionTime": now})
			}
			merge(c.Object, map[string]any{"status": map[string]any{"conditions": said}})
			if err := a.kube.Status().Patch(ctx, c, client.MergeFrom(was)); err != nil {
				return err
			}
		}
	}
	asked, err := a.list(ctx, schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Backup"})
	if err != nil {
		return err
	}
	for i := range asked {
		b := &asked[i]
		if phase, _, _ := unstructured.NestedString(b.Object, "status", "phase"); phase != "" {
			continue
		}
		of, _, _ := unstructured.NestedString(b.Object, "spec", "cluster", "name")
		was, ns, id := b.DeepCopy(), b.GetNamespace(), time.Now().UTC().Format("20060102T150405")
		b.Object["status"] = map[string]any{"phase": "completed", "backupId": id, "startedAt": now, "stoppedAt": now,
			"pluginMetadata": map[string]any{"clusterUID": whose[ns+"/"+of]}}
		if a.w.isReal(ns) {
			db := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: of + "-1"}, Spec: corev1.PodSpec{Containers: []corev1.Container{{}}}}
			if err := a.w.copyDatabase(ctx, containerOf(db, ""), filepath.Join(a.w.archive(), archives[ns+"/"+of], id+".tar")); err != nil {
				b.Object["status"] = map[string]any{"phase": "failed", "error": err.Error()}
			}
		}
		if err := a.kube.Status().Patch(ctx, b, client.MergeFrom(was)); err != nil {
			return err
		}
	}
	return nil
}

// archiveVolume is the volume a database has the copies in, all databases'
// alike. No pod may ask for a folder of the machine (Pod Security), so the
// world knows it by its name.
const archiveVolume = "world-archive"

// archive is where the copies of databases lie.
func (w *World) archive() string { return filepath.Join(w.dir, "archive") }

// copyDatabase copies a running database as its base backup does.
func (w *World) copyDatabase(ctx context.Context, container, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var said strings.Builder
	cmd := exec.CommandContext(ctx, "docker", "exec", container, "bash", "-c", "exec /usr/lib/postgresql/*/bin/pg_basebackup -h /tmp -U postgres -c fast -X fetch -Ft -D -")
	cmd.Stdout, cmd.Stderr = f, &said
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("copy the database: %w: %s", err, said.String())
	}
	return nil
}

// grown gives a volume the size its claim asks for by now.
func (a *around) grown(ctx context.Context) error {
	var claims corev1.PersistentVolumeClaimList
	if err := a.seen.List(ctx, &claims); err != nil {
		return err
	}
	for i := range claims.Items {
		c := &claims.Items[i]
		asks := c.Spec.Resources.Requests[corev1.ResourceStorage]
		if c.Status.Phase != corev1.ClaimBound || c.Status.Capacity.Storage().Cmp(asks) >= 0 {
			continue
		}
		v := &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: c.Spec.VolumeName}}
		if err := a.kube.Patch(ctx, v, client.RawPatch("application/merge-patch+json", fmt.Appendf(nil, `{"spec":{"capacity":{"storage":%q}}}`, asks.String()))); err != nil {
			return err
		}
		was := c.DeepCopy()
		c.Status.Capacity, c.Status.Conditions = corev1.ResourceList{corev1.ResourceStorage: asks}, nil
		if err := a.kube.Status().Patch(ctx, c, client.MergeFrom(was)); err != nil {
			return err
		}
	}
	return nil
}

// measure tells the cell's metrics what its collector reads on a machine: how
// full the disk and the volumes are, and what the pods use. The two days
// before the world began are told once, so that the cell knows how it grows.
func (a *around) measure(ctx context.Context) error {
	a.w.mu.Lock()
	change := a.w.changed
	a.w.mu.Unlock()
	if time.Now().Before(a.measures) && change == a.knows {
		return nil
	}
	// The store answers with what it knew half a minute ago, in case something
	// comes in late. Told as of then, it counts at once.
	now := time.Now().Add(-30 * time.Second)
	memory, disk := a.w.size()
	var claims corev1.PersistentVolumeClaimList
	var pods corev1.PodList
	if err := errors.Join(a.seen.List(ctx, &claims), a.seen.List(ctx, &pods)); err != nil {
		return err
	}
	var lines strings.Builder
	say := func(at time.Time, name, labels string, value int64) {
		_, _ = fmt.Fprintf(&lines, "%s{node=%q%s} %d %d\n", name, machineName, labels, value, at.UnixMilli())
	}
	used := system
	for i := range claims.Items {
		c := &claims.Items[i]
		holds, room := a.w.holds(c), c.Status.Capacity.Storage().Value()
		used += holds
		where := fmt.Sprintf(",namespace=%q,persistentvolumeclaim=%q", c.Namespace, c.Name)
		say(now, "kubelet_volume_stats_capacity_bytes", where, room)
		say(now, "kubelet_volume_stats_available_bytes", where, max(0, room-holds))
	}
	say(now, changes, "", int64(change))
	busy := memory / 5
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Status.Phase != corev1.PodRunning || p.Spec.NodeName != machineName {
			continue
		}
		for _, c := range p.Spec.Containers {
			takes := max(c.Resources.Requests.Memory().Value(), 32<<20) * 6 / 10
			busy += takes
			say(now, "container_memory_working_set_bytes", fmt.Sprintf(",namespace=%q,pod=%q,container=%q", p.Namespace, p.Name, c.Name), takes)
			say(now, "container_cpu_usage_seconds_total", fmt.Sprintf(",namespace=%q,pod=%q,container=%q", p.Namespace, p.Name, c.Name), max(0, int64(now.Sub(p.CreationTimestamp.Time).Seconds()/50)))
		}
	}
	from := now
	if !a.told {
		from = now.Add(-48 * time.Hour)
	}
	for at := from; !at.After(now); at = at.Add(5 * time.Minute) {
		const root = `,id="/",device="/dev/vda1"`
		say(at, "container_fs_limit_bytes", root, disk)
		say(at, "container_fs_usage_bytes", root, used-int64(now.Sub(at).Hours()/24*float64(aDay)))
		say(at, "node_memory_working_set_bytes", "", min(busy, memory*9/10))
		say(at, "node_cpu_usage_seconds_total", "", at.Unix()) // one of its processors
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cell.MetricsURL+"/api/v1/import/prometheus", strings.NewReader(lines.String()))
	if err != nil {
		return err
	}
	resp, err := a.w.probes.Do(req)
	if err != nil {
		return nil //nolint:nilerr // the store is not up yet
	}
	_ = resp.Body.Close()
	if resp.StatusCode < 300 {
		a.told, a.knows, a.measures = true, change, time.Now().Add(15*time.Second)
	}
	return nil
}

// provider starts what a provider of storage runs: a bucket behind S3, with
// one key. The internet leads there as s3.provider.example and as Hetzner's
// storage, which the setup recommends (inside).
func (w *World) provider(ctx context.Context) error {
	_, err := docker(ctx, "run", "-d", "--name", label+"-provider", "--label", label, "--network", label, "--ip", providerIP, "--entrypoint", "sh",
		"rclone/rclone:"+w.version("RCLONE_VERSION"), "-c", "mkdir -p /data/mueller-bau && exec rclone serve s3 /data --addr :9000 --auth-key mueller-bau,the-right-key")
	return err
}
