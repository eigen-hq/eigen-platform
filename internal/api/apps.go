package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	jsonpatch "github.com/evanphx/json-patch/v5"
	yamlv3 "go.yaml.in/yaml/v3"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// oneYAMLDocument returns the single document of a YAML file as JSON. A
// repeated key or a second document is an error: either would drop part of
// what the person wrote without a word. The yaml.v3 decoder splits the
// stream, whatever its line endings; the document is then converted as
// Kubernetes converts YAML, so a date stays the text it was.
func oneYAMLDocument(file string) ([]byte, error) {
	dec := yamlv3.NewDecoder(strings.NewReader(file))
	var doc yamlv3.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return []byte("null"), nil
		}
		return nil, err
	}
	var more yamlv3.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("one YAML document only")
	}
	one, err := yamlv3.Marshal(&doc)
	if err != nil {
		return nil, err
	}
	return yaml.YAMLToJSONStrict(one)
}

// --- catalog ---------------------------------------------------------------

func (s *Server) catalog() ([]cellv1.App, error) { return appcatalog.Entries(s.Catalog) }

func (s *Server) catalogEntry(name string) (*cellv1.App, error) {
	apps, err := s.catalog()
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].Name == name {
			return &apps[i], nil
		}
	}
	return nil, errorf(http.StatusNotFound, "the catalog has no app %q", name)
}

type catalogEntry struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	Auth        string `json:"auth"`
	Subdomain   string `json:"subdomain"`
	// What the cell gives the app, for a person to read before installing:
	// its database engine, the size of its volumes, a bucket.
	Database string `json:"database,omitempty"`
	Storage  string `json:"storage,omitempty"`
	Bucket   bool   `json:"bucket,omitempty"`
	// Knowledge: its content arrives in the cell's Knowledge (E-479).
	Knowledge bool `json:"knowledge,omitempty"`
	// The vendor's apps for people's devices (E-358).
	Downloads []cellv1.Download `json:"downloads"`
	// Capabilities are the jobs it does (E-464).
	Capabilities []job `json:"capabilities"`
	// PerPerson: each person switches their own copy on, under Your
	// assistant; nobody installs it for the company (E-502).
	PerPerson bool            `json:"perPerson,omitempty"`
	Manifest  json.RawMessage `json:"manifest,omitempty"`
}

func viewEntry(a *cellv1.App, full bool) (catalogEntry, error) {
	e := catalogEntry{Name: a.Name, Title: a.Spec.Title, Version: a.Spec.Version, Source: "image",
		Description: a.Annotations[cellv1.AnnotationDescription], Category: a.Annotations[cellv1.AnnotationCategory],
		Auth: a.Spec.Access.Auth.Mode, Subdomain: a.Spec.Access.Subdomain, Bucket: a.Spec.Needs.Bucket, Knowledge: a.Spec.Needs.Context,
		Downloads: append([]cellv1.Download{}, a.Spec.Downloads...), Capabilities: jobsOf(catalogJobs(a)), PerPerson: a.Annotations[cellv1.AnnotationPerPerson] == "true"}
	if a.Spec.Source.Helm != nil {
		e.Source = "helm"
	}
	if d := a.Spec.Needs.Database; d != nil {
		e.Database = d.Engine
	}
	var size resource.Quantity
	for _, v := range a.Spec.Needs.Volumes {
		size.Add(v.Size)
	}
	if !size.IsZero() {
		e.Storage = size.String()
	}
	if full {
		raw, err := json.Marshal(a.Spec)
		if err != nil {
			return e, err
		}
		e.Manifest = raw
	}
	return e, nil
}

