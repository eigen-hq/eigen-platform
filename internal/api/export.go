package api

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/s3"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Move out with all data (E-507): an export is everything of the cell in
// open formats, in exports/<folder> beside the cell's folder in its backup
// target. The operator writes each app's part; the API writes the cell's
// own parts, then export.json, which marks it complete, and README.md.

// The cell's own parts of an export, in the order they are written.
var exportParts = []string{"manifests", "people", "groups", "settings", "knowledge", "mail"}

// exportEveryKey in ConfigMap cell.BackupSettings is how often an export
// starts by itself: "" (never), "month" or "quarter".
const exportEveryKey = "exportEvery"

// scheduledKept is how many exports the schedule made stay; older ones go.
const scheduledKept = 4

// MailArchive reads and writes people's mail (E-507, E-508); implemented
// by *stalwart.Client.
type MailArchive interface {
	// AppsPortOpen tells whether a new server is past its first setup.
	AppsPortOpen(ctx context.Context) bool
	AccountID(ctx context.Context, name string) (string, error)
	Folders(ctx context.Context, accountID string) ([]stalwart.Folder, error)
	EachMessage(ctx context.Context, accountID, folderID string, fn func(m stalwart.Message, raw []byte) error) error
	EnsureFolder(ctx context.Context, accountID, path, role string) (string, error)
	// Held counts what a folder holds, so no import adds a message twice.
	Held(ctx context.Context, accountID, folderID string) (map[stalwart.MessageKey]int, error)
	Import(ctx context.Context, accountID, folderID string, m stalwart.Message, raw []byte) error
}

// exportsStore reaches the exports folder through the backup gateway with
// the key the operator hands the API.
func (s *Server) exportsStore(ctx context.Context) (*s3.Client, error) {
	var sec corev1.Secret
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ExportsKeySecret}, &sec)
	if apierrors.IsNotFound(err) {
		return nil, errorf(http.StatusConflict, "There is no place for backups yet | An export is written there, beside them. | Choose where backups go (setBackupTarget)")
	}
	if err != nil {
		return nil, err
	}
	return &s3.Client{URL: cmp.Or(s.ExportsURL, cell.GatewayURL), Region: cell.GatewayRegion,
		KeyID: string(sec.Data["accessKeyId"]), Secret: string(sec.Data["secretAccessKey"]), HTTP: s3.Idle(exportStall)}, nil
}

// The cell's own parts of an export end when their copy to the backup
// target made no progress for exportStall, and after exportPartLimit in
// all (E-520).
const (
	exportStall     = 10 * time.Minute
	exportPartLimit = 12 * time.Hour
)

type exportView struct {
	Name      string               `json:"name"`
	Folder    string               `json:"folder"`
	Phase     string               `json:"phase"`
	Message   string               `json:"message,omitempty" said:"platform"`
	Reason    string               `json:"reason,omitempty" said:"mixed"`
	By        string               `json:"by,omitempty"`
	Scheduled bool                 `json:"scheduled"`
	Started   *time.Time           `json:"started,omitempty"`
	Completed *time.Time           `json:"completed,omitempty"`
	Apps      []cellv1.ExportedApp `json:"apps"`
	Parts     []cellv1.ExportPart  `json:"parts"`
	Left      []cellv1.ExportLeft  `json:"left"`
	Bytes     int64                `json:"bytes"`
}

func viewExport(ex *cellv1.Export) exportView {
	v := exportView{Name: ex.Name, Folder: ex.Spec.Folder, Phase: string(ex.Status.Phase), Message: ex.Status.Message, Reason: ex.Spec.Reason,
		By: ex.Spec.By, Scheduled: ex.Spec.Reason == health.ScheduledExport, Apps: ex.Status.Apps, Parts: ex.Status.Parts, Left: ex.Status.Left}
	if v.Phase == "" {
		v.Phase = string(cellv1.RunPending)
	}
	if t := ex.Status.StartedAt; t != nil {
		v.Started = &t.Time
	}
	if t := ex.Status.CompletedAt; t != nil {
		v.Completed = &t.Time
	}
	for _, a := range ex.Status.Apps {
		v.Bytes += a.Bytes + a.DatabaseBytes + a.BucketBytes
	}
	for _, p := range ex.Status.Parts {
		v.Bytes += p.Bytes
	}
	for _, l := range []*[]cellv1.ExportedApp{&v.Apps} {
		if *l == nil {
			*l = []cellv1.ExportedApp{}
		}
	}
	if v.Parts == nil {
		v.Parts = []cellv1.ExportPart{}
	}
	if v.Left == nil {
		v.Left = []cellv1.ExportLeft{}
	}
	return v
}

// foundExport is a complete export in the target's exports folder that no
// Export of this cell names: another cell's, or an earlier installation's.
type foundExport struct {
	Folder    string    `json:"folder"`
	Cell      string    `json:"cell"`
	Completed time.Time `json:"completed"`
	Apps      int       `json:"apps"`
	People    int64     `json:"people"`
	Mailboxes int64     `json:"mailboxes"`
	Bytes     int64     `json:"bytes"`
}

type exportsView struct {
	Target struct {
		Configured bool   `json:"configured"`
		Where      string `json:"where,omitempty"`
	} `json:"target"`
	// Every is how often an export starts by itself: "", "month", "quarter".
	Every   string        `json:"every"`
	Exports []exportView  `json:"exports"`
	Found   []foundExport `json:"found"`
	// Leftovers are folders in exports/ that hold no export.json and that
	// no export of this cell names (E-520).
	Leftovers []leftoverExport `json:"leftovers"`
	// FoundError says why the target's exports could not be read.
	FoundError string `json:"foundError,omitempty" said:"platform"`
}

// leftoverExport is a folder an export left without its export.json: one
// deleted halfway, one that never finished, or another cell's still being
// written. Only an admin who knows deletes it.
type leftoverExport struct {
	Folder string `json:"folder"`
	// State is why no cell brings it in: "unfinished", "old" (from an early
	// release), "newer" (this cell must update first) or "unreadable".
	State string `json:"state"`
	Why   string `json:"why" said:"platform"`
	// Cell and Completed are whose it is and from when, where it says so.
	Cell      string     `json:"cell,omitempty"`
	Completed *time.Time `json:"completed,omitempty"`
}

// noExport is the failure of a folder that holds no finished export.
func noExport(folder string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "export-missing", Msg: "This export is not there",
		Detail: "Its folder " + folder + " was deleted, or the export never finished.",
		Next:   []Step{{Text: "Make a new export", Operation: "createExport"}}}
}

