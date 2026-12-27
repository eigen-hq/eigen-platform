package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	jsonpatch "github.com/evanphx/json-patch/v5"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// appOrNil is the app a decision of c depends on, nil when it does not
// exist; an admin's depends on none.
func (s *Server) appOrNil(ctx context.Context, c *Caller, name string) (*cellv1.App, error) {
	if c.Role == RoleAdmin {
		return nil, nil
	}
	return s.appNow(ctx, name)
}

// decider tells which changes a caller decides on, given the app as it is
// now (nil when there is none). Admins decide on all. A manager decides on
// an update, restart or restore of an app that is open only to their
// departments and those departments' teams, also after the change: a
// department they are in themselves, not only through one of its teams.
// Everyone decides on their own app, also what an agent proposes, unless it
// reaches others (E-384, E-491). Everything else waits for an admin. The
// scope is the groups a manager decides for, nil for everyone else.
func (s *Server) decider(ctx context.Context, c *Caller) (func(*cellv1.ChangeRequest, *cellv1.App) bool, []string, error) {
	owns := func(cr *cellv1.ChangeRequest, a *cellv1.App) bool {
		return a != nil && a.Spec.Owner != "" && a.Spec.Owner == c.Username && c.Role != RoleAgent && cr.Spec.ForAdmin(a) == ""
	}
	switch c.Role {
	case RoleAdmin:
		return func(*cellv1.ChangeRequest, *cellv1.App) bool { return true }, nil, nil
	case RoleManager:
	default:
		return owns, nil, nil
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
		if owns(cr, a) {
			return true
		}
		switch cr.Spec.Action {
		case "", "update", "restart", "restore":
		default:
			return false
		}
		// One file of a backup: its name is the app's content, an admin's
		// to read (E-570).
		if cr.Spec.Path != "" {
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
		spec, err := checkPatch(a, cr.Spec.Patch.Raw, credentialsIn(cr.Spec.Patch)...)
		return err == nil && within(spec.Access.Groups) && !cellv1.OpensPorts(a.Name, a.Spec.Access, spec.Access) &&
			!cellv1.GrantsPlatformAPI(a.Spec.Access, spec.Access) && cellv1.GrantsAppTools(a.Spec.Access, spec.Access) == "" &&
			!cellv1.AddsSFU(&a.Spec, spec) && !cellv1.AddsMailboxes(&a.Spec, spec) && !cellv1.AddsTraces(&a.Spec, spec) && !cellv1.AddsModelTraces(&a.Spec, spec) && !cellv1.ReadsMore(&a.Spec, spec) && !cellv1.WidensReach(&a.Spec, spec) &&
			!cellv1.AddsCommandRules(&a.Spec, spec) && !cellv1.SetsReset(&a.Spec, spec)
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
// replace the change's checks in the same write as the decision. So may
// an update's patch (E-527): the decider's right to decide is checked on
// the change as edited, and the patch as proposed is kept beside it.
func (s *Server) decide(w http.ResponseWriter, r *http.Request, c *Caller, decision, reason string, revision *string, checks *[]cellv1.Check, edit *changeEdit) error {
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
		if decision == "Approved" && cr.Spec.DeleteData {
			now, err := s.appNow(r.Context(), cr.Spec.App)
			if err != nil {
				return err
			}
			goes, err := s.removal(r.Context(), c, cr, now)
			if err != nil {
				return err
			}
			if goes != nil {
				if err := saidYes(r.Context(), c, goes.line()); err != nil {
					return err
				}
			}
		}
		// One who edits decides on the change as proposed and as edited
		// (E-527).
		may := func() bool { return mine(cr, a) }
		edited := edit != nil && cr.Spec.Approval.Decision == "" && !jsonpatch.Equal(cr.Spec.Patch.Raw, edit.patch)
		ok := may()
		if ok && edited {
			edit.apply(cr)
			ok = may()
		}
		if !ok {
			if edited && cr.Spec.Proposed != nil {
				return &Error{Status: http.StatusForbidden, Code: "decision-not-yours", Msg: "Only an admin decides on this change as you edited it",
					Detail:   fmt.Sprintf("Your edit makes this update of %s reach further than you decide on: more people, a port, the platform, other apps or people's mail.", cr.Spec.App),
					Next:     []Step{{Text: "Approve it as proposed, or edit less."}, {Text: "Ask an admin to decide."}},
					Evidence: "/v0/changes/" + cr.Name}
			}
			return &Error{Status: http.StatusForbidden, Code: "decision-not-yours", Msg: "Only an admin decides on this change",
				Detail:   fmt.Sprintf("You decide on updates, restarts and restores of apps open only to your departments. This %s of %s needs an admin.", cr.Spec.Action, cr.Spec.App),
				Next:     []Step{{Text: "Ask an admin to decide."}},
				Evidence: "/v0/changes/" + cr.Name}
		}
		switch {
		case cr.Spec.Approval.By == cellv1.PolicyRevised:
			return &Error{Status: http.StatusConflict, Code: "already-decided", Msg: "This change was replaced",
				Detail:   "The agent proposed another change for the app in a later turn of its task: " + cr.Spec.Approval.Reason + ".",
				Next:     []Step{{Text: "Decide on the revised change instead."}},
				Evidence: "/v0/changes/" + cr.Name}
		case cr.Spec.Approval.By == cellv1.PolicySettled:
			return &Error{Status: http.StatusConflict, Code: "already-decided", Msg: "This change is not needed any more",
				Detail:   "The problem it was for is gone: " + cr.Spec.Approval.Reason + ". Nothing was changed.",
				Next:     []Step{{Text: "If you want it anyway, ask the agent for it again."}},
				Evidence: "/v0/changes/" + cr.Name}
		case decision == "Approved" && cr.Spec.Approval.Decision == decision && cr.Spec.Approval.ByID != "" && cr.Spec.Approval.ByID == c.ID && checks == nil && edit == nil:
			return nil // their yes stands, a second one adds nothing (E-692)
		case decision == "Rejected" && cr.Status.Code == cellv1.CodeNoRoom && cr.Status.Phase == cellv1.RunPending:
			// An install that waits for room can be let go (E-791).
		case decision == "Rejected" && cr.Annotations[cellv1.AnnotationAfter] != "" && cr.Status.Phase == cellv1.RunPending:
			// So can one that waits for the step before it (E-1289).
		case cr.Spec.Approval.Decision != "":
			return &Error{Status: http.StatusConflict, Code: "already-decided", Msg: "This change was already decided",
				Detail:   fmt.Sprintf("%s %s it, so your decision changes nothing.", cr.Spec.Approval.By, strings.ToLower(string(cr.Spec.Approval.Decision))),
				Evidence: "/v0/changes/" + cr.Name}
		case cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunSucceeded:
			return &Error{Status: http.StatusConflict, Code: "change-ended", Msg: "This change already ended", Detail: cr.Status.Message,
				Evidence: "/v0/changes/" + cr.Name}
		}
		if decision == "Approved" {
			if err := s.recentFor(r.Context(), c, cr.Spec); err != nil {
				return err
			}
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
			return &Error{Status: http.StatusConflict, Code: "change-busy", Msg: "The decision did not go through",
				Detail:   "The platform updated this change at the same moment, again and again.",
				Next:     []Step{{Text: "Try again in a few seconds."}},
				Evidence: "/v0/changes/" + r.PathValue("name")}
		}
		if checks != nil && apierrors.IsInvalid(err) {
			return errorf(http.StatusBadRequest, "These checks do not fit | One of them has a value it cannot take. | Look at them again. | raw: %v", err)
		}
		if edit != nil && apierrors.IsInvalid(err) {
			return errorf(http.StatusBadRequest, "This change does not fit the app | One of the values has a form it cannot take. Nothing was changed. | Look at it again. | raw: %v", err)
		}
		return err
	}
	// An assistant that goes is signed out at once.
	if decision == "Approved" && cr.Spec.Action == "remove" {
		if a, err := s.appNow(r.Context(), cr.Spec.App); err != nil {
			return err
		} else if a == nil || !a.Spec.IsAssistant() {
			// Any other app has no sign-in of its own.
		} else if err := s.Identity.RemoveOwnAssistant(r.Context(), keycloak.AssistantPrefix+a.Name); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
			return identityError(err)
		}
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
		// Patch, when sent, replaces an update's patch (E-527).
		Patch json.RawMessage `json:"patch"`
		// Trust lets this command run by itself in the app from now on,
		// with any plain value in the words it opens (E-531).
		Trust *struct {
			Open []int32 `json:"open"`
		} `json:"trust"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var rule *cellv1.CommandRule
	if req.Trust != nil {
		if err := s.recent(r.Context(), c, today); err != nil {
			return err
		}
		var err error
		if rule, err = s.trusting(r.Context(), c, r.PathValue("name"), req.Trust.Open); err != nil {
			return err
		}
	}
	var edit *changeEdit
	if len(req.Patch) > 0 && string(req.Patch) != "null" {
		var err error
		if edit, err = s.editing(r.Context(), r.PathValue("name"), req.Patch, req.Revision); err != nil {
			return err
		}
	}
	if rule == nil {
		return s.decide(w, r, c, "Approved", "", req.Revision, req.Checks, edit)
	}
	rec := httptest.NewRecorder()
	if err := s.decide(rec, r, c, "Approved", "", req.Revision, req.Checks, edit); err != nil {
		return err
	}
	if err := s.trust(r.Context(), c, r.PathValue("name"), *rule); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rec.Code)
	_, err := w.Write(rec.Body.Bytes())
	return err
}

// trusting is the rule an admin's yes on a command found out makes (E-531):
// the command, with any plain value in the words the admin opened and the
// rest as approved, runs by itself in the app from then on. Only an admin
// gives it, in their own name, on a command that offers one.
func (s *Server) trusting(ctx context.Context, c *Caller, name string, open []int32) (*cellv1.CommandRule, error) {
	if c.Role != RoleAdmin || c.Via == ViaApp {
		return nil, errorf(http.StatusForbidden, "This needs an admin in person | It lets agents act in an app without asking. | Ask an admin.")
	}
	cr, err := s.change(ctx, name)
	if err != nil {
		return nil, err
	}
	rule, ok := cr.Spec.Command.Rule(open)
	if cr.Spec.Action != "command" || !ok {
		return nil, &Error{Status: http.StatusBadRequest, Code: "no-rule", Msg: "This change offers no such rule",
			Detail: fmt.Sprintf("Only a command an agent found out can run by itself again, and only the words offered for it (%v) may take other values.", cr.Spec.Command.Openable()),
			Next:   []Step{{Text: "Open only the words offered, or approve it without the rule."}}, Raw: "ruleOffer.openable",
			Evidence: "/v0/changes/" + name}
	}
	return &rule, nil
}

// trust adds rule to the app as a change the admin approves at once: it
// changes the app's spec, so it runs as every change does.
func (s *Server) trust(ctx context.Context, c *Caller, change string, rule cellv1.CommandRule) error {
	cr, err := s.change(ctx, change)
	if err != nil {
		return err
	}
	if _, err := s.addRules(ctx, c, cr.Spec.App, []cellv1.CommandRule{rule}, "approved with change "+change); err != nil {
		return fmt.Errorf("change %s is approved, but the rule did not go in: %w", change, err)
	}
	return nil
}

// changeEdit is an update's patch as the decider edited it (E-527), made
// on app as they saw it.
type changeEdit struct {
	patch json.RawMessage
	// reason is what the edit adds to the change's reason: the cost of a
	// second copy, a move to other machines.
	reason string
	app    *cellv1.App
}

// editing makes the patch a decider sent with their yes what an update
// writes, as a proposal's is (prepareUpdate): on the app as it is now,
// which must be the revision they saw. Only an update's own patch is
// edited; a whole manifest (a deploy's build, an undo) stays as it was
// read. nil for a change already decided or ended: decide says why.
func (s *Server) editing(ctx context.Context, name string, patch json.RawMessage, revision *string) (*changeEdit, error) {
	cr, err := s.change(ctx, name)
	if err != nil {
		return nil, err
	}
	if cr.Spec.Approval.Decision != "" || cr.Status.Phase.Ended() {
		return nil, nil
	}
	if err := notEditable(cr); err != nil {
		return nil, err
	}
	app, err := s.app(ctx, cr.Spec.App)
	if err != nil {
		return nil, err
	}
	if err := sawRevision(cr, app, revision); err != nil {
		return nil, err
	}
	// The edited change runs on the app as it is now in any case (apply).
	req := updateRequest{Patch: patch, held: credentialsIn(cr.Spec.Patch)}
	if _, err := s.prepareUpdate(ctx, app, &req); err != nil {
		return nil, err
	}
	return &changeEdit{patch: req.Patch, reason: req.Reason, app: app}, nil
}

// credentialsIn are the secrets patch declares: the change was recorded with
// their values in the cell (E-800), so an edit of it may keep them.
func credentialsIn(patch *apiextensionsv1.JSON) []string {
	var p struct {
		Needs struct {
			Credentials []cellv1.Credential `json:"credentials"`
		} `json:"needs"`
	}
	if patch == nil || json.Unmarshal(patch.Raw, &p) != nil {
		return nil
	}
	var out []string
	for _, c := range p.Needs.Credentials {
		out = append(out, c.Name)
	}
	return out
}

// notEditable says why cr's patch cannot be edited before the yes, nil
// when it can (E-527): only an update's own patch is, not a whole manifest
// (a deploy's build, an undo). getChange's editable says the same.
func notEditable(cr *cellv1.ChangeRequest) *Error {
	switch {
	case cr.Spec.Action == "install":
		return &Error{Status: http.StatusConflict, Code: "not-editable", Msg: "An install cannot be edited",
			Detail:   fmt.Sprintf("The install of %s brings everything the app is set up with, and an edit would no longer match it.", cr.Spec.App),
			Next:     []Step{{Text: "Approve it as it is and change the app afterwards, or decline it and say what you want instead.", Operation: "rejectChange"}},
			Evidence: "/v0/changes/" + cr.Name}
	case cr.Spec.Action != "update" || cr.Spec.Patch == nil:
		return &Error{Status: http.StatusConflict, Code: "not-editable", Msg: "This change has no settings to edit",
			Detail:   fmt.Sprintf("A %s of %s changes no version or setting.", cr.Spec.Action, cr.Spec.App),
			Next:     []Step{{Text: "Approve it as it is, or decline it and say what you want instead.", Operation: "rejectChange"}},
			Evidence: "/v0/changes/" + cr.Name}
	case cr.Spec.Replace != nil || cr.Spec.Manifest != nil || cr.Labels[cellv1.LabelDeploy] != "":
		return &Error{Status: http.StatusConflict, Code: "not-editable", Msg: "This change cannot be edited",
			Detail:   fmt.Sprintf("It sets all of %s up anew, from a deploy or an undo, and an edit would no longer match it.", cr.Spec.App),
			Next:     []Step{{Text: "Decline it and run the deploy again with the setting you want.", Operation: "rejectChange"}},
			Evidence: "/v0/changes/" + cr.Name}
	}
	return nil
}

// apply puts the edit in cr: the patch, its risk, what it adds to the
// reason, the patch as proposed beside it, and the pin to the app it was
// made on.
func (e *changeEdit) apply(cr *cellv1.ChangeRequest) {
	cr.Spec.Proposed, cr.Spec.Patch = cr.Spec.Patch, &apiextensionsv1.JSON{Raw: e.patch}
	cr.Spec.Risk = patchRisk(e.patch)
	if e.reason != "" && !strings.Contains(cr.Spec.Reason, strings.TrimSpace(e.reason)) {
		cr.Spec.Reason += e.reason
	}
	if cr.Annotations == nil {
		cr.Annotations = map[string]string{}
	}
	cr.Annotations[cellv1.AnnotationAppGeneration] = strconv.FormatInt(e.app.Generation, 10)
	cr.Annotations[cellv1.AnnotationAppUID] = string(e.app.UID)
}

// sawRevision checks the revision of app a person saw when they decided on cr
// against the app as it is now (E-247).
func sawRevision(cr *cellv1.ChangeRequest, app *cellv1.App, revision *string) error {
	switch {
	case revision == nil && app == nil:
		// There is no app yet that could have changed since.
	case revision == nil:
		return errorf(http.StatusBadRequest, "Look at this change once more first | A yes counts only for exactly what you saw. | Load the page and decide again. | raw: revision of %s missing", cr.Spec.App)
	case *revision != revisionOf(app):
		name := cr.Spec.App
		if app != nil {
			name = titleOf(app)
		}
		return &Error{Status: http.StatusConflict, Code: "app-changed", Msg: fmt.Sprintf("%s changed since you looked at this change", name),
			Detail:   "Another change reached the app after you opened this one, so an approval now could cover something you did not see.",
			Next:     []Step{{Text: "Look at the change again, then decide."}},
			Evidence: "/v0/changes/" + cr.Name}
	}
	return nil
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
	if name == "" {
		return nil, nil // a plan or a setting of the cell, say
	}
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
	if err := sawRevision(cr, app, revision); err != nil {
		return err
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
	// It joins the line of the task's changes for the app (E-1289), unless it
	// was made for the app without what one before it sets.
	if cr.Spec.Action != "install" && !cr.Spec.Command.Reads() && !cr.Spec.Direct.Reads() {
		before, err := s.changesBefore(ctx, cr.Spec.App, cr.Spec.Task)
		if err != nil {
			return err
		}
		if before.runs != "" && !before.sets(cr.Spec.Patch) {
			metav1.SetMetaDataAnnotation(&cr.ObjectMeta, cellv1.AnnotationAfter, before.runs)
		}
	}
	// Its answer, or the letter the conversation went on from (E-1039).
	var a *cellv1.TaskAnswer
	named := func(o cellv1.TaskOption) bool { return o.Change == cr.Name }
	if x := t.Status.Answer; x != nil && slices.ContainsFunc(x.Options, named) {
		a = x
	} else if l := t.Status.Letter; l != nil && slices.ContainsFunc(l.Answer.Options, named) {
		a = &l.Answer
	} else {
		return nil
	}
	// What a round recommends stands each for itself (E-891): only two ways
	// for one app exclude each other there.
	round := t.Spec.Kind == cellv1.TaskRound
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
		if other.Spec.Approval.Decision != "" || other.Status.FinishedAt != nil || round && other.Spec.App != cr.Spec.App {
			continue
		}
		oa, err := s.appOrNil(ctx, c, other.Spec.App)
		if err != nil {
			return err
		}
		if !mine(&other, oa) {
			return errorf(http.StatusForbidden, "An admin decides this one | It is one of several ways, and another of them needs an admin. | Ask an admin. | raw: %s waits for an admin", other.Name)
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
			if round && other.Spec.App != cr.Spec.App {
				return nil
			}
			switch {
			case other.Spec.Approval.Decision == "Approved":
				return errorf(http.StatusConflict, "Another way was chosen already | Only one of these can happen. | Look at what was chosen (listChanges) | raw: change %s", other.Name)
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
	if err := readJSON(r, &req); err != nil {
		return err
	}
	reason := strings.TrimSpace(req.Reason)
	if n := utf8.RuneCountInString(reason); n > maxRejectReason {
		return errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d is the most. | Say it shorter.", n, maxRejectReason)
	}
	return s.decide(w, r, c, "Rejected", reason, nil, nil, nil)
}

// undoChange puts back the manifest a finished update replaced (E-221),
// or the data a finished restore replaced (E-527): a new update or restore
// like any other, with a backup first and a rollback on failure, approved
// by the admin who asks. Only while the app is as that change left it, so
// no later change is lost.
func (s *Server) undoChange(w http.ResponseWriter, r *http.Request, c *Caller) error {
	cr, err := s.change(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if cr.Spec.App == cell.MailBackupKey {
		return &Error{Status: http.StatusConflict, Code: "no-undo", Msg: "A restore of the mailboxes has no undo",
			Detail:   "The mailboxes come back from their nightly copy, not from a backup of an app.",
			Next:     []Step{{Text: "Bring back the copy from the night before on the Mail page, under Mail backup."}},
			Evidence: "/v0/changes/" + cr.Name}
	}
	app, err := s.app(r.Context(), cr.Spec.App)
	if err != nil {
		return err
	}
	var spec cellv1.ChangeRequestSpec
	switch {
	case cr.Spec.Action == "restore" && cr.Spec.Path != "":
		return &Error{Status: http.StatusConflict, Code: "no-undo", Msg: "What came back from a backup beside the rest has no undo",
			Detail:   "It overwrote nothing. If it is not needed, delete it in the app.",
			Evidence: "/v0/changes/" + cr.Name}
	case cr.Spec.Action == "restore":
		if spec, err = s.undoRestore(r.Context(), cr, app); err != nil {
			return err
		}
	case cr.Spec.Action != "update" || cr.Status.Phase != cellv1.RunSucceeded || cr.Status.PreviousSpec == nil || cr.Status.AppliedGeneration == 0:
		return &Error{Status: http.StatusConflict, Code: "no-undo", Msg: fmt.Sprintf("Change %s has nothing to undo", cr.Name),
			Detail:   "Only an update or a restore that went through is undone. A restart changed nothing; an install is undone by removing the app.",
			Next:     []Step{{Text: "Remove the app to undo an install.", Operation: "removeApp"}},
			Evidence: "/v0/changes/" + cr.Name}
	default:
		newest, err := s.grewSince(r.Context(), app, cr)
		if err != nil {
			return err
		}
		if app.Generation != newest || cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID) {
			return errorf(http.StatusConflict, "Something newer builds on this change | %s was changed again after it. | Undo the newer changes first, starting with the last (listChanges) | raw: change %s", app.Name, cr.Name)
		}
		cur, err := json.Marshal(app.Spec)
		if err != nil {
			return err
		}
		// The room it got since stays (E-383), so the rest can go back.
		prev := cr.Status.PreviousSpec.Raw
		var was cellv1.AppSpec
		if err := json.Unmarshal(prev, &was); err != nil {
			return err
		}
		if len(cellv1.Grown(was, app.Spec)) > 0 {
			was.KeepSizes(app.Spec)
			if prev, err = json.Marshal(was); err != nil {
				return err
			}
			if jsonpatch.Equal(cur, prev) {
				return &Error{Status: http.StatusConflict, Code: "no-undo", Msg: titleOf(app) + " keeps the room it got",
					Detail:   "All this change did was give it more room, and a volume never gets smaller again. It does no harm: the app works as before.",
					Next:     []Step{{Text: "See what else takes room on the machines.", Operation: "getStorage"}},
					Evidence: "/v0/changes/" + cr.Name}
			}
		}
		patch, err := jsonpatch.CreateMergePatch(cur, prev)
		if err != nil {
			return err
		}
		spec = cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Risk: patchRisk(patch), Patch: &apiextensionsv1.JSON{Raw: patch}}
		// A merge patch removes what it sets to null: one the old manifest
		// held is written whole.
		if got, err := jsonpatch.MergePatch(cur, patch); err != nil || !jsonpatch.Equal(got, prev) {
			spec.Replace = &apiextensionsv1.JSON{Raw: prev}
		}
	}
	// Back can mean open again: held to what it does, like any change (E-1142).
	if err := s.recentFor(r.Context(), c, spec); err != nil {
		return err
	}
	spec.Reason = "Undo of " + cr.Name
	spec.Requester = cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	spec.Approval = cellv1.Approval{Required: true}
	undo := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: app.Name + "-" + spec.Action + "-",
		Annotations: map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10), cellv1.AnnotationAppUID: string(app.UID), cellv1.AnnotationUndoes: cr.Name}}, Spec: spec}
	if form := cr.Labels[cell.LabelUpdateForm]; form != "" {
		// What the catalog brought goes with the version, as no one's choice:
		// the next version brings it again (E-1170).
		undo.Labels = map[string]string{cell.LabelUpdateForm: form}
	}
	if v := app.Spec.Version; spec.Action == "update" && versionOf(cr.Status.PreviousSpec) != v && len(validation.IsValidLabelValue(v)) == 0 {
		// The next night does not bring back what a person just took away.
		if undo.Labels == nil {
			undo.Labels = map[string]string{}
		}
		undo.Labels[cell.LabelUndone] = v
	}
	ctx, cancel := toEnd(r.Context())
	defer cancel()
	affects(ctx, "app/"+app.Name)
	if err := s.Kube.Create(ctx, undo); err != nil {
		return err
	}
	affects(ctx, "change/"+undo.Name)
	// Recorded without a decision and decided in a call of its own, as
	// admission asks of every person's decision. Should that call fail, the
	// undo waits for an approval like any change.
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if undo, err = s.change(ctx, undo.Name); err != nil {
			return err
		}
		undo.Spec.Approval.Decision, undo.Spec.Approval.By, undo.Spec.Approval.ByID, undo.Spec.Approval.At = "Approved", c.Username, c.ID, &metav1.Time{Time: s.now()}
		return s.Kube.Update(ctx, undo)
	}); err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, viewChange(undo))
	return nil
}

// grewSince is the generation of app after cr, as far as it only got more
// room (E-942): what was changed before can still be undone then. What gave
// it room long ago has left the cluster (E-1057).
func (s *Server) grewSince(ctx context.Context, app *cellv1.App, cr *cellv1.ChangeRequest) (int64, error) {
	var all cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &all); err != nil {
		return 0, err
	}
	gen, grew := cr.Status.AppliedGeneration, map[int64]bool{}
	grow := func(changes []cellv1.ChangeRequest) {
		for _, c := range changes {
			// Another installation of the name counted its own generations.
			if c.Spec.App == app.Name && onlyGrew(&c) && c.Status.Phase == cellv1.RunSucceeded && (c.Status.AppUID == "" || c.Status.AppUID == string(app.UID)) {
				grew[c.Status.AppliedGeneration] = true
			}
		}
		for grew[gen+1] {
			gen++
		}
	}
	if grow(all.Items); gen < app.Generation {
		past, err := s.pastChanges(ctx, store.PastFilter{Apps: []string{app.Name}, Since: changeEnd(cr)})
		if err != nil {
			return 0, err
		}
		grow(past)
	}
	return gen, nil
}

// onlyGrew tells whether cr gave its app more room and did nothing else.
func onlyGrew(cr *cellv1.ChangeRequest) bool {
	// Asked of every change in the log, so what names no size is out at once.
	if p := cr.Spec.Patch; p == nil || cr.Status.PreviousSpec == nil || !bytes.Contains(p.Raw, []byte(`"needs"`)) {
		return false
	}
	var before cellv1.AppSpec
	return json.Unmarshal(cr.Status.PreviousSpec.Raw, &before) == nil && cr.Spec.OnlyGrows(before)
}

// undoRestore is the restore that undoes restore cr of app (E-527): it
// brings back the backup cr took right before it, while that backup is
// kept and no later change of the app could be lost. A restore leaves the
// app's generation as it was, so later changes are read from the log.
func (s *Server) undoRestore(ctx context.Context, cr *cellv1.ChangeRequest, app *cellv1.App) (cellv1.ChangeRequestSpec, error) {
	refuse := func(msg, detail string, next ...Step) (cellv1.ChangeRequestSpec, error) {
		return cellv1.ChangeRequestSpec{}, &Error{Status: http.StatusConflict, Code: "no-undo", Msg: msg, Detail: detail, Next: next, Evidence: "/v0/changes/" + cr.Name}
	}
	title := titleOf(app)
	pre := cr.Status.Backup
	switch {
	case cr.Status.Phase != cellv1.RunSucceeded || cr.Status.FinishedAt == nil:
		return refuse(fmt.Sprintf("Restore %s did not go through", cr.Name),
			"Only a restore that brought its backup back is undone; a failed one rolled back by itself.")
	case cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID):
		return refuse(fmt.Sprintf("%s was installed again after restore %s", title, cr.Name),
			"The app the restore changed is gone, and with it what the restore replaced.")
	case pre == "" || pre == "none":
		return refuse(fmt.Sprintf("Nothing was kept from before restore %s", cr.Name),
			"The restore took no backup first, so there is no state to go back to.")
	}
	var b cellv1.Backup
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: pre}, &b); apierrors.IsNotFound(err) || err == nil && b.Status.Phase != cellv1.RunCompleted {
		return refuse(fmt.Sprintf("The backup from before restore %s is gone", cr.Name),
			fmt.Sprintf("Backup %s held %s as it was before the restore. It is no longer kept, so the state before cannot come back.", pre, title),
			Step{Text: "Bring back another backup of the app.", Operation: "restoreApp"})
	} else if err != nil {
		return cellv1.ChangeRequestSpec{}, err
	}
	var all cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &all); err != nil {
		return cellv1.ChangeRequestSpec{}, err
	}
	for _, later := range all.Items {
		// A restart, a cut off network or more room changes neither what it is
		// set to nor data; the backup from before brings the admin password of
		// its time along.
		if later.Name == cr.Name || later.Spec.App != app.Name || later.Status.StartedAt == nil || later.Status.StartedAt.Before(cr.Status.FinishedAt) || onlyGrew(&later) ||
			slices.Contains([]string{"restart", "isolate", "reconnect", "password"}, later.Spec.Action) {
			continue
		}
		return refuse(fmt.Sprintf("%s changed after restore %s", title, cr.Name),
			fmt.Sprintf("Change %s (%s) ran after the restore. Going back to the state before the restore would lose it.", later.Name, cmp.Or(later.Spec.Action, "update")),
			Step{Text: "Undo the later changes first, newest first.", Operation: "undoChange"})
	}
	return cellv1.ChangeRequestSpec{App: app.Name, Action: "restore", Backup: pre, Risk: "high"}, nil
}

// approveNew records c's approval of the change name, which the API made
// without a decision, as admission asks of every person's decision. The
// operator may write the change in between, so it reads it again.
func (s *Server) approveNew(ctx context.Context, name string, c *Caller, reason string) (*cellv1.ChangeRequest, error) {
	var cr *cellv1.ChangeRequest
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if cr, err = s.change(ctx, name); err != nil {
			return err
		}
		cr.Spec.Approval.Decision, cr.Spec.Approval.By, cr.Spec.Approval.ByID, cr.Spec.Approval.At = "Approved", c.Username, c.ID, &metav1.Time{Time: s.now()}
		cr.Spec.Approval.Reason = reason
		return s.Kube.Update(ctx, cr)
	})
	return cr, err
}