func (s *Server) listCatalog(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	apps, err := s.catalog()
	if err != nil {
		return err
	}
	out := []catalogEntry{}
	for i := range apps {
		e, err := viewEntry(&apps[i], false)
		if err != nil {
			return err
		}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getCatalogEntry(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app, err := s.catalogEntry(r.PathValue("name"))
	if err != nil {
		return err
	}
	e, err := viewEntry(app, true)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

// --- apps ------------------------------------------------------------------

type condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type appView struct {
	Name    string `json:"name"`
	UID     string `json:"uid"`
	Title   string `json:"title,omitempty"`
	Version string `json:"version"`
	// Digest fixes the image of Version (E-417); "" when it runs by tag.
	Digest         string              `json:"digest,omitempty"`
	RunningVersion string              `json:"runningVersion,omitempty"`
	Phase          string              `json:"phase"`
	URL            string              `json:"url,omitempty"`
	Owner          string              `json:"owner,omitempty"`
	CopyOf         *cellv1.CopyOf      `json:"copyOf,omitempty"`
	ExpiresAt      *time.Time          `json:"expiresAt,omitempty"`
	Groups         []string            `json:"groups"`
	LastBackup     *lastBackup         `json:"lastBackup"`
	RestoreTest    *cellv1.RestoreTest `json:"restoreTest,omitempty"`
	// RestoreTestHeld is why the last restore test could not run (E-476).
	RestoreTestHeld *cellv1.RestoreTestHeld   `json:"restoreTestHeld,omitempty"`
	Conditions      []condition               `json:"conditions"`
	Ports           []cellv1.PortStatus       `json:"ports"`
	Hosts           []cellv1.HostStatus       `json:"hosts"`
	Domain          *cellv1.DomainStatus      `json:"domain,omitempty"`
	Aliases         []cellv1.DomainStatus     `json:"aliases"`
	Certificate     *cellv1.CertificateStatus `json:"certificate,omitempty"`
	Clients         []cellv1.ClientStatus     `json:"clients"`
	Downloads       []cellv1.Download         `json:"downloads"`
	Data            *cellv1.DataStatus        `json:"data,omitempty"`
	Mail            *cellv1.MailStatus        `json:"mail,omitempty"`
	// Without are the optional needs it runs without now (E-444).
	Without []cellv1.Without `json:"without"`
	// Credentials are the keys it reads, each with whether it is set;
	// never a value.
	Credentials []appCredential         `json:"credentials"`
	OfficeNames []cellv1.OfficeName     `json:"officeNames,omitempty"`
	Spec        json.RawMessage         `json:"spec"`
	Mailboxes   *cellv1.MailboxesStatus `json:"mailboxes,omitempty"`
	SFU         *cellv1.SFUStatus       `json:"sfu,omitempty"`
	// Setup is the manifest in the words of a deploy's start (E-255), where
	// the app's page changes it (E-361); nil for viewers.
	Setup *cellv1.DeploySetup `json:"setup,omitempty"`
	// FirstSignIn is how its first admin gets in (E-420), without values.
	FirstSignIn signInSummary `json:"firstSignIn"`
	// PlatformAPI are the operations the app calls for the person signed
	// in to it (E-445), in the contract's words.
	PlatformAPI []platformOp `json:"platformApi"`
	// CutOff: the app is off the network for a malicious package (E-463).
	CutOff bool `json:"cutOff"`
	// Malware is the nightly check of its packages; nil before the first,
	// and for viewers. Only the app alone carries it, not the list.
	Malware *malwareView `json:"malware,omitempty"`
	// Purpose is what the app is for (E-464), for an app of the map.
	Purpose *readJobs `json:"purpose,omitempty"`
	// Knowledge is how its content reaches the context index (E-479); nil
	// for viewers. Only the app alone carries it.
	Knowledge *knowledgeView `json:"knowledge,omitempty"`
	// Adapted is set for an app that runs a changed copy of its project
	// (E-497); not for viewers.
	Adapted *adaptedSummary `json:"adapted,omitempty"`
}

// signInSummary is the way an app hands over its first admin login, and
// whether it waits for its setup (E-420).
type signInSummary struct {
	Way     string `json:"way"`
	Pending bool   `json:"pending"`
}

type appCredential struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Optional    bool   `json:"optional,omitempty"`
	Without     string `json:"without,omitempty"`
	Set         bool   `json:"set"`
}

type lastBackup struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

func viewApp(a *cellv1.App) (appView, error) {
	v := appView{Name: a.Name, UID: string(a.UID), Title: a.Spec.Title, Version: a.Spec.Version, Digest: string(a.Spec.Digests[a.Spec.Version]), RunningVersion: a.Status.Version,
		Phase: string(a.Status.Phase), URL: a.Status.URL, Groups: a.Spec.Access.Groups, Conditions: []condition{}, PlatformAPI: platformOps(a.Spec.Access.PlatformAPI),
		Ports: []cellv1.PortStatus{}, Hosts: []cellv1.HostStatus{}, Clients: []cellv1.ClientStatus{}, Aliases: []cellv1.DomainStatus{},
		Downloads: append([]cellv1.Download{}, a.Spec.Downloads...)}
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
	if b := a.Status.LastBackup; b != nil {
		v.LastBackup = &lastBackup{Name: b.Name, At: b.At.Time}
	}
	v.RestoreTest, v.RestoreTestHeld = a.Status.RestoreTest, a.Status.RestoreTestHeld
	v.Owner = a.Spec.Owner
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
		v.FirstSignIn.Way = f.Way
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
			return nil, errorf(http.StatusNotFound, "no app %q", name)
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

// viewAppFor is a as c reads it. What an agent reads reaches the model
// provider: a secret's value in the spec stays back (E-103), and updateApp
// puts it back from the app.
func viewAppFor(c *Caller, a *cellv1.App) (appView, error) {
	v, err := viewApp(a)
	if err == nil && c.Role == RoleAgent {
		v.Spec = cell.WithholdJSON(v.Spec)
		// The setup in the words of the spec the agent reads.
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
	// What it runs without, by need only: a message can name a person's
	// address, and the keys are the spec's.
	for i := range v.Without {
		v.Without[i].Name, v.Without[i].Message = "", ""
	}
	v.Credentials = []appCredential{}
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

// viewChangeFor is a change as the caller sees it. One of the kind the
// caller decides they see whole, as they must to decide, and still after
// the decision and the run (E-391); any other as a viewer.
func viewChangeFor(c *Caller, cr *cellv1.ChangeRequest, app *cellv1.App, mine bool, changes []cellv1.ChangeRequest) changeView {
	v := changeForAgent(c, viewChange(cr))
	v.Rollback = rollbackOf(cr, app)
	v.Tried = triedOn(cr, changes)
	v.MayDecide = mine && cr.Status.Phase == cellv1.RunWaitingForApproval && cr.Spec.Approval.Decision == ""
	if v.MayDecide {
		v.Revision = revisionOf(app)
	}
	// A rejection's reason is a person's words to the task (E-178): admins
	// read it here, a model (an agent, a person's assistant) hears it only
	// as that person's reply.
	if c.Role != RoleAdmin || c.Via != "" {
		v.Approval.Reason = ""
	}
	if mine || !forViewer(c) {
		return v
	}
	v.Patch, v.Replace, v.Message = json.RawMessage("null"), nil, ""
	// A check's message names pods and containers; viewers see the verdict.
	for i := range v.Checks {
		v.Checks[i].Message = ""
	}
	if v.Tried != nil {
		v.Tried.Message = ""
		for i := range v.Tried.Checks {
			v.Tried.Checks[i].Message = ""
		}
	}
	if v.Requester.Kind == "Agent" {
		v.Reason = ""
	}
	return v
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), c, &only); err != nil {
		return err
	}
	asks := wanted(r)
	if asks != nil {
		// Nor does it learn from the app's task that no other does a job.
		if err := aboutTheCell(r.Context(), c); err != nil {
			return err
		}
	}
	var list cellv1.AppList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	read, err := s.jobs(r.Context())
	if err != nil {
		return err
	}
	var deploys cellv1.DeployList
	if !forViewer(c) {
		if err := s.Kube.List(r.Context(), &deploys); err != nil {
			return err
		}
	}
	out := []appView{}
	for i := range list.Items {
		a := &list.Items[i]
		// Assistants show on Your assistant (E-506).
		if only != "" && a.Name != only || a.Spec.IsAssistant() {
			continue
		}
		v, err := viewAppFor(c, a)
		if err != nil {
			return err
		}
		if mapped(a) {
			v.Purpose = read(a).seenBy(c)
		}
		if asks != nil && (v.Purpose == nil || !asks(a, v.Purpose.Capabilities)) {
			continue
		}
		v.Adapted = s.adaptedSummary(a, deploys.Items)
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
	v, err := viewAppFor(c, a)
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
		v.Malware = appMalware(a, deploys.Items)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// --- changes to apps -------------------------------------------------------

// maxFailedChanges is how many changes of one task may fail or roll back
// before the agent proposes no more in it.
const maxFailedChanges = 3

// proposing serializes an agent's proposals: the checks of its task's
// changes and the new change happen as one step.
var proposing sync.Mutex

// record writes a ChangeRequest for the caller. A person decides it in a
// call of its own, unless a policy decides it here: a person's own change
// to their personal app (E-190), or an agent's change the operator can
// undo (E-95, E-205). A change pinned to an app runs on that app as it was
// read, or not at all.
func (s *Server) record(ctx context.Context, c *Caller, w http.ResponseWriter, spec cellv1.ChangeRequestSpec, pin ...*cellv1.App) error {
	// A person's assistant changes only on Your assistant (E-503): its
	// reach, settings and image are what the catalog reviewed. A restart
	// is anyone's who may, a removal an admin's (a person who leaves).
	var target cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &target); err != nil && !apierrors.IsNotFound(err) {
		return err
	} else if err == nil && target.Spec.IsAssistant() {
		switch {
		case spec.Action == "restart":
		case spec.Action == "remove" && c.Role == RoleAdmin:
			if err := s.Identity.RemoveOwnAssistant(ctx, keycloak.AssistantPrefix+target.Name); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
				return identityError(err)
			}
		default:
			return errorf(http.StatusForbidden, "%s is %s's assistant: it changes only on Your assistant", target.Name, target.Spec.Owner)
		}
	}
	spec.Requester = cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	spec.Approval = cellv1.Approval{Required: true}
	if c.Role == RoleAgent {
		// An agent proposes changes only for the app its task is about,
		// and for that app's copy (E-319).
		task := taskOf(ctx)
		target, err := s.changeTarget(ctx, spec, task)
		if err != nil {
			return err
		}
		// Under its Agent's name; the task names the account.
		spec.Requester = cellv1.Requester{Kind: "Agent", Name: agentOf(ctx).Name}
		spec.Task = task.Name
		// The news of each change wakes the task again (E-109): a cap keeps
		// changes that do not work from going round without end. The lock
		// holds until the change exists, so parallel calls see each other.
		// ponytail: one lock for one API replica; a lease if it ever scales.
		proposing.Lock()
		defer proposing.Unlock()
		var changes cellv1.ChangeRequestList
		if err := s.Kube.List(ctx, &changes); err != nil {
			return err
		}
		n, open, rejected := 0, false, false
		ended := []cellv1.RunPhase{cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunRolledBack, cellv1.RunRejected}
		var last *cellv1.ChangeRequest
		for i, cr := range changes.Items {
			if f := cr.Status.FinishedAt; cr.Spec.App == spec.App && f != nil && cr.Status.Phase != cellv1.RunRejected && (last == nil || last.Status.FinishedAt.Before(f)) {
				last = &changes.Items[i]
			}
			// Another task's change that applied itself may yet fail too.
			if cr.Spec.App == spec.App && cr.Spec.Approval.By == cellv1.PolicyAutonomy && !slices.Contains(ended, cr.Status.Phase) {
				open = true
			}
			if cr.Spec.Task != task.Name {
				continue
			}
			switch cr.Status.Phase {
			case cellv1.RunFailed, cellv1.RunRolledBack:
				n++
			case cellv1.RunRejected:
				// Set aside for another option (E-247): no verdict on it.
				rejected = rejected || cr.Spec.Approval.By != cellv1.PolicyExclusive
			case cellv1.RunSucceeded:
			default:
				open = true
			}
		}
		if n >= maxFailedChanges {
			return errorf(http.StatusConflict, "%d changes of task %s failed or rolled back: propose no more, answer with what they showed", n, task.Name)
		}
		// After one failed or a person rejected one, or while one has not
		// ended (it may yet fail), or one of the app that applied itself,
		// a person looks at the next; so too after
		// the app's last change applied itself and failed, whichever task
		// proposes the next (a diagnosis of that failure would repeat it).
		relapse := last != nil && last.Spec.Approval.By == cellv1.PolicyAutonomy &&
			(last.Status.Phase == cellv1.RunFailed || last.Status.Phase == cellv1.RunRolledBack)
		// A change of a copy applies itself also after another failed:
		// trying is what the copy is for (E-319).
		tries := target != nil && target.Spec.CopyOf != nil
		if (n == 0 && !open && !rejected && !relapse || tries) && spec.AppliesItselfOn(target) {
			ask, err := s.asksFirst(ctx, agentOf(ctx), task.Ancestors, spec.Action)
			if err != nil {
				return err
			}
			ok, app := false, &cellv1.App{}
			if !ask {
				if ok, err = s.appliesItself(ctx, spec, task, app); err != nil {
					return err
				}
			}
			if ok {
				spec.Approval.Decision, spec.Approval.By, spec.Approval.At = "Approved", cellv1.PolicyAutonomy, &metav1.Time{Time: s.now()}
				// It runs only on the app as it was judged here; an install
				// has none.
				if spec.Action != "install" {
					pin = append(pin, app)
				}
			}
		}
	}
	if c.Role != RoleAgent && spec.Action != "install" {
		// A person's own change to their personal app is theirs to decide
		// (E-190): recorded decided, by policy. The operator checks the
		// owner again before it runs.
		var app cellv1.App
		err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &app)
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		if next, ok, e := spec.Next(&app); err == nil && app.Spec.Owner != "" && e == nil && ok && next.Needs.ModelKey() && !app.Spec.Needs.ModelKey() {
			if err := s.ownModelsOpen(ctx, app.Spec.Owner); err != nil {
				return err
			}
		}
		if err == nil && app.Spec.Owner != "" && app.Spec.Owner == c.Username && spec.ForAdmin(&app) == "" {
			spec.Approval.Decision, spec.Approval.By, spec.Approval.At = "Approved", cellv1.PolicyPersonal, &metav1.Time{Time: s.now()}
		}
	}
	if c.Role == RoleAgent {
		// Other tasks read the change log: a private task's evidence stays
		// in the task (E-236). Read last: a parallel call may have marked it.
		task := taskOf(ctx)
		if t, err := s.task(ctx, task.Name); err != nil {
			return err
		} else if t.IsPrivate() {
			warn := ""
			if strings.HasSuffix(spec.Reason, reusesData+spec.App) {
				warn = reusesData + spec.App
			}
			spec.Reason = fmt.Sprintf("%s of %s by task %s, which read what only %s reads: its reasons stay in the task%s", cmp.Or(spec.Action, "update"), spec.App, task.Name, task.Requester.Name, warn)
		}
	}
	if spec.Risk == "" {
		spec.Risk = "medium"
	}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: spec.App + "-" + spec.Action + "-"}, Spec: spec}
	for _, a := range pin {
		cr.Annotations = map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(a.Generation, 10), cellv1.AnnotationAppUID: string(a.UID)}
	}
	affects(ctx, "app/"+spec.App)
	if err := s.Kube.Create(ctx, cr); err != nil {
		if apierrors.IsInvalid(err) {
			return errorf(http.StatusBadRequest, "%v", err)
		}
		return err
	}
	affects(ctx, "change/"+cr.Name)
	writeJSON(w, http.StatusAccepted, changeForAgent(c, viewChange(cr)))
	return nil
}

// asksFirst tells whether the agent, or one above its task (E-165), has
// a person decide this kind of change (E-205). An agent above that is
// gone counts as asking.
func (s *Server) asksFirst(ctx context.Context, agent *cellv1.Agent, ancestors []string, action string) (bool, error) {
	if slices.Contains(agent.Spec.AskFirst, action) {
		return true, nil
	}
	for _, name := range ancestors {
		var a cellv1.Agent
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); apierrors.IsNotFound(err) {
			return true, nil
		} else if err != nil {
			return false, err
		}
		if slices.Contains(a.Spec.AskFirst, action) {
			return true, nil
		}
	}
	return false, nil
}

// appliesItself tells whether an agent's change of a kind that applies
// itself does so for this app and task: what NeedsPerson leaves of an
// update or a restart, or an install onto no earlier installation's data:
// of a catalog app as the catalog has it (E-237), or of the copy of the
// task's app to try a change on, while the cell has room for it (E-460);
// and a task for someone who could make the change: the operator, or an
// active admin (E-91), not through their assistant.
func (s *Server) appliesItself(ctx context.Context, spec cellv1.ChangeRequestSpec, task taskRef, a *cellv1.App) (bool, error) {
	if spec.Action == "install" {
		fits := s.copyFits
		if spec.App != copyName(task.App) {
			fits = s.fromCatalog
		}
		if ok, err := fits(ctx, spec.Patch); err != nil || !ok {
			return false, err
		}
		var ns corev1.Namespace
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: "app-" + spec.App}, &ns); !apierrors.IsNotFound(err) {
			return false, err
		}
	} else {
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, a); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		if a.NeedsPerson(spec.Patch) {
			return false, nil
		}
		var pods corev1.PodList
		if err := s.appList(ctx, &pods, "app-"+a.Name); err != nil || cellv1.RunsLatest(podSpecs(pods.Items)...) {
			return false, err
		}
	}
	if via, err := s.viaAssistant(ctx, task.Name); err != nil || via {
		return false, err
	}
	switch task.Requester.Kind {
	case "Operator":
		return true, nil
	case "Human":
		// A locked admin keeps their groups: requesterOf counts only an
		// active account. A machine account in the admins is no person who
		// could decide.
		u, err := s.requesterOf(ctx, task.Requester)
		return err == nil && u != nil && RoleOf(u.Groups) == RoleAdmin && !u.Machine, err
	}
	return false, nil
}