func exportRunning(folder string) *Error {
	return &Error{Status: http.StatusConflict, Code: "export-running", Msg: "An export is still being written",
		Detail: "Only one runs at a time, so each is complete in itself.", Next: []Step{{Text: "Wait until it is done; its progress shows under Backups.", Operation: "listExports"}}, Raw: "folder " + folder}
}

// exportRefused is the failure of an export this cell cannot bring in, x as
// far as it could be read.
func exportRefused(folder string, x *cell.ExportIndex, err error) *Error {
	made := "It"
	if x != nil && !x.Completed.IsZero() {
		made = "It is from " + x.Completed.UTC().Format("2 January 2006") + " and"
	}
	again := Step{Text: "On the server it came from, open Backups and press Export everything. The new export shows up here by itself."}
	files := Step{Text: "Only need the files? Download it: it holds everything except those keys.", Operation: "downloadExport"}
	switch newer := (format.Newer{}); {
	case errors.Is(err, cell.ErrOldExport):
		return &Error{Status: http.StatusConflict, Code: "export-too-old", Msg: "This export is too old to bring in",
			Detail: made + " was made by an early version of the platform, which did not save the apps' keys yet. Without its key, an app cannot open its own data.",
			Next:   []Step{again, files}, Raw: "folder " + folder}
	case errors.As(err, &newer):
		return &Error{Status: http.StatusConflict, Code: "export-too-new", Msg: "Update this cell first, then bring the export in",
			Detail: made + " was made by a newer version of the platform than this cell runs, so parts of it are unknown here.",
			Next:   []Step{{Text: "Update this cell, then look inside the export again."}}, Raw: fmt.Sprintf("folder %s, format %d; this cell reads up to %d", folder, newer.Format, format.Current)}
	case errors.Is(err, cell.ErrUnfinishedExport):
		return &Error{Status: http.StatusConflict, Code: "export-unfinished", Msg: "This export was never finished",
			Detail: "Parts of it are missing, so it would bring in only half of the company's data.", Next: []Step{again}, Raw: "folder " + folder}
	}
	return &Error{Status: http.StatusConflict, Code: "export-unreadable", Msg: "This export is damaged",
		Detail: "The file that lists what it holds cannot be read.", Next: []Step{again}, Raw: fmt.Sprintf("folder %s: %v", folder, err)}
}

func (s *Server) listExports(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	t, err := s.backupTarget(ctx)
	if err != nil {
		return err
	}
	v := exportsView{Exports: []exportView{}, Found: []foundExport{}, Leftovers: []leftoverExport{}}
	v.Target.Configured, v.Target.Where = t.Configured, t.Where
	if v.Every, err = s.exportEvery(ctx); err != nil {
		return err
	}
	var list cellv1.ExportList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	slices.SortFunc(list.Items, func(a, b cellv1.Export) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	mine := map[string]bool{}
	for i := range list.Items {
		v.Exports = append(v.Exports, viewExport(&list.Items[i]))
		mine[list.Items[i].Spec.Folder] = true
	}
	if t.Configured {
		found, left, err := s.foundExports(ctx, mine)
		if err != nil {
			v.FoundError = err.Error()
		}
		v.Found = append(v.Found, found...)
		v.Leftovers = append(v.Leftovers, left...)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// foundExports reads the complete exports in the target that the cell
// has no Export of, newest first, at most 20, and the folders without an
// export.json of a complete one.
func (s *Server) foundExports(ctx context.Context, mine map[string]bool) ([]foundExport, []leftoverExport, error) {
	st, err := s.exportsStore(ctx)
	if err != nil {
		return nil, nil, err
	}
	folders, err := st.Buckets(ctx)
	if err != nil {
		return nil, nil, err
	}
	var out []foundExport
	var left []leftoverExport
	for _, f := range folders {
		if mine[f] || !cell.ValidExportFolder(f) {
			continue
		}
		x, err := readIndex(ctx, st, f)
		if errors.Is(err, s3.ErrNotFound) {
			left = append(left, leftoverExport{Folder: f, State: "unfinished", Why: "It was never finished or was deleted halfway, or another cell is writing it right now."})
			continue
		}
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				if x == nil {
					return nil, nil, err // the target did not answer: that says nothing about the export
				}
				e = exportRefused(f, x, err)
			}
			l := leftoverExport{Folder: f, State: map[string]string{"export-too-old": "old", "export-too-new": "newer", "export-unfinished": "unfinished"}[e.Code], Why: e.Detail}
			l.State = cmp.Or(l.State, "unreadable")
			if x != nil && !x.Completed.IsZero() {
				l.Cell, l.Completed = x.Cell, &x.Completed
			}
			left = append(left, l)
			continue
		}
		e := foundExport{Folder: f, Cell: x.Cell, Completed: x.Completed, Apps: len(x.Apps)}
		for _, a := range x.Apps {
			e.Bytes += a.Bytes + a.DatabaseBytes + a.BucketBytes
		}
		for _, p := range x.Parts {
			e.Bytes += p.Bytes
			switch p.Name {
			case "people":
				e.People = p.Count
			case "mail":
				e.Mailboxes = p.Count
			}
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b foundExport) int { return b.Completed.Compare(a.Completed) })
	slices.SortFunc(left, func(a, b leftoverExport) int { return strings.Compare(a.Folder, b.Folder) })
	return out[:min(len(out), 20)], left, nil
}

func readIndex(ctx context.Context, st *s3.Client, folder string) (*cell.ExportIndex, error) {
	raw, err := st.ReadAll(ctx, folder, "export.json", 16<<20)
	if err != nil {
		return nil, err
	}
	x, err := cell.ReadExportIndex(raw)
	if x == nil {
		return nil, exportRefused(folder, nil, err)
	}
	return x, err
}

func (s *Server) exportEvery(ctx context.Context) (string, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupSettings}, &cm)
	return cm.Data[exportEveryKey], client.IgnoreNotFound(err)
}

// checkEvery refuses an export schedule the cell does not run.
func checkEvery(every string) error {
	if every != "" && every != "month" && every != "quarter" {
		return errorf(http.StatusBadRequest, `every: "", "month" or "quarter"`)
	}
	return nil
}

