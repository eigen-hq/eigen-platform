package v1alpha1

import (
	"maps"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Task is work for an agent that no rule covers: find out why an app or the
// cell needs attention, turn a Compose file into a manifest, or do what a person asked. An agent claims it,
// works only through the platform API, and the API records every call it
// makes as a step, so the task is the agent's part of the change log. What
// the agent wants changed it proposes as ChangeRequests that name the task.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Kind",type=string,JSONPath=`.spec.kind`
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.app`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Assignee",type=string,JSONPath=`.status.assignee`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type Task struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TaskSpec   `json:"spec"`
	Status TaskStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="a task is immutable; create a new one"
// +kubebuilder:validation:XValidation:rule="self.kind != 'package' || has(self.app)",message="a package task names its app"
// +kubebuilder:validation:XValidation:rule="self.kind != 'round' || !has(self.app)",message="a round is about the whole cell"
type TaskSpec struct {
	// Kind: diagnose (find the cause of an app's trouble, or without App
	// the cell's, and propose the repair), package (make a manifest from Input and propose installing
	// it as App), ask (do what a person asked in Input, about App if set) or
	// request (prepare what someone of the company asked for, for an admin:
	// E-496; the API takes only RequestCalls in it) or alert (sort what the
	// sensor saw App do: E-517, only AlertCalls) or round (look after the
	// whole cell without anyone asking, and write its admins a letter: E-891).
	// +kubebuilder:validation:Enum=diagnose;package;ask;request;alert;round
	Kind string `json:"kind"`
	// App to diagnose, the name the packaged app gets, or the app an ask is
	// about. A task without one is about the cell: it sees the cell, not
	// the inside of an app.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	App string `json:"app,omitempty"`
	// Input: what the operator saw (diagnose), the Compose file (package)
	// or the person's request (ask).
	// +kubebuilder:validation:MaxLength=65536
	Input     string    `json:"input,omitempty"`
	Requester Requester `json:"requester"`
	// Agent is the only agent that may take the task: the one a caller
	// addressed over A2A (E-145). Empty lets any agent that takes such
	// tasks claim it.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,28}[a-z0-9])?$`
	Agent string `json:"agent,omitempty"`
	// Parent is the task whose agent asked for this one (E-165).
	// +kubebuilder:validation:MaxLength=253
	Parent string `json:"parent,omitempty"`
	// Ancestors are the agents of the tasks above this one, the nearest
	// last: a call is allowed only if each of them may make it too.
	// +kubebuilder:validation:MaxItems=3
	// +kubebuilder:validation:items:MaxLength=30
	Ancestors []string `json:"ancestors,omitempty"`
	// Effort is how hard the agent works on the task: how long the model
	// reasons, how many model calls it gets and how much it checks. Empty
	// is high. A child task gets its parent's (E-167).
	// +kubebuilder:validation:Enum=low;medium;high
	Effort string `json:"effort,omitempty"`
	// Model is the model the task asks for, by its name in the model
	// gateway: <provider>/<model>, a model the cell runs or fast (E-485);
	// empty for its agent's (E-280).
	// +kubebuilder:validation:MaxLength=200
	Model string `json:"model,omitempty"`
	// Attachments are the files the person sent with an ask (E-209).
	// +kubebuilder:validation:MaxItems=4
	Attachments []TaskAttachment `json:"attachments,omitempty"`
	// About is the one item of the cell an ask is about (E-628).
	About *TaskAbout `json:"about,omitempty"`
}

// TaskAbout names an item of the cell as the API answers it (E-628): the
// operation that reads it and, where that answers a list, the entry. It
// says where the agent starts; it grants nothing.
type TaskAbout struct {
	// Operation is the operationId of a read agents have as a tool.
	// +kubebuilder:validation:Pattern=`^[a-z][A-Za-z0-9]{0,63}$`
	Operation string `json:"operation"`
	// Params are the operation's path and query parameters.
	// +kubebuilder:validation:MaxProperties=4
	Params map[string]AboutValue `json:"params,omitempty"`
	// Item is the entry of the answer that is meant, by the value of its
	// field By (name, if empty). Without it the whole answer is.
	Item AboutValue `json:"item,omitempty"`
	// +kubebuilder:validation:Pattern=`^[A-Za-z]{1,40}$`
	By string `json:"by,omitempty"`
	// Title is the item in the words of who asked.
	// +kubebuilder:validation:MaxLength=200
	Title string `json:"title"`
}