// fromCatalog tells whether an install's spec is a catalog entry's with at
// most its subdomain chosen: other groups would open it to more people.
func (s *Server) fromCatalog(_ context.Context, patch *apiextensionsv1.JSON) (bool, error) {
	var spec cellv1.AppSpec
	if patch == nil || json.Unmarshal(patch.Raw, &spec) != nil {
		return false, nil
	}
	apps, err := s.catalog()
	if err != nil {
		return false, err
	}
	for _, e := range apps {
		e.Spec.Access.Subdomain = spec.Access.Subdomain
		raw, err := json.Marshal(e.Spec)
		if err != nil {
			return false, err
		}
		if bytes.Equal(raw, patch.Raw) {
			return true, nil
		}
	}
	return false, nil
}

// copyFits tells whether an install's spec is a copy (only copyApp makes
// one, of the app its task is about) of the app's newest backup, as an
// older one may hold what people deleted since, whose volumes and database fit on the
// machines' disks. A chart's volumes show only once it runs: a person
// decides.
func (s *Server) copyFits(ctx context.Context, patch *apiextensionsv1.JSON) (bool, error) {
	var spec cellv1.AppSpec
	if patch == nil || json.Unmarshal(patch.Raw, &spec) != nil || spec.CopyOf == nil || spec.Source.Helm != nil {
		return false, nil
	}
	backups, err := s.backupsOf(ctx, spec.CopyOf.App)
	if err != nil {
		return false, err
	}
	if i := slices.IndexFunc(backups, func(b backupView) bool { return b.Phase == string(cellv1.RunCompleted) }); i < 0 || backups[i].Name != spec.CopyOf.Backup {
		return false, nil
	}
	var need int64
	for _, v := range spec.Needs.Volumes {
		need += v.Size.Value()
	}
	if d := spec.Needs.Database; d != nil {
		size := d.Room()
		need += size.Value()
	}
	// ok is false without Longhorn: a local cell, whose disk nobody measures.
	room, ok, err := health.Room(ctx, s.Kube)
	return err == nil && (!ok || need <= room), err
}

func podSpecs(pods []corev1.Pod) []corev1.PodSpec {
	specs := make([]corev1.PodSpec, len(pods))
	for i, p := range pods {
		specs[i] = p.Spec
	}
	return specs
}

// changeForAgent is v as c reads it: what an agent reads reaches the model
// provider, so a secret's value in the patch stays back (E-103).
func changeForAgent(c *Caller, v changeView) changeView {
	if c.Role == RoleAgent {
		v.Patch = cell.WithholdJSON(v.Patch)
		if v.Replace != nil {
			v.Replace = cell.WithholdJSON(v.Replace)
		}
	}
	return v
}

// appName is what the App resource accepts as name.
var appName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

type installRequest struct {
	Catalog string `json:"catalog"`
	// Manifest is an app spec from elsewhere (an agent packaged it).
	Manifest json.RawMessage `json:"manifest"`
	// ManifestYAML is a manifest file as people write it and as the
	// catalog keeps it: an App with apiVersion, kind, metadata and spec.
	ManifestYAML string   `json:"manifestYaml"`
	Name         string   `json:"name"`
	Subdomain    string   `json:"subdomain"`
	Groups       []string `json:"groups"`
	Reason       string   `json:"reason"`
	// Checks the app must pass once installed (E-108).
	Checks []cellv1.Check `json:"checks"`
	// Database adds a database of the cell on its own under name (E-372):
	// no workload; apps use it by name in needs.sharedDatabase, clients
	// outside the cell by their logins (E-370).
	Database *cellv1.Database `json:"database"`
}

// reusesData warns an install's approvers, followed by the app's name, that
// data an earlier installation of the name left behind goes to the new app.
const reusesData = "; reuses the data (volumes, database, secrets) an earlier installation left in namespace app-"

func (s *Server) installApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	// A deploy's packer hands its manifest to the deploy, which installs it
	// as its person decided (E-187).
	if ref := taskOf(r.Context()); ref.Name != "" {
		t, err := s.task(r.Context(), ref.Name)
		if err != nil {
			return err
		}
		if d := t.Labels[cellv1.LabelDeploy]; d != "" {
			return errorf(http.StatusConflict, "task %s packages deploy %s: write the manifest with setDeployManifest, the deploy installs it", t.Name, d)
		}
	}
	var req installRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.ManifestYAML != "" {
		if len(req.Manifest) > 0 {
			return errorf(http.StatusBadRequest, "give manifest or manifestYaml, not both")
		}
		// Every key of the file is known: a typo or a wrong indent beside
		// spec would otherwise be dropped. The status of an exported App
		// is allowed and ignored.
		var doc struct {
			APIVersion string            `json:"apiVersion"`
			Kind       string            `json:"kind"`
			Metadata   metav1.ObjectMeta `json:"metadata"`
			Spec       json.RawMessage   `json:"spec"`
			Status     json.RawMessage   `json:"status"`
		}
		js, err := oneYAMLDocument(req.ManifestYAML)
		if err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		dec := json.NewDecoder(bytes.NewReader(js))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&doc); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		if doc.APIVersion != cellv1.GroupVersion.String() || doc.Kind != "App" || len(doc.Spec) == 0 || string(doc.Spec) == "null" {
			return errorf(http.StatusBadRequest, "manifest: an App with apiVersion %s, kind App and a spec, as in the catalog", cellv1.GroupVersion)
		}
		if req.Name == "" {
			req.Name = doc.Metadata.Name
		}
		req.Manifest = doc.Spec
	}
	var spec cellv1.AppSpec
	name, risk := req.Name, "low"
	switch {
	case req.Catalog != "" && len(req.Manifest) > 0, req.Database != nil && (req.Catalog != "" || len(req.Manifest) > 0):
		return errorf(http.StatusBadRequest, "give one of catalog, manifest or database")
	case req.Database != nil:
		if name == "" {
			return errorf(http.StatusBadRequest, "name is required with a database")
		}
		port := int32(5432)
		switch req.Database.Engine {
		case "postgres":
		case "mariadb", "mysql":
			// The database's name is the app's, dashes as underscores (E-301).
			if db := strings.ReplaceAll(name, "-", "_"); slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema"}, db) {
				return errorf(http.StatusBadRequest, "%s is the name of a schema the %s server keeps for itself: pick another name, such as %s-data", name, engineName(req.Database.Engine), name)
			}
			port = 3306
		default:
			return errorf(http.StatusBadRequest, "database: engine postgres, mariadb or mysql")
		}
		// No route serves it: its access only keeps the schema's shape.
		spec = cellv1.AppSpec{Title: name, Version: req.Database.Engine, Needs: cellv1.Needs{Database: req.Database},
			Access: cellv1.Access{Subdomain: "db-" + name, Port: port, Auth: cellv1.Auth{Mode: "none"}}}
		if req.Reason == "" {
			req.Reason = "add database " + name + ", for apps and clients to share"
		}
	case req.Catalog != "":
		entry, err := s.catalogEntry(req.Catalog)
		if err != nil {
			return err
		}
		if entry.Annotations[cellv1.AnnotationPerPerson] == "true" {
			return errorf(http.StatusConflict, "%s runs one copy per person: each person switches theirs on under Your assistant (POST /v0/me/assistant)", entry.Spec.Title)
		}
		spec = entry.Spec
		if name == "" {
			name = entry.Name
		}
		if req.Reason == "" {
			req.Reason = "install " + req.Catalog + " from the catalog"
		}
	case len(req.Manifest) > 0:
		// A value withheld from an agent has nothing to come back from.
		if _, err := cell.RestoreWithheld(req.Manifest, nil); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		dec := json.NewDecoder(bytes.NewReader(req.Manifest))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&spec); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		if name == "" {
			return errorf(http.StatusBadRequest, "name is required with a manifest")
		}
		// Nobody maintains this manifest: approvers must read it.
		risk = "high"
		if req.Reason == "" {
			req.Reason = "install " + name + " from a manifest that is not in the catalog"
		}
	default:
		return errorf(http.StatusBadRequest, "give catalog (an entry of GET /v0/catalog) or manifest")
	}
	if err := agentApp(r.Context(), c, &name); err != nil {
		return err
	}
	if !appName.MatchString(name) || strings.HasPrefix(name, "cell-") {
		return errorf(http.StatusBadRequest, "app name %q: lowercase letters, digits and dashes, at most 40, starting with a letter, not with cell- (the platform's)", name)
	}
	if _, err := s.app(r.Context(), name); err == nil {
		return errorf(http.StatusConflict, "app %q is already installed", name)
	}
	if req.Subdomain != "" {
		spec.Access.Subdomain = req.Subdomain
	}
	if req.Groups != nil {
		spec.Access.Groups = req.Groups
	}
	if spec.Owner != "" {
		return errorf(http.StatusBadRequest, "owner: personal apps come from a deploy (POST /v0/deploys)")
	}
	if spec.CopyOf != nil {
		return errorf(http.StatusBadRequest, "copyOf: a copy comes from POST /v0/apps/{name}/copy")
	}
	// An optional credential is entered on the app's page later (E-444).
	if slices.ContainsFunc(spec.Needs.Credentials, func(c cellv1.Credential) bool { return !c.Optional }) {
		return errorf(http.StatusBadRequest, "needs.credentials: people enter required ones on a deploy (POST /v0/deploys); optional ones on the app's page")
	}
	// Keys entered for an open deploy of the name are its app's, never one
	// installed here.
	if len(spec.Needs.Credentials) > 0 {
		var list cellv1.DeployList
		if err := s.Kube.List(r.Context(), &list); err != nil {
			return err
		}
		for _, d := range list.Items {
			ended := d.Spec.Cancelled || d.Status.Stage == cellv1.DeployCancelled || d.Status.Stage == cellv1.DeployFailed || d.Status.Stage == cellv1.DeployReady
			if st := d.Spec.Start; st != nil && st.Name == name && st.Owner == "" && !ended {
				return errorf(http.StatusConflict, "needs.credentials: deploy %s installs %s: finish or cancel it first", d.Name, name)
			}
		}
	}
	if err := s.subdomainFree(r.Context(), name, spec.Access.Subdomains()...); err != nil {
		return err
	}
	if err := s.domainsFree(r.Context(), name, nil, &spec); err != nil {
		return err
	}
	if err := s.officeFree(r.Context(), nil, &spec); err != nil {
		return err
	}
	// Nobody pinned or placed an own manifest's images yet (E-417).
	if len(req.Manifest) > 0 {
		if err := s.pinImages(r.Context(), name, &spec, "the manifest's images", "Check their names and tags"); err != nil {
			return err
		}
	}
	if err := checkPlatformAPI(&spec); err != nil {
		return err
	}
	// The cluster checks the app against its schema and rules without
	// creating it (the API's account may only do dry runs on apps), so a
	// wrong manifest is refused now, not after its approval.
	if err := s.Kube.Create(r.Context(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, client.DryRunAll); err != nil {
		switch {
		case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		case apierrors.IsAlreadyExists(err):
			return errorf(http.StatusConflict, "app %q is already installed", name)
		}
		return err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	// Data an earlier installation of the name left behind goes to the new
	// app, whatever it is: approvers must see that.
	if left, err := s.leftData(r.Context(), name); err != nil {
		return err
	} else if left {
		risk = "high"
		req.Reason += reusesData + name
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "install", Reason: req.Reason, Risk: risk,
		Patch: &apiextensionsv1.JSON{Raw: raw}, Checks: req.Checks})
}

