package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// sample is a value a schema of the contract takes: what it requires, and
// for optional fields nothing.
func sample(schema map[string]any) any {
	if e, ok := schema["enum"].([]any); ok && len(e) > 0 {
		return e[0]
	}
	for _, of := range []string{"oneOf", "anyOf", "allOf"} {
		if l, ok := schema[of].([]any); ok && len(l) > 0 {
			first, _ := l[0].(map[string]any)
			return sample(first)
		}
	}
	switch schema["type"] {
	case "object":
		out := map[string]any{}
		props, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, r := range required {
			name, _ := r.(string)
			p, _ := props[name].(map[string]any)
			out[name] = sample(p)
		}
		return out
	case "array":
		items, _ := schema["items"].(map[string]any)
		if n, _ := schema["minItems"].(int); n > 0 || items["type"] == "string" {
			return []any{sample(items)}
		}
		return []any{}
	case "boolean":
		return true
	case "integer", "number":
		return 1
	}
	return "notes"
}

// sampleCall is a call of op a person could make: about the things of
// noFenceHarness.
func sampleCall(op *callable, app string) map[string]any {
	in := map[string]any{"path": map[string]any{}, "confirmed": true}
	path, _ := op.takes["path"].(map[string]any)
	props, _ := path["properties"].(map[string]any)
	for name := range props {
		v := "x"
		switch before, _, _ := strings.Cut(op.Path, "/{"+name+"}"); before {
		case "/v0/apps":
			v = app
		case "/v0/users":
			v = "ben"
		case "/v0/groups":
			v = "Sales"
		case "/v0/tasks":
			v = "other"
		case "/v0/changes":
			v = "waits"
		}
		in["path"].(map[string]any)[name] = v
	}
	if q, _ := op.takes["query"].(map[string]any); q != nil {
		in["query"] = sample(q)
	}
	if op.file {
		in["file"] = map[string]any{"name": "a.txt", "text": "hello"}
	} else if b, _ := op.takes["body"].(map[string]any); b != nil {
		body, _ := sample(b).(map[string]any)
		for name := range body {
			if op.credentialField(name) {
				delete(body, name)
				for _, e := range op.enter {
					if e == name {
						in["enter"] = append(asList(in["enter"]), e)
					} else if strings.HasPrefix(e, name+".") {
						in["enter"] = append(asList(in["enter"]), name+".key")
					}
				}
			}
		}
		if _, ok := body["app"]; ok {
			body["app"] = app
		}
		in["body"] = body
	}
	return in
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// answerOf calls operation id as token does, past the checks against the
// contract; a stream that never ends counts as an answer.
func (h *harness) answerOf(id, token string, in map[string]any) (int, map[string]any) {
	h.t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		h.t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	req, _ := http.NewRequestWithContext(ctx, "POST", h.srv.URL+"/v0/operations/"+id, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	return h.answers(req, token)
}

func (h *harness) answers(req *http.Request, token string) (int, map[string]any) {
	req.Header.Set("Authorization", "Bearer "+token)
	if token == "agent" {
		req.Header.Set(TaskHeader, h.agentTask)
		req.Header.Set(AttemptHeader, h.attempt)
	}
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		return 0, map[string]any{"error": err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

// directly calls operation op on its own route as token does, as agents call
// the tools they have of their own.
func (h *harness) directly(op *callable, token string, in map[string]any) (int, map[string]any) {
	h.t.Helper()
	var p planOperation
	raw, err := json.Marshal(in)
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	if err != nil {
		h.t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	inner, err := op.request(ctx, p)
	if err != nil {
		h.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, op.Method, h.srv.URL+inner.URL.RequestURI(), inner.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header = inner.Header
	return h.answers(req, token)
}

func noFenceHarness(t *testing.T, how string) *harness {
	h := yesHarness(t)
	ctx := context.Background()
	mem := h.server.Transcripts.(*store.Memory)
	h.server.Notes, h.server.Promises, h.server.Breaches, h.server.Devices, h.server.Actions, h.server.ContextIndex, h.server.Usage, h.server.Lookups, h.server.Traffic, h.server.Finds = mem, mem, mem, mem, mem, mem, mem, mem, mem, mem
	other := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "other"}, Spec: cellv1.TaskSpec{Kind: "ask", Input: "Is Notes well?", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, Assignee: opsAccount}}
	waits := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "restart", Risk: "low", Reason: "stuck",
		Requester: cellv1.Requester{Kind: "Agent", Name: opsAccount}, Approval: cellv1.Approval{Required: true}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
	conf := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.test", "address": "203.0.113.7"}}
	for _, o := range []client.Object{other, waits, conf} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	h.server.Identity.(*fakeIdentity).users["admin-user"] = keycloak.User{UID: "uid-admin-user", Username: "admin-user", Name: "Admin", Groups: []string{GroupAdmins}, Active: true}
	h.server.Identity.(*fakeIdentity).groups["Sales"] = []string{"ben"}
	if how == "outside" {
		var talk cellv1.Task
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "talk"}, &talk); err != nil {
			t.Fatal(err)
		}
		talk.Annotations[openedAnnotation] = "claude"
		if err := h.kube.Update(ctx, &talk); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// Whatever an admin may do, the AI does for them (E-880): every operation,
// about a company's app and their own assistant, through the agent in the
// console, their own assistant (MCP) and an agent a program outside gave
// the task to (A2A), with callOperation and with the agents' own tools
// ("tool"), which go to the route itself. None of them is refused where the
// person is not.
func TestNoFence(t *testing.T) {
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range slices.Sorted(maps.Keys(ops)) {
		op := ops[id]
		rt, err := (&Server{}).routeFor(op)
		if err != nil || rt.role == "" || op.Closed != "" || id == "findOperation" || id == "callOperation" {
			continue
		}
		apps := []string{"notes"}
		if strings.HasPrefix(op.Path, "/v0/apps/{name}") {
			apps = append(apps, "assistant-admin")
		}
		for _, app := range apps {
			t.Run(id+" "+app, func(t *testing.T) {
				t.Parallel()
				in := sampleCall(op, app)
				code, body := noFenceHarness(t, "").answerOf(id, "admin", in)
				ways := []string{"assistant", "agent", "outside"}
				if slices.ContainsFunc([]string{"talks", "notes", "routines", "files", "skills", "screen", "work", "browser"}, func(at string) bool { return strings.HasPrefix(op.Path, "/v0/me/assistant/"+at) }) {
					// Others read the tasks of the cell's agents, and nobody else
					// reads what a person says to their own assistant, nor what
					// it keeps for them, laid ready or has on its screen (E-1603, E-1615, E-1617, E-1652).
					ways = ways[:1]
				}
				if op.Agent {
					ways = append(ways, "tool")
				}
				for _, way := range ways {
					token := way
					if way == "outside" || way == "tool" {
						token = "agent"
					}
					call := noFenceHarness(t, way)
					got, answer := 0, map[string]any(nil)
					if way == "tool" {
						got, answer = call.directly(op, token, in)
					} else {
						got, answer = call.answerOf(id, token, in)
					}
					if answer["code"] == "theirs-to-decide" || id == "handOver" {
						continue // only when the person asks for it: TestAgentApprovesOnlyWhatWasAsked, TestOwnAssistantInWords
					}
					if got == 0 || code == 0 || got == 403 && code != 403 || got >= 500 && code < 500 || got >= 400 && code < 400 {
						t.Errorf("%s of %s: %s gets %d %v | %v, a person %d %v", id, app, way, got, answer["error"], answer["detail"], code, body["error"])
					}
				}
			})
		}
	}
}

// A person renames and removes their own assistant in words, and brings
// someone into another conversation of theirs (E-880).
func TestOwnAssistantInWords(t *testing.T) {
	h := noFenceHarness(t, "")
	var talk cellv1.Task
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
		t.Fatal(err)
	}
	talk.Spec.Input = "Rename my assistant to Ada. Then bring another admin into the conversation other. Then remove my assistant with its memory."
	if err := h.kube.Update(t.Context(), &talk); err != nil {
		t.Fatal(err)
	}
	// A note keeps the wish and changes nothing.
	if code, body := h.do("POST", "/v0/notes", "agent", map[string]any{"text": "The person calls their assistant Ada.", "person": true}); code != 409 || field(body, "code") != "not-by-note" {
		t.Errorf("a note instead of the name: %d %v", code, body)
	}
	h.asked = "Rename my assistant to Ada."
	if code, body := h.do("POST", "/v0/operations/updateMyAssistant", "agent", map[string]any{"body": map[string]any{"name": "Ada"}}); code != 200 {
		t.Errorf("rename: %d %v", code, body)
	}
	// The assistant itself, told by mail, changes it the same way (E-946).
	if code, body := h.do("POST", "/v0/operations/updateMyAssistant", "assistant", map[string]any{"body": map[string]any{"name": "Grace"}}); code != 200 {
		t.Errorf("renames itself: %d %v", code, body)
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &crs); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Ada", "Grace"} {
		if !slices.ContainsFunc(crs.Items, func(cr cellv1.ChangeRequest) bool {
			return cr.Spec.App == "assistant-admin" && cr.Spec.Patch != nil && string(cr.Spec.Patch.Raw) == `{"title":"`+name+`"}` && cr.Spec.Approval.Decision == "Approved"
		}) {
			t.Errorf("the new name %s: %+v", name, crs.Items)
		}
	}
	for _, name := range []string{"", " ", "a\nb", strings.Repeat("x", 61)} {
		if code, _ := h.do("PATCH", "/v0/me/assistant", "admin", map[string]any{"name": name}); code != 400 {
			t.Errorf("name %q: %d", name, code)
		}
	}
	h.asked = "Then bring another admin into the conversation other."
	if code, body := h.do("POST", "/v0/tasks/other/handover", "agent", map[string]any{"to": "admins"}); code != 409 || field(body, "code") != "no-mail" {
		t.Errorf("hand over: %d %v", code, body)
	}
	h.asked = "Then remove my assistant with its memory."
	ident, client := h.server.Identity.(*fakeIdentity), keycloak.AssistantPrefix+"assistant-admin"
	if err := ident.OwnAssistant(t.Context(), client, "", ""); err != nil {
		t.Fatal(err)
	}
	signedIn := func() bool { _, ok := ident.own[client]; return ok }
	code, body := h.do("DELETE", "/v0/apps/assistant-admin?deleteData=true", "agent", nil)
	if code != 202 || field(body, "approval", "decision") != nil || !signedIn() {
		t.Fatalf("remove waits: %d %v, signed in %v", code, body, signedIn())
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "admin", map[string]any{"text": "Ja, lösch ihn endgültig."}); code != 200 || signedIn() {
		t.Errorf("yes: %d %v, signed in %v", code, body, signedIn())
	}
}

// The agent knows which app is its person's own assistant, as no list shows
// it, and one that guessed another hears the right name.
func TestKnowsOwnAssistant(t *testing.T) {
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-admin", Name: "assistant-admin-1", Annotations: map[string]string{cellv1.AnnotationCredentialsVersion: "1"}},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}}}
	h := yesHarness(t, pod)
	other := installed("assistant-ben", "none")
	other.Spec.Owner, other.Spec.Title, other.Spec.Assistant = "ben", "Hermes Agent", &cellv1.AssistantSettings{}
	if err := h.kube.Create(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	h.phase("talk", cellv1.RunPending, "")
	code, body := h.do("POST", "/v0/tasks/talk/claim", "agent", nil)
	if code != 200 || field(body, "person", "assistant", "app") != "assistant-admin" || field(body, "person", "assistant", "name") != "Hermes Agent" {
		t.Fatalf("the claim names it: %d %v", code, field(body, "person"))
	}
	if code, body := h.do("GET", "/v0/apps/assistant-ben/logs", "agent", nil); code != 403 || !strings.Contains(fmt.Sprint(field(body, "detail")), "is assistant-admin") {
		t.Errorf("someone else's: %d %v", code, body)
	}
	// Its sign-in is a credential, which keeps other apps' logs to admins.
	var own cellv1.App
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "assistant-admin"}, &own); err != nil {
		t.Fatal(err)
	}
	own.Spec.Needs.Credentials = []cellv1.Credential{{Name: "CELL_SIGNIN"}}
	if err := h.kube.Update(context.Background(), &own); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/apps/assistant-admin/logs", "agent", nil); code != 200 {
		t.Errorf("their own: %d %v", code, body)
	}
	// Whoever has none hears that, not to ask someone else.
	if err := h.kube.Delete(context.Background(), &own); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/apps/assistant-ben/logs", "agent", nil); code != 403 || !strings.Contains(fmt.Sprint(field(body, "detail")), "has none of their own") {
		t.Errorf("without one of their own: %d %v", code, body)
	}
}
