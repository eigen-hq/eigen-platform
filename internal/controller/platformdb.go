package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// The databases the platform itself lives on: cell-db, its records (E-98,
// E-537), and identity-db, the accounts with their passwords and second
// factors (E-871). The operator makes and keeps both. A cell with a backup
// target archives them like an app's database (E-23, E-25), encrypted by
// the gateway, with a base backup as soon as it can and then daily. A cell made where
// a lost cell's archive lies starts each from the newest one, to the end of
// its WAL. A cell of two or more machines runs a standby of cell-db on
// another machine, which CloudNativePG promotes when the primary or its
// machine goes; identity-db stays beside Keycloak, which runs on the first
// machine alone.

// PlatformPostgresImage is their operand image, and VectorImage the
// extension cell-db gets beside it (E-482), set once at start from
// PLATFORM_POSTGRES_IMAGE and PGVECTOR_IMAGE. The apps' databases have a
// larger one with every locale and more extensions (PostgresImage): an app
// may ask for either, the platform does not (E-1113).
var PlatformPostgresImage, VectorImage string

// platformDatabase is one of them.
type platformDatabase struct {
	// name is its Cluster. name-backup is its ObjectStore and the Secret
	// with its keys, name-base its first base backup, name-daily its
	// ScheduledBackup.
	name string
	// folder is where its archive lies at the gateway: apps/<folder>. No app
	// takes a cell- name, and the finder of a lost cell's apps skips them.
	folder string
	// daily is when its base backup starts, in cron's six fields (UTC).
	daily string
	// holds is the database in it and who owns it, as CloudNativePG takes
	// them for an empty one and for one from an archive alike.
	holds map[string]any
	// spec is the rest of the Cluster on a cell of so many machines.
	spec func(machines int) map[string]any
}

var (
	platformDB = platformDatabase{name: "cell-db", folder: "cell-db", daily: "0 0 3 * * *",
		holds: map[string]any{"database": "cell", "owner": "cell"}, spec: platformSpec}
	// Its owner's password is the cell's own, also on a database from an
	// archive: CloudNativePG sets the one in the Secret.
	identityDB = platformDatabase{name: "identity-db", folder: "cell-identity", daily: "0 20 3 * * *",
		holds: map[string]any{"database": "keycloak", "owner": "keycloak", "secret": map[string]any{"name": "identity-db-credentials"}}, spec: identitySpec}
	platformDatabases = []platformDatabase{platformDB, identityDB}
)

const (
	// platformDBRestored names the archive a database started from.
	platformDBRestored = "cell.internal/restored-from"
	platformDBTick     = 30 * time.Second
	// A first base backup that failed goes for the next try after
	// baseRetry. One that completed is in the archive's own list at once;
	// the plugin reads that list anew every half hour, so past baseListed
	// the archive that lacks it is another one (the target changed).
	baseRetry  = 2 * time.Minute
	baseListed = 40 * time.Minute
)

func (d platformDatabase) store() string { return d.name + "-backup" }

func (d platformDatabase) base() string { return d.name + "-base" }

func (d platformDatabase) schedule() string { return d.name + "-daily" }

// key is the database's key at the gateway: its archive is the crypt
// remote of "app" folder; ".read" only reads it.
func (d platformDatabase) key() string { return d.folder + ".db" }

var gvkScheduledBackup = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "ScheduledBackup"}

// PlatformDB makes and keeps the platform's databases.
type PlatformDB struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
	// Archives lists a database's archives in the target; nil reads them
	// through the gateway. Tests set it.
	Archives func(ctx context.Context, t *backupTarget, db platformDatabase) ([]string, error)
}

func (p *PlatformDB) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// Start keeps the databases every platformDBTick.
func (p *PlatformDB) Start(ctx context.Context) error {
	return again(ctx, platformDBTick, "keeping the platform's databases", p.step)
}

