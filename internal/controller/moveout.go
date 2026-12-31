package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// The way of a whole cell to a new server (E-1862): the new one starts from
// this one's backups, with the same accounts, keys and address, so nothing may
// be written here after the last of them. Every app is backed up while
// everyone works, which takes long; then the doors shut, what changed since
// follows, which is short, then the platform's own data, and the cell stops
// with all its data kept. Whatever goes wrong on the way opens the doors
// again, and the cell goes on as if nobody had asked.

const (
	// moveMailWait is how long the mail server has to stop.
	moveMailWait = 5 * time.Minute
	// moveDrain is how long a request that is under way has once the doors shut.
	moveDrain = 20 * time.Second
	// moveStopWait is how long the server has to stop once it took the order. A
	// cell that runs later than that was brought back, also when the installer
	// could not say so (cell.EndBack).
	moveStopWait = 10 * time.Minute
	// moveLogWait is how long the log of the last copy may take to the storage:
	// PostgreSQL closes a segment after five minutes at the latest.
	moveLogWait = 10 * time.Minute
	moveTick    = 5 * time.Second
	moveBackup  = "move-"
)

// MoveOut carries out an admin's order to move the cell (cell.MoveOut).
type MoveOut struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
	// Settings and Uploads write the last copy of what they keep.
	Settings interface {
		SaveNow(ctx context.Context) error
	}
	Uploads *MailBackup
	// archive reads the databases' archives with the gateway key of that name;
	// nil reads them through the backup gateway.
	archive func(t *backupTarget, key string) walArchive
}

// walArchive lists what a storage holds.
type walArchive interface {
	List(ctx context.Context, bucket, prefix string) ([]s3.Object, error)
}

func (m *MoveOut) archiveOf(t *backupTarget, key string) walArchive {
	if m.archive != nil {
		return m.archive(t, key)
	}
	return &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: key, Secret: t.appSecret(key), HTTP: &http.Client{Timeout: time.Minute}}
}

func (m *MoveOut) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *MoveOut) Start(ctx context.Context) error {
	return again(ctx, moveTick, "the move to a new server", m.step)
}

// NeedLeaderElection: one operator moves the cell.
func (m *MoveOut) NeedLeaderElection() bool { return true }

// moveStop ends a move, in words for the admin.
type moveStop struct{ cell.Failure }

func (s moveStop) Error() string { return s.String() }

func stopMove(what, why, next string, raw error) error {
	f := cell.Failure{What: what, Why: why, State: "This server goes on as before", Next: next}
	if raw != nil {
		f.Raw = raw.Error()
	}
	return moveStop{f}
}

