package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// asRequester are the agent calls a person who is no admin makes through
// their task although their role does not reach the route: a child task works
// for the same person and is checked the same way (E-165).
var asRequester = map[string]bool{
	"POST /v0/agents/{name}/messages": true, "GET /v0/agents/{name}/tasks/{id}": true,
	// A promise is made to that person and wakes their own task (E-555).
	"POST /v0/promises": true,
	// What does not work for them goes to the company's IT, and a human
	// comes in when they want one (E-892).
	"POST /v0/problems": true, "POST /v0/tasks/{name}/handover": true,
}

// requesterOf is the account of the person a task works for, as the
// identity knows it now: nil for a task the operator opened or a person's
// account that is gone, locked or another one of the same name (E-227).
func (s *Server) requesterOf(ctx context.Context, r cellv1.Requester) (*keycloak.User, error) {
	if r.Kind != "Human" || r.ID == "" {
		return nil, nil
	}
	u, err := s.Identity.Account(ctx, r.ID)
	if err != nil {
		return nil, identityError(err)
	}
	if u == nil || !u.Active {
		return nil, nil
	}
	return u, nil
}

// forRequester narrows an agent's call in a task to what the person the
// task works for may do (E-234): the call needs their role too, and what it
// reads it reads as they would (Caller.For). An admin's task and the
// operator's keep the agent's rights; a person's task whose account is no
// longer active, or who lost the role it ran under, gets nothing: what it
// read stays in its conversation. u is that person's account (requesterOf).
func forRequester(c *Caller, rt route, task taskRef, u *keycloak.User) (*Caller, error) {
	if task.Requester.Kind != "Human" {
		return c, nil
	}
	if err := stillActive(u, task.Name, task.Requester, task.For); err != nil {
		return nil, err
	}
	role := RoleOf(u.Groups)
	// Nor does a role gained since widen it: the model check holds the
	// task to the role it ran under.
	if task.For != "" {
		role = task.For
	}
	if role == RoleAdmin {
		return c, nil
	}
	call := rt.method + " " + rt.path
	if task.Kind == cellv1.TaskRequest {
		// Anyone may ask for software; what the agent calls for it is bound
		// by cellv1.RequestCalls (E-496).
		return c, nil
	}
	if rank[role] < rank[rt.role] && !granted[role][call] && !asRequester[call] {
		return nil, errorf(http.StatusForbidden, "task %s works for %s, whose role (%s) may not call %s: an admin can", task.Name, u.Username, role, call)
	}
	narrow := *c
	narrow.For = role
	return &narrow, nil
}

// stillFor refuses a model call of a running task whose person's account is
// no longer active or lost the role the task ran under: its conversation
// holds what that role read (E-234). Model calls go to the gateway, not
// through the API: the agent asks here before each one.
func (s *Server) stillFor(ctx context.Context, name string) error {
	t, err := s.task(ctx, name)
	if err != nil || t.Person().Kind != "Human" {
		return err
	}
	_, err = s.activeRequester(ctx, t.Name, t.Person(), ranUnder(t))
	return err
}

// activeRequester is the account of the person task works for; it refuses
// one that is no longer active or lost ran, the role the task ran under
// (E-234).
func (s *Server) activeRequester(ctx context.Context, task string, r cellv1.Requester, ran string) (*keycloak.User, error) {
	u, err := s.requesterOf(ctx, r)
	if err != nil {
		return nil, err
	}
	return u, stillActive(u, task, r, ran)
}

// stillActive refuses for activeRequester, u being r's account.
func stillActive(u *keycloak.User, task string, r cellv1.Requester, ran string) error {
	switch {
	case u == nil:
		return errorf(http.StatusForbidden, "Nothing runs for %[2]s any more | The account is locked or gone. | An admin can open it again under Team. | raw: task %[1]s", task, r.Name)
	case rank[RoleOf(u.Groups)] < rank[ran]:
		return errorf(http.StatusForbidden, "%[2]s may not do this any more | The account has fewer rights than when the task started. | An admin can change that under Team. | raw: task %[1]s, role %[3]s", task, u.Username, ran)
	}
	return nil
}

