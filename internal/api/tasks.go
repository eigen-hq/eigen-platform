package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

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
	metav1.SetMetaDataAnnotation(&t.ObjectMeta, openedAtAnnotation, c.said(s.now()).UTC().Format(time.RFC3339Nano))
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
		return errorf(http.StatusConflict, "Somebody is approving what you proposed | The conversation goes on with what came of it. | Take it up again in a minute. | raw: proposal of task %s", t.Name)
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
	loc, err := s.zone(r.Context())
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
