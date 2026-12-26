package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The backup target is no app, so it is set without a ChangeRequest: the
// operator first checks that it can write to it (like createJoin, a call of
// an admin with an immediate effect). cell.TargetRequest checks the values.

func (s *Server) getBackupTarget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := s.backupTarget(r.Context())
	if err != nil {
		return err
	}
	for i := range t.Places {
		if since := t.Places[i].LateSince(time.Now()); !since.IsZero() {
			t.Places[i].Late = &since
		}
	}
	// Viewers see where backups go and whether the check passed (E-63).
	// Nor do agents see the key's ID: it goes to the model (E-202).
	if forViewer(c) || c.Role == RoleAgent {
		t.AccessKey = ""
		for i := range t.Places {
			t.Places[i].AccessKey = ""
		}
	}
	if forViewer(c) {
		t.User = ""
		for _, c := range []*cell.BackupCheck{t.Check, t.Recheck, t.PlaceCheck} {
			if c != nil {
				c.Message = ""
			}
		}
		for i := range t.Places {
			if p := t.Places[i].Copy; p != nil {
				p.Message = ""
			}
		}
	}
	if !forViewer(c) {
		if t.Sheet, err = s.sheetOf(r.Context(), t); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

// backupTarget reads what the operator tells about the target. Until it
// told anything, the cell has none.
func (s *Server) backupTarget(ctx context.Context) (cell.BackupTarget, error) {
	var t cell.BackupTarget
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus}, &cm)
	if apierrors.IsNotFound(err) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal([]byte(cm.Data[cell.BackupTargetStatusKey]), &t); err != nil {
		return t, fmt.Errorf("backup target status: %w", err)
	}
	return t, nil
}

// setBackupTarget asks the operator to check a new target and use it if
// the check passes. One check at a time: the request has a fixed name.
func (s *Server) setBackupTarget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var q cell.TargetRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	extra := map[string]string{}
	if err := s.ownBucket(r.Context(), &q, extra); err != nil {
		return err
	}
	if err := q.Check(); err != nil {
		return unfit(err)
	}
	return s.askTarget(w, r, c, q, extra)
}

