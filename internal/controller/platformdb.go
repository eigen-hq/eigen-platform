package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// The platform database (E-98, E-537): the operator makes cell-db and keeps
// it. A cell with a backup target archives it like an app's database
// (E-23, E-25), to apps/cell-db at the gateway (no app takes a cell-
// name, and the finder of a lost cell's apps skips them), with a base
// backup at once and then daily. A cell made where a lost cell's archive
// lies starts its platform database from the newest one, to the end of its
// WAL. A cell of two or more machines runs a standby on another machine,
// which CloudNativePG promotes when the primary or its machine goes.

const (
	platformDB = "cell-db"
	// platformDBStore is its ObjectStore and the Secret with its keys.
	platformDBStore = "cell-db-backup"
	// platformDBDaily is its ScheduledBackup.
	platformDBDaily = "cell-db-daily"
	// platformDBRestored names the archive the database started from.
	platformDBRestored = "cell.internal/restored-from"
	platformDBTick     = 30 * time.Second
)

// platformDBKey is the database's key at the gateway: its archive is the
// crypt remote of "app" cell-db; ".read" only reads it.
var platformDBKey = platformDB + ".db"

var gvkScheduledBackup = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "ScheduledBackup"}

// PlatformDB makes and keeps the platform database.
type PlatformDB struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
	// Archives lists the archives of the target; nil reads them through
	// the gateway. Tests set it.
	Archives func(ctx context.Context, t *backupTarget) ([]string, error)
}

func (p *PlatformDB) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Start keeps the database every platformDBTick.
func (p *PlatformDB) Start(ctx context.Context) error {
	for {
		if err := p.step(ctx); err != nil {
			ctrl.Log.Error(err, "keeping the platform database")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(platformDBTick):
		}
	}
}

// NeedLeaderElection: one operator keeps it.
func (p *PlatformDB) NeedLeaderElection() bool { return true }