// AboutValue is a name or an ID in a TaskAbout.
// +kubebuilder:validation:MaxLength=253
type AboutValue string

// TaskRequest is the kind of a task that prepares a Request, RequestCalls
// the operations its agent may call, whatever its tools are: what staff
// write steers it, so it changes nothing and reads nothing of the company
// (E-496).
const TaskRequest = "request"

var RequestCalls = []string{"listCatalog", "getCatalogEntry", "webSearch", "readWebPage", "prepareRequest"}

// TaskRound is the kind of a task that looks after the whole cell without
// anyone asking (E-891), as the head of an IT department does on a Monday.
const TaskRound = "round"

// TaskAttachment is a file a person sent with a task or a reply (E-209);
// its data is in the platform database, where it stays 30 days.
type TaskAttachment struct {
	// +kubebuilder:validation:MaxLength=64
	ID string `json:"id"`
	// +kubebuilder:validation:MaxLength=256
	Name string `json:"name"`
	// +kubebuilder:validation:Enum=image/png;image/jpeg;image/gif;image/webp;application/pdf;text/plain;application/zip;application/gzip
	MediaType string `json:"mediaType"`
	// +kubebuilder:validation:Minimum=0
	Size int64 `json:"size"`
}

type TaskStatus struct {
	// Pending until an agent claims it, Running while it works, then
	// Succeeded, Failed, or WaitingForInput when the agent asked the person
	// something. A reply makes it Pending again, for the same agent (E-99).
	// A stop makes it Failed (E-101). News of a change the task proposed
	// makes an answered task Pending again too (E-109).
	Phase      RunPhase     `json:"phase,omitempty"`
	Assignee   string       `json:"assignee,omitempty"`
	StartedAt  *metav1.Time `json:"startedAt,omitempty"`
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
	// From is the position in the task's transcript where the current run
	// starts: an agent that restarts takes the run up again from there
	// (E-184).
	// +kubebuilder:validation:Minimum=0
	From *int32 `json:"from,omitempty"`
	// Attempts counts how often an agent took a run of the task up again
	// after it restarted (E-184), over the task's life.
	Attempts int32 `json:"attempts,omitempty"`
	// ResumedAt is where the transcript stood when the current run was last
	// taken up again, and Stalls how often in a row nothing had come since:
	// a run that gets on is taken up again as often as it takes (E-890).
	// +kubebuilder:validation:Minimum=0
	ResumedAt *int32 `json:"resumedAt,omitempty"`
	Stalls    int32  `json:"stalls,omitempty"`
	// Waits is set once something that may pass stopped the current run
	// (E-1055): the task is Pending until its time, then the run goes on
	// where it was. It stays while the run goes on, to count from.
	Waits *TaskWaits `json:"waits,omitempty"`
	// For is the role of the person the task works for at its first claim
	// (E-234): what its conversation holds was read with that role, so a
	// later claim or model call under a lower one stops it.
	For string `json:"for,omitempty"`
	// Private says the task read what only the person it works for reads
	// (E-236): it writes no note, calls no outside tool, messages no
	// remote agent and reads no web, and only that person replies to it.
	Private bool `json:"private,omitempty"`
	// Result is the agent's answer: the cause it found and what it
	// proposed, or why it could not. With an Answer it is the answer as
	// plain text.
	// +kubebuilder:validation:MaxLength=16384
	Result string `json:"result,omitempty"`
	// Answer is the agent's answer in parts, when it gave one (E-100):
	// what it understood, what it found with the steps that show it, and
	// the options with the one it recommends.
	Answer *TaskAnswer `json:"answer,omitempty"`
	// Letter is what a round had to say to the admins (E-1039). It stays as it
	// was written when somebody answers it: Answer then holds what the agent
	// said to that.
	Letter *TaskLetter `json:"letter,omitempty"`
	// Reply is the last reply: a person's answer to the agent's question
	// or follow-up, or the platform's news of a change the task proposed
	// (E-109). The agent adds it to the task's transcript, which keeps
	// every reply, and goes on (E-99).
	Reply *TaskReply `json:"reply,omitempty"`
	// Queued are people's messages sent while the agent works (E-218),
	// oldest first: the agent reads them before its next model call, and
	// the API drops each as the agent adds it to the transcript. A run that
	// ends with messages queued goes on with the first as its reply.
	// +kubebuilder:validation:MaxItems=8
	Queued []TaskReply `json:"queued,omitempty"`
	// Said are the last messages the task's person wrote themselves, past
	// its input: the API finds in them what they asked for (E-690).
	// +kubebuilder:validation:MaxItems=10
	// +kubebuilder:validation:items:MaxLength=16384
	Said []string `json:"said,omitempty"`
	// SaidAfter is how many seconds after they had signed in the person wrote
	// each of Said, 0 where that says nothing: words from an old sign-in are no
	// yes to what gives rights or cannot be undone (E-1142).
	// +kubebuilder:validation:MaxItems=10
	SaidAfter []int64 `json:"saidAfter,omitempty"`
	// LastWord is when its person last said something in the task or agreed
	// to what it proposed: for a while from then on its agent works in apps
	// as them, also when they have signed out (E-1211).
	LastWord *TaskWord `json:"lastWord,omitempty"`
	// SaidTo is what the agent had said before the last of Said, when it
	// offered to do something: a yes to it asks for that (E-900, E-934).
	SaidTo string `json:"saidTo,omitempty"`
	// SaidBy is the admin who wrote Said in a task the platform opened: from
	// their first reply on it is their conversation (E-891).
	SaidBy *Requester `json:"saidBy,omitempty"`
	// Proposal is a setting of the cell the agent proposed in the task
	// (E-202): a person approves it there and enters its credentials. A
	// later proposal replaces it, a reply drops it.
	Proposal *TaskProposal `json:"proposal,omitempty"`
	// Todos are what only a person can do before the task's work is whole
	// (E-461), oldest first.
	// +kubebuilder:validation:MaxItems=10
	Todos []TaskTodo `json:"todos,omitempty"`
	// Rights are what the agent was refused in the task and asked an admin
	// for (E-462), oldest first, with the answers.
	// +kubebuilder:validation:MaxItems=10
	Rights []TaskRight `json:"rights,omitempty"`
	// Stopped tells who stopped the task and when (E-101); a reply clears
	// it.
	Stopped *TaskStop `json:"stopped,omitempty"`
	// Received is, by change, the news a receipt answered (E-109): the API
	// records it as it accepts the receipt, and a later answer or reply
	// leaves it. Or how the change stood when the task's agent read it by
	// itself (E-1703).
	Received map[string]string `json:"received,omitempty"`
	// Runs are the task's ended runs, oldest first: a reply to an answered
	// task starts a new run, and A2A shows each run as a task of its own
	// (E-145). Only the last MaxRuns are kept.
	// +kubebuilder:validation:MaxItems=20
	Runs []TaskRun `json:"runs,omitempty"`
}

