package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// --- changes to apps -------------------------------------------------------

// maxFailedChanges is how many changes of one app may fail or roll back in a
// task before the agent tries on: each one interrupts who works in the app.
// A copy of it is there to try on, and what failed before a person last said
// something counts no more: they know, and want it to go on (E-1700). A step
// their order names runs all the same, once (E-1703).
const maxFailedChanges = 3

// record writes a ChangeRequest for the caller and answers it. What the
// caller may decide themselves is decided with it (E-692); a policy decides
// a person's own change to their personal app (E-190) and an agent's change
// the operator can undo (E-95, E-205). The rest waits for someone who may.
// A change pinned to an app runs on that app as it was read, or not at all.
func (s *Server) record(ctx context.Context, c *Caller, w http.ResponseWriter, spec cellv1.ChangeRequestSpec, pin ...*cellv1.App) error {
	ctx, cancel := toEnd(ctx)
	defer cancel()
	cr, err := s.newChange(ctx, c, spec, pin...)
	if err != nil {
		return err
	}
	if cr, err = s.approveOwn(ctx, c, cr); err != nil {
		return err
	}
	v := changeForAgent(c, viewChange(cr))
	if c.Role == RoleAgent && cr.Spec.Approval.Decision == "" {
		if v.WhoDecides, err = s.whoDecides(ctx, taskOf(ctx), cr); err != nil {
			// The change stands; an error would have the agent propose it again.
			slog.WarnContext(ctx, "who decides on a change", "change", cr.Name, "error", err)
		} else {
			v.WhoDecides = notYet + v.WhoDecides
		}
	}
	// An approval names the app as it is now (E-247), and a removal what
	// goes with it (E-796).
	if asks := c.Role != RoleAgent && cr.Spec.Approval.Decision == ""; asks || cr.Spec.Action == "remove" {
		app, err := s.appNow(ctx, cr.Spec.App)
		if err != nil {
			return err
		}
		if asks {
			v.Revision = revisionOf(app)
		}
		if v.Removal, err = s.removal(ctx, c, cr, app); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

// toEnd is ctx for recording a change and approving it: two writes that
// belong together, so a page closed or loaded again in between does not
// leave a person's own change waiting for a yes they gave (E-692).
func toEnd(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

// approveOwn approves cr, which c just asked for, when c is a person who
// may decide it: who asks for what they may approve is not asked again
// (E-692), and neither is who asks through their own assistant (E-710). It
// stays undecided for everyone else: what an app sends for them is not
// their own yes.
func (s *Server) approveOwn(ctx context.Context, c *Caller, cr *cellv1.ChangeRequest) (*cellv1.ChangeRequest, error) {
	if c.Role == RoleAgent || c.Via == ViaApp || cr.Spec.Approval.Decision != "" {
		return cr, nil
	}
	mine, _, err := s.decider(ctx, c)
	if err != nil {
		return nil, err
	}
	app, err := s.appOrNil(ctx, c, cr.Spec.App)
	if err != nil || !mine(cr, app) {
		return cr, err
	}
	if err := s.approveAs(ctx, c, cr.Name); err != nil {
		// The change stands and waits, so its answer says that.
		slog.WarnContext(ctx, "a person's own change waits for approval", "change", cr.Name, "error", err)
	}
	return s.change(ctx, cr.Name)
}

// notYet begins every whoDecides: a model told only who says yes wrote "made
// Anna an admin, but not carried out yet" (E-1288).
const notYet = "Nothing has happened yet. Write what will be once they say yes (\"Say yes, and Anna becomes an admin\"), never that you did it. Who says yes: "

// decidesHere is whoDecides for one who says yes in the conversation itself.
const decidesHere = "The person you answer, right here: a yes from them is enough. Ask for it at the end of your answer (with answer, not with ask), without a change number. " + theyDecide + " If they write something else first, propose it again before you ask again."

// lettersReaders is whoDecides for what a round proposes.
const lettersReaders = "The admins who read your letter, with the button under it."

// theyDecide keeps the agent from sending the one who decides to an admin,
// whom its tools speak of.
const theyDecide = "They decide this themselves: tell them that a clear yes here is enough, and name no approval, admin or other place it waits for."

// whoDecides says who may say yes to cr, which waits, and where (E-798):
// the agent cannot see it, and its answer owes it to the reader. Each case
// names one way only, as a model repeats every way it reads (E-840).
func (s *Server) whoDecides(ctx context.Context, task taskRef, cr *cellv1.ChangeRequest) (string, error) {
	const where = "on the console's Changes page"
	switch {
	case task.Requester.Kind == "Human":
	case task.Kind == cellv1.TaskRound:
		return lettersReaders, nil
	default:
		return "An admin, " + where + ".", nil
	}
	who, err := s.asker(ctx, task)
	if err != nil {
		return "", err
	}
	mine, _, err := s.decider(ctx, who)
	if err != nil {
		return "", err
	}
	app, err := s.appOrNil(ctx, who, cr.Spec.App)
	if err != nil {
		return "", err
	}
	here, err := s.changeHere(ctx, cr, task.Name)
	switch {
	case err != nil:
		return "", err
	case !mine(cr, app):
		return "Not the person you answer: an admin has to, " + where + ".", nil
	case task.Parent != "":
		return "The person this is for: a clear yes from them in their own conversation is enough. Pass that on.", nil
	case here:
		return decidesHere, nil
	}
	return "The person you answer, right here: ask them in one friendly sentence, by what it does and never by its number. Once they say yes, call approveChange with their words in askedFor. " + theyDecide, nil
}

// whilePaused tells whether a change runs on a paused app (E-569): its
// start, its removal, and a cut off the network or back. Anything else
// needs it running.
func whilePaused(spec cellv1.ChangeRequestSpec) bool {
	switch spec.Action {
	case "remove", "isolate", "reconnect":
		return true
	case "update", "":
		if spec.Patch == nil {
			return false
		}
		_, ok := cellv1.PausePatch(spec.Patch.Raw)
		return ok
	}
	return false
}

// pausedError refuses what a paused app cannot do (E-569).
func pausedError(a *cellv1.App) *Error {
	title := cmp.Or(a.Spec.Title, a.Name)
	return &Error{Status: http.StatusConflict, Code: "app-paused", Msg: title + " is paused",
		Detail: "Nothing of it runs while it is paused, so it cannot be changed, restarted, backed up or restored. Its data is as it was when it was paused.",
		Next:   []Step{{Text: "Start " + title + " again, then try once more.", Operation: "updateApp"}}}
}

// noPlaceError refuses what needs a backup of the app first, while the cell
// has no place for one (E-910).
func noPlaceError(a *cellv1.App) *Error {
	title := cmp.Or(a.Spec.Title, a.Name)
	return &Error{Status: http.StatusConflict, Code: "no-backup-place", Msg: title + " cannot take this yet",
		Detail: "Before a step like this I copy the app's data, so that I can restore it if something goes wrong. There is no place for such copies yet. " + title + " keeps running as it is.",
		Next:   []Step{{Text: "Choose where the copies go, then try once more.", Operation: "setBackupTarget"}}}
}

// onlyTitle tells an update that gives an app another name and does nothing
// else.
func onlyTitle(spec cellv1.ChangeRequestSpec) bool {
	var patch map[string]json.RawMessage
	return (spec.Action == "update" || spec.Action == "") && spec.Patch != nil && json.Unmarshal(spec.Patch.Raw, &patch) == nil && len(patch) == 1 && patch["title"] != nil
}

// proposalTaskKey carries the task whose proposal a person approves, so
// the changes it starts are that task's.
type proposalTaskKey struct{}

// newChange is record without the answer.
func (s *Server) newChange(ctx context.Context, c *Caller, spec cellv1.ChangeRequestSpec, pin ...*cellv1.App) (*cellv1.ChangeRequest, error) {
	leftover, err := s.changeable(ctx, c, spec)
	if err != nil {
		return nil, err
	}
	spec.Requester = cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	spec.Approval = cellv1.Approval{Required: true}
	if err := s.fromTask(ctx, c, &spec); err != nil {
		return nil, err
	}
	if c.Role != RoleAgent {
		if err := s.recentFor(ctx, c, spec); err != nil {
			return nil, err
		}
	}
	// why a person decides on an agent's change (E-690).
	why, after := "", "" // and the change of its task it runs after
	var run *metav1.Time
	if c.Role == RoleAgent {
		// The news of each change wakes the task again (E-109): a cap keeps
		// changes that do not work from going round without end. The lock
		// holds until the change exists, so parallel calls see each other.
		unlock, err := s.lock(ctx, lockProposing)
		if err != nil {
			return nil, err
		}
		defer unlock()
		var judged *cellv1.App
		if why, after, judged, err = s.agentsChange(ctx, &spec); err != nil {
			return nil, err
		}
		if judged != nil {
			pin = append(pin, judged)
		}
		if run, err = s.keepPrivate(ctx, &spec); err != nil {
			return nil, err
		}
	} else if spec.Action != "install" {
		if err := s.ownersChange(ctx, c, &spec); err != nil {
			return nil, err
		}
	}
	// A call is recorded only as it goes by a rule: one a person decides
	// is a plan step (E-608).
	if spec.Action == "call" && spec.Approval.Decision != "Approved" {
		return nil, errCallHeld
	}
	if spec.Risk == "" {
		spec.Risk = "medium"
	}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: spec.App + "-" + spec.Action + "-"}, Spec: spec}
	if leftover {
		cr.Labels = map[string]string{cellv1.LabelLeftover: "true"}
	}
	if form := formOf(ctx); form != "" {
		metav1.SetMetaDataLabel(&cr.ObjectMeta, cell.LabelUpdateForm, form)
	}
	for _, a := range pin {
		cr.Annotations = map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(a.Generation, 10), cellv1.AnnotationAppUID: string(a.UID)}
	}
	if after != "" {
		metav1.SetMetaDataAnnotation(&cr.ObjectMeta, cellv1.AnnotationAfter, after)
	}
	if spec.Approval.Decision == "" && why != "" {
		metav1.SetMetaDataAnnotation(&cr.ObjectMeta, cellv1.AnnotationWhyPerson, why)
	}
	affects(ctx, "app/"+spec.App)
	if err := s.Kube.Create(ctx, cr); err != nil {
		if apierrors.IsInvalid(err) {
			return nil, notTaken(err)
		}
		return nil, err
	}
	affects(ctx, "change/"+cr.Name)
	if run != nil {
		if err := s.setAsideRevised(ctx, cr, run.Time); err != nil {
			return nil, err
		}
	}
	return cr, nil
}