func (s *Server) setExportSchedule(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Every string `json:"every"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := checkEvery(req.Every); err != nil {
		return err
	}
	if req.Every != "" {
		if t, err := s.backupTarget(r.Context()); err != nil {
			return err
		} else if !t.Configured {
			return errorf(http.StatusConflict, "There is no place for backups yet | An export is written there, beside them. | Choose where backups go (setBackupTarget)")
		}
	}
	patch, err := json.Marshal(map[string]any{"data": map[string]string{exportEveryKey: req.Every}})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupSettings}}
	if err := s.Kube.Patch(r.Context(), cm, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, req)
	return nil
}

// startExport starts an export of everything, unless one runs. final is
// the one a move or a leave goes on from: mail from outside waits at its
// senders from here on (E-630).
func (s *Server) startExport(ctx context.Context, by, reason string, final bool) (*cellv1.Export, error) {
	if t, err := s.backupTarget(ctx); err != nil {
		return nil, err
	} else if !t.Configured {
		return nil, errorf(http.StatusConflict, "There is no place for backups yet | An export is written there, beside them. | Choose where backups go (setBackupTarget)")
	}
	var list cellv1.ExportList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	for _, ex := range list.Items {
		if p := ex.Status.Phase; p != cellv1.RunCompleted && p != cellv1.RunFailed {
			return nil, exportRunning(ex.Spec.Folder)
		}
	}
	paused := false
	if final {
		var err error
		if paused, err = s.pauseMail(ctx); err != nil {
			return nil, err
		}
	}
	now := s.now()
	ex := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "export-" + now.UTC().Format("20060102t150405")},
		Spec: cellv1.ExportSpec{Folder: cell.ExportFolder(s.Domain, now), Reason: reason, By: by}}
	if err := s.Kube.Create(ctx, ex); err != nil {
		if paused {
			if err := s.endPause(ctx); err != nil {
				s.log().Error("mail pause", "error", err)
			}
		}
		if apierrors.IsAlreadyExists(err) {
			return nil, errorf(http.StatusConflict, "An export just started | Only one runs at a time. | Wait until it is done; it shows here.")
		}
		return nil, err
	}
	return ex, nil
}

func (s *Server) createExport(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Final bool `json:"final"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(r, &req); err != nil {
			return err
		}
	}
	// A browser that leaves now must not leave the mail paused alone.
	ex, err := s.startExport(context.WithoutCancel(r.Context()), c.Username, "by "+cell.Who(c.Username), req.Final)
	if err != nil {
		return err
	}
	affects(r.Context(), "export/"+ex.Spec.Folder)
	writeJSON(w, http.StatusCreated, viewExport(ex))
	return nil
}

// exportOf is the cell's Export of the folder, nil if none.
func (s *Server) exportOf(ctx context.Context, folder string) (*cellv1.Export, error) {
	var list cellv1.ExportList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	for i := range list.Items {
		if list.Items[i].Spec.Folder == folder {
			return &list.Items[i], nil
		}
	}
	return nil, nil
}

func (s *Server) getExport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ex, err := s.exportOf(r.Context(), r.PathValue("folder"))
	if err != nil {
		return err
	}
	if ex == nil {
		return errorf(http.StatusNotFound, "This export is not there any more | It was deleted, or belongs to another cell. | Make a new one (createExport) | raw: folder %s", r.PathValue("folder"))
	}
	writeJSON(w, http.StatusOK, viewExport(ex))
	return nil
}

// finishedExport is where the finished export folder lies. Any downloads,
// also one of a release no cell brings in any more: whoever wants their
// files gets them. export.json is the last file an export writes.
func (s *Server) finishedExport(ctx context.Context, folder string) (*s3.Client, error) {
	if !cell.ValidExportFolder(folder) {
		return nil, errorf(http.StatusBadRequest, "There is no such export | It may be deleted already. | Load the page again. | raw: %q", folder)
	}
	st, err := s.exportsStore(ctx)
	if err != nil {
		return nil, err
	}
	switch _, err := st.ReadAll(ctx, folder, "export.json", 16<<20); {
	case errors.Is(err, s3.ErrNotFound):
		return nil, noExport(folder)
	case err != nil:
		return nil, upstream(http.StatusBadGateway, err, "The place your backups go to did not hand over this export")
	}
	return st, nil
}

// downloadExport streams an export from the target as one zip: nothing of
// it is kept on the cell's disks.
func (s *Server) downloadExport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	folder := r.PathValue("folder")
	st, err := s.finishedExport(r.Context(), folder)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+folder+`.zip"`)
	w.WriteHeader(http.StatusOK)
	// The answer starts at once, and each page of the listing goes into the
	// zip as it comes: a folder of many files lists for minutes.
	if err := http.NewResponseController(w).Flush(); err != nil {
		s.log().Warn("export download cut off", "folder", folder, "error", err)
		return nil
	}
	zw := zip.NewWriter(w)
	files := 0
	err = st.Each(r.Context(), folder, "", func(o s3.Object) error {
		files++
		return copyToZip(r.Context(), zw, st, folder, o)
	})
	actionDetail(r.Context(), count(files, "file", "files"))
	if err == nil {
		err = zw.Close()
	}
	if err != nil {
		// The status went out: the cut-off zip tells the browser.
		s.log().Warn("export download cut off", "folder", folder, "error", err)
	}
	return nil
}

func copyToZip(ctx context.Context, zw *zip.Writer, st *s3.Client, folder string, o s3.Object) error {
	body, _, err := st.Get(ctx, folder, o.Key)
	if err != nil {
		return fmt.Errorf("%s: %w", o.Key, err)
	}
	defer func() { _ = body.Close() }()
	h := &zip.FileHeader{Name: folder + "/" + o.Key, Method: zip.Deflate, Modified: time.Now()}
	if compressed(o.Key) {
		h.Method = zip.Store
	}
	f, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, body)
	return err
}

// compressed tells by its name whether a file is packed already.
func compressed(name string) bool {
	switch strings.ToLower(name[strings.LastIndex(name, ".")+1:]) {
	case "zip", "gz", "tgz", "xz", "zst", "bz2", "7z", "jpg", "jpeg", "png", "gif", "webp", "mp4", "mov", "mp3", "m4a", "pdf", "docx", "xlsx", "pptx", "odt", "ods":
		return true
	}
	return false
}

func (s *Server) deleteExport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	folder := r.PathValue("folder")
	if !cell.ValidExportFolder(folder) {
		return errorf(http.StatusBadRequest, "There is no such export | It may be deleted already. | Load the page again. | raw: %q", folder)
	}
	ex, err := s.exportOf(r.Context(), folder)
	if err != nil {
		return err
	}
	if ex != nil && ex.Status.Phase != cellv1.RunCompleted && ex.Status.Phase != cellv1.RunFailed {
		return exportRunning(folder)
	}
	st, err := s.exportsStore(r.Context())
	if err != nil {
		return err
	}
	if run, _, err := s.moveNow(r.Context()); err != nil {
		return err
	} else if run != nil && run.Ended == nil && run.Folder == folder {
		return errorf(http.StatusConflict, "This export is being brought in right now | Deleting it would stop the move halfway. | Wait until everything is in. | raw: folder %s", folder)
	}
	affects(r.Context(), "export/"+folder)
	if ex != nil {
		if err := client.IgnoreNotFound(s.Kube.Delete(r.Context(), ex)); err != nil {
			return err
		}
	}
	// Many files take a while: the folder goes after the answer.
	go func(ctx context.Context) {
		if err := removeFolder(ctx, st, folder); err != nil {
			s.log().Warn("removing an export", "folder", folder, "error", err)
		}
	}(context.WithoutCancel(r.Context()))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// removeFolder deletes an export's files, export.json first, so a folder
