package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Quarantine keeps what the malware scanner found in files and mail (E-471).
type Quarantine interface {
	Hold(ctx context.Context, q store.Quarantined, content io.Reader, room int64) (store.Quarantined, error)
	Quarantine(ctx context.Context) ([]store.Quarantined, error)
	Quarantined(ctx context.Context, id string) (store.Quarantined, error)
	FindCopy(ctx context.Context, id string, w io.Writer) error
	Decide(ctx context.Context, id, state, by string, drop bool) (store.Quarantined, error)
}

// quarantineRoom is what all copies take in the platform database.
const quarantineRoom = 256 << 20

func (s *Server) quarantine() (Quarantine, error) {
	if s.Finds == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	return s.Finds, nil
}

type scannerApp struct {
	App   string `json:"app"`
	Title string `json:"title"`
}

// scannerView is the malware scanner for files and mail, as the operator
// last saw it.
type scannerView struct {
	// Mode is the admin's setting.
	Mode  string     `json:"mode"`
	Phase string     `json:"phase"`
	Since *time.Time `json:"since,omitempty"`
	// Checking: files and mail are checked, or wait while it is down;
	// otherwise they pass unchecked.
	Checking bool         `json:"checking"`
	Apps     []scannerApp `json:"apps"`
	Mail     bool         `json:"mail"`
	// Need, Free and Machine say what memory it asks for, when no machine
	// has the room.
	Need         int64      `json:"need,omitempty"`
	Free         int64      `json:"free,omitempty"`
	Machine      string     `json:"machine,omitempty"`
	Why          string     `json:"why,omitempty" said:"platform"`
	Engine       string     `json:"engine,omitempty"`
	Signatures   string     `json:"signatures,omitempty"`
	SignaturesAt *time.Time `json:"signaturesAt,omitempty"`
	// Old: the signatures are too old to trust; Error is why no newer ones come.
	Old   bool   `json:"old"`
	Error string `json:"error,omitempty"`
	// MaxBytes is how much of a file it looks at.
	MaxBytes int64 `json:"maxBytes"`
}

type findView struct {
	store.Quarantined
	Title string `json:"title,omitempty"`
}

// getQuarantine is the scanner and what it found, the latest first. An agent
// reads what its task is about; it and an assistant read it without the
// people and folders.
func (s *Server) getQuarantine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	fs, err := s.quarantine()
	if err != nil {
		return err
	}
	only := ""
	if err := agentApp(ctx, c, &only); err != nil {
		return err
	}
	var (
		st      cell.ScanState
		setting corev1.ConfigMap
		apps    cellv1.AppList
		all     []store.Quarantined
	)
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) { st, err = cell.ReadScanState(ctx, s.Kube); return },
		func(ctx context.Context) error {
			return client.IgnoreNotFound(s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Scan}, &setting))
		},
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) { all, err = fs.Quarantine(ctx); return },
	); err != nil {
		return err
	}
	title := map[string]string{}
	for _, a := range apps.Items {
		title[a.Name] = cmp.Or(a.Spec.Title, a.Name)
	}
	v := scannerView{Mode: cmp.Or(setting.Data[cell.ScanKey], cell.ScanAuto), Phase: cmp.Or(st.Phase, cell.ScanPhaseIdle), Checking: st.Armed, Apps: []scannerApp{}, Mail: st.Mail,
		Free: st.Free, Machine: st.Machine, Why: st.Why, Engine: st.Engine, Signatures: st.Signatures, Old: st.Old(s.now()), Error: st.Error, Need: st.Need, MaxBytes: cell.ScanMaxFile}
	if !st.Since.IsZero() {
		v.Since = &st.Since
	}
	if !st.SignaturesAt.IsZero() {
		v.SignaturesAt = &st.SignaturesAt
	}
	for _, a := range st.Apps {
		if only == "" || a == only {
			v.Apps = append(v.Apps, scannerApp{App: a, Title: cmp.Or(title[a], a)})
		}
	}
	hides, err := s.hidesWords(ctx, c)
	if err != nil {
		return err
	}
	finds := []findView{}
	for _, q := range all {
		if only != "" && q.App != only {
			continue
		}
		if hides {
			q.User, q.From, q.To, q.Subject, q.Path = "", "", nil, "", path.Base("/"+q.Path)
		}
		finds = append(finds, findView{Quarantined: q, Title: title[q.App]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"scanner": v, "finds": finds})
	return nil
}

