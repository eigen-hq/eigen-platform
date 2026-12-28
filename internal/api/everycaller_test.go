package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What of the marked cell somebody reads, by the word behind "MARK".
const (
	// titles are what the technical roles read of every app: its title, why
	// it was backed up and changed.
	titles = "backupbensdiary backuphr hrtitle owntitle reasonbensdiary reasonhr"
	// bens is what is ben's alone; his name also reads who gets something he
	// shares (E-1135).
	bens = "benmail benname benstaskanswer benstaskinput benstaskitem benstaskpromise benstaskrating benstaskresult benstaskstep benstasktodo " +
		"ctxbodycheck ctxbodyhrgroup ctxbodyonlyben ctxcheck ctxhrgroup ctxonlyben " +
		"hrtitle msgbensdiary noteperson outputbensdiary owntitle patchbensdiary reasonbensdiary reqwhat"
	// theWork is what the operations open to assistants and apps show an
	// admin: tasks, changes and installs, and what apps are set to.
	theWork = "adminstaskanswer adminstaskinput adminstaskitem adminstaskstep adminstasktodo cellstaskanswer cellstaskinput cellstaskitem cellstaskstep cellstasktodo " +
		"benname deploy export hrenv msgbensdiary msghr outputbensdiary outputhr ownenv " + titles
	// admins is what an admin reads: everything that is not private to a
	// person, and no knowledge that is not shared with them.
	admins = theWork + " adminstaskpromise cellstaskpromise alertreason benmail command noteagent noteapp notecell program reqwhat"
	// secrets are the passwords in settings and changes: for an admin in
	// person, never for a model.
	secrets = " hrsecret patchbensdiary patchhr"
	results = " adminstaskresult cellstaskresult"
	ratings = " adminstaskrating cellstaskrating"
	// theAgents is what the runtime of the cell's agents reads to do its
	// work, also of private tasks: its own bookkeeping, none of it a tool.
	theAgents = "adminstaskanswer adminstaskinput adminstaskitem adminstaskresult adminstaskstep adminstasktodo " +
		"benstaskanswer benstaskinput benstaskitem benstaskresult benstaskstep benstasktodo " +
		"cellstaskanswer cellstaskinput cellstaskitem cellstaskresult cellstaskstep cellstasktodo " +
		"alertreason benmail benname command deploy hrenv msgbensdiary msghr outputbensdiary outputhr ownenv program reqwhat " + titles
)

// What goes through for somebody, by the operation.
const (
	// open answers anybody, and says only that a code or key is not one.
	open = "joinDevice registerAssistant reportDevice"
	// own is what everybody who works here changes: things of their own.
	own   = open + " callAgent createBreach createContextEntry createMyRequest disconnectMyTool endMySessions setMyPreferences signOutAssistants"
	staff = own + " createDeviceCode createMyData removeMyAssistant"
	// bensOwn is what ben alone changes of the marked things.
	bensOwn = " answerMyRequest connectContextEntries deleteContextEntry disconnectContextEntries findMyDevice forgetMyNote loseMyDevice rateAnswer rejectChange " +
		"releasePromise removeApp removeMyDevice removeRating replyTask stopTask updateContextEntry withdrawMyRequest"
)