func (m *MoveOut) step(ctx context.Context) error {
	rd := apiReader(m.Reader, m)
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.MoveOut), &cm); err != nil {
		return client.IgnoreNotFound(err)
	}
	d := cm.Data
	if d[cell.MoveAt] == "" {
		return nil
	}
	if d[cell.MoveStop] != "" && d[cell.MoveStep] != cell.MoveStops {
		return m.note(ctx, nil) // called off
	}
	mail, err := m.mailServer(ctx, rd)
	if err != nil {
		return err
	}
	if d[cell.MoveQuiet] != "" {
		if err := mail.stop(ctx, m.Client); err != nil {
			return err
		}
	}
	since, _ := time.Parse(time.RFC3339, d[cell.MoveSince])
	next, of, done := "", 0, 0
	switch d[cell.MoveStep] {
	case "":
		next = cell.MoveApps
	case cell.MoveApps:
		if of, done, err = m.apps(ctx, rd, d[cell.MoveAt], "a"); err == nil && of == done && !mail.busy {
			next = cell.MoveDoors
		}
	case cell.MoveDoors:
		quiet, _ := time.Parse(time.RFC3339, d[cell.MoveQuiet])
		switch {
		case !mail.runs && m.now().Sub(quiet) >= moveDrain:
			next = cell.MoveRest
		case mail.runs && m.now().Sub(quiet) > moveMailWait:
			err = stopMove("The mail server does not stop", "what arrives now would stay behind here", "Look at the Mail page, then start the move again", nil)
		}
	case cell.MoveRest:
		if of, done, err = m.apps(ctx, rd, d[cell.MoveAt], "b"); err != nil {
			break
		}
		if mail.holds {
			of++
			var ok bool
			if ok, err = m.mail(ctx, rd, d[cell.MoveUpload]); ok {
				done++
			}
		}
		if err == nil && of == done {
			next = cell.MovePlatform
		}
	case cell.MovePlatform:
		of = len(platformDatabases)
		if done, err = m.platform(ctx, rd, since); err == nil && of == done {
			next = cell.MoveStops
		}
	case cell.MoveStops:
		return m.stops(ctx, rd, d, since)
	}
	var stop moveStop
	switch {
	case errors.As(err, &stop):
		ctrl.Log.Info("the move to a new server stopped", "step", d[cell.MoveStep], "why", stop.String())
		said := stop.Failure
		said.Raw = ""
		return m.note(ctx, map[string]any{cell.MoveFailed: said.String(), cell.MoveRaw: stop.Raw})
	case err != nil:
		return err
	case next != "":
		return m.begin(ctx, next, cm.ResourceVersion)
	case strconv.Itoa(of) != d[cell.MoveOf] || strconv.Itoa(done) != d[cell.MoveDone]:
		return m.patch(ctx, map[string]any{cell.MoveOf: strconv.Itoa(of), cell.MoveDone: strconv.Itoa(done)})
	}
	return nil
}

// begin goes on to the next step, unless somebody wrote since version: an
// order to call the move off counts before the next step does.
func (m *MoveOut) begin(ctx context.Context, step, version string) error {
	now := m.now().UTC().Format(time.RFC3339)
	set := map[string]any{cell.MoveStep: step, cell.MoveSince: now, cell.MoveDone: nil, cell.MoveOf: nil, cell.MoveUpload: nil, cell.MoveFailed: nil, cell.MoveRaw: nil}
	if step == cell.MoveDoors {
		set[cell.MoveQuiet] = now
	}
	ctrl.Log.Info("the move to a new server goes on", "step", step)
	raw, err := json.Marshal(map[string]any{"metadata": map[string]any{"resourceVersion": version}, "data": set})
	if err != nil {
		return err
	}
	err = m.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MoveOut}}, client.RawPatch(types.MergePatchType, raw))
	if apierrors.IsConflict(err) {
		return nil // the next pass reads what it was
	}
	return err
}

// note ends the order: the doors open, and the mail server starts again.
func (m *MoveOut) note(ctx context.Context, why map[string]any) error {
	set := map[string]any{cell.MoveFailed: nil, cell.MoveRaw: nil}
	for _, k := range []string{cell.MoveAt, cell.MoveBy, cell.MoveStop, cell.MoveStep, cell.MoveSince, cell.MoveQuiet, cell.MoveDone, cell.MoveOf, cell.MoveUpload, cell.MoveTo, cell.MoveNamed} {
		set[k] = nil
	}
	for k, v := range why {
		set[k] = v
	}
	return m.patch(ctx, set)
}

func (m *MoveOut) patch(ctx context.Context, set map[string]any) error {
	raw, err := json.Marshal(map[string]any{"data": set})
	if err != nil {
		return err
	}
	return m.Patch(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MoveOut}}, client.RawPatch(types.MergePatchType, raw))
}