// setScanner is an admin's choice whether the scanner runs.
func (s *Server) setScanner(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := byPerson(c); err != nil {
		return err
	}
	if !slices.Contains([]string{cell.ScanAuto, cell.ScanOn, cell.ScanOff}, req.Mode) {
		return errorf(http.StatusBadRequest, "mode: auto, on or off")
	}
	if err := s.patchConfig(r.Context(), cell.Scan, map[string]string{cell.ScanKey: req.Mode}); err != nil {
		return err
	}
	affects(r.Context(), "malware-scanner")
	actionDetail(r.Context(), "malware scanner: "+req.Mode)
	return s.getQuarantine(w, r, c)
}

// holdFind takes a find of the scanner, with its content if that is not too
// large to keep, and answers what becomes of it. The scanner's key, not a
// caller, says who asks.
func (s *Server) holdFind(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var sec corev1.Secret
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Scan}, &sec)
	if client.IgnoreNotFound(err) != nil {
		return err
	}
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if want := sec.Data["key"]; len(want) == 0 || subtle.ConstantTimeCompare(want, []byte(key)) != 1 {
		return errorf(http.StatusUnauthorized, "not the malware scanner's key")
	}
	fs, err := s.quarantine()
	if err != nil {
		return err
	}
	mr, err := r.MultipartReader()
	if err != nil {
		return errorf(http.StatusBadRequest, "%v", err)
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "find" {
		return errorf(http.StatusBadRequest, "the first part is the find")
	}
	q := store.Quarantined{ID: strings.ToLower(rand.Text())}
	if err := json.NewDecoder(io.LimitReader(part, 1<<20)).Decode(&q.ScanFind); err != nil || len(q.Files) == 0 || q.Kind != cell.ScanFile && q.Kind != cell.ScanMail {
		return errorf(http.StatusBadRequest, "the find does not read: %v", err)
	}
	var content io.Reader
	switch part, err := mr.NextPart(); {
	case err == nil && q.Size <= cell.ScanKeep:
		content = io.LimitReader(part, cell.ScanKeep)
	case err != nil && !errors.Is(err, io.EOF):
		return errorf(http.StatusBadRequest, "%v", err)
	}
	if q.Kind == cell.ScanFile {
		if q.App, err = s.appAt(ctx, q.Source); err != nil {
			return err
		}
		if err := s.nameFile(ctx, &q.ScanFind); err != nil {
			return err
		}
	}
	if q, err = fs.Hold(ctx, q, content, quarantineRoom); err != nil {
		return err
	}
	if q.State == store.FindHeld && q.Times == 1 {
		s.log().Warn("malware in quarantine", "id", q.ID, "kind", q.Kind, "app", q.App, "threat", q.Files[0].Threat)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"released": q.State == store.FindReleased, "kept": q.Kept})
	return nil
}

// appAt is the app whose pod has the address ip, "" for none.
func (s *Server) appAt(ctx context.Context, ip string) (string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return "", err
	}
	for _, a := range apps.Items {
		if !a.Spec.Needs.MalwareScan {
			continue
		}
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+a.Name)); err != nil {
			return "", err
		}
		for _, p := range pods.Items {
			if p.Status.PodIP == ip || slices.ContainsFunc(p.Status.PodIPs, func(x corev1.PodIP) bool { return x.IP == ip }) {
				return a.Name, nil
			}
		}
	}
	return "", nil
}