// leftData is whether an earlier installation of the name left its data.
func (s *Server) leftData(ctx context.Context, name string) (bool, error) {
	err := s.Kube.Get(ctx, client.ObjectKey{Name: "app-" + name}, &corev1.Namespace{})
	return err == nil, client.IgnoreNotFound(err)
}

// subdomainFree refuses a subdomain another app serves, as its own or as an
// extra host (E-228). The deploy controller checks a deploy's manifest the
// same way, and the operator enforces it for changes approved side by side.
func (s *Server) subdomainFree(ctx context.Context, app string, subs ...string) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Name == app {
			continue
		}
		for _, sub := range a.Spec.Access.Subdomains() {
			if slices.Contains(subs, sub) {
				return errorf(http.StatusConflict, "subdomain %s is taken by app %s", sub, a.Name)
			}
		}
	}
	return nil
}

// domainFree refuses an own domain (E-330) the cell cannot serve or
// another app has, before anyone approves it; the operator waits for DNS.
func (s *Server) domainFree(ctx context.Context, app, domain string) error {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	if p := cfg.DomainProblem(domain); p != "" {
		return errorf(http.StatusConflict, "domain %s: %s", domain, p)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Name != app && slices.Contains(a.Spec.Access.Domains(), domain) {
			return errorf(http.StatusConflict, "domain %s is taken by app %s", domain, a.Name)
		}
	}
	return nil
}

// officeFree refuses, in words, an address of spec's needs.outbound that
// stays closed whatever a manifest says (E-419): outside the company's
// network, the cell's own network or one of its machines. A name the app
// held in was (nil for a new app) is not looked up again: the operator
// follows it and keeps its addresses while it does not resolve (E-424),
// so an office DNS that is down blocks no other change to the app.
func (s *Server) officeFree(ctx context.Context, was, spec *cellv1.AppSpec) error {
	if !slices.ContainsFunc(spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Address != "" }) {
		return nil
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	cellNet := cellv1.NetworkOf(nodes.Items)
	lookup := s.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	for _, o := range spec.Needs.Outbound {
		if _, why := o.Office(cellNet); o.Address != "" && why != "" {
			return errorf(http.StatusBadRequest, "needs.outbound: %s", why)
		}
		// A name is looked up now, so a name the cell cannot resolve or
		// one that points at what stays closed is refused at once (E-424).
		if !o.IsName() || was != nil && slices.ContainsFunc(was.Needs.Outbound, func(h cellv1.Outbound) bool { return h.Address == o.Address }) {
			continue
		}
		at, cancel := context.WithTimeout(ctx, 3*time.Second)
		addrs, err := cellv1.LookupAddrs(at, lookup, o.Address, cellNet.IPv6)
		cancel()
		if err != nil {
			return errorf(http.StatusBadRequest, "needs.outbound: %s", o.NotFound())
		}
		if why := o.Checked(addrs, cellNet); why != "" {
			return errorf(http.StatusBadRequest, "needs.outbound: %s", why)
		}
	}
	return nil
}

// domainsFree checks with domainFree the domain and aliases of spec that
// app did not hold in was (nil for a new app).
func (s *Server) domainsFree(ctx context.Context, app string, was, spec *cellv1.AppSpec) error {
	var had []string
	if was != nil {
		had = was.Access.Domains()
	}
	for _, d := range spec.Access.Domains() {
		if !slices.Contains(had, d) {
			if err := s.domainFree(ctx, app, d); err != nil {
				return err
			}
		}
	}
	return nil
}

type updateRequest struct {
	Patch  json.RawMessage `json:"patch"`
	Reason string          `json:"reason"`
	Checks []cellv1.Check  `json:"checks"`
	// pinned runs the change only on the app as it is now: its patch
	// was made from it.
	pinned bool
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req updateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	return s.update(w, r, c, app, req)
}

type setupRequest struct {
	Setup  *cellv1.DeploySetup `json:"setup"`
	Reason string              `json:"reason"`
}

// setAppSetup changes a running app with the switches of a deploy's start
// (E-255, E-361): the setup becomes a merge patch on its manifest, which
// goes through the app's approval as any update does.
func (s *Server) setAppSetup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req setupRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Setup == nil {
		return errorf(http.StatusBadRequest, "setup: what to change")
	}
	if err := secretSettings(req.Setup); err != nil {
		return err
	}
	next := app.Spec.DeepCopy()
	req.Setup.Apply(next)
	if next.Owner != "" {
		// A personal app stays one (E-189).
		(&cellv1.DeployStart{Owner: next.Owner, Name: next.Access.Subdomain}).Settle(next)
		next.KeepCopy(&app.Spec)
	}
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return err
	}
	want, err := json.Marshal(next)
	if err != nil {
		return err
	}
	patch, err := jsonpatch.CreateMergePatch(cur, want)
	if err != nil {
		return err
	}
	if string(patch) == "{}" {
		return errorf(http.StatusConflict, "app %s has this setup already", app.Name)
	}
	// The patch holds whole lists (ports, settings, storage) as they are
	// now: on a changed app it would drop what another change added.
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(req.Reason, "change the setup of "+app.Name), pinned: true})
}

// update records req as an update change of app, the way PATCH does.
func (s *Server) update(w http.ResponseWriter, r *http.Request, c *Caller, app *cellv1.App, req updateRequest) error {
	// An agent read the spec with its secrets withheld (viewAppFor).
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return err
	}
	sent := req.Patch
	if req.Patch, err = cell.RestoreWithheld(req.Patch, cur); err != nil {
		return errorf(http.StatusBadRequest, "patch: %v", err)
	}
	// A value restored is the one read now: an admin who changes it
	// before this change applies must not get the old one back.
	var pin []*cellv1.App
	if req.pinned || !bytes.Equal(sent, req.Patch) {
		pin = append(pin, app)
	}
	spec, err := checkPatch(app, req.Patch)
	if err != nil {
		return err
	}
	if err := growsOnly(app, spec); err != nil {
		return err
	}
	if err := s.officeFree(r.Context(), &app.Spec, spec); err != nil {
		return err
	}
	// Another image runs as the one its registry names now (E-417): the
	// change carries its digest, so a yes approves that image.
	if movesImage(&app.Spec, spec) {
		asked := spec.DeepCopy()
		if err := s.pinImages(r.Context(), app.Name, spec, "version "+spec.Version, "Check the version's tag at the registry"); err != nil {
			return err
		}
		var whole bool
		if req.Patch, whole, err = withPins(req.Patch, asked, spec); err != nil {
			return err
		}
		// A list it rewrites runs only on the app as it was read.
		if whole && len(pin) == 0 {
			pin = append(pin, app)
		}
	}
	if spec.SecondCopy && !app.Spec.SecondCopy {
		if req.Reason, err = s.secondCopy(r.Context(), app, spec, req.Reason); err != nil {
			return err
		}
	}
	if spec.Placement != app.Spec.Placement {
		if req.Reason, err = s.placementFits(r.Context(), app, spec, req.Reason); err != nil {
			return err
		}
	}
	if err := checkPlatformAPI(spec); err != nil {
		return err
	}
	// The cluster checks the changed app first (its ports, ...), so a
	// change it would refuse is refused before anyone approves it.
	// The operator writes the app's status meanwhile: a conflict checks
	// again on a fresh copy.
	next := app.DeepCopy()
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		next.Spec = *spec
		err := s.Kube.Update(r.Context(), next, client.DryRunAll)
		if apierrors.IsConflict(err) {
			if err := s.Kube.Get(r.Context(), client.ObjectKeyFromObject(app), next); err != nil {
				return err
			}
			// Only the status may have moved: the patch was built on this spec.
			if next.UID != app.UID || next.Generation != app.Generation {
				return errorf(http.StatusConflict, "app %s changed meanwhile: load it again", app.Name)
			}
		}
		return err
	})
	if apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
		return errorf(http.StatusBadRequest, "manifest: %v", err)
	} else if err != nil {
		return err
	}
	if err := s.domainsFree(r.Context(), app.Name, &app.Spec, spec); err != nil {
		return err
	}
	if subs := spec.Access.Subdomains(); !slices.Equal(subs, app.Spec.Access.Subdomains()) {
		if err := s.subdomainFree(r.Context(), app.Name, subs...); err != nil {
			return err
		}
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: req.Reason, Risk: patchRisk(req.Patch),
		Patch: &apiextensionsv1.JSON{Raw: req.Patch}, Checks: req.Checks}, pin...)
}

// movesImage tells whether next runs other images than was: another
// version, digest, repository, tag or container image.
func movesImage(was, next *cellv1.AppSpec) bool {
	a, b := was.Source.Image, next.Source.Image
	if b == nil || b.Repository == "" {
		return false
	}
	if a == nil || was.Version != next.Version || was.Digests[was.Version] != next.Digests[next.Version] ||
		a.Repository != b.Repository || a.Tag != b.Tag || len(a.Containers) != len(b.Containers) {
		return true
	}
	for i, c := range b.Containers {
		if c.Repository != a.Containers[i].Repository || c.Tag != a.Containers[i].Tag {
			return true
		}
	}
	return false
}