// half gone is never taken for complete.
func removeFolder(ctx context.Context, st *s3.Client, folder string) error {
	if err := st.Delete(ctx, folder, "export.json"); err != nil {
		return err
	}
	objects, err := st.List(ctx, folder, "")
	if err != nil {
		return err
	}
	for _, o := range objects {
		if err := st.Delete(ctx, folder, o.Key); err != nil {
			return err
		}
	}
	return st.Delete(ctx, folder, "")
}

// keepExports writes the cell's parts of each running export and ends it
// once the operator wrote the apps', starts scheduled ones and lets the
// oldest scheduled ones go.
func (s *Server) keepExports(ctx context.Context) error {
	var list cellv1.ExportList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	running := false
	for i := range list.Items {
		ex := &list.Items[i]
		if ex.Status.Phase == cellv1.RunCompleted || ex.Status.Phase == cellv1.RunFailed {
			continue
		}
		running = true
		if err := s.writeExport(ctx, ex); err != nil {
			return fmt.Errorf("export %s: %w", ex.Spec.Folder, err)
		}
	}
	if running {
		return nil
	}
	return s.scheduleExports(ctx, list.Items)
}

// scheduleExports starts an export when the schedule says so and removes
// the scheduled ones exportsDue names.
func (s *Server) scheduleExports(ctx context.Context, all []cellv1.Export) error {
	every, err := s.exportEvery(ctx)
	if err != nil || every == "" {
		return err
	}
	months := 1
	if every == "quarter" {
		months = 3
	}
	start, gone := exportsDue(all, months, s.now())
	if start {
		if _, err := s.startExport(ctx, "", health.ScheduledExport, false); err != nil {
			var e *Error
			if errors.As(err, &e) {
				return nil // no target now: the screen says so
			}
			return err
		}
		return nil
	}
	if len(gone) == 0 {
		return nil
	}
	st, err := s.exportsStore(ctx)
	if err != nil {
		return nil
	}
	for _, ex := range gone {
		if err := removeFolder(ctx, st, ex.Spec.Folder); err != nil {
			return err
		}
		if err := client.IgnoreNotFound(s.Kube.Delete(ctx, &ex)); err != nil {
			return err
		}
	}
	return nil
}

// exportsDue tells whether a scheduled export of all starts now, and which go:
// the complete ones beyond the newest scheduledKept, and the failed ones that a
// newer complete one replaces. One that failed is tried again the next day,
// health.ExportTries times, then with the next period: it holds nearly
// everything, so more of them would only fill the backup target.
func exportsDue(all []cellv1.Export, months int, now time.Time) (start bool, gone []cellv1.Export) {
	failed, complete := health.ScheduledExports(all)
	next := time.Time{}
	switch {
	case len(failed) >= health.ExportTries:
		next = failed[0].CreationTimestamp.AddDate(0, months, 0)
	case len(failed) > 0:
		next = failed[0].CreationTimestamp.AddDate(0, 0, 1)
	case len(complete) > 0:
		next = complete[0].CreationTimestamp.AddDate(0, months, 0)
	}
	gone = append(gone, failed[min(len(failed), health.ExportTries):]...)
	gone = append(gone, complete[min(len(complete), scheduledKept):]...)
	for _, ex := range all {
		if ex.Spec.Reason == health.ScheduledExport && ex.Status.Phase == cellv1.RunFailed && len(complete) > 0 && !ex.CreationTimestamp.After(complete[0].CreationTimestamp.Time) {
			gone = append(gone, ex)
		}
	}
	return !now.Before(next), gone
}

// patchStatus writes the API's fields of an export's status.
func (s *Server) patchStatus(ctx context.Context, ex *cellv1.Export, change func(st *cellv1.ExportStatus)) error {
	before := ex.DeepCopy()
	change(&ex.Status)
	return s.Kube.Status().Patch(ctx, ex, client.MergeFrom(before))
}

// writeExport writes what is due of an export: the cell's parts, then, once
// the operator wrote every app's, export.json and README.md.
func (s *Server) writeExport(ctx context.Context, ex *cellv1.Export) error {
	if ex.Status.Phase == "" || ex.Status.Phase == cellv1.RunPending {
		if err := s.patchStatus(ctx, ex, func(st *cellv1.ExportStatus) {
			st.Phase, st.Message, st.StartedAt = cellv1.RunRunning, "copying", &metav1.Time{Time: s.now()}
		}); err != nil {
			return err
		}
	}
	st, err := s.exportsStore(ctx)
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			// The operator hands the key within 5 minutes of a new target.
			if s.now().Sub(ex.CreationTimestamp.Time) < 6*time.Minute {
				return nil
			}
			return s.patchStatus(ctx, ex, func(st *cellv1.ExportStatus) {
				st.Phase, st.Message, st.CompletedAt = cellv1.RunFailed, e.Error(), &metav1.Time{Time: s.now()}
			})
		}
		return err
	}
	folder := ex.Spec.Folder
	if err := st.MakeBucket(ctx, folder); err != nil {
		return err
	}
	// The folder exists in the target once it holds a file.
	if err := st.PutBytes(ctx, folder, "README.md", []byte("This export is still being written. It is complete once export.json is here.\n")); err != nil {
		return err
	}
	for _, name := range exportParts {
		if slices.ContainsFunc(ex.Status.Parts, func(p cellv1.ExportPart) bool {
			return p.Name == name && (p.Phase == cellv1.RunCompleted || p.Phase == cellv1.RunFailed)
		}) {
			continue
		}
		part := s.writePart(ctx, st, ex, name)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.patchStatus(ctx, ex, func(st *cellv1.ExportStatus) {
			st.Parts = append(slices.DeleteFunc(st.Parts, func(p cellv1.ExportPart) bool { return p.Name == name }), part)
		}); err != nil {
			return err
		}
	}
	if !ex.Status.AppsDone {
		return nil
	}
	return s.endExport(ctx, st, ex)
}