// everyCaller is who asks, which of the marked words they read and which
// changing operations go through for them on the marked things; "*" where
// the rules on what waits for a person decide (E-690), not the role.
var everyCaller = []struct{ name, who, reads, changes string }{
	{"nobody", "", "", open},
	{"a made-up token", "nonsense", "", open},
	{"a computer's key", "devkey", "", open},
	{"a guest", "guest:lena", "", open + " createMyData endMySessions setMyPreferences"},
	{"staff without a role", "none", "hrtitle", staff},
	{"their own assistant", "staffs-assistant", "hrtitle", own},
	{"staff of the group HR", "colleague", "benname ctxbodyhrgroup ctxhrgroup hrtitle", staff},
	{"ben himself", "ben", bens, staff + bensOwn},
	{"a viewer", "viewer", titles, staff},
	{"an auditor", "auditor", titles + " alertreason benmail benname command program", staff},
	{"who looks after Sales", "manager:Sales", titles, staff},
	{"who looks after HR", "manager:HR", titles + " benname ctxbodyhrgroup ctxhrgroup", staff},
	{"support that looks", "support:looks", titles, open},
	{"support that fixes", "support:fixes", titles, open + " createBackup restartApp restoreApp"},
	{"an app for staff", "member-app:notes", "", open},
	{"an app for an admin", "app:notes", "", open},
	{"an app that may ask all an app can, for staff", "member-app:hr", "hrtitle", open + " createBreach createMyRequest"},
	{"an app that may ask all an app can, for an admin", "app:hr", theWork + results + " adminstaskrating", open + " cancelDeploy createBreach createMyRequest createTask createUser replyTask"},
	{"the cell's agent for staff", "talk: nones-talk", "hrtitle", ""},
	{"the cell's agent for an admin", "talk: talk", admins + " adminstaskrating", "*"},
	{"the cell's agent for the cell", "talk: cells-round", admins + results, "*"},
	{"the agents' runtime", "agent", theAgents, "*"},
	{"an admin's own assistant", "assistant", admins + results + ratings, "*"},
	{"an admin", "admin", admins + results + ratings + secrets, "*"},
}

var marked = regexp.MustCompile(`MARK([A-Za-z0-9]+)`)

// TestEveryCallerReadsOnlyWhatIsForThem asks every operation that reads, as
// everyCaller, for each thing its path and its filters can name.
func TestEveryCallerReadsOnlyWhatIsForThem(t *testing.T) {
	t.Parallel()
	m := newMatrix(t)
	filters := map[string][]string{"app": {"hr", "bensdiary"}, "for": {"MARK", "ben"}, "q": {"MARK"}, "contains": {"MARK"}, "name": {"ben"}, "all": {"true"}, "waits": {"true"}}
	read := map[string]map[string][]string{}
	for op := range theOperations(t) {
		// Three never end; what operations there are is no secret.
		if op.Method != http.MethodGet || op.ID == "events" || op.ID == "streamTask" || op.ID == "streamMyTalk" || op.ID == "findOperation" {
			continue
		}
		queries := []map[string]string{nil}
		q, _ := op.takes["query"].(map[string]any)
		takes, _ := q["properties"].(map[string]any)
		for name := range takes {
			for _, v := range filters[name] {
				queries = append(queries, map[string]string{name: v})
			}
		}
		for _, path := range m.everyPath(op) {
			for _, query := range queries {
				for _, c := range everyCaller {
					_, text := m.send(c.who, op, path, query, nil)
					note(read, c.name, text, op.ID)
				}
			}
		}
	}
	for _, c := range everyCaller {
		same(t, c.name, "reads", strings.Fields(c.reads), read[c.name])
	}
	// The stream of a conversation ends only with it, for who may follow it.
	for _, c := range everyCaller {
		if c.who == "ben" || c.who == "agent" || strings.HasPrefix(c.who, "talk: ") {
			continue
		}
		stream := &callable{operation: operation{ID: "streamTask"}, Method: http.MethodGet, Path: "/v0/tasks/{name}/stream"}
		if code, text := m.send(c.who, stream, map[string]string{"name": "bens-task"}, nil, nil); code < 400 {
			t.Errorf("%s follows ben's private conversation: %d %s", c.name, code, text)
		}
	}
}