// resolve reads an image at its registry; the cell's built images where
// its machines pull them.
func (s *Server) resolve(ctx context.Context, ref string) (*oci.Image, error) {
	if s.Resolve != nil {
		return s.Resolve(ctx, ref)
	}
	res := &oci.Resolver{}
	if s.Registry != nil {
		res.Mirrors = map[string]string{cell.AppRegistry: cmp.Or(s.Registry.URL, oci.RegistryURL)}
	}
	return res.Resolve(ctx, ref)
}

// pinImages fixes the images of spec at their registries and places the app
// by them, as a deploy does (E-194, E-360, E-417), before anyone decides:
// what failed says what and what to try, and nothing is recorded. what
// names the images ("version 1.4.2"), check what to look at.
func (s *Server) pinImages(ctx context.Context, name string, spec *cellv1.AppSpec, what, check string) error {
	err := cell.PinImages(ctx, s.Kube, s.resolve, name, spec)
	var p cell.PlaceError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &p):
		return errorf(http.StatusConflict, "%s Nothing changed.", p.Why)
	case errors.Is(err, oci.ErrPermanent):
		return errorf(http.StatusConflict, "The registry has no image for %s that the cell can read. %s; nothing changed. (%v)", what, check, err)
	}
	return errorf(http.StatusBadGateway, "The registry did not answer for %s: nothing changed, try again in a minute. (%v)", what, err)
}

// withPins adds to patch what pinning made of asked in pinned: the
// version's digest, a container's tag@digest, the architectures. whole
// tells whether it rewrites more than the digests (a list goes whole).
func withPins(patch json.RawMessage, asked, pinned *cellv1.AppSpec) (json.RawMessage, bool, error) {
	from, err := json.Marshal(asked)
	if err != nil {
		return nil, false, err
	}
	to, err := json.Marshal(pinned)
	if err != nil {
		return nil, false, err
	}
	delta, err := jsonpatch.CreateMergePatch(from, to)
	if err != nil {
		return nil, false, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(delta, &keys); err != nil {
		return nil, false, err
	}
	delete(keys, "digests")
	out, err := jsonpatch.MergeMergePatches(patch, delta)
	return out, len(keys) > 0, err
}

// growsOnly refuses a smaller volume or database, which would lose data,
// and a larger one where the cell cannot grow it: on one machine's own
// disk (no Longhorn, the operator reports no data) (E-383).
func growsOnly(app *cellv1.App, spec *cellv1.AppSpec) error {
	if shrunk := cellv1.Grown(*spec, app.Spec); len(shrunk) > 0 {
		return errorf(http.StatusBadRequest, "volumes and databases only grow, a smaller one would lose data: keep %s", strings.Join(shrunk, ", "))
	}
	if grown := cellv1.Grown(app.Spec, *spec); len(grown) > 0 && app.Status.Data == nil {
		return errorf(http.StatusConflict, "app %s keeps its data on one machine's own disk, which cannot grow: growing needs a cell with Longhorn storage", app.Name)
	}
	return nil
}

// secondCopy checks that the app's data can have a second copy (E-244): a
// cell with Longhorn storage (the operator reports the app's data only
// there) and a second machine the app can run on. It adds the cost to the
// change's reason, so whoever approves or reads the change log sees it.
func (s *Server) secondCopy(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec, reason string) (string, error) {
	if app.Spec.Owner != "" {
		return "", errorf(http.StatusConflict, "app %s is a personal app: it keeps one copy of its data", app.Name)
	}
	if app.Status.Data == nil {
		return "", errorf(http.StatusConflict, "app %s keeps its data on one machine's own disk: a second copy needs a cell with Longhorn storage", app.Name)
	}
	if app.Status.Data.Volumes == 0 {
		return "", errorf(http.StatusConflict, "app %s keeps no data on volumes: there is nothing to copy", app.Name)
	}
	n, err := cell.Machines(ctx, s.Kube, spec)
	if err != nil {
		return "", err
	}
	if n < 2 {
		return "", errorf(http.StatusConflict, "a second copy of %s needs two ready machines that can run it, the cell has %d: join another machine first", app.Name, n)
	}
	return fmt.Sprintf("%s (second copy: another %s of disk on a second machine, every write goes to both)", reason, app.Status.Data.Size.String()), nil
}

// placementFits checks that a ready machine may run the app with its new
// placement (E-350), two with a second copy, and says in the change's
// reason where it moves, so whoever approves sees it.
func (s *Server) placementFits(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec, reason string) (string, error) {
	n, err := cell.Machines(ctx, s.Kube, spec)
	if err != nil {
		return "", err
	}
	p := spec.Placement
	where := "a machine"
	switch {
	case p.Site != "" && p.Sensitive:
		where = "a trusted machine in site " + p.Site
	case p.Site != "":
		where = "a machine in site " + p.Site
	case p.Sensitive:
		where = "a trusted machine"
	}
	switch {
	case n == 0:
		return "", errorf(http.StatusConflict, "no ready machine may run %s there: it needs %s. Set a machine's site or trust on the Machines page first", app.Name, where)
	case spec.SecondCopy && n < 2:
		return "", errorf(http.StatusConflict, "%s keeps a second copy of its data, which needs two such machines; the cell has one with %s", app.Name, where)
	}
	on, err := s.running(ctx)
	if err != nil {
		return "", err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return "", err
	}
	for _, node := range nodes.Items {
		if slices.Contains(on[node.Name], app.Name) && !cell.Allows(spec, &node, said[node.Name]) {
			move := fmt.Sprintf(" (moves from %s to %s", node.Name, where)
			if d := app.Status.Data; d != nil && d.Volumes > 0 {
				move += "; its data, up to " + d.Size.String() + ", is copied there"
			}
			return reason + move + ")", nil
		}
	}
	return reason, nil
}

// patchRisk rates an update by what it touches, so the requester cannot
// play it down: who may use the app is low, a new version medium, anything
// else (source, values, needs, subdomain, ...) high.
func patchRisk(patch json.RawMessage) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(patch, &obj) != nil {
		return "high"
	}
	// A version comes with its own digest (E-417); a digest of another
	// version changes what a later move to it runs.
	var version string
	var digests map[string]json.RawMessage
	if json.Unmarshal(obj["version"], &version) == nil && json.Unmarshal(obj["digests"], &digests) == nil && len(digests) == 1 && digests[version] != nil {
		delete(obj, "digests")
	}
	if len(obj) != 1 {
		return "high"
	}
	if _, ok := obj["version"]; ok {
		return "medium"
	}
	var access map[string]json.RawMessage
	if json.Unmarshal(obj["access"], &access) == nil && len(access) == 1 && access["groups"] != nil {
		return "low"
	}
	return "high"
}

// checkPatch catches what is wrong with a patch before anyone approves it:
// not an object, or a field the manifest does not have. The API server
// validates the rest when the change runs.
func checkPatch(app *cellv1.App, patch json.RawMessage) (*cellv1.AppSpec, error) {
	var obj map[string]any
	if err := json.Unmarshal(patch, &obj); err != nil || obj == nil {
		return nil, errorf(http.StatusBadRequest, "patch must be a JSON object")
	}
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return nil, err
	}
	next, err := jsonpatch.MergePatch(cur, patch)
	if err != nil {
		return nil, errorf(http.StatusBadRequest, "patch: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(next))
	dec.DisallowUnknownFields()
	var spec cellv1.AppSpec
	if err := dec.Decode(&spec); err != nil {
		return nil, errorf(http.StatusBadRequest, "patched manifest: %v", err)
	}
	if len(spec.Access.Groups) > 0 && spec.Access.Auth.Mode == "none" {
		return nil, errorf(http.StatusBadRequest, "app %s has no login (auth mode none): access groups need one", app.Name)
	}
	// Only a deploy takes a credential's value (E-199): a new name here
	// would leave the app waiting for one nobody can enter.
	for _, n := range spec.Needs.Credentials {
		if !n.Optional && !slices.ContainsFunc(app.Spec.Needs.Credentials, func(c cellv1.Credential) bool { return c.Name == n.Name }) {
			return nil, errorf(http.StatusBadRequest, "needs.credentials: %s is new: people enter a new required one on a deploy (POST /v0/deploys); mark it optional to enter it on the app's page", n.Name)
		}
	}
	return &spec, nil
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
			return errorf(http.StatusConflict, "database %s is used by %s: remove them or give them another database first", app.Name, strings.Join(users, ", "))
		}
	}
	reason := q.Get("reason")
	if reason == "" {
		reason = "remove " + app.Name
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "remove", Reason: reason, Risk: "high", DeleteData: deleteData})
}

type restoreRequest struct {
	Backup string `json:"backup"`
	Reason string `json:"reason"`
}

func (s *Server) restoreApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if app.Spec.Owner != "" {
		return errorf(http.StatusConflict, "app %s is personal: the platform keeps no backups of it (E-189)", app.Name)
	}
	if app.Spec.CopyOf != nil {
		return errorf(http.StatusConflict, "app %s is a copy of %s and has no backups of its own: remove it and copy another backup (E-318)", app.Name, app.Spec.CopyOf.App)
	}
	var req restoreRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// The change names the backup, so approvers see what comes back.
	if req.Backup == "" || req.Backup == "latest" {
		backups, err := s.backupsOf(r.Context(), app.Name)
		if err != nil {
			return err
		}
		for _, b := range backups {
			if b.Phase == string(cellv1.RunCompleted) {
				req.Backup = b.Name
				break
			}
		}
		if req.Backup == "" || req.Backup == "latest" {
			return errorf(http.StatusBadRequest, "app %s has no completed backup in this cell; name one from the bucket", app.Name)
		}
	}
	if req.Reason == "" {
		req.Reason = "restore backup " + req.Backup
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "restore", Reason: req.Reason, Risk: "high", Backup: req.Backup})
}

// copyName is the name of an app's copy: one per app (E-318).
func copyName(app string) string { return app + "-copy" }

