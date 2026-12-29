package controller

import (
	"context"
	"strconv"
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

func warning(id string, layer health.Layer, component string, since time.Time) health.Finding {
	return health.Finding{Result: health.Result{ID: id, Layer: layer, Component: component, Severity: health.Warn, Detail: "detail of " + id, Notify: true}, Since: since}
}

// The cell's warnings open one task per cause (E-460): several of a kind
// share one, a backup that fails with its target is the target's, and a
// cause that comes back within the day keeps its task. One that has not
// lasted its grace, and any while the cell is degraded, opens none.
func TestFindingsOpenOneTaskPerCause(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	c := fakeClient()
	h := &HealthChecker{Client: c, Reader: c}
	early := warning("disk/m1", health.Machine, "m1", now.Add(-time.Minute))
	early.Grace = time.Hour
	st := health.Status{State: health.StateDegraded, Findings: []health.Finding{
		warning("mail/dns/MX/example.com", health.Platform, "mail", now), warning("mail/dns/TXT/example.com", health.Platform, "mail", now),
		warning("backup-target", health.Platform, "backups", now), warning("backup/app-wiki", health.App, "wiki", now), warning("backup/mail", health.Platform, "mail", now),
		early, warning("platform-db-backup", health.Platform, "cell-db", now), warning("identity-db-backup", health.Platform, "identity-db", now)}}
	count := func() int {
		t.Helper()
		if _, err := h.handOver(ctx, &st, now); err != nil {
			t.Fatal(err)
		}
		var l cellv1.TaskList
		if err := c.List(ctx, &l); err != nil {
			t.Fatal(err)
		}
		return len(l.Items)
	}
	if n := count(); n != 0 {
		t.Fatalf("%d tasks beside the incident's", n)
	}
	st.State = health.StateOK
	if n := count(); n != 2 {
		t.Fatalf("%d tasks, want one for the mail and one for the target: %+v", n, st.Findings)
	}
	f := st.Findings
	if f[0].Task == "" || f[0].Task != f[1].Task || f[2].Task == "" || f[3].Task != f[2].Task || f[4].Task != f[2].Task || f[5].Task != "" ||
		f[6].Task != f[2].Task || f[7].Task != f[2].Task {
		t.Errorf("tasks of the findings: %+v", f)
	}
	// With a target that answers, the platform's databases share one.
	own := health.Status{State: health.StateOK, Findings: []health.Finding{warning("platform-db-backup", health.Platform, "cell-db", now), warning("identity-db-backup", health.Platform, "identity-db", now)}}
	if _, err := (&HealthChecker{Client: fakeClient()}).handOver(ctx, &own, now); err != nil || own.Findings[0].Task == "" || own.Findings[0].Task != own.Findings[1].Task {
		t.Errorf("the platform's databases: %v %+v", err, own.Findings)
	}
	var mail cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: f[0].Task}, &mail); err != nil || mail.Spec.App != "" || mail.Annotations[cellv1.AnnotationFinding] == "" ||
		!strings.Contains(mail.Spec.Input, "detail of mail/dns/MX/example.com") || !strings.Contains(mail.Spec.Input, "detail of mail/dns/TXT/example.com") {
		t.Errorf("the mail's task: %v %+v", err, mail)
	}
	// It went and came back the same day, then a day later.
	mail.CreationTimestamp = metav1.NewTime(now)
	if err := c.Update(ctx, &mail); err != nil {
		t.Fatal(err)
	}
	now = now.Add(20 * time.Hour)
	st.Findings = []health.Finding{warning("mail/mta-sts", health.Platform, "mail", now)}
	if n := count(); n != 2 || st.Findings[0].Task != mail.Name {
		t.Errorf("%d tasks, the one that came back has %q", n, st.Findings[0].Task)
	}
	now = now.Add(20 * time.Hour)
	st.Findings = []health.Finding{warning("mail/mta-sts", health.Platform, "mail", now)}
	if n := count(); n != 3 {
		t.Errorf("%d tasks a day later", n)
	}
	// One whose task ended opens a new one the same day: the ended task
	// wakes nobody (E-460).
	var later cellv1.Task
	if err := c.Get(ctx, client.ObjectKey{Name: st.Findings[0].Task}, &later); err != nil {
		t.Fatal(err)
	}
	later.CreationTimestamp = metav1.NewTime(now)
	if err := c.Update(ctx, &later); err != nil {
		t.Fatal(err)
	}
	later.Status.Phase = cellv1.RunSucceeded
	if err := c.Status().Update(ctx, &later); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	st.Findings = []health.Finding{warning("mail/mta-sts", health.Platform, "mail", now)}
	if n := count(); n != 4 || st.Findings[0].Task == later.Name {
		t.Errorf("%d tasks, the one back after its task ended has %q", n, st.Findings[0].Task)
	}
	// None of them is the task of an incident that starts now.
	if err := h.askAgent(ctx, health.Status{State: health.StateDegraded, Since: now, Findings: st.Findings}); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKey{Name: "diagnose-cell-" + strconv.FormatInt(now.Unix(), 10)}, &cellv1.Task{}); err != nil {
		t.Errorf("the incident's task: %v", err)
	}
}