// What a run waits for (E-1055): the first five pass by themselves, the
// next three only a person ends, and WaitCut costs money each time.
const (
	WaitAway     = "away"     // the AI provider does not answer
	WaitBusy     = "busy"     // it takes no more for now
	WaitLimit    = "limit"    // the cell's own limit of tokens per hour is used up
	WaitPlatform = "platform" // the platform itself does not answer
	WaitBudget   = "budget"   // the money for this month is spent (E-1037)
	WaitRefused  = "refused"  // the provider refuses the key
	WaitCredit   = "credit"   // the account there has no credit
	WaitUnknown  = "unknown"  // the provider does not have the cell's model
	WaitCut      = "cut"      // an answer was paid for and got lost on the way
)

// TaskWaits is what stopped a run, and when it goes on (E-1055).
type TaskWaits struct {
	// +kubebuilder:validation:Enum=away;busy;limit;platform;budget;refused;credit;unknown;cut
	Reason string `json:"reason"`
	// Since is when the run first stopped without getting on since, Until
	// when it is tried next, Tries how often it stopped so, and Cuts how
	// often of these at an answer that got lost on the way, which costs.
	Since metav1.Time `json:"since"`
	Until metav1.Time `json:"until"`
	Tries int32       `json:"tries"`
	Cuts  int32       `json:"cuts,omitempty"`
	// At is where the transcript stood then: a run that got on since starts
	// to count anew.
	// +kubebuilder:validation:Minimum=0
	At int32 `json:"at"`
}

