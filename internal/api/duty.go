package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An AI subscription is enough to have someone on duty (E-893). The cell's
// agents think with a model somebody pays by use, or that runs in the cell.
// Most companies have neither, but an AI assistant they pay by the month,
// and it works on a plan of its own: it comes by, asks what is to do
// (takeWork), and does it at the agents' desk (doWork), with their
// instructions, tools and rights, not with those of the person it belongs
// to. So everything holds that holds for the agents: what is recorded, what
// applies itself and what waits for a person.

// Desk is the agents' harness for a mind from outside: internal/agent's
// (that package's tests run this one, so internal/program/api brings the two together).
type Desk interface {
	// Sit claims task name for the agent of account, whose calls go through
	// as, and answers what to do and how; taken says someone else has it.
	Sit(ctx context.Context, as http.RoundTripper, account, name string) (brief string, taken bool, err error)
	// Use makes one call of a tool there. over says that it ended the work,
	// waits that a person has to answer first.
	Use(ctx context.Context, as http.RoundTripper, account, name, tool string, input json.RawMessage) (output string, over, waits bool, err error)
}

// deskAnnotation marks a task an assistant from outside works on: whose.
var deskAnnotation = cellv1.GroupVersion.Group + "/desk"

const (
	// atDeskFor is how long work stays with an assistant that does nothing
	// more: its plan ended, or its person closed it.
	atDeskFor = 45 * time.Minute
	// untouchedFor is how long work waits before an assistant from outside
	// takes it in a cell whose agents have a model: theirs did not.
	untouchedFor = 10 * time.Minute
	// sameVisit is the longest pause within one visit.
	sameVisit = 30 * time.Minute
)

// desk is whose assistant works on a task.
type desk struct {
	ID string `json:"id,omitempty"`
	By string `json:"by"`
}

type deskView struct {
	By string `json:"by"`
}

func viewDesk(t *cellv1.Task) *deskView {
	if d := deskOf(t); d != nil {
		return &deskView{By: d.By}
	}
	return nil
}

func deskOf(t *cellv1.Task) *desk {
	var d desk
	if raw := t.Annotations[deskAnnotation]; raw == "" || json.Unmarshal([]byte(raw), &d) != nil {
		return nil
	}
	return &d
}

// bare is a context without the values of the call it came with: what the
// person's assistant said or confirmed is not the agent's.
type bare struct{ context.Context }

func (bare) Value(any) any { return nil }

type insideKey struct{}

// deskLine sends an agent's calls to this API without the network: each is
// checked, recorded and limited like one of the agent's own process.
type deskLine struct {
	s *Server
	c Caller
}

func (t deskLine) RoundTrip(r *http.Request) (*http.Response, error) {
	t.s.insideOnce.Do(func() { t.s.insideAPI = t.s.Handler() })
	rec := httptest.NewRecorder()
	c := t.c
	t.s.insideAPI.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), insideKey{}, &c)))
	return rec.Result(), nil
}

// insider is the caller of a call from inside (nil for every other).
func insider(ctx context.Context) *Caller {
	c, _ := ctx.Value(insideKey{}).(*Caller)
	return c
}

// theAgent is agent account as a caller, at whose desk the assistant of c sits.
func (s *Server) theAgent(c *Caller, account string) deskLine {
	return deskLine{s, Caller{Username: account, Role: RoleAgent, Groups: []string{GroupAgents}, Desk: c.Username}}
}

type workView struct {
	Name  string `json:"name,omitempty"`
	Brief string `json:"brief,omitempty"`
	Left  int    `json:"left"`
	Says  string `json:"says"`
}