// changeable refuses a change the app does not take now, or not from the
// caller. leftover: the app is gone, and a removal takes the data it left
// (E-564).
func (s *Server) changeable(ctx context.Context, c *Caller, spec cellv1.ChangeRequestSpec) (leftover bool, err error) {
	// A person's assistant changes only on Your assistant (E-503): its
	// reach, settings and image are what the catalog reviewed. A restart
	// is anyone's who may, a removal an admin's (a person who leaves).
	var target cellv1.App
	err = s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &target)
	// A removal of an app that is gone removes the data it left (E-564).
	leftover = spec.Action == "remove" && apierrors.IsNotFound(err)
	if err != nil && !apierrors.IsNotFound(err) {
		return false, err
	} else if err == nil && target.Spec.IsAssistant() {
		switch {
		case spec.Action == "restart":
		case spec.Action == "restore" && spec.Path == "" && (c.Role == RoleAdmin || c.Username == target.Spec.Owner):
			// All of it, as it was one night: nobody reads in it (E-1669).
		case onlyTitle(spec) && (c.Username == target.Spec.Owner || c.Role == RoleAgent && taskOf(ctx).Person == target.Spec.Owner):
			// Its person calls it what they like (E-880).
		case spec.Action == "remove" && c.Role == RoleAdmin:
			if err := s.Identity.RemoveOwnAssistant(ctx, keycloak.AssistantPrefix+target.Name); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
				return false, identityError(err)
			}
		case spec.Action == "remove" && c.Role == RoleAgent && taskOf(ctx).theirHands():
			// It waits for a yes, and the yes signs it out (decide).
		default:
			return false, errorf(http.StatusForbidden, "This is someone's own assistant | %s belongs to %s. | Only they change it, or an agent they ask to (updateMyAssistant)", target.Name, target.Spec.Owner)
		}
	} else if err == nil && target.Spec.Paused && !whilePaused(spec) {
		return false, pausedError(&target)
	} else if err == nil && target.Backed() && (spec.Action == "" || spec.Action == "update") && spec.NeedsCopy(&target) {
		// It would fail at its first step (E-910).
		if t, err := s.backupTarget(ctx); err != nil {
			return false, err
		} else if !t.Configured {
			return false, noPlaceError(&target)
		}
	}
	return leftover, nil
}