// writePart writes one of the cell's parts; its failure is its own.
func (s *Server) writePart(ctx context.Context, st *s3.Client, ex *cellv1.Export, name string) cellv1.ExportPart {
	p := cellv1.ExportPart{Name: name, Phase: cellv1.RunCompleted}
	var err error
	start := s.now()
	ctx, cancel := context.WithTimeout(ctx, exportPartLimit)
	defer cancel()
	w := &partWriter{ctx: ctx, st: st, folder: ex.Spec.Folder, part: &p}
	switch name {
	case "manifests":
		err = s.exportManifests(w)
	case "people":
		err = s.exportPeople(w)
	case "groups":
		err = s.exportGroups(w)
	case "settings":
		err = s.exportSettings(w)
	case "knowledge":
		err = s.exportKnowledge(w)
	case "mail":
		err = s.exportMail(w)
	}
	if err != nil {
		p.Phase, p.Message = cellv1.RunFailed, partFailure(name, s.now().Sub(start), err)
	}
	return p
}

// partFailure says why a part of the cell's own failed; one that reached a
// time limit says which (E-520).
func partFailure(name string, after time.Duration, err error) string {
	why := ""
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		why = "the copy to the backup target made no progress for " + cell.Took(exportStall)
	case errors.Is(err, context.DeadlineExceeded):
		why = "it ran longer than its limit of " + cell.Took(exportPartLimit)
	default:
		return err.Error()
	}
	f := cell.TimedOut("The export of the "+name, after, why, "The rest of the export goes on without it", "Export again, or ask Ops")
	f.Raw = err.Error()
	return f.String()
}

// partWriter writes the files of one part and counts their bytes.
type partWriter struct {
	ctx    context.Context
	st     *s3.Client
	folder string
	part   *cellv1.ExportPart
}

func (w *partWriter) put(key string, r io.Reader) error {
	n, err := w.st.Put(w.ctx, w.folder, key, r)
	w.part.Bytes += n
	return err
}

func (w *partWriter) bytes(key string, b []byte) error { return w.put(key, bytes.NewReader(b)) }

func (w *partWriter) json(key string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return w.bytes(key, append(b, '\n'))
}

func (w *partWriter) csv(key string, rows [][]string) error {
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	if err := cw.WriteAll(rows); err != nil {
		return err
	}
	return w.bytes(key, b.Bytes())
}

// exportManifests writes each app as any cell installs it.
func (s *Server) exportManifests(w *partWriter) error {
	var apps cellv1.AppList
	if err := s.Kube.List(w.ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if !cell.Exported(&a) {
			continue
		}
		raw, err := cell.AppManifest(&a)
		if err != nil {
			return err
		}
		if err := w.bytes("apps/"+a.Name+"/app.yaml", raw); err != nil {
			return err
		}
		w.part.Count++
	}
	return nil
}

// exportPerson is a person in people.json.
type exportPerson struct {
	Username string   `json:"username"`
	Name     string   `json:"name"`
	Email    string   `json:"email,omitempty"`
	Groups   []string `json:"groups"`
	Admin    bool     `json:"admin"`
	Locked   bool     `json:"locked"`
	// Machine is an account agents sign in with.
	Machine bool `json:"machine,omitempty"`
	// Apps are the ones someone from outside was let in to by name (E-939).
	Apps []string `json:"apps,omitempty"`
	// ID is the account's id on the cell it came from, which entries of
	// the knowledge name.
	ID string `json:"id"`
}

// exportGroup is a group in groups.json.
type exportGroup struct {
	Name    string   `json:"name"`
	Title   string   `json:"title,omitempty"`
	Members []string `json:"members"`
	Kind    string   `json:"kind,omitempty"`
	Parent  string   `json:"parent,omitempty"`
	// App is the app whose single people it holds (E-1137).
	App string `json:"app,omitempty"`
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (s *Server) exportPeople(w *partWriter) error {
	users, err := s.Identity.ListUsers(w.ctx)
	if err != nil {
		return err
	}
	people := []exportPerson{}
	rows := [][]string{{"username", "name", "email", "groups", "admin", "locked"}}
	for _, u := range users {
		// The host's support account belongs to the host, not the company
		// (E-616).
		if u.Removed != nil || u.Support != nil || slices.Contains(u.Groups, GroupSupport) {
			continue
		}
		// An address that follows their mailbox comes back with it (E-785).
		if u.AtMailbox {
			u.Email = ""
		}
		p := exportPerson{Username: u.Username, Name: u.Name, Email: u.Email, Groups: u.Groups, Admin: slices.Contains(u.Groups, cell.AdminGroup),
			Locked: !u.Active, Machine: u.Machine, ID: u.UID}
		if p.Groups == nil {
			p.Groups = []string{}
		}
		if isGuest(u.Groups) {
			if p.Apps, err = s.Identity.GuestApps(w.ctx, u.Username); err != nil {
				return err
			}
		}
		people = append(people, p)
		if !u.Machine {
			rows = append(rows, []string{u.Username, u.Name, u.Email, strings.Join(u.Groups, "; "), yes(p.Admin), yes(p.Locked)})
			w.part.Count++
		}
	}
	if err := w.csv("people/people.csv", rows); err != nil {
		return err
	}
	return w.json("people/people.json", people)
}

func (s *Server) exportGroups(w *partWriter) error {
	groups, err := s.Identity.ListGroups(w.ctx)
	if err != nil {
		return err
	}
	groups = slices.DeleteFunc(groups, func(g keycloak.Group) bool { return g.Name == GroupSupport })
	rows := [][]string{{"group", "called", "kind", "part of", "members"}}
	for i, g := range groups {
		if groups[i].Members == nil {
			groups[i].Members = []string{}
		}
		rows = append(rows, []string{g.Name, g.Title, g.Kind, g.Parent, strings.Join(g.Members, "; ")})
	}
	w.part.Count = int64(len(groups))
	if err := w.csv("people/groups.csv", rows); err != nil {
		return err
	}
	out := make([]exportGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, exportGroup(g))
	}
	return w.json("people/groups.json", out)
}

// exportSettingsFile is settings/settings.json.
type exportSettingsFile struct {
	Backups     BackupSettings        `json:"backups"`
	Updates     cell.UpdateWindow     `json:"updates"`
	LoginPolicy *keycloak.LoginPolicy `json:"loginPolicy,omitempty"`
	// MailDomain is the domain of people's addresses on the own mail
	// server, "" without one.
	MailDomain string `json:"mailDomain,omitempty"`
	// Every is how often an export started by itself.
	Every string `json:"exportEvery,omitempty"`
	// Rounds is how often an agent makes its round (E-891).
	Rounds string `json:"rounds,omitempty"`
}