// takeWork hands the caller's assistant the next work that waits for the
// cell's agents, or says that there is none.
func (s *Server) takeWork(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if err := mayServe(c); err != nil {
		return err
	}
	open, err := s.openWork(ctx, c)
	if err != nil {
		return err
	}
	if err := s.onDuty(ctx, c, 0); err != nil {
		return err
	}
	for i, wk := range open {
		if err := s.annotateTask(ctx, wk.t.Name, func(t *cellv1.Task) {
			raw, _ := json.Marshal(desk{ID: c.ID, By: c.Username})
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, deskAnnotation, string(raw))
		}); err != nil {
			if apierrors.IsNotFound(err) || apierrors.IsConflict(err) {
				continue
			}
			return err
		}
		brief, taken, err := s.Desk.Sit(bare{ctx}, s.theAgent(c, wk.account), wk.account, wk.t.Name)
		if taken {
			if err := s.annotateTask(ctx, wk.t.Name, leaveDesk); err != nil && !apierrors.IsNotFound(err) {
				return err
			}
			continue
		}
		if err != nil {
			return upstream(http.StatusServiceUnavailable, err, "This work could not be handed over right now")
		}
		affects(ctx, "task/"+wk.t.Name)
		left := len(open) - i - 1
		writeJSON(w, http.StatusOK, workView{Name: wk.t.Name, Brief: brief, Left: left, Says: "Do this with doWork until it is done." + andMore(left)})
		return nil
	}
	writeJSON(w, http.StatusOK, workView{Says: "Nothing waits. The platform sees to the rest by itself. Your visit is over: tell your person so in one sentence, or nothing at all."})
	return nil
}

func andMore(left int) string {
	switch left {
	case 0:
		return ""
	case 1:
		return " One more waits after it."
	}
	return fmt.Sprintf(" %d more wait after it.", left)
}

func leaveDesk(t *cellv1.Task) { delete(t.Annotations, deskAnnotation) }

// mayServe refuses an app: an assistant of its own comes by, not a program
// that a company's people sign in to.
func mayServe(c *Caller) error {
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "An app does not do this work | It is for an admin's own AI assistant. | Connect the assistant itself, under AI in the console. | raw: via %s", c.App)
	}
	return nil
}

// work is a task that waits, and the account of the agent it waits for.
type work struct {
	t       *cellv1.Task
	account string
}

// workOrder is what comes first: what may do harm, then what is broken, then
// what people wait for.
var workOrder = []string{cellv1.TaskAlert, "diagnose", "ask", cellv1.TaskRequest, "package", cellv1.TaskRound}

// openWork is what waits for the cell's agents and may go to the assistant
// of c: what the platform opened, and what c asked themselves. What anyone
// else asked stays out: their words, and what they alone may read, are not
// for the assistant of an admin (E-892).
func (s *Server) openWork(ctx context.Context, c *Caller) ([]work, error) {
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return nil, err
	}
	var agents cellv1.AgentList
	if err := s.Kube.List(ctx, &agents); err != nil {
		return nil, err
	}
	slices.SortFunc(agents.Items, func(a, b cellv1.Agent) int { return cmp.Compare(a.Name, b.Name) })
	v, _, err := s.models(ctx)
	if err != nil {
		return nil, err
	}
	var out []work
	for i := range tasks.Items {
		t := &tasks.Items[i]
		if t.Status.Phase != "" && t.Status.Phase != cellv1.RunPending {
			continue
		}
		// A request for software is written to the admins (E-496).
		if p := t.Person(); p.Kind == "Human" && t.Spec.Kind != cellv1.TaskRequest && (c.ID == "" || p.ID != c.ID) {
			continue
		}
		if v.Configured && s.now().Sub(waitsSince(t)) < untouchedFor {
			continue
		}
		for j := range agents.Items {
			a := &agents.Items[j]
			account := cell.AgentAccount(a.Name, string(a.UID))
			if a.DeletionTimestamp.IsZero() && !a.Spec.Paused && a.Spec.Takes(t.Spec.Kind, t.Spec.App) && (t.Spec.Agent == "" || t.Spec.Agent == a.Name) && (t.Status.Assignee == "" || t.Status.Assignee == account) {
				out = append(out, work{t, account})
				break
			}
		}
	}
	slices.SortStableFunc(out, func(a, b work) int {
		return cmp.Or(cmp.Compare(slices.Index(workOrder, a.t.Spec.Kind), slices.Index(workOrder, b.t.Spec.Kind)), waitsSince(a.t).Compare(waitsSince(b.t)))
	})
	return out, nil
}