// NeedLeaderElection: one operator keeps them.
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
	var errs []error
	for _, db := range platformDatabases {
		if err := p.stepOf(ctx, rd, db, t, machines); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", db.name, err))
		}
	}
	return errors.Join(errs...)
}

func (p *PlatformDB) stepOf(ctx context.Context, rd client.Reader, db platformDatabase, t *backupTarget, machines int) error {
	if t != nil {
		if err := p.ensureStore(ctx, db, t); err != nil {
			return err
		}
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err := rd.Get(ctx, system(db.name), cluster)
	if apierrors.IsNotFound(err) {
		return p.create(ctx, db, t, machines)
	}
	if err != nil {
		return err
	}
	if err := p.keep(ctx, db, cluster, t, machines); err != nil {
		return err
	}
	if err := growClaims(ctx, rd, p, cluster); err != nil {
		return err
	}
	if err := p.renewStandby(ctx, rd, cluster); err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	if err := p.ensureDaily(ctx, rd, db); err != nil {
		return err
	}
	if err := p.pruneRecords(ctx, rd, db); err != nil {
		return err
	}
	return p.ensureBase(ctx, rd, db, cluster)
}

// create makes a database: from the newest archive in the backup target
// that holds a base backup, else empty. A target that cannot be read holds
// it off: an empty database made then would hide a lost cell's data.
func (p *PlatformDB) create(ctx context.Context, db platformDatabase, t *backupTarget, machines int) error {
	from, archive := "", ""
	if t != nil {
		list := p.Archives
		if list == nil {
			list = gatewayArchives
		}
		names, err := list(ctx, t, db)
		if err != nil {
			return fmt.Errorf("the database waits for the backup target, which could not be read: %w", err)
		}
		if len(names) > 0 {
			from = names[0]
			// Held off too: its data stays where it is.
			if _, err := imageForArchive(PlatformPostgresImage, from); err != nil {
				return err
			}
		}
		image, _ := imageForArchive(PlatformPostgresImage, cmp.Or(from, newServerName(p.now(), PlatformPostgresImage)))
		archive = newServerName(p.now(), image)
	}
	if from != "" {
		ctrl.Log.Info("starting a database of the platform from a backup", "database", db.name, "archive", from)
	}
	err := p.Create(ctx, platformCluster(db, machines, archive, from))
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// accountsFrom is the archive of a lost cell the accounts came from, empty
// for a cell that began without; there is false until they are here.
func accountsFrom(ctx context.Context, rd client.Reader) (from string, there bool, err error) {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvkCluster)
	err = rd.Get(ctx, system(identityDB.name), u)
	return u.GetAnnotations()[platformDBRestored], err == nil, client.IgnoreNotFound(err)
}

// keep patches in what the cluster lacks: archiving once the cell has a
// target, after a pause once that answers again, the instances its machines
// allow, placement, settings, memory and image. The rest stays as created.
func (p *PlatformDB) keep(ctx context.Context, db platformDatabase, cluster *unstructured.Unstructured, t *backupTarget, machines int) error {
	want := db.spec(machines)
	spec, notes := map[string]any{}, map[string]any{}
	move, err := moveMajor(ctx, apiReader(p.Reader, p), cluster, PlatformPostgresImage, p.now())
	if err != nil {
		return err
	}
	want["imageName"] = move.image
	maps.Copy(notes, move.notes)
	if move.fresh && serverName(cluster) != "" {
		spec["plugins"] = []any{storePlugin(db.store(), newServerName(p.now(), move.image))}
	}
	if t != nil && serverName(cluster) == "" {
		if ok, err := mayArchive(ctx, apiReader(p.Reader, p), cluster); err != nil {
			return err
		} else if ok {
			spec["plugins"] = []any{storePlugin(db.store(), newServerName(p.now(), move.image))}
			notes[cell.ArchivePaused] = nil
		}
	}
	cur := cluster.Object["spec"].(map[string]any)
	for _, k := range []string{"instances", "resources", "imageName", "smartShutdownTimeout", "priorityClassName", "primaryLease", "probes", "backup"} {
		if !hasAll(cur[k], want[k]) {
			spec[k] = want[k]
		}
	}
	// Placement as a whole: a node selector of before goes.
	a := want["affinity"].(map[string]any)
	if aff, _ := cur["affinity"].(map[string]any); !hasAll(aff, a) || aff["nodeSelector"] != nil && a["nodeSelector"] == nil {
		if _, pinned := a["nodeSelector"]; !pinned {
			a["nodeSelector"] = nil // a merge patch removes it so
		}
		spec["affinity"] = a
	}
	if wantPG, ok := want["postgresql"].(map[string]any); ok {
		if wantPG["extensions"] != nil {
			wantPG["extensions"] = vectorsFor(cluster, move.image)
		}
		pg, _ := cur["postgresql"].(map[string]any)
		syncOK := pg["synchronous"] == nil
		if wantPG["synchronous"] != nil {
			syncOK = hasAll(pg["synchronous"], wantPG["synchronous"])
		}
		if !syncOK || !hasAll(pg["parameters"], wantPG["parameters"]) || !hasAll(pg["extensions"], wantPG["extensions"]) {
			// nil drops synchronous replication with the standby.
			spec["postgresql"] = wantPG
		}
	}
	if len(spec) == 0 && len(notes) == 0 {
		return nil
	}
	raw, err := json.Marshal(map[string]any{"metadata": map[string]any{"annotations": notes}, "spec": spec})
	if err != nil {
		return err
	}
	return p.Patch(ctx, cluster, client.RawPatch(types.MergePatchType, raw))
}

// standbyWait is how long a database keeps for its standby what that missed.
// A restart or an update of a machine is over long before. Past it a new
// copy, which takes a minute, costs less than the log that piles up: a file
// of 16 MB every five minutes.
const standbyWait = 2 * time.Hour

// renewStandby gives up a standby that has not run for standbyWait, such as
// one on a machine that is switched off, and CloudNativePG makes a new one as
// soon as a machine has room for it (E-1062). Without that the database keeps
// every change for it until the disk is full, and then stops itself. Only a
// database that runs lets go of its copy, and CloudNativePG never takes the
// one that serves.
func (p *PlatformDB) renewStandby(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured) error {
	primary, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
	target, _, _ := unstructured.NestedString(cluster.Object, "status", "targetPrimary")
	if primary == "" || primary != target || len(instances(cluster)) < 2 {
		return nil
	}
	var pods corev1.PodList
	if err := rd.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{"cnpg.io/cluster": cluster.GetName(), "cnpg.io/podRole": "instance"}); err != nil {
		return err
	}
	serves := func(pod corev1.Pod) bool { return pod.Name == primary && podReady(&pod) }
	if !slices.ContainsFunc(pods.Items, serves) {
		return nil
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Name == primary || pod.Annotations[standbyLost] != "" || podReady(pod) || p.now().Sub(unreadySince(pod)) < standbyWait {
			continue
		}
		ctrl.Log.Info("a standby has been away for too long: a new one takes its place", "database", cluster.GetName(), "pod", pod.Name, "machine", pod.Spec.NodeName)
		patch := client.MergeFrom(pod.DeepCopy())
		metav1.SetMetaDataAnnotation(&pod.ObjectMeta, standbyLost, "true")
		if err := p.Patch(ctx, pod, patch); err != nil {
			return client.IgnoreNotFound(err)
		}
	}
	return nil
}