// fromTask names the task a change comes from, and the words it was asked for
// in.
func (s *Server) fromTask(ctx context.Context, c *Caller, spec *cellv1.ChangeRequestSpec) error {
	if task, ok := ctx.Value(proposalTaskKey{}).(string); ok && spec.Task == "" {
		spec.Task = task
	}
	// What runs as the person who asked keeps their words too (E-690).
	if task := taskOf(ctx); c.Role != RoleAgent && task.Asked.By != nil && spec.Task == task.Name {
		t, err := s.task(ctx, task.Name)
		if err != nil {
			return err
		}
		if spec.AskedFor = task.Asked.Words; t.IsPrivate() {
			spec.AskedFor = task.askedInPrivate()
		}
	}
	return nil
}

// ownersChange decides a change its app's owner may make themselves.
func (s *Server) ownersChange(ctx context.Context, c *Caller, spec *cellv1.ChangeRequestSpec) error {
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
	return nil
}

// agentsChange settles an agent's change: it applies itself, on the app as it
// was judged here (an install has none) and after the task's change that still
// runs, if any, or why says why a person decides.
func (s *Server) agentsChange(ctx context.Context, spec *cellv1.ChangeRequestSpec) (why, after string, judged *cellv1.App, err error) {
	// An agent proposes changes only for the app its task is about,
	// and for that app's copy (E-319).
	task := taskOf(ctx)
	target, err := s.changeTarget(ctx, *spec, task)
	if err != nil {
		return "", "", nil, err
	}
	// Under its Agent's name; the task names the account.
	spec.Requester = cellv1.Requester{Kind: "Agent", Name: agentOf(ctx).Name}
	spec.Task = task.Name
	before, err := s.changesBefore(ctx, spec.App, task.Name)
	if err != nil {
		return "", "", nil, err
	}
	after = before.runs
	// After a person rejected one, or while one has not ended (it may
	// yet fail), or one of the app that applied itself, a person looks at
	// the next, unless one asked for it: a request is one yes to all it takes,
	// however many steps that is, and they run one after the other (E-1289).
	// A person looks too after the app's last change applied itself and
	// failed in another task (a diagnosis of that failure would repeat
	// it), unless they asked for this one (E-1704). The task itself tries another way, up to the cap (E-690).
	// A change of a copy applies itself also after another failed:
	// trying is what the copy is for (E-319).
	tries := target != nil && target.Spec.CopyOf != nil
	// A command that only reads changes nothing to repeat (E-531).
	reads := spec.Command.Reads()
	within, err := s.changeWithin(*spec, target)
	if err != nil {
		return "", "", nil, err
	}
	old := false // what they asked for is no yes to this (E-1142)
	if ok, err := s.asksFor(ctx, task.Asked, *spec, target); err != nil {
		return "", "", nil, err
	} else if ok && task.Asked.byAdmin() {
		if old = !task.Asked.yesTo(within); !old {
			spec.AskedFor = task.Asked.Words
		}
	}
	called := spec.App
	if target != nil {
		called = titleOf(target)
	}
	named := spec.AskedFor != "" && target != nil && task.Asked.spells(spec.Patch, target) && before.brings(spec.Patch, target)
	if before.failed >= maxFailedChanges && !tries && !reads && !named {
		return "", "", nil, errorf(http.StatusConflict, "%d changes of %s did not work in this task | Each one interrupted the people who use it. | Try the next one on a copy (copyApp), as often as you need, and bring it here once it works there; or say what you found and what you would do next: once a person answers, you can go on here. | raw: task %s", before.failed, called, task.Name)
	}
	if after == "" && spec.AskedFor != "" && spec.Action != "install" {
		after = before.install
	}
	switch {
	case tries || reads:
		after = ""
	case before.rejected:
		return "a person said no to a change of this task", "", nil, nil
	case before.waits, before.others, spec.AskedFor == "" && before.open:
		return "another change of the app or the task has not ended", "", nil, nil
	case target != nil && before.sets(spec.Patch):
		// It was made for the app as it is, so it would take back what the
		// one before it does.
		return "", "", nil, errorf(http.StatusConflict, "An earlier step of this request still changes the same setting of %s | What you propose is made for how it is now, so it would undo that step | Wait for the news of %s, look at the app again (getApp) and then propose this", titleOf(target), after)
	case spec.AskedFor == "" && before.relapse(task.Name):
		return "the app's last change applied itself and failed", "", nil, nil
	}
	if ask, err := s.asksFirst(ctx, agentOf(ctx), task.Ancestors, spec.Action); err != nil {
		return "", "", nil, err
	} else if ask {
		return "a person set the agent to ask first", "", nil, nil
	}
	judged = &cellv1.App{}
	if why, err := s.whyPerson(ctx, *spec, task, judged); err != nil || why != "" {
		if err == nil && old {
			why = "whoever asked for it signed in on an earlier day, and it gives rights or cannot be undone"
		}
		return why, "", nil, err
	}
	spec.Approval.Decision, spec.Approval.By, spec.Approval.At = "Approved", cellv1.PolicyAutonomy, &metav1.Time{Time: s.now()}
	if spec.Action == "install" {
		return "", after, nil, nil
	}
	return "", after, judged, nil
}

