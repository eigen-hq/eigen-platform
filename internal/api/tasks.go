package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// TaskHeader names the task an agent's call belongs to. Agents work only
// in tasks: the API records each of their calls as a step of the task
// before it serves the call, so every agent step is in the change log.
const TaskHeader = "X-Cell-Task"

// StepHeader answers an agent's call with the number of the step the API
// recorded it as (from 1), also when it refuses the call: the agent's
// answer names the steps that show what it found (E-100).
const StepHeader = "X-Cell-Step"

// ZoneHeader is the company's time zone with each answer to an agent, whose
// model reads times by that clock (E-1285).
const ZoneHeader = "X-Cell-Zone"

// CallHeader names an agent's change call by its place in the task's
// transcript (E-184): the API records it with the step and refuses the
// same name again, so an agent that restarts does not change twice.
const CallHeader = "X-Cell-Call"

// AttemptHeader carries the claim an agent process runs a task under
// (E-184): once a restarted process takes the run up again, the calls of
// the one before are refused.
const AttemptHeader = "X-Cell-Attempt"

// superseded refuses a call of an agent process whose run its restarted
// successor took up again (E-184).
func superseded(r *http.Request, t *cellv1.Task) error {
	if t.Status.From != nil && r.Header.Get(AttemptHeader) != strconv.Itoa(int(t.Status.Attempts)) {
		return errorf(http.StatusConflict, "task %s was taken up again by a newer run of its agent", t.Name)
	}
	return nil
}

// maxResumes is how often in a row an agent takes a run up again without
// getting any further, before the run fails (E-184, E-890).
const maxResumes = 3

const maxSteps = cellv1.MaxSteps

// taskFree are the calls an agent makes outside a task: finding, claiming
// and finishing tasks, hearing of new ones, recording their transcripts
// and what the model says as it comes, and whether there is a model to
// work with.
var taskFree = map[string]bool{
	"GET /v0/whoami": true, "GET /v0/tasks": true, "GET /v0/tasks/{name}": true, "GET /v0/events": true,
	"POST /v0/tasks/{name}/claim": true, "POST /v0/tasks/{name}/finish": true,
	"GET /v0/tasks/{name}/items": true, "POST /v0/tasks/{name}/items": true, "GET /v0/tasks/{name}/attachments/{id}": true,
	"GET /v0/tasks/{name}/stream": true, "POST /v0/tasks/{name}/progress": true,
}

// freeOfTask tells whether an agent's call is outside a task. Its runtime
// reads the model provider without one; as a tool in a task, getModels is
// a step like any other (E-202).
func freeOfTask(r *http.Request, call string) bool {
	return taskFree[call] || call == "GET /v0/models" && r.Header.Get(TaskHeader) == ""
}

type taskKey struct{}

// taskRef is the task an agent's request works in, and the request's step.
type taskRef struct {
	Name, Kind, App string
	Step            int
	Run             int32
	Requester       cellv1.Requester
	// Parent and Ancestors are the task that asked for this one and the
	// agents above it (E-165).
	Parent    string
	Ancestors []string
	Effort    string
	// For is the role the task ran under (E-234); Private says it read
	// what only its requester reads (E-236).
	For     string
	Private bool
	// At is when the step was recorded, to the second as it is stored.
	At time.Time
	// Key names the step's call in the run (E-184); Ran says how the call
	// of that key already ran, for an app tool that may only read.
	Key, Ran string
	// UID keys the task's steps and transcript.
	UID string
	// Rights are what the agent was given past its spec (E-462); Op is the
	// operation of this call, and Reads says that it only reads.
	Rights []cellv1.Right
	Op     string
	Reads  bool
	// Asked is what the task's person asked for in this call's words
	// (E-690).
	Asked request
	// Out says that these words ask for the very way out of the
	// conversation this call takes (E-880, E-950).
	Out bool
	// ByApp says that an app opened or answered the task for the person;
	// Person is the user name of the person the task works for, today.
	ByApp  bool
	Person string
}

// theirHands tells whether the task is a person's conversation with an
// agent, which then works with their hands (E-880): it reaches whatever they
// reach, and the app the task is about says where they stood when they
// asked, not where it ends. A request's and an alert's task have a list of
// their own, a packer's task stays with its app, and what an app started
// for someone is no conversation with them.
func (t taskRef) theirHands() bool {
	return t.Requester.Kind == "Human" && !t.ByApp && (t.Kind == "ask" || t.Kind == "diagnose" || t.Kind == cellv1.TaskRound)
}

// everyApp tells whether the task's agent reads and changes each of the
// company's apps: in a person's conversation, and on a round, which looks
// after all of them (E-891). A round is the platform's own, also one a
// person asked for (E-943); only once somebody answers its letter does it go
// on with their hands.
func (t taskRef) everyApp() bool {
	return t.theirHands() || t.Kind == cellv1.TaskRound
}

// inTheirHands is theirHands for a task as it is stored.
func inTheirHands(t *cellv1.Task) bool {
	return taskRef{Kind: t.Spec.Kind, Requester: t.Person(), ByApp: openedByApp(t)}.theirHands()
}

// only is the one app the task's agent reads and changes, "" for every app
// the person or the cell's task reaches.
func (t taskRef) only() string {
	if t.theirHands() {
		return ""
	}
	return t.App
}

// callAnnotation names, on a child task, the key of the call that asked for
// it, so that call, run again after a restart, finds it (E-184).
var callAnnotation = cellv1.GroupVersion.Group + "/call"

// assistantAnnotation tells whether an app acting for a person opened or
// answered a task, or it starts with what staff asked for (E-496): neither
// may approve, so its agent's changes wait for a person (E-205). A person's
// assistant and an outside agent they signed in speak for them (E-710).
var assistantAnnotation = cellv1.AnnotationAssistant

// viaApp tells whether an app opened or answered task name or a task above
// it. A task above that is gone counts as one.
func (s *Server) viaApp(ctx context.Context, name string) (bool, error) {
	for name != "" {
		var t cellv1.Task
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return false, err
		}
		if openedByApp(&t) {
			return true, nil
		}
		name = t.Spec.Parent
	}
	return false, nil
}

// openedByApp tells whether an app opened or answered t itself.
func openedByApp(t *cellv1.Task) bool { return t.Annotations[assistantAnnotation] != "false" }

// taskOf is the task the request's agent works in (zero for people).
func taskOf(ctx context.Context) taskRef {
	ref, _ := ctx.Value(taskKey{}).(taskRef)
	return ref
}

// inTask records an agent's call as a step of the task it names and
// returns the request's context with the task. A call that cannot be
// recorded is refused.
func (s *Server) inTask(r *http.Request, c *Caller) (context.Context, error) {
	name := r.Header.Get(TaskHeader)
	if name == "" {
		return nil, errorf(http.StatusBadRequest, "an agent works in a task: name it in header %s", TaskHeader)
	}
	call := r.Method + " " + r.URL.RequestURI()
	if len(call) > 1024 {
		call = call[:1024]
	}
	// A read repeats freely; an agent calls only read-only tools of an
	// outside MCP server.
	key := r.Header.Get(CallHeader)
	if r.Method == http.MethodGet || r.Pattern == "POST /v0/mcp-servers/{name}/tools/{tool}" {
		key = ""
	}
	if len(key) > 64 {
		return nil, errorf(http.StatusBadRequest, "header %s has at most 64 characters", CallHeader)
	}
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	// A claim that takes the run up again holds the same lock: a call of
	// the run's older process is recorded before that claim or refused
	// after it (E-184).
	unlock, err := s.lockTask(r.Context(), name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	t, err := s.task(r.Context(), name)
	if err != nil {
		return nil, err
	}
	ref := taskRef{Name: t.Name, Kind: t.Spec.Kind, App: t.Spec.App, Requester: t.Person(), Parent: t.Spec.Parent, Ancestors: t.Spec.Ancestors, Effort: t.Spec.Effort, For: ranUnder(t), Private: t.IsPrivate(), Rights: callRights(agentOf(r.Context()), t), Run: t.Status.Run()}
	if ref.ByApp = openedByApp(t); !ref.ByApp {
		if ref.ByApp, err = s.viaApp(r.Context(), t.Spec.Parent); err != nil {
			return nil, err
		}
	}
	if t.Status.Phase != cellv1.RunRunning || t.Status.Assignee != c.Username {
		return nil, errorf(http.StatusConflict, "task %s is not running for you (phase %s, assignee %q)", name, t.Status.Phase, t.Status.Assignee)
	}
	if err := superseded(r, t); err != nil {
		return nil, err
	}
	if ref.UID, err = transcriptOf(t); err != nil {
		return nil, err
	}
	ref.At = s.now().Truncate(time.Second)
	// Only the app knows whether its tool reads: callAppTool decides.
	appTool := r.Pattern == "POST /v0/apps/{name}/tools/{tool}"
	n, prior, err := ts.AddStep(r.Context(), ref.UID, store.Step{Run: ref.Run, At: ref.At, Call: call, Key: key}, maxSteps, appTool)
	if errors.Is(err, store.ErrRunFull) {
		return nil, errorf(http.StatusConflict, "task %s has %d steps in this run, the most a run can have: finish it", name, maxSteps)
	}
	if err != nil && !errors.Is(err, store.ErrStepRan) {
		return nil, err
	}
	if prior != nil {
		ran := fmt.Sprintf("HTTP %d", prior.Code)
		if c := prior.Code; c == 0 || c >= 500 {
			ran = "its answer is unknown: it may or may not have run"
		}
		var all cellv1.TaskList
		if err := s.Kube.List(r.Context(), &all); err != nil {
			return nil, err
		}
		for _, x := range all.Items {
			if x.Spec.Parent == t.Name && x.Annotations[callAnnotation] == key {
				ran += fmt.Sprintf("; it asked agent %s for task %s: read it with getAgentTask", x.Spec.Agent, x.Name)
			}
		}
		if s.Actions != nil {
			found, err := s.Actions.Actions(r.Context(), store.ActionFilter{Task: t.Name, Target: "call/" + key, Limit: 1})
			if err != nil {
				return nil, err
			}
			for _, a := range found {
				for _, tg := range a.Targets {
					if ra, id, ok := fromTarget("remote-task", tg); ok {
						ran += fmt.Sprintf("; it started remote task %s of agent %s: read it with getRemoteTask", id, ra)
					}
				}
			}
		}
		ran = fmt.Sprintf("this call already ran as step %d (%s) before the agent restarted: check what it did before you call it again", prior.N, ran)
		if !appTool {
			return nil, errorf(http.StatusConflict, "%s", ran)
		}
		ref.Ran = ran
	}
	ref.Step, ref.Key = n, key
	s.stepped(r.Context(), t.Name, ref.UID, n, call)
	return context.WithValue(r.Context(), taskKey{}, ref), nil
}

// headTask says with an answer to an agent which step it was, and by which clock
// its people live.
func (s *Server) headTask(ctx context.Context, w http.ResponseWriter) {
	w.Header().Set(StepHeader, strconv.Itoa(taskOf(ctx).Step))
	if loc, err := cell.Zone(ctx, s.Kube); err == nil {
		w.Header().Set(ZoneHeader, loc.String())
	}
}

// answered records the status the API answered a step with, so an answer
// shows only readings that succeeded (E-126).
func (s *Server) answered(ctx context.Context, sw *statusWriter) {
	ref := taskOf(ctx)
	// A handler that writes nothing, such as a read of an empty log,
	// answers 200 (net/http).
	code := sw.status
	if code == 0 {
		code = http.StatusOK
	}
	err := s.answerStep(ctx, ref, code, sw.excerpt())
	if err != nil {
		s.log().Error("recording a step's answer failed", "task", ref.Name, "step", ref.Step, "error", err)
	}
}

func (s *Server) answerStep(ctx context.Context, ref taskRef, code int, excerpt string) error {
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	if err := ts.AnswerStep(ctx, ref.UID, ref.Step, code, excerpt); err != nil {
		return err
	}
	s.stepped(ctx, ref.Name, ref.UID, ref.Step, "")
	return nil
}

// steps are task's steps in the platform database (E-245), with their
// excerpts if asked.
func (s *Server) steps(ctx context.Context, t *cellv1.Task, excerpts bool) ([]store.Step, error) {
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	uid, err := transcriptOf(t)
	if err != nil {
		return nil, err
	}
	return ts.Steps(ctx, uid, excerpts)
}

func (s *Server) task(ctx context.Context, name string) (*cellv1.Task, error) {
	var t cellv1.Task
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		if apierrors.IsNotFound(err) {
			if old, why, err := s.closedTask(ctx, name); err != nil {
				return nil, err
			} else if old != nil {
				return nil, errReadOnly(why)
			}
			return nil, errorf(http.StatusNotFound, "This conversation is not there any more | Somebody deleted it, or its time was over: one goes a year after its last word. | Ask again in a new one. | raw: %q", name)
		}
		return nil, err
	}
	return &t, nil
}