// nameFile gives the find's file its name, and its person where the app
// names none but keeps each person's files in a folder of their username, as
// file clouds do: "anna/Offers/offer.pdf".
func (s *Server) nameFile(ctx context.Context, f *cell.ScanFind) error {
	if f.Path != "" {
		f.Files[0].Name = path.Base(f.Path)
	}
	first, rest, ok := strings.Cut(f.Path, "/")
	if f.User != "" || !ok || s.Identity == nil {
		return nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(users, func(u keycloak.User) bool { return u.Username == first }) {
		f.User, f.Path = first, rest
	}
	return nil
}

// decided is the find of a request, for an admin at the console.
func (s *Server) decided(r *http.Request, c *Caller) (Quarantine, store.Quarantined, error) {
	if err := byPerson(c); err != nil {
		return nil, store.Quarantined{}, err
	}
	fs, err := s.quarantine()
	if err != nil {
		return nil, store.Quarantined{}, err
	}
	q, err := fs.Quarantined(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNoFind) {
		err = errorf(http.StatusNotFound, "This file is not locked away any more | It was released, or deleted for good after 30 days. | Nothing to do here.")
	}
	affects(r.Context(), "quarantine/"+r.PathValue("id"))
	if q.App != "" {
		affects(r.Context(), "app/"+q.App)
	}
	return fs, q, err
}

// releaseFind lets exactly the find's content pass from now on. A held mail
// from outside goes on to its recipients.
func (s *Server) releaseFind(w http.ResponseWriter, r *http.Request, c *Caller) error {
	fs, q, err := s.decided(r, c)
	if err != nil {
		return err
	}
	if q.State == store.FindReleased {
		return errorf(http.StatusConflict, "This file is free already | Someone released it. | Nothing to do here.")
	}
	mail := q.Kind == cell.ScanMail && !q.Sent && q.Kept
	if mail {
		if err := s.sendHeld(r.Context(), fs, q); err != nil {
			return upstream(http.StatusBadGateway, err, "The mail server did not take the mail, it stays in quarantine")
		}
	}
	q, err = fs.Decide(r.Context(), q.ID, store.FindReleased, c.Username, q.Kind == cell.ScanMail)
	if err != nil {
		return err
	}
	actionDetail(r.Context(), "released from quarantine: "+findName(q))
	writeJSON(w, http.StatusOK, map[string]any{"find": findView{Quarantined: q}, "delivered": mail})
	return nil
}

// deleteFind lets go of the copy. The content stays stopped, also after a
// release.
func (s *Server) deleteFind(w http.ResponseWriter, r *http.Request, c *Caller) error {
	fs, q, err := s.decided(r, c)
	if err != nil {
		return err
	}
	if q, err = fs.Decide(r.Context(), q.ID, store.FindDeleted, c.Username, true); err != nil {
		return err
	}
	actionDetail(r.Context(), "deleted from quarantine: "+findName(q))
	writeJSON(w, http.StatusOK, map[string]any{"find": findView{Quarantined: q}})
	return nil
}

func findName(q store.Quarantined) string {
	return cmp.Or(q.Files[0].Name, "a "+q.Kind) + " (" + q.Files[0].Threat + ")"
}

// getFindContent is the released file, for the admin who hands it back.
func (s *Server) getFindContent(w http.ResponseWriter, r *http.Request, c *Caller) error {
	fs, q, err := s.decided(r, c)
	if err != nil {
		return err
	}
	if q.State != store.FindReleased || q.Kind != cell.ScanFile {
		return errorf(http.StatusConflict, "This file is still locked away | It looked dangerous. | Release it first if you are sure about it.")
	}
	if !q.Kept {
		return errorf(http.StatusGone, "This file is gone for good | Locked away files stay for 30 days, less when the room is full. | Look for it in a backup (listBackups)")
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileName(q.Files[0].Name)}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Content-Length", strconv.FormatInt(q.Size, 10))
	w.WriteHeader(http.StatusOK)
	return fs.FindCopy(r.Context(), q.ID, w)
}

// sendHeld hands a held mail to the cell's mail server as it came, on the
// port of the cell's own mail, which the scanner does not check.
func (s *Server) sendHeld(ctx context.Context, fs Quarantine, q store.Quarantined) error {
	conn, err := (&net.Dialer{Timeout: 20 * time.Second}).DialContext(ctx, "tcp", cmp.Or(s.MailAddress, net.JoinHostPort(cell.OwnMailHost, strconv.Itoa(cell.OwnMailPort))))
	if err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	m, err := smtp.NewClient(conn, cell.OwnMailHost)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer func() { _ = m.Close() }()
	if err := m.Mail(q.From); err != nil {
		return err
	}
	for _, to := range q.To {
		if err := m.Rcpt(to); err != nil {
			return fmt.Errorf("%s: %w", to, err)
		}
	}
	w, err := m.Data()
	if err != nil {
		return err
	}
	if err := fs.FindCopy(ctx, q.ID, w); err != nil {
		return err // the connection ends before the mail does: nothing is sent
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = m.Quit()
	return nil
}
