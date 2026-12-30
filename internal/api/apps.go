package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// --- apps ------------------------------------------------------------------

type condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty" said:"platform"`
}

type appView struct {
	Name  string `json:"name"`
	UID   string `json:"uid"`
	Title string `json:"title,omitempty"`
	// Named says that the company gave it its title: that is what people here
	// call it, before any word for what it is for (E-1250).
	Named bool `json:"named,omitempty"`
	// UsedFor is the short word for what it is for (E-562), in the language
	// of who reads it (E-1135).
	UsedFor string `json:"usedFor,omitempty"`
	// Guests is what someone from outside sees in it and may do there, in
	// the language of who reads it (E-1163).
	Guests string `json:"guests,omitempty"`
	// Sealed: nobody else ever opens what a person keeps only for themselves
	// in it (E-627).
	Sealed  bool   `json:"sealed,omitempty"`
	Version string `json:"version"`
	// Digest fixes the image of Version (E-417); "" when it runs by tag.
	Digest         string         `json:"digest,omitempty"`
	RunningVersion string         `json:"runningVersion,omitempty"`
	Phase          string         `json:"phase"`
	URL            string         `json:"url,omitempty"`
	Owner          string         `json:"owner,omitempty"`
	Assistant      bool           `json:"assistant,omitempty"`
	CopyOf         *cellv1.CopyOf `json:"copyOf,omitempty"`
	ExpiresAt      *time.Time     `json:"expiresAt,omitempty"`
	Groups         []string       `json:"groups"`
	// Reach is from where people open it (E-528): anyone, signedIn or
	// network; empty for one nobody opens in a browser. Open: no login
	// asks who opens it, so groups cannot apply.
	Reach       string              `json:"reach"`
	Open        bool                `json:"open"`
	LastBackup  *lastBackup         `json:"lastBackup"`
	RestoreTest *cellv1.RestoreTest `json:"restoreTest,omitempty"`
	// RestoreTestHeld is why the last restore test could not run (E-476).
	RestoreTestHeld *cellv1.RestoreTestHeld `json:"restoreTestHeld,omitempty"`
	Conditions      []condition             `json:"conditions"`
	// Trouble is what is wrong with it in plain words, nil while nothing is.
	Trouble     *trouble                  `json:"trouble,omitempty"`
	Ports       []cellv1.PortStatus       `json:"ports"`
	Hosts       []cellv1.HostStatus       `json:"hosts"`
	Domain      *cellv1.DomainStatus      `json:"domain,omitempty"`
	Aliases     []cellv1.DomainStatus     `json:"aliases"`
	Certificate *cellv1.CertificateStatus `json:"certificate,omitempty"`
	Clients     []cellv1.ClientStatus     `json:"clients"`
	Downloads   []cellv1.Download         `json:"downloads"`
	Data        *cellv1.DataStatus        `json:"data,omitempty"`
	Mail        *cellv1.MailStatus        `json:"mail,omitempty"`
	// Without are the optional needs it runs without now (E-444).
	Without []cellv1.Without `json:"without"`
	// Credentials are the keys it reads, each with whether it is set;
	// never a value.
	Credentials []appCredential     `json:"credentials"`
	OfficeNames []cellv1.OfficeName `json:"officeNames,omitempty"`
	Spec        json.RawMessage     `json:"spec"`
	// CommandRules are the commands that run by themselves in the app, as
	// admins let them (E-531), in the order takeBackCommandRule numbers them.
	CommandRules []commandRuleView       `json:"commandRules"`
	Mailboxes    *cellv1.MailboxesStatus `json:"mailboxes,omitempty"`
	SFU          *cellv1.SFUStatus       `json:"sfu,omitempty"`
	// Setup is the manifest in the words of a deploy's start (E-255), where
	// the app's page changes it (E-361); nil for viewers.
	Setup *cellv1.DeploySetup `json:"setup,omitempty"`
	// FirstSignIn is how its first admin gets in (E-420), without values.
	FirstSignIn signInSummary `json:"firstSignIn"`
	// PlatformAPI are the operations the app calls for the person signed
	// in to it (E-445), in the contract's words.
	PlatformAPI []platformOp `json:"platformApi"`
	// AppTools are the other apps whose tools it uses for the person
	// signed in to it, UsedBy the apps that use its tools so (E-529).
	AppTools []appToolsUse `json:"appTools"`
	UsedBy   []appToolsUse `json:"usedBy"`
	// CutOff: the app is off the network, for a malicious package (E-463) or
	// for what the sensor saw it do (E-516).
	CutOff bool `json:"cutOff"`
	// BadPackage: it brings a package known as malicious that no admin let
	// through. Without it a cut-off has another cause; viewers are not told.
	BadPackage bool `json:"badPackage,omitempty"`
	// Malware is the nightly check of its packages; nil before the first,
	// and for viewers. Only the app alone carries it, not the list.
	Malware *malwareView `json:"malware,omitempty"`
	// Vulnerabilities is the last scan of its images for known
	// vulnerabilities (E-606); nil before the first, and for viewers. Only
	// the app alone carries it.
	Vulnerabilities *cellv1.VulnCheck `json:"vulnerabilities,omitempty"`
	// Purpose is what the app is for (E-464), for an app of the map.
	Purpose *readJobs `json:"purpose,omitempty"`
	// Knowledge is how its content reaches the context index (E-479); nil
	// for viewers. Only the app alone carries it.
	Knowledge *knowledgeView `json:"knowledge,omitempty"`
	// Adapted is set for an app that runs a changed copy of its project
	// (E-497); not for viewers.
	Adapted *adaptedSummary `json:"adapted,omitempty"`
	// Catalog is what the catalog has of an app that comes from it
	// (E-636), absent for one from anywhere else.
	Catalog *catalogVersion `json:"catalog,omitempty"`
	// Paused is set while an admin keeps the app paused (E-569).
	Paused *pauseView `json:"paused,omitempty"`
}