func (s *Server) exportSettings(w *partWriter) error {
	var f exportSettingsFile
	var err error
	if f.Backups.RetentionDays, f.Backups.KeepCopies, err = cell.Retention(w.ctx, s.Kube); err != nil {
		return err
	}
	if f.Updates, err = cell.ReadUpdateWindow(w.ctx, s.Kube); err != nil {
		return err
	}
	if f.Rounds, err = cell.ReadRounds(w.ctx, s.Kube); err != nil {
		return err
	}
	if p, err := s.Identity.LoginPolicy(w.ctx); err == nil {
		f.LoginPolicy = &p
	} else {
		return err
	}
	if o, err := s.ownMail(w.ctx); err != nil {
		return err
	} else if o != nil {
		f.MailDomain = o.domain
	}
	if f.Every, err = s.exportEvery(w.ctx); err != nil {
		return err
	}
	w.part.Count = 5
	return w.json("settings/settings.json", f)
}

// exportEntry is an entry of the knowledge in entries.json.
type exportEntry struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	Body     string    `json:"body,omitempty"`
	Ref      string    `json:"ref,omitempty"`
	App      string    `json:"app,omitempty"`
	Owner    string    `json:"owner"`
	OwnerID  string    `json:"ownerId"`
	Readers  []string  `json:"readers"`
	ReviewBy string    `json:"reviewBy,omitempty"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	File     string    `json:"file"`
}

var notInName = regexp.MustCompile(`[^a-z0-9]+`)

// exportKnowledge writes what people and agents shared, each entry as
// Markdown with who owns it and who reads it on top. What apps wrote comes
// again from the apps; the guide comes with the release.
func (s *Server) exportKnowledge(w *partWriter) error {
	if s.ContextIndex == nil {
		w.part.Message = "the cell keeps no knowledge"
		return nil
	}
	users, err := s.Identity.ListUsers(w.ctx)
	if err != nil {
		return err
	}
	entries := []exportEntry{}
	for _, u := range users {
		list, err := s.ContextIndex.ContextEntries(w.ctx, store.ContextQuery{User: u.UID, Owners: []string{u.UID}, Limit: 1000000})
		if err != nil {
			return err
		}
		for _, e := range list {
			if e.ExternalID != "" {
				continue
			}
			slug := strings.Trim(notInName.ReplaceAllString(strings.ToLower(e.Title), "-"), "-")
			if len(slug) > 60 {
				slug = strings.Trim(slug[:60], "-")
			}
			file := fmt.Sprintf("knowledge/%d-%s.md", e.ID, cmp.Or(slug, "entry"))
			x := exportEntry{ID: e.ID, Title: e.Title, Body: e.Body, Ref: e.Ref, App: e.App, Owner: e.Owner, OwnerID: e.OwnerID,
				Readers: e.Readers, ReviewBy: e.ReviewBy, Created: e.CreatedAt, Updated: e.UpdatedAt, File: file}
			if x.Readers == nil {
				x.Readers = []string{}
			}
			var md strings.Builder
			fmt.Fprintf(&md, "---\ntitle: %q\nowner: %s\nreaders: [%s]\n", e.Title, e.Owner, strings.Join(x.Readers, ", "))
			if e.App != "" {
				fmt.Fprintf(&md, "app: %s\n", e.App)
			}
			if e.Ref != "" {
				fmt.Fprintf(&md, "link: %s\n", e.Ref)
			}
			fmt.Fprintf(&md, "created: %s\nupdated: %s\n---\n\n# %s\n\n%s\n", e.CreatedAt.UTC().Format(time.RFC3339), e.UpdatedAt.UTC().Format(time.RFC3339), e.Title, e.Body)
			if err := w.bytes(file, []byte(md.String())); err != nil {
				return err
			}
			entries = append(entries, x)
		}
	}
	w.part.Count = int64(len(entries))
	return w.json("knowledge/entries.json", entries)
}

// folderFile makes a folder's path a file name every system takes.
var notInFile = regexp.MustCompile(`[\\:*?"<>|\x00-\x1f]`)

func folderFile(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		p = strings.TrimSpace(notInFile.ReplaceAllString(p, "_"))
		if p == "" || p == "." || p == ".." {
			p = "_"
		}
		parts[i] = p
	}
	return strings.Join(parts, "/") + ".mbox"
}

// exportMail writes every person's mailbox, a folder as an mbox, and
// mail/mailboxes.json with what each holds.
func (s *Server) exportMail(w *partWriter) error {
	o, err := s.ownMail(w.ctx)
	if err != nil {
		return err
	}
	archive, ok := s.Mailboxes.(MailArchive)
	if o == nil || s.Mailboxes == nil || !ok {
		w.part.Message = "the cell runs no mail server of its own: the mail stays with the mail provider"
		return w.json("mail/mailboxes.json", []cell.ExportMailbox{})
	}
	if !o.paused.IsZero() {
		// What comes after this read stays behind: the server must still
		// put mail off (E-630).
		if err := s.mailPutsOff(w.ctx); err != nil {
			return fmt.Errorf("mail from outside must wait at its senders while a final export reads the mailboxes: %w", err)
		}
	}
	boxes, err := s.Mailboxes.List(w.ctx)
	if err != nil {
		return err
	}
	out := []cell.ExportMailbox{}
	for _, b := range boxes {
		account, err := archive.AccountID(w.ctx, b.Name)
		if err != nil {
			return fmt.Errorf("mailbox %s: %w", b.Name, err)
		}
		folders, err := archive.Folders(w.ctx, account)
		if err != nil {
			return fmt.Errorf("mailbox %s: %w", b.Name, err)
		}
		mb := cell.ExportMailbox{Username: b.Name, Folders: []cell.ExportMailFolder{}}
		for _, f := range folders {
			if f.Total == 0 {
				continue
			}
			ef := cell.ExportMailFolder{Name: f.Path, File: folderFile(f.Path), Role: f.Role}
			pr, pw := io.Pipe()
			go func() {
				pw.CloseWithError(archive.EachMessage(w.ctx, account, f.ID, func(m stalwart.Message, raw []byte) error {
					ef.Messages++
					return stalwart.WriteMbox(pw, m, raw)
				}))
			}()
			n, err := w.st.Put(w.ctx, w.folder, "mail/"+b.Name+"/"+ef.File, pr)
			_ = pr.CloseWithError(err)
			if err != nil {
				return fmt.Errorf("mailbox %s, folder %s: %w", b.Name, f.Path, err)
			}
			ef.Bytes = n
			w.part.Bytes += n
			mb.Folders, mb.Messages, mb.Bytes = append(mb.Folders, ef), mb.Messages+ef.Messages, mb.Bytes+n
		}
		out = append(out, mb)
		w.part.Count++
		w.part.Messages += mb.Messages
	}
	return w.json("mail/mailboxes.json", out)
}