// taskToRead is task name, or one that is only there to read, with why.
func (s *Server) taskToRead(ctx context.Context, name string) (t *cellv1.Task, readOnly string, err error) {
	t, err = s.task(ctx, name)
	var e *Error
	if errors.As(err, &e) && e.Code == "task-read-only" {
		return s.closedTask(ctx, name)
	}
	return t, "", err
}

type stepView struct {
	At   time.Time `json:"at"`
	Call string    `json:"call"`
}

type taskView struct {
	Name      string        `json:"name"`
	Kind      string        `json:"kind"`
	App       string        `json:"app"`
	Input     string        `json:"input"`
	Requester requesterView `json:"requester"`
	// About is the one item of the cell the ask is about (E-628).
	About *cellv1.TaskAbout `json:"about,omitempty"`
	// Agent is the agent a caller addressed over A2A (E-145).
	Agent string `json:"agent,omitempty"`
	// Parent is the task whose agent asked for this one (E-165).
	Parent     string     `json:"parent,omitempty"`
	Effort     string     `json:"effort,omitempty"`
	Model      string     `json:"model,omitempty"`
	Phase      string     `json:"phase"`
	Assignee   string     `json:"assignee"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Result     string     `json:"result" said:"mixed"`
	// Answer is the answer in parts, when the agent gave one (E-100).
	Answer *answerView `json:"answer"`
	// Letter is what a round had to say, once its conversation went on after
	// it (E-1039): Answer is then the one to what somebody wrote back.
	Letter *taskLetterView `json:"letter,omitempty"`
	Reply  *replyView      `json:"reply"`
	// Queued are people's messages the agent reads before its next model
	// call (E-218), oldest first.
	Queued []replyView `json:"queued"`
	// Proposal is a setting the agent proposed, for a person to approve
	// (E-202).
	Proposal *proposalView `json:"proposal"`
	// Todos are what only a person can do for the task (E-461).
	Todos []todoView `json:"todos"`
	// Rights are what the agent asked an admin for in the task (E-462).
	Rights []rightView `json:"rights"`
	// Stopped: who stopped the task, while it stays stopped (E-101).
	Stopped *stopView `json:"stopped"`
	// Waits: what a pending task waits for, and when it goes on (E-1055).
	Waits *waitsView `json:"waits,omitempty"`
	// StepCount is how many API calls the agent made in the task, over all
	// its runs; LastStep is the last. Steps lists them all, on a single
	// task (E-245).
	StepCount int        `json:"stepCount"`
	LastStep  *stepView  `json:"lastStep"`
	Steps     []stepView `json:"steps,omitempty"`
	// Attempt is how often the run was taken up again; its agent sends it
	// back in AttemptHeader (E-184).
	Attempt int32 `json:"attempt"`
	// Finding is the warning that opened the task (E-460).
	Finding string `json:"finding,omitempty"`
	// ReportedBy is who told an agent of the problem (E-892).
	ReportedBy string `json:"reportedBy,omitempty"`
	// AskedBy is who asked for this round now (E-943).
	AskedBy string `json:"askedBy,omitempty"`
	// Private: the task read what only its requester reads (E-236).
	Private bool `json:"private,omitempty"`
	// Withheld: what it says stays between its person and the agent (E-892).
	Withheld bool `json:"withheld,omitempty"`
	// Desk is whose assistant works on it, or did last (E-893).
	Desk *deskView `json:"desk,omitempty"`
	// ReplyClosed tells the caller they may not reply to it or decide its
	// proposal (E-236).
	ReplyClosed bool `json:"replyClosed,omitempty"`
	// Changes the agent proposed in the task (only for a single task).
	Changes []string `json:"changes,omitempty"`
	// Ratings are what the caller thinks of its answers (E-771), only on a
	// single task.
	Ratings []ratingView `json:"ratings,omitempty"`
	// Attachments are the files the person sent with the task (E-209).
	Attachments []cellv1.TaskAttachment `json:"attachments,omitempty"`
	// ReadOnly: the task came back from a lost cell's backup (E-537) or
	// ended long ago (E-1057) and no longer runs; ReadOnlyWhy says which.
	ReadOnly    bool   `json:"readOnly,omitempty"`
	ReadOnlyWhy string `json:"readOnlyWhy,omitempty" said:"platform"`
	// GoesOnUntil is until when its agent works on in apps for the person who
	// reads it, also when they sign out (E-1211), on a single running task.
	GoesOnUntil *time.Time `json:"goesOnUntil,omitempty"`
	// Reaches are the agent's tools that reach something in a conversation
	// with someone who is no admin (E-892), only for its agent on a single
	// task.
	Reaches []string `json:"reaches,omitempty"`
	// LookedBy is who else looked at this conversation, newest first, for its
	// person and for admins (E-1080): a person sees who read what they wrote.
	LookedBy []lookView `json:"lookedBy,omitempty"`
}

// lookView is one person who looked at a conversation that is not their own.
type lookView struct {
	Who string    `json:"who"`
	At  time.Time `json:"at"`
}

// waitsView is what a task waits for: For says it in words, Until when it is
// tried again.
type waitsView struct {
	For    string    `json:"for"`
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
	Until  time.Time `json:"until"`
}

// takenWithin is how soon after its time an agent takes up a task that waits.
// One it leaves then, at its budget or paused, waits for an agent like any
// other.
const takenWithin = 2 * time.Minute

type stopView struct {
	By   string    `json:"by" said:"platform,Ours"`
	Ours bool      `json:"-"` // the platform itself, no account
	At   time.Time `json:"at"`
	Why  string    `json:"why,omitempty" said:"mixed"`
}

type replyView struct {
	By string    `json:"by"`
	At time.Time `json:"at"`
	// Text is what the agent reads, also of a person's tap: clients tell
	// what the tap said by its words, so they stay as they are.
	Text string `json:"text"`
	// Change: the reply is the platform's news of this change (E-109).
	Change string `json:"change,omitempty"`
	// Attachments are the files the person sent with the reply (E-209).
	Attachments []cellv1.TaskAttachment `json:"attachments,omitempty"`
	// Platform: the platform wrote it for the person, such as after they
	// pressed a button; they are no words of theirs (E-1217).
	Platform bool `json:"platform,omitempty"`
}

func viewTask(t *cellv1.Task) taskView {
	v := taskView{Name: t.Name, Kind: t.Spec.Kind, App: t.Spec.App, Input: t.Spec.Input,
		Requester: requesterView{Kind: t.Spec.Requester.Kind, Name: t.Spec.Requester.Name}, Agent: t.Spec.Agent, Parent: t.Spec.Parent, Effort: t.Spec.Effort, Model: t.Spec.Model,
		Phase: string(t.Status.Phase), Assignee: t.Status.Assignee, CreatedAt: t.CreationTimestamp.Time,
		StartedAt: timePtr(t.Status.StartedAt), FinishedAt: timePtr(t.Status.FinishedAt), Result: t.Status.Result,
		Answer: viewAnswer(t.Status.Answer), Letter: viewLetter(t), Proposal: viewProposal(t.Status.Proposal), Attempt: t.Status.Attempts, Attachments: t.Spec.Attachments, About: t.Spec.About, Private: t.IsPrivate(), Finding: t.Annotations[cellv1.AnnotationFinding], ReportedBy: t.Annotations[cellv1.AnnotationReported], AskedBy: t.Annotations[cellv1.AnnotationAskedBy], Desk: viewDesk(t), Todos: viewTodos(t), Rights: viewRights(t)}
	if v.Phase == "" {
		v.Phase = string(cellv1.RunPending)
	}
	if r := t.Status.Reply; r != nil {
		v.Reply = &replyView{By: r.By, At: r.At.Time, Text: r.Text, Change: r.Change, Attachments: r.Attachments, Platform: r.Via == ViaPlatform}
	}
	v.Queued = []replyView{}
	for _, r := range t.Status.Queued {
		v.Queued = append(v.Queued, replyView{By: r.By, At: r.At.Time, Text: r.Text, Attachments: r.Attachments, Platform: r.Via == ViaPlatform})
	}
	if st := t.Status.Stopped; st != nil {
		v.Stopped = &stopView{By: st.By, Ours: st.By == "the platform", At: st.At.Time, Why: st.Why}
	}
	if w := t.Status.Waits; w != nil && t.Status.Phase == cellv1.RunPending {
		v.Waits = &waitsView{For: cell.WaitsFor[w.Reason], Reason: w.Reason, Since: w.Since.Time, Until: w.Until.Time}
	}
	return v
}

// taskFor is task as caller sees it: an agent that does not hold it gets
// neither its reply nor its proposal, which may carry the arguments and
// the answer of a tool that agent may not call (E-203), nor its answer,
// which may quote what its requester alone reads (E-227).
func (s *Server) taskFor(ctx context.Context, c *Caller, t *cellv1.Task) taskView {
	v := viewTask(t)
	if v.Waits != nil && c.Role != RoleAgent && s.now().Sub(v.Waits.Until) > takenWithin {
		v.Waits = nil
	}
	v.ReplyClosed = onlyRequester(ctx, c, t) != nil
	if staysBetween(c, t) {
		// Whose it is by now: the platform opened a letter, an admin answered.
		v.Requester = requesterView{Kind: t.Person().Kind, Name: t.Person().Name}
		v.withhold()
	}
	if agentOf(ctx) != nil && t.Status.Assignee != c.Username {
		v.Reply, v.Proposal, v.Queued, v.Result, v.Answer, v.Letter, v.Todos, v.Rights = nil, nil, []replyView{}, "", nil, nil, []todoView{}, []rightView{}
	}
	return v
}

// agentSees tells whether the caller may see task: everyone but an agent,
// and an agent the tasks it takes and the ones it holds, and in a person's
// conversation all but the private ones, which it reads as them
// (callOperation, E-880).
func agentSees(ctx context.Context, c *Caller, t *cellv1.Task) bool {
	a := agentOf(ctx)
	return a == nil || c.Role != RoleAgent || t.Status.Assignee == c.Username || mayTakeTask(a, t) == nil || taskOf(ctx).theirHands() && !t.IsPrivate()
}

// mayTakeTask refuses a task the agent does not take, and one a caller
// addressed to another agent (E-145).
func mayTakeTask(a *cellv1.Agent, t *cellv1.Task) error {
	if t.Spec.Agent != "" && t.Spec.Agent != a.Name {
		return errorf(http.StatusForbidden, "task %s is for agent %s", t.Name, t.Spec.Agent)
	}
	return mayTake(a, t.Spec.Kind, t.Spec.App)
}

// inList is an ended task as the list of tasks shows it (E-585): how its
// result and answer begin, and its input but for the end of a very long one
// (people search the list by it). The task itself has them whole; they were
// most of the list's bytes. One still open is listed whole: its
// agent chooses the model by its length before it takes it.
func inList(v taskView) taskView {
	v.Input, v.Result = begin(v.Input, 4000), begin(v.Result, 300)
	short := func(a *answerView) *answerView {
		return &answerView{TaskAnswer: &cellv1.TaskAnswer{Summary: begin(a.Summary, 300), Receipt: a.Receipt}}
	}
	if v.Answer != nil {
		v.Answer = short(v.Answer)
	}
	if v.Letter != nil {
		v.Letter.Answer = short(v.Letter.Answer)
	}
	return v
}

// begin is how s begins, n bytes at most and the mark of a cut, which falls
// between two words unless the last one is longer than half of it.
func begin(s string, n int) string {
	s = strings.TrimSpace(s)
	if short := cut(s, n); len(short) < len(s) {
		if i := strings.LastIndexAny(short, " \t\n"); i > n/2 && !strings.ContainsAny(s[len(short):len(short)+1], " \t\n") {
			short = strings.TrimRight(short[:i], " \t\n,;:")
		}
		return strings.TrimSpace(short) + "\u2026"
	}
	return s
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request, c *Caller) error {
	before, err := readBefore(r)
	if err != nil {
		return err
	}
	var list cellv1.TaskList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	q := r.URL.Query()
	shown := func(t *cellv1.Task) bool {
		return (q.Get("app") == "" || t.Spec.App == q.Get("app")) && agentSees(r.Context(), c, t) && seesTask(c, t)
	}
	inPhase := func(p cellv1.RunPhase) bool {
		return q.Get("phase") == "" || cmp.Or(p, cellv1.RunPending) == cellv1.RunPhase(q.Get("phase"))
	}
	out := []taskView{}
	uids := map[string]string{}
	add := func(t *cellv1.Task, v taskView) {
		if inPhase(cellv1.RunPhase(v.Phase)) {
			out = append(out, v)
			uids[t.Name] = string(t.UID)
		}
	}
	if before.IsZero() {
		taken := map[string]bool{}
		for i := range list.Items {
			t := &list.Items[i]
			taken[t.Name] = true
			if shown(t) {
				add(t, s.taskFor(r.Context(), c, t))
			}
		}
		// What a restore brought, unless a task of the cell took its name.
		old, err := s.restoredTasks(r.Context())
		if err != nil {
			return err
		}
		for i := range old {
			t := &old[i]
			if !taken[t.Name] && shown(t) {
				taken[t.Name] = true
				add(t, s.readOnlyView(r.Context(), c, t, whyRestored))
			}
		}
	} else {
		here := map[types.UID]bool{}
		for _, t := range list.Items {
			here[t.UID] = true
		}
		f := store.PastFilter{Before: before}
		if app := q.Get("app"); app != "" {
			f.Apps = []string{app}
		}
		if onlyTheirs(c) {
			f.Person = c.ID
		}
		page, err := pageBefore(r.Context(), list.Items, s.pastTasks, f, func(t *cellv1.Task) bool { return shown(t) && inPhase(t.Status.Phase) })
		if err != nil {
			return err
		}
		for i := range page {
			if t := &page[i]; here[t.UID] {
				add(t, s.taskFor(r.Context(), c, t))
			} else {
				add(t, s.readOnlyView(r.Context(), c, t, whyPast))
			}
		}
	}
	for i := range out {
		if cellv1.RunPhase(out[i].Phase).Ended() {
			out[i] = inList(out[i])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	keys := make([]string, len(out))
	for i, v := range out {
		keys[i] = uids[v.Name]
	}
	counts, err := ts.StepCounts(r.Context(), keys)
	if err != nil {
		return err
	}
	for i := range out {
		if n, ok := counts[keys[i]]; ok && !out[i].Withheld {
			out[i].StepCount, out[i].LastStep = n.N, &stepView{At: n.Last.At, Call: n.Last.Call}
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// looked records that c read a conversation that is not their own, and fills
// v.LookedBy for its person and for admins (E-1080). A person reading their
// own, an agent, and a reader who got nothing (withheld) are nobody looking.
func (s *Server) looked(ctx context.Context, c *Caller, t *cellv1.Task, v *taskView) error {
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	p, uid := t.Person(), string(t.UID)
	if c.Role != RoleAgent && c.ID != "" && p.Kind == "Human" && p.ID != "" && c.ID != p.ID && !v.Withheld && uid != "" {
		if err := ts.NoteRead(ctx, uid, c.ID, c.Username, s.now()); err != nil {
			return err
		}
	}
	if c.ID != p.ID && c.Role != RoleAdmin || uid == "" {
		return nil
	}
	reads, err := ts.ReadsOf(ctx, []string{uid})
	if err != nil {
		return err
	}
	v.LookedBy = []lookView{}
	for _, read := range reads {
		if read.Reader != c.ID { // not the one reading now
			v.LookedBy = append(v.LookedBy, lookView{Who: read.Name, At: read.At})
		}
	}
	return nil
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, readOnly, err := s.taskToRead(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if !agentSees(r.Context(), c, t) {
		return mayTakeTask(agentOf(r.Context()), t)
	}
	v := s.taskFor(r.Context(), c, t)
	if readOnly != "" {
		v = s.readOnlyView(r.Context(), c, t, readOnly)
	}
	steps, err := s.steps(r.Context(), t, false)
	if err != nil {
		return err
	}
	v.Steps, v.StepCount = []stepView{}, len(steps)
	for _, st := range steps {
		if !v.Withheld {
			v.Steps = append(v.Steps, stepView{At: st.At, Call: st.Call})
		}
	}
	if len(v.Steps) > 0 {
		v.LastStep = &v.Steps[len(v.Steps)-1]
	}
	if v.Ratings, err = s.myRatings(r.Context(), c, t); err != nil {
		return err
	}
	if !t.Status.Phase.Ended() && c.Role != RoleAgent && readOnly == "" {
		word, err := s.lastWord(r.Context(), t.Name, c.ID)
		if err != nil {
			return err
		}
		if word != nil {
			until := wordUntil(word)
			v.GoesOnUntil = &until
		}
	}
	if err := s.looked(r.Context(), c, t, &v); err != nil {
		return err
	}
	if c.Role == RoleAgent && inTheirHands(t) {
		role, _, err := s.runsFor(r.Context(), t)
		if err != nil {
			return err
		}
		if role != "" && role != RoleAdmin {
			if v.Reaches, err = s.toolsFor(role); err != nil {
				return err
			}
		}
	}
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(r.Context(), &changes); err != nil {
		return err
	}
	// Its changes may have left the cluster before it (E-1069).
	if readOnly != "" || t.Status.Phase.Ended() && s.now().Sub(taskEnd(t)) >= soonest {
		left, err := s.pastChanges(r.Context(), store.PastFilter{Task: t.Name})
		if err != nil {
			return err
		}
		changes.Items = withPast(changes.Items, left)
	}
	v.Changes = []string{}
	for _, cr := range changes.Items {
		if cr.Spec.Task == t.Name {
			v.Changes = append(v.Changes, cr.Name)
		}
	}
	sort.Strings(v.Changes)
	// A waiting task's agent reads the notes its run will read, to size
	// its first call before it claims the task (E-280).
	var notes []store.Note
	// Only for a task the agent may claim, as the claim gives them.
	if a := agentOf(r.Context()); a != nil && (t.Status.Phase == "" || t.Status.Phase == cellv1.RunPending) &&
		mayTakeTask(a, t) == nil && (t.Status.Assignee == "" || t.Status.Assignee == c.Username) {
		role, why, err := s.runsFor(r.Context(), t)
		if err != nil {
			return err
		}
		if why == "" {
			if notes, err = s.notesOf(r.Context(), t, role); err != nil {
				return err
			}
		}
	}
	writeJSON(w, http.StatusOK, struct {
		taskView
		Notes []store.Note `json:"notes,omitempty"`
	}{v, notes})
	return nil
}

type createTaskRequest struct {
	Kind  string `json:"kind"`
	App   string `json:"app"`
	Input string `json:"input"`
	// Effort: low, medium or high (E-167); empty is high.
	Effort string `json:"effort"`
	// Model is the model the task asks for; empty for its agent's (E-280).
	Model string `json:"model"`
	// Attachments are the IDs of files the person uploaded (E-209).
	Attachments []string `json:"attachments"`
	// About is the one item of the cell an ask is about (E-628).
	About *cellv1.TaskAbout `json:"about"`
	// parent is the task an agent asks another agent from (E-165); it is
	// never read from a request.
	parent *taskRef
}

// maxAsk bounds a person's request: a request, not a document.
const maxAsk = 4000

// createTask asks an agent for work: diagnose an installed app, package
// a Compose file as a new app, or do what a person asks, about one app or
// the cell.
func (s *Server) createTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req createTaskRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Kind = cmp.Or(req.Kind, "ask")
	t, err := s.newTask(r.Context(), c, req, "")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, viewTask(t))
	return nil
}

// newTask makes the task c asks for; agent, if set, is the only agent that
// may take it.
func (s *Server) newTask(ctx context.Context, c *Caller, req createTaskRequest, agent string) (*cellv1.Task, error) {
	if err := s.mayAsk(ctx, c, req); err != nil {
		return nil, err
	}
	switch req.Kind {
	case "diagnose":
		if _, err := s.app(ctx, req.App); err != nil {
			return nil, err
		}
	case "package":
		if req.Input == "" {
			return nil, errorf(http.StatusBadRequest, "a package task needs the Compose file as input")
		}
		if _, err := s.app(ctx, req.App); err == nil {
			return nil, nameTaken(req.App)
		}
	case "ask":
		if strings.TrimSpace(req.Input) == "" {
			return nil, errorf(http.StatusBadRequest, "an ask task needs the request as input")
		}
		if n := utf8.RuneCountInString(req.Input); n > maxAsk {
			return nil, errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d is the most. | Shorten it, or attach it as a file.", n, maxAsk)
		}
		// A child's app is its parent's, checked then: a package task's is
		// not installed yet.
		if req.App != "" && req.parent == nil {
			if _, err := s.app(ctx, req.App); err != nil {
				return nil, err
			}
		}
	case cellv1.TaskRound:
		// Look after everything now: the one under way is the one asked for.
		st, err := cell.ReadRoundState(ctx, s.Kube)
		if err != nil {
			return nil, err
		}
		if st.Last != nil && cell.RoundUnderWay(st.Last) {
			return st.Last, nil
		}
		req.App, req.Input, req.Effort = "", cell.RoundInput(st.Letter), cmp.Or(req.Effort, "medium")
	default:
		return nil, errorf(http.StatusBadRequest, "kind must be diagnose, package, ask or round")
	}
	if req.About != nil {
		if err := checkAbout(req); err != nil {
			return nil, err
		}
	}
	if req.Effort != "" && !slices.Contains([]string{"low", "medium", "high"}, req.Effort) {
		return nil, errorf(http.StatusBadRequest, "effort must be low, medium or high")
	}
	if req.Model != "" {
		if err := s.checkTaskModel(ctx, req.Model); err != nil {
			return nil, err
		}
	}
	files, err := s.files(ctx, c, "", req.Attachments)
	if err != nil {
		return nil, err
	}
	prefix := req.App + "-" + req.Kind + "-"
	if req.App == "" {
		prefix = req.Kind + "-"
	}
	t := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{GenerateName: prefix},
		Spec: cellv1.TaskSpec{Kind: req.Kind, App: req.App, Input: req.Input, Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Agent: agent, Effort: req.Effort, Model: req.Model, Attachments: files, About: req.About}}
	if p := req.parent; p != nil {
		t.Spec.Requester, t.Spec.Parent = p.Requester, p.Name
		t.Spec.Ancestors = append(slices.Clone(p.Ancestors), agentOf(ctx).Name)
		if p.Key != "" {
			t.Annotations = map[string]string{callAnnotation: p.Key}
		}
		if p.For != "" {
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, forAnnotation, p.For)
		}
		if p.Private {
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, cellv1.PrivateAnnotation, "true")
		}
	}
	if from := agentsTask(ctx); from != "" && req.parent == nil {
		metav1.SetMetaDataAnnotation(&t.ObjectMeta, cellv1.AnnotationWrittenBy, from)
		if private, err := s.readPrivately(ctx, from); err != nil {
			return nil, err
		} else if private && req.Kind != cellv1.TaskRound {
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, cellv1.PrivateAnnotation, "true")
		}
	}
	metav1.SetMetaDataAnnotation(&t.ObjectMeta, assistantAnnotation, strconv.FormatBool(c.Via == ViaApp && req.Kind != cellv1.TaskRound))
	if req.Kind == cellv1.TaskRound {
		// The same round as each Monday's (E-943): its letter goes to every
		// admin, so it reads nothing with the hands of the one who asked, and
		// nothing they alone may read keeps it from writing its notes.
		t.Spec.Requester = cellv1.Requester{Kind: "Operator", Name: "cell-operator"}
		metav1.SetMetaDataAnnotation(&t.ObjectMeta, cellv1.AnnotationAskedBy, c.Username)
	}
	if after := int64(c.signedInFor(s.now()) / time.Second); after > 0 {
		metav1.SetMetaDataAnnotation(&t.ObjectMeta, openedAfterAnnotation, strconv.FormatInt(after, 10))
	}
	if c.Via != "" {
		metav1.SetMetaDataAnnotation(&t.ObjectMeta, openedAnnotation, c.Via)
		if c.Client != "" {
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, openedWithAnnotation, c.Client)
		}
	}
	if err := s.Kube.Create(ctx, t); err != nil {
		if apierrors.IsInvalid(err) {
			return nil, notTaken(err)
		}
		return nil, err
	}
	if len(files) > 0 {
		// Its agent's read binds them too.
		if _, err := s.Attachments.BindAttachments(ctx, string(t.UID), c.Username, req.Attachments); err != nil {
			s.log().Error("binding files to their task", "task", t.Name, "err", err)
		}
	}
	if t.Spec.App != "" {
		affects(ctx, "app/"+t.Spec.App)
	}
	affects(ctx, "task/"+t.Name)
	actionDetail(ctx, t.Spec.Kind)
	return t, nil
}

// checkAbout refuses an item no agent could read: About names a read of the
// agents' tools with its path filled in. Whether the task's agent may read
// it is decided when it does, like any of its calls.
func checkAbout(req createTaskRequest) error {
	a := req.About
	if req.Kind != "ask" {
		return errorf(http.StatusBadRequest, "only an ask task is about an item")
	}
	if strings.TrimSpace(a.Title) == "" {
		return errorf(http.StatusBadRequest, "about needs a title: the item in a person's words")
	}
	ops, err := operations()
	if err != nil {
		return err
	}
	for call, op := range ops {
		if op.ID != a.Operation {
			continue
		}
		path, get := strings.CutPrefix(call, http.MethodGet+" ")
		if !get || !op.Agent {
			break
		}
		for _, part := range strings.Split(path, "/") {
			if name := strings.Trim(part, "{}"); name != part && a.Params[name] == "" {
				return errorf(http.StatusBadRequest, "about: %s needs the parameter %q", op.ID, name)
			}
		}
		if pathApp(call) && req.App != "" && string(a.Params["name"]) != req.App {
			return errorf(http.StatusBadRequest, "the task is about app %s, its item about app %s", req.App, a.Params["name"])
		}
		return nil
	}
	return errorf(http.StatusBadRequest, "about: %q is no read of the agents' tools", a.Operation)
}

// claimTask gives a pending task to the calling agent, or the task it
// ran when it restarted back to it (E-184).
func (s *Server) claimTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "tasks are for agents; you are %s", c.Role)
	}
	t, err := s.task(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	// The agent's own process takes over from an assistant (E-893).
	if c.Desk == "" && deskOf(t) != nil && t.Status.Phase != cellv1.RunRunning {
		if err := s.annotateTask(r.Context(), t.Name, leaveDesk); err != nil {
			return err
		}
		if t, err = s.task(r.Context(), t.Name); err != nil {
			return err
		}
	}
	// A run is taken up again only by name of the attempt the agent saw: a
	// claim of a task another process just claimed is refused (E-184).
	resume := r.URL.Query().Has("resume")
	switch {
	case resume && (t.Status.Phase != cellv1.RunRunning || t.Status.Assignee != c.Username):
		return errorf(http.StatusConflict, "task %s is not running for you (phase %s)", t.Name, t.Status.Phase)
	case resume && r.URL.Query().Get("resume") != strconv.Itoa(int(t.Status.Attempts)):
		return errorf(http.StatusConflict, "task %s was taken up again by another process of its agent", t.Name)
	case resume && t.Status.From == nil:
		return errorf(http.StatusConflict, "I cannot pick this up where it stopped | Nothing was kept of how far it got. | Ask again in a new conversation. | raw: task %s", t.Name)
	case !resume && t.Status.Phase != "" && t.Status.Phase != cellv1.RunPending:
		return errorf(http.StatusConflict, "task %s is %s", t.Name, t.Status.Phase)
	case !resume && t.Status.Approving(s.now()):
		return errorf(http.StatusConflict, "Somebody is saying yes to what you proposed | The conversation goes on with what came of it. | Take it up again in a minute. | raw: proposal of task %s", t.Name)
	}
	// A reply goes to the agent that holds the conversation (E-99), a task
	// a caller addressed to its agent (E-145).
	if t.Status.Assignee != "" && t.Status.Assignee != c.Username {
		return errorf(http.StatusConflict, "task %s waits for %s", t.Name, t.Status.Assignee)
	}
	if t.Spec.Agent != "" && t.Spec.Agent != agentOf(r.Context()).Name {
		return errorf(http.StatusConflict, "task %s is for agent %s", t.Name, t.Spec.Agent)
	}
	now := metav1.NewTime(s.now())
	if err := mayTake(agentOf(r.Context()), t.Spec.Kind, t.Spec.App); err != nil {
		if t.Status.Assignee != c.Username {
			return err
		}
		if resume {
			return errorf(http.StatusConflict, "task %s: %v", t.Name, err)
		}
		// A reply waits for this agent, which no longer takes such tasks
		// since: the task fails, so the reply waits for nobody and the agent
		// goes on with its other work.
		t.Status.Phase, t.Status.FinishedAt = cellv1.RunFailed, &now
		t.Status.Result = "The reply was not taken: " + err.Error() + ". Ask again in a new task."
		t.Status.Answer = nil
		if err := s.Kube.Status().Update(r.Context(), t); err != nil && !apierrors.IsConflict(err) {
			return err
		}
		return errorf(http.StatusConflict, "task %s: %v", t.Name, err)
	}
	role, why, err := s.runsFor(r.Context(), t)
	if err != nil {
		return err
	}
	if why != "" {
		forNobody(t, why, now)
		if err := s.Kube.Status().Update(r.Context(), t); err != nil && !apierrors.IsConflict(err) {
			return err
		}
		return errorf(http.StatusConflict, "task %s runs for nobody any more: %s", t.Name, why)
	}
	if role != "" {
		t.Status.For = role
	}
	// Where the transcript ends: the run starts there, and one taken up
	// again got on if it grew since the last time.
	said := int32(-1)
	if s.Transcripts != nil {
		key, err := transcriptOf(t)
		if err != nil {
			return err
		}
		n, err := s.Transcripts.ItemCount(r.Context(), key)
		if err != nil {
			return err
		}
		said = int32(n)
	}
	if at := t.Status.ResumedAt; resume && at != nil && *at == said {
		if t.Status.Stalls++; t.Status.Stalls >= maxResumes {
			return errorf(http.StatusConflict, "task %s was taken up again %d times and got no further", t.Name, t.Status.Stalls)
		}
	} else {
		t.Status.Stalls = 0
	}
	// Read before the claim: without its notes, the task stays pending.
	notes, err := s.notesOf(r.Context(), t, role)
	if err != nil {
		return err
	}
	// How its person wants to be answered (E-554).
	var person *claimPerson
	u, err := s.requesterOf(r.Context(), t.Person())
	if err != nil {
		return err
	}
	language, err := s.readsIn(r.Context(), u)
	if err != nil {
		return err
	}
	if u != nil {
		p := preferencesOf(u)
		person = &claimPerson{Name: cmp.Or(u.Name, u.Username), Length: p.Length, Words: p.Words}
		// The lists of apps leave assistants out, so the agent would guess.
		if a, err := s.assistantOf(r.Context(), u.Username); err != nil {
			return err
		} else if a != nil {
			person.Assistant = &claimAssistant{App: a.Name, Name: titleOf(a)}
		}
	}
	loc, err := cell.Zone(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	clock := ""
	if loc.String() != "UTC" {
		clock = fmt.Sprintf("%s (%s)", s.now().In(loc).Format("Monday, 2006-01-02 15:04"), loc)
	}
	if resume {
		t.Status.Attempts++
		t.Status.ResumedAt = &said
	} else if t.Status.Waits != nil && t.Status.From != nil && said >= *t.Status.From {
		// It goes on where it was (E-1055).
		t.Status.Phase, t.Status.ResumedAt = cellv1.RunRunning, nil
		if c.Desk != "" {
			t.Status.StartedAt = &now // whoever sits down has their time (clearDesks)
		}
	} else {
		t.Status.Phase, t.Status.Assignee, t.Status.StartedAt = cellv1.RunRunning, c.Username, &now
		// The run starts where the transcript ends. It goes on after a
		// restart only with a database.
		// Attempts go on counting: a follow-up keeps fencing a process of
		// an earlier run.
		t.Status.From, t.Status.ResumedAt = nil, nil
		if said >= 0 {
			t.Status.From = &said
		}
	}
	if resume {
		unlock, err := s.lockTask(r.Context(), t.Name)
		if err != nil {
			return err
		}
		defer unlock()
	}
	// The resource version makes two agents claiming at once safe: one wins.
	if err := s.Kube.Status().Update(r.Context(), t); err != nil {
		if apierrors.IsConflict(err) && resume {
			// A step of the run's last call may land just now: the agent
			// tries again.
			return errorf(http.StatusServiceUnavailable, "task %s changed while it was taken up again: claim it again", t.Name)
		}
		if apierrors.IsConflict(err) {
			return errorf(http.StatusConflict, "task %s was just claimed", t.Name)
		}
		return err
	}
	writeJSON(w, http.StatusOK, claimView{viewTask(t), notes, t.Status.From, person, language, clock})
	return nil
}

// runsFor is the role a person's task runs under, "" for another's: a
// person's task runs only while their account is active and keeps the
// role it first ran under (E-234). why says in a person's words why one
// runs for nobody.
func (s *Server) runsFor(ctx context.Context, t *cellv1.Task) (role, why string, err error) {
	if t.Person().Kind != "Human" {
		return "", "", nil
	}
	u, err := s.requesterOf(ctx, t.Person())
	switch {
	case err != nil:
		return "", "", err
	case u == nil:
		return "", "the account of " + t.Person().Name + " is no longer active", nil
	case rank[RoleOf(u.Groups)] < rank[ranUnder(t)]:
		return "", t.Person().Name + " may no longer see everything this was about", nil
	}
	return cmp.Or(ranUnder(t), RoleOf(u.Groups)), "", nil
}

// forNobody ends t, whose person is gone (runsFor's why): the platform
// stopped it. Nobody waits for its answer, so it is no failure of the agent
// and does not count as one (E-772).
func forNobody(t *cellv1.Task, why string, now metav1.Time) {
	t.Status.Phase, t.Status.FinishedAt, t.Status.Result, t.Status.Answer = cellv1.RunFailed, &now, "", nil
	t.Status.Stopped = &cellv1.TaskStop{By: "the platform", At: now, Why: cut(why, 300)}
	t.Status.Queued = nil
	t.Status.CloseTodos(why, "the platform", now.Time)
	t.Status.EndRights(cellv1.RightTask, cellv1.RightOpen)
}

// notesOf are the notes a run of t under role reads (E-105): a person's
// task reads them only when it runs as an admin's, a viewer's none (E-234).
// Nor does a request's: what staff wrote steers it (E-496). A person's
// task also reads the notes about that person (E-558).
func (s *Server) notesOf(ctx context.Context, t *cellv1.Task, role string) ([]store.Note, error) {
	if t.Person().Kind == "Human" && role != RoleAdmin || t.Spec.Kind == cellv1.TaskRequest {
		return []store.Note{}, nil
	}
	person := ""
	if t.Person().Kind == "Human" {
		person = t.Person().ID
	}
	return s.notesFor(ctx, t.Spec.App, person)
}

// claimView is the claimed task with the notes it reads (E-105), where
// its run starts in the transcript (E-184) and how its person wants to be
// answered (E-554).
type claimView struct {
	taskView
	Notes  []store.Note `json:"notes"`
	From   *int32       `json:"from,omitempty"`
	Person *claimPerson `json:"person,omitempty"`
	// Language is the one its person reads, for nobody's task the company's
	// (E-1130); none while nobody said one.
	Language string `json:"language,omitempty"`
	// Clock is what the clock shows where the company is (E-945); none while
	// nobody told the cell where that is.
	Clock string `json:"clock,omitempty"`
}

// claimPerson is the person a task works for, as their answer should fit
// them: short, normal or long, in plain or technical words.
type claimPerson struct {
	Name   string `json:"name"`
	Length string `json:"length"`
	Words  string `json:"words"`
	// Assistant is their own assistant in the cell.
	Assistant *claimAssistant `json:"assistant,omitempty"`
}

type claimAssistant struct {
	App  string `json:"app"`
	Name string `json:"name"`
}

type finishTaskRequest struct {
	Result string `json:"result"`
	Failed bool   `json:"failed"`
	// Waiting: the result is a question to the person, whose reply the
	// agent needs to go on.
	Waiting bool `json:"waiting"`
	// Again says that what failed may pass (E-1055): the task waits and goes
	// on where it was. Result is what it ends with if that takes too long.
	Again *waitRequest `json:"again"`
	// Refused are the providers that refused the run's last model call, with
	// why (E-1055).
	Refused map[string]string `json:"refused"`
	// Answer is the answer in parts (E-100), in place of Result.
	Answer *cellv1.TaskAnswer `json:"answer"`
	// Check only checks Answer against the task and leaves the task as it
	// is: the agent's answer tool, so the model can correct it.
	Check bool `json:"check"`
}

type waitRequest struct {
	Reason string `json:"reason"`
	// After is how many seconds the provider asked to wait, if it did.
	After int `json:"after"`
}

// A run that something stopped waits firstWait, twice as long each time, at
// most maxWait (E-1055). One that gets no further ends after giveUp, or where
// each try costs after maxCuts. A diagnosis the platform asked for waits
// longer: it ends once the problem is gone (TodoReconciler).
const (
	firstWait = 5 * time.Minute
	maxWait   = time.Hour
	giveUp    = 24 * time.Hour
	maxCuts   = 3
)

// waitOn has t, whose run something stopped that may pass, wait for its next
// try. It says whether t waits: not without a place to go on from, nor once
// it waited too long.
func (s *Server) waitOn(ctx context.Context, t *cellv1.Task, a *waitRequest, now metav1.Time) (bool, error) {
	if a == nil || cell.WaitsFor[a.Reason] == "" || t.Status.From == nil || s.Transcripts == nil {
		return false, nil
	}
	key, err := transcriptOf(t)
	if err != nil {
		return false, err
	}
	said, err := s.Transcripts.ItemCount(ctx, key)
	if err != nil {
		return false, err
	}
	w := cellv1.TaskWaits{Since: now, At: int32(said)}
	// The wait for the money of the next month is one of its own: it counts
	// for no other, and gives up never (E-1037).
	broke := a.Reason == cellv1.WaitBudget
	if had := t.Status.Waits; had != nil && had.At == w.At && (had.Reason == cellv1.WaitBudget) == broke {
		w = *had
	}
	if broke {
		until, err := s.nextMonth(ctx)
		if err != nil {
			return false, err
		}
		w.Reason, w.Until = a.Reason, metav1.NewTime(until)
		t.Status.Phase, t.Status.Waits = cellv1.RunPending, &w
		return true, nil
	}
	patient := giveUp
	if t.Spec.Kind == "diagnose" && t.Spec.Requester.Kind == "Operator" {
		patient *= 7
	}
	if a.Reason == cellv1.WaitCut {
		w.Cuts++
	}
	if now.Sub(w.Since.Time) >= patient || w.Cuts > maxCuts {
		return false, nil
	}
	wait := min(firstWait<<min(w.Tries, 10), maxWait)
	if a.After > 0 {
		wait = min(max(time.Duration(a.After)*time.Second, time.Minute), maxWait)
	}
	w.Reason, w.Until, w.Tries = a.Reason, metav1.NewTime(now.Add(wait)), w.Tries+1
	t.Status.Phase, t.Status.Waits = cellv1.RunPending, &w
	return true, nil
}

// tryNow ends the wait of t, if it waits for its next try.
func tryNow(t *cellv1.Task, now metav1.Time) bool {
	w := t.Status.Waits
	if w == nil || t.Status.Phase != cellv1.RunPending || !now.Before(&w.Until) {
		return false
	}
	w.Until = now
	return true
}

// tryWaiting has every task that waits try now: an admin just changed the
// models or the budget it may wait for. One this misses tries by itself within
// the hour.
func (s *Server) tryWaiting(ctx context.Context) {
	var tasks cellv1.TaskList
	err := s.Kube.List(ctx, &tasks)
	for i := range tasks.Items {
		if t := &tasks.Items[i]; tryNow(t, metav1.NewTime(s.now())) {
			err = errors.Join(err, s.Kube.Status().Update(ctx, t))
		}
	}
	if err != nil {
		s.log().Warn("waiting tasks try later", "error", err)
	}
}

// maxResult is the most of a result the task keeps, in bytes.
const maxResult = 16384

// finishTask records the agent's answer and ends the task.
func (s *Server) finishTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req finishTaskRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Failed && req.Waiting {
		return errorf(http.StatusBadRequest, "a task fails or waits, not both")
	}
	if req.Answer != nil && (req.Failed || req.Waiting || req.Result != "") {
		return errorf(http.StatusBadRequest, "an answer ends a task that succeeded, in place of a result")
	}
	if req.Check && req.Answer == nil {
		return errorf(http.StatusBadRequest, "check needs an answer")
	}
	req.Result = cut(req.Result, maxResult)
	var t *cellv1.Task
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		if t.Status.Phase != cellv1.RunRunning || t.Status.Assignee != c.Username {
			return errorf(http.StatusConflict, "task %s is not running for you (phase %s, assignee %q)", t.Name, t.Status.Phase, t.Status.Assignee)
		}
		if err := superseded(r, t); err != nil {
			return err
		}
		// The news of a change is answered with a receipt (E-109); a plain
		// result would end the task as if the change were seen to. For one
		// that went well the platform writes it (E-1036).
		if news := t.Status.Reply; req.Answer == nil && !req.Failed && !req.Waiting && news != nil && news.Change != "" {
			cr, err := s.taskChange(r.Context(), t, news.Change)
			if err != nil {
				return err
			}
			outcome := wentWell(cr)
			if outcome == "" || strings.TrimSpace(req.Result) == "" {
				return errorf(http.StatusBadRequest, "the news of change %s needs an answer with a receipt for it", news.Change)
			}
			req.Answer = &cellv1.TaskAnswer{Summary: begin(req.Result, 1900), Receipt: &cellv1.TaskReceipt{Change: cr.Name, Outcome: outcome}}
			req.Result = ""
		}
		result := req.Result
		if req.Answer != nil {
			if err := s.checkAnswer(r.Context(), t, req.Answer); err != nil {
				return err
			}
			if req.Check {
				return nil
			}
			if req.Answer.Sources, err = s.sourcesOf(r.Context(), t, req.Answer); err != nil {
				return err
			}
			// An unknown language costs the answer only its headings' words.
			u, _ := s.requesterOf(r.Context(), t.Person())
			language, _ := s.readsIn(r.Context(), u)
			result = cut(render(req.Answer, language), maxResult)
			// checkAnswer let only a receipt for it answer the news.
			if news := t.Status.Reply; news != nil && news.Change != "" {
				if t.Status.Received == nil {
					t.Status.Received = map[string]string{}
				}
				t.Status.Received[news.Change] = cell.NewsID(news.Text)
			}
		}
		now := metav1.NewTime(s.now())
		if req.Failed {
			// What people wrote meanwhile stays queued: the run reads it as it
			// goes on.
			if waits, err := s.waitOn(r.Context(), t, req.Again, now); err != nil {
				return err
			} else if waits {
				return s.Kube.Status().Update(r.Context(), t)
			}
		}
		t.Status.Waits = nil
		said := req.Result
		if req.Answer != nil {
			said = req.Answer.Summary
		}
		if quiet := !req.Failed && !req.Waiting && endsQuiet(t, said); quiet {
			t.Status.Unsay()
		} else {
			t.Status.Phase, t.Status.Result, t.Status.Answer, t.Status.FinishedAt = cellv1.RunSucceeded, result, req.Answer, &now
			// What a round says first is its letter to every admin (E-1039).
			// Whoever wrote into it while it worked may have had it read what
			// is theirs alone.
			if t.Spec.Kind == cellv1.TaskRound && t.Status.Letter == nil && req.Answer != nil && !t.IsPrivate() {
				t.Status.Letter = &cellv1.TaskLetter{Run: t.Status.Run(), At: now, Answer: *req.Answer}
			}
		}
		if req.Failed {
			t.Status.Phase = cellv1.RunFailed
			// The API refuses the calls of a task whose person is gone, so
			// its agent can only give up. An account that cannot be read
			// tells nothing.
			if _, why, err := s.runsFor(r.Context(), t); err == nil && why != "" {
				forNobody(t, why, now)
			}
		}
		if req.Waiting {
			t.Status.Phase = cellv1.RunWaitingForInput
		}
		// Messages sent while it worked start the next run (E-218), when
		// the task may go on; otherwise they go with the run.
		if len(t.Status.Queued) > 0 {
			why, err := cell.CannotGoOn(r.Context(), s.Kube, t)
			if err != nil {
				return err
			}
			if why != "" {
				t.Status.Queued = nil
			} else {
				t.Status.GoOn(nil)
				t.Status.Proposal = nil
			}
		}
		// A right given for the task ends with it (E-462).
		if over, err := s.over(r.Context(), t); err != nil {
			return err
		} else if over {
			t.Status.EndRights(cellv1.RightTask)
		}
		err = s.Kube.Status().Update(r.Context(), t)
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	})
	if err != nil {
		return err
	}
	s.noteProviders(r.Context(), t, "", req.Refused)
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// cut keeps at most n bytes of s, ending on a whole character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// checkAnswer refuses an answer the task cannot keep or the console could
// not show: too long, steps the task does not have, more than one
// recommended option, a change of another task (E-100), news of a change
// left without a receipt, or a receipt the change contradicts (E-109).
func (s *Server) checkAnswer(ctx context.Context, t *cellv1.Task, a *cellv1.TaskAnswer) error {
	long := func(what, v string, most int) error {
		if n := utf8.RuneCountInString(v); n > most {
			return errorf(http.StatusBadRequest, "%s has %d characters, at most %d", what, n, most)
		}
		return nil
	}
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	all, err := s.steps(ctx, t, true)
	if err != nil {
		return err
	}
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return err
	}
	steps := func(what string, ns []int32) error {
		if len(ns) > 20 {
			return bad("%s names more than 20 steps", what)
		}
		for _, n := range ns {
			if n < 1 || int(n) > len(all) {
				return bad("%s names step %d; the task has steps 1 to %d", what, n, len(all))
			}
		}
		return nil
	}
	item := func(what, v string) error {
		if strings.TrimSpace(v) == "" {
			return bad("%s needs text", what)
		}
		return long(what, v, 200)
	}
	if strings.TrimSpace(a.Summary) == "" {
		return bad("the answer needs a summary")
	}
	if err := long("the summary", a.Summary, 2000); err != nil {
		return err
	}
	if err := long("understood", a.Understood, 1000); err != nil {
		return err
	}
	if len(a.Findings) > 12 || len(a.Options) > 4 {
		return bad("an answer has at most 12 findings and 4 options")
	}
	for i, f := range a.Findings {
		if strings.TrimSpace(f.Claim) == "" {
			return bad("finding %d needs a claim", i+1)
		}
		if err := long(fmt.Sprintf("finding %d", i+1), f.Claim, 1000); err != nil {
			return err
		}
		switch f.Status {
		case "confirmed", "suspected", "ruledOut":
		default:
			return bad("finding %d: status must be confirmed, suspected or ruledOut", i+1)
		}
		if err := steps(fmt.Sprintf("finding %d", i+1), f.Steps); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("finding %d's quote", i+1), f.Quote, 300); err != nil {
			return err
		}
		if f.Quote != "" && !slices.ContainsFunc(f.Steps, func(n int32) bool { return quoted(all[n-1], f.Quote, loc) }) {
			return bad("finding %d quotes what none of its steps' results holds: quote word for word from the start or end of a result, or drop the quote", i+1)
		}
	}
	if len(a.Affected) > 8 || len(a.Healthy) > 8 || len(a.Unchecked) > 8 {
		return bad("an answer lists at most 8 affected, 8 healthy and 8 unchecked items")
	}
	for i, v := range a.Affected {
		if err := item(fmt.Sprintf("affected item %d", i+1), v); err != nil {
			return err
		}
	}
	for i, h := range a.Healthy {
		what := fmt.Sprintf("healthy item %d", i+1)
		if err := item(what, h.What); err != nil {
			return err
		}
		if err := steps(what, h.Steps); err != nil {
			return err
		}
	}
	for i, v := range a.Unchecked {
		if err := item(fmt.Sprintf("unchecked item %d", i+1), v); err != nil {
			return err
		}
	}
	if len(a.FollowUps) > 3 {
		return bad("an answer offers at most 3 follow-ups")
	}
	for i, v := range a.FollowUps {
		what := fmt.Sprintf("follow-up %d", i+1)
		if err := item(what, v); err != nil {
			return err
		}
		if err := long(what, v, 80); err != nil {
			return err
		}
	}
	recommended := 0
	var changes []*cellv1.ChangeRequest
	for i, o := range a.Options {
		if strings.TrimSpace(o.Title) == "" {
			return bad("option %d needs a title", i+1)
		}
		if err := long(fmt.Sprintf("option %d's title", i+1), o.Title, 200); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's why", i+1), o.Why, 1000); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's effort", i+1), o.Effort, 200); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's done", i+1), o.Done, 300); err != nil {
			return err
		}
		if o.Recommended {
			recommended++
		}
		// The risk is the change's (E-247): the model's word is not taken.
		a.Options[i].Risk = ""
		if o.Change == "" {
			continue
		}
		cr, err := s.taskChange(ctx, t, o.Change)
		if err != nil {
			return err
		}
		if cr == nil {
			return bad("option %d names change %q, which this task did not propose", i+1, o.Change)
		}
		if slices.ContainsFunc(changes, func(c *cellv1.ChangeRequest) bool { return c.Name == cr.Name }) {
			return bad("option %d names change %s again: one option per change", i+1, cr.Name)
		}
		a.Options[i].Risk = cr.Spec.Risk
		changes = append(changes, cr)
	}
	if recommended > 1 {
		return bad("at most one option is recommended")
	}
	// Options that name changes exclude each other (E-247): a person
	// approves one and the API rejects the others. So each still waits for
	// a decision; one that applied itself (E-95) is done, not an option.
	for _, cr := range changes {
		if len(changes) > 1 && t.Spec.Kind != cellv1.TaskRound && (cr.Spec.Approval.Decision != "" || cr.Status.FinishedAt != nil) {
			return bad("change %s was decided already: only changes that wait for a person can be options against each other, name it in the summary instead", cr.Name)
		}
	}
	if err := s.checkBlocks(ctx, t, a.Blocks, all); err != nil {
		return err
	}
	return s.checkReceipt(ctx, t, a.Receipt)
}

// checkReceipt refuses a receipt for a change of another task or one that
// has not ended, "worked" for a change that never applied, and an answer
// to the news of a change without a receipt for it (E-109).
func (s *Server) checkReceipt(ctx context.Context, t *cellv1.Task, rc *cellv1.TaskReceipt) error {
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	if news := t.Status.Reply; news != nil && news.Change != "" && (rc == nil || rc.Change != news.Change) {
		return bad("the answer to the news of change %s needs a receipt for it", news.Change)
	}
	if rc == nil {
		return nil
	}
	switch rc.Outcome {
	case "worked", "didNotWork", "unclear":
	default:
		return bad("the receipt's outcome must be worked, didNotWork or unclear")
	}
	cr, err := s.taskChange(ctx, t, rc.Change)
	if err != nil {
		return err
	}
	if cr == nil {
		return bad("the receipt names change %q, which this task did not propose", rc.Change)
	}
	if cr.Status.FinishedAt == nil {
		return bad("change %s has not ended yet: a receipt follows its news", rc.Change)
	}
	if rc.Outcome == "worked" && cr.Status.Phase != cellv1.RunSucceeded {
		return bad("change %s ended %s, so it did not work as proposed", rc.Change, cr.Status.Phase)
	}
	return nil
}

// wentWell is what the platform itself can say in a receipt for cr: it
// worked, or its watch still goes on. Empty where somebody has to look: it
// did not succeed, or one of its checks failed or saw too little.
func wentWell(cr *cellv1.ChangeRequest) string {
	if cr == nil || cr.Status.Phase != cellv1.RunSucceeded {
		return ""
	}
	outcome := "worked"
	if len(cr.Status.Checks) < len(cr.Spec.Checks) {
		outcome = "unclear"
	}
	for _, c := range cr.Status.Checks {
		switch c.State {
		case "Failed", "Inconclusive":
			return ""
		case "Passed":
		default:
			outcome = "unclear"
		}
	}
	return outcome
}

// quoted tells whether the step's result holds quote, whitespace aside (a
// model spaces JSON as it likes): as it stands in the JSON the API answered,
// or as the model read it, without what is empty in between and with times and
// sizes in its words.
func quoted(st store.Step, quote string, loc *time.Location) bool {
	flat := func(s string) string { return strings.Join(strings.Fields(s), "") }
	q := flat(asWritten.Replace(quote))
	if q == "" {
		return false
	}
	j := strconv.Quote(q)
	method, path, _ := strings.Cut(st.Call, " ")
	for _, read := range []string{st.Excerpt, apidoc.Told(method, path, []byte(st.Excerpt), 2*len(st.Excerpt), loc),
		// A long answer has only its ends kept, which are no JSON.
		apidoc.ToldPiece(st.Excerpt, false, loc), apidoc.ToldPiece(st.Excerpt, true, loc)} {
		e := flat(asWritten.Replace(read))
		if strings.Contains(e, q) || strings.Contains(e, j[1:len(j)-1]) {
			return true
		}
	}
	return false
}

// asWritten takes back what JSON escapes for HTML's sake alone.
var asWritten = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&")

// taskChange is change name if task t proposed it, or nil. A change that
// does not exist and one of another task look the same: an agent learns no
// names of changes outside its task.
func (s *Server) taskChange(ctx context.Context, t *cellv1.Task, name string) (*cellv1.ChangeRequest, error) {
	var cr cellv1.ChangeRequest
	err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
	if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsInvalid(err) {
		return nil, err
	}
	if err != nil || cr.Spec.Task != t.Name {
		return nil, nil
	}
	return &cr, nil
}

// readsIn is the language a task's person reads, for nobody's task (nil) the
// company's.
func (s *Server) readsIn(ctx context.Context, u *keycloak.User) (string, error) {
	language, err := cell.ReadCompanyLanguage(ctx, s.Kube)
	if err != nil || u == nil {
		return language, err
	}
	return cmp.Or(preferencesOf(u).Language, language), nil
}

// statusWords are what a finding's status is called in an answer's text.
var statusWords = map[string]string{"confirmed": "Confirmed", "suspected": "Suspected", "ruledOut": "Ruled out"}

// render is an answer as plain text, the task's result, with its headings in
// the language of whoever reads it: once they stand between the agent's words
// nothing says them any more (E-1333). What the agent took the task to be
// stays out (E-899).
func render(a *cellv1.TaskAnswer, language string) string {
	in := func(words string) string { return say.In(language, words) }
	var b strings.Builder
	b.WriteString(unmark(strings.TrimSpace(a.Summary)))
	if len(a.Findings) > 0 {
		b.WriteString("\n\n" + in("Found") + ":")
	}
	for _, f := range a.Findings {
		fmt.Fprintf(&b, "\n- [%s] %s%s", strings.ToLower(in(statusWords[f.Status])), unmark(f.Claim), stepsText(f.Steps))
		if f.Quote != "" {
			fmt.Fprintf(&b, " %q", f.Quote)
		}
	}
	renderBlocks(&b, a.Blocks, in)
	if len(a.Options) > 0 {
		b.WriteString("\n\n" + in("Options") + ":")
	}
	for i, o := range a.Options {
		fmt.Fprintf(&b, "\n%d. %s", i+1, unmark(o.Title))
		if o.Recommended {
			b.WriteString(" (" + strings.ToLower(in("Recommended")) + ")")
		}
		if o.Why != "" {
			b.WriteString(": " + unmark(o.Why))
		}
		if o.Change != "" {
			b.WriteString(" " + in("Change: "+o.Change))
		}
		if o.Risk != "" {
			b.WriteString(" " + in("Risk: "+o.Risk+"."))
		}
		if o.Effort != "" {
			b.WriteString(" " + in("Effort: "+unmark(o.Effort)))
		}
		if o.Done != "" {
			b.WriteString(" " + in("Done when: "+unmark(o.Done)))
		}
	}
	if rc := a.Receipt; rc != nil {
		b.WriteString("\n\n" + in(fmt.Sprintf("Receipt for change %s: %s", rc.Change, rc.Outcome)))
	}
	b.WriteString(readOn(a.Sources))
	// The scope comes last: a long one must not cut the options off the result.
	healthy := make([]string, len(a.Healthy))
	for i, h := range a.Healthy {
		healthy[i] = h.What + stepsText(h.Steps)
	}
	for _, l := range []struct {
		title string
		items []string
	}{{"Affected", a.Affected}, {"Checked and healthy", healthy}, {"Not checked", a.Unchecked}} {
		if len(l.items) > 0 {
			items := make([]string, len(l.items))
			for i, it := range l.items {
				items[i] = unmark(it)
			}
			b.WriteString("\n\n" + in(l.title) + ":\n- " + strings.Join(items, "\n- "))
		}
	}
	return b.String()
}

// marks are the bold and code marks an answer's prose may carry (E-254).
var marks = regexp.MustCompile("`([^`]+)`|\\*\\*((?:`[^`]*`|.)+?)\\*\\*")

// unmark drops them, so the result stays plain text; code keeps its contents.
func unmark(s string) string {
	return marks.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "`") {
			return m[1 : len(m)-1]
		}
		return unmark(m[2 : len(m)-2])
	})
}