// standbyLost has CloudNativePG (1.30) remove an instance with its volume,
// also one whose machine does not answer.
const standbyLost = "alpha.cnpg.io/unrecoverable"

// unreadySince is when a pod that is not ready last was, or was made.
func unreadySince(pod *corev1.Pod) time.Time {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && !c.LastTransitionTime.IsZero() {
			return c.LastTransitionTime.Time
		}
	}
	return pod.CreationTimestamp.Time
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

// ensureStore keeps a database's keys and object store, with the cell's
// retention.
func (p *PlatformDB) ensureStore(ctx context.Context, db platformDatabase, t *backupTarget) error {
	if err := ensureSystemSecret(ctx, p, db.store(), map[string][]byte{
		"REGION": []byte(gatewayRegion), "CRYPT_ACCESS_KEY_ID": []byte(db.key()),
		"CRYPT_ACCESS_SECRET_KEY": []byte(t.appSecret(db.key())),
	}); err != nil {
		return err
	}
	_, err := serverApply(ctx, p, objectStore(db.store(), cell.SystemNamespace, db.store(), t.KeepDays, nil))
	return err
}

// ensureBase takes a base backup while the archive holds none, and tries
// again until one is there: WAL without one restores nothing. The archive
// says itself whether it does, so an archive that lies in a new backup
// target gets one too.
func (p *PlatformDB) ensureBase(ctx context.Context, rd client.Reader, db platformDatabase, cluster *unstructured.Unstructured) error {
	// Only once WAL reaches the target, else it waits for that.
	sn := serverName(cluster)
	// While it moves to a new version (E-1431) the archive is the next one's.
	if sn == "" || !archiving(cluster) || cluster.GetAnnotations()[cell.VersionMoving] != "" {
		return nil
	}
	store := &unstructured.Unstructured{}
	store.SetGroupVersionKind(gvkObjectStore)
	if err := rd.Get(ctx, system(db.store()), store); err != nil {
		return err
	}
	if cell.ArchiveHoldsBase(store, sn) {
		return nil
	}
	b := &unstructured.Unstructured{}
	b.SetGroupVersionKind(gvkCNPGBackup)
	err := rd.Get(ctx, system(db.base()), b)
	if err == nil {
		wait := copyLimit
		switch phase, _, _ := unstructured.NestedString(b.Object, "status", "phase"); phase {
		case "failed":
			wait = baseRetry
		case "completed":
			wait = baseListed
		}
		if p.now().Sub(b.GetCreationTimestamp().Time) < wait {
			return nil
		}
		// The next look makes the next one.
		return client.IgnoreNotFound(p.Delete(ctx, b))
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	if missing, err := archiverMissing(ctx, rd, cell.SystemNamespace, db.name); err != nil || missing {
		return err
	}
	return p.Create(ctx, db.backup(db.base()))
}

// backup is a base backup of the database now, called name.
func (db platformDatabase) backup(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Backup",
		"metadata": map[string]any{"name": name, "namespace": cell.SystemNamespace},
		"spec": map[string]any{
			"cluster": map[string]any{"name": db.name}, "method": "plugin",
			"pluginConfiguration": map[string]any{"name": barmanPlugin},
		},
	}}
}