// changeTarget is the app an agent's change in task is for (nil for an
// install): the task's app, its copy (E-319), or one an admin gave the
// agent (E-462). Anything else is refused.
func (s *Server) changeTarget(ctx context.Context, spec cellv1.ChangeRequestSpec, task taskRef) (*cellv1.App, error) {
	refuse := errorf(http.StatusForbidden, "task %s is about %s, not %s", task.Name, cellOr(task.App), spec.App)
	given := spec.App != task.App && task.reaches(spec.App)
	if spec.App != task.App && spec.App != copyName(task.App) && !given {
		return nil, refuse
	}
	var app cellv1.App
	err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &app)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	if given {
		// An admin gave the agent this app (E-462).
		if err != nil {
			return nil, refuse
		}
		return &app, nil
	}
	if spec.App == task.App {
		if err != nil {
			return nil, nil
		}
		return &app, nil
	}
	// The copy: as installed, or as the install makes it.
	of := app.Spec.CopyOf
	if apierrors.IsNotFound(err) {
		var next cellv1.AppSpec
		if spec.Action != "install" || spec.Patch == nil || json.Unmarshal(spec.Patch.Raw, &next) != nil {
			return nil, refuse
		}
		of = next.CopyOf
	}
	if of == nil || of.App != task.App {
		return nil, refuse
	}
	if err != nil {
		return nil, nil
	}
	return &app, nil
}

type copyRequest struct {
	Backup string `json:"backup"`
	Reason string `json:"reason"`
}

// copyApp proposes a copy of an app restored from one of its backups, at
// an address of its own next to it (E-318): an install change of app
// <name>-copy, for a person to approve, or an agent's to try a change on
// (E-460). The copy's spec is the original's
// without what only the original may hold (its extra hosts and ports, its
// MCP tools, a second copy, a public bucket). Only this sets copyOf.
func (s *Server) copyApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch {
	case app.Spec.IsAssistant():
		return errorf(http.StatusForbidden, "app %s is %s's assistant: what it holds is theirs, and nobody gets a copy (E-505)", app.Name, app.Spec.Owner)
	case app.Spec.Owner != "":
		return errorf(http.StatusConflict, "app %s is personal: the platform keeps no backups of it (E-189)", app.Name)
	case app.Spec.CopyOf != nil:
		return errorf(http.StatusConflict, "app %s is a copy: copy its original %s", app.Name, app.Spec.CopyOf.App)
	case app.Spec.Needs.SharedDatabase != "":
		return errorf(http.StatusConflict, "app %s works on the shared database %s: an app on a shared database has no copy, it would change the live data (E-372)", app.Name, app.Spec.Needs.SharedDatabase)
	case !app.HasData():
		return errorf(http.StatusConflict, "app %s keeps no data: install it again instead", app.Name)
	}
	var req copyRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := copyName(app.Name)
	if !appName.MatchString(name) {
		return errorf(http.StatusBadRequest, "app name %s is too long for a copy: its copy %s would have more than 40 characters", app.Name, name)
	}
	// One copy per app: the next replaces it once a person removed it.
	if _, err := s.app(r.Context(), name); err == nil {
		return errorf(http.StatusConflict, "app %s exists: remove it before another copy of %s", name, app.Name)
	}
	if req.Backup == "" || req.Backup == "latest" {
		backups, err := s.backupsOf(r.Context(), app.Name)
		if err != nil {
			return err
		}
		req.Backup = ""
		for _, b := range backups {
			if b.Phase == string(cellv1.RunCompleted) {
				req.Backup = b.Name
				break
			}
		}
		if req.Backup == "" {
			return errorf(http.StatusBadRequest, "app %s has no completed backup in this cell; name one from the bucket", app.Name)
		}
	}
	spec := app.CopySpec(req.Backup, "-copy", "copy")
	spec.CopyOf.Trial = c.Role == RoleAgent
	if err := s.subdomainFree(r.Context(), name, spec.Access.Subdomains()...); err != nil {
		return err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "restore backup " + req.Backup + " of " + app.Name + " as a copy"
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "install", Reason: req.Reason, Risk: "low",
		Patch: &apiextensionsv1.JSON{Raw: raw}})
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

type accessView struct {
	Groups []string `json:"groups"`
	Reason string   `json:"reason,omitempty"`
	// Pending: only the cell's admins reach the app until an admin marks
	// its setup done; groups apply then (E-420).
	Pending bool `json:"pending,omitempty"`
}

func (s *Server) getAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	a, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	groups := a.Spec.Access.Groups
	if groups == nil {
		groups = []string{}
	}
	writeJSON(w, http.StatusOK, accessView{Groups: groups, Pending: a.Spec.Guarded()})
	return nil
}

func (s *Server) setAccess(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Groups *[]string `json:"groups"`
		Reason string    `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// Only an explicit [] lifts the restriction, never a forgotten field.
	if req.Groups == nil {
		return errorf(http.StatusBadRequest, "groups is required ([] lets everyone who can log in use the app)")
	}
	patch, err := json.Marshal(map[string]any{"access": map[string]any{"groups": *req.Groups}})
	if err != nil {
		return err
	}
	if _, err := checkPatch(app, patch); err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "set who may use the app"
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: req.Reason, Risk: "low",
		Patch: &apiextensionsv1.JSON{Raw: patch}})
}

// --- backups ---------------------------------------------------------------

type backupView struct {
	Name        string     `json:"name"`
	App         string     `json:"app"`
	Reason      string     `json:"reason,omitempty"`
	Phase       string     `json:"phase"`
	Message     string     `json:"message,omitempty"`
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
	KeepMessage  string `json:"keepMessage,omitempty"`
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
			return errorf(http.StatusNotFound, "no backup %q", r.PathValue("name"))
		}
		return err
	}
	app := b.Spec.App
	if err := agentApp(ctx, c, &app); err != nil {
		return err
	}
	if keep && !b.Spec.Keep {
		if b.Status.Phase != cellv1.RunCompleted {
			return errorf(http.StatusConflict, "backup %s did not complete: only a completed backup can be kept", b.Name)
		}
		if b.Labels[cellv1.LabelFormerTarget] == "true" {
			return errorf(http.StatusConflict, "backup %s is on the cell's former backup target, which the cell no longer reads or prunes", b.Name)
		}
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: b.Spec.App}, &cellv1.App{}); apierrors.IsNotFound(err) {
			return errorf(http.StatusConflict, "app %s is removed: the cell prunes none of its backups", b.Spec.App)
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
	if err := agentApp(r.Context(), c, &only); err != nil {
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
	Message  string     `json:"message,omitempty"`
	Running  bool       `json:"running"`
}

// listBackupGaps lists the apps without a working backup by the rule the
// health warnings use (E-262), whatever their schedule: no copy an hour
// after the install, the last backup failed, or the newest copy is older
// than the schedule allows or lacks the app's keys (E-501). Personal apps
// keep no backups (E-189).
func (s *Server) listBackupGaps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), c, &only); err != nil {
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
	if err := agentApp(r.Context(), c, &name); err != nil {
		return err
	}
	app, err := s.app(r.Context(), name)
	if err != nil {
		return err
	}
	if app.Spec.Owner != "" {
		return errorf(http.StatusConflict, "app %s is personal: the platform keeps no backups of it (E-189)", app.Name)
	}
	if app.Spec.CopyOf != nil {
		return errorf(http.StatusConflict, "app %s is a copy of %s: the platform keeps no backups of it (E-318)", app.Name, app.Spec.CopyOf.App)
	}
	b := &cellv1.Backup{
		ObjectMeta: metav1.ObjectMeta{
			Name:   app.Name + "-" + s.now().UTC().Format("20060102-150405"),
			Labels: map[string]string{cellv1.LabelApp: app.Name},
		},
		Spec: cellv1.BackupSpec{App: app.Name, Reason: "manual, by " + c.Username},
	}
	if err := s.Kube.Create(r.Context(), b); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return errorf(http.StatusConflict, "a backup of %s started this second already", app.Name)
		}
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
	Reason string `json:"reason"`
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
	if err := agentApp(r.Context(), c, &only); err != nil {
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
			return errorf(http.StatusNotFound, "no app %q", n)
		}
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	now := s.now().UTC().Format("20060102-150405")
	batch := "batch-" + now
	reason := fmt.Sprintf("manual, by %s, %d apps at once", c.Username, len(names))
	if len(req.Apps) == 0 {
		reason = "manual, by " + c.Username + ", all apps at once"
	}
	out := backupBatchView{Batch: batch, Backups: []backupView{}, Skipped: []skippedView{}}
	for _, n := range names {
		a := byName[n]
		why := ""
		switch {
		case !a.DeletionTimestamp.IsZero():
			why = "it is being removed"
		case a.Spec.Owner != "":
			why = "it is personal: the platform keeps no backups of it (E-189)"
		case a.Spec.CopyOf != nil:
			why = "it is a copy of " + a.Spec.CopyOf.App + " and reads its backups (E-318)"
		case !a.HasData():
			why = "it keeps no data"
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
		affects(r.Context(), "backup/"+b.Name)
		out.Backups = append(out.Backups, viewBackup(b))
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// --- change log ------------------------------------------------------------

type changeView struct {
	Name      string          `json:"name"`
	App       string          `json:"app"`
	Action    string          `json:"action"`
	Requester requesterView   `json:"requester"`
	Reason    string          `json:"reason"`
	Risk      string          `json:"risk"`
	Patch     json.RawMessage `json:"patch"`
	// Replace is the whole manifest an update writes in place of Patch.
	Replace    json.RawMessage `json:"replace,omitempty"`
	Restores   string          `json:"restores,omitempty"`
	DeleteData bool            `json:"deleteData,omitempty"`
	Approval   approvalView    `json:"approval"`
	Phase      string          `json:"phase"`
	Message    string          `json:"message,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	StartedAt  *time.Time      `json:"startedAt"`
	FinishedAt *time.Time      `json:"finishedAt"`
	Backup     string          `json:"backup,omitempty"`
	Restore    string          `json:"restore,omitempty"`
	Task       string          `json:"task,omitempty"`
	MayDecide  bool            `json:"mayDecide"`
	// Revision is the app as it is now, for one who may decide: their
	// approval names it (E-247).
	Revision string `json:"revision,omitempty"`
	// Checks are the change's checks with their results (E-108).
	Checks      []checkView `json:"checks"`
	CheckedFrom *time.Time  `json:"checkedFrom"`
	// Rollback is what a rollback of the change brings back and what it
	// loses, shown before approval (E-314).
	Rollback *rollbackView `json:"rollback,omitempty"`
	// Tried is how the same task's change of the app's copy went (E-319):
	// the agent tried it there first.
	Tried *triedView `json:"tried,omitempty"`
	// PlatformAPI are the operations the manifest lets the app call for
	// people (E-445), in the contract's words; empty when it names none.
	PlatformAPI []platformOp `json:"platformApi"`
}

type triedView struct {
	Change  string      `json:"change"`
	Phase   string      `json:"phase"`
	Message string      `json:"message,omitempty"`
	Checks  []checkView `json:"checks"`
}

