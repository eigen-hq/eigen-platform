package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

var historyNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) metav1.Time { return metav1.NewTime(historyNow.AddDate(0, 0, -n)) }

// oldChange is an admin's restart of app that went through so many days ago.
func oldChange(name, app string, days int, more ...func(*cellv1.ChangeRequest)) *cellv1.ChangeRequest {
	at := daysAgo(days)
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name), CreationTimestamp: at},
		Spec: cellv1.ChangeRequestSpec{App: app, Action: "restart", Risk: "low", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user"},
			Approval: cellv1.Approval{Required: true, Decision: "Approved", By: "admin-user"}},
		Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, StartedAt: &at, FinishedAt: &at, AppUID: "uid-" + app}}
	for _, f := range more {
		f(cr)
	}
	return cr
}

func oldTask(name, kind, app string, days int, more ...func(*cellv1.Task)) *cellv1.Task {
	at := daysAgo(days)
	t := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name), CreationTimestamp: at},
		Spec:   cellv1.TaskSpec{Kind: kind, App: app, Input: "about " + name, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, FinishedAt: &at, Result: "done"}}
	for _, f := range more {
		f(t)
	}
	return t
}

// What ended a month ago leaves the cluster but for what something there
// still goes by (E-1057).
func TestWhatLeavesTheCluster(t *testing.T) {
	sets := func(from, to string) func(*cellv1.ChangeRequest) {
		return func(cr *cellv1.ChangeRequest) {
			cr.Spec.Action, cr.Spec.Patch = "update", &apiextensionsv1.JSON{Raw: []byte(to)}
			cr.Status.PreviousSpec = &apiextensionsv1.JSON{Raw: []byte(from)}
		}
	}
	label := func(l string) func(*cellv1.ChangeRequest) {
		return func(cr *cellv1.ChangeRequest) {
			cr.Labels, cr.Spec.Requester.Kind = map[string]string{l: "x"}, "Operator"
		}
	}
	touched := func(cr *cellv1.ChangeRequest) { cr.Status.AppliedGeneration = 2 }
	of := func(deploy string) func(*cellv1.ChangeRequest) {
		return func(cr *cellv1.ChangeRequest) { cr.Labels = map[string]string{cellv1.LabelDeploy: deploy} }
	}
	deploy := func(name, follows, from string) *cellv1.Deploy {
		d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: "site", Follows: follows}},
			Status: cellv1.DeployStatus{Stage: cellv1.DeployReady}}
		if from != "" {
			d.Status.From = &cellv1.DeployBase{Change: from}
		}
		return d
	}
	agents := func(cr *cellv1.ChangeRequest) { cr.Spec.Requester = cellv1.Requester{Kind: "Agent", Name: "ops"} }
	operators := func(t *cellv1.Task) { t.Spec.Requester = cellv1.Requester{Kind: "Operator", Name: "cell-operator"} }
	changes := []*cellv1.ChangeRequest{
		// Gone, and gone before it was installed again.
		oldChange("gone", "left", 40), oldChange("gone-lately", "left", 20),
		oldChange("before-reinstall", "wiki", 300, func(cr *cellv1.ChangeRequest) { cr.Status.AppUID = "uid-first-wiki" }),
		oldChange("install", "wiki", 299, func(cr *cellv1.ChangeRequest) { cr.Spec.Action = "install" }),
		oldChange("same-setting", "wiki", 298, sets(`{"title":"A"}`, `{"title":"B"}`)),
		oldChange("last-of-setting", "wiki", 297, sets(`{"title":"B"}`, `{"title":"C"}`)),
		oldChange("said-no", "wiki", 296, label(cell.LabelNewRights)),
		// The app is well by the one that touched it last, so that one stays too.
		oldChange("rolled-back", "wiki", 295, label(cell.LabelUpdateTo), touched, func(cr *cellv1.ChangeRequest) { cr.Status.Phase = cellv1.RunRolledBack }),
		oldChange("went-through-before", "wiki", 294, label(cell.LabelUpdateTo), touched),
		oldChange("went-through", "wiki", 293, label(cell.LabelUpdateTo), touched),
		oldChange("has-backup", "wiki", 293, func(cr *cellv1.ChangeRequest) { cr.Status.Backup = "wiki-kept" }),
		oldChange("had-backup", "wiki", 292, func(cr *cellv1.ChangeRequest) { cr.Status.Backup = "wiki-pruned" }),
		oldChange("in-talk", "wiki", 291, func(cr *cellv1.ChangeRequest) { cr.Spec.Task = "talk-open" }),
		oldChange("in-old-talk", "wiki", 290, func(cr *cellv1.ChangeRequest) { cr.Spec.Task = "talk-old" }),
		oldChange("untold", "wiki", 289, func(cr *cellv1.ChangeRequest) { cr.Status.FollowedBy = cellv1.FollowTask }),
		oldChange("watched", "wiki", 288, func(cr *cellv1.ChangeRequest) { cr.Status.Checks = []cellv1.CheckResult{{}} }),
		oldChange("waits", "wiki", 287, func(cr *cellv1.ChangeRequest) {
			cr.Status, cr.Spec.Approval.Decision = cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}, ""
		}),
		oldChange("learned", "wiki", 286, agents),
		oldChange("alone", "wiki", 285, agents, func(cr *cellv1.ChangeRequest) { cr.Spec.Approval.By = cellv1.PolicyAutonomy }),
		oldChange("cut", "wiki", 284),
		// A restore that can be undone, and what came after it.
		oldChange("crm-before", "crm", 100),
		oldChange("crm-restore", "crm", 90, func(cr *cellv1.ChangeRequest) { cr.Spec.Action, cr.Status.Backup = "restore", "crm-kept" }),
		oldChange("crm-after", "crm", 80),
		oldChange("sick", "shop", 100),
		// An own app: the next push compares with what the last deploy, and
		// the one before that it built on, put in place.
		oldChange("push-1-r0", "site", 103, of("push-1")), oldChange("push-2-r0", "site", 102, of("push-2")), oldChange("push-3-r0", "site", 101, of("push-3")),
	}
	for app, days := range map[string]int{"wiki": 35, "crm": 60, "shop": 35, "site": 35} {
		for i := range lastChanges {
			changes = append(changes, oldChange(fmt.Sprintf("%s-last-%d", app, i), app, days))
		}
	}
	tasks := []*cellv1.Task{
		oldTask("talk-old", "ask", "", 31), oldTask("talk-lately", "ask", "", 29),
		oldTask("talk-open", "ask", "", 60, func(t *cellv1.Task) { t.Status.Phase = cellv1.RunWaitingForInput }),
		oldTask("todo", "ask", "", 60, func(t *cellv1.Task) { t.Status.Todos = []cellv1.TaskTodo{{ID: 1, State: "open"}} }),
		oldTask("promised", "ask", "", 60),
		oldTask("child-of-open", "ask", "", 50, func(t *cellv1.Task) { t.Spec.Parent = "talk-open" }),
		oldTask("child-of-old", "ask", "", 31, func(t *cellv1.Task) { t.Spec.Parent = "talk-old" }),
		oldTask("round-1", cellv1.TaskRound, "", 100, operators, func(t *cellv1.Task) { t.Status.Letter = &cellv1.TaskLetter{} }),
		oldTask("round-2", cellv1.TaskRound, "", 90, operators, func(t *cellv1.Task) { t.Status.Letter = &cellv1.TaskLetter{} }),
		oldTask("round-3", cellv1.TaskRound, "", 80, operators, func(t *cellv1.Task) { t.Status.Phase = cellv1.RunFailed }),
		oldTask("wiki-was-down", "diagnose", "wiki", 100, operators), oldTask("wiki-down-last", "diagnose", "wiki", 90, operators),
		oldTask("shop-is-down", "diagnose", "shop", 100, operators), oldTask("shop-too", "diagnose", "shop", 90, operators),
		oldTask("alert-looks", "alert", "wiki", 60),
	}
	objs := []client.Object{installed("wiki", ""), installed("crm", ""), installed("shop", ""), installed("site", ""),
		deploy("push-1", "", ""), deploy("push-2", "push-1", "push-1-r0"), deploy("push-3", "push-2", "push-2-r0"),
		&cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "wiki-kept"}}, &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "crm-kept"}},
		&cellv1.Alert{ObjectMeta: metav1.ObjectMeta{Name: "alert"}, Status: cellv1.AlertStatus{Cut: "cut", Task: "alert-looks"}}}
	for _, o := range objs[:4] {
		o.SetUID(types.UID("uid-" + o.GetName()))
	}
	objs[2].(*cellv1.App).Status.Phase = cellv1.PhaseNeedsAttention
	h := newHarness(t, objs...)
	h.server.Now = func() time.Time { return historyNow }
	mem := &store.Memory{}
	h.server.Promises = mem
	if _, err := mem.AddPromise(t.Context(), store.Promise{Task: "promised", Agent: opsAccount, What: "look again", Due: historyNow.AddDate(0, 0, 3)}); err != nil {
		t.Fatal(err)
	}
	n, err := h.server.stillNeeded(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	var ts []cellv1.Task
	for _, x := range tasks {
		ts = append(ts, *x)
	}
	for _, x := range n.oldTasks(ts) {
		left = append(left, x.Name)
	}
	if want := []string{"round-1", "wiki-was-down", "talk-old", "child-of-old"}; !sameNames(left, want) {
		t.Errorf("tasks that left: %v, want %v", left, want)
	}
	left = nil
	var crs []cellv1.ChangeRequest
	for _, x := range changes {
		crs = append(crs, *x)
	}
	for _, x := range n.oldChanges(crs) {
		left = append(left, x.Name)
	}
	if want := []string{"gone", "before-reinstall", "same-setting", "went-through-before", "has-backup", "had-backup", "in-old-talk", "alone", "crm-before", "push-1-r0"}; !sameNames(left, want) {
		t.Errorf("changes that left: %v, want %v", left, want)
	}
	if left[0] != "before-reinstall" {
		t.Errorf("the oldest goes first: %v", left)
	}

	// On a busy cell the oldest go sooner, none within a week (E-1069).
	busy := func(perDay, days int) []cellv1.ChangeRequest {
		var crs []cellv1.ChangeRequest
		for d := range days {
			for i := range perDay {
				crs = append(crs, *oldChange(fmt.Sprintf("day-%d-%d", d, i), "wiki", d, func(cr *cellv1.ChangeRequest) {
					if cr.Spec.Task = fmt.Sprintf("talk-%d", d); d == 20 && i == 0 { // a new version stays the month
						cr.Spec.Action, cr.Spec.Patch = "update", &apiextensionsv1.JSON{Raw: []byte(`{"version":"2.0"}`)}
					}
				}))
			}
		}
		return crs
	}
	talks := func(ago ...int) (ts []cellv1.Task) {
		for _, d := range ago {
			ts = append(ts, *oldTask(fmt.Sprintf("talk-%d", d), "ask", "", d))
		}
		return ts
	}
	for _, c := range []struct{ perDay, days, left, youngest int }{{20, 30, 100, 25}, {200, 30, 23*200 - 1, 7}, {10, 40, 100, 30}} {
		n, err := h.server.stillNeeded(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if ts := n.oldTasks(talks(6, 10, 25)); len(ts) != 0 {
			t.Errorf("a conversation goes within the month: %d", len(ts))
		}
		out := n.oldChanges(busy(c.perDay, c.days))
		youngest := 0
		if len(out) > 0 {
			youngest = int(historyNow.Sub(changeEnd(&out[len(out)-1])).Hours() / 24)
		}
		if len(out) != c.left || youngest != c.youngest {
			t.Errorf("%d a day for %d days: %d leave, the youngest %d days old; want %d and %d", c.perDay, c.days, len(out), youngest, c.left, c.youngest)
		}
	}
}

func sameNames(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}

// noHistory is a platform database that is away.
type noHistory struct{ store.Memory }

func (*noHistory) KeepPast(context.Context, []store.Past, time.Time) error {
	return errors.New("connection refused")
}

// The log is one, whether a change or a conversation is still in the
// cluster or in the platform database, and nothing goes while that is away.
func TestHistoryIsOneLog(t *testing.T) {
	ctx := t.Context()
	var objs []client.Object
	for i := range 120 {
		objs = append(objs, oldChange(fmt.Sprintf("old-%03d", i), "left", 40+i))
	}
	var talks []client.Object
	for i, id := range []string{"uid-admin-user", "uid-viewer-user"} {
		talks = append(talks, oldTask(fmt.Sprintf("talk-%d", i), "ask", "", 50+i, func(t *cellv1.Task) { t.Spec.Requester.ID = id }))
	}
	objs = append(append(objs, talks...), oldChange("lately", "left", 3), oldChange("in-talk", "left", 50, func(cr *cellv1.ChangeRequest) { cr.Spec.Task = "talk-0" }),
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config", UID: "cell-1"}})
	h := newHarness(t, objs...)
	h.server.Now = func() time.Time { return historyNow }
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions, h.server.History = mem, mem, &noHistory{}
	if err := mem.Append(ctx, "uid-talk-0", 0, []json.RawMessage{json.RawMessage(`{"type":"message","role":"assistant","parts":[{"mediaType":"text/plain","text":"said long ago"}]}`)}); err != nil {
		t.Fatal(err)
	}
	inCluster := func() int {
		var l cellv1.ChangeRequestList
		if err := h.server.Kube.List(ctx, &l); err != nil {
			t.Fatal(err)
		}
		return len(l.Items)
	}
	all := inCluster()
	if err := h.server.archive(ctx); err == nil || inCluster() != all {
		t.Fatalf("with the database away: %v, %d of %d changes left", err, inCluster(), all)
	}
	// It lies in both for a day, and one that changes meanwhile for longer.
	h.server.History = mem
	pass := func(at time.Time, want int) {
		t.Helper()
		h.server.Now = func() time.Time { return at }
		if err := h.server.archive(ctx); err != nil {
			t.Fatal(err)
		}
		if left := all - inCluster(); left != want {
			t.Fatalf("%d changes left the cluster, want %d", left, want)
		}
	}
	pass(historyNow, 0)
	pass(historyNow.Add(inBoth-time.Minute), 0)
	touched, err := h.server.findChange(ctx, "old-007")
	if err != nil {
		t.Fatal(err)
	}
	touched.Status.Message = "said later"
	if err := h.kube.Update(ctx, touched); err != nil {
		t.Fatal(err)
	}
	pass(historyNow.Add(inBoth), 120)
	pass(historyNow.Add(2*inBoth), 121)
	h.server.Now = func() time.Time { return historyNow }

	names := func(v any) (out []string) {
		for _, x := range v.([]any) {
			out = append(out, fmt.Sprint(field(x, "name")))
		}
		return out
	}
	// Page by page, each once, until one is empty.
	var log []string
	for before := historyNow.Format(time.RFC3339); ; {
		code, page := h.do("GET", "/v0/changes?app=left&before="+before, "admin", nil)
		if code != 200 {
			t.Fatalf("before %s: %d %v", before, code, page)
		}
		got := names(page)
		if len(got) == 0 {
			break
		}
		log = append(log, got...)
		before = fmt.Sprint(field(page.([]any)[len(got)-1], "createdAt"))
	}
	if len(log) != 122 || log[0] != "lately" || log[121] != "old-119" || len(slices.Compact(slices.Sorted(slices.Values(log)))) != 122 {
		t.Errorf("the whole log: %d %v", len(log), log)
	}
	if code, v := h.do("GET", "/v0/changes?before=yesterday", "admin", nil); code != 400 {
		t.Errorf("no time: %d %v", code, v)
	}
	if code, v := h.do("GET", "/v0/changes/old-007", "admin", nil); code != 200 || field(v, "message") != "said later" || field(v, "app") != "left" {
		t.Errorf("one change: %d %v", code, v)
	}
	if code, _ := h.do("GET", "/v0/changes/never", "admin", nil); code != 404 {
		t.Errorf("a change nobody made: %d", code)
	}

	// A conversation is there to read, for whom it was.
	since := "?before=" + daysAgo(30).Format(time.RFC3339)
	if _, v := h.do("GET", "/v0/tasks", "admin", nil); slices.Contains(names(v), "talk-0") {
		t.Errorf("the list without before still has it: %v", names(v))
	}
	if _, v := h.do("GET", "/v0/tasks"+since, "admin", nil); !slices.Equal(names(v), []string{"talk-0", "talk-1", agentWork}) || field(v.([]any)[0], "readOnly") != true || field(v.([]any)[2], "readOnly") != nil {
		t.Errorf("an admin's: %v", names(v))
	}
	if _, v := h.do("GET", "/v0/tasks"+since, "viewer", nil); !slices.Equal(names(v), []string{"talk-1"}) {
		t.Errorf("someone else's: %v", names(v))
	}
	code, v := h.do("GET", "/v0/tasks/talk-0", "admin", nil)
	if code != 200 || field(v, "readOnly") != true || field(v, "phase") != "Succeeded" || !strings.Contains(fmt.Sprint(field(v, "readOnlyWhy")), "month ago") || !slices.Equal(field(v, "changes").([]any), []any{"in-talk"}) {
		t.Errorf("the conversation: %d %v", code, v)
	}
	if code, v := h.do("GET", "/v0/tasks/talk-0/items", "admin", nil); code != 200 || !strings.Contains(fmt.Sprint(v), "said long ago") {
		t.Errorf("what was said: %d %v", code, v)
	}
	if code, v := h.do("POST", "/v0/tasks/talk-0/reply", "admin", map[string]any{"text": "go on"}); code != 409 || !strings.Contains(fmt.Sprint(v), "month ago") {
		t.Errorf("a reply: %d %v", code, v)
	}
	// What an auditor gets reaches back past the month.
	e, err := h.server.gatherEvidence(ctx, daysAgo(90).Time, historyNow, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Changes) != 53 { // 51 of the 120, one in the conversation, one of late
		t.Errorf("changes in the evidence of 90 days: %d", len(e.Changes))
	}
}
