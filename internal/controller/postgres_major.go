package controller

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A new major version of PostgreSQL does not read the files of the one
// before (E-1431). A database that runs is moved over by CloudNativePG, which
// stops it, runs pg_upgrade and leaves its files alone when that fails. An
// archive is read by its own version only: it is recovered with that one, and
// then moves like any other. So a cell needs the images of every major
// version that one of its backups may still be of.

// PostgresBefore are the images of earlier major versions, for the apps, the
// platform's own databases and pgvector alike; set once at start from
// POSTGRES_BEFORE.
var PostgresBefore []string

// firstMajor is the major version of every archive whose name tells none.
const firstMajor = 18

const (
	// moveRetry is when a move that failed is tried again on the same image.
	// Each try stops the database for a minute.
	moveRetry = 7 * 24 * time.Hour
	// moveStarts is how long the move may take to start, such as to fetch
	// its image. One that runs is never cut off: it may be past the point
	// from which the version before still opens the files.
	moveStarts = 30 * time.Minute
	// backWithin is how long a database may take to run again after a move
	// that failed. One that does not may be past the point from which its own
	// version opens the files, and only the move, run again, gets it up.
	backWithin = 10 * time.Minute
	// firstArchive is how long a database that has just started may take to
	// hand its first change over to the backup target.
	firstArchive = 10 * time.Minute
	// lostBackup: a backup asked for this long before its database started
	// is not running any more.
	lostBackup = 10 * time.Minute
	// majorUpgradeRole is the label CloudNativePG puts on the Job.
	majorUpgradeRole = "major-upgrade"
)

// pgImage reads the major version and the flavour out of an image's tag:
// 18.7-standard-trixie, or of pgvector 1.0.0-18-trixie.
var pgImage = regexp.MustCompile(`^(.+):(?:\d+\.\d+\.\d+-)?(\d+)(?:\.\d+)?(-[a-z][a-z0-9-]*)?(?:@sha256:[0-9a-f]+)?$`)

// majorOf is the PostgreSQL major version of an image, 0 when its tag tells
// none.
func majorOf(image string) int {
	m := pgImage.FindStringSubmatch(image)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[2])
	return n
}

// imageOfMajor is the image of a major version of what image is, empty when
// this release has none.
func imageOfMajor(image string, major int) string {
	if majorOf(image) == major {
		return image
	}
	m := pgImage.FindStringSubmatch(image)
	if m == nil {
		return ""
	}
	for _, before := range PostgresBefore {
		if b := pgImage.FindStringSubmatch(before); b != nil && b[1] == m[1] && b[3] == m[3] && majorOf(before) == major {
			return before
		}
	}
	return ""
}

// archiveMajor is the major version of the database that wrote an archive.
func archiveMajor(archive string) int {
	if _, major, ok := strings.Cut(archive, "-pg"); ok {
		n, _ := strconv.Atoi(major)
		return n
	}
	return firstMajor
}

// imageForArchive is the image that reads an archive, of those of image. The
// error says what to do when this release has none.
func imageForArchive(image, archive string) (string, error) {
	major, ours := archiveMajor(archive), majorOf(image)
	if ours == 0 { // it does not say what it is
		return image, nil
	}
	if at := imageOfMajor(image, major); at != "" {
		return at, nil
	}
	f := cell.Failure{What: "This backup's database cannot be opened here", State: "Nothing was changed, and the backup is as it was",
		Why:  fmt.Sprintf("it was written by PostgreSQL %d, and this cell knows no version older than %d", major, oldestMajor(image)),
		Next: "Bring it back on a cell with an earlier release, and update that one"}
	if major > ours {
		f.Why = fmt.Sprintf("it was written by PostgreSQL %d, and this cell is on the older %d", major, ours)
		f.Next = "Update the cell to the newest release, then bring the backup back"
	}
	return "", fmt.Errorf("%s", f.String())
}

func oldestMajor(image string) int {
	n := majorOf(image)
	for n > 1 && imageOfMajor(image, n-1) != "" {
		n--
	}
	return n
}

