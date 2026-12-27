package controller

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The database of an app.

// dbName names the app's database and its owner. A copy keeps its
// original's (E-318): its database is the original's, recovered.
// An own app's copy of company data keeps its source's (E-493).
func dbName(app *cellv1.App) string { return app.DatabaseName() }

// walSegment is how large the files of a new database's log are, in MB
// (E-1127). A database hands its log over every five minutes, however little
// it holds, and writes the file to its end before: with PostgreSQL's 16 MB,
// one that sleeps wrote 10 GB a day. It is set for good when the database is
// made; one recovered from a backup keeps its own.
const walSegment = int64(4)

// database is the app's single-instance CloudNativePG cluster as created.
// The owner role is managed, so its password always follows the
// db-credentials secret (also after restoring another cell's database).
// archive names the WAL archive; empty means the cell has no backup target.
func database(app *cellv1.App, archive string) *unstructured.Unstructured {
	room := app.Spec.Needs.Database.Room()
	size := room.String()
	spec := map[string]any{
		"instances":    int64(1),
		"primaryLease": primaryLease(1),
		"probes":       databaseProbes(),
		// It stops at once: an app's pooled connections never end by
		// themselves, and until they do nobody gets a new one (E-1023).
		"smartShutdownTimeout": int64(0),
		"storage":              map[string]any{"size": size},
		"affinity":             map[string]any{"nodeAffinity": nodeAffinity(app)},
		"bootstrap": map[string]any{"initdb": map[string]any{
			"database": dbName(app), "owner": dbName(app),
			"secret":         map[string]any{"name": dbCredentials},
			"walSegmentSize": walSegment,
		}},
		"managed": map[string]any{"roles": []any{ownerRole(app)}},
		"postgresql": map[string]any{
			"pg_hba": []any{outsideTLS},
			// No standby will ever ask for the 512 MB of its log that
			// CloudNativePG keeps for one: half of a volume of 1 GiB.
			"parameters": map[string]any{"wal_keep_size": "0"},
		},
	}
	if PostgresImage != "" {
		spec["imageName"] = PostgresImage
	}
	if m := app.Spec.Needs.Database.Memory; m != nil {
		spec["resources"] = map[string]any{"requests": map[string]any{"memory": m.String()}, "limits": map[string]any{"memory": m.String()}}
	}
	if archive != "" {
		spec["plugins"] = []any{archiverPlugin(archive)}
	}
	spec["monitoring"] = dbQueriesMonitoring()
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": dbCluster, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec":       spec,
	}}
}

// dbQueriesMonitoring has the database's exporter run the platform's
// queries: the connections per client address (E-530) and the size
// (E-534).
func dbQueriesMonitoring() map[string]any {
	return map[string]any{"customQueriesConfigMap": []any{map[string]any{"name": cell.DBQueriesConfigMap, "key": cell.DBQueriesKey}}}
}

// dbQueries holds the queries of dbQueriesMonitoring; the label has the
// database reload them when they change.
func dbQueries(app *cellv1.App) *corev1.ConfigMap {
	m := meta(app, cell.DBQueriesConfigMap)
	m.Labels["cnpg.io/reload"] = ""
	return &corev1.ConfigMap{ObjectMeta: m, Data: map[string]string{cell.DBQueriesKey: cell.DBQueries}}
}

// outsideTLS refuses the logins of clients outside the cell without TLS
// (E-370).
const outsideTLS = "hostnossl all /^outside_ all reject"

// ownerRole is the app's database owner. It reads every table of its
// database, also one another role made (an outside client, a person at the
// database): the export dumps the database as its owner (E-507).
func ownerRole(app *cellv1.App) map[string]any {
	return map[string]any{
		"name": dbName(app), "ensure": "present", "login": true,
		"passwordSecret": map[string]any{"name": dbCredentials},
		"inRoles":        []any{"pg_read_all_data"},
	}
}

// recoveryDatabase is the cluster recovered to the end of a base backup,
// or with at to that moment from the WAL after it (E-534), archiving into
// a new WAL archive.
func recoveryDatabase(app *cellv1.App, from cellv1.DatabaseBackup, archive, restoreUID string, at *metav1.Time) *unstructured.Unstructured {
	u := database(app, archive)
	u.SetAnnotations(map[string]string{restoreAnnotation: restoreUID})
	spec := u.Object["spec"].(map[string]any)
	// Only the version that wrote it reads it; ensureDatabase moves it on
	// (E-1431).
	if image, err := imageForArchive(PostgresImage, from.ServerName); err == nil && image != "" {
		spec["imageName"] = image
	}
	target := map[string]any{"backupID": from.BackupID, "targetImmediate": true}
	if at != nil {
		target = map[string]any{"backupID": from.BackupID, "targetTime": at.UTC().Format(time.RFC3339)}
	}
	spec["bootstrap"] = map[string]any{"recovery": map[string]any{
		"source": "origin", "database": dbName(app), "owner": dbName(app),
		"secret":         map[string]any{"name": dbCredentials},
		"recoveryTarget": target,
	}}
	spec["externalClusters"] = []any{map[string]any{
		"name": "origin",
		"plugin": map[string]any{"name": barmanPlugin, "parameters": map[string]any{
			"barmanObjectName": cryptStore, "serverName": from.ServerName,
		}},
	}}
	return u
}

func toAny(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