// A forecast that comes and goes is looked into once (E-1253, found on the
// test cell, where the same disk woke an agent twice within 45 minutes): back
// within the week it waits, unless it is worse, lasts a day, or its diagnosis
// came to nothing.
func TestForecastBackSoonWakesNobody(t *testing.T) {
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Second)
	for name, c := range map[string]struct {
		back, lasts  time.Duration
		level, tasks int
		phase        cellv1.RunPhase
		broken       bool
	}{
		"back after 45 minutes":              {back: 45 * time.Minute, lasts: time.Hour, tasks: 1},
		"back the next day":                  {back: 26 * time.Hour, lasts: 10 * time.Hour, tasks: 1},
		"back and worse":                     {back: 45 * time.Minute, level: 2, tasks: 2},
		"back and it lasts":                  {back: 45 * time.Minute, lasts: 24 * time.Hour, tasks: 2},
		"back after more than a week":        {back: 8 * 24 * time.Hour, tasks: 2},
		"back after a diagnosis that failed": {back: 45 * time.Minute, phase: cellv1.RunFailed, tasks: 2},
		"back, and no forecast":              {back: 45 * time.Minute, broken: true, tasks: 2},
	} {
		c0 := fakeClient()
		h := &HealthChecker{Client: c0, Reader: c0}
		hand := func(level int, since, now time.Time) []cellv1.Task {
			t.Helper()
			f := warning("disk/m1", health.Machine, "m1", since)
			f.Level, f.Ahead = level, !c.broken
			st := health.Status{State: health.StateOK, Findings: []health.Finding{f}}
			var l cellv1.TaskList
			if _, err := h.handOver(ctx, &st, now); err != nil {
				t.Fatal(err)
			}
			if err := c0.List(ctx, &l); err != nil {
				t.Fatal(err)
			}
			return l.Items
		}
		first := hand(1, start, start)
		if len(first) != 1 {
			t.Fatalf("%s: %d tasks for a new one", name, len(first))
		}
		first[0].CreationTimestamp = metav1.NewTime(start)
		if err := c0.Update(ctx, &first[0]); err != nil {
			t.Fatal(err)
		}
		first[0].Status.Phase = cellv1.RunSucceeded
		if c.phase != "" {
			first[0].Status.Phase = c.phase
		}
		if err := c0.Status().Update(ctx, &first[0]); err != nil {
			t.Fatal(err)
		}
		back := start.Add(c.back)
		if n := len(hand(max(1, c.level), back, back.Add(c.lasts))); n != c.tasks {
			t.Errorf("%s: %d tasks, want %d", name, n, c.tasks)
		}
	}
}

