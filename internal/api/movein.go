package api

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
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/s3"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// wrongBackupKey is the code of a key that does not open an export's
// assistants.
const wrongBackupKey = "wrong-backup-key"

// A move (E-508) brings a complete export into this cell: the groups and
// people with the ids apps know them by, the settings, the knowledge, the
// mail, and each app, installed from its manifest and filled by the
// operator from its part of the export.

// moving is the move this pod runs (E-508). It holds lockMoving while it
// runs, and every API pod reads it from the shared state (moveNow, E-620),
// written as each step starts and ends, at most once a second between, and
// at least every moveBeat, so a pod sees when the one that ran it is gone
// and goes on with it (goOnMoving, E-631).
type moving struct {
	mu  sync.Mutex
	run *moveRun
	// people are the usernames the move makes, boxes the mailboxes whose
	// mail came whole, byID the account of who started it.
	people, boxes []string
	byID          string
	// put writes it for every pod; putAt is when it last did.
	put   func(moveShared)
	putAt time.Time
	// quiet is the At of a stopped move this pod saw last (goOnMoving).
	quiet time.Time
}

// moveShared is the move as every pod reads it.
type moveShared struct {
	Run    *moveRun  `json:"run"`
	Apps   []moveApp `json:"apps"`
	People []string  `json:"people"`
	Boxes  []string  `json:"boxes"`
	ByID   string    `json:"byId"`
	// At is when the pod that runs it last wrote it.
	At time.Time `json:"at"`
}

// stopped tells a move whose pod is gone: it did not end, and nobody
// writes it any more.
func (v *moveShared) stopped() bool { return v.Run.Ended == nil && time.Since(v.At) > moveQuiet }

const (
	// moveState names it in the shared state.
	moveState = "move"
	moveBeat  = 10 * time.Second
	// moveQuiet is a few beats: the lock alone does not tell, it goes with
	// the connection to the platform database while the pod still runs.
	moveQuiet = time.Minute
	// moveResumes is how often a move goes on by itself.
	moveResumes = 3
)

// publish writes the move for every pod, now or once a second has passed.
// Callers hold mu.
func (m *moving) publish(now bool) {
	if m.put == nil || m.run == nil || !now && time.Since(m.putAt) < time.Second {
		return
	}
	m.putAt = time.Now()
	r := *m.run
	r.Steps = slices.Clone(r.Steps)
	m.put(moveShared{Run: &r, Apps: slices.Clone(r.Apps), People: slices.Clone(m.people), Boxes: slices.Clone(m.boxes), ByID: m.byID, At: m.putAt.UTC()})
}

func (m *moving) flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.publish(true)
}

// putMove writes v for every pod.
func (s *Server) putMove(v moveShared) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := json.Marshal(v)
	if err == nil {
		err = s.shared().PutState(ctx, moveState, raw)
	}
	if err != nil {
		s.log().Warn("the other API pods do not see how far the move got", "error", err)
	}
}

// lastMove is the move as last written, nil before the first.
func (s *Server) lastMove(ctx context.Context) (*moveShared, error) {
	raw, err := s.shared().State(ctx, moveState)
	if err != nil {
		return nil, dbDown(err)
	}
	if raw == nil {
		return nil, nil
	}
	var v moveShared
	if err := json.Unmarshal(raw, &v); err != nil || v.Run == nil {
		return nil, err
	}
	v.Run.Apps = v.Apps
	return &v, nil
}

// moveNow is the move under way, or the last one, and the people it made.
// One whose pod is gone says that it goes on by itself.
func (s *Server) moveNow(ctx context.Context) (*moveRun, []string, error) {
	s.moving.mu.Lock()
	if run := s.moving.run; run != nil && run.Ended == nil {
		defer s.moving.mu.Unlock()
		r := *run
		r.Steps, r.Apps = slices.Clone(r.Steps), slices.Clone(r.Apps)
		return &r, slices.Clone(s.moving.people), nil
	}
	s.moving.mu.Unlock()
	v, err := s.lastMove(ctx)
	if err != nil || v == nil {
		return nil, nil, err
	}
	if v.stopped() {
		if st := v.Run.current(); st != nil && st.Message == "" {
			st.Message = "The platform restarted in the middle of this: it goes on by itself within two minutes."
		}
	}
	return v.Run, v.People, nil
}

// goOnMoving goes on with a move whose pod is gone, an API restart in the
// middle of it (E-631): steps that ended stay, the one it stopped in runs
// again and takes what is not here yet.
func (s *Server) goOnMoving(ctx context.Context) error {
	s.moving.mu.Lock()
	here := s.moving.run != nil && s.moving.run.Ended == nil
	s.moving.mu.Unlock()
	if here {
		return nil
	}
	v, err := s.lastMove(ctx)
	if err != nil || v == nil || !v.stopped() {
		return err
	}
	if !v.At.Equal(s.moving.quiet) {
		// Seen twice, a beat apart: when the platform database itself was
		// away, the pod that runs the move writes again first.
		s.moving.quiet = v.At
		return nil
	}
	unlock, free, err := s.tryLock(ctx, lockMoving)
	if err != nil || !free {
		return err
	}
	defer unlock()
	// Read again: another pod may have ended it in between.
	v, err = s.lastMove(ctx)
	if err != nil || v == nil || !v.stopped() {
		return err
	}
	run := v.Run
	stop := func(why string) {
		now := s.now()
		run.Ended, run.Phase = &now, string(cellv1.RunFailed)
		for i := range run.Steps {
			if st := &run.Steps[i]; st.open() {
				st.Phase, st.Message = string(cellv1.RunFailed), why
			}
		}
		s.putMove(*v)
	}
	if run.Resumed >= moveResumes {
		stop(fmt.Sprintf("The platform restarted %d times in the middle of this move, so it stopped here. Start it again: it takes only what is not here yet.", run.Resumed+1))
		return nil
	}
	var src *moveSource
	if run.Folder == cell.MovedInBackups {
		src, err = s.readBackupSource(ctx)
		if none := (*Error)(nil); errors.As(err, &none) && none.Status == http.StatusNotFound {
			// It started every app already.
			src, err = &moveSource{folder: run.Folder, index: &cell.ExportIndex{}}, nil
		}
	} else {
		src, err = s.readMoveSource(ctx, run.Folder)
	}
	var p *movePreview
	if err == nil {
		p, err = s.movePlan(ctx, src)
	}
	if refused := (*Error)(nil); errors.As(err, &refused) && refused.Status < http.StatusInternalServerError {
		stop("The platform restarted in the middle of this move, and it cannot go on. " + failureText(refused))
		return nil
	} else if err != nil {
		// The backup target or the sign-in is away: it stays as it stands,
		// and the next pass tries again.
		if st := run.current(); st != nil {
			if why := "The platform restarted in the middle of this, and it goes on once this works again: " + err.Error(); st.Message != why {
				st.Message = why
				s.putMove(*v)
			}
		}
		return err
	}
	run.Resumed++
	p.Apps = run.Apps
	s.log().Info("the move goes on after a restart", "folder", run.Folder, "times", run.Resumed)
	s.holdMove(v)
	s.moveIn(context.WithoutCancel(ctx), src, p, &Caller{ID: v.ByID, Username: run.By})
	return nil
}