// The states of a right an agent asked for.
const (
	RightOpen    = "open"    // waits for an admin
	RightTask    = "task"    // given for this task
	RightAlways  = "always"  // given for good: the Agent holds it (spec.rights)
	RightRefused = "refused" // an admin said no
	RightTaken   = "taken"   // given for the task and taken back
	RightEnded   = "ended"   // the task ended before an answer, or with the right
)

// MaxRights is the most rights a task asks for (status.rights MaxItems).
const MaxRights = 10

// TaskRight is a right the agent asked for after the API refused it
// (E-462). The API derives the tool and the app from the refusal; What and
// Why are the agent's words.
type TaskRight struct {
	// ID numbers the task's requests from 1.
	// +kubebuilder:validation:Minimum=1
	ID    int32 `json:"id"`
	Right `json:",inline"`
	// What the agent wants to do, in a few words.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=120
	What string `json:"what"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=600
	Why string `json:"why"`
	// +kubebuilder:validation:Enum=open;task;always;refused;taken;ended
	State   string      `json:"state"`
	AskedAt metav1.Time `json:"askedAt"`
	// By answered it, or took it back, at At.
	By string       `json:"by,omitempty"`
	At *metav1.Time `json:"at,omitempty"`
}

// EndRights ends the rights in one of these states: the ones given for the
// task, the requests nobody answered, or both.
func (s *TaskStatus) EndRights(states ...string) {
	for i := range s.Rights {
		if r := &s.Rights[i]; slices.Contains(states, r.State) {
			r.State = RightEnded
		}
	}
}

// The states of a to-do.
const (
	TodoOpen     = "open"     // waits for a person
	TodoDone     = "done"     // a person says it is done: the agent checks
	TodoClosed   = "closed"   // checked: nothing is left to do
	TodoDeclined = "declined" // a person will not do it
)

// MaxTodos is the most to-dos a task keeps (status.todos MaxItems).
const MaxTodos = 10

// MaxTodoChecks is how often the platform wakes a task by itself to check a
// to-do nobody answered: each time costs a run of its agent.
const MaxTodoChecks = 10

// TaskTodo is something only a person can do, outside the platform: renew a
// domain, open a port on the office router, get a key from another service
// (E-461). Approvals, questions and settings have their own places.
type TaskTodo struct {
	// ID numbers the task's to-dos from 1.
	// +kubebuilder:validation:Minimum=1
	ID int32 `json:"id"`
	// Title is what to do, in a few words.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=120
	Title string `json:"title"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=600
	Why string `json:"why"`
	// Who can do it, such as "whoever manages your domain".
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=120
	Who string `json:"who"`
	// Steps are the way there, one action each.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=400
	Steps []string `json:"steps"`
	// Page is the page of the console or its guide that helps, never an
	// address outside the cell: an agent's text may be steered.
	// +kubebuilder:validation:MaxLength=200
	Page string `json:"page,omitempty"`
	// +kubebuilder:validation:Enum=open;done;closed;declined
	State string `json:"state"`
	// Note is what the agent's last check found, or why it closed.
	// +kubebuilder:validation:MaxLength=400
	Note string `json:"note,omitempty" said:"mixed"`
	// By answered it last, at At: a person, or the agent that closed it.
	By        string       `json:"by,omitempty"`
	At        *metav1.Time `json:"at,omitempty"`
	CreatedAt metav1.Time  `json:"createdAt"`
	// CheckAt is when the platform next wakes the task to check it, and
	// Checks how often it did.
	CheckAt *metav1.Time `json:"checkAt,omitempty"`
	Checks  int32        `json:"checks,omitempty"`
}

// Waits tells whether the to-do still needs a person or the agent's check.
func (d *TaskTodo) Waits() bool { return d.State == TodoOpen || d.State == TodoDone }

// CheckNext plans the next check at now after wait, or, when wait is 0,
// after a day, twice as long each time, at most a week.
func (d *TaskTodo) CheckNext(now time.Time, wait time.Duration) {
	if d.Checks >= MaxTodoChecks {
		d.CheckAt = nil
		return
	}
	if wait == 0 {
		wait = min(24*time.Hour<<d.Checks, 7*24*time.Hour)
	}
	at := metav1.NewTime(now.Add(wait))
	d.CheckAt = &at
}