// triedOn is the newest update or restart of app's copy that the task of
// cr proposed before it, of changes (E-319); nil for none.
func triedOn(cr *cellv1.ChangeRequest, changes []cellv1.ChangeRequest) *triedView {
	var last *cellv1.ChangeRequest
	for i := range changes {
		t := &changes[i]
		if cr.Spec.Task != "" && t.Spec.Task == cr.Spec.Task && t.Spec.App == copyName(cr.Spec.App) &&
			(t.Spec.Action == "update" || t.Spec.Action == "restart") && !cr.CreationTimestamp.Before(&t.CreationTimestamp) &&
			(last == nil || last.CreationTimestamp.Before(&t.CreationTimestamp)) {
			last = t
		}
	}
	if last == nil {
		return nil
	}
	v := viewChange(last)
	return &triedView{Change: v.Name, Phase: v.Phase, Message: v.Message, Checks: v.Checks}
}

type rollbackView struct {
	// Kind: restore (the previous spec, then the data of the backup taken
	// right before the change), spec (the previous spec on the data as the
	// change left it) or none (nothing goes back by itself).
	Kind string `json:"kind"`
	// Loses names the stores whose writes since that backup a restore
	// loses: database, volume:<name>, bucket, chart (a chart's volumes).
	Loses []string `json:"loses,omitempty"`
	// Keeps names what the change grows, which no rollback shrinks again
	// (E-383), such as "volume data from 1Gi to 2Gi".
	Keeps []string `json:"keeps,omitempty"`
}

// rollbackOf says what a rollback of cr does to app as it is now, by the
// change controller's rules: an update backs up an app with data first
// unless it is personal (E-189), and restores that backup on a rollback
// unless it applied itself (E-205).
func rollbackOf(cr *cellv1.ChangeRequest, app *cellv1.App) *rollbackView {
	if (cr.Spec.Action != "" && cr.Spec.Action != "update") || app == nil {
		return &rollbackView{Kind: "none"}
	}
	var keeps []string
	if next, ok, err := cr.Spec.Next(app); ok && err == nil {
		keeps = cellv1.Grown(app.Spec, next)
	}
	if !app.Backed() || cr.Spec.Approval.By == cellv1.PolicyAutonomy {
		return &rollbackView{Kind: "spec", Keeps: keeps}
	}
	v := &rollbackView{Kind: "restore", Loses: []string{}, Keeps: keeps}
	n := app.Spec.Needs
	if n.Database != nil {
		v.Loses = append(v.Loses, "database")
	}
	for _, vol := range n.Volumes {
		v.Loses = append(v.Loses, "volume:"+vol.Name)
	}
	if n.Bucket {
		v.Loses = append(v.Loses, "bucket")
	}
	if app.Spec.Source.Helm != nil {
		v.Loses = append(v.Loses, "chart")
	}
	return v
}

type checkView struct {
	Kind     string     `json:"kind"`
	Max      int64      `json:"max,omitempty"`
	Text     string     `json:"text,omitempty"`
	For      int64      `json:"for"`
	State    string     `json:"state,omitempty"`
	Observed *int64     `json:"observed"`
	Before   *int64     `json:"before"`
	Message  string     `json:"message,omitempty"`
	At       *time.Time `json:"at"`
}

type requesterView struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type approvalView struct {
	Required bool       `json:"required"`
	Decision string     `json:"decision,omitempty"`
	By       string     `json:"by,omitempty"`
	At       *time.Time `json:"at"`
	Reason   string     `json:"reason,omitempty"`
}

func timePtr(t *metav1.Time) *time.Time {
	if t == nil {
		return nil
	}
	return &t.Time
}

func viewChange(cr *cellv1.ChangeRequest) changeView {
	v := changeView{
		Name: cr.Name, App: cr.Spec.App, Action: cr.Spec.Action, Reason: cr.Spec.Reason, Risk: cr.Spec.Risk,
		Requester: requesterView{Kind: cr.Spec.Requester.Kind, Name: cr.Spec.Requester.Name},
		Restores:  cr.Spec.Backup, DeleteData: cr.Spec.DeleteData, Patch: json.RawMessage("null"),
		Approval: approvalView{Required: cr.Spec.Approval.Required, Decision: cr.Spec.Approval.Decision,
			By: cr.Spec.Approval.By, At: timePtr(cr.Spec.Approval.At), Reason: cr.Spec.Approval.Reason},
		Phase: string(cr.Status.Phase), Message: cr.Status.Message, CreatedAt: cr.CreationTimestamp.Time,
		StartedAt: timePtr(cr.Status.StartedAt), FinishedAt: timePtr(cr.Status.FinishedAt),
		Backup: cr.Status.Backup, Restore: cr.Status.Restore, Task: cr.Spec.Task,
		Checks: []checkView{}, CheckedFrom: timePtr(cr.Status.CheckedFrom),
	}
	for i, c := range cr.Spec.Checks {
		cv := checkView{Kind: c.Kind, Max: c.Max, Text: c.Text, For: c.For}
		if i < len(cr.Status.Checks) {
			res := cr.Status.Checks[i]
			cv.State, cv.Observed, cv.Before, cv.Message, cv.At = res.State, res.Observed, res.Before, res.Message, timePtr(res.At)
		}
		v.Checks = append(v.Checks, cv)
	}
	if v.Action == "" {
		v.Action = "update"
	}
	if cr.Spec.Patch != nil {
		v.Patch = cr.Spec.Patch.Raw
	}
	if cr.Spec.Replace != nil {
		v.Replace = cr.Spec.Replace.Raw
	}
	m := v.Patch
	if v.Replace != nil {
		m = v.Replace
	}
	v.PlatformAPI = platformOpsOf(m)
	return v
}

func (s *Server) listChanges(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var list cellv1.ChangeRequestList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	app := r.URL.Query().Get("app")
	if err := agentApp(r.Context(), c, &app); err != nil {
		return err
	}
	mine, _, err := s.decider(r.Context(), c)
	if err != nil {
		return err
	}
	apps := map[string]*cellv1.App{}
	var al cellv1.AppList
	if err := s.Kube.List(r.Context(), &al); err != nil {
		return err
	}
	for i := range al.Items {
		apps[al.Items[i].Name] = &al.Items[i]
	}
	out := []changeView{}
	for i := range list.Items {
		cr := &list.Items[i]
		if app != "" && cr.Spec.App != app {
			continue
		}
		a := apps[cr.Spec.App]
		out = append(out, viewChangeFor(c, cr, a, mine(cr, a), list.Items))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// agentApp keeps an agent in an app's task to that app: a change's reason
// and message can quote what the app's logs say. An empty app becomes the
// task's; another app is refused unless an admin gave the agent that one
// (E-462). A cell's task reads the whole log.
//
// Collections (apps, changes) and installs go through it too, not only the
// routes under /v0/apps/{name}.
func agentApp(ctx context.Context, c *Caller, app *string) error {
	task := taskOf(ctx)
	if c.Role != RoleAgent || task.App == "" {
		return nil
	}
	if *app != "" && *app != task.App && task.reaches(*app) {
		return nil
	}
	if *app != "" && *app != task.App {
		return errorf(http.StatusForbidden, "task %s is about app %s, not %s", task.Name, task.App, *app)
	}
	*app = task.App
	return nil
}

func (s *Server) change(ctx context.Context, name string) (*cellv1.ChangeRequest, error) {
	var cr cellv1.ChangeRequest
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errorf(http.StatusNotFound, "no change %q", name)
		}
		return nil, err
	}
	return &cr, nil
}

func (s *Server) getChange(w http.ResponseWriter, r *http.Request, c *Caller) error {
	cr, err := s.change(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	// An agent reads the changes of its task, also of the app's copy
	// (E-319), and of the app its task is about.
	app := cr.Spec.App
	if task := taskOf(r.Context()); c.Role != RoleAgent || task.Name == "" || cr.Spec.Task != task.Name {
		if err := agentApp(r.Context(), c, &app); err != nil {
			return err
		}
	}
	mine, _, err := s.decider(r.Context(), c)
	if err != nil {
		return err
	}
	a, err := s.appNow(r.Context(), cr.Spec.App)
	if err != nil {
		return err
	}
	var all cellv1.ChangeRequestList
	if err := s.Kube.List(r.Context(), &all); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewChangeFor(c, cr, a, mine(cr, a), all.Items))
	return nil
}

// appOrNil is the app a manager's decision depends on, nil when it does not
// exist; others need none.
func (s *Server) appOrNil(ctx context.Context, c *Caller, name string) (*cellv1.App, error) {
	if c.Role != RoleManager {
		return nil, nil
	}
	return s.appNow(ctx, name)
}

// decider tells which changes a caller decides on, given the app as it is
// now (nil when there is none). Admins decide on all. A manager decides on
// an update, restart or restore of an app that is open only to their
// departments and those departments' teams, also after the change: a
// department they are in themselves, not only through one of its teams.
// Everything else waits for an admin. The scope is the groups a manager
// decides for, nil for everyone else.
func (s *Server) decider(ctx context.Context, c *Caller) (func(*cellv1.ChangeRequest, *cellv1.App) bool, []string, error) {
	switch c.Role {
	case RoleAdmin:
		return func(*cellv1.ChangeRequest, *cellv1.App) bool { return true }, nil, nil
	case RoleManager:
	default:
		return func(*cellv1.ChangeRequest, *cellv1.App) bool { return false }, nil, nil
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, nil, err
	}
	scope := []string{}
	for _, g := range groups {
		if g.Kind == keycloak.KindDepartment && slices.Contains(c.Groups, g.Name) {
			scope = append(scope, g.Name)
		}
	}
	for _, g := range groups {
		if g.Kind == keycloak.KindTeam && slices.Contains(scope, g.Parent) {
			scope = append(scope, g.Name)
		}
	}
	slices.Sort(scope)
	within := func(gs []string) bool { return cellv1.Within(scope, gs) }
	return func(cr *cellv1.ChangeRequest, a *cellv1.App) bool {
		switch cr.Spec.Action {
		case "", "update", "restart", "restore":
		default:
			return false
		}
		// A deploy's update brings new software, as an install does; a
		// replacement is checked by no patch.
		if cr.Labels[cellv1.LabelDeploy] != "" || cr.Spec.Replace != nil {
			return false
		}
		if a == nil || !within(a.Spec.Access.Groups) {
			return false
		}
		if cr.Spec.Patch == nil {
			return true
		}
		// The app as the operator will make it, merged and read as it does.
		// A port or host it opens reaches past the departments: an admin
		// decides.
		spec, err := checkPatch(a, cr.Spec.Patch.Raw)
		return err == nil && within(spec.Access.Groups) && !cellv1.OpensPorts(a.Name, a.Spec.Access, spec.Access) &&
			!cellv1.GrantsPlatformAPI(a.Spec.Access, spec.Access) &&
			!cellv1.AddsSFU(&a.Spec, spec) && !cellv1.AddsMailboxes(&a.Spec, spec)
	}, scope, nil
}

