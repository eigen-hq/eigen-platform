package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Actions keeps the record of what people, agents and the operator do in
// the cell, in the platform database.
type Actions interface {
	StartAction(ctx context.Context, a store.Action) (int64, error)
	EndAction(ctx context.Context, id int64, at time.Time, outcome, detail string, targets []string) error
	AddTargets(ctx context.Context, id int64, targets []string) error
	RecordAction(ctx context.Context, a store.Action) (bool, error)
	Actions(ctx context.Context, f store.ActionFilter) ([]store.Action, error)
	KeepParts(ctx context.Context, id int64, run int32, parts []store.Part) error
	TakeBack(ctx context.Context, ids []int64, by int64) (bool, error)
}

// unrecorded are the calls that are not GET and leave no action record: an
// agent's bookkeeping of its task, which the task holds already, A2A calls,
// whose methods that change something record themselves, a transcription
// and a question to a model provider for its models, which change nothing,
// what an app writes to the
// context index, which no person or agent calls (E-239), and an
// assistant's registration, which no one signed in makes and which acts
// for no one until a person agrees (E-430), and the sensor's hits, whose
// alert and cut-off are on record already (E-515), and a person putting
// off what waits for them, which changes nothing but their own list (E-532),
// and a computer that joins with its person's code, whose making is on
// record, and reports (E-623), and a call of another operation, or one a
// person finishes, which that operation records itself (E-710), and what a
// person or their assistant does inside an app, as when they work on its pages
// (E-1204); an agent's call there is on record; and the identity's word that a
// sign-in ended (E-1146).
var unrecorded = map[string]bool{
	"POST /v0/tasks/{name}/claim": true, "POST /v0/tasks/{name}/finish": true, "POST /v0/tasks/{name}/items": true, "POST /v0/tasks/{name}/progress": true,
	"POST /v0/agents/{name}/a2a": true, "POST /v0/transcriptions": true, "POST /v0/apps/{name}/documents": true,
	"POST /v0/malware/check": true, "POST /v0/quarantine": true, "POST /v0/models/offered": true,
	"POST " + RegistrationPath: true, "POST /v0/sensor/hits": true, "POST /v0/inbox/snooze": true,
	"POST /v0/devices/join": true, "POST /v0/devices/report": true, "POST /v0/first-account": true, "POST /v0/invitation": true,
	"POST " + cell.SignOutsPath: true,
	"POST " + callPath:          true, "POST " + toolsPath: true, "POST " + appToolPath: true, "POST /v0/me/handoffs/{id}": true,
	"POST /v0/switchover/work": true, "POST /v0/switchover/app": true, "PUT /v0/switchover/google": true,
}

// operator is the actor of what the operator runs.
const operator = cell.OperatorAccount

type actionKey struct{}

// actionNote is what a handler adds to its call's action record.
type actionNote struct {
	id        int64
	targets   []string
	detail    string `said:"mixed"` // it comes back as store.Action.Detail
	failed    bool
	unchanged bool // the call went through but changed nothing (E-1352)
	parts     []store.Part
	run       int32 // the run of a task it is done in
}

// affects names what a call acts on beyond its path, as kind/name: the
// user a POST /v0/users creates, say. Never a secret.
func affects(ctx context.Context, targets ...string) {
	if n, ok := ctx.Value(actionKey{}).(*actionNote); ok {
		n.targets = append(n.targets, targets...)
	}
}

// affectsNow is affects for targets a later call checks: they are on
// record before the call answers, not only when its action ends.
func (s *Server) affectsNow(ctx context.Context, targets ...string) error {
	n, ok := ctx.Value(actionKey{}).(*actionNote)
	if !ok {
		return errorf(http.StatusServiceUnavailable, "no action record to name %v in", targets)
	}
	// What the call did stays recorded even if its caller left (E-184).
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.Actions.AddTargets(ctx, n.id, targets); err != nil {
		return err
	}
	n.targets = append(n.targets, targets...)
	return nil
}

