package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// todoView is something only a person can do for an agent's task (E-461).
type todoView struct {
	Task      string     `json:"task"`
	ID        int32      `json:"id"`
	App       string     `json:"app"`
	Agent     string     `json:"agent"`
	Title     string     `json:"title"`
	Why       string     `json:"why" said:"mixed"`
	Who       string     `json:"who"`
	Steps     []string   `json:"steps"`
	Page      string     `json:"page,omitempty"`
	State     string     `json:"state"`
	Note      string     `json:"note,omitempty" said:"mixed"`
	By        string     `json:"by,omitempty"`
	At        *time.Time `json:"at,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	CheckAt   *time.Time `json:"checkAt,omitempty"`
}

func viewTodo(t *cellv1.Task, d cellv1.TaskTodo) todoView {
	agent, _, _ := cell.AgentOf(t.Status.Assignee)
	return todoView{Task: t.Name, ID: d.ID, App: t.Spec.App, Agent: agent, Title: d.Title, Why: d.Why, Who: d.Who, Steps: d.Steps, Page: d.Page,
		State: d.State, Note: d.Note, By: d.By, At: timePtr(d.At), CreatedAt: d.CreatedAt.Time, CheckAt: timePtr(d.CheckAt)}
}

func viewTodos(t *cellv1.Task) []todoView {
	out := make([]todoView, len(t.Status.Todos))
	for i, d := range t.Status.Todos {
		out[i] = viewTodo(t, d)
	}
	return out
}

// listTodos are the to-dos that wait, or all of them, newest first: for the
// console's Home, an app that shows them and a person's assistant. A
// private task's are its requester's alone (E-236); an agent sees those of
// the tasks it works on, in a task about one app only that app's.
func (s *Server) listTodos(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var list cellv1.TaskList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	q, out := r.URL.Query(), []todoView{}
	for i := range list.Items {
		t := &list.Items[i]
		if c.Role == RoleAgent && t.Status.Assignee != c.Username ||
			t.IsPrivate() && (c.Role == RoleAgent && t.Name != taskOf(r.Context()).Name || onlyRequester(r.Context(), c, t) != nil) {
			continue
		}
		if app := cmp.Or(taskOf(r.Context()).only(), q.Get("app")); app != "" && t.Spec.App != app {
			continue
		}
		for _, d := range t.Status.Todos {
			if d.Waits() || q.Get("all") == "true" {
				v := viewTodo(t, d)
				if c.Role == RoleAgent || c.Via != "" {
					v.Why = saidThen(v.Why, v.CreatedAt)
				}
				out = append(out, v)
			}
		}
	}
	slices.SortFunc(out, func(a, b todoView) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(a.Task, b.Task), cmp.Compare(a.ID, b.ID))
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

type todoRequest struct {
	Title        string   `json:"title"`
	Why          string   `json:"why"`
	Who          string   `json:"who"`
	Steps        []string `json:"steps"`
	Page         string   `json:"page"`
	CheckInHours int32    `json:"checkInHours"`
}

// maxOpenTodos keeps one task from filling a person's Home.
const maxOpenTodos = 3

// todoPage is a page of the console or its guide, with at most the item it
// shows: no address outside the cell.
var todoPage = regexp.MustCompile(`^/(apps|machines|backups|changes|knowledge|organization|guide)(/[A-Za-z0-9][A-Za-z0-9._-]*)?$`)

func checkWait(hours int32) (time.Duration, error) {
	if hours < 0 || hours > 30*24 {
		return 0, errorf(http.StatusBadRequest, "checkInHours is 1 to 720, or left out")
	}
	return time.Duration(hours) * time.Hour, nil
}

// createTodo leaves the person something only they can do, in the agent's
// own task (E-461). The task goes on to its answer; the platform wakes it
// when the person did it, or after a while to see for itself.
func (s *Server) createTodo(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "an agent leaves a to-do in its task")
	}
	var req todoRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	wait, err := checkWait(req.CheckInHours)
	if err != nil {
		return err
	}
	if req.Page != "" && !todoPage.MatchString(req.Page) {
		return errorf(http.StatusBadRequest, "page is a path of the console, such as /organization or /guide/mail-domain, never an address outside the cell")
	}
	if strings.ContainsAny(req.Title, "\r\n") {
		return errorf(http.StatusBadRequest, "title is one line")
	}
	var d cellv1.TaskTodo
	t, err := s.changeTask(r.Context(), taskOf(r.Context()).Name, func(t *cellv1.Task) error {
		open := 0
		for _, x := range t.Status.Todos {
			if !x.Waits() {
				continue
			}
			if strings.EqualFold(x.Title, req.Title) {
				return errorf(http.StatusConflict, "to-do %d says that already: report on it with checkTodo", x.ID)
			}
			open++
		}
		if open >= maxOpenTodos {
			return errorf(http.StatusConflict, "%d to-dos of this task wait already: put what belongs together into one, or end with your answer", open)
		}
		now := s.now()
		d = cellv1.TaskTodo{ID: 1, Title: req.Title, Why: req.Why, Who: req.Who, Steps: req.Steps, Page: req.Page, State: cellv1.TodoOpen, CreatedAt: metav1.NewTime(now)}
		d.CheckNext(now, wait)
		if n := len(t.Status.Todos); n > 0 {
			d.ID = t.Status.Todos[n-1].ID + 1
		}
		if len(t.Status.Todos) >= cellv1.MaxTodos {
			i := slices.IndexFunc(t.Status.Todos, func(x cellv1.TaskTodo) bool { return !x.Waits() })
			t.Status.Todos = slices.Delete(t.Status.Todos, i, i+1)
		}
		t.Status.Todos = append(t.Status.Todos, d)
		return nil
	})
	if err != nil {
		return err
	}
	affects(r.Context(), fmt.Sprintf("todo/%s.%d", t.Name, d.ID))
	writeJSON(w, http.StatusCreated, viewTodo(t, d))
	return nil
}

// checkTodo is what the agent's check of a to-do of its task showed: done
// closes it, otherwise it waits for the person again with what is missing.
func (s *Server) checkTodo(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "the agent checks a to-do of its task; a person answers it (answerTodo)")
	}
	var req struct {
		Done         bool   `json:"done"`
		Note         string `json:"note"`
		CheckInHours int32  `json:"checkInHours"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	wait, err := checkWait(req.CheckInHours)
	if err != nil {
		return err
	}
	if strings.TrimSpace(req.Note) == "" {
		return errorf(http.StatusBadRequest, "note says what your check showed")
	}
	return s.oneTodo(w, r, taskOf(r.Context()).Name, func(_ *cellv1.Task, d *cellv1.TaskTodo) error {
		now := metav1.NewTime(s.now())
		d.Note, d.By, d.At = req.Note, agentOf(r.Context()).Name, &now
		if req.Done {
			d.State, d.CheckAt = cellv1.TodoClosed, nil
			return nil
		}
		d.State = cellv1.TodoOpen
		d.CheckNext(now.Time, wait)
		return nil
	})
}