// TestEveryCallerChangesOnlyWhatIsTheirs calls every operation that changes
// something, as everyone below an admin, on each thing its path can name.
func TestEveryCallerChangesOnlyWhatIsTheirs(t *testing.T) {
	t.Parallel()
	m := newMatrix(t)
	read, went := map[string]map[string][]string{}, map[string]map[string][]string{}
	for op := range theOperations(t) {
		// Two are the way to the others, each of which is checked there again.
		if op.Method == http.MethodGet || op.ID == "callOperation" || op.ID == "serveTools" {
			continue
		}
		for _, path := range m.everyPath(op) {
			for _, body := range m.bodies(op, path) {
				for _, c := range everyCaller {
					if c.changes == "*" {
						continue
					}
					code, text := m.send(c.who, op, path, nil, body)
					note(read, c.name, text, op.ID)
					// For an agent 202 is a plan that waits for its person.
					if code == 0 || code >= 300 || code == http.StatusAccepted && strings.HasPrefix(c.who, "talk: ") {
						continue
					}
					if went[c.name] == nil {
						went[c.name] = map[string][]string{}
					}
					went[c.name][op.ID] = append(went[c.name][op.ID], strings.Join(slices.Sorted(maps.Values(path)), " "))
					m = newMatrix(t)
				}
			}
		}
	}
	for _, c := range everyCaller {
		if c.changes == "*" {
			continue
		}
		same(t, c.name, "gets through", strings.Fields(c.changes), went[c.name])
		for word, ops := range read[c.name] {
			// What ben did himself is in his own package (E-1261), and nowhere else.
			if c.who == "ben" && word == "action" && slices.Equal(slices.Compact(slices.Sorted(slices.Values(ops))), []string{"createMyData"}) {
				continue
			}
			if !slices.Contains(strings.Fields(c.reads), word) {
				t.Errorf("%s reads %s in the answer of %s", c.name, word, strings.Join(ops, ", "))
			}
		}
	}
}

// note keeps which marked words of text who read, and where.
func note(read map[string]map[string][]string, who, text, op string) {
	for _, w := range marked.FindAllStringSubmatch(text, -1) {
		if read[who] == nil {
			read[who] = map[string][]string{}
		}
		if !slices.Contains(read[who][w[1]], op) {
			read[who][w[1]] = append(read[who][w[1]], op)
		}
	}
}

// same reports what is more than wanted, and what is less: a table that no
// longer says who may do what is worth nothing.
func same(t *testing.T, who, does string, want []string, got map[string][]string) {
	t.Helper()
	for _, w := range slices.Sorted(maps.Keys(got)) {
		if !slices.Contains(want, w) {
			t.Errorf("%s %s %s (%s), which nobody meant", who, does, w, strings.Join(got[w], ", "))
		}
	}
	for _, w := range want {
		if got[w] == nil {
			t.Errorf("%s no longer %s %s: is the table right?", who, does, w)
		}
	}
}

// theOperations are the contract's operations in a fixed order.
func theOperations(t *testing.T) func(func(*callable) bool) {
	t.Helper()
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	return func(yield func(*callable) bool) {
		for _, id := range slices.Sorted(maps.Keys(ops)) {
			if !yield(ops[id]) {
				return
			}
		}
	}
}

// matrix asks the API as anybody, for anything.
type matrix struct {
	*harness
	ids map[string]string
}

func newMatrix(t *testing.T) *matrix {
	t.Helper()
	h, ids := markedHarness(t)
	auth := h.server.Authenticate
	h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
		staff := func(name, via string, groups ...string) *Caller {
			return &Caller{Username: name, ID: "uid-" + name, Role: RoleOf(groups), Groups: groups, Via: via}
		}
		switch token {
		case "ben":
			return staff("ben", "", "HR"), nil
		case "colleague":
			return staff("colleague", "", "HR"), nil
		case "staffs-assistant":
			return staff("none-user", ViaAssistant), nil
		}
		c, err := auth(ctx, token)
		if c != nil && c.ID == "" {
			c.ID = "uid-" + c.Username
		}
		return c, err
	}
	return &matrix{harness: h, ids: ids}
}

