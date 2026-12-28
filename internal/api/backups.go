package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// --- backups ---------------------------------------------------------------

type backupView struct {
	Name        string     `json:"name"`
	App         string     `json:"app"`
	Reason      string     `json:"reason,omitempty" said:"mixed"`
	Phase       string     `json:"phase"`
	Message     string     `json:"message,omitempty" said:"platform"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt"`
	// Batch names the backup of several apps at once it is part of (E-401).
	Batch string `json:"batch,omitempty"`
	// Hooks are how the app's backup hooks went (E-402).
	Hooks []cellv1.HookResult `json:"hooks,omitempty"`
	// Keep: kept beyond the retention as asked; Kept: the target holds it
	// too (E-403).
	Keep         bool   `json:"keep,omitempty"`
	Kept         bool   `json:"kept,omitempty"`
	KeepMessage  string `json:"keepMessage,omitempty" said:"platform"`
	FormerTarget bool   `json:"formerTarget,omitempty"`
	// Holds are the parts of the app a completed backup has (E-501).
	Holds []string `json:"holds,omitempty"`
}

// labelBatch marks the backups started together by one request (E-401).
var labelBatch = cellv1.GroupVersion.Group + "/batch"

func viewBackup(b *cellv1.Backup) backupView {
	created := b.CreationTimestamp.Time
	if s := b.Status.StartedAt; s != nil && s.Time.Before(created) {
		created = s.Time // a kept backup the cell found in the target (E-403)
	}
	return backupView{Name: b.Name, App: b.Spec.App, Reason: b.Spec.Reason, Phase: string(b.Status.Phase), Holds: holds(&b.Status),
		Message: b.Status.Message, CreatedAt: created, CompletedAt: timePtr(b.Status.CompletedAt), Batch: b.Labels[labelBatch], Hooks: b.Status.Hooks,
		Keep: b.Spec.Keep, Kept: b.Kept(), KeepMessage: b.Status.KeepMessage, FormerTarget: b.Labels[cellv1.LabelFormerTarget] == "true"}
}

// holds names the parts of its app a completed backup has. Without the
// keys, a new cell may not open the rest (E-501).
func holds(b *cellv1.BackupStatus) []string {
	if b.Phase != cellv1.RunCompleted {
		return nil
	}
	var out []string
	for _, p := range []struct {
		name string
		has  bool
	}{{"files", len(b.Claims) > 0}, {"database", b.Database != nil || b.Dump != ""}, {"bucket", b.Bucket}, {"keys", b.Keys}} {
		if p.has {
			out = append(out, p.name)
		}
	}
	return out
}

// keepBackup keeps a completed backup beyond the retention until it is
// released (E-403); releaseBackup lets the retention take it again.
func (s *Server) keepBackup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.setKeep(w, r, c, true)
}

func (s *Server) releaseBackup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.setKeep(w, r, c, false)
}

func (s *Server) setKeep(w http.ResponseWriter, r *http.Request, c *Caller, keep bool) error {
	ctx := r.Context()
	var b cellv1.Backup
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: r.PathValue("name")}, &b); err != nil {
		if apierrors.IsNotFound(err) {
			return errorf(http.StatusNotFound, "This backup is not there any more | It was older than you keep them, or deleted. | Pick another night (listBackups) | raw: %q", r.PathValue("name"))
		}
		return err
	}
	app := b.Spec.App
	if err := agentApp(ctx, &app); err != nil {
		return err
	}
	if keep && !b.Spec.Keep {
		if b.Status.Phase != cellv1.RunCompleted {
			return errorf(http.StatusConflict, "This backup was not finished | It would be of no use later. | Keep another night, or back up now (createBackup) | raw: backup %s", b.Name)
		}
		if b.Labels[cellv1.LabelFormerTarget] == "true" {
			return errorf(http.StatusConflict, "This backup lies in the place you used before | The cell no longer reads or changes anything there. | Set that place again to use it (setBackupTarget) | raw: backup %s", b.Name)
		}
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: b.Spec.App}, &cellv1.App{}); apierrors.IsNotFound(err) {
			return errorf(http.StatusConflict, "%s was removed | Its backups stay as they are; none of them is deleted by itself. | Nothing to do here.", b.Spec.App)
		} else if err != nil {
			return err
		}
	}
	if b.Spec.Keep != keep {
		b.Spec.Keep = keep
		if err := s.Kube.Update(ctx, &b); err != nil {
			return err
		}
		affects(ctx, "backup/"+b.Name)
	}
	writeJSON(w, http.StatusOK, viewBackup(&b))
	return nil
}