// pauseView says who paused an app and when, from the change that did
// (E-569); every role reads it, the reason not viewers (E-63).
type pauseView struct {
	Since  *time.Time `json:"since,omitempty"`
	By     string     `json:"by,omitempty"`
	Reason string     `json:"reason,omitempty" said:"mixed"`
}

// pausedOf is how a paused app came to be paused: the pause under way, which
// the app already stands still for, or else the newest that went through and
// after which nobody started it again. Empty when no change of it is left that
// says so.
func pausedOf(c *Caller, a *cellv1.App, changes []cellv1.ChangeRequest) *pauseView {
	if !a.Spec.Paused {
		return nil
	}
	v := &pauseView{}
	var last time.Time
	for _, cr := range changes {
		if cr.Spec.App != a.Name || cr.Status.AppUID != string(a.UID) || cr.Spec.Patch == nil {
			continue
		}
		pauses, ok := cellv1.PausePatch(cr.Spec.Patch.Raw)
		at := cr.Status.FinishedAt
		if cr.Status.Phase == cellv1.RunRunning && pauses {
			at = cr.Status.StartedAt
		} else if cr.Status.Phase != cellv1.RunSucceeded {
			continue
		}
		if !ok || at == nil || at.Time.Before(last) {
			continue
		}
		if last, v = at.Time, (&pauseView{}); pauses {
			v.Since, v.By, v.Reason = new(at.UTC()), cr.Spec.Requester.Name, cr.Spec.Reason
		}
	}
	if forViewer(c) {
		v.Reason = ""
	}
	return v
}

// pauses are the changes pausedOf reads, listed only when an app is paused.
func (s *Server) pauses(ctx context.Context, apps ...*cellv1.App) ([]cellv1.ChangeRequest, error) {
	if !slices.ContainsFunc(apps, func(a *cellv1.App) bool { return a.Spec.Paused }) {
		return nil, nil
	}
	var list cellv1.ChangeRequestList
	err := s.Kube.List(ctx, &list)
	return list.Items, err
}