// CloseTodos ends every to-do that waits, with why; it says whether any did.
func (s *TaskStatus) CloseTodos(why, by string, now time.Time) bool {
	closed := false
	for i := range s.Todos {
		if d := &s.Todos[i]; d.Waits() {
			at := metav1.NewTime(now)
			d.State, d.Note, d.By, d.At, d.CheckAt, closed = TodoClosed, why, by, &at, nil, true
		}
	}
	return closed
}

// MaxRuns is the most ended runs a task keeps (status.runs MaxItems).
const MaxRuns = 20

// TaskRun is how one run of a task ended.
type TaskRun struct {
	// +kubebuilder:validation:Minimum=1
	Number     int32        `json:"number"`
	Phase      RunPhase     `json:"phase"`
	Stopped    bool         `json:"stopped,omitempty"`
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
	// Result is the start of the run's result.
	// +kubebuilder:validation:MaxLength=4096
	Result string `json:"result,omitempty"`
}

// Run is the number of the task's current run, from 1.
func (s *TaskStatus) Run() int32 {
	if len(s.Runs) == 0 {
		return 1
	}
	return s.Runs[len(s.Runs)-1].Number + 1
}

// Proposed is the proposal that is still a person's to decide, nil without
// one: the platform withdrew none of what it answers.
func (s *TaskStatus) Proposed() *TaskProposal {
	if s.Proposal == nil || s.Proposal.Ended != "" {
		return nil
	}
	return s.Proposal
}

// Approving tells whether a person approves the task's proposal at now.
func (s *TaskStatus) Approving(now time.Time) bool {
	p := s.Proposal
	return p != nil && p.ApprovingUntil != nil && now.Before(p.ApprovingUntil.Time)
}

// Rests tells whether no agent is at work on the task: its run ended, or
// waits for something that may pass (E-1055). What it proposed is decided
// then.
func (s *TaskStatus) Rests() bool {
	return s.Phase == RunSucceeded || s.Phase == RunFailed || s.Phase == RunWaitingForInput || s.Phase == RunPending && s.Waits != nil
}

// MaxQueued is the most messages a task queues (status.queued MaxItems).
const MaxQueued = 8

// GoOn ends the run and starts the next with the oldest queued message,
// after r is queued, if set: a reply never overtakes one queued before
// it (E-218). The task must have a message queued or r.
func (s *TaskStatus) GoOn(r *TaskReply) {
	if r != nil {
		s.Queued = append(s.Queued, *r)
	}
	// A run that had to wait before it read its reply (E-1055) leaves it to
	// this one.
	if w := s.Waits; w != nil && s.Phase == RunPending && s.Reply != nil && s.From != nil && *s.From == w.At {
		s.Queued = append([]TaskReply{*s.Reply}, s.Queued...)
	}
	s.EndRun()
	next := s.Queued[0]
	s.Phase, s.FinishedAt, s.Stopped, s.Reply, s.Queued = RunPending, nil, nil, &next, s.Queued[1:]
	if len(s.Queued) == 0 {
		s.Queued = nil
	}
}

// EndRun keeps how the current run ended before a reply starts the next:
// a run that waits for input goes on instead. It drops the oldest run past
// MaxRuns.
func (s *TaskStatus) EndRun() {
	s.Waits = nil
	if s.Phase != RunSucceeded && s.Phase != RunFailed {
		return
	}
	if s.Phase == RunFailed {
		s.EndRights(RightTask)
		s.Unsee()
	}
	result := []rune(s.Result)
	if len(result) > 4096 {
		result = result[:4096]
	}
	s.Runs = append(s.Runs, TaskRun{Number: s.Run(), Phase: s.Phase, Stopped: s.Stopped != nil, FinishedAt: s.FinishedAt, Result: string(result)})
	if len(s.Runs) > MaxRuns {
		s.Runs = s.Runs[len(s.Runs)-MaxRuns:]
	}
}

// SeenPrefix begins what Received holds of a change the agent only read.
const SeenPrefix = "seen-"

