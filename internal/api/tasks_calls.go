package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An agent's calls inside its task: every one is a step of it.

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
	if loc, err := s.zone(ctx); err == nil {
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