// stepsText names the steps that show a claim, as " (steps 1, 3)".
func stepsText(ns []int32) string {
	if len(ns) == 0 {
		return ""
	}
	steps := make([]string, len(ns))
	for i, n := range ns {
		steps[i] = strconv.Itoa(int(n))
	}
	label := " (steps "
	if len(steps) == 1 {
		label = " (step "
	}
	return label + strings.Join(steps, ", ") + ")"
}

type replyRequest struct {
	Text string `json:"text"`
	// Proposal is the step of the proposal the reply rejects (E-202).
	Proposal *int32 `json:"proposal"`
	// Attachments are the IDs of files the person uploaded (E-209).
	Attachments []string `json:"attachments"`
}

// replyTask hands a person's reply to the agent that holds the task's
// conversation: the answer to its question, or a follow-up to its answer
// (E-99). The task is pending again, for that agent only; it reads the
// conversation back from the transcript and goes on.
func (s *Server) replyTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req replyRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var check func(*cellv1.Task) error
	if req.Proposal != nil {
		// Another person may have answered it, and the agent proposed anew.
		check = func(t *cellv1.Task) error {
			if p := t.Status.Proposed(); p == nil || p.Step != *req.Proposal {
				return errorf(http.StatusConflict, "This proposal is gone | The agent changed its plan meanwhile. | Look at it again. | raw: task %s, step %d", t.Name, *req.Proposal)
			} else if p.Sent != nil {
				return ranAlready(p)
			}
			return nil
		}
	}
	t, err := s.reply(r.Context(), c, r.PathValue("name"), req.Text, req.Attachments, check)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// claim holds task name until release, or refuses while another holds it,