// endExport writes export.json and README.md once every part is written,
// after a check that each app's part is in the target.
func (s *Server) endExport(ctx context.Context, st *s3.Client, ex *cellv1.Export) error {
	left, err := s.exportLeft(ctx)
	if err != nil {
		return err
	}
	objects, err := st.List(ctx, ex.Spec.Folder, "")
	if err != nil {
		return err
	}
	have, files := map[string]bool{}, map[string]int64{}
	for _, o := range objects {
		have[o.Key] = true
		if parts := strings.SplitN(o.Key, "/", 4); len(parts) == 4 && parts[2] == "files" {
			files[parts[1]]++
		}
	}
	var failed []string
	apps := slices.Clone(ex.Status.Apps)
	for i, a := range apps {
		if a.Phase == cellv1.RunCompleted {
			// The names in a sealed part are encrypted too: it has to hold as
			// many files as were copied, and each volume's owners beside them.
			if a.Seal != "" && files[a.Name] < a.Files+int64(len(a.Volumes)) {
				apps[i].Phase, apps[i].Message = cellv1.RunFailed, "not all of its files are in the backup target"
			}
			for _, v := range a.Volumes {
				if a.Seal == "" && !have["apps/"+a.Name+"/files/"+v+".owners"] {
					apps[i].Phase, apps[i].Message = cellv1.RunFailed, "volume "+v+" is not in the backup target"
				}
			}
			if a.Database != "" && !have["apps/"+a.Name+"/database/"+a.Name+".sql"] {
				apps[i].Phase, apps[i].Message = cellv1.RunFailed, "the database dump is not in the backup target"
			}
			if !have["apps/"+a.Name+"/app.yaml"] {
				apps[i].Phase, apps[i].Message = cellv1.RunFailed, "how it is set up is not in the backup target"
			}
		}
		if apps[i].Phase != cellv1.RunCompleted {
			failed = append(failed, a.Name)
		}
	}
	for _, p := range ex.Status.Parts {
		if p.Phase != cellv1.RunCompleted {
			failed = append(failed, p.Name)
		}
	}
	now := s.now()
	x := cell.ExportIndex{Format: format.Current, Cell: s.Domain, Folder: ex.Spec.Folder, By: ex.Spec.By,
		Completed: now, Complete: len(failed) == 0, Apps: apps, Parts: ex.Status.Parts, Left: left}
	if t := ex.Status.StartedAt; t != nil {
		x.Started = t.Time
	}
	w := &partWriter{ctx: ctx, st: st, folder: ex.Spec.Folder, part: &cellv1.ExportPart{}}
	if err := w.bytes("README.md", []byte(exportReadme(&x, ex.Spec.Folder))); err != nil {
		return err
	}
	// Last: a folder with export.json is complete.
	if x.Complete {
		if err := w.json("export.json", x); err != nil {
			return err
		}
	}
	phase, msg := cellv1.RunCompleted, "complete"
	if !x.Complete {
		phase, msg = cellv1.RunFailed, "not complete: "+strings.Join(failed, ", ")+" failed; the rest is in the folder"
	}
	return s.patchStatus(ctx, ex, func(st *cellv1.ExportStatus) {
		st.Phase, st.Message, st.CompletedAt, st.Left, st.Apps = phase, msg, &metav1.Time{Time: now}, left, apps
	})
}

// assistantsLeft is what does not go along of people's assistants, with an
// export or a move from the backups (E-1669).
var assistantsLeft = cellv1.ExportLeft{What: "The sign-ins of people's assistants", Why: "each works as its person, and what it signed in to, connected or installed on its computer stays here with that",
	Todo: "On the new cell, each person signs it in again under Your assistant and connects their tools once more. It still knows every conversation and all it learned"}

// exportLeft is what did not move, with what to do: worked out from the
// cell, not a fixed list.
func (s *Server) exportLeft(ctx context.Context) ([]cellv1.ExportLeft, error) {
	left := []cellv1.ExportLeft{
		{What: "Every person's password and connected phone", Why: "nothing that signs in leaves a cell",
			Todo: "On the new cell, press Send the invites: each person sets a new password and connects their phone again"},
		{What: "The backup target and the backup key", Why: "they belong to where this cell keeps its backups",
			Todo: "Keep this cell's emergency sheet: its backup key opens the old backups and people's assistants in this export. Install the new cell with the same backup target to bring this export in; its backups then start anew"},
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	var personal, built, domains []string
	assistants := false
	for _, a := range apps.Items {
		switch {
		case a.Spec.CopyOf != nil || !a.DeletionTimestamp.IsZero():
		case a.Spec.IsAssistant():
			assistants = true
		case a.Spec.Owner != "":
			personal = append(personal, a.Name+" ("+a.Spec.Owner+")")
		case builtHere(&a):
			built = append(built, a.Name)
		}
		if cell.Exported(&a) {
			domains = append(domains, a.Spec.Access.Domains()...)
		}
	}
	if len(built) > 0 {
		left = append(left, cellv1.ExportLeft{What: "The programs of " + strings.Join(built, ", "), Why: "they were built in this cell; their data and settings are in the export",
			Todo: "On the new cell, deploy each again from its source under the same name. Its data stays in the export"})
	}
	if len(personal) > 0 {
		left = append(left, cellv1.ExportLeft{What: "Personal apps: " + strings.Join(personal, ", "), Why: "each belongs to its person, who tries it alone",
			Todo: "Each person installs theirs again on the new cell"})
	}
	if assistants {
		left = append(left, assistantsLeft)
	}
	if o, err := s.ownMail(ctx); err != nil {
		return nil, err
	} else if o != nil {
		domains = append(domains, o.domain)
		left = append(left, cellv1.ExportLeft{What: "App passwords of mail programs", Why: "they are passwords",
			Todo: "Each person makes new ones under their account on the new cell"})
	}
	if cm, err := s.systemConfig(ctx, cell.ConfigName); err != nil {
		return nil, err
	} else if cm != nil && cm.Data["wildcard"] == "true" {
		left = append(left, cellv1.ExportLeft{What: "The address " + cm.Data["domain"], Why: "it is a name from the naming service, which this cell's server holds",
			Todo: "To keep it, download names.env under Move to a new server and copy it to /etc/cell/names.env on the new one before you install there; otherwise the new cell gets a name of its own"})
	}
	if len(domains) > 0 {
		slices.Sort(domains)
		left = append(left, cellv1.ExportLeft{What: "DNS records of " + strings.Join(slices.Compact(domains), ", "),
			Why: "they point at this cell's address", Todo: "Point them at the new cell: its Mail page and each app's page show every record"})
	}
	// The providers as the operator shows them, without their keys.
	var models corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, &models); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	var view cell.ModelsView
	if raw := models.Data[cell.ModelsStatusKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &view); err != nil {
			return nil, fmt.Errorf("%s: %w", cell.ModelsStatus, err)
		}
	}
	var providers []string
	for _, p := range view.Providers {
		providers = append(providers, p.Name)
	}
	if len(providers) > 0 {
		left = append(left, cellv1.ExportLeft{What: "The keys of your model providers (" + strings.Join(providers, ", ") + ")", Why: "they belong to your accounts there, and the cell never reads them back",
			Todo: "Enter them again under AI on the new cell"})
	}
	if m, err := s.Identity.GetMail(ctx); err == nil && m != nil && m.Host != "" {
		left = append(left, cellv1.ExportLeft{What: "The login of the mail server that sends the cell's mail (" + m.Host + ")", Why: "it is a password",
			Todo: "Enter it again under Mail on the new cell"})
	}
	return left, nil
}

