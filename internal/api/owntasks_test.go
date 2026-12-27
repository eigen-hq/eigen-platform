package api

import (
	"context"
	"encoding/json"
	"maps"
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

// colleagueHarness is a cell where Mia, who is no admin, talks with the
// agent: Notes is open to her, Payroll is not, and Board is her own app.
func colleagueHarness(t *testing.T) *harness {
	t.Helper()
	notes, payroll, board := installed("notes", "oidc"), installed("payroll", "oidc"), installed("board", "none")
	notes.Spec.Title, payroll.Spec.Title, board.Spec.Title = "Notes", "Payroll", "Board"
	notes.Status.Phase, board.Spec.Owner = cellv1.PhaseReady, "none-user"
	h := newHarness(t, notes, payroll, board, askOf("talk", "none-user", "Notes does not load since this morning.", cellv1.RunRunning), askOf("admins", "admin-user", "Is Notes well?", cellv1.RunSucceeded),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.test", "address": "203.0.113.7"}})
	h.agentTask = "talk"
	h.server.Attachments = h.server.Transcripts.(*store.Memory)
	ident := h.server.Identity.(*fakeIdentity)
	ident.users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Name: "Mia", Email: "mia@company.test", Active: true}
	ident.access = map[[2]string]bool{{"none-user", "notes"}: true}
	return h
}

func askOf(name, username, input string, phase cellv1.RunPhase) *cellv1.Task {
	return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Input: input, Requester: cellv1.Requester{Kind: "Human", Name: username, ID: "uid-" + username}},
		Status: cellv1.TaskStatus{Phase: phase, Assignee: opsAccount, For: map[string]string{"none-user": RoleNone, "admin-user": RoleAdmin}[username]}}
}

func (h *harness) taskNow(name string) *cellv1.Task {
	h.t.Helper()
	var t cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: name}, &t); err != nil {
		h.t.Fatal(err)
	}
	return &t
}

// Everyone who works here asks an agent, sees and answers their own
// conversations and nobody else's, and starts no other work (E-892).
func TestEveryoneAsks(t *testing.T) {
	h := colleagueHarness(t)
	code, body := h.do("POST", "/v0/tasks", "none", map[string]any{"kind": "ask", "app": "notes", "input": "How do I share a note?"})
	if code != 201 || field(body, "requester", "name") != "none-user" {
		t.Fatalf("ask: %d %v", code, body)
	}
	mine := field(body, "name").(string)
	if code, body := h.do("GET", "/v0/tasks", "none", nil); code != 200 || len(body.([]any)) != 2 {
		t.Errorf("their conversations: %d %v", code, body)
	}
	for _, c := range []struct {
		method, path string
		body         any
		code         int
		says         string
	}{
		{"GET", "/v0/tasks/" + mine, nil, 200, ""},
		{"GET", "/v0/tasks/" + mine + "/items", nil, 200, ""},
		{"POST", "/v0/tasks/" + mine + "/reply", map[string]any{"text": "With Ben, I mean."}, 200, ""},
		{"POST", "/v0/tasks/" + mine + "/stop", nil, 200, ""},
		{"GET", "/v0/tasks/admins", nil, 403, "not yours"},
		{"GET", "/v0/tasks/admins/items", nil, 403, "not yours"},
		{"POST", "/v0/tasks/admins/reply", map[string]any{"text": "And?"}, 403, "not yours"},
		{"POST", "/v0/tasks/admins/stop", nil, 403, "not yours"},
		{"GET", "/v0/tasks/gone", nil, 404, ""},
		{"POST", "/v0/tasks/" + mine + "/claim", map[string]any{}, 403, ""},
		{"POST", "/v0/tasks", map[string]any{"kind": "diagnose", "app": "notes"}, 403, "own words"},
		{"POST", "/v0/tasks", map[string]any{"kind": "round"}, 403, "own words"},
		{"POST", "/v0/tasks", map[string]any{"kind": "ask", "app": "payroll", "input": "Who earns what?"}, 403, "not open to you"},
	} {
		code, body := h.do(c.method, c.path, "none", c.body)
		if code != c.code || c.says != "" && !strings.Contains(field(body, "error").(string)+" "+textOf(field(body, "detail"))+textOf(field(body, "next")), c.says) {
			t.Errorf("%s %s: %d %v, want %d %q", c.method, c.path, code, body, c.code, c.says)
		}
	}
	// A few at once, then the agents belong to everyone else again.
	for range 2 {
		if code, body := h.do("POST", "/v0/tasks", "none", map[string]any{"kind": "ask", "input": "And this?"}); code != 201 {
			t.Fatalf("another: %d %v", code, body)
		}
	}
	if code, body := h.do("POST", "/v0/tasks", "none", map[string]any{"kind": "ask", "input": "And that?"}); code != 429 || !strings.Contains(field(body, "error").(string), "still on what you asked") {
		t.Errorf("one too many: %d %v", code, body)
	}
	// An admin sees them all and reads along.
	if code, body := h.do("GET", "/v0/tasks/"+mine, "admin", nil); code != 200 {
		t.Errorf("an admin reads along: %d %v", code, body)
	}
}

func textOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// Their agent has their rights: its tools are those that reach something for
// them, and their word carries out what they could do themselves, such as
// removing their own app, and nothing more (E-892).
func TestAgentOfAColleague(t *testing.T) {
	h := colleagueHarness(t)
	_, body := h.do("GET", "/v0/tasks/talk", "agent", nil)
	var reaches []string
	for _, x := range field(body, "reaches").([]any) {
		reaches = append(reaches, x.(string))
	}
	for _, n := range []string{"reportProblem", "listMyApps", "callAppTool", "callOperation", "findOperation", "createPromise", "handOver", "searchEverything"} {
		if !slices.Contains(reaches, n) {
			t.Errorf("%s is missing in %v", n, reaches)
		}
	}
	for _, n := range []string{"restartApp", "updateApp", "listUsers", "getMail", "runPlan", "appLogs", "createNote", "createTodo", "requestRight"} {
		if slices.Contains(reaches, n) {
			t.Errorf("%s only gets refused", n)
		}
	}
	if _, body := h.do("GET", "/v0/tasks/talk", "none", nil); field(body, "reaches") != nil {
		t.Errorf("the tools are for the agent: %v", field(body, "reaches"))
	}
	if code, body := h.do("POST", "/v0/apps/notes/restart", "agent", map[string]any{"reason": "stuck"}); code != 403 {
		t.Errorf("restart a company's app: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/operations/removeApp", "agent", map[string]any{"path": map[string]any{"name": "notes"}}); code != 403 {
		t.Errorf("remove a company's app: %d %v", code, body)
	}
	// Her own app: it waits for her yes to what is gone for good, right there.
	code, body := h.do("POST", "/v0/operations/removeApp", "agent", map[string]any{"path": map[string]any{"name": "board"}})
	if code != 200 && code != 202 {
		t.Fatalf("remove her own app: %d %v", code, body)
	}
	h.answered("talk", cellv1.RunSucceeded)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "none", map[string]any{"text": "Ja, lösch es endgültig."}); code != 200 {
		t.Fatalf("yes: %d %v", code, body)
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &crs); err != nil {
		t.Fatal(err)
	}
	if len(crs.Items) != 1 || crs.Items[0].Spec.App != "board" || crs.Items[0].Spec.Action != "remove" || crs.Items[0].Spec.Approval.Decision != "Approved" {
		t.Errorf("her app: %+v", crs.Items)
	}
}