// in any API process: an approval of a proposal and a reply never both go
// through (E-202).
func (s *Server) claim(ctx context.Context, name string) (release func(), err error) {
	release, ok, err := s.tryLock(ctx, "task/"+name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorf(http.StatusConflict, "Someone else is answering this right now | Two answers would get in each other's way. | Look at it again in a moment. | raw: task %s", name)
	}
	return release, nil
}

// reply hands c's reply, with the files of ids, to task name; check, if
// set, may refuse the task first. A reply to an answered task ends its run
// (E-145). A plain yes carries out what waits there first (E-880).
func (s *Server) reply(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	if len(ids) == 0 {
		if t, err := s.sayYes(ctx, c, name, text, check); err != nil || t != nil {
			return t, err
		}
	}
	return s.replyDirect(ctx, c, name, text, ids, check)
}

// replyDirect is reply for words that are no yes to something that waits.
func (s *Server) replyDirect(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	release, err := s.claim(ctx, name)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.replyClaimed(ctx, c, name, text, ids, check, true)
}

// replyClaimed is reply for a caller that holds the claim of task name.
// The text is c's own words when words is set: a private task hears them
// only from its requester (E-236); an approval's reply is the platform's.
func (s *Server) replyClaimed(ctx context.Context, c *Caller, name, text string, ids []string, check func(*cellv1.Task) error, words bool) (*cellv1.Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errorf(http.StatusBadRequest, "Nothing is written yet | I need a few words. | Write your answer first.")
	}
	if n := utf8.RuneCountInString(text); n > maxAsk {
		return nil, errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d is the most. | Shorten it, or attach it as a file.", n, maxAsk)
	}
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	var t *cellv1.Task
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(ctx, name); err != nil {
			return err
		}
		if check != nil {
			if err := check(t); err != nil {
				return err
			}
		}
		if words {
			if !seesTask(c, t) {
				return notYours(t.Name)
			}
			if err := onlyRequester(ctx, c, t); err != nil {
				return err
			}
		}
		// What the agent of a private task writes carries what it read into
		// the task that gets it: a child it answers, or one it writes to in
		// the person's name (E-236).
		if from := agentsTask(ctx); words && from != "" && from != t.Name {
			if private, err := s.readPrivately(ctx, from); err != nil {
				return err
			} else if private {
				t.Status.Private = true
			}
		}
		// A person's message while the agent works waits for its next model
		// call (E-218); a proposal is decided once the agent does not work on
		// the task, and an agent answers only once it has asked.
		queue := false
		switch t.Status.Phase {
		case cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunWaitingForInput:
		case cellv1.RunRunning, cellv1.RunPending, "":
			if check != nil && c.Role != RoleAgent && t.Status.Proposal != nil && t.Status.Rests() && len(t.Status.Queued) < cellv1.MaxQueued-1 {
				break
			}
			if c.Role == RoleAgent || check != nil {
				return errorf(http.StatusConflict, "The agent is still at work | It cannot take a message right now. | Wait until it has answered or asks you. | raw: task %s is %s", t.Name, viewTask(t).Phase)
			}
			if len(t.Status.Queued) >= cellv1.MaxQueued {
				return errorf(http.StatusConflict, "The agent has a lot to read already | %d messages wait for it. | Try again in a minute. | raw: %s", cellv1.MaxQueued, t.Name)
			}
			queue = true
		default:
			return errorf(http.StatusConflict, "The agent is still at work | It cannot take a message right now. | Wait until it has answered or asks you. | raw: task %s is %s", t.Name, viewTask(t).Phase)
		}
		if why, err := cell.CannotGoOn(ctx, s.Kube, t); !queue && (err != nil || why != "") {
			if err != nil {
				return err
			}
			return errorf(http.StatusConflict, "This conversation cannot go on | %s. | Start a new one.", why)
		}
		key, err := transcriptOf(t)
		if err != nil {
			return err
		}
		items, err := ts.Items(ctx, key)
		if err != nil {
			return err
		}
		// Without a transcript, such as after a cell came back from a backup,
		// the agent starts over from the question (E-99). What a sent call
		// came back with has no place then.
		approves := ctx.Value(begunKey{}) != nil
		if p := t.Status.Proposal; !approves && len(items) == 0 && !queue && p != nil && p.Sent != nil {
			return errorf(http.StatusConflict, "I cannot pick this up where it stopped | Nothing was kept of how far it got. | Ask again in a new conversation. | raw: task %s", t.Name)
		}
		files, err := s.files(ctx, c, key, ids)
		if err != nil {
			return err
		}
		// A sent call whose answer the agent did not hear of gets it now,
		// ahead of the reply that ends its proposal (E-203). One without an
		// answer was cut off (E-1242); an approval that ends brings its own.
		if p := t.Status.Proposal; !approves && !queue && p != nil && p.Sent != nil && c.Role != RoleAgent {
			if err := s.callResult(ctx, t, fmt.Sprintf("approved-%d", p.Step), p, cmp.Or(p.Outcome, cutOff)); err != nil {
				return err
			}
		}
		if c.Via == ViaApp && t.Annotations[assistantAnnotation] != "true" {
			// On the task as checked: a change in between retries the reply.
			base := t.DeepCopy()
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, assistantAnnotation, "true")
			if err := s.Kube.Patch(ctx, t, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{})); err != nil {
				return err
			}
		}
		if len(files) > 0 {
			if n, err := s.Attachments.BindAttachments(ctx, key, c.Username, ids); err != nil {
				return err
			} else if n != len(ids) {
				return errorf(http.StatusConflict, "One file belongs to another conversation | It cannot be used in two. | Attach it again here.")
			}
		}
		via := c.Via
		if !words {
			via = ViaPlatform
		}
		r := cellv1.TaskReply{By: c.Username, ByID: c.ID, Via: via, At: metav1.NewTime(s.now()), Text: text, Attachments: files}
		if words && keepSaid(ctx, t, c, text, s.now()) {
			takeUp(t, text)
		}
		if queue {
			t.Status.Queued = append(t.Status.Queued, r)
			tryNow(t, r.At)
			return s.Kube.Status().Update(ctx, t)
		}
		// What kept a right past the answer may have ended since, a to-do
		// the cell's checks closed, say (E-462).
		if over, err := s.over(ctx, t); err != nil {
			return err
		} else if over {
			t.Status.EndRights(cellv1.RightTask)
		}
		t.Status.GoOn(&r)
		// A person's reply answers a proposal: it is approved, or it is not
		// (E-202). A parent agent's answer leaves it to a person.
		if c.Role != RoleAgent {
			t.Status.Proposal = nil
		}
		return s.Kube.Status().Update(ctx, t)
	})
	return t, err
}