func (p *PlatformDB) step(ctx context.Context) error {
	rd := apiReader(p.Reader, p)
	t, err := loadTarget(ctx, rd)
	if err != nil {
		return err
	}
	machines, err := cellMachines(ctx, rd)
	if err != nil {
		return err
	}
	if err := keepAPI(ctx, p, machines); err != nil {
		ctrl.Log.Error(err, "keeping the API's pods")
	}
	if t != nil {
		if err := p.ensureStore(ctx, t); err != nil {
			return err
		}
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err = rd.Get(ctx, system(platformDB), cluster)
	if apierrors.IsNotFound(err) {
		return p.create(ctx, t, machines)
	}
	if err != nil {
		return err
	}
	if err := p.keep(ctx, cluster, t, machines); err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	return p.ensureDaily(ctx, rd, cluster)
}

// create makes the database: from the newest archive in the backup target
// that holds a base backup, else empty. A target that cannot be read holds
// it off: an empty database made then would hide a lost cell's data.
func (p *PlatformDB) create(ctx context.Context, t *backupTarget, machines int) error {
	from, archive := "", ""
	if t != nil {
		list := p.Archives
		if list == nil {
			list = gatewayArchives
		}
		names, err := list(ctx, t)
		if err != nil {
			return fmt.Errorf("the platform database waits for the backup target, which could not be read: %w", err)
		}
		if len(names) > 0 {
			from = names[0]
		}
		archive = newServerName(p.now())
	}
	if from != "" {
		ctrl.Log.Info("starting the platform database from a backup", "archive", from)
	}
	err := p.Create(ctx, platformCluster(machines, archive, from))
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// keep patches in what the cluster lacks: archiving once the cell has a
// target, the instances its machines allow, placement, memory and image.
// The rest stays as created.
func (p *PlatformDB) keep(ctx context.Context, cluster *unstructured.Unstructured, t *backupTarget, machines int) error {
	want := platformCluster(machines, "", "").Object["spec"].(map[string]any)
	spec := map[string]any{}
	if t != nil && serverName(cluster) == "" {
		spec["plugins"] = []any{storePlugin(platformDBStore, newServerName(p.now()))}
	}
	cur := cluster.Object["spec"].(map[string]any)
	for _, k := range []string{"instances", "resources", "imageName", "smartShutdownTimeout", "priorityClassName"} {
		if !hasAll(cur[k], want[k]) {
			spec[k] = want[k]
		}
	}
	// Placement as a whole: the node selector of before goes.
	if aff, _ := cur["affinity"].(map[string]any); !hasAll(aff, want["affinity"]) || aff["nodeSelector"] != nil {
		a := want["affinity"].(map[string]any)
		a["nodeSelector"] = nil
		spec["affinity"] = a
	}
	pg, _ := cur["postgresql"].(map[string]any)
	wantPG := want["postgresql"].(map[string]any)
	syncOK := pg["synchronous"] == nil
	if wantPG["synchronous"] != nil {
		syncOK = hasAll(pg["synchronous"], wantPG["synchronous"])
	}
	if !hasAll(pg["parameters"], wantPG["parameters"]) || !syncOK {
		// nil drops synchronous replication with the standby.
		spec["postgresql"] = map[string]any{"parameters": wantPG["parameters"], "synchronous": wantPG["synchronous"]}
	}
	if len(spec) == 0 {
		return nil
	}
	raw, err := json.Marshal(map[string]any{"spec": spec})
	if err != nil {
		return err
	}
	return p.Patch(ctx, cluster, client.RawPatch(types.MergePatchType, raw))
}

// hasAll reports whether cur has every value of want; cur may hold more,
// as CloudNativePG fills in defaults.
func hasAll(cur, want any) bool {
	switch w := want.(type) {
	case map[string]any:
		c, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range w {
			if !hasAll(c[k], v) {
				return false
			}
		}
		return true
	case int64:
		n, ok := cur.(int64)
		return ok && n == w
	default:
		return equality.Semantic.DeepEqual(cur, want)
	}
}

// archiving reports whether the cluster's WAL reaches the target.
func archiving(cluster *unstructured.Unstructured) bool {
	conds, _, _ := unstructured.NestedSlice(cluster.Object, "status", "conditions")
	for _, c := range conds {
		if m, _ := c.(map[string]any); m["type"] == "ContinuousArchiving" {
			return m["status"] == "True"
		}
	}
	return false
}

// ensureStore keeps the database's keys and object store, with the cell's
// retention.
func (p *PlatformDB) ensureStore(ctx context.Context, t *backupTarget) error {
	if err := ensureSystemSecret(ctx, p, platformDBStore, map[string][]byte{
		"REGION": []byte(gatewayRegion), "CRYPT_ACCESS_KEY_ID": []byte(platformDBKey),
		"CRYPT_ACCESS_SECRET_KEY": []byte(t.appSecret(platformDBKey)),
	}); err != nil {
		return err
	}
	_, err := serverApply(ctx, p, objectStore(platformDBStore, cell.SystemNamespace, platformDBStore, t.KeepDays, nil))
	return err
}

// ensureDaily takes a base backup once the database archives, at once and
// then daily: WAL without one restores nothing. A new archive gets a new
// schedule, and with it a base backup at once. Backup records older than
// the retention go.
func (p *PlatformDB) ensureDaily(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured) error {
	sn := serverName(cluster)
	if sn == "" {
		return nil
	}
	// The first base backup only once WAL reaches the target: an
	// instance that does not run the plugin yet fails it at once, and the
	// schedule would not try again before the night.
	if !archiving(cluster) {
		return nil
	}
	sb := &unstructured.Unstructured{}
	sb.SetGroupVersionKind(gvkScheduledBackup)
	err := rd.Get(ctx, system(platformDBDaily), sb)
	switch {
	case err == nil && sb.GetAnnotations()[annotationServer] == sn:
	case err == nil:
		// The schedule of an archive before: the next tick makes the new
		// one, once this one is gone.
		return client.IgnoreNotFound(p.Delete(ctx, sb))
	case apierrors.IsNotFound(err):
		if err := p.Create(ctx, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "postgresql.cnpg.io/v1", "kind": "ScheduledBackup",
			"metadata": map[string]any{"name": platformDBDaily, "namespace": cell.SystemNamespace,
				"annotations": map[string]any{annotationServer: sn}},
			"spec": map[string]any{
				"cluster": map[string]any{"name": platformDB}, "schedule": "0 0 3 * * *", "immediate": true,
				"backupOwnerReference": "self", "method": "plugin",
				"pluginConfiguration": map[string]any{"name": barmanPlugin},
			},
		}}); err != nil {
			return err
		}
	default:
		return err
	}
	return p.pruneRecords(ctx, rd)
}