// archiverMissing tells whether an instance of database cluster name still
// serves without the archiver beside it. A running cluster gets it with a
// restart that comes a while after its spec names it, and reports that it
// archives before that too; a base backup asked of it then fails at once.
// No instance ready: CloudNativePG waits for one itself.
func archiverMissing(ctx context.Context, rd client.Reader, ns, name string) (bool, error) {
	var pods corev1.PodList
	if err := rd.List(ctx, &pods, client.InNamespace(ns), client.MatchingLabels{"cnpg.io/cluster": name, "cnpg.io/podRole": "instance"}); err != nil {
		return false, err
	}
	return slices.ContainsFunc(pods.Items, func(pod corev1.Pod) bool {
		return podReady(&pod) && !slices.ContainsFunc(pod.Spec.InitContainers, func(c corev1.Container) bool { return c.Name == archiverSidecar })
	}), nil
}

// ensureDaily schedules a base backup every night, which keeps the way back
// short and lets the retention drop older ones.
func (p *PlatformDB) ensureDaily(ctx context.Context, rd client.Reader, db platformDatabase) error {
	sb := &unstructured.Unstructured{}
	sb.SetGroupVersionKind(gvkScheduledBackup)
	if err := rd.Get(ctx, system(db.schedule()), sb); !apierrors.IsNotFound(err) {
		return err
	}
	return p.Create(ctx, &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "ScheduledBackup",
		"metadata": map[string]any{"name": db.schedule(), "namespace": cell.SystemNamespace},
		"spec": map[string]any{
			"cluster": map[string]any{"name": db.name}, "schedule": db.daily,
			"backupOwnerReference": "self", "method": "plugin",
			"pluginConfiguration": map[string]any{"name": barmanPlugin},
		},
	}})
}