// signInSummary is the way an app hands over its first admin login, and
// whether it waits for its setup (E-420). Reset: the manifest names the
// command that sets a new password (E-635).
type signInSummary struct {
	Way     string `json:"way"`
	Pending bool   `json:"pending"`
	Reset   bool   `json:"reset"`
}

type appCredential struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Optional    bool   `json:"optional,omitempty"`
	Without     string `json:"without,omitempty"`
	Set         bool   `json:"set"`
}

type commandRuleView struct {
	// Like is the command or call as it reads, <any> for each open word or
	// place.
	Like   string `json:"like" said:"platform"`
	User   string `json:"user,omitempty"`
	Effect string `json:"effect"`
	// Call tells a rule for calls inside the app (E-608), not commands.
	Call bool `json:"call,omitempty"`
}

type lastBackup struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

func viewApp(a *cellv1.App) (appView, error) {
	v := appView{Name: a.Name, UID: string(a.UID), Title: a.Spec.Title, Named: slices.Contains(a.Chosen(), "title"), UsedFor: a.Spec.UsedFor, Version: a.Spec.Version, Digest: string(a.Spec.Digests[a.Spec.Version]), RunningVersion: a.Status.Version,
		Phase: string(a.Status.Phase), URL: a.Status.URL, Groups: a.Spec.Access.Groups, Conditions: []condition{}, PlatformAPI: platformOps(a.Spec.Access.PlatformAPI),
		Ports: []cellv1.PortStatus{}, Hosts: []cellv1.HostStatus{}, Clients: []cellv1.ClientStatus{}, Aliases: []cellv1.DomainStatus{},
		Downloads: append([]cellv1.Download{}, a.Spec.Downloads...), CommandRules: []commandRuleView{}}
	for _, r := range a.Spec.CommandRules {
		v.CommandRules = append(v.CommandRules, commandRuleView{Like: r.Like(), User: r.User, Effect: r.Effect, Call: r.Call != nil})
	}
	// Port and host states follow names: until the operator has seen this
	// spec, a changed one would show the old one's state.
	if a.Status.ObservedGeneration == a.Generation {
		v.Ports = append(v.Ports, a.Status.Ports...)
		v.Hosts = append(v.Hosts, a.Status.Hosts...)
		v.Domain = a.Status.Domain
		v.Aliases = append(v.Aliases, a.Status.Aliases...)
		v.Certificate = a.Status.Certificate
		v.Clients = append(v.Clients, a.Status.Clients...)
	}
	if v.Groups == nil {
		v.Groups = []string{}
	}
	for _, c := range a.Status.Conditions {
		v.Conditions = append(v.Conditions, condition{Type: c.Type, Status: string(c.Status), Reason: c.Reason, Message: c.Message})
	}
	v.Trouble = troubleOf(a)
	if b := a.Status.LastBackup; b != nil {
		v.LastBackup = &lastBackup{Name: b.Name, At: b.At.Time}
	}
	v.RestoreTest, v.RestoreTestHeld = a.Status.RestoreTest, a.Status.RestoreTestHeld
	v.Owner, v.Assistant = a.Spec.Owner, a.Spec.IsAssistant()
	v.Reach, v.Open = reachOf(a), a.Spec.Open()
	v.CopyOf = a.Spec.CopyOf
	v.Data = a.Status.Data
	v.Mail = a.Status.Mail
	v.Without = append([]cellv1.Without{}, a.Status.Without...)
	v.Credentials = credentialsOf(a)
	v.Mailboxes = a.Status.Mailboxes
	v.SFU = a.Status.SFU
	v.OfficeNames = a.Status.OfficeNames
	if e := a.Status.ExpiresAt; e != nil {
		v.ExpiresAt = &e.Time
	}
	if f := a.Spec.FirstSignIn; f != nil {
		v.FirstSignIn.Way, v.FirstSignIn.Reset = f.Way, len(f.Reset) > 0
	}
	v.FirstSignIn.Pending = a.Spec.Guarded()
	v.CutOff = a.CutOff()
	raw, err := json.Marshal(a.Spec)
	v.Spec, v.Setup = raw, cellv1.SetupOf(&a.Spec)
	return v, err
}

