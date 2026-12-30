package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The way of a whole cell to a new server (E-1862): the new one starts from
// this one's backups, with the same accounts, keys and address, so nothing may
// be written here after the last of them. Every app is backed up while
// everyone works, which takes long; then the doors shut, what changed since
// follows, which is short, then the platform's own data, and the cell stops
// with all its data kept. Whatever goes wrong on the way opens the doors
// again, and the cell goes on as if nobody had asked.

const (
	// moveMailWait is how long the mail server has to put mail of others off.
	moveMailWait = 5 * time.Minute
	// moveDrain is how long a request that is under way has once the doors shut.
	moveDrain = 20 * time.Second
	// moveCopyIn is when the mail server writes its last copy: it starts once
	// more before, as it reads the hour then.
	moveCopyIn = 2 * time.Minute
	// moveStopWait is how long the server has to stop. A cell that runs later
	// than that was brought back, or did not stop.
	moveStopWait = 10 * time.Minute
	moveTick     = 5 * time.Second
	moveBackup   = "move-"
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
	// Mail is the cell's own mail server; nil without one.
	Mail interface {
		CopyNext(ctx context.Context, at time.Time) error
	}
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
	since, _ := time.Parse(time.RFC3339, d[cell.MoveSince])
	next, of, done := "", 0, 0
	var err error
	switch d[cell.MoveStep] {
	case "":
		next = cell.MoveApps
	case cell.MoveApps:
		if of, done, err = m.apps(ctx, rd, d[cell.MoveAt], "a"); err == nil && of == done {
			next = cell.MoveDoors
		}
	case cell.MoveDoors:
		quiet, _ := time.Parse(time.RFC3339, d[cell.MoveQuiet])
		switch {
		case d[cell.MoveMail] != "" && m.now().Sub(quiet) >= moveDrain:
			next = cell.MoveRest
		case d[cell.MoveMail] == "" && m.now().Sub(quiet) > moveMailWait:
			err = stopMove("The mail server still takes mail", "what arrives now would stay behind here", "Look at the Mail page, then start the move again", nil)
		}
	case cell.MoveRest:
		if of, done, err = m.apps(ctx, rd, d[cell.MoveAt], "b"); err != nil {
			break
		}
		if d[cell.MoveMail] == cell.MoveMailWaits {
			of++
			var ok bool
			if ok, err = m.mail(ctx, rd, d[cell.MoveUpload], since); ok {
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
		return m.begin(ctx, d, next)
	case strconv.Itoa(of) != d[cell.MoveOf] || strconv.Itoa(done) != d[cell.MoveDone]:
		return m.patch(ctx, map[string]any{cell.MoveOf: strconv.Itoa(of), cell.MoveDone: strconv.Itoa(done)})
	}
	return nil
}

// begin goes on to the next step.
func (m *MoveOut) begin(ctx context.Context, d map[string]string, step string) error {
	now := m.now().UTC().Format(time.RFC3339)
	set := map[string]any{cell.MoveStep: step, cell.MoveSince: now, cell.MoveDone: nil, cell.MoveOf: nil, cell.MoveUpload: nil, cell.MoveFailed: nil, cell.MoveRaw: nil}
	if step == cell.MoveDoors {
		set[cell.MoveQuiet] = now
	}
	ctrl.Log.Info("the move to a new server goes on", "step", step)
	return m.patch(ctx, set)
}

// note ends the order: the doors open, and the API has mail taken again.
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
			continue // the backup its pause took holds all of its data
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

// mail has the mail server write a copy now and uploads it. It tells whether
// the target holds it.
func (m *MoveOut) mail(ctx context.Context, rd client.Reader, upload string, since time.Time) (bool, error) {
	if m.Mail == nil || m.Uploads == nil {
		return true, nil
	}
	var status corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.MailBackupStatus), &status); client.IgnoreNotFound(err) != nil {
		return false, err
	}
	st := cell.ReadMailBackup(status.Data)
	ours := upload != "" && st.Tried.UTC().Format(time.RFC3339) == upload
	switch {
	case st.Done.Before(st.Tried):
		return false, nil // it runs, this one or tonight's
	case ours && st.Error != "":
		return false, stopMove("The mailboxes could not be saved", "without them the mail would not arrive on the new server", "Look at the Mail page, then start the move again", errors.New(st.Error))
	case ours:
		copied, ok := cell.MailCopyTime(st.Copy)
		if !ok || copied.Before(since) {
			return false, stopMove("The mailboxes could not be saved", "the mail server wrote no new copy of them", "Start the move again", fmt.Errorf("newest copy %q, asked for one since %s", st.Copy, since.UTC().Format(time.RFC3339)))
		}
		return true, nil
	}
	target, err := loadTarget(ctx, rd)
	if err != nil {
		return false, err
	}
	if target == nil {
		return false, stopMove("The cell has no place for backups any more", "the new server starts from what lies there", "Set one under Backups, then start the move again", nil)
	}
	now := m.now()
	at := now.UTC().Truncate(time.Minute).Add(moveCopyIn + time.Minute)
	if err := m.Mail.CopyNext(ctx, at); err != nil {
		return false, err
	}
	// It reads the hour when it starts.
	if err := patchService(ctx, m.Client, cell.OwnMailApp, fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"cell.internal/copy-at":%q}}}}}`, at.Format(time.RFC3339))); err != nil {
		return false, err
	}
	if err := m.patch(ctx, map[string]any{cell.MoveUpload: now.UTC().Format(time.RFC3339)}); err != nil {
		return false, err
	}
	return false, m.Uploads.upload(ctx, target, &status, st, now, at.Format(cell.MailCopyName))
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
			done++
		case "failed":
			why, _, _ := unstructured.NestedString(b.Object, "status", "error")
			return 0, stopMove("The accounts and settings could not be saved", "without them nobody could sign in on the new server", "Start the move again in a few minutes", errors.New(db.name+": "+why))
		}
	}
	return done, nil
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
		raw, err := json.Marshal(map[string]any{"data": map[string]any{"mode": cell.EndKeepData, "by": d[cell.MoveBy], "at": m.now().UTC().Format(time.RFC3339), "due": nil, "failed": nil, "raw": nil}})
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
	if m.now().Sub(since) < moveStopWait {
		return nil
	}
	return m.note(ctx, nil)
}
