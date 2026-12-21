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

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/s3"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A move (E-508) brings a complete export into this cell: the groups and
// people with the ids apps know them by, the settings, the knowledge, the
// mail, and each app, installed from its manifest and filled by the
// operator from its part of the export.

// moving is the move this pod runs (E-508). It holds lockMoving while it
// runs, and every API pod reads it from the shared state (moveNow, E-620),
// written as each step starts and ends and at most once a second between.
type moving struct {
	mu  sync.Mutex
	run *moveRun
	// people are the usernames the move made.
	people []string
	// put writes it for every pod; putAt is when it last did.
	put   func(moveShared)
	putAt time.Time
}

// moveShared is the move as every pod reads it.
type moveShared struct {
	Run    *moveRun  `json:"run"`
	Apps   []moveApp `json:"apps"`
	People []string  `json:"people"`
}

// moveState names it in the shared state.
const moveState = "move"

// publish writes the move for every pod, now or once a second has passed.
// Callers hold mu.
func (m *moving) publish(now bool) {
	if m.put == nil || m.run == nil || !now && time.Since(m.putAt) < time.Second {
		return
	}
	m.putAt = time.Now()
	r := *m.run
	r.Steps = slices.Clone(r.Steps)
	m.put(moveShared{Run: &r, Apps: slices.Clone(r.Apps), People: slices.Clone(m.people)})
}

func (m *moving) flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.publish(true)
}

// moveNow is the move under way, or the last one, and the people it made.
// One that runs nowhere any more, its pod gone, ended there.
func (s *Server) moveNow(ctx context.Context) (*moveRun, []string, error) {
	s.moving.mu.Lock()
	if run := s.moving.run; run != nil && run.Ended == nil {
		defer s.moving.mu.Unlock()
		r := *run
		r.Steps, r.Apps = slices.Clone(r.Steps), slices.Clone(r.Apps)
		return &r, slices.Clone(s.moving.people), nil
	}
	s.moving.mu.Unlock()
	raw, err := s.shared().State(ctx, moveState)
	if err != nil {
		return nil, nil, dbDown(err)
	}
	if raw == nil {
		return nil, nil, nil
	}
	var v moveShared
	if err := json.Unmarshal(raw, &v); err != nil || v.Run == nil {
		return nil, nil, err
	}
	v.Run.Apps = v.Apps
	if v.Run.Ended == nil {
		unlock, free, err := s.tryLock(ctx, lockMoving)
		if err != nil {
			return nil, nil, err
		}
		if free {
			unlock()
			now := s.now()
			v.Run.Ended, v.Run.Phase = &now, string(cellv1.RunFailed)
			for i := range v.Run.Steps {
				if st := &v.Run.Steps[i]; st.Phase == string(cellv1.RunRunning) || st.Phase == string(cellv1.RunPending) {
					st.Phase, st.Message = string(cellv1.RunFailed), "The platform's API stopped while it ran: start the move again, and it takes what is not here yet."
				}
			}
		}
	}
	return v.Run, v.People, nil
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
	// Apps are the apps of the plan the move started with.
	Apps []moveApp `json:"-"`
}