// credentialsOf is what a reads of the keys people enter: an optional one
// is unset while the app goes without it (E-444), a required one while the
// app waits for it (E-199).
func credentialsOf(a *cellv1.App) []appCredential {
	out := []appCredential{}
	for _, c := range a.Spec.Needs.Credentials {
		set := !slices.ContainsFunc(a.Status.Without, func(w cellv1.Without) bool { return w.Need == "credential" && w.Name == c.Name })
		if !c.Optional {
			set = !slices.ContainsFunc(a.Status.Conditions, func(k metav1.Condition) bool {
				return k.Status == metav1.ConditionFalse && strings.HasPrefix(k.Message, "credentials: ") && slices.Contains(strings.Split(strings.TrimSuffix(strings.TrimPrefix(k.Message, "credentials: "), " not entered"), ", "), c.Name)
			})
		}
		out = append(out, appCredential{Name: c.Name, Description: c.Description, Optional: c.Optional, Without: c.Without, Set: set})
	}
	return out
}

func (s *Server) app(ctx context.Context, name string) (*cellv1.App, error) {
	var a cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errorf(http.StatusNotFound, "There is no such app | None here is called %q. It has another name, or was removed. | See what runs under Apps (listApps)", name)
		}
		return nil, err
	}
	return &a, nil
}

// Viewers see the state of the cell, not what it holds (E-63): a spec and a
// patch can carry configuration values, an agent's reason quotes logs as its
// evidence, and status messages can quote either or a container's output.
// Of the spec they keep how the app is reached; phases and reasons stay.
// Every person but an admin reads as a viewer, so a new role sees no more
// until it is given more.
func forViewer(c *Caller) bool {
	return c.Role != RoleAdmin && c.Role != RoleAgent || c.For != "" && c.For != RoleAdmin
}

// viewAppFor is a as c reads it. What an agent or a person's assistant reads
// reaches a model's provider: a secret's value in the spec stays back
// (E-103), and updateApp puts it back from the app.
func viewAppFor(c *Caller, a *cellv1.App, f *hostFirewall) (appView, error) {
	v, err := viewApp(a)
	f.on(a, v.Ports)
	if err == nil && c.toModel() {
		v.Spec = cell.WithholdJSON(v.Spec)
		// The setup in the words of the spec the model reads.
		var withheld cellv1.AppSpec
		if err := json.Unmarshal(v.Spec, &withheld); err != nil {
			return v, err
		}
		v.Setup = cellv1.SetupOf(&withheld)
	}
	if err != nil || !forViewer(c) {
		return v, err
	}
	v.Setup = nil
	for i := range v.Conditions {
		v.Conditions[i].Message = ""
	}
	if v.Trouble != nil {
		v.Trouble = &trouble{Error: v.Trouble.Error, Detail: "The admins see why, and the cell keeps trying by itself."}
	}
	// What it runs without, by need only: a message can name a person's
	// address, and the keys are the spec's.
	for i := range v.Without {
		v.Without[i].Name, v.Without[i].Message = "", ""
	}
	v.Credentials = []appCredential{}
	v.CommandRules = []commandRuleView{}
	for i := range v.Ports {
		v.Ports[i].Message = ""
	}
	// How the restore test went, not what the machines or the app said.
	if rt := v.RestoreTest; rt != nil {
		v.RestoreTest = &cellv1.RestoreTest{At: rt.At, Backup: rt.Backup, Passed: rt.Passed}
	}
	v.RestoreTestHeld = nil
	// Whether calls get through, not where its events go inside the cell.
	if s := v.SFU; s != nil {
		v.SFU = &cellv1.SFUStatus{URL: s.URL, Ready: s.Ready, TCPPort: s.TCPPort, UDPPort: s.UDPPort, Address: s.Address, Reach: s.Reach}
	}
	v.Spec, err = json.Marshal(map[string]any{"access": a.Spec.Access})
	return v, err
}

