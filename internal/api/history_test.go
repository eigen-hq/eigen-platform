package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func (f *fakeIdentity) SignIns(_ context.Context, clients []string, since time.Time) ([]keycloak.SignIn, error) {
	var out []keycloak.SignIn
	for _, e := range f.signIns {
		if !e.At.Before(since) && slices.Contains(clients, e.Client) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeIdentity) SignInsOf(_ context.Context, id string) ([]keycloak.SignIn, error) {
	return slices.DeleteFunc(slices.Clone(f.signIns), func(e keycloak.SignIn) bool { return e.UserID != id }), nil
}

// decode reads a body the harness decoded into v.
func decode(t *testing.T, body, v any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

// Spend per day are the days of the budget month in the cell's zone, and
// this month's add up to what the budget counts (E-533).
func TestModelsSpend(t *testing.T) {
	zone := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}, Data: map[string]string{"timeZone": "Europe/Berlin"}}
	budget := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget},
		Data: map[string]string{cell.BudgetKey: `{"currency":"EUR","monthly":50,"prices":{"m1":{"input":1,"output":10}}}`}}
	h := newHarness(t, zone, budget)
	mem := &store.Memory{}
	h.server.Usage = mem
	ctx := context.Background()
	// The harness's now is 2026-11-19 12:00 UTC, 13:00 in Berlin.
	at := func(s string) time.Time { t, _ := time.Parse(time.RFC3339, s); return t }
	for i, u := range []store.Usage{
		{Agent: "ops", Model: "m1", Tokens: store.Tokens{Input: 1_000_000, Output: 100_000}, At: at("2026-11-19T10:00:00Z")},
		{Agent: "ops", Model: "m1", Tokens: store.Tokens{Input: 1_000_000}, At: at("2026-10-31T23:30:00Z")}, // November 1 in Berlin
		{Agent: "ops", Model: "m1", Tokens: store.Tokens{Input: 2_000_000}, At: at("2026-10-31T22:30:00Z")}, // still October 31
	} {
		u.Task, u.Seq = "t", i
		if err := mem.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if err := mem.RecordGatewayUsage(ctx, []store.GatewayUsage{
		{Account: cell.AppAccountPrefix + "shop", Model: "m1", Tokens: store.Tokens{Output: 100_000}, At: at("2026-11-18T12:00:00Z")},
		{Account: cell.ClientPrefix + "x", Model: "dear", At: at("2026-11-18T12:00:00Z")},
	}); err != nil {
		t.Fatal(err)
	}

	if code, _ := h.do("GET", "/v0/models/spend", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads spend: %d", code)
	}
	code, body := h.do("GET", "/v0/models/spend", "agent", nil)
	if code != 200 {
		t.Fatalf("spend: %d %v", code, body)
	}
	var v modelsSpend
	decode(t, body, &v)
	if v.Currency != "EUR" || v.TimeZone != "Europe/Berlin" || v.Monthly != 50 || len(v.ThisMonth) != 19 || len(v.LastMonth) != 31 || !slices.Equal(v.Unpriced, []string{"dear"}) {
		t.Fatalf("spend: %+v", v)
	}
	for _, tc := range []struct {
		got         spendDay
		day         string
		agents, all float64
	}{
		{v.ThisMonth[0], "2026-10-31T23:00:00Z", 1, 1},
		{v.ThisMonth[17], "2026-11-17T23:00:00Z", 0, 1},
		{v.ThisMonth[18], "2026-11-18T23:00:00Z", 2, 2},
		{v.LastMonth[0], "2026-09-30T22:00:00Z", 0, 0},
		{v.LastMonth[30], "2026-10-30T23:00:00Z", 2, 2},
	} {
		if !tc.got.Day.Equal(at(tc.day)) || tc.got.Agents != tc.agents || tc.got.All != tc.all {
			t.Errorf("%s: %+v, want agents %v, all %v", tc.day, tc.got, tc.agents, tc.all)
		}
	}
	sum := 0.0
	for _, d := range v.ThisMonth {
		sum += d.Agents
	}
	if _, body := h.do("GET", "/v0/models/budget", "admin", nil); field(body, "spent", "all") != sum {
		t.Errorf("the days add up to %v, the budget counts %v", sum, field(body, "spent", "all"))
	}
	// Per account and model (E-566): this month only, the most spent
	// first; an unpriced model with its tokens and nothing spent. Together
	// they are the month's spend. The agent works on notes and reads
	// only its use: none.
	if len(v.Models) != 0 {
		t.Errorf("the agent of notes reads %+v", v.Models)
	}
	_, body = h.do("GET", "/v0/models/spend", "admin", nil)
	decode(t, body, &v)
	want := []modelSpend{
		{Account: cell.AgentPrefix + "ops", Model: "m1", Spent: 3, Tokens: 2_100_000},
		{Account: cell.AppAccountPrefix + "shop", Model: "m1", Spent: 1, Tokens: 100_000},
		{Account: cell.ClientPrefix + "x", Model: "dear"},
	}
	if !slices.Equal(v.Models, want) {
		t.Errorf("per model: %+v", v.Models)
	}
	total, all := 0.0, 0.0
	for _, m := range v.Models {
		total += m.Spent
	}
	for _, d := range v.ThisMonth {
		all += d.All
	}
	if total != all {
		t.Errorf("per model %v, per day %v", total, all)
	}
}

