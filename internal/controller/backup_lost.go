package controller

import (
	"context"
	"errors"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/util/exec"
)

// A database says to the cluster that its backup ended for a third of a second,
// and then never again (CloudNativePG 1.30, PatchBackupStatusAndRetry). When
// Kubernetes is away just then, the record says "started" for good, and no later
// backup of that database begins (E-1255). So the operator asks the database.
const (
	// askAfter is how long a copy runs before the operator asks: most are
	// over by then.
	askAfter = 2 * time.Minute
	// askEvery is how often it asks.
	askEvery = 15 * time.Second
	// lostAfter is how long no copy runs in the database before its end counts
	// as lost. The archiver lists the target after its copy, which takes
	// seconds to a minute.
	lostAfter = 3 * time.Minute
)

// notCopying is what askBackup ends with when no backup runs in the database.
const notCopying = 7

// askBackup asks for the session of barman-cloud-backup, which stays open from
// before the copy begins until its last file is at the target. test/live.sh
// checks that the archiver still calls itself so.
const askBackup = `n=$(psql -XAtq -d postgres -c "select count(*) from pg_stat_activity where application_name = 'barman_cloud_backup'") || exit 1
[ "$n" != 0 ] || exit 7`

// lostEnd tells whether the database's backup pg says it runs and does not.
func (p *backupPass) lostEnd(ctx context.Context, pg *unstructured.Unstructured) bool {
	phase, _, _ := unstructured.NestedString(pg.Object, "status", "phase")
	pod, _, _ := unstructured.NestedString(pg.Object, "status", "instanceID", "podName")
	if p.Exec == nil || pod == "" || phase != "started" && phase != "running" || p.now().Sub(pg.GetCreationTimestamp().Time) < askAfter {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, askEvery)
	defer cancel()
	err := p.Exec(ctx, p.ns, pod, "postgres", []string{"sh", "-c", askBackup})
	var code exec.CodeExitError
	if !errors.As(err, &code) || code.Code != notCopying {
		// It runs, or nobody can tell.
		if err == nil {
			delete(p.quiet, pg.GetUID())
		}
		return false
	}
	since, seen := p.quiet[pg.GetUID()]
	if !seen {
		p.quiet[pg.GetUID()] = p.now()
		return false
	}
	return p.now().Sub(since) >= lostAfter
}