// pruneRecords deletes the database's Backup records older than the
// retention; barman keeps the archive itself.
func (p *PlatformDB) pruneRecords(ctx context.Context, rd client.Reader) error {
	days, err := cell.RetentionDays(ctx, rd)
	if err != nil {
		return err
	}
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkCNPGBackup.GroupVersion().WithKind("BackupList"))
	if err := rd.List(ctx, list, client.InNamespace(cell.SystemNamespace)); err != nil {
		return err
	}
	for i := range list.Items {
		b := &list.Items[i]
		if c, _, _ := unstructured.NestedString(b.Object, "spec", "cluster", "name"); c != platformDB ||
			p.now().Sub(b.GetCreationTimestamp().Time) < time.Duration(days+1)*24*time.Hour {
			continue
		}
		if err := p.Delete(ctx, b); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// platformCluster is the database as created: from archive from when it
// names one, archiving to archive when the cell has a target.
func platformCluster(machines int, archive, from string) *unstructured.Unstructured {
	instances := int64(1)
	var sync any
	if machines >= 2 {
		// A commit waits for the standby while it is there, so a failover
		// loses no audit row; without it the primary goes on alone.
		instances, sync = 2, map[string]any{"method": "any", "number": int64(1), "dataDurability": "preferred"}
	}
	spec := map[string]any{
		"instances": instances,
		"imageName": PostgresImage,
		"storage":   map[string]any{"size": "2Gi"},
		// A restart in place does not wait for the API's pooled
		// connections, which never end by themselves: CloudNativePG 1.30
		// waits 180 s for them by default, and the API waits with it.
		"smartShutdownTimeout": int64(0),
		// One instance per machine, the first on the cell's server
		// (E-233), the standby on another.
		"affinity": map[string]any{
			"enablePodAntiAffinity": true, "podAntiAffinityType": "required", "topologyKey": "kubernetes.io/hostname",
			"nodeAffinity": map[string]any{"preferredDuringSchedulingIgnoredDuringExecution": []any{map[string]any{
				"weight": int64(100),
				"preference": map[string]any{"matchExpressions": []any{map[string]any{
					"key": "node-role.kubernetes.io/control-plane", "operator": "In", "values": []any{"true"}}}},
			}}},
		},
		// Small, also the standby's: the platform's data is small.
		"resources": map[string]any{"requests": map[string]any{"memory": "128Mi"}, "limits": map[string]any{"memory": "512Mi"}},
		// The API and the agents live on it: the kubelet never stops it
		// for room (E-601).
		"priorityClassName": "system-cluster-critical",
		"postgresql": map[string]any{
			"parameters":  map[string]any{"shared_buffers": "64MB"},
			"synchronous": sync,
		},
		"bootstrap": map[string]any{"initdb": map[string]any{"database": "cell", "owner": "cell"}},
	}
	if archive != "" {
		spec["plugins"] = []any{storePlugin(platformDBStore, archive)}
	}
	meta := map[string]any{"name": platformDB, "namespace": cell.SystemNamespace}
	if from != "" {
		// To the end of the archive: no target, so every WAL it holds.
		spec["bootstrap"] = map[string]any{"recovery": map[string]any{"source": "origin", "database": "cell", "owner": "cell"}}
		spec["externalClusters"] = []any{map[string]any{
			"name": "origin",
			"plugin": map[string]any{"name": barmanPlugin, "parameters": map[string]any{
				"barmanObjectName": platformDBStore, "serverName": from,
			}},
		}}
		meta["annotations"] = map[string]any{platformDBRestored: from}
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": meta, "spec": spec,
	}}
}

