package controller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// What an agent proposed for a problem the platform found is taken back once
// the platform sees that it is gone (E-841): never carried out, with the
// reason to read. A person's task, one a person wrote in, a problem that is
// still there and a cause no rule can check stay open.
func TestSolvedProposalsAreTakenBack(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) metav1.Time { return metav1.NewTime(now.Add(-d)) }
	const day = 24 * time.Hour
	okCell, failing := `"state":"ok","findings":[]`, `"state":"degraded","findings":[{"id":"workload/crowdsec","severity":"fail","confirmed":true}]`
	starting := `"state":"ok","findings":[{"id":"workload/crowdsec","severity":"fail"}]`
	app := func(ready metav1.ConditionStatus, since time.Duration) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady,
			Conditions: []metav1.Condition{{Type: condReady, Status: ready, LastTransitionTime: ago(since)}}}}
	}
	update := func(name, patch string, phase cellv1.RunPhase, age time.Duration) *cellv1.ChangeRequest {
		at := ago(age)
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at},
			Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: actionUpdate, Patch: rawJSON(t, map[string]string{patch: "x"})}, Status: cellv1.ChangeRequestStatus{Phase: phase, FinishedAt: &at}}
	}
	healthInput, changeInput := "Cause: "+healthCause(now.Add(-9*day))+"\n\nReady=False", "Cause: change wiki-update-1: it did not start\n\nmore"
	failed := update("wiki-update-1", "version", cellv1.RunFailed, 9*day)
	for name, tc := range map[string]struct {
		task   string
		app    string
		input  string
		set    func(*cellv1.Task)
		health string
		with   []client.Object
		gone   string // the reason, "" while it stays open
	}{
		"the cell is healthy again":        {cellIncident + "1", "", "", nil, okCell, nil, "the cell is healthy again"},
		"the cell still fails":             {cellIncident + "1", "", "", nil, failing, nil, ""},
		"a failure in its grace":           {cellIncident + "1", "", "", nil, starting, nil, ""},
		"an incident of just now":          {cellIncident + "1", "", "", func(x *cellv1.Task) { x.CreationTimestamp = ago(time.Minute) }, okCell, nil, ""},
		"a person's own task":              {cellIncident + "1", "", "", func(x *cellv1.Task) { x.Spec.Requester.Kind = "Human" }, okCell, nil, ""},
		"a person wrote in it":             {cellIncident + "1", "", "", func(x *cellv1.Task) { x.Status.Said = []string{"keep it"} }, okCell, nil, ""},
		"a person replied before E-690":    {cellIncident + "1", "", "", func(x *cellv1.Task) { x.Status.Reply = &cellv1.TaskReply{By: "anna", Text: "keep it"} }, okCell, nil, ""},
		"the platform's own news":          {cellIncident + "1", "", "", func(x *cellv1.Task) { x.Status.Reply = &cellv1.TaskReply{By: operatorName, Text: "news"} }, okCell, nil, "the cell is healthy again"},
		"a task about the cell, no reason": {"other", "", "", nil, okCell, nil, ""},
		"a warning that is gone":           {"w", "", "", func(x *cellv1.Task) { x.Annotations = map[string]string{cellv1.AnnotationFinding: "cert/a"} }, okCell, nil, "the cell's checks no longer find the problem"},
		"the app runs well for a day":      {"w", "wiki", healthInput, nil, okCell, []client.Object{app(metav1.ConditionTrue, day)}, "the app has been healthy since " + now.Add(-day).Format(cell.Stamp)},
		"the app runs again for a minute":  {"w", "wiki", healthInput, nil, okCell, []client.Object{app(metav1.ConditionTrue, time.Minute)}, ""},
		"the app still fails":              {"w", "wiki", healthInput, nil, okCell, []client.Object{app(metav1.ConditionFalse, day)}, ""},
		"a newer version went in":          {"w", "wiki", changeInput, nil, okCell, []client.Object{app(metav1.ConditionTrue, day), failed.DeepCopy(), update("wiki-update-2", "version", cellv1.RunSucceeded, day)}, "a newer version went in on " + now.Add(-day).Format(cell.Stamp)},
		"only its title changed since":     {"w", "wiki", changeInput, nil, okCell, []client.Object{app(metav1.ConditionTrue, day), failed.DeepCopy(), update("wiki-update-2", "title", cellv1.RunSucceeded, day)}, ""},
		"an older version went in before":  {"w", "wiki", changeInput, nil, okCell, []client.Object{app(metav1.ConditionTrue, day), failed.DeepCopy(), update("wiki-update-0", "version", cellv1.RunSucceeded, 10*day)}, ""},
	} {
		finished := ago(8 * day)
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: tc.task, CreationTimestamp: ago(9 * day)},
			Spec: cellv1.TaskSpec{Kind: "diagnose", App: tc.app, Input: tc.input, Requester: cellv1.Requester{Kind: "Operator"}},
			Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded, FinishedAt: &finished, Result: "what I found",
				Proposal: &cellv1.TaskProposal{Operation: "setProtection", Values: "{}", Step: 3, At: finished},
				Todos:    []cellv1.TaskTodo{{ID: 1, Title: "Start the build again", State: cellv1.TodoOpen}}}}
		if tc.set != nil {
			tc.set(task)
		}
		waits := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval},
			Spec: cellv1.ChangeRequestSpec{App: "wiki", Action: actionUpdate, Task: tc.task, Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}}}
		others := waits.DeepCopy()
		others.Name, others.Spec.Task = "others", "another"
		objs := append([]client.Object{task, waits, others, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap},
			Data: map[string]string{health.Key: `{"checked":"` + now.Format(time.RFC3339) + `",` + tc.health + `}`}}}, tc.with...)
		c := fakeClient(objs...)
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tc.task}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var x cellv1.Task
		var cr, other cellv1.ChangeRequest
		for key, o := range map[string]client.Object{tc.task: &x, "waits": &cr, "others": &other} {
			if err := c.Get(ctx, client.ObjectKey{Name: key}, o); err != nil {
				t.Fatal(err)
			}
		}
		ap := cr.Spec.Approval
		if x.Status.Proposal.Ended != tc.gone || (x.Status.Todos[0].State == cellv1.TodoClosed) != (tc.gone != "") || ap.Reason != tc.gone ||
			(ap.By == cellv1.PolicySettled && ap.Decision == "Rejected" && ap.SetAside()) != (tc.gone != "") {
			t.Errorf("%s: proposal %q, to-do %s, change %+v; want %q", name, x.Status.Proposal.Ended, x.Status.Todos[0].State, ap, tc.gone)
		}
		if x.Status.Result != "what I found" || other.Spec.Approval.Decision != "" {
			t.Errorf("%s: result %q, another task's change %+v", name, x.Status.Result, other.Spec.Approval)
		}
		if checkable(&x) && tc.gone == "" && res.RequeueAfter == 0 {
			t.Errorf("%s: never looked at again", name)
		}
	}

	// A task that asks nothing itself, but whose change waits.
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: cellIncident + "1", CreationTimestamp: ago(day)},
		Spec: cellv1.TaskSpec{Kind: "diagnose", Requester: cellv1.Requester{Kind: "Operator"}}, Status: cellv1.TaskStatus{Phase: cellv1.RunSucceeded}}
	waits := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval},
		Spec: cellv1.ChangeRequestSpec{App: "wiki", Task: task.Name, Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}}}
	c := fakeClient(task, waits, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap},
		Data: map[string]string{health.Key: `{"checked":"` + now.Format(time.RFC3339) + `",` + okCell + `}`}})
	r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
	if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)}); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(waits), waits); err != nil || !strings.Contains(waits.Spec.Approval.Reason, "healthy again") {
		t.Errorf("its change: %+v %v", waits.Spec.Approval, err)
	}
}