// Tokens per account and day, and how the last 24 hours compare with the
// usual day: the account that grew comes first (E-533).
func TestModelsTokens(t *testing.T) {
	h := newHarness(t)
	mem := &store.Memory{}
	h.server.Usage = mem
	ctx := context.Background()
	now := h.server.now()
	if err := mem.RecordGatewayUsage(ctx, []store.GatewayUsage{
		{Account: cell.AppAccountPrefix + "shop", Model: "m1", Tokens: store.Tokens{Input: 6000, Output: 1000}, At: now.Add(-3 * 24 * time.Hour)},
		{Account: cell.AppAccountPrefix + "shop", Model: "m1", Tokens: store.Tokens{Input: 2000, Output: 1000}, At: now.Add(-time.Hour)},
		// Too little a usual day to compare with.
		{Account: cell.ClientPrefix + "laptop", Model: "m1", Tokens: store.Tokens{Input: 7}, At: now.Add(-2 * 24 * time.Hour)},
		{Account: cell.ClientPrefix + "laptop", Model: "m1", Tokens: store.Tokens{Input: 500}, At: now.Add(-time.Hour)},
		{Account: cell.AppAccountPrefix + "notes", Model: "m1", Tokens: store.Tokens{Input: 10}, At: now.Add(-20 * 24 * time.Hour)},
		{Account: cell.AppAccountPrefix + "notes", Model: "m1", Tokens: store.Tokens{Input: 99}, At: now.Add(-40 * 24 * time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := mem.RecordUsage(ctx, store.Usage{Task: "t", Agent: "ops", Model: "m1", Tokens: store.Tokens{Input: 40, Output: 10}, At: now.Add(-2 * time.Hour)}); err != nil {
		t.Fatal(err)
	}

	code, body := h.do("GET", "/v0/models/tokens", "admin", nil)
	if code != 200 {
		t.Fatalf("tokens: %d %v", code, body)
	}
	var v modelsTokens
	decode(t, body, &v)
	var names []string
	for _, a := range v.Accounts {
		names = append(names, a.Account)
	}
	if !v.Since.Equal(time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)) || !slices.Equal(names, []string{"app-shop", "client-laptop", "cell-agent-ops", "app-notes"}) {
		t.Fatalf("tokens: %v %v", v.Since, names)
	}
	shop := v.Accounts[0]
	if len(shop.Days) != 30 || shop.Days[29].Tokens != 3000 || shop.Days[26].Tokens != 7000 || shop.Last24h != 3000 || shop.UsualDay != 1000 || shop.Growth == nil || *shop.Growth != 3 {
		t.Errorf("shop: %+v", shop)
	}
	if laptop := v.Accounts[1]; laptop.Last24h != 500 || laptop.UsualDay != 1 || laptop.Growth != nil {
		t.Errorf("laptop: %+v", laptop)
	}
	if ops := v.Accounts[2]; ops.Last24h != 50 || ops.Growth != nil {
		t.Errorf("ops: %+v", ops)
	}
	if notes := v.Accounts[3]; notes.Days[9].Tokens != 10 || notes.Growth != nil || notes.Last24h != 0 {
		t.Errorf("notes: %+v", notes)
	}

	// The harness's agent works on a task about notes.
	_, body = h.do("GET", "/v0/models/tokens", "agent", nil)
	decode(t, body, &v)
	if len(v.Accounts) != 1 || v.Accounts[0].Account != "app-notes" {
		t.Errorf("an agent on notes reads %+v", v.Accounts)
	}
}

// An agent in a viewer's task reads none of them (E-234).
func TestHistoryForAViewersTask(t *testing.T) {
	viewers := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "viewer-ask", Annotations: map[string]string{assistantAnnotation: "false"}},
		Spec:   cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	h := newHarness(t, viewers)
	h.server.Identity.(*fakeIdentity).users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	h.server.Usage = &store.Memory{}
	h.agentTask = "viewer-ask"
	for _, path := range []string{"/v0/models/spend", "/v0/models/tokens", "/v0/sign-ins"} {
		if code, body := h.do("GET", path, "agent", nil); code != 403 {
			t.Errorf("%s in a viewer's task: %d %v", path, code, body)
		}
	}
}

// Sign-ins per UTC day from the identity's events, and who signed in to
// each app today (E-533).
func TestSignIns(t *testing.T) {
	h := newHarness(t, installed("notes", "oidc"), installed("shop", "oidc"))
	now := h.server.now()
	h.server.Identity.(*fakeIdentity).signIns = []keycloak.SignIn{
		{At: now.Add(-time.Hour), Client: "notes", UserID: "ann"},
		{At: now.Add(-2 * time.Hour), Client: "notes", UserID: "ann"},
		{At: now.Add(-3 * time.Hour), Client: "notes", UserID: "bob"},
		{At: now.Add(-time.Hour), Client: "shop", UserID: "ann"},
		{At: now.Add(-time.Hour), Client: keycloak.ConsoleClient, UserID: "cy"},
		{At: now.Add(-time.Hour), Client: "cell-api", UserID: "agent"},
		{At: now.Add(-time.Hour), Client: "shop", Failed: true},
		{At: now.Add(-48 * time.Hour), Client: "shop", UserID: "bob"},
	}
	if code, _ := h.do("GET", "/v0/sign-ins", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads sign-ins: %d", code)
	}
	code, body := h.do("GET", "/v0/sign-ins", "auditor", nil)
	if code != 200 {
		t.Fatalf("sign-ins: %d %v", code, body)
	}
	var v signInsView
	decode(t, body, &v)
	today, before := v.Days[29], v.Days[27]
	if len(v.Days) != 30 || today.SignIns != 5 || today.People != 3 || today.Failed != 1 || before.SignIns != 1 || before.People != 1 {
		t.Errorf("days: today %+v, two days ago %+v", today, before)
	}
	if !slices.Equal(v.Today, []appSignIns{{"notes", 2}, {"shop", 1}}) {
		t.Errorf("today: %+v", v.Today)
	}

	_, body = h.do("GET", "/v0/sign-ins", "agent", nil)
	decode(t, body, &v)
	if v.Days[29].SignIns != 3 || v.Days[29].Failed != 0 || !slices.Equal(v.Today, []appSignIns{{"notes", 2}}) {
		t.Errorf("an agent on notes reads %+v %+v", v.Days[29], v.Today)
	}
}

// An app that uses the models far more than on its usual day gets an
// agent's look without anyone asking, once a day (E-589).
func TestAIUnusual(t *testing.T) {
	h := newHarness(t)
	mem := &store.Memory{}
	h.server.Usage = mem
	ctx := context.Background()
	now := h.server.now()
	use := func(app string, before, today int64) {
		t.Helper()
		if err := mem.RecordGatewayUsage(ctx, []store.GatewayUsage{
			{Account: cell.AppAccountPrefix + app, Model: "m1", Tokens: store.Tokens{Input: before}, At: now.Add(-3 * 24 * time.Hour)},
			{Account: cell.AppAccountPrefix + app, Model: "m1", Tokens: store.Tokens{Input: today}, At: now.Add(-time.Hour)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	use("jump", 700_000, 300_000) // three times its usual 100,000
	use("steady", 700_000, 250_000)
	use("small", 14_000, 100_000) // many times, and too little to look into
	use("fresh", 0, 900_000)      // no usual day yet
	for range 2 {
		if err := h.server.aiCap(ctx, cell.Protection{}); err != nil {
			t.Fatal(err)
		}
	}
	var tasks cellv1.TaskList
	if err := h.kube.List(ctx, &tasks); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range tasks.Items {
		if strings.Contains(x.Name, "-ai-cap-") {
			got = append(got, x.Spec.App+": "+strings.SplitN(x.Spec.Input, "\n", 2)[0])
		}
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "jump: Cause: the app spent 300000 tokens on models in the last 24 hours, 3 times its usual day of 100000") {
		t.Errorf("tasks: %q", got)
	}
}