// capped are the groups a task reads the index as: none above the role it
// ran under, which a role gained since does not widen (E-234).
func capped(groups []string, role string) []string {
	if role == "" {
		return groups
	}
	return slices.DeleteFunc(slices.Clone(groups), func(g string) bool { return rank[RoleOf([]string{g})] > rank[role] })
}

// asker is the person task works for, as the role it ran under: one gained
// since does not widen what it reads (E-234).
func (s *Server) asker(ctx context.Context, task taskRef) (*Caller, error) {
	u, err := s.activeRequester(ctx, task.Name, task.Requester, task.For)
	if err != nil {
		return nil, err
	}
	return &Caller{ID: u.UID, Username: u.Username, Groups: capped(u.Groups, task.For), Role: cmp.Or(task.For, RoleOf(u.Groups))}, nil
}

// ranUnder is the role a person's task ran under. One that ran before the
// role was recorded ran for an admin: only admins open tasks (E-141). A
// child not yet run keeps its parent's: its input may hold what the parent
// read.
func ranUnder(t *cellv1.Task) string {
	switch {
	case t.Status.For != "":
		return t.Status.For
	case t.Status.StartedAt != nil:
		return RoleAdmin
	}
	return t.Annotations[forAnnotation]
}

// forAnnotation holds the role a child's parent ran under (E-234).
var forAnnotation = cellv1.GroupVersion.Group + "/for"

// carriesOut are the agent calls that take what a task read past the person
// it works for: a note other tasks read, an outside tool, a remote agent,
// the web's search words and addresses (E-236). An app's tools run with
// that person's own login and stay open.
var carriesOut = map[string]bool{
	"POST /v0/notes": true, "PUT /v0/notes/{id}": true, "DELETE /v0/notes/{id}": true,
	"POST /v0/mcp-servers/{name}/tools/{tool}": true, "POST /v0/remote-agents/{name}/messages": true,
	"GET /v0/web/search": true, "GET /v0/web/page": true,
	// A handover mails what the task found to others (E-556); a problem report
	// puts the agent's words before admins and the agent set on it the same
	// way, so from a private conversation both wait for the person's own words
	// (E-236). reportProblem is handover's sibling (E-892).
	"POST /v0/tasks/{name}/handover": true, "POST /v0/problems": true,
}

// outWithYes are those that wait for the person's yes instead, who sees
// there what would go out (E-203).
var outWithYes = map[string]bool{"callMCPTool": true}

// readPrivately tells whether task name read what only its person reads
// (E-236), as it is now.
func (s *Server) readPrivately(ctx context.Context, name string) (bool, error) {
	t, err := s.task(ctx, name)
	if err != nil {
		return false, err
	}
	return t.IsPrivate(), nil
}

// tellsOthers are the operations that put an agent's words before other
// people: from a private task they wait until its person saw them (E-236).
var tellsOthers = map[string]bool{
	"createContextEntry": true, "updateContextEntry": true, "createMyRequest": true, "answerMyRequest": true, "replyTask": true,
}

// privateEntry is an entry neither everyone nor the admins read, or one
// its app checks per person (E-241): an agent reads it only for the person
// its task works for (E-236).
func privateEntry(e store.ContextEntry) bool {
	return slices.Contains(e.Readers, store.ReadersCheck) ||
		!slices.Contains(e.Readers, store.ReadersAll) && !slices.Contains(e.Readers, store.Group(GroupAdmins))
}

// readPrivate marks the caller's task when what it read holds a private
// entry (E-236).
func (s *Server) readPrivate(ctx context.Context, c *Caller, es []store.ContextEntry) error {
	if task := taskOf(ctx); c.Role == RoleAgent && !task.Private && slices.ContainsFunc(es, privateEntry) {
		return s.taint(ctx, task.Name)
	}
	return nil
}