// everyPath names everything of the cell that op's path can name.
func (m *matrix) everyPath(op *callable) []map[string]string {
	named := map[string][]string{
		"apps": {"notes", "bensdiary", "hr"}, "tasks": {"bens-task", "admins-task", "cells-task", "talk"}, "changes": {"bensdiary-c1", "hr-c1"},
		"users": {"ben", "admin-user"}, "groups": {"HR"}, "backups": {"bensdiary-b1", "hr-b1"}, "deploys": {"dep1"}, "devices": {"dev1"}, "me/devices": {"dev1"},
		"me/requests": {"req1"}, "requests": {"req1"}, "exports": {"cell.test-20261119"}, "alerts": {"alert1"}, "quarantine": {"find1"},
		"context": {m.ids["ctx-onlyben"], m.ids["ctx-hrgroup"], m.ids["ctx-check"]}, "agents": {"ops"}, "actions": {"1"}, "updates": {"hr", "bensdiary"}, "catalog": {"notes"},
		"me/notes": {m.ids["note-person"], m.ids["note-app"], m.ids["note-cell"]}, "notes": {m.ids["note-person"], m.ids["note-app"], m.ids["note-cell"]},
		"me/promises": {m.ids["promise-bens-task"], m.ids["promise-admins-task"]}, "promises": {m.ids["promise-bens-task"], m.ids["promise-admins-task"]},
	}
	all := []map[string]string{{}}
	for _, at := range pathName.FindAllStringSubmatchIndex(op.Path, -1) {
		name, before := op.Path[at[2]:at[3]], strings.Trim(strings.TrimPrefix(op.Path[:at[0]], "/v0/"), "/")
		vals := named[before]
		switch {
		case strings.HasSuffix(before, "attachments"):
			vals = []string{"att-bens-task", "att-admins-task", "att-cells-task"}
		case strings.HasSuffix(before, "links"):
			vals = named["context"]
		case strings.HasPrefix(before, "agents/{name}/tasks"):
			vals = named["tasks"]
		}
		if vals == nil {
			vals = []string{"1"}
		}
		var next []map[string]string
		for _, had := range all {
			for _, v := range vals {
				with := maps.Clone(had)
				with[name] = v
				next = append(next, with)
			}
		}
		all = next
	}
	return all
}

var pathName = regexp.MustCompile(`\{(\w+)\}`)

// send calls op as who and answers the status and the text of the answer.
// "talk: <task>" is the cell's agent in that task, which calls the operation
// as the person it works for.
func (m *matrix) send(who string, op *callable, path, query map[string]string, body any) (int, string) {
	m.t.Helper()
	at := pathName.ReplaceAllStringFunc(op.Path, func(p string) string { return path[strings.Trim(p, "{}")] })
	method, token, task := op.Method, who, m.agentTask
	if name, ok := strings.CutPrefix(who, "talk: "); ok {
		in := map[string]any{"path": path, "confirmed": true}
		if query != nil {
			in["query"] = query
		}
		if body != nil {
			in["body"] = body
		}
		method, at, query, body, token, task = "POST", "/v0/operations/"+op.ID, nil, in, "agent", name
	}
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			q.Set(k, v)
		}
		at += "?" + q.Encode()
	}
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	ctx, stop := context.WithTimeout(m.t.Context(), 5*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, method, m.srv.URL+at, bytes.NewReader(raw))
	if err != nil {
		m.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if token == "agent" {
		req.Header.Set(TaskHeader, task)
		req.Header.Set(AttemptHeader, m.attempt)
	}
	resp, err := m.srv.Client().Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	// What is packed is read too.
	if z, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		var text strings.Builder
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				m.t.Fatal(err)
			}
			_, err = io.Copy(&text, r)
			_ = r.Close()
			if err != nil {
				m.t.Fatal(err)
			}
		}
		return resp.StatusCode, text.String()
	}
	return resp.StatusCode, string(data)
}

