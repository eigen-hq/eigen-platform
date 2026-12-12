package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	jsonpatch "github.com/evanphx/json-patch/v5"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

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
			return &Error{Status: http.StatusForbidden, Code: "decision-not-yours", Msg: "Only an admin decides on this change",
				Detail:   fmt.Sprintf("You decide on updates, restarts and restores of apps open only to your departments. This %s of %s needs an admin.", cr.Spec.Action, cr.Spec.App),
				Next:     []Step{{Text: "Ask an admin to decide."}},
				Evidence: "/v0/changes/" + cr.Name}
		}
		switch {
		case cr.Spec.Approval.Decision != "":
			return &Error{Status: http.StatusConflict, Code: "already-decided", Msg: "This change was already decided",
				Detail:   fmt.Sprintf("%s %s it, so your decision changes nothing.", cr.Spec.Approval.By, strings.ToLower(string(cr.Spec.Approval.Decision))),
				Evidence: "/v0/changes/" + cr.Name}
		case cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunSucceeded:
			return &Error{Status: http.StatusConflict, Code: "change-ended", Msg: "This change already ended", Detail: cr.Status.Message,
				Evidence: "/v0/changes/" + cr.Name}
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
			return &Error{Status: http.StatusConflict, Code: "change-busy", Msg: "The decision did not go through",
				Detail:   "The platform updated this change at the same moment, again and again.",
				Next:     []Step{{Text: "Try again in a few seconds."}},
				Evidence: "/v0/changes/" + r.PathValue("name")}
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
		name := cr.Spec.App
		if app != nil {
			name = titleOf(app)
		}
		return &Error{Status: http.StatusConflict, Code: "app-changed", Msg: fmt.Sprintf("%s changed since you looked at this change", name),
			Detail:   "Another change reached the app after you opened this one, so an approval now could cover something you did not see.",
			Next:     []Step{{Text: "Look at the change again, then decide."}},
			Evidence: "/v0/changes/" + cr.Name}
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