// What someone without a role may do, the agent in their conversation does
// for them too, about a company's app and their own (as TestNoFence for
// admins, E-892).
func TestNoFenceForColleagues(t *testing.T) {
	t.Parallel()
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	start := func(t *testing.T) *harness {
		h := colleagueHarness(t)
		mem := h.server.Transcripts.(*store.Memory)
		h.server.Notes, h.server.Promises, h.server.Breaches, h.server.Devices, h.server.Actions, h.server.ContextIndex, h.server.Usage, h.server.Lookups, h.server.Traffic, h.server.Finds = mem, mem, mem, mem, mem, mem, mem, mem, mem, mem
		for _, app := range []string{"board", "notes"} {
			cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits-" + app}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "restart", Risk: "low", Reason: "stuck",
				Requester: cellv1.Requester{Kind: "Agent", Name: opsAccount}, Approval: cellv1.Approval{Required: true}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
			if err := h.kube.Create(t.Context(), cr); err != nil {
				t.Fatal(err)
			}
		}
		if err := h.kube.Create(t.Context(), askOf("other", "none-user", "Where is my file?", cellv1.RunSucceeded)); err != nil {
			t.Fatal(err)
		}
		return h
	}
	may := 0
	for _, id := range slices.Sorted(maps.Keys(ops)) {
		op := ops[id]
		rt, err := (&Server{}).routeFor(op)
		if err != nil || rt.role == "" || op.Closed != "" || id == "findOperation" || id == "callOperation" {
			continue
		}
		for _, app := range []string{"notes", "board"} {
			in := sampleCall(op, app)
			if p := in["path"].(map[string]any); p["name"] == "waits" {
				p["name"] = "waits-" + app
			}
			code, _ := start(t).answerOf(id, "none", in)
			if code >= 400 {
				continue
			}
			may++
			if got, answer := start(t).answerOf(id, "agent", in); got >= 400 && answer["code"] != "theirs-to-decide" {
				t.Errorf("%s of %s: their agent gets %d %v | %v, they %d", id, app, got, answer["error"], answer["detail"], code)
			}
		}
	}
	if may < 40 {
		t.Errorf("only %d calls are theirs: the test asks for the wrong things", may)
	}
}

// People decide on what an agent proposes for their own app (E-384), and on
// no one else's.
func TestOwnersDecide(t *testing.T) {
	h := colleagueHarness(t)
	for _, app := range []string{"board", "notes"} {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: app + "-1"}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "restart", Risk: "low", Reason: "stuck",
			Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}
		if err := h.kube.Create(t.Context(), cr); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("GET", "/v0/changes/board-1", "none", nil); code != 200 || field(body, "mayDecide") != true {
		t.Errorf("her own: %d %v", code, body)
	}
	if code, body := h.approve("board-1", "none"); code != 200 {
		t.Errorf("approve her own: %d %v", code, body)
	}
	for _, code := range []int{first(h.do("GET", "/v0/changes/notes-1", "none", nil)), first(h.approve("notes-1", "none"))} {
		if code != 403 {
			t.Errorf("a company's: %d", code)
		}
	}
}

func first(code int, _ any) int { return code }