// What the packer left for a person ends once a later build of the same app
// went in, though a person started the deploy: the ask is the platform's
// (E-843). Another source, an app of someone else and a deploy that is in
// place itself settle nothing, nor what a person wrote in.
func TestPackerAsksEndWithALaterBuild(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	deploy := func(name, url, stage string, age time.Duration) *cellv1.Deploy {
		return &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(now.Add(-age))},
			Spec:   cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: url}, Start: &cellv1.DeployStart{By: "anna", Name: "site"}},
			Status: cellv1.DeployStatus{Stage: stage}}
	}
	const repo = "https://git.example/o/site"
	failed := deploy("d1", repo, cellv1.DeployFailed, 3*time.Hour)
	const gone = "a later build of site went in"
	for name, tc := range map[string]struct {
		first *cellv1.Deploy
		later *cellv1.Deploy
		set   func(*cellv1.Task, *cellv1.Deploy)
		want  string
	}{
		"a later build went in":        {failed, deploy("d2", repo+".git", cellv1.DeployReady, time.Hour), nil, gone},
		"it still builds":              {failed, deploy("d2", repo, cellv1.DeployBuild, time.Hour), nil, ""},
		"an earlier one went in":       {failed, deploy("d2", repo, cellv1.DeployReady, 9*time.Hour), nil, ""},
		"another source":               {failed, deploy("d2", "https://git.example/o/else", cellv1.DeployReady, time.Hour), nil, ""},
		"run again from another place": {failed, deploy("d2", "https://git.example/o/moved", cellv1.DeployReady, time.Hour), func(_ *cellv1.Task, d *cellv1.Deploy) { d.Spec.Start.Follows = "d1" }, gone},
		"another person's own app":     {failed, deploy("d2", repo, cellv1.DeployReady, time.Hour), func(_ *cellv1.Task, d *cellv1.Deploy) { d.Spec.Start.Owner = "lea" }, ""},
		"it is in place itself":        {deploy("d1", repo, cellv1.DeployReady, 3*time.Hour), deploy("d2", repo, cellv1.DeployReady, time.Hour), nil, ""},
		"a person wrote in it":         {failed, deploy("d2", repo, cellv1.DeployReady, time.Hour), func(x *cellv1.Task, _ *cellv1.Deploy) { x.Status.Said = []string{"wait for me"} }, ""},
		"the packer asks a question":   {failed, deploy("d2", repo, cellv1.DeployReady, time.Hour), func(x *cellv1.Task, _ *cellv1.Deploy) { x.Status.Phase = cellv1.RunWaitingForInput }, ""},
		"a person's question":          {failed, deploy("d2", repo, cellv1.DeployReady, time.Hour), func(x *cellv1.Task, _ *cellv1.Deploy) { x.Spec.Kind, x.Labels = "ask", nil }, ""},
	} {
		later := tc.later.DeepCopy()
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "d1-package", CreationTimestamp: metav1.NewTime(now.Add(-3 * time.Hour)), Labels: map[string]string{cellv1.LabelDeploy: "d1"}},
			Spec: cellv1.TaskSpec{Kind: "package", App: "site", Requester: cellv1.Requester{Kind: "Human", Name: "anna"}},
			Status: cellv1.TaskStatus{Phase: cellv1.RunFailed, Result: "it did not build",
				Todos: []cellv1.TaskTodo{{ID: 1, Title: "Start the build of site again", State: cellv1.TodoOpen}}}}
		if tc.set != nil {
			tc.set(task, later)
		}
		waits := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "waits"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval},
			Spec: cellv1.ChangeRequestSpec{App: "site", Task: task.Name, Requester: cellv1.Requester{Kind: "Agent", Name: "packer"}}}
		c := fakeClient(task, tc.first.DeepCopy(), later, waits, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "site"}})
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var x cellv1.Task
		if err := errors.Join(c.Get(ctx, client.ObjectKeyFromObject(task), &x), c.Get(ctx, client.ObjectKeyFromObject(waits), waits)); err != nil {
			t.Fatal(err)
		}
		if d := x.Status.Todos[0]; (d.State == cellv1.TodoClosed) != (tc.want != "") || d.Note != tc.want || x.Status.Result != "it did not build" || waits.Spec.Approval.Decision != "" {
			t.Errorf("%s: %+v, change %+v", name, d, waits.Spec.Approval)
		}
		if packing(&x) && tc.want == "" && res.RequeueAfter == 0 {
			t.Errorf("%s: never looked at again", name)
		}
	}
}