// earlier is what the changes before one say about it.
type earlier struct {
	failed   int                     // of the task, for this app: failed or rolled back since a person's last word
	patches  []*apiextensionsv1.JSON // what these set
	rejected bool                    // of the task: a person said no
	open     bool                    // of the task or the app: one has not ended
	waits    bool                    // of the task, for this app: one waits for a person
	others   bool                    // of the app: another task's that applied itself has not ended
	// Of the task, for this app, once approved and not ended: they run one after
	// the other, and runs is the last of them. approving keeps it one line.
	line []*cellv1.ChangeRequest
	runs string
	// The task's install of the app that has not ended: what was asked for
	// comes after it, what repairs it does not wait for it to work.
	install string
	last    *cellv1.ChangeRequest
}

// sets tells whether one that still runs sets a field patch sets too.
func (e *earlier) sets(patch *apiextensionsv1.JSON) bool {
	return slices.ContainsFunc(e.line, func(cr *cellv1.ChangeRequest) bool { return samePlace(cr.Spec.Patch, patch) })
}

// brings tells whether patch sets a value that neither app has nor one that
// failed set: every further try uses one up, so they end (E-1703).
func (e *earlier) brings(patch *apiextensionsv1.JSON, app *cellv1.App) bool {
	now, err := json.Marshal(app.Spec)
	if err != nil {
		return false
	}
	had := valuesIn(now)
	for _, p := range e.patches {
		if p != nil {
			had = append(had, valuesIn(p.Raw)...)
		}
	}
	return slices.ContainsFunc(valuesIn(patch.Raw), func(v string) bool { return !slices.Contains(had, v) })
}