// What the page around a conversation reads: whether an agent can answer,
// that their conversation moved and no other, and what happened to their
// own apps (E-892). A human comes in too, never the host's support.
func TestAroundTheirConversation(t *testing.T) {
	h := colleagueHarness(t)
	ctx := t.Context()
	if code, body := h.do("GET", "/v0/whoami", "none", nil); code != 200 || field(body, "agentReady") != false {
		t.Errorf("without a model: %d %v", code, body)
	}
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"providers":[]}`}}); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/whoami", "none", nil); code != 200 || field(body, "agentReady") != true {
		t.Errorf("with a model: %d %v", code, body)
	}
	events := h.stream("none")
	for _, app := range []string{"notes", "board"} {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: app + "-1"}, Spec: cellv1.ChangeRequestSpec{App: app, Action: "restart", Risk: "low", Reason: "stuck", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}}}
		if err := h.kube.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"admins", "talk"} {
		task := h.taskNow(name)
		task.Status.Result = "Moved."
		if err := h.kube.Status().Update(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	if e := next(t, events); e["kind"] != "Task" || e["name"] != "talk" || e["message"] != nil {
		t.Errorf("the first event: %v, want only their own conversation's", e)
	}
	for _, who := range []string{"none", "agent"} {
		if code, body := h.do("GET", "/v0/changes", who, nil); code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "app") != "board" {
			t.Errorf("changes for %s: %d %v", who, code, body)
		}
	}
	for path, want := range map[string]int{"/v0/tasks/talk/handover": 409, "/v0/tasks/admins/handover": 403} { // 409: the cell sends no mail yet
		if code, body := h.do("POST", path, "none", map[string]any{"to": "admins"}); code != want {
			t.Errorf("%s: %d %v", path, code, body)
		}
	}
	for _, who := range []string{"none", "agent"} {
		if code, body := h.do("POST", "/v0/tasks/talk/handover", who, map[string]any{"to": "support"}); code != 403 {
			t.Errorf("support for %s: %d %v", who, code, body)
		}
	}
}

// What an agent read for somebody alone stays between the two; admins see
// that the conversation is there, and all of it once its person passed it
// on (E-892).
func TestStaysBetween(t *testing.T) {
	h := colleagueHarness(t)
	ctx := t.Context()
	h.server.Send = func(context.Context, cell.Mail, []string, string, string) error { return nil }
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: map[string][]byte{"host": []byte("smtp.x"), "port": []byte("587"), "from": []byte("cell@x")}}); err != nil {
		t.Fatal(err)
	}
	h.server.Identity.(*fakeIdentity).users["jonas"] = keycloak.User{UID: "uid-jonas", Username: "jonas", Email: "jonas@example.org", Active: true, Groups: []string{GroupAdmins}}
	sees := func(who string, words, open bool) {
		t.Helper()
		code, one := h.do("GET", "/v0/tasks/talk", who, nil)
		if code != 200 || (field(one, "input") != "") != words || (field(one, "withheld") == true) == words || field(one, "phase") == "" {
			t.Errorf("%s reads the task: %d %v", who, code, one)
		}
		_, all := h.do("GET", "/v0/tasks", who, nil)
		for _, v := range all.([]any) {
			if field(v, "name") == "talk" && (field(v, "input") != "") != words {
				t.Errorf("%s reads the list: %v", who, v)
			}
		}
		want := 200
		if !words {
			want = 403
		}
		if code, body := h.do("GET", "/v0/tasks/talk/items", who, nil); code != want {
			t.Errorf("%s reads what was said: %d %v", who, code, body)
		}
		if !words {
			if code, _ := h.do("GET", "/v0/tasks/talk/stream", who, nil); code != 403 {
				t.Errorf("%s listens in: %d", who, code)
			}
		}
		if closed := field(one, "replyClosed") == true; closed == open {
			t.Errorf("%s may answer: %v", who, !closed)
		}
	}
	sees("admin", true, true)
	task := h.taskNow("talk")
	task.Status.Private = true
	if err := h.kube.Status().Update(ctx, task); err != nil {
		t.Fatal(err)
	}
	sees("admin", false, false)
	sees("none", true, true)
	if code, body := h.do("POST", "/v0/tasks/talk/handover", "admin", map[string]any{"to": "admins"}); code != 403 {
		t.Errorf("an admin passes it on: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/tasks/talk/handover", "none", map[string]any{"to": "admins"}); code != 200 {
		t.Fatalf("its person passes it on: %d %v", code, body)
	}
	sees("admin", true, false) // the agent reads as its person, for them alone
}

// A conversation that read what only its person reads (private, E-236) must
// not let its agent carry that content to the admins who read a diagnose task
// and the agent set on it. reportProblem is handover's sibling, so from a
// private conversation it waits the same way for the person's own words
// (reviewer round 2, finding 3; E-892 said nothing of private ones).
func TestReportProblemStaysPrivate(t *testing.T) {
	h := colleagueHarness(t)
	ctx := t.Context()
	talk := h.taskNow("talk")
	talk.Status.Private = true
	if err := h.kube.Status().Update(ctx, talk); err != nil {
		t.Fatal(err)
	}
	report := func(in map[string]any) (int, any) { return h.do("POST", "/v0/problems", "agent", in) }
	// Without the person's own words it stays in the conversation, and opens no
	// diagnose task that admins would read.
	h.asked = ""
	if code, body := report(map[string]any{"app": "notes", "what": "the person's private note says ..."}); code != 403 || !strings.Contains(textOf(body), "stays in the conversation") {
		t.Fatalf("a private conversation reports without the person's words: %d %v", code, body)
	}
	if f := followsOf(h.taskNow("talk")); len(f) != 0 {
		t.Fatalf("a private conversation opened a diagnose task without the person's words: %v", f)
	}
	// It is not blocked outright: with the person's own words asking for it
	// (askedFor, validated against what they wrote, E-860) it goes, as a
	// handover does — the non-private happy path is TestReportProblem.
}

// What does not work for them goes to an agent with the cell's rights, one
// per problem, and how it ends comes back into the conversation, and by
// mail when nobody is there (E-892).
func TestReportProblem(t *testing.T) {
	h := colleagueHarness(t)
	ctx := t.Context()
	now := h.server.now()
	h.server.Now = func() time.Time { return now }
	var mails []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		mails = append(mails, strings.Join(to, ",")+" | "+subject+" | "+body)
		return nil
	}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: map[string][]byte{"host": []byte("smtp.x"), "port": []byte("587"), "from": []byte("cell@x")}}); err != nil {
		t.Fatal(err)
	}
	report := func(in map[string]any) (int, any) { return h.do("POST", "/v0/problems", "agent", in) }
	if code, body := report(map[string]any{"app": "payroll", "what": "I cannot open it"}); code != 403 || !strings.Contains(textOf(body), "createMyRequest") {
		t.Errorf("an app that is not open to her: %d %v", code, body)
	}
	code, body := report(map[string]any{"app": "notes", "what": "Notes shows a white page\nsince this morning."})
	if code != 201 || field(body, "known") != false {
		t.Fatalf("report: %d %v", code, body)
	}
	follows := followsOf(h.taskNow("talk"))
	if len(follows) != 1 {
		t.Fatalf("the conversation waits for %v", follows)
	}
	d := h.taskNow(follows[0].task)
	if d.Spec.Kind != "diagnose" || d.Spec.App != "notes" || d.Spec.Requester.Kind != "Operator" || d.Annotations[cellv1.AnnotationReported] != "none-user" ||
		!strings.Contains(d.Spec.Input, "\n> Notes shows a white page\n> since this morning.\n") || !strings.HasPrefix(d.Spec.Input, "Cause: none-user needs help with Notes: Notes shows a white page since this morning.\n") {
		t.Errorf("the work: %+v %v", d.Spec, d.Annotations)
	}
	// Whether it is them is what they want to know first (E-937).
	says, _ := field(body, "says").(string)
	if !strings.HasPrefix(says, "Notes answers the platform's own check right now") {
		t.Errorf("it runs: %s", says)
	}
	down, err := h.server.app(ctx, "notes")
	if err != nil {
		t.Fatal(err)
	}
	was := down.Status.Phase
	down.Status.Phase = cellv1.PhaseNeedsAttention
	if err := h.kube.Update(ctx, down); err != nil {
		t.Fatal(err)
	}
	// The sign-in knows no way in: that too can be told of, for an app that is
	// theirs, and it is never only them.
	payroll, err := h.server.app(ctx, "payroll")
	if err != nil {
		t.Fatal(err)
	}
	payroll.Spec.Access.Groups = []string{"office"}
	if err := h.kube.Update(ctx, payroll); err != nil {
		t.Fatal(err)
	}
	h.server.Identity.(*fakeIdentity).starting = map[string]bool{"notes": true, "payroll": true}
	h.server.rights.forget("", now)
	if code, body := report(map[string]any{"app": "payroll", "what": "I cannot open it"}); code < 400 {
		t.Errorf("an app that is none of hers: %d %v", code, body)
	}
	// Told again, it is the same problem.
	if code, body := report(map[string]any{"app": "notes", "what": "Ben has it too."}); code != 201 || field(body, "known") != true || len(followsOf(h.taskNow("talk"))) != 1 ||
		!strings.Contains(textOf(body), "Notes does not work properly for anyone right now: it is not them") {
		t.Errorf("again: %d %v", code, body)
	}
	h.server.Identity.(*fakeIdentity).starting = nil
	if down, err = h.server.app(ctx, "notes"); err == nil {
		down.Status.Phase = was
		err = h.kube.Update(ctx, down)
	}
	if err != nil {
		t.Fatal(err)
	}
	if q := h.taskNow(d.Name).Status.Queued; len(q) != 1 || q[0].Via != ViaPlatform || !strings.Contains(q[0].Text, "> Ben has it too.") {
		t.Errorf("the agent on it hears of it: %+v", q)
	}
	tell := func() {
		t.Helper()
		if err := h.server.tellReports(ctx); err != nil {
			t.Fatal(err)
		}
	}
	finish := func(name string, summary string) {
		t.Helper()
		x := h.taskNow(name)
		at := metav1.NewTime(now)
		x.Status.Phase, x.Status.Assignee, x.Status.FinishedAt, x.Status.Answer, x.Status.Queued = cellv1.RunSucceeded, opsAccount, &at, &cellv1.TaskAnswer{Summary: summary}, nil
		if err := h.kube.Status().Update(ctx, x); err != nil {
			t.Fatal(err)
		}
	}
	h.phase("talk", cellv1.RunSucceeded, "I passed it on.")
	tell()
	if h.taskNow("talk").Status.Reply != nil {
		t.Error("told before it ended")
	}
	finish(d.Name, "Notes had too little memory [step 3]. It has more now and loads again.")
	// A change of it that still runs shows nothing yet.
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "more"}, Spec: cellv1.ChangeRequestSpec{App: "notes", Task: d.Name, Action: "update", Approval: cellv1.Approval{Decision: "Approved", By: cellv1.PolicyAutonomy}}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRunning}}
	if err := h.kube.Create(ctx, cr); err != nil {
		t.Fatal(err)
	}
	tell()
	if h.taskNow("talk").Status.Reply != nil {
		t.Error("told while a change runs")
	}
	if err := h.kube.Delete(ctx, cr); err != nil {
		t.Fatal(err)
	}
	tell()
	talk := h.taskNow("talk")
	if r := talk.Status.Reply; r == nil || r.Via != ViaPlatform || !strings.Contains(r.Text, "> Notes had too little memory. It has more now and loads again.") || !strings.Contains(r.Text, "Notes running and answering") {
		t.Fatalf("the news: %+v", r)
	}
	if len(followsOf(talk)) != 0 || talk.Annotations[newsAnnotation] == "" || len(talk.Status.Said) != 0 {
		t.Errorf("after the news: %v %v", talk.Annotations, talk.Status.Said)
	}
	// What the agent read for an admin alone stays with them (E-236).
	mine := h.taskNow(d.Name)
	mine.Status.Private = true
	mine.Status.Answer = &cellv1.TaskAnswer{Summary: "Your private note says so."}
	if text, err := h.server.becameOf(ctx, mine, false); err != nil || strings.Contains(text, "private note") || !strings.Contains(text, "Notes") {
		t.Errorf("a private answer passed on: %q %v", text, err)
	}
	// She is not there: the answer goes out by mail, once, and leads to the
	// conversation on the page she knows.
	h.server.Console = &Console{Host: "console.cell.test", Start: &StartPage{Host: "start.cell.test"}}
	finish("talk", "Notes **works** again. Load the page once more.")
	tell()
	if len(mails) != 0 {
		t.Errorf("mailed at once: %v", mails)
	}
	now = now.Add(awayAfter)
	tell()
	tell()
	if len(mails) != 1 || !strings.HasPrefix(mails[0], "mia@company.test | News on: Notes does not load since this morning. | Notes works again. Load the page once more.\n\n") || !strings.Contains(mails[0], "https://start.cell.test/ask/talk") {
		t.Errorf("mails: %q", mails)
	}
	// Who writes in it has read it.
	if err := h.server.markNews(ctx, "talk"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if code, body := h.do("POST", "/v0/tasks/talk/reply", "none", map[string]any{"text": "Danke!"}); code != 200 {
		t.Fatalf("reply: %d %v", code, body)
	}
	now = now.Add(awayAfter)
	tell()
	if len(mails) != 1 || h.taskNow("talk").Annotations[newsAnnotation] != "" {
		t.Errorf("mailed what she read: %q", mails)
	}
	// Nor does a promise that came to nothing send the old answer (E-945).
	finish("talk", "Notes works again.")
	if err := h.server.markNews(ctx, "talk"); err != nil {
		t.Fatal(err)
	}
	quiet := h.taskNow("talk")
	quiet.Status.Reply = &cellv1.TaskReply{By: operator, Via: ViaPlatform, At: metav1.NewTime(now.Add(time.Minute)), Text: itIsTime + "look again"}
	if err := h.kube.Status().Update(ctx, quiet); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * awayAfter)
	tell()
	if len(mails) != 1 || h.taskNow("talk").Annotations[newsAnnotation] != "" {
		t.Errorf("mailed about nothing: %q", mails)
	}
	// An admin's agent looks into it itself.
	h.agentTask = "admins"
	h.phase("admins", cellv1.RunRunning, "")
	if code, _ := report(map[string]any{"what": "x"}); code != 403 {
		t.Errorf("an admin's agent: %d", code)
	}
}