// backupsOf returns the app's backups, newest first.
func (s *Server) backupsOf(ctx context.Context, app string) ([]backupView, error) {
	return s.backupsWhere(ctx, func(b *cellv1.Backup) bool { return b.Spec.App == app })
}

// backupsWhere returns the backups keep says yes to, newest first.
func (s *Server) backupsWhere(ctx context.Context, keep func(*cellv1.Backup) bool) ([]backupView, error) {
	var list cellv1.BackupList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	out := []backupView{}
	for i := range list.Items {
		if keep(&list.Items[i]) {
			out = append(out, viewBackup(&list.Items[i]))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// listAllBackups lists the backups of every app, or those of one batch
// (?batch=), newest first: the result per app of a backup of several apps
// at once (E-401). An agent on a task about an app reads that app's.
func (s *Server) listAllBackups(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), &only); err != nil {
		return err
	}
	batch := r.URL.Query().Get("batch")
	out, err := s.backupsWhere(r.Context(), func(b *cellv1.Backup) bool {
		return (only == "" || b.Spec.App == only) && (batch == "" || b.Labels[labelBatch] == batch)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, backupsFor(c, out))
	return nil
}

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	out, err := s.backupsOf(r.Context(), app.Name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, backupsFor(c, out))
	return nil
}

// backupsFor is out as c may read it: a viewer gets no messages
// (forViewer), of the backup, its keeping or its hooks.
func backupsFor(c *Caller, out []backupView) []backupView {
	if forViewer(c) {
		for i := range out {
			out[i].Message, out[i].KeepMessage = "", ""
			for j := range out[i].Hooks {
				out[i].Hooks[j].Message = ""
			}
		}
	}
	return out
}

// backupGap is an app without a working backup (E-263).
type backupGap struct {
	App      string     `json:"app"`
	State    string     `json:"state"`
	Schedule string     `json:"schedule"`
	LastCopy *time.Time `json:"lastCopy,omitempty"`
	FailedAt *time.Time `json:"failedAt,omitempty"`
	Message  string     `json:"message,omitempty" said:"platform"`
	Running  bool       `json:"running"`
}

// backupNew is the state of an app installed within the hour that has no
// copy yet: its first backup comes once it runs.
const backupNew = "new"

// listBackupGaps lists the apps without a working backup by the rule the
// health warnings use (E-262), whatever their schedule: no copy an hour
// after the install, the last backup failed, or the newest copy is older
// than the schedule allows or lacks the app's keys (E-501). Personal apps
// keep no backups (E-189).
func (s *Server) listBackupGaps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), &only); err != nil {
		return err
	}
	var apps cellv1.AppList
	var backups cellv1.BackupList
	if err := errors.Join(s.Kube.List(r.Context(), &apps), s.Kube.List(r.Context(), &backups)); err != nil {
		return err
	}
	now := s.now()
	out := []backupGap{}
	for i := range apps.Items {
		a := &apps.Items[i]
		if only != "" && a.Name != only || !a.Backed() || !a.DeletionTimestamp.IsZero() {
			continue
		}
		h := cellv1.BackupHealthOf(a, backups.Items, now)
		if h.State == cellv1.BackupOK && h.Last == nil && !a.Spec.Paused {
			// No gap to warn of, but not backed up either: whoever says
			// that everything is must know.
			h.State = backupNew
		}
		if h.State == cellv1.BackupOK {
			continue
		}
		g := backupGap{App: a.Name, State: h.State, Schedule: cmp.Or(a.Spec.Backup.Schedule, "daily"), Running: h.Running != nil}
		if h.Last != nil {
			g.LastCopy = &h.Last.Status.CompletedAt.Time
		}
		if h.State == cellv1.BackupFailed {
			g.FailedAt = &h.Ended.Status.CompletedAt.Time
			if !forViewer(c) {
				g.Message = h.Ended.Status.Message
			}
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].App < out[j].App })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// createBackup starts a backup at once: it changes nothing in the app, so
// it needs no approval. An admin, or an agent on a task about the app
// (E-265).
func (s *Server) createBackup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := agentApp(r.Context(), &name); err != nil {
		return err
	}
	app, err := s.app(r.Context(), name)
	if err != nil {
		return err
	}
	if app.Spec.Owner != "" {
		return errorf(http.StatusConflict, "Personal apps get no backups | %s belongs to one person, who tries it alone. | Make it a company app if its data matters.", app.Name)
	}
	if app.Spec.CopyOf != nil {
		return errorf(http.StatusConflict, "A copy gets no backups | %s is a copy of %s, made to try things on. | Back up the original instead.", app.Name, app.Spec.CopyOf.App)
	}
	if app.Spec.Paused {
		return pausedError(app)
	}
	b := &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{
			Name:   app.Name + "-" + s.now().UTC().Format("20060102-150405"),
			Labels: map[string]string{cellv1.LabelApp: app.Name},
		},
		Spec: cellv1.BackupSpec{App: app.Name, Reason: "manual, by " + cell.Who(c.Username)},
	}
	err = s.Kube.Create(r.Context(), b)
	if apierrors.IsAlreadyExists(err) {
		// One began in this very second, the cell's own after an install or
		// somebody else's: it is the backup of now that was asked for.
		err = s.Kube.Get(r.Context(), client.ObjectKeyFromObject(b), b)
	}
	if err != nil {
		return err
	}
	affects(r.Context(), "backup/"+b.Name)
	writeJSON(w, http.StatusCreated, viewBackup(b))
	return nil
}