// platformAPI is the platform API's Deployment.
const platformAPI = "cell-api"

// keepAPI runs the platform API as one pod on a cell of one machine and as
// two on a cell of more, spread over the machines (E-621): the second keeps
// the API and the console answering while a pod or a joined machine goes;
// on one machine it would cost memory and save nothing that a restart does
// not bring back within seconds. An update of two pods replaces one at a
// time, so the new pod takes the old one's room and machine; an update of
// one starts the new pod first.
func keepAPI(ctx context.Context, c client.Client, machines int) error {
	var d appsv1.Deployment
	if err := c.Get(ctx, system(platformAPI), &d); err != nil {
		return client.IgnoreNotFound(err)
	}
	want, surge, unavailable := int32(1), intstr.FromInt32(1), intstr.FromInt32(0)
	if machines > 1 {
		want, surge, unavailable = 2, intstr.FromInt32(0), intstr.FromInt32(1)
	}
	strategy := appsv1.DeploymentStrategy{Type: appsv1.RollingUpdateDeploymentStrategyType,
		RollingUpdate: &appsv1.RollingUpdateDeployment{MaxSurge: &surge, MaxUnavailable: &unavailable}}
	if d.Spec.Replicas != nil && *d.Spec.Replicas == want && equality.Semantic.DeepEqual(d.Spec.Strategy, strategy) {
		return nil
	}
	patch := client.MergeFrom(d.DeepCopy())
	d.Spec.Replicas, d.Spec.Strategy = &want, strategy
	return c.Patch(ctx, &d, patch)
}

// cellMachines counts the cell's machines, those declared gone left out
// (E-229). A machine that is only down still counts: the standby waits
// for it rather than being dropped and copied again.
func cellMachines(ctx context.Context, rd client.Reader) (int, error) {
	var nodes corev1.NodeList
	if err := rd.List(ctx, &nodes); err != nil {
		return 0, err
	}
	var gone corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.MachinesGone), &gone); client.IgnoreNotFound(err) != nil {
		return 0, err
	}
	n := 0
	for _, node := range nodes.Items {
		if _, ok := gone.Data[node.Name]; !ok {
			n++
		}
	}
	return n, nil
}

// baseBackupInfo is where barman keeps a base backup's description.
var baseBackupInfo = regexp.MustCompile(`^(` + cryptArchive + `[0-9]{8}t[0-9]{6})/base/[^/]+/backup\.info$`)

// gatewayArchives lists the platform database's archives in the target
// that hold a finished base backup, newest first, with the gateway's key
// that only reads them.
func gatewayArchives(ctx context.Context, t *backupTarget) ([]string, error) {
	key := platformDBKey + ".read"
	st := &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: key, Secret: t.appSecret(key), HTTP: &http.Client{Timeout: 5 * time.Minute}}
	objs, err := st.List(ctx, "postgres", "")
	if err != nil {
		if errors.Is(err, s3.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, o := range objs {
		m := baseBackupInfo.FindStringSubmatch(o.Key)
		if m == nil || slices.Contains(names, m[1]) {
			continue
		}
		info, err := st.ReadAll(ctx, "postgres", o.Key, 64<<10)
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(info), "status=DONE") {
			names = append(names, m[1])
		}
	}
	// Named by their start: the newest sorts last.
	slices.Sort(names)
	slices.Reverse(names)
	return names, nil
}