// pruneRecords deletes a database's Backup records older than the
// retention; barman keeps the archive itself. So goes one that never ends: the
// end of its copy got lost, and no later one would begin (E-1255).
func (p *PlatformDB) pruneRecords(ctx context.Context, rd client.Reader, db platformDatabase) error {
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
		keep := time.Duration(days+1) * 24 * time.Hour
		if phase, _, _ := unstructured.NestedString(b.Object, "status", "phase"); phase == "started" || phase == "running" {
			keep = copyLimit
		}
		if c, _, _ := unstructured.NestedString(b.Object, "spec", "cluster", "name"); c != db.name || p.now().Sub(b.GetCreationTimestamp().Time) < keep {
			continue
		}
		if err := p.Delete(ctx, b); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// platformCluster is a database as created: from archive from when it
// names one, archiving to archive when the cell has a target.
func platformCluster(db platformDatabase, machines int, archive, from string) *unstructured.Unstructured {
	spec := db.spec(machines)
	initdb := maps.Clone(db.holds)
	initdb["walSegmentSize"] = walSegment
	spec["bootstrap"] = map[string]any{"initdb": initdb}
	if archive != "" {
		spec["plugins"] = []any{storePlugin(db.store(), archive)}
	}
	meta := map[string]any{"name": db.name, "namespace": cell.SystemNamespace}
	if from != "" {
		// To the end of the archive: no target, so every WAL it holds.
		recovery := maps.Clone(db.holds)
		recovery["source"] = "origin"
		spec["bootstrap"] = map[string]any{"recovery": recovery}
		spec["externalClusters"] = []any{map[string]any{
			"name": "origin",
			"plugin": map[string]any{"name": barmanPlugin, "parameters": map[string]any{
				"barmanObjectName": db.store(), "serverName": from,
			}},
		}}
		meta["annotations"] = map[string]any{platformDBRestored: from}
		// Only the version that wrote it reads it; keep moves it on (E-1431).
		if image, err := imageForArchive(PlatformPostgresImage, from); err == nil {
			spec["imageName"] = image
			if pg, _ := spec["postgresql"].(map[string]any); pg["extensions"] != nil {
				pg["extensions"] = vectorsFor(&unstructured.Unstructured{Object: map[string]any{}}, image)
			}
		}
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1", "kind": "Cluster", "metadata": meta, "spec": spec,
	}}
}

// platformSpec is cell-db.
func platformSpec(machines int) map[string]any {
	instances := int64(1)
	var sync any
	if machines >= 2 {
		// A commit waits for the standby while it is there, so a failover
		// loses no audit row; without it the primary goes on alone.
		instances, sync = 2, map[string]any{"method": "any", "number": int64(1), "dataDurability": "preferred"}
	}
	return map[string]any{
		"instances":    instances,
		"primaryLease": primaryLease(instances),
		"probes":       databaseProbes(),
		"imageName":    PlatformPostgresImage,
		"storage":      map[string]any{"size": "2Gi"},
		// A copy taken from the standby, CloudNativePG's default, counts as
		// complete before the log it starts with is in the archive. A cell that
		// ends then has one nothing comes back from (E-1906).
		"backup": map[string]any{"target": "primary"},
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
			"parameters": map[string]any{
				"shared_buffers": "64MB",
				// An API pod whose machine died says no goodbye, and what
				// it locked (store.Lock) stays locked while its connection
				// counts: 25 seconds instead of two hours.
				"tcp_keepalives_idle": "10", "tcp_keepalives_interval": "5", "tcp_keepalives_count": "3",
				"wal_keep_size": logKept(instances),
			},
			"synchronous": sync,
			"extensions":  vectors(VectorImage),
		},
	}
}

