package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Tasks as people and agents read them.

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