// Unsee forgets which changes the agent read: the run told nobody (E-1703).
func (s *TaskStatus) Unsee() {
	maps.DeleteFunc(s.Received, func(_, v string) bool { return strings.HasPrefix(v, SeenPrefix) })
}

// Unsay takes back the run that goes on now, which had nothing to say
// (E-945): the task stands as the run before left it.
func (s *TaskStatus) Unsay() {
	s.Unsee()
	last := s.Runs[len(s.Runs)-1]
	s.Phase, s.FinishedAt, s.Runs = last.Phase, last.FinishedAt, s.Runs[:len(s.Runs)-1]
}

// MaxSteps is the most steps a run of a task holds (E-245): it keeps a
// runaway agent from going on without end, and is far more than a run that
// gets anywhere needs (E-890). The steps live in the platform database.
const MaxSteps = 5000

type TaskStop struct {
	By string      `json:"by"`
	At metav1.Time `json:"at"`
	// Why the platform stopped it by itself: the app it is about was removed.
	// +kubebuilder:validation:MaxLength=300
	Why string `json:"why,omitempty" said:"mixed"`
}

// TaskAnswer is an agent's answer in the parts a consultant's has (E-100).
type TaskAnswer struct {
	// Summary is the answer in a few sentences.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=2000
	Summary string `json:"summary"`
	// Understood is what the agent took the task to be.
	// +kubebuilder:validation:MaxLength=1000
	Understood string `json:"understood,omitempty"`
	// +kubebuilder:validation:MaxItems=12
	Findings []TaskFinding `json:"findings,omitempty"`
	// +kubebuilder:validation:MaxItems=4
	Options []TaskOption `json:"options,omitempty"`
	// Receipt is the agent's verdict on a change the task proposed, once
	// the change ended (E-109).
	Receipt *TaskReceipt `json:"receipt,omitempty"`
	// Blocks show readings of the task's steps (E-126) and things of the
	// cell (E-560) with the console's own components.
	// +kubebuilder:validation:MaxItems=6
	Blocks []TaskBlock `json:"blocks,omitempty"`
	// Affected, Healthy and Unchecked are the scope of the answer: what
	// the problem touches, what the agent checked and found healthy, and
	// what it did not check (E-173).
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=200
	Affected []string `json:"affected,omitempty"`
	// +kubebuilder:validation:MaxItems=8
	Healthy []TaskChecked `json:"healthy,omitempty"`
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=200
	Unchecked []string `json:"unchecked,omitempty"`
	// FollowUps are what the person may want next, in their words: each is
	// one tap in the conversation (E-790).
	// +optional
	// +kubebuilder:validation:MaxItems=3
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=80
	FollowUps []string `json:"followUps,omitempty"`
	// Sources are the pages on the web the agent read for the answer, for
	// whoever wants to read on (E-945). The platform fills them.
	// +optional
	// +kubebuilder:validation:MaxItems=3
	Sources []TaskSource `json:"sources,omitempty"`
}

// TaskLetter is the letter of a round: how things are, what the agent found
// and what it recommends. Every admin reads it, so a run that read what only
// one person reads (E-236) leaves none.
type TaskLetter struct {
	// Run is the run of the task that wrote it.
	// +kubebuilder:validation:Minimum=1
	Run    int32       `json:"run"`
	At     metav1.Time `json:"at"`
	Answer TaskAnswer  `json:"answer"`
	// Taken are the options somebody said yes to, counted from 1.
	// +kubebuilder:validation:MaxItems=4
	Taken []int32 `json:"taken,omitempty"`
}

// PastLetter tells whether the task's conversation went on after its letter,
// so that Answer is another one, or soon will be.
func (s *TaskStatus) PastLetter() bool { return s.Letter != nil && s.Run() > s.Letter.Run }

// TaskSource is a page on the web an answer rests on.
type TaskSource struct {
	// +kubebuilder:validation:MaxLength=2000
	URL string `json:"url"`
	// +kubebuilder:validation:MaxLength=200
	Title string `json:"title"`
}

// TaskChecked is one thing the agent checked and found healthy, with the
// steps of the task whose results show it.
type TaskChecked struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	What string `json:"what"`
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:Minimum=1
	Steps []int32 `json:"steps,omitempty"`
}