// valuesIn are the values anywhere in raw, however they are written: a file by
// its name, in lower case.
func valuesIn(raw []byte) (out []string) {
	var root any
	if json.Unmarshal(raw, &root) != nil {
		return nil
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, in := range v {
				if k != "digests" { // the platform pins them itself
					walk(in)
				}
			}
		case []any:
			for _, in := range v {
				walk(in)
			}
		case string:
			out = append(out, strings.TrimSpace(strings.ToLower(path.Base(v))))
		case float64:
			out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	walk(root)
	return out
}

// samePlace tells whether two merge patches set the same field.
func samePlace(a, b *apiextensionsv1.JSON) bool {
	if a == nil || b == nil {
		return false
	}
	var x, y map[string]any
	if json.Unmarshal(a.Raw, &x) != nil || json.Unmarshal(b.Raw, &y) != nil {
		return true
	}
	return samePlaces(x, y)
}

func samePlaces(x, y map[string]any) bool {
	for k, v := range x {
		w, both := y[k]
		if !both {
			continue
		}
		in, ok := v.(map[string]any)
		of, too := w.(map[string]any)
		if !ok || !too || samePlaces(in, of) {
			return true
		}
	}
	return false
}

// relapse tells that the app's last change applied itself and failed in
// another task.
func (e earlier) relapse(task string) bool {
	return e.last != nil && e.last.Spec.Approval.By == cellv1.PolicyAutonomy && e.last.Spec.Task != task &&
		(e.last.Status.Phase == cellv1.RunFailed || e.last.Status.Phase == cellv1.RunRolledBack)
}

// changesBefore reads the changes of the app and the task.
func (s *Server) changesBefore(ctx context.Context, app, task string) (e earlier, err error) {
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes); err != nil {
		return e, err
	}
	// What waits for a person of a run before this one makes way for the new
	// change (setAsideRevised), so it holds up nothing.
	t, err := s.task(ctx, task)
	if err != nil {
		return e, err
	}
	run := t.Status.StartedAt
	goes := func(cr *cellv1.ChangeRequest) bool {
		return cr.Spec.App == app && run != nil && cr.CreationTimestamp.Before(run)
	}
	named := map[string]*cellv1.ChangeRequest{}
	for i := range changes.Items {
		named[changes.Items[i].Name] = &changes.Items[i]
	}
	// One behind a change that did not work never starts, also when the
	// operator has not written that down yet.
	var never func(cr *cellv1.ChangeRequest) bool
	never = func(cr *cellv1.ChangeRequest) bool {
		b := named[cr.Annotations[cellv1.AnnotationAfter]]
		return cr.Status.StartedAt == nil && b != nil && (b.Status.Phase.Ended() && b.Status.Phase != cellv1.RunSucceeded || !b.Status.Phase.Ended() && never(b))
	}
	for i, cr := range changes.Items {
		// It changed nothing (E-531, E-536), or it was a call a rule
		// let run, whose failure is mostly the app refusing a wrong id:
		// it must not keep the app's next update from applying itself
		// (E-608). Its backup and health check are its own (E-618).
		// An install that waits for room changed nothing yet, maybe for
		// days (E-791). One that never started, because the one before it
		// did not work, says nothing beside that one (E-1289).
		if cr.Status.Code == cellv1.CodeStepBefore || !cr.Status.Phase.Ended() && never(&cr) || cr.Spec.Command.Reads() || cr.Spec.Direct.Reads() || cr.Spec.Action == "call" || cr.Status.Phase == cellv1.RunPending && cr.Status.Code == cellv1.CodeNoRoom {
			continue
		}
		// Nor does the next change of the app wait for a person while its
		// install runs or is checked: it starts after it, and an install
		// has no rollback that would meet it (E-840).
		if cr.Spec.App == app && cr.Spec.Action == "install" && cr.Spec.Approval.Decision == "Approved" && !cr.Status.Phase.Ended() {
			if cr.Spec.Task == task {
				e.install = cr.Name
			}
			continue
		}
		if f := cr.Status.FinishedAt; cr.Spec.App == app && f != nil && cr.Status.Phase != cellv1.RunRejected && (e.last == nil || e.last.Status.FinishedAt.Before(f)) {
			e.last = &changes.Items[i]
		}
		// Another task's change that applied itself may yet fail too.
		if cr.Spec.App == app && cr.Spec.Approval.By == cellv1.PolicyAutonomy && !cr.Status.Phase.Ended() {
			e.open = true
		}
		if cr.Spec.Task != task {
			e.others = e.others || cr.Spec.App == app && cr.Spec.Approval.By == cellv1.PolicyAutonomy && !cr.Status.Phase.Ended()
			continue
		}
		switch cr.Status.Phase {
		case cellv1.RunFailed, cellv1.RunRolledBack:
			heard := t.Status.LastWord
			if cr.Spec.App == app && (heard == nil || cr.Status.FinishedAt == nil || heard.At.Before(cr.Status.FinishedAt)) {
				e.failed++
				e.patches = append(e.patches, cr.Spec.Patch)
			}
		case cellv1.RunRejected:
			// Set aside for another option or a revision (E-247,
			// E-527): no verdict on it.
			e.rejected = e.rejected || !cr.Spec.Approval.SetAside()
		case cellv1.RunSucceeded:
		default:
			switch {
			case cr.Spec.Approval.Decision == "Rejected":
				// Decided; the operator is about to end it.
				e.rejected = e.rejected || !cr.Spec.Approval.SetAside()
			case cr.Spec.App != app, cr.Spec.Approval.Decision == "" && goes(&cr):
				e.open = true
			case cr.Spec.Approval.Decision == "Approved":
				e.open = true
				e.line = append(e.line, &changes.Items[i])
			default:
				e.open, e.waits = true, true
			}
		}
	}
	// The end of the line: the one no other comes after.
	for _, cr := range e.line {
		if !slices.ContainsFunc(e.line, func(o *cellv1.ChangeRequest) bool { return o.Annotations[cellv1.AnnotationAfter] == cr.Name }) {
			e.runs = cr.Name
		}
	}
	return e, nil
}