// moveStep is one part of the move: groups, people, settings, knowledge,
// mail or apps.
type moveStep struct {
	Name    string `json:"name"`
	Phase   string `json:"phase"`
	Message string `json:"message,omitempty"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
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
}

// fromBackups tells a move from a lost cell's backups.
func (src *moveSource) fromBackups() bool { return src.folder == cell.MovedInBackups }

func (s *Server) readMoveSource(ctx context.Context, folder string) (*moveSource, error) {
	if !cell.ValidExportFolder(folder) {
		return nil, errorf(http.StatusBadRequest, "no export folder: %q", folder)
	}
	st, err := s.exportsStore(ctx)
	if err != nil {
		return nil, err
	}
	x, err := readIndex(ctx, st, folder)
	if errors.Is(err, s3.ErrNotFound) {
		return nil, errorf(http.StatusNotFound, "export %s is not in the backup target, or did not complete: it has no export.json", folder)
	} else if err != nil {
		return nil, errorf(http.StatusConflict, "%v", err)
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
		if err := json.Unmarshal(raw, out); err != nil {
			return errorf(http.StatusConflict, "%s of export %s: %v", key, folder, err)
		}
		return nil
	}
	var groups []struct {
		Name    string   `json:"name"`
		Members []string `json:"members"`
		Kind    string   `json:"kind,omitempty"`
		Parent  string   `json:"parent,omitempty"`
	}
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
		var app cellv1.App
		if err := yaml.UnmarshalStrict(raw, &app); err != nil {
			return nil, errorf(http.StatusConflict, "the manifest of %s in export %s: %v", a.Name, folder, err)
		}
		src.apps[a.Name] = &app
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
	Why   string `json:"why,omitempty"`
	Bytes int64  `json:"bytes"`
	// Data: it comes with data of its own, which a restore fills in.
	Data bool `json:"data"`
	// Keys is how many of its keys come along; Backup the backup it
	// comes from, on a move from a lost cell's backups.
	Keys   int64  `json:"keys,omitempty"`
	Backup string `json:"backup,omitempty"`
	// Phase and Message follow the move once it runs; Step is where it is:
	// install, keys, files, database, start, then open once it runs with
	// its data.
	Phase   string `json:"phase,omitempty"`
	Message string `json:"message,omitempty"`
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
		Why string `json:"why,omitempty"`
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
		case m.Spec.Source.Image != nil && strings.HasPrefix(m.Spec.Source.Image.Repository, cell.AppRegistry+"/"):
			a.What, a.Why = "skip", "its program was built in the old cell: deploy it here again from its source; its data stays in the export"
			if src.fromBackups() {
				a.Why = "its program was built in the old cell: deploy it here again from its source under the same name, then bring back its backup on its page"
			}
		}
		p.Apps = append(p.Apps, a)
	}
	return p, nil
}

// moveInRequest names what a move brings in: an export's folder, or a lost
// cell's backups in this target (E-522).
type moveInRequest struct {
	Folder  string `json:"folder"`
	Backups bool   `json:"backups"`
}

func (s *Server) moveSource(ctx context.Context, req moveInRequest) (*moveSource, error) {
	switch {
	case req.Backups && req.Folder != "":
		return nil, errorf(http.StatusBadRequest, "name an export's folder or backups, not both")
	case req.Backups:
		return s.readBackupSource(ctx)
	}
	return s.readMoveSource(ctx, req.Folder)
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
	// One move at a time in the cell: its pod holds the lock while it runs.
	unlock, free, err := s.tryLock(r.Context(), lockMoving)
	if err != nil {
		return err
	}
	if !free {
		what := "An export"
		if run, _, err := s.moveNow(r.Context()); err == nil && run != nil {
			what = moveName(run.Folder)
		}
		return errorf(http.StatusConflict, "%s is being brought in; wait until it ends", what)
	}
	started := false
	defer func() {
		if !started {
			unlock()
		}
	}()
	src, err := s.moveSource(r.Context(), req)
	if err != nil {
		return err
	}
	p, err := s.movePlan(r.Context(), src)
	if err != nil {
		return err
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
	s.moving.mu.Lock()
	s.moving.run, s.moving.people = run, nil
	s.moving.put = func(v moveShared) {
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
	s.moving.publish(true)
	s.moving.mu.Unlock()
	affects(r.Context(), "export/"+src.folder)
	actionDetail(r.Context(), fmt.Sprintf("from %s: %d apps, %d people", src.index.Cell, len(p.Apps), p.People.New))
	started = true
	go func() {
		defer unlock()
		s.moveIn(context.WithoutCancel(r.Context()), src, p, c)
	}()
	now, _, err := s.moveNow(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, now)
	return nil
}

// moveIn brings everything of src in, step by step; a step that fails is
// marked and the others go on.
func (s *Server) moveIn(ctx context.Context, src *moveSource, p *movePreview, c *Caller) {
	steps := []struct {
		name string
		run  func(context.Context, *moveSource, *movePreview, *Caller) error
	}{
		{"groups", s.moveGroups}, {"people", s.movePeople}, {"settings", s.moveSettings},
		{"knowledge", s.moveKnowledge}, {"mail", s.moveMail}, {"apps", s.moveApps},
	}
	failed := false
	for _, st := range steps {
		if src.fromBackups() && st.name != "apps" {
			continue
		}
		s.moving.step(st.name, func(m *moveStep) { m.Phase = string(cellv1.RunRunning) })
		s.moving.flush()
		err := st.run(ctx, src, p, c)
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
			if _, err := s.Identity.CreateGroup(ctx, keycloak.Group{Name: g.Name}); err != nil {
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
	s.moving.step("people", func(m *moveStep) { m.Total = int64(p.People.New) })
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return err
	}
	var failed []string
	for _, x := range src.people {
		if x.Machine || slices.Contains(p.People.Here, x.Username) {
			continue
		}
		in := slices.DeleteFunc(slices.Clone(x.Groups), func(g string) bool {
			return !slices.ContainsFunc(groups, func(h keycloak.Group) bool { return h.Name == g })
		})
		u := keycloak.User{Username: x.Username, Name: x.Name, Email: x.Email, Groups: in, UID: x.ID}
		if _, err := s.Identity.CreateUser(ctx, u, ""); err != nil {
			failed = append(failed, x.Username+" ("+err.Error()+")")
			continue
		}
		if x.Locked {
			if _, err := s.Identity.LockUser(ctx, x.Username); err != nil {
				failed = append(failed, x.Username+" ("+err.Error()+")")
			}
		}
		s.moving.mu.Lock()
		s.moving.people = append(s.moving.people, x.Username)
		s.moving.mu.Unlock()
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
	if u := f.Updates; u.Valid() != "" {
		kept = append(kept, "the update window ("+u.Valid()+")")
	} else if err := s.patchConfig(ctx, cell.Updates, map[string]string{"start": strconv.Itoa(u.Start), "hours": strconv.Itoa(u.Hours), "timeZone": u.TimeZone, "sourceUpdates": u.SourceUpdates}); err != nil {
		return err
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
		have, err := s.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: owner, Owners: []string{owner}, Limit: 1000000, NoBody: true})
		if err != nil {
			return err
		}
		// One of the title is there: a move before brought it.
		if slices.ContainsFunc(have, func(h store.ContextEntry) bool { return h.Title == e.Title }) {
			s.moving.step("knowledge", func(m *moveStep) { m.Done++ })
			continue
		}
		if _, err := s.ContextIndex.AddContextEntry(ctx, store.ContextEntry{Title: e.Title, Body: e.Body, Ref: e.Ref, App: e.App,
			Owner: users[i].Username, OwnerID: owner, Readers: e.Readers, ReviewBy: e.ReviewBy}); err != nil {
			return fmt.Errorf("entry %q: %w", e.Title, err)
		}
		s.moving.step("knowledge", func(m *moveStep) { m.Done++ })
	}
	if missing > 0 {
		return fmt.Errorf("%d entries stay out: their owners did not come", missing)
	}
	return nil
}

// moveMail makes each person's mailbox and imports their folders; a
// folder that holds mail here already is left alone, so a second move
// adds nothing twice.
func (s *Server) moveMail(ctx context.Context, src *moveSource, p *movePreview, _ *Caller) error {
	if len(src.boxes) == 0 {
		return nil
	}
	if p.Mail.Why != "" {
		return errors.New(p.Mail.Why)
	}
	archive := s.Mailboxes.(MailArchive)
	s.moving.step("mail", func(m *moveStep) { m.Total = p.Mail.Messages })
	have, err := s.Mailboxes.List(ctx)
	if err != nil {
		return err
	}
	var failed []string
	for _, b := range src.boxes {
		if err := s.moveMailbox(ctx, src, archive, have, b); err != nil {
			failed = append(failed, b.Username+" ("+err.Error()+")")
		}
	}
	s.syncMailboxes(ctx)
	if len(failed) > 0 {
		return fmt.Errorf("not all mail came: %s", strings.Join(failed, ", "))
	}
	return nil
}

func (s *Server) moveMailbox(ctx context.Context, src *moveSource, archive MailArchive, have []stalwart.Mailbox, b cell.ExportMailbox) error {
	if !slices.ContainsFunc(have, func(m stalwart.Mailbox) bool { return m.Name == b.Username }) {
		// Also a locked person's: the move locked them, their mail comes.
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == b.Username && !u.Machine && !u.Superuser })
		if i < 0 {
			return fmt.Errorf("no person %s here", b.Username)
		}
		if _, err := s.newMailbox(ctx, b.Username, users[i]); err != nil {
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
		if i := slices.IndexFunc(folders, func(x stalwart.Folder) bool { return x.Path == path }); i >= 0 && folders[i].Total > 0 {
			s.moving.step("mail", func(m *moveStep) { m.Done += f.Messages })
			continue
		}
		id, err := archive.EnsureFolder(ctx, account, path, f.Role)
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
		body, _, err := src.st.Get(ctx, src.folder, "mail/"+b.Username+"/"+f.File)
		if err != nil {
			return fmt.Errorf("folder %s: %w", f.Name, err)
		}
		err = stalwart.ReadMbox(body, func(m stalwart.Message, raw []byte) error {
			if err := archive.Import(ctx, account, id, m, raw); err != nil {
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
	slices.SortStableFunc(bring, func(a, b string) int {
		return boolInt(src.apps[a].Spec.Needs.Database == nil) - boolInt(src.apps[b].Spec.Needs.Database == nil)
	})
	s.moving.step("apps", func(m *moveStep) { m.Total = int64(len(bring)) })
	var failed []string
	for _, name := range bring {
		if err := s.bringApp(ctx, src, name, c); err != nil {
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
	spec := src.apps[name].Spec
	// As an install from a manifest: the export is the company's own, and
	// still the same rules hold.
	switch {
	case !appName.MatchString(name) || strings.HasPrefix(name, "cell-"):
		return fmt.Errorf("app name %q: lowercase letters, digits and dashes, not starting with cell-", name)
	case spec.Owner != "" || spec.CopyOf != nil:
		return errors.New("a personal app or a copy does not move")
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
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	reason := "bring " + name + " in from export " + src.folder + " of " + src.index.Cell
	meta := metav1.ObjectMeta{GenerateName: name + "-install-", Labels: map[string]string{cellv1.LabelMovedIn: src.folder}}
	if b := src.backups[name]; b != "" {
		reason = "bring " + name + " back from its backup " + b + " of a lost cell"
		meta.Annotations = map[string]string{cellv1.AnnotationMovedInBackup: b}
	}
	cr := &cellv1.ChangeRequest{
		ObjectMeta: meta,
		Spec: cellv1.ChangeRequestSpec{App: name, Action: "install", Risk: "low", Reason: reason,
			Patch: &apiextensionsv1.JSON{Raw: raw}, Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Approval: cellv1.Approval{Required: true}},
	}
	if err := s.Kube.Create(ctx, cr); err != nil {
		return err
	}
	_, err = s.approveNew(ctx, cr.Name, c, "brought in with the move from "+cmp.Or(src.index.Cell, "a lost cell's backups"))
	return err
}

type moveInvite struct {
	Username string     `json:"username"`
	Mailed   bool       `json:"mailed"`
	Link     string     `json:"link,omitempty"`
	Password string     `json:"password,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
	Error    string     `json:"error,omitempty"`
}

// sendMoveInvites invites everyone the move brought in who has not signed
// in yet: each sets a new password, and a second factor where required.
func (s *Server) sendMoveInvites(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.moveView(r.Context())
	if err != nil {
		return err
	}
	if len(v.Waiting) == 0 {
		return errorf(http.StatusConflict, "everyone the move brought in has signed in already, or no move ran since the platform last started")
	}
	out := []moveInvite{}
	for _, name := range v.Waiting {
		affects(r.Context(), "user/"+name)
		inv, err := s.invite(r.Context(), name, inviteValid, true)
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