// actionDetail says in a few words what a call did, for its action record.
func actionDetail(ctx context.Context, detail string) {
	if n, ok := ctx.Value(actionKey{}).(*actionNote); ok {
		n.detail = detail
	}
}

// actionFailed records a call that answered as asked as failed: a tool
// that reported an error, say.
func actionFailed(ctx context.Context) {
	if n, ok := ctx.Value(actionKey{}).(*actionNote); ok {
		n.failed = true
	}
}

// actionUnchanged records a call that went through but changed nothing: a
// reset of a second factor an account did not have, say. A step of a plan
// that marks itself so keeps nothing in the plan's parts (runOperation), so
// it warns the admins of nothing (E-1352).
func actionUnchanged(ctx context.Context) {
	if n, ok := ctx.Value(actionKey{}).(*actionNote); ok {
		n.unchanged = true
	}
}

// pathTargets are what a route's path names: /v0/apps/{name}/restart is
// app/<name>.
func pathTargets(path string, r *http.Request) []string {
	out := []string{}
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if i > 0 && strings.HasPrefix(p, "{") {
			// A name is at most 253 characters; a longer one is no object's.
			v := r.PathValue(strings.Trim(p, "{}"))
			if len(v) > 253 {
				v = strings.ToValidUTF8(v[:253], "")
			}
			out = append(out, strings.TrimSuffix(parts[i-1], "s")+"/"+v)
		}
	}
	return out
}

// statusWriter keeps the status of the answer and, for a step, the start
// and the end of its body (E-245).
type statusWriter struct {
	http.ResponseWriter
	status     int
	step       bool
	head, tail []byte
	size       int
}

// The parts of a step's body it keeps: what the agent hands the model
// (maxResult in internal/agent) holds no more of the start or the end.
const (
	excerptHead = 10000
	excerptTail = 20000
)