// answerTodo is a person's word on a to-do: they did it, and the agent
// checks and goes on with the task, or they will not, and it goes on
// without. While the agent works the word waits for its next model call,
// and while it asks, for the person's answer.
func (s *Server) answerTodo(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Outcome string `json:"outcome"`
		Reason  string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Outcome != cellv1.TodoDone && req.Outcome != cellv1.TodoDeclined {
		return errorf(http.StatusBadRequest, "outcome is done or declined")
	}
	reason := strings.TrimSpace(req.Reason)
	if len([]rune(reason)) > 400 {
		return errorf(http.StatusBadRequest, "This is too long | A few sentences are the most. | Make it shorter. | raw: at most 400 characters")
	}
	name := r.PathValue("name")
	release, err := s.claim(r.Context(), name)
	if err != nil {
		return err
	}
	defer release()
	return s.oneTodo(w, r, name, func(t *cellv1.Task, d *cellv1.TaskTodo) error {
		if err := onlyRequester(r.Context(), c, t); err != nil {
			return err
		}
		now := metav1.NewTime(s.now())
		d.State, d.Note, d.By, d.At, d.CheckAt = req.Outcome, reason, c.Username, &now, nil
		text := fmt.Sprintf("%s says to-do %d is done: %s. Check with your tools whether it is, report it with checkTodo, then go on with the task.", c.Username, d.ID, d.Title)
		if req.Outcome == cellv1.TodoDeclined {
			text = fmt.Sprintf("%s will not do to-do %d: %s. It is off the list. Go on without it, and say in your answer what that means.", c.Username, d.ID, d.Title)
		}
		heard, err := s.tell(r.Context(), t, c, text, reason)
		if !heard && err == nil && req.Outcome == cellv1.TodoDone {
			// Nobody is left to check it: the person's word counts.
			d.State = cellv1.TodoClosed
		}
		return err
	})
}