// The mail of a warning's task waits for the agent: it goes out once, when
// something needs a person, and not at all for what the agent solved
// (E-460).
func TestFindingMailsOnlyWhatNeedsAPerson(t *testing.T) {
	ctx := context.Background()
	t0 := time.Now().UTC().Truncate(time.Second)
	m := cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}
	ended := func(p cellv1.RunPhase, summary string) func(*cellv1.Task) {
		return func(t *cellv1.Task) {
			t.Status.Phase = p
			t.Status.Answer = &cellv1.TaskAnswer{Summary: summary}
			t.Status.Result = summary
		}
	}
	change := func(phase cellv1.RunPhase, warned string) *cellv1.ChangeRequest {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "c"}, Spec: cellv1.ChangeRequestSpec{App: "wiki", Task: "t"}, Status: cellv1.ChangeRequestStatus{Phase: phase}}
		if warned != "" {
			cr.Annotations = map[string]string{WarnedAnnotation: warned}
		}
		return cr
	}
	for _, tc := range []struct {
		name   string
		status func(*cellv1.Task)
		open   bool // the warning is still open
		age    time.Duration
		ready  metav1.ConditionStatus
		change *cellv1.ChangeRequest
		mail   string // what the mail says, "" for none
		mark   string // the mark without a mail
		told   bool   // someone who works here told of it (E-892)
		noMail bool   // there is no mail server
	}{
		{name: "told of and at work", told: true},
		{name: "told of and solved", told: true, status: ended(cellv1.RunSucceeded, "It loads again."), mark: solved},
		{name: "told of and a yes is missing", told: true, status: ended(cellv1.RunSucceeded, "Needs more room."), change: change(cellv1.RunWaitingForApproval, ""), mail: "a change to wiki that waits for your approval"},
		{name: "told of and not solved", told: true, status: ended(cellv1.RunFailed, "no model"), mail: "could not solve it"},
		{name: "at work", open: true},
		{name: "solved", status: ended(cellv1.RunSucceeded, "Raised the limit."), mark: solved},
		{name: "harmless, says the agent", status: ended(cellv1.RunSucceeded, "Nothing to do."), open: true, age: 2 * time.Hour},
		{name: "still there a day later", status: ended(cellv1.RunSucceeded, "Nothing to do."), open: true, age: 25 * time.Hour, mail: "still there a day later"},
		{name: "asks", status: ended(cellv1.RunWaitingForInput, "Which provider?"), open: true, mail: "a question for you: Which provider?"},
		{name: "a change waits", status: ended(cellv1.RunSucceeded, "Needs more room."), open: true, change: change(cellv1.RunWaitingForApproval, ""), mail: "a change to wiki that waits for your approval"},
		{name: "a change that mailed itself", status: ended(cellv1.RunSucceeded, "It failed."), open: true, change: change(cellv1.RunFailed, "end"), mark: "with change c"},
		{name: "failed", status: ended(cellv1.RunFailed, "no model"), open: true, mail: "could not solve it"},
		{name: "nobody took it", open: true, age: 2 * time.Hour, mail: "No agent has solved it"},
		{name: "nowhere to tell it, for days", status: ended(cellv1.RunFailed, "no model"), open: true, age: 50 * time.Hour, noMail: true},
		{name: "nowhere to tell it until it was over", status: ended(cellv1.RunFailed, "no model"), age: 50 * time.Hour, noMail: true, mark: solved},
		{name: "the app went down", open: true, ready: metav1.ConditionFalse, mail: "does not answer any more"},
	} {
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t", CreationTimestamp: metav1.NewTime(t0.Add(-tc.age)), Annotations: map[string]string{cellv1.AnnotationFinding: "memory/app-wiki"}},
			Spec: cellv1.TaskSpec{Kind: "diagnose", App: "wiki", Requester: cellv1.Requester{Kind: "Operator"}, Input: "Cause: wiki is near its memory limit, found 2026-12-11T01:00:00Z\n\nx"}}
		if tc.told {
			task.Annotations = map[string]string{cellv1.AnnotationReported: "Mia"}
		}
		if tc.status != nil {
			tc.status(task)
		}
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Title: "The Wiki"}}
		if tc.ready != "" {
			app.Status.Conditions = []metav1.Condition{{Type: condReady, Status: tc.ready}}
		}
		findings := "[]"
		if tc.open {
			findings = `[{"id":"memory/app-wiki","task":"t"}]`
		}
		objs := []client.Object{task, app,
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.com"}},
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: health.ConfigMap},
				Data: map[string]string{health.Key: `{"state":"ok","checked":"` + t0.Format(time.RFC3339) + `","findings":` + findings + `}`}}}
		if !tc.noMail {
			objs = append(objs, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: m.Data()})
		}
		if tc.change != nil {
			objs = append(objs, tc.change)
		}
		c := fakeClient(objs...)
		var mails []string
		r := &WarningReconciler{Client: c, Reader: c, Now: func() time.Time { return t0 },
			Recipients: func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "it@example.com"}}, nil },
			Send: func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
				mails = append(mails, subject+"|"+body)
				return nil
			}}
		again := false
		for range 2 {
			res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "t"}})
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			again = res.RequeueAfter > 0
		}
		var got cellv1.Task
		if err := c.Get(ctx, client.ObjectKey{Name: "t"}, &got); err != nil {
			t.Fatal(err)
		}
		mark := got.Annotations[WarnedAnnotation]
		switch {
		case tc.mail != "":
			if len(mails) != 1 || !strings.HasPrefix(mails[0], "The Wiki is near its memory limit|") || !strings.Contains(mails[0], tc.mail) ||
				!strings.Contains(mails[0], "https://console.example.com/agents/t") || mark != t0.Format(time.RFC3339) {
				t.Errorf("%s: mails %q, mark %q", tc.name, mails, mark)
			}
		case len(mails) != 0 || mark != tc.mark || again != (tc.mark == ""):
			t.Errorf("%s: mails %q, mark %q, looks again %v", tc.name, mails, mark, again)
		}
	}
}
