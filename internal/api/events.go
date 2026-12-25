package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// event is one line of the event stream.
type event struct {
	Type    string `json:"type"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	App     string `json:"app,omitempty"`
	Phase   string `json:"phase,omitempty"`
	Message string `json:"message,omitempty" said:"platform"`
}

func toEvent(e watch.Event) (event, bool) {
	ev := event{Type: string(e.Type)}
	switch o := e.Object.(type) {
	case *cellv1.App:
		ev.Kind, ev.Name, ev.App, ev.Phase = "App", o.Name, o.Name, string(o.Status.Phase)
		for _, c := range o.Status.Conditions {
			if c.Type == "Ready" {
				ev.Message = c.Message
			}
		}
	case *cellv1.ChangeRequest:
		ev.Kind, ev.Name, ev.App, ev.Phase, ev.Message = "ChangeRequest", o.Name, o.Spec.App, string(o.Status.Phase), o.Status.Message
	case *cellv1.Backup:
		ev.Kind, ev.Name, ev.App, ev.Phase, ev.Message = "Backup", o.Name, o.Spec.App, string(o.Status.Phase), o.Status.Message
	case *cellv1.Restore:
		ev.Kind, ev.Name, ev.App, ev.Phase, ev.Message = "Restore", o.Name, o.Spec.App, string(o.Status.Phase), o.Status.Message
	case *cellv1.Task:
		// Only that the task moved: what it holds is read with the rights
		// to read it (GET /v0/tasks/{name}).
		ev.Kind, ev.Name, ev.App, ev.Phase = "Task", o.Name, o.Spec.App, string(o.Status.Phase)
		if ev.Phase == "" {
			ev.Phase = string(cellv1.RunPending)
		}
	case *cellv1.Request:
		// What it says is read with the rights to read it.
		ev.Kind, ev.Name, ev.Phase = "Request", o.Name, o.Status.State
	default:
		return ev, false
	}
	return ev, true
}

// workplaceMoved is the event that tells a person that what they see at their
// workplace may have moved (E-1135): the apps they may open, or one of their
// requests. It names none, so it is for everybody who works here.
func workplaceMoved(what string) event {
	return event{Type: string(watch.Modified), Kind: "Workplace", Name: what}
}

// What a person's workplace holds: listMyApps and listMyRequests.
const (
	theirApps     = "apps"
	theirRequests = "requests"
)

// faceOf is what listMyApps answers from an app's status, and which of its
// settings the sign-in knows: an app whose face stays the same moved nothing
// for the people who open it.
func faceOf(a *cellv1.App) string {
	return fmt.Sprint(a.Status.ObservedGeneration, a.Status.URL, isDown(a), a.DeletionTimestamp.IsZero())
}

// grown tells this pod's event streams that a task's transcript grew, or that
// a person's access did, which changes no Kubernetes object: every API pod
// hears it (Heard, E-620).
type grown struct {
	mu   sync.Mutex
	subs map[chan string]struct{}
}

func (g *grown) subscribe() (<-chan string, func()) {
	ch := make(chan string, 16)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.subs == nil {
		g.subs = map[chan string]struct{}{}
	}
	g.subs[ch] = struct{}{}
	return ch, func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.subs, ch)
	}
}

// drop ends every stream: words may have gone missing.
func (g *grown) drop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for ch := range g.subs {
		close(ch)
	}
	g.subs = nil
}

// send never blocks: a stream that is behind misses the signal, and the
// task's next step or its end moves it again.
func (g *grown) send(task string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for ch := range g.subs {
		select {
		case ch <- task:
		default:
		}
	}
}

// events streams changes of apps, changes, backups, restores and tasks as
// server-sent events until the client goes away. A task's event says only
// that it moved (its phase, a step, its transcript). People who are no
// admins get only those of their own conversations (E-892) and no message
// (forViewer); without a role nothing else but that their workplace moved
// (E-1135). An agent gets only the tasks it may see
// (agentSees), read with its Agent as it is at each event: it learns of
// new work at once instead of polling.
func (s *Server) events(w http.ResponseWriter, r *http.Request, c *Caller) error {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("streaming not supported")
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	agent := agentOf(ctx) != nil
	if !agent {
		// A person's login is checked again when the client reconnects;
		// an agent's is at each event (sees).
		var end context.CancelFunc
		ctx, end = context.WithDeadline(ctx, followEnd(c))
		defer end()
	}
	st := &eventStream{Server: s, c: c, agent: agent, out: make(chan event), end: cancel, faces: map[string]string{}}
	if !agent {
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return err
		}
		for i := range apps.Items {
			st.faces[apps.Items[i].Name] = faceOf(&apps.Items[i])
		}
	}
	for _, list := range st.lists() {
		wi, err := s.Kube.Watch(ctx, list)
		if err != nil {
			return err
		}
		go st.follow(ctx, wi)
	}
	// People who read tasks hear of a transcript that grew, so a task page
	// shows what the agent said and what its tools answered as it happens.
	if !agent {
		grew, done := s.grown.subscribe()
		defer done()
		go st.followGrown(ctx, grew)
		reach, done := s.reach.subscribe()
		defer done()
		go st.followReach(ctx, reach)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	lang := saidIn(w, saysIn(w))
	w.WriteHeader(http.StatusOK)
	flusher.Flush() // clients wait for the headers before the first event
	bw := bufio.NewWriter(w)
	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-keepalive.C:
			_, _ = bw.WriteString(": keepalive\n\n")
		case ev := <-st.out:
			data, _ := json.Marshal(say.Answer(lang, ev))
			_, _ = fmt.Fprintf(bw, "event: %s\ndata: %s\n\n", strings.ToLower(ev.Kind), data)
		}
		if err := bw.Flush(); err != nil {
			return nil // client gone
		}
		flusher.Flush()
	}
}

// eventStream is one client that listens.
type eventStream struct {
	*Server
	c     *Caller
	agent bool
	out   chan event
	// end ends the stream; the client connects again and reads anew.
	end context.CancelFunc
	// faces are the apps as the person last heard of them (faceOf); only
	// the one goroutine that follows the apps uses them.
	faces map[string]string
}

// lists are the kinds the caller hears of, the apps and requests of everyone
// for what they tell of the caller's workplace.
func (st *eventStream) lists() []client.ObjectList {
	lists := []client.ObjectList{&cellv1.TaskList{}}
	if st.agent {
		return lists
	}
	lists = append(lists, &cellv1.AppList{}, &cellv1.RequestList{})
	if rank[st.c.Role] >= rank[RoleViewer] {
		lists = append(lists, &cellv1.ChangeRequestList{}, &cellv1.BackupList{}, &cellv1.RestoreList{})
	}
	return lists
}

// sees tells whether the caller may see the event; an agent that is gone or
// replaced ends the stream.
func (st *eventStream) sees(ctx context.Context, o any) bool {
	t, isTask := o.(*cellv1.Task)
	if !isTask {
		if _, asked := o.(*cellv1.Request); asked {
			return st.c.Role == RoleAdmin
		}
		return rank[st.c.Role] >= rank[RoleViewer]
	}
	if !st.agent {
		return seesTask(st.c, t)
	}
	actx, err := st.withAgent(ctx, st.c)
	if err != nil {
		st.end()
		return false
	}
	return agentSees(actx, st.c, t)
}

// moves is what of the caller's workplace e may have moved, "" for nothing.
// ponytail: whoever's page is open reads their apps again when one moved,
// also people who may not open it; ask mayUse here once hundreds are.
func (st *eventStream) moves(e watch.Event) string {
	if st.agent {
		return ""
	}
	switch o := e.Object.(type) {
	case *cellv1.App:
		face := faceOf(o)
		if e.Type == watch.Deleted {
			face = ""
		}
		// Added is also one that moved a moment before the stream opened.
		if was := st.faces[o.Name]; was != face || e.Type == watch.Added {
			st.faces[o.Name] = face
			return theirApps
		}
	case *cellv1.Request:
		if o.Spec.Person.ID != "" && o.Spec.Person.ID == st.c.ID {
			return theirRequests
		}
	}
	return ""
}

// tell gives the client what happened, when it is for them, and what it moved
// at their workplace; false once the stream ended.
func (st *eventStream) tell(ctx context.Context, e watch.Event) bool {
	if ev, ok := toEvent(e); ok && st.sees(ctx, e.Object) {
		if forViewer(st.c) {
			ev.Message = "" // see forViewer
		}
		if !st.send(ctx, ev) {
			return false
		}
	}
	what := st.moves(e)
	return what == "" || st.send(ctx, workplaceMoved(what))
}

func (st *eventStream) send(ctx context.Context, ev event) bool {
	select {
	case st.out <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}

func (st *eventStream) follow(ctx context.Context, wi watch.Interface) {
	defer wi.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-wi.ResultChan():
			if !ok {
				st.end() // a watch ended: end the stream, the client reconnects
				return
			}
			if !st.tell(ctx, e) {
				return
			}
		}
	}
}

func (st *eventStream) followGrown(ctx context.Context, grew <-chan string) {
	for {
		select {
		case <-ctx.Done():
			return
		case name, ok := <-grew:
			if !ok {
				st.end() // words may be lost: the client reconnects and reads again
				return
			}
			var t cellv1.Task
			if err := st.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
				if client.IgnoreNotFound(err) == nil {
					continue // gone: its watch says so
				}
				// The signal would be lost: end the stream, the client
				// reconnects and reads the task again.
				st.log().Warn("event stream: task unread", "task", name, "error", err)
				st.end()
				return
			}
			if !st.tell(ctx, watch.Event{Type: watch.Modified, Object: &t}) {
				return
			}
		}
	}
}

// followReach hears whose access somebody changed in the identity, which no
// Kubernetes object tells of (reached).
func (st *eventStream) followReach(ctx context.Context, moved <-chan string) {
	for {
		select {
		case <-ctx.Done():
			return
		case name, ok := <-moved:
			if !ok {
				st.end()
				return
			}
			if (name == "" || name == st.c.Username) && !st.send(ctx, workplaceMoved(theirApps)) {
				return
			}
		}
	}
}