// theySay starts the person's own words in a message the platform writes
// for them: a task marked private drops what follows (E-236).
const theySay = " They say: "

// tell gives the agent of t the platform's word on what c decided, with
// c's reason: an ended task goes on with it, and any other hears it before
// its agent's next model call. heard is false when no agent is left to.
func (s *Server) tell(ctx context.Context, t *cellv1.Task, c *Caller, text, reason string) (heard bool, err error) {
	why, err := cell.CannotGoOn(ctx, s.Kube, t)
	if err != nil || why != "" || t.Status.Stopped != nil {
		return false, err
	}
	if reason != "" {
		text += theySay + reason
	}
	reply := cellv1.TaskReply{By: c.Username, ByID: c.ID, Via: cellv1.ViaPlatform, At: metav1.NewTime(s.now()), Text: text}
	switch t.Status.Phase {
	case cellv1.RunSucceeded, cellv1.RunFailed:
		t.Status.GoOn(&reply)
	default:
		if len(t.Status.Queued) >= cellv1.MaxQueued {
			return false, errorf(http.StatusConflict, "The agent has a lot to read already | %d messages wait for it. | Try again in a minute. | raw: %s", cellv1.MaxQueued, t.Name)
		}
		t.Status.Queued = append(t.Status.Queued, reply)
	}
	return true, nil
}

// oneTodo changes the waiting to-do the request names in task name, and
// answers with it.
func (s *Server) oneTodo(w http.ResponseWriter, r *http.Request, name string, change func(*cellv1.Task, *cellv1.TaskTodo) error) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil {
		return errorf(http.StatusBadRequest, "a to-do is named by its number")
	}
	var d *cellv1.TaskTodo
	t, err := s.changeTask(r.Context(), name, func(t *cellv1.Task) error {
		i := slices.IndexFunc(t.Status.Todos, func(x cellv1.TaskTodo) bool { return int64(x.ID) == id })
		if i < 0 {
			return errorf(http.StatusNotFound, "This to-do is not there any more | It was settled meanwhile. | Load the page again. | raw: task %s, to-do %d", name, id)
		}
		if d = &t.Status.Todos[i]; !d.Waits() {
			return errorf(http.StatusConflict, "This is off the list already | Someone was faster. | Nothing to do here. | raw: to-do %d is %s", id, d.State)
		}
		return change(t, d)
	})
	if err != nil {
		return err
	}
	affects(r.Context(), fmt.Sprintf("todo/%s.%d", name, id), "task/"+name)
	writeJSON(w, http.StatusOK, viewTodo(t, *d))
	return nil
}

// changeTask changes the status of task name, again on a conflict.
func (s *Server) changeTask(ctx context.Context, name string, change func(*cellv1.Task) error) (*cellv1.Task, error) {
	var t *cellv1.Task
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(ctx, name); err != nil {
			return err
		}
		if err := change(t); err != nil {
			return err
		}
		err = s.Kube.Status().Update(ctx, t)
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	})
	return t, err
}