// ownBucket names a bucket when the request names none: the check makes it, so
// nobody has to know what a bucket is (E-1327).
func (s *Server) ownBucket(ctx context.Context, q *cell.TargetRequest, extra map[string]string) error {
	if q.Bucket != "" || q.Type != "" && q.Type != cell.TargetS3 {
		return nil
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	q.Bucket, extra[cell.BucketMakeKey] = cell.NewBucket(cfg.Domain), "true"
	return nil
}

// BackupPlaceRequest is a place for a copy of the backups (E-565): an S3
// bucket, with a title for people.
type BackupPlaceRequest struct {
	Title          string `json:"title,omitempty"`
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region,omitempty"`
	Bucket         string `json:"bucket,omitempty"`
	AccessKey      string `json:"accessKey"`
	SecretKey      string `json:"secretKey"`
	Prefix         string `json:"prefix,omitempty"`
	PrivateNetwork bool   `json:"privateNetwork,omitempty"`
}

// setBackupPlace asks the operator to check a place and keep it once the
// check passed; the target stays as it is (E-565).
func (s *Server) setBackupPlace(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var b BackupPlaceRequest
	if err := readJSON(r, &b); err != nil {
		return err
	}
	name, title := r.PathValue("name"), strings.TrimSpace(b.Title)
	t, err := s.backupTarget(r.Context())
	if err != nil {
		return err
	}
	// A new bucket under an old name would carry the old one's copies.
	if slices.ContainsFunc(t.Places, func(p cell.BackupPlace) bool { return p.Name == name }) {
		return errorf(http.StatusConflict, "There is already a place of this name | It is called %q. | Pick another name.", name)
	}
	q := cell.TargetRequest{Type: cell.TargetS3, Endpoint: b.Endpoint, Region: b.Region, Bucket: b.Bucket, AccessKey: b.AccessKey, SecretKey: b.SecretKey, Prefix: b.Prefix, PrivateNetwork: b.PrivateNetwork}
	if err := cell.CheckPlace(name, title); err != nil {
		return unfit(err)
	}
	extra := map[string]string{cell.PlaceRequestKey: name, cell.PlaceTitleKey: title}
	if err := s.ownBucket(r.Context(), &q, extra); err != nil {
		return err
	}
	if err := q.Check(); err != nil {
		return unfit(err)
	}
	return s.askTarget(w, r, c, q, extra)
}

// removeBackupPlace asks the operator to forget a place; the copy there
// stays (E-565).
func (s *Server) removeBackupPlace(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := s.backupTarget(r.Context())
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	if !slices.ContainsFunc(t.Places, func(p cell.BackupPlace) bool { return p.Name == name }) {
		return errorf(http.StatusNotFound, "This place is not there any more | %q was removed already. | Nothing to do here (getBackupTarget)", name)
	}
	return s.askTarget(w, r, c, cell.TargetRequest{}, map[string]string{cell.PlaceRequestKey: name, cell.PlaceRemoveKey: "true"})
}

// askTarget writes the request the operator answers: a target or a place
// to check, with extra's keys for a place, or a place to forget.
func (s *Server) askTarget(w http.ResponseWriter, r *http.Request, c *Caller, q cell.TargetRequest, extra map[string]string) error {
	// Milliseconds: the console tells this check from an earlier one by it.
	at := s.now().UTC().Truncate(time.Millisecond)
	data := q.Data()
	maps.Copy(data, extra)
	data["requester"], data["requestedAt"] = c.Username, at.Format(time.RFC3339Nano)
	req := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: cell.BackupTargetRequest, Namespace: cell.SystemNamespace},
		Type:       corev1.SecretTypeOpaque,
		StringData: data,
	}
	err := s.Kube.Create(r.Context(), req)
	if apierrors.IsAlreadyExists(err) {
		return errorf(http.StatusConflict, "Another place is being checked right now | One at a time, so each gets a clear result. | Wait for it: two minutes at most.")
	}
	if err != nil {
		return err
	}
	if uid, ok := r.Context().Value(backupRequestKey{}).(*types.UID); ok {
		*uid = req.UID
	}
	t, err := s.backupTarget(r.Context())
	if err != nil {
		return err
	}
	if extra[cell.PlaceRemoveKey] == "" {
		prefix := q.Prefix
		if prefix == "" {
			prefix = t.Prefix
		}
		running := &cell.BackupCheck{State: cell.CheckRunning, Target: q.Where(q.Root(prefix)), At: at, By: c.Username, Place: extra[cell.PlaceRequestKey]}
		if running.Place != "" {
			t.PlaceCheck = running
		} else {
			t.Check = running
		}
	}
	writeJSON(w, http.StatusAccepted, t)
	return nil
}

// BackupSettings is how long the cell keeps backups (E-174) and how many
// of each app's newest copies it keeps however old (E-268); an app may set
// its own in its backup policy.
type BackupSettings struct {
	RetentionDays int `json:"retentionDays"`
	KeepCopies    int `json:"keepCopies"`
}

// check refuses what is out of range, from the settings page and from a
// moved cell's export alike.
func (b BackupSettings) check() error {
	if b.RetentionDays < cell.RetentionMin || b.RetentionDays > cell.RetentionMax {
		return errorf(http.StatusBadRequest, "This number of days does not work | It lies between %d and %d. | Pick one in between.", cell.RetentionMin, cell.RetentionMax)
	}
	if b.KeepCopies < cell.KeepCopiesMin || b.KeepCopies > cell.KeepCopiesMax {
		return errorf(http.StatusBadRequest, "This number of copies does not work | It lies between %d and %d. | Pick one in between.", cell.KeepCopiesMin, cell.KeepCopiesMax)
	}
	return nil
}

func (s *Server) getBackupSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	days, err := cell.RetentionDays(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	copies, err := cell.KeepCopies(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, BackupSettings{RetentionDays: days, KeepCopies: copies})
	return nil
}

// setBackupSettings takes effect with the next backup of each app: a
// shorter retention removes older backups then, for good.
func (s *Server) setBackupSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var b BackupSettings
	if err := readJSON(r, &b); err != nil {
		return err
	}
	if err := b.check(); err != nil {
		return err
	}
	if err := s.patchConfig(r.Context(), cell.BackupSettings, map[string]string{cell.RetentionKey: strconv.Itoa(b.RetentionDays), cell.KeepCopiesKey: strconv.Itoa(b.KeepCopies)}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}