// decide records a decision on a change, once. The operator writes the
// change too (finalizer), so a conflict is retried on a fresh copy, and a
// manager's right to decide is checked on that copy and the app as it is.
//
// An approval names the revision of the app it saw (E-247): the app as it
// is now must be that one, and the change runs only on it (the operator's
// pin). Approving an option of a task's answer rejects the changes of the
// other options first.
//
// An approval may bring the checks the decider edited (E-313): they
// replace the change's checks in the same write as the decision.
func (s *Server) decide(w http.ResponseWriter, r *http.Request, c *Caller, decision, reason string, revision *string, checks *[]cellv1.Check) error {
	mine, scope, err := s.decider(r.Context(), c)
	if err != nil {
		return err
	}
	var cr *cellv1.ChangeRequest
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if cr, err = s.change(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		a, err := s.appOrNil(r.Context(), c, cr.Spec.App)
		if err != nil {
			return err
		}
		// The owner decides on their own app, also what an agent proposes,
		// unless it reaches others (E-384, E-491).
		own := a != nil && a.Spec.Owner != "" && a.Spec.Owner == c.Username && cr.Spec.ForAdmin(a) == ""
		if !mine(cr, a) && !own {
			return errorf(http.StatusForbidden, "change %s to app %s waits for an admin: you decide only on updates, restarts and restores of apps open only to your departments", cr.Name, cr.Spec.App)
		}
		switch {
		case cr.Spec.Approval.Decision != "":
			return errorf(http.StatusConflict, "change %s was already %s by %s", cr.Name, cr.Spec.Approval.Decision, cr.Spec.Approval.By)
		case cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunSucceeded:
			return errorf(http.StatusConflict, "change %s already ended: %s", cr.Name, cr.Status.Message)
		}
		if decision == "Approved" {
			if err := s.approving(r.Context(), c, mine, cr, revision); err != nil {
				return err
			}
			if checks != nil {
				cr.Spec.Checks = *checks
			}
		}
		cr.Spec.Approval.Decision, cr.Spec.Approval.By, cr.Spec.Approval.ByID, cr.Spec.Approval.At = decision, c.Username, c.ID, &metav1.Time{Time: s.now()}
		cr.Spec.Approval.Reason = reason
		// The operator checks the app against the manager's scope again when
		// the change starts; set for every decider, so none is planted.
		cr.Spec.Approval.Scope, cr.Spec.Approval.AppUID = scope, ""
		if scope != nil {
			cr.Spec.Approval.AppUID = string(a.UID)
		}
		return s.Kube.Update(r.Context(), cr)
	})
	if err != nil {
		if apierrors.IsConflict(err) {
			return errorf(http.StatusConflict, "change %s keeps changing, try again", r.PathValue("name"))
		}
		if checks != nil && apierrors.IsInvalid(err) {
			return errorf(http.StatusBadRequest, "checks: %v", err)
		}
		return err
	}
	affects(r.Context(), "app/"+cr.Spec.App)
	actionDetail(r.Context(), cr.Spec.Action)
	writeJSON(w, http.StatusOK, viewChange(cr))
	return nil
}

func (s *Server) approveChange(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Revision *string `json:"revision"`
		// Checks, when sent, replace the change's checks (E-313).
		Checks *[]cellv1.Check `json:"checks"`
	}
	// As readJSON, but the body is optional: one without a revision is
	// refused once the caller may decide.
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		return errorf(http.StatusBadRequest, "request body: %v", err)
	}
	return s.decide(w, r, c, "Approved", "", req.Revision, req.Checks)
}

// revisionOf names an app as it is now: its UID and generation, "" for
// none. A person approves a change for one revision (E-247).
func revisionOf(a *cellv1.App) string {
	if a == nil {
		return ""
	}
	return string(a.UID) + "/" + strconv.FormatInt(a.Generation, 10)
}

// appNow is app name, nil when there is none.
func (s *Server) appNow(ctx context.Context, name string) (*cellv1.App, error) {
	var a cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

// approving checks a person's approval of cr against the app's revision
// they saw, pins cr to it, and rejects the changes of the other options of
// the answer that offered cr (E-247). Those go first: of two approvals at
// once, at most one goes through. The caller must be one who may decide
// each of them: choosing an option decides the others too.
func (s *Server) approving(ctx context.Context, c *Caller, mine func(*cellv1.ChangeRequest, *cellv1.App) bool, cr *cellv1.ChangeRequest, revision *string) error {
	app, err := s.appNow(ctx, cr.Spec.App)
	if err != nil {
		return err
	}
	now := revisionOf(app)
	switch {
	case revision == nil:
		return errorf(http.StatusBadRequest, "an approval names the revision of app %s it saw: send the change's revision", cr.Spec.App)
	case *revision != now:
		return errorf(http.StatusConflict, "app %s changed since you looked at change %s: look at it again", cr.Spec.App, cr.Name)
	}
	if app != nil && cr.Spec.Action != "install" && cr.Annotations[cellv1.AnnotationAppGeneration] == "" {
		if cr.Annotations == nil {
			cr.Annotations = map[string]string{}
		}
		cr.Annotations[cellv1.AnnotationAppGeneration] = strconv.FormatInt(app.Generation, 10)
		cr.Annotations[cellv1.AnnotationAppUID] = string(app.UID)
	}
	if cr.Spec.Task == "" {
		return nil
	}
	var t cellv1.Task
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: cr.Spec.Task}, &t); err != nil {
		return client.IgnoreNotFound(err)
	}
	a := t.Status.Answer
	if a == nil || !slices.ContainsFunc(a.Options, func(o cellv1.TaskOption) bool { return o.Change == cr.Name }) {
		return nil
	}
	for _, o := range a.Options {
		if o.Change == "" || o.Change == cr.Name {
			continue
		}
		var other cellv1.ChangeRequest
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: o.Change}, &other); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return err
		}
		if other.Spec.Approval.Decision != "" || other.Status.FinishedAt != nil {
			continue
		}
		oa, err := s.appOrNil(ctx, c, other.Spec.App)
		if err != nil {
			return err
		}
		if !mine(&other, oa) {
			return errorf(http.StatusForbidden, "change %s, another option of the same answer, waits for an admin: the options exclude each other, so an admin decides between them", other.Name)
		}
	}
	for _, o := range a.Options {
		if o.Change == "" || o.Change == cr.Name {
			continue
		}
		err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var other cellv1.ChangeRequest
			if err := s.Kube.Get(ctx, client.ObjectKey{Name: o.Change}, &other); err != nil {
				return client.IgnoreNotFound(err)
			}
			switch {
			case other.Spec.Approval.Decision == "Approved":
				return errorf(http.StatusConflict, "change %s, another option of the same answer, was approved already: the options exclude each other", other.Name)
			case other.Spec.Approval.Decision != "" || other.Status.FinishedAt != nil:
				return nil
			}
			other.Spec.Approval.Decision, other.Spec.Approval.By, other.Spec.Approval.At = "Rejected", cellv1.PolicyExclusive, &metav1.Time{Time: s.now()}
			return s.Kube.Update(ctx, &other)
		})
		if err != nil {
			return err
		}
		affects(ctx, "change/"+o.Change)
	}
	return nil
}

// maxRejectReason is the most characters of a rejection's reason.
const maxRejectReason = 1000

// rejectChange rejects a change, with a reason if the body has one: the
// task that proposed the change hears it (E-178). The body is optional.
func (s *Server) rejectChange(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Reason string `json:"reason"`
	}
	// As readJSON, but an empty body is no reason.
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		return errorf(http.StatusBadRequest, "request body: %v", err)
	}
	reason := strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(reason); n > maxRejectReason {
		return errorf(http.StatusBadRequest, "the reason has %d characters, at most %d", n, maxRejectReason)
	}
	return s.decide(w, r, c, "Rejected", reason, nil, nil)
}

// undoChange puts back the manifest a finished update replaced (E-221): a
// new update like any other, with a backup first and a rollback on
// failure, approved by the admin who asks. Only while the app is as that
// update left it, so no later change is lost.
func (s *Server) undoChange(w http.ResponseWriter, r *http.Request, c *Caller) error {
	cr, err := s.change(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if cr.Spec.Action != "update" || cr.Status.Phase != cellv1.RunSucceeded || cr.Status.PreviousSpec == nil || cr.Status.AppliedGeneration == 0 {
		return errorf(http.StatusConflict, "change %s is no update that went through: nothing to undo", cr.Name)
	}
	app, err := s.app(r.Context(), cr.Spec.App)
	if err != nil {
		return err
	}
	if app.Generation != cr.Status.AppliedGeneration || cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID) {
		return errorf(http.StatusConflict, "app %s changed after change %s: undo the later changes first, newest first", app.Name, cr.Name)
	}
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return err
	}
	prev := cr.Status.PreviousSpec.Raw
	patch, err := jsonpatch.CreateMergePatch(cur, prev)
	if err != nil {
		return err
	}
	spec := cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: "Undo of " + cr.Name, Risk: patchRisk(patch),
		Patch:     &apiextensionsv1.JSON{Raw: patch},
		Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID},
		Approval:  cellv1.Approval{Required: true}}
	// A merge patch removes what it sets to null: one the old manifest
	// held is written whole.
	if got, err := jsonpatch.MergePatch(cur, patch); err != nil || !jsonpatch.Equal(got, prev) {
		spec.Replace = &apiextensionsv1.JSON{Raw: prev}
	}
	undo := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: app.Name + "-update-",
		Annotations: map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10), cellv1.AnnotationAppUID: string(app.UID)}}, Spec: spec}
	affects(r.Context(), "app/"+app.Name)
	if err := s.Kube.Create(r.Context(), undo); err != nil {
		return err
	}
	affects(r.Context(), "change/"+undo.Name)
	// Recorded without a decision and decided in a call of its own, as
	// admission asks of every person's decision. Should that call fail, the
	// undo waits for an approval like any change.
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if undo, err = s.change(r.Context(), undo.Name); err != nil {
			return err
		}
		undo.Spec.Approval.Decision, undo.Spec.Approval.By, undo.Spec.Approval.ByID, undo.Spec.Approval.At = "Approved", c.Username, c.ID, &metav1.Time{Time: s.now()}
		return s.Kube.Update(r.Context(), undo)
	}); err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, viewChange(undo))
	return nil
}