// identitySpec is identity-db: one instance on the first machine, where
// Keycloak runs (E-233, E-240).
func identitySpec(int) map[string]any {
	return map[string]any{
		"instances":    int64(1),
		"primaryLease": primaryLease(1),
		"probes":       databaseProbes(),
		"imageName":    PlatformPostgresImage,
		"storage":      map[string]any{"size": "2Gi"},
		// Keycloak's pooled connections never end by themselves either.
		"smartShutdownTimeout": int64(0),
		"affinity":             map[string]any{"nodeSelector": map[string]any{"node-role.kubernetes.io/control-plane": "true"}},
		// It asks for what it uses (about 200 MiB, E-601), and the login
		// lives on it: the kubelet never stops it for room.
		"resources":         map[string]any{"requests": map[string]any{"memory": "256Mi"}, "limits": map[string]any{"memory": "1Gi"}},
		"priorityClassName": "system-cluster-critical",
		"postgresql":        map[string]any{"parameters": map[string]any{"wal_keep_size": logKept(1)}},
	}
}

// logKept is how much of its log a database keeps for a standby that comes
// back: with one, what CloudNativePG (1.30) keeps by itself, and nothing
// without, which was a quarter of the volume.
func logKept(instances int64) string {
	if instances > 1 {
		return "512MB"
	}
	return "0"
}

// primaryLease is how often a database says that it is the primary, and how
// long that holds. One with a standby keeps CloudNativePG's own times (1.30):
// the standby takes over 15 seconds after a machine goes. With one instance
// nobody waits to take over, so it writes every 10 seconds instead of every
// 2, and does not stop when the control plane is away for half a minute.
func primaryLease(instances int64) map[string]any {
	if instances > 1 {
		return map[string]any{"leaseDurationSeconds": int64(15), "renewDeadlineSeconds": int64(10), "retryPeriodSeconds": int64(2)}
	}
	return map[string]any{"leaseDurationSeconds": int64(60), "renewDeadlineSeconds": int64(40), "retryPeriodSeconds": int64(10)}
}

// databaseProbes has the kubelet ask a database that starts every second
// whether it is there, not every ten (E-1123): it is up after one or two.
// CloudNativePG gives it an hour for that whatever the period.
func databaseProbes() map[string]any {
	return map[string]any{"startup": map[string]any{"periodSeconds": int64(1)}}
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
// (E-229). A machine that is only down still counts: its standby waits for
// it, or for the machine that comes instead (renewStandby).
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
var baseBackupInfo = regexp.MustCompile(`^(` + cryptArchive + `[0-9]{8}t[0-9]{6}(?:-pg[0-9]{2})?)/base/[^/]+/backup\.info$`)

// gatewayArchives lists a platform database's archives in the target
// that hold a finished base backup, the one written to last first, with the
// gateway's key that only reads them.
func gatewayArchives(ctx context.Context, t *backupTarget, db platformDatabase) ([]string, error) {
	key := db.key() + ".read"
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
	return lastWritten(names, objs), nil
}

// lastWritten sorts archives by their last change, the newest first. Their
// names tell only when each began: a cell that takes its folder back goes on
// with an archive older than that of the cell in between (E-1785).
func lastWritten(names []string, objs []s3.Object) []string {
	last := map[string]time.Time{}
	for _, o := range objs {
		if name, _, _ := strings.Cut(o.Key, "/"); o.Changed.After(last[name]) {
			last[name] = o.Changed
		}
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(last[b].Compare(last[a]), strings.Compare(b, a)) })
	return names
}
