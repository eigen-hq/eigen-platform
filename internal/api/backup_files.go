package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// One file or folder back from a night (E-570, E-1032): what changed in an
// app's files from a backup to its newest, and one brought back as a change. File
// names are the app's content: admins only.

const (
	// filesShown is the most files a list holds; the operator's diff
	// prints one more, so the list says it is cut.
	filesShown = 2000
	// changesAsked: a request the operator has not started within this
	// is asked again.
	changesAsked = 10 * time.Minute
)

type changedFile struct {
	// Path is the file as the backup holds it: its volume, then its path
	// there; restoreApp takes it.
	Path string `json:"path"`
	// Shown is where the app's containers see it, or Path for a volume of
	// a chart.
	Shown  string `json:"shown"`
	Change string `json:"change"` // changed | deleted
}

type backupChanges struct {
	// State: newest (nothing newer to compare with), none (not looked at
	// yet), looking, listed, failed.
	State   string        `json:"state"`
	Backup  string        `json:"backup"`
	Since   *time.Time    `json:"since,omitempty"`
	To      string        `json:"to,omitempty"`
	Until   *time.Time    `json:"until,omitempty"`
	Files   []changedFile `json:"files"`
	Cut     bool          `json:"cut"`
	At      *time.Time    `json:"at,omitempty"`
	Message string        `json:"message,omitempty" said:"platform"`
}

// fileBackup is a backup one file can come back from, with its app and
// the newest backup of the app that can too.
func (s *Server) fileBackup(ctx context.Context, name string) (*cellv1.Backup, *cellv1.App, *cellv1.Backup, error) {
	var b cellv1.Backup
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &b); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil, nil, errorf(http.StatusNotFound, "This backup is not there any more | It was older than you keep them, or deleted. | Pick another night (listBackups) | raw: %q", name)
		}
		return nil, nil, nil, err
	}
	if err := fileBackupOK(&b); err != nil {
		return nil, nil, nil, err
	}
	if err := agentApp(ctx, &b.Spec.App); err != nil {
		return nil, nil, nil, err
	}
	app, err := s.app(ctx, b.Spec.App)
	if err != nil {
		return nil, nil, nil, err
	}
	// The names of its files are what its person talks to it about (E-506).
	if app.Spec.IsAssistant() {
		return nil, nil, nil, errorf(http.StatusForbidden, "This belongs to one person alone | %s is %s's own assistant, so nobody looks into its files. | Restore all of it instead (restoreApp)", app.Name, app.Spec.Owner)
	}
	var list cellv1.BackupList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, nil, nil, err
	}
	newest := &b
	for i := range list.Items {
		o := &list.Items[i]
		if o.Spec.App == b.Spec.App && fileBackupOK(o) == nil && o.Status.CompletedAt.After(newest.Status.CompletedAt.Time) {
			newest = o
		}
	}
	return &b, app, newest, nil
}

// fileBackupOK refuses a backup no file comes back from.
func fileBackupOK(b *cellv1.Backup) error {
	switch {
	case b.Status.Phase != cellv1.RunCompleted || b.Status.CompletedAt == nil:
		return errorf(http.StatusConflict, "This backup was not finished | So nothing can come back from it. | Pick another night. | raw: backup %s", b.Name)
	case b.Labels[cellv1.LabelFormerTarget] == "true":
		return errorf(http.StatusConflict, "This backup lies in the place you used before | The cell no longer reads anything there. | Set that place again to use it (setBackupTarget) | raw: backup %s", b.Name)
	case b.Status.VolumesSnapshot == "" || len(b.Status.Claims) == 0:
		return errorf(http.StatusConflict, "There are no single files in this backup | %[2]s keeps its data in a database. | Restore the whole app, or a copy of it next to the running one. | raw: backup %[1]s", b.Name, b.Spec.App)
	}
	return nil
}