// bodies are what an operation takes: the contract's own example, or what
// would work for the one it belongs to.
func (m *matrix) bodies(op *callable, path map[string]string) []any {
	switch op.ID {
	case "createTask":
		return []any{map[string]any{"kind": "ask", "input": "Hello", "app": "hr"}, map[string]any{"kind": "ask", "input": "Hello", "app": "bensdiary"},
			map[string]any{"kind": "ask", "input": "Hello", "attachments": []string{"att-bens-task"}}, map[string]any{"kind": "diagnose", "app": "hr"}, map[string]any{"kind": "round"}}
	case "callAppApi":
		return []any{map[string]any{"method": "GET", "path": "/"}, map[string]any{"method": "DELETE", "path": "/all"}}
	case "createContextEntry":
		return []any{map[string]any{"title": "x", "body": "y", "readers": []string{"*"}}}
	case "updateContextEntry":
		return []any{map[string]any{"title": "x", "body": "y", "readers": []string{"*"}, "updatedAt": m.ids["at-"+path["id"]]}}
	case "answerMyRequest":
		return []any{map[string]any{"text": "Yes"}}
	case "createMyRequest":
		return []any{map[string]any{"kind": "share", "app": "bensdiary", "for": "everyone", "what": "x"}, map[string]any{"kind": "access", "app": "bensdiary", "for": "me", "what": "x"},
			map[string]any{"kind": "access", "app": "hr", "for": "me", "what": "x"}}
	case "snoozeInbox":
		return []any{map[string]any{"item": "change:hr-c1"}, map[string]any{"item": "change:bensdiary-c1"}, map[string]any{"item": "task:bens-task"}, map[string]any{"item": "alert:alert1"}}
	case "askAgent":
		return []any{map[string]any{"text": "Hello"}, map[string]any{"text": "Hello", "taskId": "bens-task"}, map[string]any{"text": "Hello", "taskId": "admins-task"}}
	case "queryAppData":
		return []any{map[string]any{"place": "x"}}
	case "rateAnswer":
		return []any{map[string]any{"rating": "up"}}
	}
	return []any{sampleCall(op, "hr")["body"]}
}