// keepPrivate keeps a private task's evidence out of the change log, which
// other tasks read (E-236). run is when the task's run began.
func (s *Server) keepPrivate(ctx context.Context, spec *cellv1.ChangeRequestSpec) (run *metav1.Time, err error) {
	// Read last: a parallel call may have marked it.
	task := taskOf(ctx)
	t, err := s.task(ctx, task.Name)
	if err != nil {
		return nil, err
	}
	if t.IsPrivate() {
		warn := ""
		if strings.HasSuffix(spec.Reason, reusesData+spec.App) {
			warn = reusesData + spec.App
		}
		if spec.AskedFor != "" {
			spec.AskedFor = task.askedInPrivate()
		}
		spec.Reason = fmt.Sprintf("%s of %s by task %s, which read what only %s reads: its reasons stay in the task%s", cmp.Or(spec.Action, "update"), spec.App, task.Name, task.Requester.Name, warn)
	}
	return t.Status.StartedAt, nil
}

// setAsideRevised rejects, by policy:revised, the changes of cr's app that
// cr's task proposed before its current run began at run and that still
// wait for a person (E-527): a later run starts on a person's reply or a
// change's news, and what the agent proposes then for the app is its
// current proposal. Changes of the same run are the options of one answer
// and stay (E-247).
func (s *Server) setAsideRevised(ctx context.Context, cr *cellv1.ChangeRequest, run time.Time) error {
	var list cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	for _, old := range list.Items {
		if old.Name == cr.Name || old.Spec.Task != cr.Spec.Task || old.Spec.App != cr.Spec.App || !old.CreationTimestamp.Time.Before(run) {
			continue
		}
		err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var cur cellv1.ChangeRequest
			if err := s.Kube.Get(ctx, client.ObjectKeyFromObject(&old), &cur); err != nil {
				return client.IgnoreNotFound(err)
			}
			if cur.Spec.Approval.Decision != "" || cur.Status.StartedAt != nil || cur.Status.Phase.Ended() {
				return nil
			}
			cur.Spec.Approval.Decision, cur.Spec.Approval.By, cur.Spec.Approval.At = "Rejected", cellv1.PolicyRevised, &metav1.Time{Time: s.now()}
			cur.Spec.Approval.Reason = "replaced by change " + cr.Name
			return s.Kube.Update(ctx, &cur)
		})
		if err != nil {
			return err
		}
		affects(ctx, "change/"+old.Name)
	}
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