// A diagnosis the platform asked for that failed, such as while no AI provider
// answered, is looked into again an hour later while its problem is open, at
// most twice (E-1055); one that still waits for its next try ends with its
// problem. What a person stopped or wrote in is theirs.
func TestFailedDiagnosisIsLookedIntoAgain(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) *metav1.Time { at := metav1.NewTime(now.Add(-d)); return &at }
	app := func(phase cellv1.Phase, ready metav1.ConditionStatus) client.Object {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Status: cellv1.AppStatus{Phase: phase,
			Conditions: []metav1.Condition{{Type: condReady, Status: ready, LastTransitionTime: *ago(3 * time.Hour)}}}}
	}
	down, well := app(cellv1.PhaseNeedsAttention, metav1.ConditionFalse), app(cellv1.PhaseReady, metav1.ConditionTrue)
	patched := app(cellv1.PhaseReady, metav1.ConditionTrue).(*cellv1.App)
	patched.Status.Conditions = append(patched.Status.Conditions, metav1.Condition{Type: condParts, Status: metav1.ConditionTrue, LastTransitionTime: *ago(time.Minute)})
	outage := "Cause: " + healthCause(now.Add(-4*time.Hour)) + "\n\nReady=False"
	failedRun := cellv1.TaskRun{Number: 1, Phase: cellv1.RunFailed}
	waiting := func(x *cellv1.Task) {
		x.Status.Phase, x.Status.FinishedAt, x.Status.Waits = cellv1.RunPending, nil, &cellv1.TaskWaits{Reason: cellv1.WaitAway, Until: metav1.NewTime(now.Add(time.Hour))}
	}
	for name, tc := range map[string]struct {
		app   client.Object
		cell  string
		input string
		set   func(*cellv1.Task)
		want  cellv1.RunPhase // "" for as it was
	}{
		"the app is still down":         {down, "ok", outage, nil, cellv1.RunPending},
		"the app is well again":         {well, "ok", outage, nil, ""},
		"it failed just now":            {down, "ok", outage, func(x *cellv1.Task) { x.Status.FinishedAt = ago(time.Minute) }, ""},
		"it failed days ago":            {down, "ok", outage, func(x *cellv1.Task) { x.Status.FinishedAt = ago(50 * time.Hour) }, ""},
		"looked into again once":        {down, "ok", outage, func(x *cellv1.Task) { x.Status.Runs = []cellv1.TaskRun{failedRun} }, cellv1.RunPending},
		"looked into again twice":       {down, "ok", outage, func(x *cellv1.Task) { x.Status.Runs = []cellv1.TaskRun{failedRun, failedRun} }, ""},
		"a person stopped it":           {down, "ok", outage, func(x *cellv1.Task) { x.Status.Stopped = &cellv1.TaskStop{By: "anna"} }, ""},
		"a person wrote in it":          {down, "ok", outage, func(x *cellv1.Task) { x.Status.Said = []string{"I am on it"} }, ""},
		"it succeeded":                  {down, "ok", outage, func(x *cellv1.Task) { x.Status.Phase = cellv1.RunSucceeded }, ""},
		"its agent is gone":             {down, "ok", outage, func(x *cellv1.Task) { x.Status.Assignee = "cell-agent-old.old-1" }, ""},
		"the cell is degraded":          {well, "degraded", "", nil, cellv1.RunPending},
		"the cell is well again":        {well, "ok", "", nil, ""},
		"it waits, the app is down":     {down, "ok", outage, waiting, ""},
		"it waits, the app is well":     {well, "ok", outage, waiting, cellv1.RunFailed},
		"it waits, a part came back":    {patched, "ok", outage, waiting, ""},
		"a person wrote while it waits": {well, "ok", outage, func(x *cellv1.Task) { waiting(x); x.Status.Queued = []cellv1.TaskReply{{By: "anna", Text: "why?"}} }, ""},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "wiki-diagnose-1", CreationTimestamp: *ago(4 * time.Hour)},
			Spec:   cellv1.TaskSpec{Kind: "diagnose", App: "wiki", Input: tc.input, Requester: cellv1.Requester{Kind: "Operator"}},
			Status: cellv1.TaskStatus{Phase: cellv1.RunFailed, Assignee: "cell-agent-ops.ops-1", FinishedAt: ago(2 * time.Hour), Result: "The agent stopped."}}
		if tc.input == "" {
			task.Name, task.Spec.App = cellIncident+"1", ""
		}
		if tc.set != nil {
			tc.set(task)
		}
		c := fakeClient(task, tc.app.DeepCopyObject().(client.Object), &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}, Spec: cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{"*"}}},
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap},
				Data: map[string]string{health.Key: `{"checked":"` + now.Format(time.RFC3339) + `","state":"` + tc.cell + `","findings":[]}`}})
		r := &TodoReconciler{Client: c, Reader: c, Now: func() time.Time { return now }}
		before := task.Status.Phase
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(task)})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var x cellv1.Task
		if err := c.Get(ctx, client.ObjectKeyFromObject(task), &x); err != nil {
			t.Fatal(err)
		}
		want := tc.want
		if want == "" {
			want = before
		}
		if x.Status.Phase != want {
			t.Errorf("%s: %s, want %s", name, x.Status.Phase, want)
		}
		switch tc.want {
		case cellv1.RunPending:
			if r := x.Status.Reply; r == nil || r.By != operatorName || len(x.Status.Runs) != len(task.Status.Runs)+1 || !ours(&x) {
				t.Errorf("%s: goes on as %+v", name, x.Status)
			}
		case cellv1.RunFailed:
			if x.Status.Waits != nil || x.Status.Stopped == nil || !strings.HasPrefix(x.Status.Stopped.Why, "the app has been healthy") {
				t.Errorf("%s: ended as %+v", name, x.Status)
			}
		}
		if name == "it failed just now" && res.RequeueAfter == 0 {
			t.Errorf("%s: never looked at again", name)
		}
	}
}
