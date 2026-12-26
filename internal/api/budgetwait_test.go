package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// spending is a cell in Berlin at noon on 21 December whose agents spent 1 USD
// per million tokens they read, and the people and tasks of these tests.
func spending(t *testing.T, budget string, objs ...client.Object) (*harness, *store.Memory, *time.Time) {
	t.Helper()
	h := newHarness(t, append(objs,
		config(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: `{"configured":true,"model":"anthropic/m1","providers":[{"name":"anthropic","provider":"anthropic","model":"m1"}]}`}),
		config(cell.Budget, map[string]string{cell.BudgetKey: budget}),
		config(cell.Updates, map[string]string{"timeZone": "Europe/Berlin"}))...)
	h.agentTask = ""
	now := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	h.server.Now = func() time.Time { return now }
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Usage = mem, mem
	id := h.server.Identity.(*fakeIdentity)
	for name, full := range map[string]string{"anna": "Anna Berger", "ben": "Ben Koch", "clara": "Clara Vogt"} {
		id.users[name] = keycloak.User{UID: "uid-" + name, Username: name, Name: full, Groups: []string{cell.AdminGroup}, Active: true}
	}
	id.groups["sales"], id.structure["sales"] = []string{"anna"}, keycloak.Group{Kind: keycloak.KindDepartment, Title: "Sales"}
	return h, mem, &now
}

// spend has agent spend at once for person, "" for the platform.
func spend(t *testing.T, mem *store.Memory, agent, person string, dollars float64, at time.Time) {
	t.Helper()
	if err := mem.RecordUsage(context.Background(), store.Usage{Task: agent + "/" + person, Call: fmt.Sprint(at, dollars), Agent: agent, Requester: person,
		Model: "m1", Input: int64(dollars * 1e6), At: at}); err != nil {
		t.Fatal(err)
	}
}

// askedBy is a task of a person that its agent works on; "" is the platform's.
func askedBy(name, person string) *cellv1.Task {
	t := pendingTask(name)
	t.UID = types.UID("uid-" + name)
	t.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount, From: new(int32)}
	if person != "" {
		t.Spec.Kind, t.Spec.App, t.Spec.Input = "ask", "", "How much leave do I have?"
		t.Spec.Requester, t.Status.For = cellv1.Requester{Kind: "Human", Name: person, ID: "uid-" + person}, RoleAdmin
	}
	return t
}

// A run stopped at the budget waits for the first of the next month where the
// company is, however long that takes, and goes on at once when an admin sets
// another budget (E-1037). It counts for no other wait, and no other for it.
func TestBudgetWaits(t *testing.T) {
	h, _, now := spending(t, `{"currency":"USD","monthly":40}`, askedBy("asked", "anna"))
	stop := func(reason string) any {
		t.Helper()
		code, body := h.do("POST", "/v0/tasks/asked/finish", "agent", map[string]any{"result": "The agent stopped.", "failed": true, "again": map[string]any{"reason": reason}})
		if code != 200 {
			t.Fatalf("stopped by %s: %d %v", reason, code, body)
		}
		return body
	}
	goOn := func() {
		t.Helper()
		if code, body := h.do("POST", "/v0/tasks/asked/claim", "agent", nil); code != 200 {
			t.Fatalf("goes on: %d %v", code, body)
		}
	}
	stop("away")
	goOn()
	*now = now.Add(time.Hour)
	since := now.UTC().Format(time.RFC3339)
	for range 9 {
		body := stop("budget")
		if field(body, "phase") != "Pending" || field(body, "waits", "reason") != "budget" || field(body, "waits", "until") != "2026-12-31T23:00:00Z" ||
			field(body, "waits", "since") != since || !strings.Contains(field(body, "waits", "for").(string), "the next month") || field(body, "result") != "" {
			t.Fatalf("at the budget: %v, since %s", field(body, "waits"), since)
		}
		goOn()
		*now = now.Add(20 * time.Hour)
	}
	if w := field(stop("away"), "waits"); field(w, "since") != now.UTC().Format(time.RFC3339) || field(w, "until") != now.Add(5*time.Minute).UTC().Format(time.RFC3339) {
		t.Errorf("a provider away right after counts anew: %v", w)
	}
	goOn()
	stop("budget")
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": 60}); code != 200 {
		t.Fatalf("raise it: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/tasks/asked", "admin", nil); field(body, "waits", "until") != now.UTC().Format(time.RFC3339) {
		t.Errorf("after the budget was raised: %v", field(body, "waits"))
	}
}