// whyPerson says why a person decides on an agent's change, "" when it
// applies itself (E-690): what cellv1's WhyPerson says of the change; an
// install of anything but a catalog app as the catalog has it (E-237) or
// the copy of the task's app to try a change on (E-460), or onto an earlier
// installation's data; more disk than the machines have; and a task for
// nobody who could make the change: the operator, or an active admin
// (E-91), not through their assistant. It reads the app into a.
func (s *Server) whyPerson(ctx context.Context, spec cellv1.ChangeRequestSpec, task taskRef, a *cellv1.App) (string, error) {
	if spec.Action == "install" {
		if of := copyOf(spec.Patch); spec.App != copyName(task.App) && (!task.everyApp() || of == "" || spec.App != copyName(of)) {
			if ok, err := s.fromCatalog(spec); err != nil || !ok {
				return "it is no app of the catalog as the catalog has it", err
			}
		} else if ok, err := s.copyFits(ctx, spec.Patch); err != nil || !ok {
			return "the machines have no room for the copy, or it is not of the newest backup", err
		}
		if left, err := s.leftData(ctx, spec.App); err != nil || left {
			return "an earlier installation's data goes to the app", err
		}
		if why := spec.WhyPerson(nil); why != "" {
			return why, nil
		}
	} else {
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, a); err != nil {
			return "the app is not installed", client.IgnoreNotFound(err)
		}
		why := spec.WhyPerson
		if formOf(ctx) != "" {
			why = spec.WhyPersonCatalog
		}
		if why := why(a); why != "" {
			return why, nil
		}
		if why, err := s.roomToGrow(ctx, spec, a); err != nil || why != "" {
			return why, err
		}
	}
	const nobody = "the task works for nobody who could decide it"
	if via, err := s.viaApp(ctx, task.Name); err != nil || via {
		return nobody, err
	}
	switch task.Requester.Kind {
	case "Operator":
		return "", nil
	case "Human":
		// A locked admin keeps their groups: requesterOf counts only an
		// active account. A machine account in the admins is no person who
		// could decide.
		if u, err := s.requesterOf(ctx, task.Requester); err != nil || u != nil && RoleOf(u.Groups) == RoleAdmin && !u.Machine {
			return "", err
		}
	}
	return nobody, nil
}

// roomToGrow says why the machines' disks do not hold what an update grows,
// "" when they do: more disk costs money (E-643).
func (s *Server) roomToGrow(ctx context.Context, spec cellv1.ChangeRequestSpec, a *cellv1.App) (string, error) {
	next, ok, err := spec.Next(a)
	if !ok || err != nil || len(cellv1.Grown(a.Spec, next)) == 0 {
		return "", err
	}
	var more int64
	for _, v := range next.Needs.Volumes {
		for _, c := range a.Spec.Needs.Volumes {
			if c.Name == v.Name {
				more += v.Size.Value() - c.Size.Value()
			}
		}
	}
	if c, n := a.Spec.Needs.Database, next.Needs.Database; c != nil && n != nil {
		was, now := c.Room(), n.Room()
		more += now.Value() - was.Value()
	}
	// ok is false without Longhorn: a local cell, whose disk nobody measures.
	room, ok, err := health.Room(ctx, s.Kube)
	if err != nil || !ok || more <= room {
		return "", err
	}
	return "the machines' disks have no room for that much more", nil
}