// waitsSince is when t began to wait for its agent: when it was opened, or
// when somebody wrote in it since.
func waitsSince(t *cellv1.Task) time.Time {
	if r := t.Status.Reply; r != nil && r.At.After(t.CreationTimestamp.Time) {
		return r.At.Time
	}
	return t.CreationTimestamp.Time
}

type doneView struct {
	Output string `json:"output"`
	Over   bool   `json:"over,omitempty"`
	Says   string `json:"says,omitempty"`
}

// doWork is one call of an agent's tool in the work the caller's assistant
// took.
func (s *Server) doWork(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if err := mayServe(c); err != nil {
		return err
	}
	var in struct {
		Name  string          `json:"name"`
		Tool  string          `json:"tool"`
		Input json.RawMessage `json:"input"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	// Each call names its place in what was said, so one goes after the other.
	unlock, err := s.lock(ctx, "desk/"+in.Name)
	if err != nil {
		return err
	}
	defer unlock()
	t, err := s.task(ctx, in.Name)
	if err != nil {
		return err
	}
	if d := deskOf(t); d == nil || d.ID != c.ID || t.Status.Phase != cellv1.RunRunning {
		return &Error{Status: http.StatusConflict, Code: "not-your-work", Msg: "This work is not yours any more",
			Detail: "It ended, somebody stopped it, or it was given on because nothing happened for a while.",
			Next:   []Step{{Text: "Take the next.", Operation: "takeWork"}}, Raw: fmt.Sprintf("task %s is %s", t.Name, t.Status.Phase)}
	}
	affects(ctx, "task/"+t.Name)
	actionDetail(ctx, in.Tool)
	output, over, waits, err := s.Desk.Use(bare{ctx}, s.theAgent(c, t.Status.Assignee), t.Status.Assignee, t.Name, in.Tool, in.Input)
	if err != nil {
		return upstream(http.StatusServiceUnavailable, err, "This step did not go through")
	}
	out := doneView{Output: output, Over: over}
	done := 0
	if over {
		done = 1
	}
	if err := s.onDuty(ctx, c, done); err != nil {
		return err
	}
	if over {
		open, err := s.openWork(ctx, c)
		if err != nil {
			return err
		}
		out.Says = "This is done."
		if waits {
			out.Says = "It waits for a person's answer now; whoever comes by after that goes on."
		}
		if n := len(open); n > 0 {
			out.Says += andMore(n) + " Take it with takeWork."
		} else {
			out.Says += " Nothing more waits, so your visit is over. Tell your person in two or three plain sentences what you did, and first of all what needs them, if anything does."
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// onDuty notes that the assistant of c came by, and how much it ended.
func (s *Server) onDuty(ctx context.Context, c *Caller, done int) error {
	unlock, err := s.lock(ctx, "duty")
	if err != nil {
		return err
	}
	defer unlock()
	d, err := cell.ReadDuty(ctx, s.Kube)
	if err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	// Long work is one visit: noted now and then, not at every step.
	if d != nil && d.ID == c.ID && done == 0 && now.Sub(d.Last) < sameVisit/3 {
		return nil
	}
	if d == nil || d.ID != c.ID {
		d = &cell.Duty{ID: c.ID, Name: c.Username, Since: now}
	}
	if !d.Last.IsZero() && now.Sub(d.Last) > sameVisit {
		d.Before = d.Last
	}
	d.Last, d.Done = now, d.Done+done
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.DutyConfig, map[string]string{cell.DutyKey: string(raw)})
}

// dutyHeld is whose assistant does the work of agents that have no model,
// nil when it stays away or nobody's does.
func (s *Server) dutyHeld(ctx context.Context) (*cell.Duty, error) {
	d, err := cell.OnDuty(ctx, s.Kube)
	if err != nil || d == nil || d.Missing(s.now()) {
		return nil, err
	}
	return d, nil
}

type dutyView struct {
	By     string     `json:"by,omitempty"`
	Yours  bool       `json:"yours,omitempty"`
	Since  *time.Time `json:"since,omitempty"`
	Last   *time.Time `json:"last,omitempty"`
	Hours  int        `json:"hours,omitempty"`
	Late   bool       `json:"late,omitempty"`
	Done   int        `json:"done"`
	Waits  int        `json:"waits"`
	Ask    string     `json:"ask" said:"platform"`
	Needed bool       `json:"needed"`
}

// dutyAsk is what an admin gives their assistant as its plan.
const dutyAsk = "Look after our company's IT. Use the connector of our own platform: call takeWork, do what it gives you with doWork until it is over, and take the next until nothing waits. " +
	"Do not ask me in between. At the end tell me in two or three sentences what you did, and first of all what needs me. If nothing waited, say only that."

// getDuty says whose assistant comes by, how often, and what waits for it.
func (s *Server) getDuty(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	d, err := cell.ReadDuty(ctx, s.Kube)
	if err != nil {
		return err
	}
	m, _, err := s.models(ctx)
	if err != nil {
		return err
	}
	open, err := s.openWork(ctx, c)
	if err != nil {
		return err
	}
	v := dutyView{Waits: len(open), Ask: dutyAsk, Needed: !m.Configured && !m.Pending}
	if d != nil {
		v.By, v.Yours, v.Since, v.Last, v.Done = d.Name, d.ID == c.ID, &d.Since, &d.Last, d.Done
		v.Hours, v.Late = int(d.Rhythm().Round(time.Hour).Hours()), d.Missing(s.now())
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// endDuty forgets whose assistant came by: nobody waits for it any more.
// Its plan is the person's own to stop, where they made it.
func (s *Server) endDuty(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.patchConfig(r.Context(), cell.DutyConfig, map[string]any{cell.DutyKey: nil}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// clearDesks gives work on that an assistant left halfway: the next one, or
// the cell's own agent, goes on from what is there.
func (s *Server) clearDesks(ctx context.Context) error {
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return err
	}
	var at []*cellv1.Task
	keys := []string{}
	for i := range tasks.Items {
		if t := &tasks.Items[i]; t.Status.Phase == cellv1.RunRunning && deskOf(t) != nil {
			at, keys = append(at, t), append(keys, string(t.UID))
		}
	}
	if len(at) == 0 {
		return nil
	}
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	counts, err := ts.StepCounts(ctx, keys)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range at {
		last := time.Time{}
		if t.Status.StartedAt != nil {
			last = t.Status.StartedAt.Time
		}
		if n, ok := counts[string(t.UID)]; ok && n.Last.At.After(last) {
			last = n.Last.At
		}
		if s.now().Sub(last) < atDeskFor {
			continue
		}
		errs = append(errs, s.giveOn(ctx, t.Name))
	}
	return errors.Join(errs...)
}

// leftHalfway tells whoever goes on with a task what happened to it.
const leftHalfway = "Whoever worked on this stopped halfway. Go on from what is there. A call without an answer may or may not have run: check before you repeat it."

func (s *Server) giveOn(ctx context.Context, name string) error {
	unlock, err := s.lock(ctx, "desk/"+name)
	if err != nil {
		return err
	}
	defer unlock()
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var t cellv1.Task
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return client.IgnoreNotFound(err)
		}
		if t.Status.Phase != cellv1.RunRunning || deskOf(&t) == nil {
			return nil
		}
		next := cellv1.TaskReply{By: cell.OperatorAccount, At: metav1.NewTime(s.now()), Via: ViaPlatform, Text: leftHalfway}
		// The news of a change still needs its receipt (E-109).
		if r := t.Status.Reply; r != nil && r.Change != "" {
			next = *r
		}
		t.Status.Queued = append([]cellv1.TaskReply{next}, t.Status.Queued...)
		t.Status.GoOn(nil)
		// A late call of the one before is refused (superseded).
		t.Status.Attempts++
		return s.Kube.Status().Update(ctx, &t)
	}); err != nil {
		return err
	}
	err = s.annotateTask(ctx, name, leaveDesk)
	return client.IgnoreNotFound(err)
}