// TaskBlock is one component of the answer in the A2UI shape: an id, the
// component from the catalog and its properties. An evidence block shows
// what one step of the task read; a subject block names a thing of the
// cell (E-560). The console reads both with the viewer's rights.
type TaskBlock struct {
	// +kubebuilder:validation:Pattern=`^[A-Za-z_][A-Za-z0-9_]{0,31}$`
	ID string `json:"id"`
	// +kubebuilder:validation:Enum=UsageChart;AppState;Containers;LogExcerpt;Events;Change;MailServer;Guide;App;Person;Password;People;Access;Restore;Database;Databases;Address;Update;Storage;Copies;Budget;Changes;Proof
	Component string `json:"component"`
	// Step is the number of the step (from 1) whose reading an evidence
	// block shows; a subject block has none.
	// +kubebuilder:validation:Minimum=1
	// +optional
	Step int32 `json:"step,omitempty"`
	// Subject is the thing a subject block shows: an app, a person's
	// username, a group, a change, or for Changes the time since when.
	// +kubebuilder:validation:MaxLength=253
	Subject string `json:"subject,omitempty"`
	// Person and Group are who an Access block is about, one of the two.
	// +kubebuilder:validation:MaxLength=253
	Person string `json:"person,omitempty"`
	// +kubebuilder:validation:MaxLength=253
	Group string `json:"group,omitempty"`
	// +kubebuilder:validation:MaxLength=120
	Title string `json:"title,omitempty"`
	// Figure is what a UsageChart draws.
	// +kubebuilder:validation:Enum=memory;cpu
	Figure string `json:"figure,omitempty"`
	// Container narrows Containers to one container.
	// +kubebuilder:validation:MaxLength=63
	Container string `json:"container,omitempty"`
	// Find marks the lines of a LogExcerpt or the events of Events that
	// contain it.
	// +kubebuilder:validation:MaxLength=200
	Find string `json:"find,omitempty"`
	// Call and At are the step's call and when it ran, set by the API as it
	// accepts the answer: the steps live in the platform database (E-245).
	// +kubebuilder:validation:MaxLength=1024
	Call string       `json:"call,omitempty"`
	At   *metav1.Time `json:"at,omitempty"`
}

// TaskReceipt says whether a change did what the agent proposed it for:
// worked, didNotWork, or unclear while the evidence does not tell yet.
// The answer's findings carry the evidence.
type TaskReceipt struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Change string `json:"change"`
	// +kubebuilder:validation:Enum=worked;didNotWork;unclear
	Outcome string `json:"outcome"`
}

// TaskFinding is one thing the agent found, with the steps of the task
// whose results show it.
type TaskFinding struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=1000
	Claim string `json:"claim"`
	// +kubebuilder:validation:Enum=confirmed;suspected;ruledOut
	Status string `json:"status"`
	// Steps are numbers of the task's steps (from 1).
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:Minimum=1
	Steps []int32 `json:"steps,omitempty"`
	// Quote is the figure or line the claim rests on, word for word from
	// the result of one of its steps: the API finds it there (E-247).
	// +kubebuilder:validation:MaxLength=300
	Quote string `json:"quote,omitempty"`
}