// excerpt is the step's body as the model saw it: all of it, or its start
// and its end with a line between that says how many bytes it left out.
func (w *statusWriter) excerpt() string {
	tail := w.tail[max(len(w.tail)-excerptTail, 0):]
	s := string(w.head)
	if left := w.size - len(w.head) - len(tail); left > 0 {
		s += fmt.Sprintf("\n[%d bytes left out]\n", left)
	}
	s += string(tail)
	// Postgres text takes neither NUL nor broken UTF-8.
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", "\uFFFD"), "\uFFFD")
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.step {
		w.size += len(b)
		rest := b
		if n := min(excerptHead-len(w.head), len(rest)); n > 0 {
			w.head, rest = append(w.head, rest[:n]...), rest[n:]
		}
		w.tail = append(w.tail, rest...)
		// Copied down only now and then: a long stream stays linear.
		if len(w.tail) > 2*excerptTail {
			w.tail = append(w.tail[:0:0], w.tail[len(w.tail)-excerptTail:]...)
		}
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush passes on, so a stream a recorded call answers (events, a task's
// stream for a support account) still streams.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// act runs a changing call between the start and the end of its action
// record. A call whose record cannot start does not run: nothing changes
// in the cell without a record.
func (s *Server) act(rt route, w http.ResponseWriter, r *http.Request, c *Caller) {
	a := s.actionOf(rt, r, c)
	id, err := s.Actions.StartAction(r.Context(), a)
	if err != nil {
		s.fail(w, r, upstream(http.StatusServiceUnavailable, err, "Nothing changed: the record of what happens cannot be written right now"))
		return
	}
	note := &actionNote{id: id, run: taskOf(r.Context()).Run}
	r = r.WithContext(context.WithValue(r.Context(), actionKey{}, note))
	// end closes the record. The call is over even if its caller left:
	// close it anyway.
	end := func(outcome, detail string) {
		if len(a.Targets) == 0 && len(note.targets) == 0 {
			note.targets = []string{"cell"}
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		if _, ok := withParts[a.Action]; ok && len(note.parts) > 0 {
			if err := s.Actions.KeepParts(ctx, id, note.run, note.parts); err != nil {
				s.log().Error("an action keeps no way back", "id", id, "action", a.Action, "error", err)
			}
		}
		if err := s.Actions.EndAction(ctx, id, s.now(), outcome, via(c, detail), note.targets); err != nil {
			s.log().Error("action record not ended", "id", id, "action", a.Action, "actor", c.Username, "outcome", outcome, "error", err)
		}
	}
	// A handler that aborts, such as a followed log that broke, leaves no
	// record open.
	defer func() {
		if p := recover(); p != nil {
			end(store.Failed, "the call broke off")
			panic(p)
		}
	}()
	sw := &statusWriter{ResponseWriter: w}
	err = rt.handle(sw, r, c)
	if err != nil {
		s.fail(sw, r, err)
	}
	outcome, detail := outcomeOf(err, sw.status, note.detail)
	if note.failed && outcome == store.Succeeded {
		outcome = store.Failed
	}
	end(outcome, detail)
}

// actionOf is the record of a call c makes, before it runs.
func (s *Server) actionOf(rt route, r *http.Request, c *Caller) store.Action {
	op := rt.method + " " + rt.path
	if ops, err := operations(); err == nil && ops[op].ID != "" {
		op = ops[op].ID
	}
	a := store.Action{ActorKind: store.ByPerson, Actor: c.Username, Action: op, Targets: pathTargets(rt.path, r),
		Task: taskOf(r.Context()).Name, StartedAt: s.now()}
	if c.Role == RoleAgent {
		a.ActorKind = store.ByAgent
	}
	// What a person does to a task, such as a yes to its proposal, is part of it.
	if a.Task == "" && len(a.Targets) > 0 {
		a.Task, _ = strings.CutPrefix(a.Targets[0], "task/")
		if a.Task == a.Targets[0] {
			a.Task = ""
		}
	}
	return a
}

// viaAssistant starts the detail of what a person's assistant did. The console
// looks for it (spoken.ts).
const viaAssistant = "via assistant"

// via adds to a call's detail that the person's assistant made it.
func via(c *Caller, detail string) string {
	tag := c.Support
	switch c.Via {
	case "":
	case ViaAssistant:
		tag = viaAssistant
	default:
		tag = "via " + c.Via
	}
	if c.Desk != "" {
		tag = "by the assistant of " + c.Desk
	}
	switch {
	case tag == "":
		return detail
	case detail == "":
		return tag
	}
	return tag + ": " + detail
}

// outcomeOf is how a call that ended with err and status is recorded, with
// note as the detail of a call that ran. Auditors read the record: a refusal
// keeps the API's words, an internal error only its status, since its text
// may name anything inside.
func outcomeOf(err error, status int, note string) (outcome, detail string) {
	outcome, detail = store.Succeeded, note
	var refused *Error
	switch {
	case errors.As(err, &refused) && refused.Status < 500:
		outcome, detail = store.Failed, refused.Error()
	case err != nil || status >= 400:
		outcome, detail = store.Failed, "the platform could not do it (error "+strconv.Itoa(status)+")"
	case status == http.StatusAccepted:
		outcome = store.Accepted
	}
	if len(detail) > 1000 {
		detail = strings.ToValidUTF8(detail[:1000], "")
	}
	return outcome, detail
}

// refuse answers a call the API refuses a known caller before it runs, and
// records it as failed if it would have been recorded had it run. It is
// best effort: the call changed nothing, so a record that cannot be written
// is only logged. Calls without a valid token are not recorded: nobody
// known made them, and anyone could fill the record with them.
func (s *Server) refuse(rt route, w http.ResponseWriter, r *http.Request, c *Caller, err error) {
	sw := &statusWriter{ResponseWriter: w}
	s.fail(sw, r, err)
	if rt.method == http.MethodGet && c.Support == "" || s.Actions == nil || unrecorded[rt.method+" "+rt.path] {
		return
	}
	a := s.actionOf(rt, r, c)
	a.Outcome, a.Detail = outcomeOf(err, sw.status, "")
	a.Detail = via(c, a.Detail)
	a.EndedAt = &a.StartedAt
	// One row per caller and operation a minute: a caller who repeats a
	// refused call cannot flood the record.
	a.Key = fmt.Sprintf("refused/%s/%s/%s/%d", a.ActorKind, a.Actor, a.Action, a.StartedAt.Unix()/60)
	if len(a.Targets) == 0 {
		a.Targets = []string{"cell"}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if _, err := s.Actions.RecordAction(ctx, a); err != nil {
		s.log().Error("refused call not recorded", "action", a.Action, "actor", c.Username, "error", err)
	}
}

type actionPage struct {
	Actions []store.Action `json:"actions"`
	// Next is the before of the next page; none on the last.
	Next string `json:"next,omitempty"`
}

func (s *Server) listActions(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if s.Actions == nil {
		return errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	q := r.URL.Query()
	f := store.ActionFilter{Limit: 200, Task: q.Get("task")}
	for k, t := range map[string]*time.Time{"since": &f.Since, "until": &f.Until} {
		if v := q.Get(k); v != "" {
			at, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return errorf(http.StatusBadRequest, "%s: %v", k, err)
			}
			*t = at
		}
	}
	if v := q.Get("broke"); v != "" {
		only, err := strconv.ParseBool(v)
		if err != nil {
			return errorf(http.StatusBadRequest, "I cannot tell which entries you want | What broke is either asked for or not. | Ask again with true or false. | raw: broke: true or false")
		}
		if only {
			// What was wrong in that time counts, also where it began before.
			f.KeyPrefix, f.EndedAfter, f.Since = incidentKey, f.Since, time.Time{}
		}
	}
	if v := q.Get("before"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id < 1 {
			return errorf(http.StatusBadRequest, "before: %q is no action id", v)
		}
		f.Before = id
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			return errorf(http.StatusBadRequest, "limit: 1 to 1000")
		}
		f.Limit = n
	}
	f.Limit++ // one more says whether there is a next page
	list, err := s.Actions.Actions(r.Context(), f)
	if err != nil {
		return upstream(http.StatusServiceUnavailable, err, "The record of what happened cannot be read right now")
	}
	if f.KeyPrefix == incidentKey {
		if err := s.runAgain(r.Context(), list); err != nil {
			return upstream(http.StatusServiceUnavailable, err, "I cannot tell right now which apps run again")
		}
	}
	called := sync.OnceValue(func() team { return s.team(r.Context()) })
	forReaders(list, func(u string) string { return called().called(u) })
	if err := s.became(r.Context(), list); err != nil {
		return upstream(http.StatusServiceUnavailable, err, "I cannot tell right now what became of what was asked for")
	}
	page := actionPage{Actions: list}
	if len(list) == f.Limit {
		page.Actions = list[:len(list)-1]
		page.Next = strconv.FormatInt(page.Actions[len(page.Actions)-1].ID, 10)
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// became says of the actions the API took on what became of them. The record
// was closed when the call answered, so it knows only that there was no end
// yet: accepted stays for what still waits for a person's yes, and everything
// else ends as its change did, or runs (E-1361).
func (s *Server) became(ctx context.Context, list []store.Action) error {
	if !slices.ContainsFunc(list, func(a store.Action) bool { return a.Outcome == store.Accepted }) {
		return nil
	}
	var changes cellv1.ChangeRequestList
	var tasks cellv1.TaskList
	if err := errors.Join(s.Kube.List(ctx, &changes, client.UnsafeDisableDeepCopy), s.Kube.List(ctx, &tasks, client.UnsafeDisableDeepCopy)); err != nil {
		return err
	}
	change, task := map[string]*cellv1.ChangeRequest{}, map[string]*cellv1.Task{}
	for i := range changes.Items {
		change[changes.Items[i].Name] = &changes.Items[i]
	}
	for i := range tasks.Items {
		task[tasks.Items[i].Name] = &tasks.Items[i]
	}
	for i := range list {
		a := &list[i]
		if a.Outcome != store.Accepted {
			continue
		}
		// What left the cluster since, or runs without a change, was taken on.
		a.Outcome = store.Succeeded
		if strings.Contains(a.Detail, proposedDetail) {
			if t := task[a.Task]; t != nil && t.Status.Proposed() != nil && t.Status.Proposed().Operation == a.Action && !t.Status.Proposed().At.Time.Before(a.StartedAt.Truncate(time.Second)) {
				a.Outcome = store.Accepted
			} else if yes, err := s.saidYes(ctx, a); err != nil {
				return err
			} else if !yes {
				a.Outcome, a.Detail = store.Failed, noYes
			}
			continue
		}
		// A change that sets older ones aside names them after itself.
		at := slices.IndexFunc(a.Targets, func(t string) bool {
			return change[strings.TrimPrefix(t, "change/")] != nil && strings.HasPrefix(t, "change/")
		})
		if at < 0 {
			continue
		}
		cr := change[strings.TrimPrefix(a.Targets[at], "change/")]
		switch p := cr.Status.Phase; {
		case p == cellv1.RunRejected:
			a.Outcome, a.Detail = store.Failed, noYes
		case p.Ended():
			a.Outcome = runOutcome[p]
		case cr.Spec.Approval.Decision == "" && p != cellv1.RunRunning:
			a.Outcome = store.Accepted
		default:
			a.Outcome, a.EndedAt = "", nil
		}
	}
	return nil
}

// noYes is why something asked for never happened.
const noYes = "nobody approved it"

// saidYes tells whether a person approved what a proposed.
func (s *Server) saidYes(ctx context.Context, a *store.Action) (bool, error) {
	later, err := s.Actions.Actions(ctx, store.ActionFilter{Task: a.Task, Since: a.StartedAt, Limit: 1000})
	for _, x := range slices.Backward(later) {
		switch {
		case x.ID <= a.ID:
		case x.Action == a.Action && x.Outcome == store.Accepted:
			return false, nil // it proposed anew, and this one was over
		case x.Action == "approveProposal" && x.Outcome != store.Failed:
			return true, nil
		}
	}
	return false, err
}

var runOutcome = map[cellv1.RunPhase]string{
	cellv1.RunSucceeded: store.Succeeded, cellv1.RunCompleted: store.Succeeded,
	cellv1.RunFailed: store.Failed, cellv1.RunRolledBack: store.RolledBack,
}

func runTimes(created metav1.Time, started, ended *metav1.Time) (time.Time, *time.Time) {
	start := created.Time
	if started != nil {
		start = started.Time
	}
	end := start
	if ended != nil {
		end = ended.Time
	}
	return start.UTC(), new(end.UTC())
}

// recordRuns records what the operator ran (approved changes, their
// rollbacks, scheduled and manual backups, restore tests) once each has ended, and the
// machines that joined or left the cell. A run is recorded by its key, so a
// restart of the API records nothing twice; seen are the keys of this start.
// ponytail: lists every change and backup each round; a watch when there
// are thousands.
func (s *Server) recordRuns(ctx context.Context, seen map[string]bool) error {
	var changes cellv1.ChangeRequestList
	var backups cellv1.BackupList
	var nodes corev1.NodeList
	var apps cellv1.AppList
	if err := errors.Join(s.Kube.List(ctx, &changes, client.UnsafeDisableDeepCopy), s.Kube.List(ctx, &backups, client.UnsafeDisableDeepCopy), s.Kube.List(ctx, &nodes), s.Kube.List(ctx, &apps)); err != nil {
		return err
	}
	runs := []store.Action{}
	here := map[string]bool{}
	for _, n := range nodes.Items {
		here[string(n.UID)] = true
		at := n.CreationTimestamp.UTC()
		runs = append(runs, store.Action{Key: "join/" + string(n.UID), ActorKind: store.ByMachine, Actor: n.Name,
			Action: "join", Targets: []string{"node/" + n.Name}, Outcome: store.Succeeded, StartedAt: at, EndedAt: &at})
	}
	for _, c := range changes.Items {
		if outcome := runOutcome[c.Status.Phase]; outcome != "" && c.Status.Phase != cellv1.RunCompleted {
			start, end := runTimes(c.CreationTimestamp, c.Status.StartedAt, c.Status.FinishedAt)
			runs = append(runs, store.Action{Key: "change/" + string(c.UID), ActorKind: store.ByOperator, Actor: operator,
				Action: c.Spec.Action, Targets: []string{"app/" + c.Spec.App, "change/" + c.Name}, Task: c.Spec.Task,
				Outcome: outcome, StartedAt: start, EndedAt: end})
		}
	}
	for _, b := range backups.Items {
		// A change's own backup is part of the change's record.
		if outcome := runOutcome[b.Status.Phase]; outcome != "" && b.Spec.Reason != "pre-change" {
			start, end := runTimes(b.CreationTimestamp, b.Status.StartedAt, b.Status.CompletedAt)
			runs = append(runs, store.Action{Key: "backup/" + string(b.UID), ActorKind: store.ByOperator, Actor: operator,
				Action: "backup", Targets: []string{"app/" + b.Spec.App, "backup/" + b.Name},
				Detail: b.Spec.Reason, Outcome: outcome, StartedAt: start, EndedAt: end})
		}
	}
	// An app keeps only its last restore test; the record keeps each one
	// (E-607), its status message out like a change's.
	for _, app := range apps.Items {
		if t := app.Status.RestoreTest; t != nil {
			at, outcome := t.At.UTC(), store.Succeeded
			if !t.Passed {
				outcome = store.Failed
			}
			runs = append(runs, store.Action{Key: fmt.Sprintf("rtest/%s/%d", app.UID, at.Unix()), ActorKind: store.ByOperator, Actor: operator,
				Action: "restoreTest", Targets: []string{"app/" + app.Name, "backup/" + t.Backup}, Outcome: outcome, StartedAt: at, EndedAt: &at})
		}
	}
	from := store.RecordFrom(s.now())
	for _, a := range runs {
		// What the record no longer reaches back to is not written anew: an
		// app's install stays in the cluster as long as the app does.
		if seen[a.Key] || a.StartedAt.Before(from) && !strings.HasPrefix(a.Key, "join/") {
			continue
		}
		if _, err := s.Actions.RecordAction(ctx, a); err != nil {
			return err
		}
		seen[a.Key] = true
	}
	// A machine whose join is recorded and that is gone has left, when it
	// is first seen gone; a leave recorded before stays as it is.
	// ponytail: reads every join each pass; a query for joins without a
	// leave when a cell has churned through thousands of machines.
	f := store.ActionFilter{KeyPrefix: "join/", Limit: 1000}
	for {
		joins, err := s.Actions.Actions(ctx, f)
		if err != nil {
			return err
		}
		for _, j := range joins {
			uid := strings.TrimPrefix(j.Key, "join/")
			key := "leave/" + uid
			if here[uid] || seen[key] {
				continue
			}
			now := s.now().UTC()
			if _, err := s.Actions.RecordAction(ctx, store.Action{Key: key, ActorKind: store.ByMachine, Actor: j.Actor,
				Action: "leave", Targets: j.Targets, Outcome: store.Succeeded, StartedAt: now, EndedAt: &now}); err != nil {
				return err
			}
			seen[key] = true
		}
		if len(joins) < f.Limit {
			return nil
		}
		f.Before = joins[len(joins)-1].ID
	}
}