// pgMove is what a database's cluster is to run, and what else changes with
// it.
type pgMove struct {
	image string
	// fresh: from here on it writes to an archive of its own. The files of two
	// major versions in one archive restore neither.
	fresh bool
	// notes are the annotations to set, nil to drop.
	notes map[string]any
	// arrived: the database runs again after a move, on the new version or,
	// when that failed, on its own. Its archive is new and empty.
	arrived bool
}

// moveMajor decides which image a database's cluster runs when the release
// has want (E-1431). It stays on what it has until a move can start, and goes
// back to it when the move did not work.
func moveMajor(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured, want string, now time.Time) (pgMove, error) {
	cur, _, _ := unstructured.NestedString(cluster.Object, "spec", "imageName")
	has, wants := majorOf(cur), majorOf(want)
	if want == "" {
		return pgMove{image: cur}, nil
	}
	if has == 0 || wants == 0 {
		return pgMove{image: want}, nil
	}
	notes := cluster.GetAnnotations()
	// The version of the files themselves, 0 until CloudNativePG told it.
	files, _, _ := unstructured.NestedInt64(cluster.Object, "status", "pgDataImageInfo", "majorVersion")
	if files != 0 && int(files) < has {
		return moving(ctx, rd, cluster, cur, now)
	}
	m := pgMove{image: want, notes: map[string]any{}}
	if notes[cell.VersionMoving] != "" && int(files) == has {
		if ready, _, err := readyCondition(cluster); err != nil || !ready {
			return pgMove{image: cur}, err
		}
		m.notes[cell.VersionMoving], m.arrived = nil, true
	}
	hold := func(why string) (pgMove, error) {
		m.image = cur
		if image, _, reason := cell.HeldVersion(cluster); image != want || reason != why {
			m.notes[cell.VersionHeld] = cell.HoldVersion(want, now, why)
		}
		return m, nil
	}
	switch {
	case has == wants:
		if notes[cell.VersionHeld] != "" {
			m.notes[cell.VersionHeld] = nil
		}
		return m, nil
	case has > wants:
		// The cell went back to an earlier release. No version reads the
		// files of a later one, so it stays, and works with this release too.
		return hold(cell.HeldNewer)
	}
	m.image = cur
	ready, _, err := readyCondition(cluster)
	if err != nil {
		return m, err
	}
	image, at, why := cell.HeldVersion(cluster)
	switch {
	case why == cell.HeldBack && ready:
		m.notes[cell.VersionHeld], m.arrived = cell.HoldVersion(image, at, cell.HeldFailed), true
		return m, nil
	case why == cell.HeldBack && now.Sub(at) < backWithin:
		return m, nil
	case why == cell.HeldBack:
		return m.start(cluster, want, now), nil
	case why == cell.HeldFailed && image == want && now.Sub(at) < moveRetry:
		return m, nil
	}
	primary, free, err := canMove(ctx, rd, cluster)
	switch {
	case err != nil || primary == nil || int(files) != has:
		return m, err
	case serverName(cluster) != "" && !archiving(cluster):
		// What the backup target does not have yet would never reach it. One
		// that has just come back is about to hand it over, so it is no case
		// for being held back: the installer would call the cell ready, and
		// the database would leave a moment later (E-1453).
		if began := primary.Status.StartTime; began != nil && now.Sub(began.Time) < firstArchive {
			return m, nil
		}
		return hold(cell.HeldArchive)
	case !ready:
		// CloudNativePG stops every instance first, and would wait for one on
		// a machine that is off while nobody is served.
		return hold(cell.HeldStandby)
	case !free:
		return m, nil
	}
	return m.start(cluster, want, now), nil
}

// start begins the move to want.
func (m pgMove) start(cluster *unstructured.Unstructured, want string, now time.Time) pgMove {
	m.image, m.fresh, m.notes[cell.VersionMoving], m.notes[cell.VersionHeld] = want, true, now.UTC().Format(time.RFC3339), nil
	ctrl.Log.Info("moving a database to a new major version", "database", cluster.GetNamespace()+"/"+cluster.GetName(), "to", want)
	return m
}