// TaskOption is one way to go on. At most one option of an answer is
// recommended. Options that name changes exclude each other: approving one
// closes the others (E-247).
type TaskOption struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	Title string `json:"title"`
	// +kubebuilder:validation:MaxLength=1000
	Why string `json:"why,omitempty"`
	// Change is the ChangeRequest the agent proposed in the task for it.
	// +kubebuilder:validation:MaxLength=253
	Change      string `json:"change,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
	// Risk, Effort and Done let a person weigh options at a glance
	// (E-220): what can go wrong, what it takes, and the check that says
	// it worked. Risk is the change's, set by the API (E-247): an option
	// without a change has none.
	// +kubebuilder:validation:Enum=low;medium;high
	Risk string `json:"risk,omitempty"`
	// +kubebuilder:validation:MaxLength=200
	Effort string `json:"effort,omitempty"`
	// +kubebuilder:validation:MaxLength=300
	Done string `json:"done,omitempty"`
}

// Person is who the task works for now: who asked for it, or the admin who
// answered in one the platform opened (E-891).
func (t *Task) Person() Requester {
	if by := t.Status.SaidBy; by != nil && t.Spec.Requester.Kind != "Human" {
		return *by
	}
	return t.Spec.Requester
}

// TaskWord is a word of a person's, and how it came.
type TaskWord struct {
	At metav1.Time `json:"at"`
	// Nanos is what At leaves out: a resource keeps times to the second, and
	// a new password may be set within the same one.
	Nanos int64 `json:"nanos,omitempty"`
	// Via is "assistant" or "a2a" when an assistant or an outside agent they
	// signed in brought it, and With is its client at the identity; both
	// empty when they wrote it themselves.
	Via  string `json:"via,omitempty"`
	With string `json:"with,omitempty"`
}

// Said is when they said it, as exactly as it is known.
func (w *TaskWord) Said() time.Time {
	return w.At.Truncate(time.Second).Add(time.Duration(w.Nanos))
}

type TaskReply struct {
	By string `json:"by"`
	// ByID is the account id of the person who sent it: a private task
	// keeps only its requester's messages (E-236).
	ByID string `json:"byID,omitempty"`
	// Via is "a2a" when an outside agent sent it with the person's token:
	// a private task drops it as well (E-236); ViaPlatform when the platform
	// wrote it for the person, such as the confirmation of their decision.
	Via string      `json:"via,omitempty"`
	At  metav1.Time `json:"at"`
	// +kubebuilder:validation:MaxLength=16384
	Text string `json:"text"`
	// Change is set when the reply is the platform's news of that change
	// (E-109): the answer to it carries a receipt for it.
	// +kubebuilder:validation:MaxLength=253
	Change string `json:"change,omitempty"`
	// Attachments are the files the person sent with the reply (E-209).
	// +kubebuilder:validation:MaxItems=4
	Attachments []TaskAttachment `json:"attachments,omitempty"`
}

// TaskProposal is a setting or an outside call an agent proposed instead
// of doing it (E-202, E-203). It never holds a credential.
type TaskProposal struct {
	// Operation is the setting's operationId, such as setBackupTarget.
	// +kubebuilder:validation:Enum=setBackupTarget;setMail;setMailDomain;setDNSZone;setDNSRecords;setModels;setCellModel;callMCPTool;createDeploy;grantSupport;runPlan;setMyAppKey;setProtection;setSenderLimit;setPlace;setLeave;setPlatformUpdate
	Operation string `json:"operation"`
	// Values are the request's fields as the agent gave them, as JSON.
	// +kubebuilder:validation:MaxLength=16384
	Values string `json:"values"`
	// Credentials are the fields a person enters as they approve.
	// +kubebuilder:validation:MaxItems=8
	Credentials []string `json:"credentials,omitempty"`
	// Step is the agent's call that proposed it; an approval names it.
	// +kubebuilder:validation:Minimum=1
	Step int32       `json:"step"`
	At   metav1.Time `json:"at"`
	// ApprovingUntil bounds a person's approval that runs now: the platform
	// tells the task no news before it ends.
	ApprovingUntil *metav1.Time `json:"approvingUntil,omitempty"`
	// Sent is when the approved request went out of the cell (E-203), or the
	// approved plan began (E-1242): it is not done again, and a reply ends the
	// proposal.
	Sent *metav1.Time `json:"sent,omitempty"`
	// Outcome is what the sent call answered, or how it failed, when the
	// agent did not hear of it: a person passes it on in a reply.
	Outcome string `json:"outcome,omitempty"`
	// Ended is why the platform withdrew the proposal by itself, such as the
	// app it is about being gone. It stays to read, and nobody approves it.
	// +kubebuilder:validation:MaxLength=300
	Ended string `json:"ended,omitempty"`
}

// +kubebuilder:object:root=true
type TaskList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Task `json:"items"`
}

func init() {
	register(&Task{}, &TaskList{})
}

// IsPrivate says the task read what only its requester reads, or was asked
// for by a task that did: its input may hold it (E-236).
func (t *Task) IsPrivate() bool {
	return t.Status.Private || t.Annotations[PrivateAnnotation] == "true"
}

// PrivateAnnotation marks a child of a private task (E-236).
var PrivateAnnotation = GroupVersion.Group + "/private"

// ViaPlatform marks a reply the platform writes for a person, such as the
// confirmation of a decision they made: not another person's words, so a
// private task keeps it (E-236).
const ViaPlatform = "platform"