// listed says whether the app list shows a: not a person's assistant (E-506),
// not a restore test's copy, which nobody opens and which goes by itself (E-275),
// and only the task's app for an agent scoped to one (only, from agentApp).
func listed(a *cellv1.App, only string) bool {
	return (only == "" || a.Name == only) && !a.Spec.IsAssistant() && !a.Hidden()
}

// catalogVersion is the catalog's version of an app.
type catalogVersion struct {
	Version string `json:"version"`
	// Newer: it is newer than the one the app runs, so an update.
	Newer bool `json:"newer"`
	// Follows is how it gets new versions between the catalog's (E-640).
	Follows *catalogFollows `json:"follows,omitempty"`
}

func catalogVersionOf(a *cellv1.App, deploys []cellv1.Deploy, entries []cellv1.App, follows map[string]*catalogFollows) *catalogVersion {
	e := cell.CatalogOf(a, deploys, entries)
	if e == nil {
		return nil
	}
	return &catalogVersion{Version: e.Spec.Version, Newer: cell.NewerVersion(e.Spec.Version, a.Spec.Version), Follows: follows[e.Name]}
}

// specInList is an app's spec without what its files hold: that is most of
// it, and only the app's own page shows it. Their paths stay, so a spec taken
// from a list and sent back is refused instead of emptying the files.
func specInList(raw json.RawMessage) json.RawMessage {
	if !bytes.Contains(raw, []byte(`"content":`)) {
		return raw
	}
	var spec map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&spec) != nil {
		return raw
	}
	source, _ := spec["source"].(map[string]any)
	image, _ := source["image"].(map[string]any)
	files, _ := image["files"].([]any)
	for _, f := range files {
		if f, ok := f.(map[string]any); ok {
			delete(f, "content")
		}
	}
	if b, err := json.Marshal(spec); err == nil {
		return b
	}
	return raw
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), &only); err != nil {
		return err
	}
	asks := wanted(r)
	if asks != nil {
		// Nor does it learn from the app's task that no other does a job.
		if err := aboutTheCell(r.Context(), c); err != nil {
			return err
		}
	}
	var (
		list     cellv1.AppList
		deploys  cellv1.DeployList
		read     func(*cellv1.App) readJobs
		entries  []cellv1.App
		follows  map[string]*catalogFollows
		changes  []cellv1.ChangeRequest
		firewall *hostFirewall
	)
	if err := sideBySide(r.Context(),
		func(ctx context.Context) error { return s.Kube.List(ctx, &deploys) },
		func(ctx context.Context) (err error) { read, err = s.jobs(ctx); return },
		func(ctx context.Context) (err error) { entries, follows, err = s.updatesFrom(ctx, time.Now()); return },
		func(ctx context.Context) (err error) { firewall, err = s.firewall(ctx); return },
		func(ctx context.Context) (err error) {
			if err = s.Kube.List(ctx, &list); err != nil {
				return err
			}
			all := make([]*cellv1.App, len(list.Items))
			for i := range list.Items {
				all[i] = &list.Items[i]
			}
			changes, err = s.pauses(ctx, all...)
			return err
		},
	); err != nil {
		return err
	}
	out := []appView{}
	for i := range list.Items {
		a := &list.Items[i]
		// Assistants show on Your assistant (E-506).
		if !listed(a, only) {
			continue
		}
		v, err := viewAppFor(c, a, firewall)
		if err != nil {
			return err
		}
		if mapped(a) {
			v.Purpose = read(a).seenBy(c)
		}
		if asks != nil {
			// A personal app or a copy does no job of the company's, yet it
			// has a name.
			var does []job
			if v.Purpose != nil {
				does = v.Purpose.Capabilities
			}
			if !asks(a, does, entries) {
				continue
			}
		}
		if !forViewer(c) {
			v.Adapted = s.adaptedSummary(a, deploys.Items)
			v.BadPackage = badPackage(a, deploys.Items)
		}
		v.Catalog = catalogVersionOf(a, deploys.Items, entries, follows)
		v.UsedFor, v.Sealed = appWords(entries).usedFor(a, languageOf(r.Context())), appWords(entries).sealed(a)
		v.Guests = appWords(entries).guests(a, languageOf(r.Context()))
		appWords(entries).credentials(a, languageOf(r.Context()), &v)
		v.AppTools, v.UsedBy = s.appToolsOf(a, list.Items)
		v.Paused = pausedOf(c, a, changes)
		v.Spec = specInList(v.Spec)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	firewall, err := s.firewall(r.Context())
	if err != nil {
		return err
	}
	v, err := viewAppFor(c, a, firewall)
	if err != nil {
		return err
	}
	if mapped(a) {
		read, err := s.jobs(r.Context())
		if err != nil {
			return err
		}
		v.Purpose = read(a).seenBy(c)
	}
	if !forViewer(c) {
		v.Knowledge = s.knowledgeOf(r.Context(), a)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	v.AppTools, v.UsedBy = s.appToolsOf(a, apps.Items)
	var deploys cellv1.DeployList
	if err := s.Kube.List(r.Context(), &deploys); err != nil {
		return err
	}
	// Whoever looks after the app's changes sees how they stand, also as a
	// viewer: the mail leads here (E-497).
	if !forViewer(c) || mayReadAdaptation(r.Context(), c, a, adaptedOf(a, deploys.Items)) == nil {
		v.Adapted = s.adaptedSummary(a, deploys.Items)
	}
	if !forViewer(c) && a.Status.Malware != nil {
		v.Malware, v.BadPackage = appMalware(a, deploys.Items), badPackage(a, deploys.Items)
	}
	entries, follows, err := s.updatesFrom(r.Context(), time.Now())
	if err != nil {
		return err
	}
	v.Catalog = catalogVersionOf(a, deploys.Items, entries, follows)
	v.UsedFor, v.Sealed = appWords(entries).usedFor(a, languageOf(r.Context())), appWords(entries).sealed(a)
	v.Guests = appWords(entries).guests(a, languageOf(r.Context()))
	appWords(entries).credentials(a, languageOf(r.Context()), &v)
	if !forViewer(c) {
		v.Vulnerabilities = a.Status.Vulnerabilities
	}
	changes, err := s.pauses(r.Context(), a)
	if err != nil {
		return err
	}
	v.Paused = pausedOf(c, a, changes)
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) removeApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	q := r.URL.Query()
	deleteData := false
	if v := q.Get("deleteData"); v != "" {
		if deleteData, err = strconv.ParseBool(v); err != nil {
			return errorf(http.StatusBadRequest, "deleteData must be true or false")
		}
	}
	// An own app has no backups (E-189): data it left behind would be
	// nobody's and still fill the cell's disk.
	if app.Spec.Owner != "" {
		deleteData = true
	}
	if deleteData {
		goes, err := s.removal(r.Context(), c, &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: "remove", DeleteData: true}}, app)
		if err != nil {
			return err
		}
		if err := saidYes(r.Context(), c, goes.line()); err != nil {
			return err
		}
	}
	if app.Block() {
		var apps cellv1.AppList
		if err := s.Kube.List(r.Context(), &apps); err != nil {
			return err
		}
		var users []string
		for _, a := range apps.Items {
			if a.Spec.Needs.SharedDatabase == app.Name {
				users = append(users, a.Name)
			}
		}
		if len(users) > 0 {
			return errorf(http.StatusConflict, "This database is in use | %s belongs to %s. | Remove them or give them another database first.", app.Name, strings.Join(users, ", "))
		}
	}
	reason := q.Get("reason")
	if reason == "" {
		reason = "remove " + app.Name
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "remove", Reason: reason, Risk: "high", DeleteData: deleteData})
}

// restartApp rolls out new pods of the app as a change: spec and data stay,
// so the change takes no backup and has nothing to roll back.
func (s *Server) restartApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Reason string         `json:"reason"`
		Checks []cellv1.Check `json:"checks"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "restart " + app.Name
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "restart", Reason: req.Reason, Risk: "low",
		Checks: req.Checks})
}