// Each used-up budget that something waits for is one thing the admins decide:
// who waits, what still runs, and a yes that raises it far enough (E-1037).
func TestBudgetInbox(t *testing.T) {
	for name, tc := range map[string]struct {
		budget                    string
		id, title, means, label   string
		wantMonthly, wantOwn, dep float64
	}{
		"of all agents": {`{"currency":"USD","monthly":40}`,
			"budget:2026-12:all/:40", "The AI budget for this month is used up",
			"Anna Berger and Ben Koch wait for answers, and one job of the agents waits. With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running.",
			"Raise it to 70 USD a month", 70, 0, 0},
		"of an agent, whose share no longer fits": {`{"currency":"USD","monthly":45,"agents":{"ops":40}}`,
			"budget:2026-12:agent/ops:40", "The agent ops has used up its budget for this month",
			"Anna Berger and Ben Koch wait for answers, and one job of the agents waits. With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running. All AI together may then spend up to 70 USD a month; until now it was 45 USD.",
			"Raise it to 70 USD a month", 70, 70, 0},
		"of a department": {`{"currency":"USD","departments":{"sales":30}}`,
			"budget:2026-12:department/sales:30", "Sales has used up its AI budget for this month",
			"Anna Berger waits for an answer. With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running.",
			"Raise it to 60 USD a month", 0, 0, 60},
	} {
		t.Run(name, func(t *testing.T) {
			h, mem, now := spending(t, strings.TrimSuffix(tc.budget, "}")+`,"prices":{"m1":{"input":1,"output":1}}}`,
				askedBy("by-anna", "anna"), askedBy("again", "anna"), askedBy("by-ben", "ben"), askedBy("found", ""), askedBy("fine", "clara"))
			// 2 USD on each of the 20 days so far, three quarters of it for Anna.
			for day := 1; day <= 20; day++ {
				at := time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC)
				spend(t, mem, "ops", "anna", 1.5, at)
				spend(t, mem, "ops", "", 0.5, at)
			}
			items := func() (out []any) {
				t.Helper()
				code, body := h.do("GET", "/v0/inbox", "admin", nil)
				if code != 200 {
					t.Fatalf("inbox: %d %v", code, body)
				}
				for _, it := range field(body, "items").([]any) {
					if field(it, "kind") == "budget" {
						out = append(out, it)
					}
				}
				return out
			}
			// Nobody waits yet. That of all agents is said all the same: from now
			// on nobody gets an answer (E-1322).
			if got := items(); tc.dep == 0 && tc.wantOwn == 0 {
				if len(got) != 1 || field(got[0], "id") != tc.id || !strings.HasPrefix(field(got[0], "means").(string), "The agents answer nobody and repair nothing, and your apps get no answers from AI. ") {
					t.Fatalf("used up, and nobody waits: %v", got)
				}
			} else if len(got) != 0 {
				t.Fatalf("nothing waits yet: %v", got)
			}
			for _, task := range []string{"by-anna", "again", "by-ben", "found"} {
				if code, body := h.do("POST", "/v0/tasks/"+task+"/finish", "agent", map[string]any{"result": "Stopped.", "failed": true, "again": map[string]any{"reason": "budget"}}); code != 200 {
					t.Fatalf("%s: %d %v", task, code, body)
				}
			}
			got := items()
			if len(got) != 1 {
				t.Fatalf("one budget is one thing to decide: %v", got)
			}
			it, yes := got[0], nth(field(got[0], "actions"), 0)
			if field(it, "id") != tc.id || field(it, "title") != tc.title || field(it, "means") != tc.means || field(yes, "label") != tc.label || field(it, "at") != now.UTC().Format(time.RFC3339) {
				t.Errorf("%v\n%v\n%v\n%v", field(it, "id"), field(it, "title"), field(it, "means"), yes)
			}
			if field(yes, "operation") != "setModelsBudget" {
				t.Fatalf("the yes: %v", yes)
			}
			code, body := h.do("PUT", "/v0/models/budget", "admin", field(yes, "body"))
			if code != 200 {
				t.Fatalf("the yes: %d %v", code, body)
			}
			own, _ := field(body, "agents", "ops").(float64)
			dep, _ := field(body, "departments", "sales").(float64)
			if field(body, "monthly") != tc.wantMonthly || own != tc.wantOwn || dep != tc.dep {
				t.Errorf("after the yes: %v", body)
			}
			if got := items(); len(got) != 0 {
				t.Errorf("after the yes nothing is left to decide: %v", got)
			}
		})
	}
}