// stopTask stops a task that waits or runs (E-101). The task fails at
// once: the API refuses every later call of its agent in it, so no tool of
// the agent's next turn runs, and the agent ends its run. A call the API
// already serves finishes, and a model call in flight is not cut off. The
// conversation stays: a reply goes on from it.
func (s *Server) stopTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	t, err := s.stop(r.Context(), c, r.PathValue("name"), nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// stop stops task name for c, and the tasks it asked for down to the last
// (E-170); check, if set, may refuse the task first.
func (s *Server) stop(ctx context.Context, c *Caller, name string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	// A dropped connection must not leave the children running: a second
	// stop finds the parent stopped and refuses.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	t, err := s.stopOne(ctx, c, name, check)
	if err != nil {
		return nil, err
	}
	// Under asking, so a child an agent asks for now is made before the
	// list or refused after it: its parent no longer runs.
	unlock, err := s.lock(ctx, lockAsking)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var all cellv1.TaskList
	if err := s.Kube.List(ctx, &all); err != nil {
		return nil, fmt.Errorf("task %s stopped, the tasks it asked for not: %w", name, err)
	}
	below := map[string]bool{name: true}
	for grew := true; grew; {
		grew = false
		for _, x := range all.Items {
			if below[x.Spec.Parent] && !below[x.Name] {
				below[x.Name], grew = true, true
			}
		}
	}
	var errs []error
	for _, x := range all.Items {
		if x.Name == name || !below[x.Name] || !stoppable(x.Status.Phase) {
			continue
		}
		if _, err := s.stopOne(ctx, c, x.Name, nil); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Status == http.StatusConflict {
				continue // it ended meanwhile
			}
			errs = append(errs, fmt.Errorf("task %s, which it asked for: %w", x.Name, err))
			continue
		}
		affects(ctx, "task/"+x.Name)
	}
	return t, errors.Join(errs...)
}