// exportReadme is README.md: what is where, in plain words.
func exportReadme(x *cell.ExportIndex, folder string) string {
	var b strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	p("# Everything of %s, taken out on %s\n\n", x.Cell, x.Completed.UTC().Format("January 2, 2006 at 15:04 UTC"))
	p("This folder holds everything the company had in its cell: each app with its files, its database and its stored objects, the mailboxes, the people and groups, the knowledge and the settings. Every part is in a format that opens without our software.\n\n")
	p("**This folder is not encrypted.** Whoever can read it reads your company's data. Keep it where only you can reach it.\n\n")
	if !x.Complete {
		p("**This export is not complete.** Some parts failed; see the end of this file.\n\n")
	}
	p("## What is where\n\n")
	p("- `apps/<app>/` holds one app each:\n")
	p("  - `app.yaml`: the app as a cell installs it (its program, version, address and settings).\n")
	p("  - `kubernetes.yaml`: how the app ran, in plain Kubernetes: its programs at their exact versions, their settings, ports and where its files were. It runs the app without this platform: any Kubernetes applies it (`kubectl apply -f`), and `podman kube play` runs it on one machine. Make its Secrets from `keys/` first (`kubectl create secret generic <name> --from-file=keys/<name>/`), put its files into the volumes of the same name, and load its database into a database at the address its settings name. What it took from the cell (sign-in, mail, the models) points at the cell's addresses: give it others there.\n")
	p("  - `files/<volume>/`: the app's files as they are, folder by folder. `<volume>.owners` beside it lists each file's owner and rights (`uid gid mode path`). A link is a small file ending in `.rclonelink` that names its target.\n")
	p("  - `database/<app>.sql`: the app's database as plain SQL. PostgreSQL loads it with `psql -f`, MariaDB and MySQL with `mysql <`.\n")
	p("  - `bucket/`: the files the app kept in its object storage.\n")
	p("  - `keys/<name>/<key>`: the passwords and keys the cell made for the app, such as its database password and the key it encrypts with, and what people entered for it. A new cell puts them back, so the app opens its data there. Whoever has them can open the app's data.\n")
	if slices.ContainsFunc(x.Apps, func(a cellv1.ExportedApp) bool { return a.Seal != "" }) {
		p("  - People's assistants are the exception: what they hold is encrypted, with the names of their files, because it is between each person and their assistant. A new cell opens it with the backup key of this one, which is on its emergency sheet.\n")
	}
	p("- `people/people.csv` and `people/groups.csv`: everyone with their address, groups and role, and every group with its members. Any spreadsheet opens them. The `.json` files beside them hold the same for programs.\n")
	p("- `mail/<person>/<folder>.mbox`: each person's mail, one file per folder. Apple Mail opens it with File, Import Mailboxes; Thunderbird with the ImportExportTools NG add-on.\n")
	p("- `knowledge/`: what people and agents shared, one Markdown file each, with who owns and who reads it on top.\n")
	p("- `settings/settings.json`: how long backups stay, when updates run, the sign-in rules and the mail domain.\n")
	p("- `export.json`: the same list for programs, with every part's size. It is written last: a folder without it is not complete.\n\n")
	p("## Apps\n\n| App | Files | Database | Object storage | State |\n|---|---|---|---|---|\n")
	for _, a := range x.Apps {
		db := "none"
		if a.Database != "" {
			db = a.Database + ", " + inwords.Size(a.DatabaseBytes)
		}
		bucket := "none"
		if a.Bucket {
			bucket = fmt.Sprintf("%s, %s", count(int(a.BucketObjects), "file", "files"), inwords.Size(a.BucketBytes))
		}
		state := "complete"
		if a.Phase != cellv1.RunCompleted {
			state = "failed: " + a.Message
		}
		p("| %s | %s, %s | %s | %s | %s |\n", cmp.Or(a.Title, a.Name), count(int(a.Files), "file", "files"), inwords.Size(a.Bytes), db, bucket, state)
	}
	p("\n## The rest\n\n")
	for _, part := range x.Parts {
		state := ""
		if part.Phase != cellv1.RunCompleted {
			state = " (failed: " + part.Message + ")"
		} else if part.Message != "" {
			state = " (" + part.Message + ")"
		}
		p("- %s: %s%s\n", part.Name, partCount(part), state)
	}
	if len(x.Left) > 0 {
		p("\n## What did not move\n\n")
		for _, l := range x.Left {
			p("- **%s**: %s. What to do: %s.\n", l.What, l.Why, l.Todo)
		}
	}
	p("\n## Bring it up on another cell\n\n")
	p("1. Install a cell (`curl -fsSL %s | bash`) and give it the same backup target (`CELL_BACKUP_S3_*`). It finds this folder under `exports/`.\n", cell.InstallerURL)
	p("2. In its console open Backups, Restore something, Everything, Move or bring a cell here, find Bring a cell here, and pick `%s`.\n", folder)
	if slices.ContainsFunc(x.Apps, func(a cellv1.ExportedApp) bool { return a.Seal != "" }) {
		p("   Enter the backup key of this cell where it asks for it: people's assistants come along with it.\n")
	}
	p("3. If you downloaded this folder as a zip, unpack it and put it back under `exports/` of the new cell's backup target first, for example with `rclone copy ./%s <target>:<bucket>/exports/%s`.\n", folder, folder)
	return b.String()
}

func partCount(p cellv1.ExportPart) string {
	switch p.Name {
	case "mail":
		return fmt.Sprintf("%s, %s, %s", count(int(p.Count), "mailbox", "mailboxes"), count(int(p.Messages), "message", "messages"), inwords.Size(p.Bytes))
	case "people":
		return count(int(p.Count), "person", "people")
	case "groups":
		return count(int(p.Count), "group", "groups")
	case "knowledge":
		return count(int(p.Count), "entry", "entries")
	case "manifests":
		return count(int(p.Count), "app", "apps")
	}
	return inwords.Size(p.Bytes)
}