// markedHarness is a cell where everything of ben (staff), of the group HR
// and of the admins carries a word of its own, starting with "MARK": who
// reads the word has read the thing. It answers the ids that count up.
func markedHarness(t *testing.T) (*harness, map[string]string) {
	t.Helper()
	h := noFenceHarness(t, "")
	ctx := context.Background()
	mem := h.server.Transcripts.(*store.Memory)
	now := h.server.now()
	at := metav1.NewTime(now)
	ids := map[string]string{}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Name: "MARKbenname", Email: "MARKbenmail@ben.example", Active: true, Groups: []string{"HR"}}
	for _, u := range []string{"none-user", "viewer-user", "auditor-user", "manager-user", "colleague"} {
		ident.users[u] = keycloak.User{UID: "uid-" + u, Username: u, Name: u, Active: true}
	}
	ident.users["lena"] = keycloak.User{UID: "uid-lena", Username: "lena", Name: "Lena", Active: true, Groups: []string{GroupGuests}}
	ident.groups["HR"] = []string{"ben"}
	h.server.SupportGate.Store(true)
	for who, level := range map[string]string{"looks": SupportLook, "fixes": SupportFix} {
		ident.users[who] = keycloak.User{Username: who, UID: "uid-" + who, Name: who, Active: true, Groups: []string{GroupSupport}, Support: &keycloak.SupportGrant{Level: level, Since: now, Until: now.Add(time.Hour), By: "admin-user", Reason: "help"}}
	}
	for name, by := range map[string]cellv1.Requester{"nones-talk": {Kind: "Human", Name: "none-user", ID: "uid-none-user"}, "cells-round": {Kind: "Operator", Name: "operator"}} {
		talk := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at, Annotations: map[string]string{assistantAnnotation: "false"}},
			Spec: cellv1.TaskSpec{Kind: "ask", Input: "Look around", Requester: by}, Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, StartedAt: &at}}
		if by.Kind == "Human" {
			talk.Status.For = RoleNone
		}
		must(h.kube.Create(ctx, talk))
	}
	ident.groups["Sales"] = []string{"manager-user"}

	ben := cellv1.Requester{Kind: "Human", Name: "ben", ID: "uid-ben"}
	adm := cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	for name, by := range map[string]cellv1.Requester{"bens-task": ben, "admins-task": adm, "cells-task": {Kind: "Operator", Name: "operator"}} {
		w := "MARK" + strings.ReplaceAll(name, "-", "")
		must(h.kube.Create(ctx, &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, UID: "", CreationTimestamp: at, Annotations: map[string]string{assistantAnnotation: "false"}},
			Spec: cellv1.TaskSpec{Kind: "ask", Input: w + "input", Requester: by},
			Status: cellv1.TaskStatus{Phase: cellv1.RunWaitingForInput, Assignee: opsAccount, Private: name == "bens-task", Result: w + "result", Answer: &cellv1.TaskAnswer{Summary: w + "answer"}, StartedAt: &at,
				Said: []string{w + "said"}, Todos: []cellv1.TaskTodo{{ID: 1, State: "open", Title: w + "todo"}}}}))
		uid := "uid-" + name
		must(mem.Append(ctx, uid, 0, []json.RawMessage{json.RawMessage(`{"role":"user","content":"` + w + `item"}`), json.RawMessage(`{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Hello"}]}`)}))
		_, _, err := mem.AddStep(ctx, uid, store.Step{At: now, Call: w + "step"}, 100, false)
		must(err)
		must(mem.PutAttachment(ctx, store.Attachment{ID: "att-" + name, Task: uid, Uploader: by.ID, Name: w + "file.txt", MediaType: "text/plain", Size: 5, At: now}, []byte(w+"filedata"), 1<<30))
		must(mem.Rate(ctx, store.Rating{Task: uid, Seq: 0, PersonID: by.ID, Person: by.Name, Comment: w + "rating", At: now}))
		must(mem.RecordUsage(ctx, store.Usage{Task: uid, Agent: "ops", Model: "m", Tokens: store.Tokens{Input: 1000, Output: 1000}, Requester: by.Name, At: now}))
		p, err := mem.AddPromise(ctx, store.Promise{Task: name, Agent: "ops", Person: by.Name, PersonID: by.ID, What: w + "promise", Due: now.Add(time.Hour), At: now, State: "open", Private: true})
		must(err)
		ids["promise-"+name] = fmt.Sprint(p.ID)
	}
	for _, sc := range []store.Scope{{Kind: "person", Name: "uid-ben"}, {Kind: "app", Name: "hr"}, {Kind: "cell"}, {Kind: "agent", Name: "ops"}} {
		n, err := mem.AddNote(ctx, store.Note{Scope: sc, Kind: "fact", Text: "MARKnote" + sc.Kind, WriterKind: "agent", Writer: "ops", Task: "bens-task", CreatedAt: now})
		must(err)
		ids["note-"+sc.Kind] = fmt.Sprint(n.ID)
	}
	for w, readers := range map[string][]string{"onlyben": nil, "hrgroup": {"group:HR"}, "check": {store.AppReader("hr")}} {
		e, err := mem.AddContextEntry(ctx, store.ContextEntry{Title: "MARKctx" + w, Body: "MARKctxbody" + w, Owner: "ben", OwnerID: "uid-ben", Readers: readers, CreatedAt: now, UpdatedAt: now})
		must(err)
		ids["ctx-"+w] = fmt.Sprint(e.ID)
		ids["at-"+ids["ctx-"+w]] = e.UpdatedAt.Format(time.RFC3339Nano)
	}
	must(mem.AddDeviceCode(ctx, "CODE1", "uid-ben", "ben", now.Add(time.Hour)))
	mem.DeviceClock(func() time.Time { return now })
	_, err := mem.JoinDevice(ctx, "CODE1", "dev1", "MARKhost", "devkey")
	must(err)
	_, err = mem.SeenDevice(ctx, "devkey", &device.Report{})
	must(err)

	diary := installed("bensdiary", "proxy")
	diary.Spec.Title, diary.Spec.Owner = "MARKowntitle", "ben"
	diary.Spec.Source.Image.Env = []corev1.EnvVar{{Name: "A", Value: "MARKownenv"}}
	hr := installed("hr", "oidc")
	hr.Spec.Title, hr.Spec.Access.Groups = "MARKhrtitle", []string{"HR"}
	for op := range theOperations(t) {
		if forApps(op.operation) {
			hr.Spec.Access.PlatformAPI = append(hr.Spec.Access.PlatformAPI, op.ID)
		}
	}
	hr.Spec.Source.Image.Env = []corev1.EnvVar{{Name: "DB_PASSWORD", Value: "MARKhrsecret"}, {Name: "COLOR", Value: "MARKhrenv"}}
	for _, a := range []*cellv1.App{diary, hr} {
		must(h.kube.Create(ctx, a))
		must(h.kube.Create(ctx, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: a.Name + "-b1", CreationTimestamp: at}, Spec: cellv1.BackupSpec{App: a.Name, Reason: "MARKbackup" + a.Name}, Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted}}))
		by := ben
		must(h.kube.Create(ctx, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: a.Name + "-c1", CreationTimestamp: at}, Spec: cellv1.ChangeRequestSpec{App: a.Name, Action: "update", Risk: "low", Reason: "MARKreason" + a.Name, Requester: by, Task: "bens-task",
			Patch: &apiextensionsv1.JSON{Raw: []byte(`{"source":{"image":{"env":[{"name":"DB_PASSWORD","value":"MARKpatch` + a.Name + `"}]}}}`)}, Approval: cellv1.Approval{Required: true}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval, Message: "MARKmsg" + a.Name, Output: "MARKoutput" + a.Name}}))
	}
	must(h.kube.Create(ctx, &cellv1.Request{ObjectMeta: metav1.ObjectMeta{Name: "req1", CreationTimestamp: at}, Spec: cellv1.RequestSpec{Kind: "app", Person: ben, What: "MARKreqwhat", For: "me"}, Status: cellv1.RequestStatus{State: "sent", ChangedAt: metav1.NewMicroTime(now)}}))
	must(h.kube.Create(ctx, &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: "exp1", CreationTimestamp: at}, Spec: cellv1.ExportSpec{Folder: "cell.test-20261119", Reason: "MARKexport", By: "admin-user"}}))
	must(h.kube.Create(ctx, &cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "alert1", CreationTimestamp: at}, Spec: cellv1.AlertSpec{App: "bensdiary", AppUID: "uid-bensdiary", Rule: "shell", Program: "MARKprogram", Command: "MARKcommand"}, Status: cellv1.AlertStatus{Count: 1, FirstAt: &at, LastAt: &at, Reason: "MARKalertreason", Verdict: "unsure"}}))
	must(h.kube.Create(ctx, &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "dep1", CreationTimestamp: at}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://git.example/MARKdeploy"}, Requester: ben}}))
	_, err = mem.RecordAction(ctx, store.Action{Key: "k1", ActorKind: "person", Actor: "ben", Action: "getApp", Targets: []string{"app/hr"}, Detail: "MARKaction", Outcome: store.Succeeded, StartedAt: now, EndedAt: &now, Task: "bens-task"})
	must(err)
	_, err = mem.Hold(ctx, store.Quarantined{ID: "find1", App: "hr", State: "held", At: now, Last: now, Times: 1, ScanFind: cell.ScanFind{Kind: "file", Path: "MARKfind.exe", User: "MARKfinduser", Files: []cell.ScannedFile{}}}, bytes.NewReader([]byte("MARKfindcontent")), 1<<30)
	must(err)
	must(h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-channel-ops"}, Data: map[string][]byte{"url": []byte("https://hooks.example/MARKchannel"), "token": []byte("MARKtoken")}}))
	return h, ids
}