// apps backs up every app, also one without data: its settings and keys come
// along with it. It tells how many there are and how many are done. round tells
// the two of one move apart.
func (m *MoveOut) apps(ctx context.Context, rd client.Reader, order, round string) (of, done int, err error) {
	at, err := time.Parse(time.RFC3339, order)
	if err != nil {
		return 0, 0, err
	}
	id := moveBackup + strconv.FormatInt(at.Unix(), 10) + round
	var apps cellv1.AppList
	if err := rd.List(ctx, &apps); err != nil {
		return 0, 0, err
	}
	var backups cellv1.BackupList
	if err := rd.List(ctx, &backups, client.MatchingLabels{cellv1.LabelBatch: id}); err != nil {
		return 0, 0, err
	}
	var before cellv1.BackupList // read once an app is paused
	var programs corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.ProgramsMap), &programs); client.IgnoreNotFound(err) != nil {
		return 0, 0, err
	}
	var broken []string
	var raw error
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Labels[cellv1.LabelRestoreTest] != "" || cell.StaysBehind(a) != "" {
			continue
		}
		// The programs the cell built itself lie nowhere else.
		if len(cell.Programs(a)) > 0 {
			of++
			switch p, ok := cell.ReadProgram(programs.Data, a); {
			case ok && p.Kept:
				done++
			case ok && p.At.After(at):
				return of, done, stopMove("The program of "+a.Called()+" could not be saved", "it was built here and lies nowhere else", "Start the move again in a few minutes", errors.New(p.Error))
			}
		}
		if a.HasData() && a.Spec.Paused {
			// The backup its pause took holds all of its data, where there was a
			// place for it then and that is still the place.
			if before.Items == nil {
				if err := rd.List(ctx, &before); err != nil {
					return 0, 0, err
				}
			}
			if !slices.ContainsFunc(before.Items, func(b cellv1.Backup) bool {
				return b.Spec.App == a.Name && b.Status.Phase == cellv1.RunCompleted && b.Labels[cellv1.LabelFormerTarget] == ""
			}) {
				return of, done, stopMove(a.Called()+" is paused and has no backup", "its data would not arrive on the new server", "Start "+a.Called()+", or remove it, then start the move again", nil)
			}
			continue
		}
		of++
		k := slices.IndexFunc(backups.Items, func(b cellv1.Backup) bool { return b.Spec.App == a.Name })
		if k < 0 {
			if err := m.Create(ctx, &cellv1.Backup{
				ObjectMeta: metav1.ObjectMeta{Name: a.Name + "-" + id, Labels: map[string]string{cellv1.LabelApp: a.Name, cellv1.LabelBatch: id}},
				Spec:       cellv1.BackupSpec{App: a.Name, Reason: "before the move to a new server"},
			}); client.IgnoreAlreadyExists(err) != nil {
				return 0, 0, err
			}
			continue
		}
		switch b := &backups.Items[k]; b.Status.Phase {
		case cellv1.RunCompleted:
			done++
		case cellv1.RunFailed:
			broken = append(broken, cmp.Or(a.Spec.Title, a.Name))
			raw = errors.Join(raw, fmt.Errorf("%s: %s", b.Name, b.Status.Message))
		}
	}
	if len(broken) > 0 {
		return of, done, stopMove("The backup of "+strings.Join(broken, ", ")+" did not work", "without it the data would not arrive on the new server",
			"Open its page and set it right, then start the move again", raw)
	}
	return of, done, nil
}

// moveMail is how the cell's own mail server stands while the cell moves.
type moveMail struct {
	server *appsv1.Deployment
	// holds: it keeps mailboxes, so they have to come along.
	holds bool
	// runs: a pod of it is there, busy: somebody else works on its store.
	runs, busy bool
}