func stoppable(p cellv1.RunPhase) bool {
	switch p {
	case "", cellv1.RunPending, cellv1.RunRunning, cellv1.RunWaitingForInput:
		return true
	}
	return false
}

// stopOne stops task name alone.
func (s *Server) stopOne(ctx context.Context, c *Caller, name string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	var t *cellv1.Task
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(ctx, name); err != nil {
			return err
		}
		if check != nil {
			if err := check(t); err != nil {
				return err
			}
		}
		if !stoppable(t.Status.Phase) {
			return errorf(http.StatusConflict, "This is over already | There is nothing left to stop. | Nothing to do here. | raw: task %s is %s", t.Name, t.Status.Phase)
		}
		now := metav1.NewTime(s.now())
		t.Status.Phase, t.Status.FinishedAt, t.Status.Answer = cellv1.RunFailed, &now, nil
		t.Status.Result = "Stopped by " + cell.Who(c.Username) + "."
		t.Status.Stopped = &cellv1.TaskStop{By: c.Username, At: now}
		// What people sent while it ran is stopped with it (E-218).
		t.Status.Queued = nil
		t.Status.CloseTodos("the task was stopped", c.Username, now.Time)
		t.Status.EndRights(cellv1.RightTask, cellv1.RightOpen)
		return s.Kube.Status().Update(ctx, t)
	})
	return t, err
}