// taint marks task name private, and the tasks above it first: each reads
// the answer of the one it asked for, and a task marked has its parents
// marked (E-236). Messages other people queued for it before are dropped:
// they would reach the agent after it read what they may not.
func (s *Server) taint(ctx context.Context, name string) error {
	var t cellv1.Task
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); apierrors.IsNotFound(err) {
		return nil
	} else if err != nil || t.Status.Private {
		return err
	}
	if p := t.Spec.Parent; p != "" {
		if err := s.taint(ctx, p); err != nil {
			return err
		}
	}
	// Not between a transcript post's read of the task and its write: what
	// the mark drops does not go in after it; nor between the list and the
	// create of a child it asks for, which takes the mark (newChild).
	unlockAsking, err := s.lock(ctx, lockAsking)
	if err != nil {
		return err
	}
	defer unlockAsking()
	unlockAppending, err := s.lockTask(ctx, name)
	if err != nil {
		return err
	}
	defer unlockAppending()
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return err
		}
		t.Status.Private = true
		othersWords(&t)
		t.Status.Queued = slices.DeleteFunc(t.Status.Queued, func(r cellv1.TaskReply) bool { return others(&t, r) })
		// So does one the next run has yet to read; one a run took up
		// just before stays out of its transcript (dropped).
		switch r := t.Status.Reply; {
		case t.Status.Phase != cellv1.RunPending || r == nil || !others(&t, *r):
		case r.ByID == "":
			// The operator's news of another's rejection: the reason
			// stays on the change, the news goes on.
			if head, _, ok := strings.Cut(r.Text, "): "); ok {
				r.Text = head + ")."
			}
			r.Via = ViaPlatform
		default:
			t.Status.Reply = &cellv1.TaskReply{By: r.By, At: r.At, Via: ViaPlatform, Text: fmt.Sprintf("A message from %s was dropped: this task read what only %s reads.", r.By, t.Person().Name)}
		}
		return s.Kube.Status().Update(ctx, &t)
	})
}

// othersWords takes out of t what someone else than its person wrote into
// the platform's messages and next to their decisions: the decision stays,
// the words go.
func othersWords(t *cellv1.Task) {
	me := t.Person()
	for _, r := range append([]*cellv1.TaskReply{t.Status.Reply}, pointers(t.Status.Queued)...) {
		if r != nil && r.Via == ViaPlatform && r.ByID != "" && r.ByID != me.ID {
			r.Text, _, _ = strings.Cut(r.Text, theySay)
		}
	}
	for _, d := range pointers(t.Status.Todos) {
		if (d.State == cellv1.TodoDone || d.State == cellv1.TodoDeclined) && d.By != me.Name {
			d.Note = ""
		}
	}
}

func pointers[T any](list []T) []*T {
	out := make([]*T, len(list))
	for i := range list {
		out[i] = &list[i]
	}
	return out
}

// hidesWords tells whether what staff and outsiders wrote (a request, who
// sent a held file) stays hidden from who calls: an app, and an agent the
// platform set to work, which those words could steer. An admin's own
// assistant and conversation read it as they do (E-880), and the
// conversation is theirs alone from then on.
func (s *Server) hidesWords(ctx context.Context, c *Caller) (bool, error) {
	task := taskOf(ctx)
	if task.Name == "" || !task.theirHands() {
		return c.Role == RoleAgent || c.Via == ViaApp || task.Name != "", nil
	}
	return false, s.taint(ctx, task.Name)
}

// ViaPlatform marks a reply the platform writes for a person (E-236).
const ViaPlatform = cellv1.ViaPlatform

// openedAnnotation says through what a person opened a task: an outside
// agent goes on in a private one it opened for them, in no other (E-880).
var openedAnnotation = cellv1.GroupVersion.Group + "/opened"

// others tells whether r is a message to task t from another person, or an
// outside agent holding its person's token: a private task drops it (E-236).
func others(t *cellv1.Task, r cellv1.TaskReply) bool {
	return r.Change == "" && r.Via != ViaPlatform && (r.ByID != t.Person().ID || r.Via == ViaA2A && t.Annotations[openedAnnotation] != ViaA2A) && !strings.HasPrefix(r.By, cell.AgentPrefix)
}