// fromCatalog tells whether an install is a catalog entry's with at most
// its subdomain chosen, and the groups a person asked for: others would open
// it to more people.
func (s *Server) fromCatalog(cr cellv1.ChangeRequestSpec) (bool, error) {
	var spec cellv1.AppSpec
	patch := cr.Patch
	if patch == nil || json.Unmarshal(patch.Raw, &spec) != nil {
		return false, nil
	}
	apps, err := s.catalog()
	if err != nil {
		return false, err
	}
	for _, e := range apps {
		e.Spec.Words = nil // an install leaves them with the catalog (E-1135)
		e.Spec.Access.Subdomain = spec.Access.Subdomain
		if cr.AskedFor != "" {
			e.Spec.Access.Groups = spec.Access.Groups
		}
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

// copyOf is the app an install copies, "" for any other install.
func copyOf(patch *apiextensionsv1.JSON) string {
	var spec cellv1.AppSpec
	if patch == nil || json.Unmarshal(patch.Raw, &spec) != nil || spec.CopyOf == nil {
		return ""
	}
	return spec.CopyOf.App
}

// copyFits tells whether an install's spec is a copy (only copyApp makes
// one, of the app its task is about) of the app's newest backup, as an
// older one may hold what people deleted since, whose volumes, database and
// pods the machines have room for (E-601, E-791): a copy waits for room rather than take it. A chart's
// volumes show only once it runs: a person decides.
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
	m, err := s.roomNow(ctx)
	if err != nil {
		return false, err
	}
	f := m.Judge(room.Wish{Spec: &spec})[0]
	return f.Fits == room.Yes || f.Fits == room.Unknown && f.Why == "", nil
}

// changeForAgent is v as c reads it: what goes on to a model reaches its
// provider, so a secret's value in the patch stays back (E-103).
func changeForAgent(c *Caller, v changeView) changeView {
	if c.toModel() {
		v.Patch = cell.WithholdJSON(v.Patch)
		if v.Replace != nil {
			v.Replace = cell.WithholdJSON(v.Replace)
		}
		if v.Proposed != nil {
			v.Proposed = cell.WithholdJSON(v.Proposed)
		}
	}
	return v
}

// theirTarget is the app a change in a person's conversation is for, nil
// when there is none (an install, the data a removed app left). Someone
// else's own app an agent touches only when the person asked for it by its
// name, as an idea of its own is none about other people's things.
func (s *Server) theirTarget(ctx context.Context, spec cellv1.ChangeRequestSpec, task taskRef) (*cellv1.App, error) {
	var app cellv1.App
	err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &app)
	if apierrors.IsNotFound(err) {
		if task.Kind == cellv1.TaskRound && spec.Action == "install" && copyOf(spec.Patch) == "" && !task.Asked.about(spec.App, installTitle(spec)) {
			return nil, &Error{Status: http.StatusForbidden, Code: "not-asked", Msg: "Nobody asked for this app",
				Detail: "On your round you look after what is there. A new app is an idea for your letter.",
				Next:   []Step{{Text: "Recommend it as an option with what they gain, and give a follow-up they can say, such as \"Install " + cmp.Or(installTitle(spec), spec.App) + "\"."}}}
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if o := app.Spec.Owner; o != "" && o != task.Person && app.Name != task.App && !task.Asked.about(app.Name, app.Spec.Title) {
		return nil, &Error{Status: http.StatusForbidden, Code: "not-asked", Msg: "This is someone's own app, and nobody asked for this",
			Detail: "In someone else's own app you do only what the person you work for asked for by the app's name.",
			Next:   []Step{{Text: "If they did, call it again with their sentence in askedFor. Else ask them in one short question."}}}
	}
	return &app, nil
}

// installTitle is the title of the app an install brings.
func installTitle(spec cellv1.ChangeRequestSpec) string {
	var next cellv1.AppSpec
	if spec.Patch == nil || json.Unmarshal(spec.Patch.Raw, &next) != nil {
		return ""
	}
	return next.Title
}

// changeTarget is the app an agent's change in task is for (nil for an
// install): the task's app, its copy (E-319), one an admin gave the agent
// (E-462), or in a task about the cell the company's app they asked to
// change by its name (E-690). In a person's conversation it is any app they
// reach (E-880), on a round any of the company's (E-891). Anything else is
// refused.
func (s *Server) changeTarget(ctx context.Context, spec cellv1.ChangeRequestSpec, task taskRef) (*cellv1.App, error) {
	if task.everyApp() {
		return s.theirTarget(ctx, spec, task)
	}
	refuse := errorf(http.StatusForbidden, "task %s is about %s, not %s", task.Name, cellOr(task.App), spec.App)
	// A task about the cell proposes deleting the data a removed app left
	// (E-564); it waits for an admin.
	if task.App == "" && spec.Action == "remove" && spec.DeleteData {
		err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &cellv1.App{})
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	// A task about the cell runs the declared commands of the company's
	// apps, not of a person's own (E-531), reaches their data directly
	// (E-536), and sends the calls their rules let through (E-608).
	cellWide := task.App == "" && (spec.Action == "command" || spec.Action == "direct" || spec.Action == "call") && !task.reaches(spec.App)
	given := spec.App != task.App && (task.reaches(spec.App) || cellWide)
	asked := task.App == "" && !given && task.Asked.byAdmin()
	if spec.App != task.App && spec.App != copyName(task.App) && !given && !asked {
		return nil, refuse
	}
	var app cellv1.App
	err := s.Kube.Get(ctx, client.ObjectKey{Name: spec.App}, &app)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	if asked {
		title, install := app.Spec.Title, err != nil && spec.Action == "install" && spec.Patch != nil
		if install {
			var next cellv1.AppSpec
			if json.Unmarshal(spec.Patch.Raw, &next) != nil {
				return nil, refuse
			}
			title = next.Title
		}
		if err != nil && !install || app.Spec.Owner != "" || !task.Asked.about(spec.App, title) {
			return nil, refuse
		}
		if install {
			return nil, nil
		}
		return &app, nil
	}
	if given {
		// An admin gave the agent this app (E-462).
		if err != nil || cellWide && app.Spec.Owner != "" {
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