// holdMove makes v the move this pod runs. The caller holds lockMoving.
func (s *Server) holdMove(v *moveShared) {
	s.moving.mu.Lock()
	defer s.moving.mu.Unlock()
	s.moving.run, s.moving.people, s.moving.boxes, s.moving.byID, s.moving.put = v.Run, v.People, v.Boxes, v.ByID, s.putMove
	s.moving.publish(true)
}

type moveRun struct {
	Folder  string     `json:"folder"`
	From    string     `json:"from"`
	By      string     `json:"by"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`
	// Phase is Running, Completed or Failed.
	Phase string     `json:"phase"`
	Steps []moveStep `json:"steps"`
	// Resumed is how often it went on by itself after a restart.
	Resumed int `json:"resumed,omitempty"`
	// Apps are the apps of the plan the move started with.
	Apps []moveApp `json:"-"`
}

// current is the step the move is in or comes to next, nil after the last.
func (r *moveRun) current() *moveStep {
	if i := slices.IndexFunc(r.Steps, moveStep.open); i >= 0 {
		return &r.Steps[i]
	}
	return nil
}

// moveStep is one part of the move: groups, people, settings, knowledge,
// mail or apps.
type moveStep struct {
	Name    string `json:"name"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty" said:"platform"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
}

// open tells a step that did not end.
func (s moveStep) open() bool {
	return s.Phase == string(cellv1.RunPending) || s.Phase == string(cellv1.RunRunning)
}

func (m *moving) step(name string, change func(s *moveStep)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.run.Steps {
		if m.run.Steps[i].Name == name {
			change(&m.run.Steps[i])
		}
	}
	m.publish(false)
}

// moveSource is what a move reads: export.json and the cell's parts.
type moveSource struct {
	st     *s3.Client
	folder string
	index  *cell.ExportIndex
	people []exportPerson
	groups []keycloak.Group
	boxes  []cell.ExportMailbox
	// knowledge holds entries.json; settings settings.json.
	knowledge []exportEntry
	settings  *exportSettingsFile
	apps      map[string]*cellv1.App
	// backups name, for a move from a lost cell's backups, the backup of
	// each app it brings back (E-522).
	backups map[string]string
	// seal opens what is sealed in it, people's assistants (E-1669); nil: the
	// old cell's backup key was not given.
	seal cell.Seal
}

// fromBackups tells a move from a lost cell's backups.
func (src *moveSource) fromBackups() bool { return src.folder == cell.MovedInBackups }

func (s *Server) readMoveSource(ctx context.Context, folder string) (*moveSource, error) {
	if !cell.ValidExportFolder(folder) {
		return nil, errorf(http.StatusBadRequest, "There is no such export | It may be deleted already. | Load the page again. | raw: %q", folder)
	}
	st, err := s.exportsStore(ctx)
	if err != nil {
		return nil, err
	}
	x, err := readIndex(ctx, st, folder)
	broken := (*Error)(nil)
	switch {
	case errors.Is(err, s3.ErrNotFound):
		return nil, noExport(folder)
	case errors.As(err, &broken):
		return nil, broken
	case err != nil && x == nil:
		return nil, upstream(http.StatusBadGateway, err, "The place your backups go to did not hand over this export")
	case err != nil:
		return nil, exportRefused(folder, x, err)
	}
	src := &moveSource{st: st, folder: folder, index: x, apps: map[string]*cellv1.App{}}
	read := func(key string, out any) error {
		raw, err := st.ReadAll(ctx, folder, key, 256<<20)
		if errors.Is(err, s3.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// An older cell's export in today's form (E-670).
		if raw, err = format.JSON("export/"+key, raw); err == nil {
			err = json.Unmarshal(raw, out)
		}
		if err != nil {
			return errorf(http.StatusConflict, "This export cannot be read | One of its files is damaged or incomplete. | Choose another export. | raw: %s of %s: %v", key, folder, err)
		}
		return nil
	}
	var groups []exportGroup
	for key, out := range map[string]any{"people/people.json": &src.people, "people/groups.json": &groups, "mail/mailboxes.json": &src.boxes,
		"knowledge/entries.json": &src.knowledge, "settings/settings.json": &src.settings} {
		if err := read(key, out); err != nil {
			return nil, err
		}
	}
	// The host's support account stays with the host (E-616).
	src.people = slices.DeleteFunc(src.people, func(p exportPerson) bool { return slices.Contains(p.Groups, GroupSupport) })
	for _, g := range groups {
		if g.Name != GroupSupport {
			src.groups = append(src.groups, keycloak.Group(g))
		}
	}
	for _, a := range x.Apps {
		raw, err := st.ReadAll(ctx, folder, "apps/"+a.Name+"/app.yaml", 1<<20)
		if err != nil {
			return nil, fmt.Errorf("the manifest of %s in export %s: %w", a.Name, folder, err)
		}
		app, err := format.App(raw)
		if err != nil {
			return nil, errorf(http.StatusConflict, "One app in this export cannot be read | The description of %s is damaged. | Make a new export on the server it came from. | raw: export %s: %v", a.Name, folder, err)
		}
		src.apps[a.Name] = app
	}
	return src, nil
}

// moveApp is what a move does with one app.
type moveApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// What: "bring" (installed and filled from the export), "here" (an app
	// of the name runs already and stays as it is) or "skip".
	What  string `json:"what"`
	Why   string `json:"why,omitempty" said:"platform"`
	Bytes int64  `json:"bytes"`
	// Data: it comes with data of its own, which a restore fills in.
	Data bool `json:"data"`
	// Keys is how many of its keys come along; Backup the backup it
	// comes from, on a move from a lost cell's backups.
	Keys int64 `json:"keys,omitempty"`
	// Sealed: it waits for the backup key of the old cell.
	Sealed bool   `json:"sealed,omitempty"`
	Backup string `json:"backup,omitempty"`
	// Phase and Message follow the move once it runs; Step is where it is:
	// install, keys, files, database, start, then open once it runs with
	// its data.
	Phase   string `json:"phase,omitempty"`
	Message string `json:"message,omitempty" said:"platform"`
	Step    string `json:"step,omitempty"`
	// URL is where it opens; Change and Restore are the records that hold
	// the evidence.
	URL     string `json:"url,omitempty"`
	Change  string `json:"change,omitempty"`
	Restore string `json:"restore,omitempty"`
}

type movePreview struct {
	Folder    string    `json:"folder"`
	From      string    `json:"from"`
	Completed time.Time `json:"completed"`
	Apps      []moveApp `json:"apps"`
	People    struct {
		Total int `json:"total"`
		New   int `json:"new"`
		// Here are people of the same username this cell has already;
		// they stay as they are.
		Here []string `json:"here"`
		// Admins are the people who come as the cell's admins.
		Admins []string `json:"admins"`
	} `json:"people"`
	Groups    int `json:"groups"`
	Knowledge int `json:"knowledge"`
	Mail      struct {
		Mailboxes int   `json:"mailboxes"`
		Messages  int64 `json:"messages"`
		Bytes     int64 `json:"bytes"`
		// Why the mail cannot come, empty when it can.
		Why string `json:"why,omitempty" said:"platform"`
	} `json:"mail"`
	Settings bool                `json:"settings"`
	Left     []cellv1.ExportLeft `json:"left"`
}

// movePlan works out what a move of src does on this cell.
func (s *Server) movePlan(ctx context.Context, src *moveSource) (*movePreview, error) {
	p := &movePreview{Folder: src.folder, From: src.index.Cell, Completed: src.index.Completed, Apps: []moveApp{},
		Settings: src.settings != nil, Left: src.index.Left, Knowledge: len(src.knowledge), Groups: len(src.groups)}
	p.People.Here, p.People.Admins = []string{}, []string{}
	if p.Left == nil {
		p.Left = []cellv1.ExportLeft{}
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	for _, x := range src.people {
		if x.Machine {
			continue
		}
		p.People.Total++
		if slices.Contains(x.Groups, cell.AdminGroup) {
			p.People.Admins = append(p.People.Admins, x.Username)
		}
		if slices.ContainsFunc(users, func(u keycloak.User) bool { return u.Username == x.Username }) {
			p.People.Here = append(p.People.Here, x.Username)
		} else {
			p.People.New++
		}
	}
	for _, b := range src.boxes {
		p.Mail.Mailboxes++
		p.Mail.Messages += b.Messages
		p.Mail.Bytes += b.Bytes
	}
	if len(src.boxes) > 0 {
		if o, err := s.ownMail(ctx); err != nil {
			return nil, err
		} else if _, ok := s.Mailboxes.(MailArchive); o == nil || !ok {
			p.Mail.Why = "this cell runs no mail server of its own: install it with its own mail server to bring the mail in"
		} else if src.settings != nil && src.settings.MailDomain != "" && !strings.EqualFold(src.settings.MailDomain, o.domain) {
			p.Mail.Why = fmt.Sprintf("the mail was for %s and this cell's mail server is for %s: install it for %s to bring the mail in", src.settings.MailDomain, o.domain, src.settings.MailDomain)
		}
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	programs, err := s.systemConfig(ctx, cell.ProgramsMap)
	if err != nil {
		return nil, err
	}
	if programs == nil {
		programs = &corev1.ConfigMap{}
	}
	for _, e := range src.index.Apps {
		a := moveApp{Name: e.Name, Title: cmp.Or(e.Title, e.Name), What: "bring", Bytes: e.Bytes + e.DatabaseBytes + e.BucketBytes,
			Data: len(e.Volumes) > 0 || e.Database != "" || e.Bucket || src.backups[e.Name] != "", Keys: e.Keys, Backup: src.backups[e.Name]}
		m := src.apps[e.Name]
		switch {
		case slices.ContainsFunc(apps.Items, func(x cellv1.App) bool { return x.Name == e.Name }):
			a.What, a.Why = "here", "an app of this name runs here already: it stays as it is"
		case e.Phase != cellv1.RunCompleted && src.fromBackups():
			a.What, a.Why = "skip", e.Message
		case e.Phase != cellv1.RunCompleted:
			a.What, a.Why = "skip", "its part of the export failed: "+e.Message
		case e.Seal != "" && src.seal == nil:
			a.What, a.Sealed, a.Why = "skip", true, "it is locked, because it holds what "+m.Spec.Owner+" told their assistant: enter the backup key of the old cell, from its emergency sheet, and it comes along"
		case builtHere(m) && !src.fromBackups():
			a.What, a.Why = "skip", "its program was built in the old cell: deploy it here again from its source; its data stays in the export"
		case builtHere(m):
			switch pr, looked := cell.ReadProgram(programs.Data, m); {
			case looked && pr.Kept:
			case !looked, !pr.Missing:
				a.What, a.Why = "skip", "its program is still on its way from the backups: look again in a few minutes"
			default:
				a.What, a.Why = "skip", "its program was built in the old cell and is not in the backups: deploy it here again from its source under the same name, then restore its backup on its page"
			}
		}
		if a.What == "bring" {
			if a.What, a.Why, err = s.placeMoved(ctx, m.Spec.DeepCopy()); err != nil {
				return nil, err
			}
		}
		p.Apps = append(p.Apps, a)
	}
	return p, nil
}

// placeMoved lets an app that may run on no machine of this cell run on any:
// where the old one stood and which of its machines were trusted is not so
// here. It says so in why. An image that runs on none of them stays out.
func (s *Server) placeMoved(ctx context.Context, spec *cellv1.AppSpec) (what, why string, err error) {
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil || len(nodes.Items) == 0 {
		return "bring", "", err // it waits for a machine, as every app does
	}
	was := spec.Placement
	for _, p := range []cellv1.Placement{was, {Site: was.Site}, {Sensitive: was.Sensitive}, {}} {
		spec.Placement = p
		_, fit, err := cell.Places(ctx, s.Kube, spec)
		if err != nil {
			return "", "", err
		}
		if fit == 0 {
			continue
		}
		var only []string
		if p.Site != was.Site {
			only = append(only, "in "+was.Site)
		}
		if p.Sensitive != was.Sensitive {
			only = append(only, "you marked as trusted")
		}
		if len(only) == 0 {
			return "bring", "", nil
		}
		return "bring", "it was kept on machines " + strings.Join(only, " and ") + ", and there is none here: it runs on this cell's machines until you choose again on its page", nil
	}
	var kinds []string
	for _, a := range spec.Architectures {
		kinds = append(kinds, string(a))
	}
	return "skip", "its program runs on " + strings.Join(kinds, " or ") + " processors only, and this server has another kind: install it again in a version for this one, then restore its backup on its page", nil
}

// moveInRequest names what a move brings in: an export's folder, or a lost
// cell's backups in this target (E-522).
type moveInRequest struct {
	Folder  string `json:"folder"`
	Backups bool   `json:"backups"`
	// Key is the backup key of the cell the export came from, or the recovery
	// code of its emergency sheet: it opens people's assistants (E-1669).
	Key string `json:"key"`
}

func (s *Server) moveSource(ctx context.Context, req moveInRequest) (*moveSource, error) {
	switch {
	case req.Backups && req.Folder != "":
		return nil, errorf(http.StatusBadRequest, "name an export's folder or backups, not both")
	case req.Backups:
		return s.readBackupSource(ctx)
	}
	src, err := s.readMoveSource(ctx, req.Folder)
	if err != nil {
		return nil, err
	}
	fits := func(k cell.Seal) bool {
		return !slices.ContainsFunc(src.index.Apps, func(e cellv1.ExportedApp) bool { return e.Seal != "" && e.Seal != k.Mark() })
	}
	if req.Key == "" {
		// Given before, for the same export: nobody types it twice.
		var kept corev1.Secret
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.SealSecret}, &kept); client.IgnoreNotFound(err) != nil {
			return nil, err
		}
		if k := cell.Seal(kept.Data[cell.SealKeyKey]); len(k) > 0 && string(kept.Data[cell.SealFolderKey]) == src.index.Folder && fits(k) {
			src.seal = k
		}
		return src, nil
	}
	if src.seal, err = cell.NewSeal(cell.BackupKeyIn(req.Key), src.index.Folder); err != nil {
		return nil, err
	}
	if !fits(src.seal) {
		e := errorf(http.StatusBadRequest, "This key does not open the assistants | It is not the backup key of %s, or a character is missing. Nothing was changed. | Copy it from the emergency sheet of the old cell.", src.index.Cell)
		e.Code = wrongBackupKey
		return nil, e
	}
	return src, nil
}

func (s *Server) checkMoveIn(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req moveInRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	src, err := s.moveSource(r.Context(), req)
	if err != nil {
		return err
	}
	p, err := s.movePlan(r.Context(), src)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

type moveView struct {
	Run *moveRun `json:"run"`
	// Apps are the apps a move brings in, each with how far it got.
	Apps []moveApp `json:"apps"`
	// Waiting are the people the move brought in who never signed in.
	Waiting []string `json:"waiting"`
}

func (s *Server) getMoveIn(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.moveView(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// moveView reads how far the move got: the API's own steps, and each app
// from its change and restore, with where it is and, once it runs with its
// data, what came.
func (s *Server) moveView(ctx context.Context) (*moveView, error) {
	run, brought, err := s.moveNow(ctx)
	if err != nil {
		return nil, err
	}
	v := &moveView{Run: run, Apps: []moveApp{}, Waiting: []string{}}
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes, client.HasLabels{cellv1.LabelMovedIn}); err != nil {
		return nil, err
	}
	var restores cellv1.RestoreList
	if err := s.Kube.List(ctx, &restores, client.HasLabels{cellv1.LabelMovedIn}); err != nil {
		return nil, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	folder := ""
	if v.Run != nil {
		folder = v.Run.Folder
		v.Apps = v.Run.Apps
	}
	slices.SortFunc(changes.Items, func(a, b cellv1.ChangeRequest) int { return a.CreationTimestamp.Compare(b.CreationTimestamp.Time) })
	for i := range v.Apps {
		if v.Apps[i].What == "bring" && v.Run != nil {
			v.Apps[i].Phase, v.Apps[i].Step = string(cellv1.RunPending), "install"
		}
	}
	for i := range changes.Items {
		cr := &changes.Items[i]
		from := cr.Labels[cellv1.LabelMovedIn]
		if folder != "" && from != folder {
			continue
		}
		at := slices.IndexFunc(v.Apps, func(x moveApp) bool { return x.Name == cr.Spec.App })
		if at < 0 {
			v.Apps = append(v.Apps, moveApp{Name: cr.Spec.App, Title: cr.Spec.App, What: "bring", Data: true})
			at = len(v.Apps) - 1
		}
		var rs *cellv1.Restore
		for j := range restores.Items {
			if x := &restores.Items[j]; x.Spec.App == cr.Spec.App && x.Labels[cellv1.LabelMovedIn] == from {
				rs = x
			}
		}
		var app *cellv1.App
		if j := slices.IndexFunc(apps.Items, func(x cellv1.App) bool { return x.Name == cr.Spec.App }); j >= 0 {
			app = &apps.Items[j]
		}
		progress(&v.Apps[at], cr, rs, app)
	}
	if v.Run != nil && folder == cell.MovedInBackups {
		st, err := s.mailComesBack(ctx)
		if err != nil {
			return nil, err
		}
		if st != nil {
			v.Run.Steps = append(v.Run.Steps, *st)
		}
	}
	if v.Run != nil {
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return nil, identityError(err)
		}
		for _, u := range users {
			if !u.Machine && u.Active && u.LastLogin == nil && u.Removed == nil && slices.Contains(brought, u.Username) {
				v.Waiting = append(v.Waiting, u.Username)
			}
		}
	}
	return v, nil
}

// progress sets where app a of a move is: its install (change cr), then
// the steps of the restore that fills it (rs), then open once both ended
// well. A failure keeps the step it happened in.
func progress(a *moveApp, cr *cellv1.ChangeRequest, rs *cellv1.Restore, app *cellv1.App) {
	a.Change, a.Phase, a.Message, a.Step = cr.Name, string(cellv1.RunRunning), cr.Status.Message, "install"
	if cr.Status.Phase == "" || cr.Status.Phase == cellv1.RunPending {
		a.Phase = string(cellv1.RunPending)
	}
	if app != nil {
		a.URL = app.Status.URL
	}
	if rs != nil {
		a.Restore = rs.Name
		// The restore's steps (internal/controller), as people say them.
		switch rs.Status.Step {
		case "keys", "database", "start":
			a.Step = rs.Status.Step
		case "volumes":
			a.Step = "files"
		}
		if rs.Status.Phase == cellv1.RunCompleted {
			a.Step = "start"
		}
		if rs.Status.Message != "" {
			a.Message = rs.Status.Message
		}
	}
	switch {
	case cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunRolledBack:
		a.Phase, a.Message = string(cellv1.RunFailed), cr.Status.Message
	case rs != nil && rs.Status.Phase == cellv1.RunFailed:
		a.Phase, a.Message = string(cellv1.RunFailed), rs.Status.Message
	case cr.Status.Phase == cellv1.RunSucceeded && (!a.Data || rs != nil && rs.Status.Phase == cellv1.RunCompleted):
		a.Phase, a.Step, a.Message = string(cellv1.RunSucceeded), "open", ""
	}
}

func (s *Server) startMoveIn(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req moveInRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	now, err := s.beginMove(r.Context(), req, c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, now)
	return nil
}

// beginMove starts the move of what req names, decided by c: an admin, or
// the installation (askedMove).
func (s *Server) beginMove(ctx context.Context, req moveInRequest, c *Caller) (*moveRun, error) {
	// One move at a time in the cell: its pod holds the lock while it runs.
	unlock, free, err := s.tryLock(ctx, lockMoving)
	if err != nil {
		return nil, err
	}
	started := false
	defer func() {
		if free && !started {
			unlock()
		}
	}()
	last, err := s.lastMove(ctx)
	if err != nil {
		return nil, err
	}
	if !free || last != nil && last.Run.Ended == nil && !last.stopped() {
		what := "An export"
		if last != nil && last.Run.Ended == nil {
			what = moveName(last.Run.Folder)
		}
		return nil, errorf(http.StatusConflict, "Something is coming in right now | %s is being brought in, and only one thing comes in at a time. | Wait until it is done; its progress shows here.", what)
	}
	src, err := s.moveSource(ctx, req)
	if err != nil {
		return nil, err
	}
	p, err := s.movePlan(ctx, src)
	if err != nil {
		return nil, err
	}
	if src.seal != nil {
		// What the installer was given goes: only what follows from it stays.
		if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.SealSecret, map[string][]byte{cell.SealFolderKey: []byte(src.folder), cell.SealKeyKey: src.seal, cell.SealGivenKey: nil}); err != nil {
			return nil, err
		}
	}
	run := &moveRun{Folder: src.folder, From: src.index.Cell, By: c.Username, Started: s.now(), Phase: string(cellv1.RunRunning), Apps: p.Apps}
	steps := []string{"groups", "people", "settings", "knowledge", "mail", "apps"}
	if src.fromBackups() {
		// App backups hold the apps alone; the preview says what stays.
		steps = []string{"apps"}
	}
	for _, name := range steps {
		run.Steps = append(run.Steps, moveStep{Name: name, Phase: string(cellv1.RunPending)})
	}
	v := &moveShared{Run: run, ByID: c.ID}
	if last != nil && last.Run.Folder == src.folder {
		// The same export again: whom it made still wait for their invite,
		// and mail it brought stays deleted where its owner deleted it.
		v.People, v.Boxes = last.People, last.Boxes
	}
	s.holdMove(v)
	affects(ctx, "export/"+src.folder)
	actionDetail(ctx, fmt.Sprintf("from %s: %s, %s", src.index.Cell, count(len(p.Apps), "app", "apps"), count(p.People.New, "person", "people")))
	started = true
	go func() {
		defer unlock()
		s.moveIn(context.WithoutCancel(ctx), src, p, c)
	}()
	now, _, err := s.moveNow(ctx)
	return now, err
}

// moveIn brings everything of src in, step by step; a step that fails is
// marked and the others go on. Steps that ended before a restart stay.
func (s *Server) moveIn(ctx context.Context, src *moveSource, p *movePreview, c *Caller) {
	steps := []struct {
		name string
		run  func(context.Context, *moveSource, *movePreview, *Caller) error
	}{
		{"groups", s.moveGroups}, {"people", s.movePeople}, {"settings", s.moveSettings},
		{"knowledge", s.moveKnowledge}, {"mail", s.moveMail}, {"apps", s.moveApps},
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(moveBeat):
				s.moving.flush()
			}
		}
	}()
	failed := false
	for _, st := range steps {
		runs := false
		s.moving.step(st.name, func(m *moveStep) {
			failed = failed || m.Phase == string(cellv1.RunFailed)
			if runs = m.open(); runs {
				m.Phase, m.Message, m.Done = string(cellv1.RunRunning), "", 0
			}
		})
		if !runs {
			continue
		}
		s.moving.flush()
		err := cell.Try(ctx, func(ctx context.Context) error { return st.run(ctx, src, p, c) })
		s.moving.step(st.name, func(m *moveStep) {
			m.Phase = string(cellv1.RunCompleted)
			if err != nil {
				m.Phase, m.Message, failed = string(cellv1.RunFailed), err.Error(), true
				s.log().Warn("move", "folder", src.folder, "step", st.name, "error", err)
			}
		})
		s.moving.flush()
	}
	s.moving.mu.Lock()
	defer s.moving.mu.Unlock()
	now := s.now()
	s.moving.run.Ended, s.moving.run.Phase = &now, string(cellv1.RunCompleted)
	if failed {
		s.moving.run.Phase = string(cellv1.RunFailed)
	}
	s.moving.publish(true)
}

func (s *Server) moveGroups(ctx context.Context, src *moveSource, _ *movePreview, _ *Caller) error {
	have, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return err
	}
	s.moving.step("groups", func(m *moveStep) { m.Total = int64(len(src.groups)) })
	// Departments before their teams.
	groups := slices.Clone(src.groups)
	slices.SortStableFunc(groups, func(a, b keycloak.Group) int {
		return boolInt(a.Parent != "") - boolInt(b.Parent != "")
	})
	for _, g := range groups {
		if !slices.ContainsFunc(have, func(h keycloak.Group) bool { return h.Name == g.Name }) {
			if _, err := s.Identity.CreateGroup(ctx, keycloak.Group{Name: g.Name, Title: g.Title, App: g.App}); err != nil {
				return fmt.Errorf("group %s: %w", g.Name, err)
			}
		}
		if g.Kind != "" || g.Parent != "" {
			if _, err := s.Identity.SetGroupStructure(ctx, g.Name, g.Kind, g.Parent); err != nil {
				return fmt.Errorf("group %s: %w", g.Name, err)
			}
		}
		s.moving.step("groups", func(m *moveStep) { m.Done++ })
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// movePeople makes each person of the export who is not here yet, with
// the account id apps know them by and their groups; they get no
// password: the invites let each set their own.
func (s *Server) movePeople(ctx context.Context, src *moveSource, p *movePreview, _ *Caller) error {
	here := func(x exportPerson) bool { return slices.Contains(p.People.Here, x.Username) }
	var bring []exportPerson
	// Their names are written before the first is made: after a restart
	// that tells who this move made from who was here before it.
	s.moving.mu.Lock()
	for _, x := range src.people {
		made := slices.Contains(s.moving.people, x.Username)
		if x.Machine || here(x) && (!made || s.moving.run.Resumed == 0) {
			continue
		}
		bring = append(bring, x)
		if !made {
			s.moving.people = append(s.moving.people, x.Username)
		}
	}
	s.moving.publish(true)
	s.moving.mu.Unlock()
	s.moving.step("people", func(m *moveStep) { m.Total = int64(len(bring)) })
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return err
	}
	var failed []string
	for _, x := range bring {
		in := slices.DeleteFunc(slices.Clone(x.Groups), func(g string) bool {
			return !slices.ContainsFunc(groups, func(h keycloak.Group) bool { return h.Name == g })
		})
		u := keycloak.User{Username: x.Username, Name: x.Name, Email: x.Email, Groups: in, UID: x.ID}
		if !here(x) {
			if _, err := s.Identity.CreateUser(ctx, u, ""); err != nil {
				failed = append(failed, x.Username+" ("+err.Error()+")")
				continue
			}
		}
		// The apps come after the people: whoever is from outside is let in to
		// them before their sign-in is there (E-939), and to none that ran
		// here already, which only bears the name.
		for _, a := range x.Apps {
			if !slices.ContainsFunc(p.Apps, func(m moveApp) bool { return m.Name == a && m.What == "bring" }) {
				continue
			}
			if err := s.Identity.LetIn(ctx, a, nil, nil, x.Username); err != nil {
				failed = append(failed, x.Username+" in "+a+" ("+err.Error()+")")
			}
		}
		if x.Locked {
			if _, err := s.Identity.LockUser(ctx, x.Username); err != nil {
				failed = append(failed, x.Username+" ("+err.Error()+")")
			}
		}
		s.moving.step("people", func(m *moveStep) { m.Done++ })
	}
	if len(failed) > 0 {
		return fmt.Errorf("not brought in: %s", strings.Join(failed, ", "))
	}
	return nil
}

func (s *Server) moveSettings(ctx context.Context, src *moveSource, _ *movePreview, _ *Caller) error {
	f := src.settings
	if f == nil {
		return errors.New("the export holds no settings")
	}
	s.moving.step("settings", func(m *moveStep) { m.Total = 3 })
	// What the settings page would refuse stays as this cell has it; the
	// rest comes, and the step says what stayed.
	var kept []string
	data := map[string]string{}
	if err := f.Backups.check(); err != nil {
		kept = append(kept, "backups ("+err.Error()+")")
	} else {
		data[cell.RetentionKey], data[cell.KeepCopiesKey] = strconv.Itoa(f.Backups.RetentionDays), strconv.Itoa(f.Backups.KeepCopies)
	}
	if err := checkEvery(f.Every); err != nil {
		kept = append(kept, "the export schedule ("+err.Error()+")")
	} else {
		data[exportEveryKey] = f.Every
	}
	if len(data) > 0 {
		if err := s.patchConfig(ctx, cell.BackupSettings, data); err != nil {
			return err
		}
	}
	s.moving.step("settings", func(m *moveStep) { m.Done++ })
	// An export from before E-1674 says nothing of restarts.
	f.Updates.Restarts = cmp.Or(f.Updates.Restarts, cell.DefaultUpdateWindow.Restarts)
	if u := f.Updates; u.Valid() != "" {
		kept = append(kept, "the update window ("+u.Valid()+")")
	} else if err := s.patchConfig(ctx, cell.Updates, u.Data()); err != nil {
		return err
	}
	// An export from before E-891 says nothing: the cell keeps its own.
	if slices.Contains(cell.RoundRhythms, f.Rounds) {
		if err := s.patchConfig(ctx, cell.Rounds, map[string]string{"every": f.Rounds}); err != nil {
			return err
		}
	}
	s.moving.step("settings", func(m *moveStep) { m.Done++ })
	if f.LoginPolicy != nil {
		if _, err := s.Identity.SetLoginPolicy(ctx, *f.LoginPolicy); err != nil {
			return err
		}
	}
	s.moving.step("settings", func(m *moveStep) { m.Done++ })
	if len(kept) > 0 {
		return fmt.Errorf("the export's values were out of range, so this cell kept its own: %s", strings.Join(kept, "; "))
	}
	return nil
}

// readersHere are an entry's readers with the accounts of this cell. A
// person the move made kept their id. Someone who was here before it, such as
// the admin who installed this cell, has the same username and another one.
func readersHere(readers []string, people []exportPerson, users []keycloak.User) []string {
	out := slices.Clone(readers)
	for i, r := range out {
		id, ok := strings.CutPrefix(r, person)
		if !ok || slices.ContainsFunc(users, func(u keycloak.User) bool { return u.UID == id }) {
			continue
		}
		p := slices.IndexFunc(people, func(p exportPerson) bool { return p.ID == id && !p.Machine })
		if p < 0 {
			continue
		}
		if u := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == people[p].Username && !u.Machine }); u >= 0 {
			out[i] = person + users[u].UID
		}
	}
	return out
}

// moveKnowledge adds what people and agents shared, under the same owner
// and readers; an entry whose owner did not come stays out.
func (s *Server) moveKnowledge(ctx context.Context, src *moveSource, _ *movePreview, _ *Caller) error {
	if len(src.knowledge) == 0 {
		return nil
	}
	if s.ContextIndex == nil {
		return errors.New("this cell keeps no knowledge")
	}
	s.moving.step("knowledge", func(m *moveStep) { m.Total = int64(len(src.knowledge)) })
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	var missing int
	// The titles each owner had here before, as often as they had them: a
	// move before brought those. Titles repeat ("Meeting notes"), so each
	// stands for one entry of the export.
	before := map[string]map[string]int{}
	for _, e := range src.knowledge {
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == e.OwnerID })
		if i < 0 {
			// Someone here already, such as the admin who installed this
			// cell, under the same username and a new account.
			i = slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == e.Owner && !u.Machine })
		}
		if i < 0 {
			missing++
			continue
		}
		owner := users[i].UID
		if before[owner] == nil {
			have, err := s.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: owner, Owners: []string{owner}, Limit: 1000000, NoBody: true})
			if err != nil {
				return err
			}
			before[owner] = map[string]int{}
			for _, h := range have {
				before[owner][h.Title]++
			}
		}
		if before[owner][e.Title] > 0 {
			before[owner][e.Title]--
			s.moving.step("knowledge", func(m *moveStep) { m.Done++ })
			continue
		}
		if _, err := s.ContextIndex.AddContextEntry(ctx, store.ContextEntry{Title: e.Title, Body: e.Body, Ref: e.Ref, App: e.App,
			Owner: users[i].Username, OwnerID: owner, Readers: readersHere(e.Readers, src.people, users), ReviewBy: e.ReviewBy}); err != nil {
			return fmt.Errorf("entry %q: %w", e.Title, err)
		}
		s.moving.step("knowledge", func(m *moveStep) { m.Done++ })
	}
	if missing > 0 {
		return fmt.Errorf("%s out: their owners did not come", count(missing, "entry stays", "entries stay"))
	}
	return nil
}

// moveMail makes each person's mailbox and imports what their folders do
// not hold yet, so a move that runs again adds nothing twice, and mail that
// arrived here meanwhile keeps nothing old out (E-631).
func (s *Server) moveMail(ctx context.Context, src *moveSource, p *movePreview, _ *Caller) error {
	if len(src.boxes) == 0 {
		return nil
	}
	if p.Mail.Why != "" {
		return errors.New(p.Mail.Why)
	}
	archive := s.Mailboxes.(MailArchive)
	s.moving.step("mail", func(m *moveStep) { m.Total = p.Mail.Messages })
	if err := s.mailRuns(ctx); err != nil {
		return err
	}
	have, err := s.Mailboxes.List(ctx)
	if err != nil {
		return err
	}
	var failed []string
	for _, b := range src.boxes {
		// Only this move writes boxes, so it reads them without mu.
		whole := slices.Contains(s.moving.boxes, b.Username)
		if whole && slices.ContainsFunc(have, func(m stalwart.Mailbox) bool { return m.Name == b.Username }) {
			s.moving.step("mail", func(m *moveStep) { m.Done += b.Messages })
			continue
		}
		if err := s.moveMailbox(ctx, src, archive, have, b); err != nil {
			failed = append(failed, b.Username+" ("+err.Error()+")")
			continue
		}
		if !whole {
			s.moving.mu.Lock()
			s.moving.boxes = append(s.moving.boxes, b.Username)
			s.moving.publish(true)
			s.moving.mu.Unlock()
		}
	}
	s.syncMailboxes(ctx)
	if len(failed) > 0 {
		return fmt.Errorf("not all mail came: %s", strings.Join(failed, ", "))
	}
	return nil
}

func (s *Server) moveMailbox(ctx context.Context, src *moveSource, archive MailArchive, have []stalwart.Mailbox, b cell.ExportMailbox) error {
	at := slices.IndexFunc(have, func(m stalwart.Mailbox) bool { return m.Name == b.Username })
	// A mailbox this move made just before a restart may lack the note
	// whose it is.
	fresh := at >= 0 && !have[at].Created.Before(s.moving.run.Started.Truncate(time.Second))
	if at < 0 || fresh {
		// Also a locked person's: the move locked them, their mail comes.
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == b.Username && !u.Machine && !u.Superuser })
		if i < 0 {
			return fmt.Errorf("no person %s here", b.Username)
		}
		if fresh {
			err = s.patchConfig(ctx, cell.MailboxOwners, map[string]string{b.Username: ownerRecord(have[at], users[i].UID)})
		} else {
			_, err = s.newMailbox(ctx, b.Username, users[i])
		}
		if err != nil {
			return err
		}
	}
	account, err := archive.AccountID(ctx, b.Username)
	if err != nil {
		return err
	}
	folders, err := archive.Folders(ctx, account)
	if err != nil {
		return err
	}
	for _, f := range b.Folders {
		// The new server's folder of the same role takes the mail.
		path := f.Name
		if i := slices.IndexFunc(folders, func(x stalwart.Folder) bool { return f.Role != "" && x.Role == f.Role }); i >= 0 {
			path = folders[i].Path
		}
		id, err := archive.EnsureFolder(ctx, account, path, f.Role)
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
		held, err := archive.Held(ctx, account, id)
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
		body, _, err := src.st.Get(ctx, src.folder, "mail/"+b.Username+"/"+f.File)
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
		err = stalwart.ReadMbox(body, func(m stalwart.Message, raw []byte) error {
			if k := stalwart.KeyOf(m, raw); held[k] > 0 {
				held[k]--
			} else if err := archive.Import(ctx, account, id, m, raw); err != nil {
				return err
			}
			s.moving.step("mail", func(m *moveStep) { m.Done++ })
			return nil
		})
		_ = body.Close()
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
	}
	return nil
}

// moveApps installs each app the plan brings, as the admin who started
// the move decided: databases first, which other apps may share.
func (s *Server) moveApps(ctx context.Context, src *moveSource, p *movePreview, c *Caller) error {
	var bring []string
	for _, a := range p.Apps {
		if a.What == "bring" {
			bring = append(bring, a.Name)
		}
	}
	last := func(name string) int {
		app := src.apps[name]
		return boolInt(app == nil || app.Spec.Needs.Database == nil)
	}
	slices.SortStableFunc(bring, func(a, b string) int { return last(a) - last(b) })
	s.moving.step("apps", func(m *moveStep) { m.Total = int64(len(bring)) })
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes, client.MatchingLabels{cellv1.LabelMovedIn: src.folder}); err != nil {
		return err
	}
	var failed []string
	for _, name := range bring {
		// This move recorded its install before a restart, or an earlier one
		// did and it still runs: that one goes on.
		at := slices.IndexFunc(changes.Items, func(cr cellv1.ChangeRequest) bool {
			return cr.Spec.App == name && (!cr.CreationTimestamp.Time.Before(s.moving.run.Started.Truncate(time.Second)) || !cr.Status.Phase.Ended())
		})
		var err error
		if at < 0 {
			err = s.bringApp(ctx, src, name, c)
		} else if cr := &changes.Items[at]; cr.Spec.Approval.Decision == "" {
			err = s.approveNew(ctx, cr.Name, c, movedReason(src))
		}
		if err != nil {
			failed = append(failed, name+" ("+err.Error()+")")
			continue
		}
		s.moving.step("apps", func(m *moveStep) { m.Done++ })
	}
	if len(failed) > 0 {
		return fmt.Errorf("not installed: %s", strings.Join(failed, ", "))
	}
	return nil
}

// bringApp records the app's install, marked as brought in from the
// export, and decides it: the admin who started the move decided it then.
func (s *Server) bringApp(ctx context.Context, src *moveSource, name string, c *Caller) error {
	app := src.apps[name]
	if app == nil {
		return errors.New("its backups are not in the backup target any more")
	}
	spec := app.Spec
	// As an install from a manifest: the export is the company's own, and
	// still the same rules hold.
	if err := nameWorks(name); err != nil {
		return err
	}
	if spec.OwnTrial() || spec.CopyOf != nil {
		return errors.New("a personal app or a copy does not move")
	}
	if spec.IsAssistant() {
		// Its person signs it in again. What the accounts of a lost cell still
		// say of its old sign-in would have it start without one.
		if err := s.Identity.RemoveOwnAssistant(ctx, keycloak.AssistantPrefix+name); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
			return identityError(err)
		}
	}
	if err := checkPlatformAPI(&spec); err != nil {
		return err
	}
	if err := s.subdomainFree(ctx, name, spec.Access.Subdomains()...); err != nil {
		return err
	}
	if err := s.domainsFree(ctx, name, nil, &spec); err != nil {
		return err
	}
	if err := s.officeFree(ctx, nil, &spec); err != nil {
		return err
	}
	if err := s.Kube.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, client.DryRunAll); err != nil {
		return err
	}
	if _, _, err := s.placeMoved(ctx, &spec); err != nil {
		return err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	reason := "bring " + name + " in from export " + src.folder + " of " + src.index.Cell
	meta := metav1.ObjectMeta{GenerateName: name + "-install-", Labels: map[string]string{cellv1.LabelMovedIn: src.folder}}
	if b := src.backups[name]; b != "" {
		reason = "restore " + name + " from its backup " + b + " of a lost cell"
		meta.Annotations = map[string]string{cellv1.AnnotationMovedInBackup: b}
	}
	requester := cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	if c.Username == byInstallation {
		requester.Kind = "Operator"
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: meta,
		Spec: cellv1.ChangeRequestSpec{App: name, Action: "install", Risk: "low", Reason: reason,
			Patch: &apiextensionsv1.JSON{Raw: raw}, Requester: requester, Approval: cellv1.Approval{Required: true}},
	}
	if err := s.Kube.Create(ctx, cr); err != nil {
		return err
	}
	err = s.approveNew(ctx, cr.Name, c, movedReason(src))
	return err
}

// movedReason is why an app's install of a move is approved.
func movedReason(src *moveSource) string {
	return "brought in with the move from " + cmp.Or(src.index.Cell, "a lost cell's backups")
}

type moveInvite struct {
	Username string     `json:"username"`
	Mailed   bool       `json:"mailed"`
	Link     string     `json:"link,omitempty"`
	Password string     `json:"password,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
	Error    string     `json:"error,omitempty" said:"platform"`
}

// sendMoveInvites invites everyone the move brought in who has not signed
// in yet: each sets a new password, and a second factor where required.
func (s *Server) sendMoveInvites(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.moveView(r.Context())
	if err != nil {
		return err
	}
	if len(v.Waiting) == 0 {
		return errorf(http.StatusConflict, "Nobody waits for an invite | Everyone who came along has signed in, or nobody came along. | Nothing to do here.")
	}
	out := []moveInvite{}
	for _, name := range v.Waiting {
		affects(r.Context(), "user/"+name)
		inv, err := s.invite(r.Context(), name, inviteValid)
		x := moveInvite{Username: name, Mailed: inv.Mailed, Link: inv.Link, Password: inv.Password}
		if err != nil {
			x.Error = err.Error()
		}
		if !inv.Expires.IsZero() {
			e := inv.Expires.UTC()
			x.Expires = &e
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