// staysHere refuses what would take what a conversation read past its
// person, unless they ask for exactly that (E-880).
func staysHere(person string) error {
	return &Error{Status: http.StatusForbidden, Code: "stays-here", Msg: "This stays in the conversation until " + person + " says otherwise",
		Detail: "The conversation read what only " + person + " reads, and this would take it further: to the web, an outside tool or agent, a note or another person.",
		Next:   []Step{{Text: "If they asked for exactly this, call it again with their words as askedFor: words that say where it goes, not only what they want to know. If not, go on without it, or ask them once whether you should."}}}
}

var (
	// asksWeb, asksNote and asksPeople are the words that ask for the web, for
	// a note other tasks read, and for another person (E-950).
	asksWeb    = regexp.MustCompile(` (?:web|website\p{L}*|webseite\p{L}*|internet\p{L}*|online|google\p{L}*|browse|recherch\p{L}*|nachschlag\p{L}*|look\p{L}* (?:\p{L}+ ){0,4}up|https?) `)
	asksNote   = regexp.MustCompile(` (?:note|remember|memori\p{L}*|write (?:\p{L}+ ){0,4}down|notiz|notier\p{L}*|merk\p{L}*|vermerk\p{L}*|aufschreib\p{L}*|schreib\p{L}* (?:\p{L}+ ){0,4}auf) `)
	dropsNote  = regexp.MustCompile(` (?:notes?|notiz\p{L}*|forget|vergiss|vergessen) `)
	asksPeople = regexp.MustCompile(` (?:admins?|administrator\p{L}*|support|human|mensch\p{L}*|colleagues?|kolleg\p{L}*|escalate|(?:pass|hand|handing|passing) (?:\p{L}+ ){0,4}(?:on|over)|(?:the|our|my|die|der|unsere\p{L}*) it|weiter(?:geb|gib|leit|reich)\p{L}*|(?:gib|geb\p{L}*|leit\p{L}*|reich\p{L}*) (?:\p{L}+ ){0,4}weiter|übergib|übergeb\p{L}*) `)
)

// letsOut tells whether the request asks for the way out that operation op
// of r takes. What a conversation read privately leaves it only there: a
// request to sum up one's notes is none to mail them to someone.
func (q request) letsOut(op string, r *http.Request) bool {
	words := spoken(q.Words)
	switch op {
	case "webSearch", "readWebPage":
		return asksWeb.MatchString(words)
	case "createNote", "updateNote":
		return asksNote.MatchString(words)
	case "deleteNote":
		return dropsNote.MatchString(words)
	case "handOver", "reportProblem":
		return asksPeople.MatchString(words)
	}
	// An outside agent or tool, by its name.
	return q.names(r.PathValue("name"))
}

// stillOpen refuses what an agent's call sends out of its task once a call
// it made in parallel marked the task (E-236): checked right before it goes.
func (s *Server) stillOpen(ctx context.Context) error {
	task := taskOf(ctx)
	if agentOf(ctx) == nil || task.Name == "" {
		return nil
	}
	t, err := s.task(ctx, task.Name)
	if err != nil {
		return err
	}
	if t.IsPrivate() && !task.Out {
		return staysHere(t.Person().Name)
	}
	return nil
}

// onlyRequester refuses a reply to a private task from anyone but the
// person it works for, and from an outside agent holding their token; the
// agent that asked for a child task still answers its question (E-236).
func onlyRequester(ctx context.Context, c *Caller, t *cellv1.Task) error {
	if !t.IsPrivate() || c.ID != "" && c.ID == t.Person().ID && (c.Via != ViaA2A || t.Annotations[openedAnnotation] == ViaA2A) || c.Role == RoleAgent && t.Spec.Parent != "" && taskOf(ctx).Name == t.Spec.Parent {
		return nil
	}
	return errorf(http.StatusForbidden, "Only %[2]s can answer here | The task read what nobody else may see. | Start a task of your own. | raw: task %[1]s", t.Name, t.Person().Name)
}