// getBackupChanges tells what changed in the app's files from the backup
// to the app's newest, as far as the operator looked.
func (s *Server) getBackupChanges(w http.ResponseWriter, r *http.Request, c *Caller) error {
	b, app, newest, err := s.fileBackup(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	v, err := s.backupChanges(r.Context(), b, app, newest)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// lookBackupChanges asks the operator to look, unless it looks or looked
// at the same two backups.
func (s *Server) lookBackupChanges(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	b, app, newest, err := s.fileBackup(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	v, err := s.backupChanges(ctx, b, app, newest)
	if err != nil {
		return err
	}
	if v.State == "none" || v.State == "failed" {
		if b.Annotations == nil {
			b.Annotations = map[string]string{}
		}
		b.Annotations[cellv1.AnnotationChangesTo] = newest.Name
		b.Annotations[cellv1.AnnotationChangesAsked] = time.Now().UTC().Format(time.RFC3339)
		if err := s.Kube.Update(ctx, b); err != nil {
			return err
		}
		v = backupChanges{State: "looking", Backup: b.Name, Since: &b.Status.CompletedAt.Time, To: newest.Name, Until: &newest.Status.CompletedAt.Time, Files: []changedFile{}}
	}
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

func (s *Server) backupChanges(ctx context.Context, b *cellv1.Backup, app *cellv1.App, newest *cellv1.Backup) (backupChanges, error) {
	v := backupChanges{State: "none", Backup: b.Name, Since: &b.Status.CompletedAt.Time, Files: []changedFile{}}
	if newest.Name == b.Name {
		v.State = "newest"
		return v, nil
	}
	v.To, v.Until = newest.Name, &newest.Status.CompletedAt.Time
	var pods corev1.PodList
	if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+app.Name), client.MatchingLabels{cellv1.LabelChangesOf: string(b.UID)}); err != nil {
		return v, err
	}
	var pod *corev1.Pod
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Annotations[cellv1.AnnotationChangesTo] == newest.Name && (pod == nil || p.CreationTimestamp.After(pod.CreationTimestamp.Time)) {
			pod = p
		}
	}
	if pod == nil {
		asked, err := time.Parse(time.RFC3339, b.Annotations[cellv1.AnnotationChangesAsked])
		if err == nil && b.Annotations[cellv1.AnnotationChangesTo] == newest.Name && time.Since(asked) < changesAsked {
			v.State = "looking"
		}
		return v, nil
	}
	switch pod.Status.Phase {
	case corev1.PodSucceeded, corev1.PodFailed:
	default:
		v.State = "looking"
		return v, nil
	}
	stream, err := s.Pods.Pods(pod.Namespace).GetLogs(pod.Name, &corev1.PodLogOptions{LimitBytes: new(int64(4 << 20))}).Stream(ctx)
	if err != nil {
		return v, err
	}
	defer func() { _ = stream.Close() }()
	at := pod.CreationTimestamp.UTC()
	v.At = &at
	if pod.Status.Phase == corev1.PodFailed {
		tail, _ := io.ReadAll(stream)
		lines := strings.Split(strings.TrimSpace(string(tail)), "\n")
		v.State, v.Message = "failed", "The backups could not be compared: "+lines[len(lines)-1]
		return v, nil
	}
	files, cut, whole, err := readDiff(stream, b.Status.Claims, app.Spec.MountOf)
	if err != nil {
		return v, err
	}
	if !whole {
		v.State, v.Message = "failed", "The backups could not be compared: the list of files did not arrive in full."
		return v, nil
	}
	v.State, v.Files, v.Cut = "listed", files, cut
	return v, nil
}

// readDiff reads what the operator's restic diff printed: the files of
// claims that were removed or whose content or type changed, directories
// and the snapshot's own folders left out, each where the app sees it. cut:
// there are more than it takes; whole: the list was read to its end, or cut.
func readDiff(r io.Reader, claims []string, mount func(string) string) (out []changedFile, cut, whole bool, err error) {
	out = []changedFile{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if sc.Text() == cellv1.ChangesEnd {
			whole = true
			break
		}
		var line struct {
			Type     string `json:"message_type"`
			Path     string `json:"path"`
			Modifier string `json:"modifier"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil || line.Type != "change" || strings.HasSuffix(line.Path, "/") {
			continue
		}
		claim, rel, ok := strings.Cut(strings.TrimPrefix(line.Path, "/data/"), "/")
		if !ok || rel == "" || !slices.Contains(claims, claim) || !strings.ContainsAny(line.Modifier, "-MT") || strings.Contains(line.Modifier, "+") {
			continue
		}
		if len(out) == filesShown {
			cut, whole = true, true
			break
		}
		f := changedFile{Path: claim + "/" + rel, Shown: claim + "/" + rel, Change: "changed"}
		if m := mount(claim); m != "" {
			f.Shown = m + "/" + rel
		}
		if strings.Contains(line.Modifier, "-") {
			f.Change = "deleted"
		}
		out = append(out, f)
	}
	return out, cut, whole, sc.Err()
}

// filePath checks a file of backup b as listed, or a folder on the way to
// one with a slash at its end: under one of its volumes, without .. or the
// restore's own folder.
func filePath(b *cellv1.Backup, p string) error {
	name := strings.TrimSuffix(p, "/")
	claim, rel, _ := strings.Cut(name, "/")
	bad := path.Clean(name) != name || rel == "" || len(p) > 1000 || strings.IndexFunc(p, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 ||
		slices.Contains(strings.Split(p, "/"), "..") || strings.HasPrefix(rel, ".cell-restore-")
	if bad {
		return errorf(http.StatusBadRequest, "path %q: a file as getBackupChanges lists it, its volume and then its path there, or a folder on that way with a / at its end, without ..", p)
	}
	if !slices.Contains(b.Status.Claims, claim) {
		return errorf(http.StatusBadRequest, "This file is not in this backup | The backup does not cover the place where it lies. | Choose another backup. | raw: %q, backup %s has no volume %s, only %s", p, b.Name, claim, strings.Join(b.Status.Claims, ", "))
	}
	return nil
}