func (m *MoveOut) mailServer(ctx context.Context, rd client.Reader) (moveMail, error) {
	var x moveMail
	var d appsv1.Deployment
	if err := rd.Get(ctx, system(cell.OwnMailApp), &d); err != nil {
		return x, client.IgnoreNotFound(err)
	}
	x.server = &d
	var own, status corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.OwnMail), &own); client.IgnoreNotFound(err) != nil {
		return x, err
	}
	// One that sleeps said itself that it holds no mail (E-797).
	x.holds = own.Data[cell.OwnMailAsleep] == "" && m.Uploads != nil
	var pods corev1.PodList
	if err := rd.List(ctx, &pods, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": cell.OwnMailApp}); err != nil {
		return x, err
	}
	x.runs = slices.ContainsFunc(pods.Items, func(p corev1.Pod) bool {
		return p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed
	})
	if err := rd.Get(ctx, system(cell.MailBackupStatus), &status); client.IgnoreNotFound(err) != nil {
		return x, err
	}
	st := cell.ReadMailBackup(status.Data)
	var changes cellv1.ChangeRequestList
	if err := rd.List(ctx, &changes); err != nil {
		return x, err
	}
	x.busy = st.Done.Before(st.Tried) || slices.ContainsFunc(changes.Items, func(c cellv1.ChangeRequest) bool {
		return c.Spec.App == cell.MailBackupKey && c.Status.Phase == cellv1.RunRunning
	})
	return x, nil
}

// stop stops the server for as long as the doors are shut. Other servers keep
// their mail and try again, as with any server that is away, and nobody's mail
// program writes into a mailbox that is saved already.
func (x moveMail) stop(ctx context.Context, c client.Client) error {
	if x.server == nil || x.server.Spec.Replicas != nil && *x.server.Spec.Replicas == 0 {
		return nil
	}
	return patchService(ctx, c, cell.OwnMailApp, `{"spec":{"replicas":0}}`)
}

// mail uploads the store of the mail server, which has stopped. It tells
// whether the target holds it.
func (m *MoveOut) mail(ctx context.Context, rd client.Reader, upload string) (bool, error) {
	var status corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.MailBackupStatus), &status); client.IgnoreNotFound(err) != nil {
		return false, err
	}
	st := cell.ReadMailBackup(status.Data)
	ours := upload != "" && st.Tried.UTC().Format(time.RFC3339) == upload
	switch {
	case st.Done.Before(st.Tried):
		return false, nil
	case ours && st.At.Equal(st.Tried) && st.Copy == st.Tried.UTC().Format(cell.MailCopyName):
		return true, nil // also where the target lets nobody clear older ones (E-1051)
	case ours:
		return false, stopMove("The mailboxes could not be saved", "without them the mail would not arrive on the new server", "Look at the Mail page, then start the move again",
			errors.New(cmp.Or(st.Error, "the newest copy is "+cmp.Or(st.Copy, "none"))))
	}
	target, err := loadTarget(ctx, rd)
	if err != nil {
		return false, err
	}
	if target == nil {
		return false, stopMove("The cell has no place for backups any more", "the new server starts from what lies there", "Set one under Backups, then start the move again", nil)
	}
	now := m.now().UTC().Truncate(time.Second)
	if err := m.patch(ctx, map[string]any{cell.MoveUpload: now.Format(time.RFC3339)}); err != nil {
		return false, err
	}
	return false, m.Uploads.upload(ctx, target, &status, st, now, now.Format(cell.MailCopyName))
}