// moving watches over a move that is under way.
func moving(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured, cur string, now time.Time) (pgMove, error) {
	before, _, _ := unstructured.NestedString(cluster.Object, "status", "pgDataImageInfo", "image")
	since, _ := time.Parse(time.RFC3339, cluster.GetAnnotations()[cell.VersionMoving])
	var jobs batchv1.JobList
	if err := rd.List(ctx, &jobs, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{"cnpg.io/cluster": cluster.GetName(), "cnpg.io/jobRole": majorUpgradeRole}); err != nil {
		return pgMove{image: cur}, err
	}
	failed, runs := false, false
	for _, j := range jobs.Items {
		failed = failed || slices.ContainsFunc(j.Status.Conditions, func(c batchv1.JobCondition) bool {
			return c.Type == batchv1.JobFailed && c.Status == corev1.ConditionTrue
		})
		runs = runs || j.Status.Succeeded > 0 || j.Status.Ready != nil && *j.Status.Ready > 0
	}
	if before == "" || !failed && (runs || now.Sub(since) < moveStarts) {
		return pgMove{image: cur}, nil
	}
	ctrl.Log.Info("a database did not get to its new major version and goes on with the one before", "database", cluster.GetNamespace()+"/"+cluster.GetName(), "back to", before)
	return pgMove{image: before, fresh: true, notes: map[string]any{cell.VersionMoving: nil, cell.VersionHeld: cell.HoldVersion(cur, now, cell.HeldBack)}}, nil
}

// canMove gives the pod that serves the database, nil while none does, as
// pg_upgrade takes only files that were closed in order, and whether it is
// free: a backup under way would end in the wrong archive.
func canMove(ctx context.Context, rd client.Reader, cluster *unstructured.Unstructured) (serves *corev1.Pod, free bool, err error) {
	primary, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
	var pods corev1.PodList
	if err := rd.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{"cnpg.io/cluster": cluster.GetName(), "cnpg.io/podRole": "instance"}); err != nil {
		return nil, false, err
	}
	i := slices.IndexFunc(pods.Items, func(p corev1.Pod) bool { return p.Name == primary && podReady(&p) })
	if i < 0 {
		return nil, false, nil
	}
	pod := &pods.Items[i]
	backups := &unstructured.UnstructuredList{}
	backups.SetGroupVersionKind(gvkCNPGBackup.GroupVersion().WithKind("BackupList"))
	if err := rd.List(ctx, backups, client.InNamespace(cluster.GetNamespace())); err != nil {
		return pod, false, err
	}
	return pod, !slices.ContainsFunc(backups.Items, func(b unstructured.Unstructured) bool {
		of, _, _ := unstructured.NestedString(b.Object, "spec", "cluster", "name")
		phase, _, _ := unstructured.NestedString(b.Object, "status", "phase")
		// One from before this start went down with the database.
		if made := b.GetCreationTimestamp(); pod.Status.StartTime != nil && made.Add(lostBackup).Before(pod.Status.StartTime.Time) {
			return false
		}
		return of == cluster.GetName() && phase != "completed" && phase != "failed"
	}), nil
}

// vectorsFor is what cell-db loads beside an image: pgvector is built for
// each major version. A database that stays on its own keeps its own.
func vectorsFor(cluster *unstructured.Unstructured, image string) []any {
	if major := majorOf(image); major != 0 && major != majorOf(VectorImage) && majorOf(VectorImage) != 0 {
		had, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "postgresql", "extensions")
		for _, e := range had {
			e, _ := e.(map[string]any)
			if ref, _, _ := unstructured.NestedString(e, "image", "reference"); majorOf(ref) == major {
				return had
			}
		}
		if v := imageOfMajor(VectorImage, major); v != "" {
			return vectors(v)
		}
		// Going back: what it had before its move.
		had, _, _ = unstructured.NestedSlice(cluster.Object, "status", "pgDataImageInfo", "extensions")
		return had
	}
	return vectors(VectorImage)
}

func vectors(image string) []any {
	return []any{map[string]any{"name": "pgvector", "image": map[string]any{"reference": image}}}
}

// afterMove asks for a backup of an app whose database was just moved: its
// new archive holds nothing to go back to yet.
func (r *AppReconciler) afterMove(ctx context.Context, app, archive string) error {
	return client.IgnoreAlreadyExists(r.Create(ctx, &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{Name: jobName(app, strings.TrimPrefix(archive, cryptArchive)), Labels: map[string]string{cellv1.LabelApp: app}},
		Spec:       cellv1.BackupSpec{App: app, Reason: "after the update of its database"},
	}))
}