type backupBatchRequest struct {
	// Apps to back up; none: every app.
	Apps []string `json:"apps"`
}

type skippedView struct {
	App    string `json:"app"`
	Reason string `json:"reason" said:"platform"`
}

type backupBatchView struct {
	Batch   string        `json:"batch"`
	Backups []backupView  `json:"backups"`
	Skipped []skippedView `json:"skipped"`
}

// createBackups starts a backup of every app, or of the apps named, at
// once (E-401): one Backup per app, all with the batch's label, each going
// its own way as a backup started by hand. An app the platform keeps no
// backups of is skipped with the reason. It changes nothing, so it needs no
// approval; an agent on a task about an app backs up only that app.
func (s *Server) createBackups(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req backupBatchRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	only := ""
	if err := agentApp(r.Context(), &only); err != nil {
		return err
	}
	if only != "" {
		for _, a := range req.Apps {
			if a != only {
				return errorf(http.StatusForbidden, "task %s is about app %s, not %s", taskOf(r.Context()).Name, only, a)
			}
		}
		req.Apps = []string{only}
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	byName := map[string]*cellv1.App{}
	names := []string{}
	for i := range apps.Items {
		a := &apps.Items[i]
		byName[a.Name] = a
		// Every app, but not the weekly restore test's copy (E-275).
		if len(req.Apps) == 0 && a.Labels[cellv1.LabelRestoreTest] == "" {
			names = append(names, a.Name)
		}
	}
	for _, n := range req.Apps {
		if byName[n] == nil {
			return errorf(http.StatusNotFound, "There is no such app | None here is called %q. It has another name, or was removed. | See what runs under Apps (listApps)", n)
		}
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	now := s.now().UTC().Format("20060102-150405")
	batch := "batch-" + now
	reason := fmt.Sprintf("manual, by %s, %s at once", cell.Who(c.Username), count(len(names), "app", "apps"))
	if len(req.Apps) == 0 {
		reason = "manual, by " + cell.Who(c.Username) + ", all apps at once"
	}
	out := backupBatchView{Batch: batch, Backups: []backupView{}, Skipped: []skippedView{}}
	for _, n := range names {
		a := byName[n]
		why := ""
		switch {
		case !a.DeletionTimestamp.IsZero():
			why = "it is being removed"
		case a.Spec.Owner != "":
			why = "it is personal: the platform keeps no backups of it"
		case a.Spec.CopyOf != nil:
			why = "it is a copy of " + a.Spec.CopyOf.App + " and reads its backups"
		case !a.HasData():
			why = "it keeps no data"
		case a.Spec.Paused:
			why = "it is paused: the backup its pause took holds all of its data"
		}
		if why != "" {
			out.Skipped = append(out.Skipped, skippedView{App: n, Reason: why})
			continue
		}
		b := &cellv1.Backup{
			ObjectMeta: metav1.ObjectMeta{Name: n + "-" + now, Labels: map[string]string{cellv1.LabelApp: n, labelBatch: batch}},
			Spec:       cellv1.BackupSpec{App: n, Reason: reason},
		}
		if err := s.Kube.Create(r.Context(), b); err != nil {
			if !apierrors.IsAlreadyExists(err) {
				return err
			}
			out.Skipped = append(out.Skipped, skippedView{App: n, Reason: "a backup of it started this second already"})
			continue
		}
		// Without an app the record says every app (E-1361).
		if len(req.Apps) > 0 {
			affects(r.Context(), "app/"+n)
		}
		affects(r.Context(), "backup/"+b.Name)
		out.Backups = append(out.Backups, viewBackup(b))
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}
