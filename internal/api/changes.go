package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// viewChangeFor is a change as the caller sees it. One of the kind the
// caller decides they see whole, as they must to decide, and still after
// the decision and the run (E-391); any other as a viewer.
func viewChangeFor(c *Caller, cr *cellv1.ChangeRequest, app *cellv1.App, mine bool, changes []cellv1.ChangeRequest) changeView {
	v := changeForAgent(c, viewChange(cr))
	v.Rollback = rollbackOf(cr, app)
	v.Memory = memoryOf(cr, app)
	v.Tried = triedOn(cr, changes)
	v.MayDecide = mine && cr.Status.Phase == cellv1.RunWaitingForApproval && cr.Spec.Approval.Decision == ""
	if v.MayDecide {
		v.Revision = revisionOf(app)
		v.Editable = notEditable(cr) == nil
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
	v.Patch, v.Replace, v.Proposed, v.Message, v.Output, v.RuleOffer, v.Path, v.AskedFor, v.WhyYou = json.RawMessage("null"), nil, nil, "", "", nil, "", "", ""
	if v.Command != nil {
		v.Command = &cellv1.ChangeCommand{Help: v.Command.Help, Effect: v.Command.Effect, Trusted: v.Command.Trusted}
	}
	if v.Direct != nil {
		v.Direct = &cellv1.ChangeDirect{Kind: v.Direct.Kind}
	}
	if v.Call != nil {
		v.Call = &cellv1.AppCall{Method: v.Call.Method, Tool: v.Call.Tool}
	}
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

// calledInChange is a change's Called for c, "" where the title of its app a
// says enough. The title of what somebody made for themselves is for who
// decides about it.
func calledInChange(c *Caller, a *cellv1.App, decides bool, apps []cellv1.App) string {
	if a == nil || !decides && calledTo(c.Username, a) != titleOf(a) {
		return ""
	}
	if name := toldApart(c, a, apps); name != titleOf(a) {
		return name
	}
	return ""
}

// assistantIn says whose own assistant the app of cr is, or was before it was
// removed, and what they named it: only its person and admins read the name.
func assistantIn(c *Caller, cr *cellv1.ChangeRequest, a *cellv1.App, changes []cellv1.ChangeRequest) (person, name string) {
	var spec cellv1.AppSpec
	switch {
	case a != nil:
		spec = a.Spec
	case !strings.HasPrefix(cr.Spec.App, cell.AssistantAccountPrefix):
		return "", ""
	default:
		// It is gone: the change that installed it still knows.
		i := slices.IndexFunc(changes, func(x cellv1.ChangeRequest) bool {
			return x.Spec.App == cr.Spec.App && x.Spec.Action == "install" && x.Spec.Patch != nil
		})
		if i < 0 || json.Unmarshal(changes[i].Spec.Patch.Raw, &spec) != nil {
			return strings.TrimPrefix(cr.Spec.App, cell.AssistantAccountPrefix), ""
		}
	}
	if !spec.IsAssistant() {
		return "", ""
	}
	if c.Role == RoleAdmin || c.Username == spec.Owner {
		name = spec.Title
	}
	return spec.Owner, name
}

// --- change log ------------------------------------------------------------

type changeView struct {
	// Undoes is the change this one takes back.
	Undoes string `json:"undoes,omitempty"`
	// After is the change of the same task this one starts after (E-1289).
	After string `json:"after,omitempty"`
	Name  string `json:"name"`
	App   string `json:"app"`
	// Called is the app's title with its name, for one whose title another app
	// has too (E-1496).
	Called string `json:"called,omitempty"`
	// AssistantOf is whose own assistant the app is or was.
	AssistantOf string        `json:"assistantOf,omitempty"`
	Gone        bool          `json:"gone,omitempty"` // the app is not there any more
	Action      string        `json:"action"`
	Requester   requesterView `json:"requester"`
	Reason      string        `json:"reason" said:"mixed"`
	// AskedFor are the words of the person who asked an agent for it, WhyYou
	// is why an agent's change waits for a person (E-690). Viewers get none.
	AskedFor string `json:"askedFor,omitempty"`
	WhyYou   string `json:"whyYou,omitempty" said:"platform"`
	// Catalog is what the catalog's entry brings the app with it (E-1170).
	Catalog string `json:"catalog,omitempty"`
	// WhoDecides tells an agent who may say yes and where, for its answer
	// (E-798).
	WhoDecides string          `json:"whoDecides,omitempty" said:"platform"`
	Risk       string          `json:"risk"`
	Patch      json.RawMessage `json:"patch"`
	// Replace is the whole manifest an update writes in place of Patch.
	Replace json.RawMessage `json:"replace,omitempty"`
	// Proposed is the patch as proposed, when the person who approved edited
	// it (approval.by) (E-527).
	Proposed json.RawMessage `json:"proposed,omitempty"`
	Restores string          `json:"restores,omitempty"`
	// Path is the one file a restore brings back of Restores (E-570):
	// its volume, then its path there. Viewers get none.
	Path string `json:"path,omitempty"`
	// At is the minute a restore brings the app's database back to, from
	// the base backup in Restores (E-534).
	At *time.Time `json:"at,omitempty"`
	// RuleOffer is the rule an admin's yes on a command found out may make:
	// it runs by itself again, with any plain value in the words the admin
	// opens of these (approveChange's trust, E-531).
	RuleOffer *ruleOffer `json:"ruleOffer,omitempty"`
	// Command and Output are a command's (E-531).
	Command *cellv1.ChangeCommand `json:"command,omitempty"`
	// Direct is a direct access to the app's files or database (E-536);
	// Output holds what it read.
	Direct *cellv1.ChangeDirect `json:"direct,omitempty"`
	// Call is an agent's call inside the app that a rule let run by itself
	// (E-608); viewers see only its method or tool.
	Call       *cellv1.AppCall `json:"call,omitempty"`
	Output     string          `json:"output,omitempty"`
	DeleteData bool            `json:"deleteData,omitempty"`
	Approval   approvalView    `json:"approval"`
	Phase      string          `json:"phase"`
	Message    string          `json:"message,omitempty" said:"platform"`
	// WaitsFor: no-room, an install that starts once the machines have room.
	WaitsFor   string     `json:"waitsFor,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Backup     string     `json:"backup,omitempty"`
	Restore    string     `json:"restore,omitempty"`
	Task       string     `json:"task,omitempty"`
	MayDecide  bool       `json:"mayDecide"`
	// Revision is the app as it is now, for one who may decide: their
	// approval names it (E-247).
	Revision string `json:"revision,omitempty"`
	// Editable tells one who may decide that their approval may carry an
	// edited patch (E-527).
	Editable bool `json:"editable"`
	// Checks are the change's checks with their results (E-108).
	Checks      []checkView `json:"checks"`
	CheckedFrom *time.Time  `json:"checkedFrom"`
	// Rollback is what a rollback of the change brings back and what it
	// loses, shown before approval (E-314).
	Rollback *rollbackView `json:"rollback,omitempty"`
	// Memory is what an update that only gives the app more or less memory
	// changes it from and to.
	Memory *memoryView `json:"memory,omitempty"`
	// Removal is what a removal takes and leaves, until it ended (E-796).
	Removal *removalView `json:"removal,omitempty"`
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
	Message string      `json:"message,omitempty" said:"platform"`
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

type memoryView struct {
	// Before is absent where the app set none, or several that differ.
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
}

// memoryOf is the memory cr gives the app and what it had: from the spec the
// change started on, or the app as it is now while the change has not ended.
func memoryOf(cr *cellv1.ChangeRequest, app *cellv1.App) *memoryView {
	var patch map[string]any
	if cr.Spec.Action != "" && cr.Spec.Action != "update" || cr.Spec.Patch == nil || json.Unmarshal(cr.Spec.Patch.Raw, &patch) != nil || len(patch) != 1 {
		return nil
	}
	limits := memoryLimits(patch["source"])
	if len(limits) == 0 || memorySays(limits[0].value) == "" {
		return nil
	}
	v := &memoryView{After: memorySays(limits[0].value)}
	var raw []byte
	switch {
	case cr.Status.PreviousSpec != nil:
		raw = cr.Status.PreviousSpec.Raw
	case app != nil && cr.Status.FinishedAt == nil:
		raw, _ = json.Marshal(app.Spec)
	}
	var spec map[string]any
	if json.Unmarshal(raw, &spec) != nil {
		return v
	}
	for i, l := range limits {
		at := spec["source"]
		for _, k := range l.path {
			m, _ := at.(map[string]any)
			at = m[k]
		}
		was, _ := at.(string)
		if was = memorySays(was); i > 0 && was != v.Before {
			v.Before = ""
			return v
		}
		v.Before = was
	}
	return v
}

type rollbackView struct {
	// Kind: restore (the previous spec, then the data of the backup taken
	// right before the change), spec (the previous spec on the data as the
	// change left it), stays (it only gives more room, which a volume keeps)
	// or none (nothing goes back by itself).
	Kind string `json:"kind"`
	// Loses names the stores whose writes since that backup a restore
	// loses: database, volume:<name>, bucket, chart (a chart's volumes).
	Loses []string `json:"loses,omitempty"`
	// Keeps names what the change grows, which no rollback shrinks again
	// (E-383), such as "volume data from 1Gi to 2Gi".
	Keeps []string `json:"keeps,omitempty" said:"platform"`
}

// rollbackOf says what a rollback of cr does to app as it is now, by the
// change controller's rules: an update backs up an app with data first
// unless it is personal (E-189), and restores that backup on a rollback
// unless it applied itself on the same build (E-205, E-690).
func rollbackOf(cr *cellv1.ChangeRequest, app *cellv1.App) *rollbackView {
	if (cr.Spec.Action != "" && cr.Spec.Action != "update") || app == nil {
		return &rollbackView{Kind: "none"}
	}
	var keeps []string
	before := app.Spec
	if p := cr.Status.PreviousSpec; p != nil {
		before = cellv1.AppSpec{}
		if err := json.Unmarshal(p.Raw, &before); err != nil {
			before = app.Spec
		}
	}
	if next, ok, err := cr.Spec.Next(&cellv1.App{Spec: before}); ok && err == nil {
		keeps = cellv1.Grown(before, next)
	}
	if cr.Spec.OnlyGrows(before) {
		return &rollbackView{Kind: "stays", Keeps: keeps}
	}
	if !app.Backed() || cr.Spec.KeepsData(app.Spec) {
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
	Message  string     `json:"message,omitempty" said:"platform"`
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
	Reason   string     `json:"reason,omitempty" said:"mixed"`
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
		Restores:  cr.Spec.Backup, Path: cr.Spec.Path, At: timePtr(cr.Spec.At), DeleteData: cr.Spec.DeleteData, Patch: json.RawMessage("null"),
		Approval: approvalView{Required: cr.Spec.Approval.Required, Decision: cr.Spec.Approval.Decision,
			By: cr.Spec.Approval.By, At: timePtr(cr.Spec.Approval.At), Reason: cr.Spec.Approval.Reason},
		Phase: string(cr.Status.Phase), Message: cr.Status.Message, CreatedAt: cr.CreationTimestamp.Time,
		StartedAt: timePtr(cr.Status.StartedAt), FinishedAt: timePtr(cr.Status.FinishedAt),
		Backup: cr.Status.Backup, Restore: cr.Status.Restore, Task: cr.Spec.Task,
		Checks: []checkView{}, CheckedFrom: timePtr(cr.Status.CheckedFrom),
		Undoes: cr.Annotations[cellv1.AnnotationUndoes], After: cr.Annotations[cellv1.AnnotationAfter], AskedFor: cr.Spec.AskedFor, WhyYou: cr.Annotations[cellv1.AnnotationWhyPerson],
		Command: cr.Spec.Command, Direct: cr.Spec.Direct, Call: cr.Spec.Call, Output: cr.Status.Output,
	}
	if cr.Status.Code == cellv1.CodeNoRoom {
		v.WaitsFor = cr.Status.Code
	}
	switch {
	case cr.Labels[cell.LabelNewRights] != "":
		v.Catalog = "rights"
	case cr.Labels[cell.LabelUpdateForm] != "":
		v.Catalog = "update"
	}
	// Approved, it no longer waits for a yes: the operator starts it in a
	// moment and writes its next phase then.
	if cr.Status.Phase == cellv1.RunWaitingForApproval && cr.Spec.Approval.Decision == "Approved" {
		v.Phase, v.Message = string(cellv1.RunPending), "approved, starts in a moment"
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
	if cr.Spec.Proposed != nil {
		v.Proposed = cr.Spec.Proposed.Raw
	}
	if open := cr.Spec.Command.Openable(); open != nil && cr.Spec.Approval.Decision == "" {
		v.RuleOffer = &ruleOffer{Openable: open}
	}
	m := v.Patch
	if v.Replace != nil {
		m = v.Replace
	}
	v.PlatformAPI = platformOpsOf(m)
	return v
}

// inLog is an ended change as the change log lists it (E-585): without what
// only its own page shows, most of the log's bytes. Of a manifest it
// installed or wrote whole the version stays, with the images it is fixed
// to; what a command or a direct access read goes.
func inLog(cr *cellv1.ChangeRequest) *cellv1.ChangeRequest {
	short := *cr
	if cr.Spec.Action == "install" {
		short.Spec.Patch = versionIn(cr.Spec.Patch)
	}
	short.Spec.Replace = versionIn(cr.Spec.Replace)
	if cr.Spec.Action == "command" || cr.Spec.Action == "direct" {
		short.Status.Output = ""
	}
	return &short
}

// versionIn is a manifest with only its version and the images it is fixed
// to.
func versionIn(manifest *apiextensionsv1.JSON) *apiextensionsv1.JSON {
	if manifest == nil {
		return nil
	}
	var m struct {
		Version string            `json:"version,omitempty"`
		Digests map[string]string `json:"digests,omitempty"`
	}
	if json.Unmarshal(manifest.Raw, &m) != nil {
		return manifest
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return manifest
	}
	return &apiextensionsv1.JSON{Raw: raw}
}

func (s *Server) listChanges(w http.ResponseWriter, r *http.Request, c *Caller) error {
	before, err := readBefore(r)
	if err != nil {
		return err
	}
	var list cellv1.ChangeRequestList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	app := r.URL.Query().Get("app")
	if err := agentApp(r.Context(), &app); err != nil {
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
	whose := c.Username
	if c.Role == RoleAgent {
		whose = taskOf(r.Context()).Requester.Name
	}
	// Someone without a role reads what happened to their own apps (E-892).
	shown := func(cr *cellv1.ChangeRequest) bool {
		a := apps[cr.Spec.App]
		return (app == "" || cr.Spec.App == app) && (rank[roleAs(c)] >= rank[RoleViewer] || a != nil && a.Spec.Owner == whose && !a.Spec.IsAssistant())
	}
	if !before.IsZero() {
		f := store.PastFilter{Before: before}
		if app != "" {
			f.Apps = []string{app}
		}
		if list.Items, err = pageBefore(r.Context(), list.Items, s.pastChanges, f, shown); err != nil {
			return err
		}
	}
	out := []changeView{}
	for i := range list.Items {
		cr := &list.Items[i]
		if !shown(cr) {
			continue
		}
		a := apps[cr.Spec.App]
		if cr.Status.Phase.Ended() {
			v := viewChangeFor(c, inLog(cr), nil, mine(cr, a), nil)
			v.Rollback = nil // a question before the change
			if onlyGrew(cr) {
				v.Rollback = &rollbackView{Kind: "stays"} // nobody can take it back
			}
			v.Gone = a == nil && cr.Spec.Action == "update"
			v.AssistantOf, v.Called = assistantIn(c, cr, a, list.Items)
			out = append(out, v)
			continue
		}
		v := viewChangeFor(c, cr, a, mine(cr, a), list.Items)
		if v.AssistantOf, v.Called = assistantIn(c, cr, a, list.Items); v.AssistantOf == "" {
			v.Called = calledInChange(c, a, v.MayDecide, al.Items)
		}
		if v.Removal, err = s.removal(r.Context(), c, cr, a); err != nil {
			return err
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	s.noteSeen(r.Context(), c, slices.DeleteFunc(list.Items, func(cr cellv1.ChangeRequest) bool { return !shown(&cr) })...)
	writeJSON(w, http.StatusOK, out)
	return nil
}

// noteSeen records on the caller's task which of its changes had ended when its
// agent read them, so nobody tells it again (E-1703). Where that does not work
// it hears it once more.
func (s *Server) noteSeen(ctx context.Context, c *Caller, crs ...cellv1.ChangeRequest) {
	task := taskOf(ctx).Name
	seen := map[string]string{}
	for i := range crs {
		if cr := &crs[i]; c.Role == RoleAgent && task != "" && cr.Spec.Task == task && cr.Status.Phase.Ended() {
			seen[cr.Name] = cell.SeenID(cr)
		}
	}
	if len(seen) == 0 {
		return
	}
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		t, err := s.task(ctx, task)
		if err != nil {
			return err
		}
		had := maps.Clone(t.Status.Received)
		if t.Status.Received == nil {
			t.Status.Received = map[string]string{}
		}
		for name, id := range seen {
			// A receipt for it says more.
			if was := t.Status.Received[name]; was == "" || strings.HasPrefix(was, cellv1.SeenPrefix) {
				t.Status.Received[name] = id
			}
		}
		if maps.Equal(had, t.Status.Received) {
			return nil
		}
		return s.Kube.Status().Update(ctx, t)
	})
	if err != nil {
		slog.WarnContext(ctx, "what an agent read of its changes is not noted", "task", task, "error", err)
	}
}

// agentApp keeps an agent in an app's task to that app: a change's reason
// and message can quote what the app's logs say. An empty app becomes the
// task's; another app is refused, unless it is the copy of the task's (E-319)
// or an admin gave the agent that one (E-462). A cell's task reads the whole
// log, and so does a person's conversation (E-880).
//
// The task decides, not the caller's role: through callOperation the agent
// reads as an admin (mayCallFor). A person's own call has no task.
//
// Collections (apps, changes) and installs go through it too, not only the
// routes under /v0/apps/{name}.
func agentApp(ctx context.Context, app *string) error {
	task := taskOf(ctx)
	if task.only() == "" {
		return nil
	}
	if *app != "" && *app != task.App && (*app == copyName(task.App) || task.reaches(*app)) {
		return nil
	}
	if *app != "" && *app != task.App {
		return errorf(http.StatusForbidden, "task %s is about app %s, not %s", task.Name, task.App, *app)
	}
	*app = task.App
	return nil
}

func (s *Server) change(ctx context.Context, name string) (*cellv1.ChangeRequest, error) {
	cr, err := s.findChange(ctx, name)
	if err == nil && cr == nil {
		return nil, errorf(http.StatusNotFound, "This change is not there | The link is old, or it was never made. | See what changed (listChanges) | raw: %q", name)
	}
	return cr, err
}

// findChange is change name, also one that left the cluster (E-1057); nil
// when there is none.
func (s *Server) findChange(ctx context.Context, name string) (*cellv1.ChangeRequest, error) {
	var cr cellv1.ChangeRequest
	err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
	if err == nil {
		return &cr, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, err
	}
	old, err := s.pastChanges(ctx, store.PastFilter{Name: name, Limit: 1})
	if err != nil || len(old) == 0 {
		return nil, err
	}
	return &old[0], nil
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
		if err := agentApp(r.Context(), &app); err != nil {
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
	v := viewChangeFor(c, cr, a, mine(cr, a), all.Items)
	s.noteSeen(r.Context(), c, *cr)
	v.AssistantOf, v.Called = assistantIn(c, cr, a, all.Items)
	if a != nil && v.AssistantOf == "" && !cr.Status.Phase.Ended() {
		var apps cellv1.AppList
		if err := s.Kube.List(r.Context(), &apps); err != nil {
			return err
		}
		v.Called = calledInChange(c, a, v.MayDecide, apps.Items)
	}
	if v.Removal, err = s.removal(r.Context(), c, cr, a); err != nil {
		return err
	}
	if c.Role == RoleAgent && cr.Spec.Approval.Decision == "" && !cr.Status.Phase.Ended() {
		if v.WhoDecides, err = s.whoDecides(r.Context(), taskOf(r.Context()), cr); err != nil {
			return err
		}
		v.WhoDecides = notYet + v.WhoDecides
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// ruleOffer says which words of a command an admin may open in a rule:
// positions in argv.
type ruleOffer struct {
	Openable []int32 `json:"openable"`
}
