package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The own apps of people, as admins oversee them (E-500).

// ownPolicy says who may start own apps: admins, or everyone once the cell
// has every wall a member's app needs (E-191). Missing names the walls it
// lacks; while one is missing only admins may, whatever was set.
type ownPolicy struct {
	Who     string   `json:"who"`
	Missing []string `json:"missing" said:"platform"`
}

func (s *Server) ownPolicy(ctx context.Context) (ownPolicy, error) {
	p := ownPolicy{Who: "admins", Missing: []string{}}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return p, err
	}
	if m := cfg.AppsDomainProblem(); m != "" {
		p.Missing = append(p.Missing, m)
	}
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, &cm); client.IgnoreNotFound(err) != nil {
		return p, err
	}
	if cm.Data["who"] != "admins" && len(p.Missing) == 0 {
		p.Who = "everyone"
	}
	return p, nil
}

func (s *Server) setOwnPolicy(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Who string `json:"who"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Who != "admins" && req.Who != "everyone" {
		return errorf(http.StatusBadRequest, "who: admins or everyone")
	}
	p, err := s.ownPolicy(r.Context())
	if err != nil {
		return err
	}
	if req.Who == "everyone" && len(p.Missing) > 0 {
		return errorf(http.StatusConflict, "Not everyone can start own apps yet | Own apps answer under a domain of their own, so none of them reads along in the console: %s. | Whoever set up this cell gives its installer a second domain. | raw: CELL_APPS_DOMAIN", strings.Join(p.Missing, "; "))
	}
	if err := s.patchConfig(r.Context(), cell.OwnAppsPolicy, map[string]string{"who": req.Who}); err != nil {
		return err
	}
	p.Who = req.Who
	writeJSON(w, http.StatusOK, p)
	return nil
}

type ownAppView struct {
	Name  string    `json:"name"`
	Title string    `json:"title"`
	Owner string    `json:"owner"`
	Phase string    `json:"phase"`
	URL   string    `json:"url,omitempty"`
	Since time.Time `json:"since"`
	// Reaches is what it gets past its own walls, in plain words: the
	// internet, the models, a copy of company data.
	Reaches []string `json:"reaches" said:"platform"`
}

type ownAppsView struct {
	Policy ownPolicy `json:"policy"`
	// PerPerson is how many own apps one person runs at most.
	PerPerson int          `json:"perPerson"`
	Apps      []ownAppView `json:"apps"`
	// Spent is what each person's own apps spent on models this month, in
	// Currency; Limit what each may (0: no limit set).
	Spent    map[string]float64 `json:"spent"`
	Limit    float64            `json:"limit"`
	Currency string             `json:"currency"`
}

// listOwnApps shows admins every person's own apps, newest first, with what
// each reaches and what their owners spent.
func (s *Server) listOwnApps(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var (
		p    ownPolicy
		apps cellv1.AppList
		b    Budget
		sp   Spent
	)
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) { p, err = s.ownPolicy(ctx); return },
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) {
			if b, err = s.budget(ctx); err != nil {
				return err
			}
			sp, err = s.spent(ctx, b)
			return err
		},
	); err != nil {
		return err
	}
	out := ownAppsView{Policy: p, PerPerson: ownAppsPerPerson, Apps: []ownAppView{}, Spent: map[string]float64{}, Limit: b.OwnApps, Currency: b.Currency}
	for _, a := range apps.Items {
		// Assistants show under Everyone's assistants (E-506).
		if !a.Spec.OwnTrial() {
			continue
		}
		out.Apps = append(out.Apps, ownAppView{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Owner: a.Spec.Owner, Phase: string(a.Status.Phase), URL: a.Status.URL, Since: a.CreationTimestamp.UTC(), Reaches: reaches(&a)})
		out.Spent[a.Spec.Owner] = sp.People[a.Spec.Owner]
	}
	slices.SortFunc(out.Apps, func(x, y ownAppView) int { return y.Since.Compare(x.Since) })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// myOwnApps is what a person's own apps are to them (E-500): whether they
// may start one and why not, theirs with what each reaches, and what waits
// for their answer. DecideAt is the console's page where they answer and
// remove one, or tell their assistant to (E-710); an app acting for them
// neither decides what an own app reaches nor takes its data.
type myOwnApps struct {
	May       bool         `json:"may"`
	Why       string       `json:"why,omitempty" said:"platform"`
	PerPerson int          `json:"perPerson"`
	Apps      []ownAppView `json:"apps"`
	Waiting   []ownWait    `json:"waiting"`
	Starting  []ownStart   `json:"starting"`
	Failed    []ownStart   `json:"failed"`
	DecideAt  string       `json:"decideAt"`
}

// ownStart is a start of the person's own app on its way, or one that
// failed: where it is, and what only they or an admin can do for it.
type ownStart struct {
	Deploy  string    `json:"deploy"`
	App     string    `json:"app"`
	Stage   string    `json:"stage"`
	Summary string    `json:"summary" said:"mixed"`
	At      time.Time `json:"at"`
	// Question is what it waits for, when it waits for something other
	// than a yes or no (those are in waiting).
	Question string `json:"question,omitempty" said:"mixed"`
	// Credentials are the values it waits for, none set yet: only the
	// person knows them (setDeployCredentials).
	Credentials []cellv1.DeployCredential `json:"credentials,omitempty"`
	// Held: a check of its packages stopped it, and an admin decides.
	Held bool `json:"held,omitempty"`
	// Again: againDeploy without a body runs it anew from its source.
	Again bool `json:"again,omitempty"`
}

// failedFor is how long a failed start stays on the person's list.
const failedFor = 7 * 24 * time.Hour

// startOf is where d, a start of an own app, stands.
func startOf(d *cellv1.Deploy) ownStart {
	at := d.CreationTimestamp.UTC()
	if n := len(d.Status.History); n > 0 {
		at = d.Status.History[n-1].At.UTC()
	}
	st := ownStart{Deploy: d.Name, App: d.Spec.Start.Name, Stage: d.Status.Stage, Summary: d.Status.Summary, At: at,
		Held: d.Status.HeldAt != "", Again: slices.Contains([]string{"git", "image", "app"}, d.Spec.Input.Kind)}
	if d.Status.Stage == cellv1.DeployWaitingForYou {
		st.Question = d.Status.Question
		for _, c := range d.Status.Credentials {
			if !c.Set && !c.Optional {
				st.Credentials = append(st.Credentials, c)
			}
		}
	}
	return st
}

// ownWait is a start of the person's own app that waits for their answer.
type ownWait struct {
	Deploy   string        `json:"deploy"`
	App      string        `json:"app"`
	Question string        `json:"question" said:"mixed"`
	Asks     []cellv1.Wish `json:"asks"`
}

func (s *Server) getMyOwnApps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	out := myOwnApps{May: true, PerPerson: ownAppsPerPerson, Apps: []ownAppView{}, Waiting: []ownWait{}, Starting: []ownStart{}, Failed: []ownStart{}, DecideAt: "https://" + cfg.Host("console") + "/own"}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Spec.Owner != c.Username || !a.Spec.OwnTrial() {
			continue
		}
		v := ownAppView{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Owner: a.Spec.Owner, Phase: string(a.Status.Phase), URL: a.Status.URL, Since: a.CreationTimestamp.UTC(), Reaches: reaches(&a)}
		out.Apps = append(out.Apps, v)
	}
	slices.SortFunc(out.Apps, func(x, y ownAppView) int { return y.Since.Compare(x.Since) })
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return err
	}
	for _, d := range starting(deploys.Items, c.Username) {
		if d.Spec.Start.ByID != c.ID {
			continue // an earlier account's of the same name
		}
		if d.Status.Stage == cellv1.DeployWaitingForYou && len(d.Status.Asks) > 0 {
			out.Waiting = append(out.Waiting, ownWait{Deploy: d.Name, App: d.Spec.Start.Name, Question: d.Status.Question, Asks: d.Status.Asks})
		} else {
			out.Starting = append(out.Starting, startOf(&d))
		}
	}
	out.Failed = failedStarts(deploys.Items, c, time.Now())
	if err := s.mayStartPersonal(ctx, c, "personal"); err != nil {
		out.May, out.Why = false, err.Error()
	} else if err := s.ownAppsLeft(ctx, c.Username, ""); err != nil {
		out.May, out.Why = false, err.Error()
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// reaches is what an own app gets past its own walls, in plain words.
func reaches(a *cellv1.App) []string {
	out := []string{}
	for _, g := range gains(a.Name, &a.Spec, asNamed) {
		// What it runs is no way out of its walls.
		if g.Wide && !strings.HasPrefix(g.ID, "image/") && !slices.Contains(out, g.Says) {
			out = append(out, g.Says)
		}
	}
	return out
}

// memberDeploys are the routes a person who is no admin calls to run an own
// app once everyone may (E-500). Deciding on malware, the manifest and the
// capabilities stay admins' and agents'.
var memberDeploys = map[string]bool{
	"GET /v0/deploys": true, "POST /v0/deploys": true, "POST /v0/deploys/upload": true,
	"GET /v0/deploys/{name}": true, "GET /v0/deploys/{name}/files": true, "GET /v0/deploys/{name}/tree": true,
	"POST /v0/deploys/{name}/start": true, "POST /v0/deploys/{name}/adjust": true, "POST /v0/deploys/{name}/allow": true,
	"POST /v0/deploys/{name}/cancel": true, "POST /v0/deploys/{name}/again": true,
	"PUT /v0/deploys/{name}/updates": true, "PUT /v0/deploys/{name}/credentials": true,
}

// memberMay lets a person who is no admin deploy once everyone may start
// own apps: their own deploys only, which start as own apps (startFits);
// GET /v0/deploys lists only theirs. Anything it cannot read refuses. Also
// through an app acting for them, such as the office (E-445): appMay lets
// it call only what its manifest names and an assistant may, and a start
// through it is asked again (DeployStart.Assistant).
func (s *Server) memberMay(r *http.Request, c *Caller, rt route) bool {
	if !memberDeploys[rt.method+" "+rt.path] || c.Support != "" || c.Role == RoleAgent {
		return false
	}
	if p, err := s.ownPolicy(r.Context()); err != nil || p.Who != "everyone" {
		return false
	}
	name := r.PathValue("name")
	if rt.path == "/v0/deploys/upload" {
		name = r.URL.Query().Get("again") // its files follow up that deploy
	}
	if name == "" {
		return true
	}
	d, err := s.deploy(r.Context(), name)
	return err == nil && memberOwns(d, c)
}

// ownerCalls are what the owner of an own app calls beyond their role.
var ownerCalls = map[string]bool{
	"DELETE /v0/apps/{name}": true, "GET /v0/apps/{name}/removal": true, "GET /v0/changes/{name}": true, "POST /v0/changes/{name}/approve": true, "POST /v0/changes/{name}/reject": true,
}

// ownerMay lets a person remove an own app of theirs, and read and decide on
// its changes, whatever their role and whoever may start own apps now (E-500,
// E-892): it takes only what is theirs. Not an app acting for them: removing
// takes the app's data.
func (s *Server) ownerMay(r *http.Request, c *Caller, rt route) bool {
	call := rt.method + " " + rt.path
	if c.Support != "" || c.Via == ViaApp || c.Role == RoleAgent {
		return false
	}
	if !ownerCalls[call] {
		return false
	}
	name := r.PathValue("name")
	if strings.HasPrefix(rt.path, "/v0/changes/") {
		cr, err := s.change(r.Context(), name)
		if err != nil {
			return false
		}
		name = cr.Spec.App
	}
	app, err := s.app(r.Context(), name)
	return err == nil && app.Spec.Owner == c.Username && !app.Spec.IsAssistant()
}

// memberWhy says why a person who is no admin may not call a deploy route,
// and what to do; nil when it is no such route.
func (s *Server) memberWhy(r *http.Request, c *Caller, rt route) error {
	if !memberDeploys[rt.method+" "+rt.path] || c.Support != "" || c.Role == RoleAgent {
		return nil
	}
	if p, err := s.ownPolicy(r.Context()); err != nil || p.Who != "everyone" {
		return errorf(http.StatusForbidden, "Only an admin adds apps here | %s", onlyAdminsStart)
	}
	return errorf(http.StatusForbidden, "This app belongs to somebody else | You see and change only your own apps. | Ask the person it belongs to. | raw: deploy %s", r.PathValue("name"))
}

// onlyAdminsStart is why a person who is no admin starts no own app.
const onlyAdminsStart = "Only admins start own apps in this cell. An admin can let everyone, on the Apps page under People's own apps."

// memberOwns is whether d is a deploy of c's own app, or not started yet.
// A run the cell started for their app, such as a new commit's, is theirs
// too: it asks them what the new version wants to reach. Both by the
// account's ID, which a later account of the same name does not get.
func memberOwns(d *cellv1.Deploy, c *Caller) bool {
	st := d.Spec.Start
	return d.Spec.Requester.ID == c.ID && (st == nil || st.Mode == "personal") ||
		st != nil && st.Mode == "personal" && st.ByID == c.ID
}

// failedStarts are c's starts of own apps that failed within failedFor,
// newest first, each the latest of its app: one tried again since leaves.
func failedStarts(deploys []cellv1.Deploy, c *Caller, now time.Time) []ownStart {
	latest := map[string]time.Time{}
	for _, d := range deploys {
		if st := d.Spec.Start; st != nil && st.ByID == c.ID && d.CreationTimestamp.After(latest[st.Name]) {
			latest[st.Name] = d.CreationTimestamp.Time
		}
	}
	out := []ownStart{}
	for _, d := range deploys {
		st := d.Spec.Start
		if st == nil || st.Mode != "personal" || st.ByID != c.ID || d.Status.Stage != cellv1.DeployFailed || d.CreationTimestamp.Time.Before(latest[st.Name]) {
			continue
		}
		if f := startOf(&d); now.Sub(f.At) < failedFor {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(x, y ownStart) int { return y.At.Compare(x.At) })
	return out
}

// starting are person's own apps that are started and neither run nor
// ended: each counts against their five before it installs.
func starting(deploys []cellv1.Deploy, person string) []cellv1.Deploy {
	var out []cellv1.Deploy
	for _, d := range deploys {
		st := d.Spec.Start
		if st != nil && st.Owner == person && !d.Spec.Cancelled && !slices.Contains([]string{cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled}, d.Status.Stage) {
			out = append(out, d)
		}
	}
	return out
}