// What would last is one rule for the inbox and the budget's view (E-1037), at
// the pace the console draws the month with (projection in lib/spend.ts).
func TestEnough(t *testing.T) {
	for name, tc := range map[string]struct {
		days  []float64 // from the first of the month to today
		last  float64   // what last month cost
		first bool
		want  float64
	}{
		"nothing spent":                        {[]float64{0}, 0, false, 10},
		"three days in, too early to tell":     {[]float64{4, 4, 4}, 0, false, 20},
		"two a day in a month of 31 days":      {[]float64{2, 2, 2, 2, 1}, 0, false, 70},
		"a day that already cost more":         {[]float64{2, 2, 2, 2, 12}, 0, false, 80},
		"beyond 200 it goes in fifties":        {[]float64{10, 10, 10, 10, 10}, 0, false, 350},
		"beyond 1000 in hundreds":              {[]float64{40, 40, 40, 40, 40}, 0, false, 1400},
		"with none so far, last month counts":  {[]float64{1, 1, 1, 1, 1}, 90, true, 100},
		"with one already, last month is past": {[]float64{1, 1, 1, 1, 1}, 90, false, 40},
	} {
		t.Run(name, func(t *testing.T) {
			h, mem, now := spending(t, `{"currency":"USD","prices":{"m1":{"input":1,"output":1}}}`)
			*now = time.Date(2026, 12, len(tc.days), 11, 0, 0, 0, time.UTC)
			for i, dollars := range tc.days {
				spend(t, mem, "ops", "", dollars, time.Date(2026, 12, i+1, 8, 0, 0, 0, time.UTC))
			}
			spend(t, mem, "ops", "", tc.last, time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC))
			b := Budget{Prices: map[string]Price{"m1": {Input: 1, Output: 1}}}
			p, err := h.server.pace(context.Background(), b, time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.enough(p.now, tc.first); got != tc.want {
				t.Errorf("%v of %+v, want %v", got, p, tc.want)
			}
		})
	}
}

// An agent leaves a new task to another one that may take it and still has
// money, instead of having it wait (E-1037).
func TestOthersMay(t *testing.T) {
	fresh, begun := pendingTask("fresh"), askedBy("begun", "anna")
	fresh.Spec = cellv1.TaskSpec{Kind: "ask", Input: "Hello?", Requester: cellv1.Requester{Kind: "Human", Name: "anna", ID: "uid-anna"}}
	agent := func(name string, spec cellv1.AgentSpec) *cellv1.Agent {
		return &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID(name + "-1")}, Spec: spec}
	}
	takes := cellv1.AgentSpec{Kinds: []string{"ask"}, Apps: []string{"*"}}
	paused, other := takes, takes
	paused.Paused, other.Kinds = true, []string{"package"}
	h, mem, now := spending(t, `{"currency":"USD","agents":{"ops":5,"spare":5},"prices":{"m1":{"input":1,"output":1}}}`,
		fresh, begun, agent("asleep", paused), agent("packer", other), agent("spare", takes))
	may := func(task string) string {
		t.Helper()
		code, body := h.do("GET", "/v0/models?task="+task, "agent", nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", task, code, body)
		}
		return fmt.Sprint(field(body, "budgetReached") != "", " ", field(body, "othersMay"))
	}
	if got := may("fresh"); got != "false <nil>" {
		t.Errorf("with money: %s", got)
	}
	spend(t, mem, "ops", "", 5, *now)
	if a, b := may("fresh"), may("begun"); a != "true true" || b != "true <nil>" {
		t.Errorf("ops has none left, spare has: a new task %s, one under way %s", a, b)
	}
	spend(t, mem, "spare", "", 5, *now)
	if got := may("fresh"); got != "true <nil>" {
		t.Errorf("nobody has: %s", got)
	}
}

// The admins get a mail when a budget is used up, once per limit: raised and
// used up again, they are told again (E-1037).
func TestBudgetUsedUpMail(t *testing.T) {
	h, mem, now := spending(t, `{"currency":"USD","monthly":40,"prices":{"m1":{"input":1,"output":1}}}`,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()},
		config("cell-config", map[string]string{"domain": "example.org"}))
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{"anna": {Username: "anna", Email: "anna@example.org", Groups: []string{cell.AdminGroup}, Active: true}}
	var sent []string
	h.server.Send = func(_ context.Context, _ cell.Mail, _ []string, subject, body string) error {
		sent = append(sent, subject+"\n"+body)
		return nil
	}
	spent := 0.0
	upTo := func(dollars float64) (mails []string) {
		t.Helper()
		spend(t, mem, "ops", "", dollars-spent, *now)
		spent, sent = dollars, nil
		for range 2 {
			if err := h.server.warnBudget(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		return sent
	}
	raise := func(to float64) {
		t.Helper()
		if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": to}); code != 200 {
			t.Fatalf("raise: %d %v", code, body)
		}
		h.server.warning.Wait()
	}
	if got := upTo(34); len(got) != 1 || !strings.HasPrefix(got[0], "An AI budget is nearly used up\n") {
		t.Errorf("at 85 percent: %q", got)
	}
	got := upTo(40)
	if len(got) != 1 || !strings.HasPrefix(got[0], "An AI budget is used up\n") {
		t.Fatalf("used up: %q", got)
	}
	for _, want := range []string{"All AI together: 40.00 of 40.00 USD spent this month.", "waits and is not lost", "your apps, your backups and your updates", "raise the budget: what waits goes on at once", "https://console.example.org/ai"} {
		if !strings.Contains(strings.Join(strings.Fields(got[0]), " "), want) {
			t.Errorf("the mail does not say %q:\n%s", want, got[0])
		}
	}
	raise(60)
	if got := upTo(60); len(got) != 1 || !strings.Contains(got[0], "60.00 of 60.00") {
		t.Errorf("used up again after it was raised: %q", got)
	}
}