// platform writes the settings and then the databases as they are now, and
// tells how many of these are saved.
func (m *MoveOut) platform(ctx context.Context, rd client.Reader, since time.Time) (done int, err error) {
	for _, db := range platformDatabases {
		b := &unstructured.Unstructured{}
		b.SetGroupVersionKind(gvkCNPGBackup)
		name := moveBackup + db.name
		err := rd.Get(ctx, system(name), b)
		switch {
		case apierrors.IsNotFound(err):
			// Before the databases: they take the note of it along.
			if err := m.Settings.SaveNow(ctx); err != nil {
				return 0, err
			}
			if err := m.Create(ctx, db.backup(name)); err != nil {
				return 0, err
			}
			continue
		case err != nil:
			return 0, err
		case b.GetCreationTimestamp().Time.Before(since.Truncate(time.Second)):
			// An earlier move left it.
			if err := m.Delete(ctx, b); client.IgnoreNotFound(err) != nil {
				return 0, err
			}
			continue
		}
		switch phase, _, _ := unstructured.NestedString(b.Object, "status", "phase"); phase {
		case "completed":
			lacks, err := m.lacks(ctx, rd, db, b)
			if err != nil {
				return 0, err
			}
			if lacks == "" {
				done++
			} else if m.now().Sub(b.GetCreationTimestamp().Time) > moveLogWait {
				return 0, stopMove("The accounts and settings could not be saved", "without them nobody could sign in on the new server", "Start the move again in a few minutes", errors.New(db.name+": "+lacks))
			}
		case "failed":
			why, _, _ := unstructured.NestedString(b.Object, "status", "error")
			return 0, stopMove("The accounts and settings could not be saved", "without them nobody could sign in on the new server", "Start the move again in a few minutes", errors.New(db.name+": "+why))
		}
	}
	return done, nil
}

// lacks tells what the storage lacks of the base backup b, "" for nothing: a
// new server needs the log from its beginning to its end, and nobody writes
// that any more once this cell has stopped (E-1906).
func (m *MoveOut) lacks(ctx context.Context, rd client.Reader, db platformDatabase, b *unstructured.Unstructured) (string, error) {
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	if err := rd.Get(ctx, system(db.name), cluster); err != nil {
		return "", err
	}
	t, err := loadTarget(ctx, rd)
	if err != nil {
		return "", err
	}
	if t == nil {
		return "the cell has no place for backups", nil
	}
	for _, k := range []string{"beginWal", "endWal"} {
		wal, _, _ := unstructured.NestedString(b.Object, "status", k)
		if len(wal) != 24 {
			return "the copy does not say its " + k, nil
		}
		// barman's place for it, with the ending of its compression.
		found, err := m.archiveOf(t, db.key()+".read").List(ctx, "postgres", serverName(cluster)+"/wals/"+wal[:16]+"/"+wal)
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(found, func(o s3.Object) bool {
			return o.Size > 0 && !strings.HasSuffix(o.Key, ".backup") && !strings.Contains(o.Key, ".backup.")
		}) {
			return wal + " is not in the archive", nil
		}
	}
	return "", nil
}

// stops orders the end of the cell with its data kept (E-1430), and opens the
// doors where it runs all the same: it did not stop, or somebody brought it
// back, who wants to stay.
func (m *MoveOut) stops(ctx context.Context, rd client.Reader, d map[string]string, since time.Time) error {
	var end corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.CellEnd), &end); err != nil {
		return err
	}
	if d[cell.MoveOf] == "" {
		raw, err := json.Marshal(map[string]any{"data": map[string]any{"mode": cell.EndKeepData, "by": d[cell.MoveBy], "at": m.now().UTC().Format(time.RFC3339), "due": nil, "failed": nil, "raw": nil, cell.EndBack: nil}})
		if err != nil {
			return err
		}
		if err := m.Patch(ctx, &end, client.RawPatch(types.MergePatchType, raw)); err != nil {
			return err
		}
		// Noted, so that it is ordered once.
		return m.patch(ctx, map[string]any{cell.MoveOf: "1", cell.MoveDone: "0"})
	}
	if why := end.Data["failed"]; why != "" {
		return m.note(ctx, map[string]any{cell.MoveFailed: "Everything is saved, but this server did not stop. It runs on, and what people do now stays here. Start the move again.", cell.MoveRaw: why + " " + end.Data["raw"]})
	}
	if end.Data[cell.EndBack] != "" {
		return m.note(ctx, nil)
	}
	// While the order stands, the server may still take it. One nobody took
	// ends as failed after half an hour (endCell).
	if end.Data["mode"] != "" || m.now().Sub(since) < moveStopWait {
		return nil
	}
	return m.note(ctx, nil)
}
