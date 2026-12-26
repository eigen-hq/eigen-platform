package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Only keys from outside count, by what their sums grew; a sum below its
// last one counts in full, as the gateway started again.
func TestKeysGrown(t *testing.T) {
	last := map[series]sums{
		{"client-a", "m"}:       {input: 100, output: 10},
		{"client-b", "m"}:       {input: 500, cached: 400, output: 50},
		{"client-e", "m"}:       {input: 1000, cached: 100, written: 80, output: 5},
		{"cell-agent-ops", "m"}: {input: 1, output: 1},
	}
	now := map[series]sums{
		{"client-a", "m"}:       {input: 150, output: 10}, // grew
		{"client-b", "m"}:       {input: 20, output: 2},   // restarted
		{"client-e", "m"}:       {input: 2000, cached: 900, written: 160, output: 6},
		{"client-c", "x"}:       {input: 7, output: 0}, // new
		{"client-d", "m"}:       {input: 0, output: 0}, // nothing yet
		{"cell-agent-ops", "m"}: {input: 9, output: 9}, // agents report themselves
	}
	want := []store.GatewayUsage{
		{Account: "client-a", Model: "m", Tokens: store.Tokens{Input: 50}},
		{Account: "client-b", Model: "m", Tokens: store.Tokens{Input: 20, Output: 2}},
		{Account: "client-c", Model: "x", Tokens: store.Tokens{Input: 7}},
		// What was read from the cache is told apart, and so is what was
		// written there (E-1350).
		{Account: "client-e", Model: "m", Tokens: store.Tokens{Input: 1000, Cached: 800, Written: 80, Output: 1}},
	}
	if got := keysGrown(last, now); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := keysGrown(now, now); len(got) != 0 {
		t.Errorf("unchanged: %+v", got)
	}
}

// A key from outside with a budget is metered from the gateway, stops at
// its budget and goes on when it is raised (E-232).
func TestKeyBudget(t *testing.T) {
	var metrics string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(metrics)) }))
	defer gw.Close()
	line := func(account, model, kind string, v int) string {
		return fmt.Sprintf(`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="%s",gen_ai_request_model="%s",gen_ai_response_model="%s",route="r",account="%s"} %d`+"\n", kind, model, model, account, v)
	}
	serve := func(in, out int) {
		metrics = line("client-laptop", "m1", "input", in) + line("client-laptop", "m1", "output", out) +
			line("client-ci", "free", "input", in/100) + line("cell-agent-ops", "m1", "input", 5_000_000)
	}
	keys := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelKeys},
		Data: map[string]string{"laptop": "sha256:" + strings.Repeat("c", 64) + " 1764763200 admin-user", "ci": "sha256:" + strings.Repeat("d", 64) + " 1764763200 admin-user"}}
	status := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus},
		Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"model":"anthropic/m1","providers":[{"name":"anthropic","provider":"anthropic","model":"m1"}]}`}}
	budget := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}}
	mailSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}
	h := newHarness(t, keys, status, budget, mailSecret, config("cell-config", map[string]string{"domain": "example.org"}))
	h.server.ModelsMetrics = gw.URL
	mem := &store.Memory{}
	h.server.Usage = mem
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"ann": {Username: "ann", Email: "ann@example.org", Groups: []string{cell.AdminGroup}, Active: true},
	}
	var sent []string
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, _ string) error {
		sent = append(sent, to[0]+": "+subject)
		return nil
	}
	ctx := context.Background()
	stopped := func() string {
		t.Helper()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, &cm); err != nil {
			t.Fatal(err)
		}
		return cm.Annotations[cell.ModelKeysStopped]
	}
	var last map[series]sums
	tick := func() {
		t.Helper()
		next, err := h.server.meterKeys(ctx, last)
		if err != nil {
			t.Fatal(err)
		}
		last = next
		if err := h.server.stopKeysNow(ctx); err != nil {
			t.Fatal(err)
		}
		h.server.warning.Wait()
	}
	set := func(laptop float64) (int, any) {
		return h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "monthly": 10, "keys": map[string]any{"laptop": laptop},
			"prices": map[string]any{"m1": map[string]any{"input": 1, "output": 10}}})
	}

	if code, _ := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"keys": map[string]any{"nope": 1}}); code != 400 {
		t.Errorf("a budget for no key: %d", code)
	}
	if code, _ := set(0); code != 400 {
		t.Errorf("a budget of 0: %d", code)
	}
	if code, body := set(1); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}

	serve(100_000, 0)
	tick() // the first read only sets the sums
	serve(600_000, 10_000)
	tick() // 0.5 + 0.1
	_, body := h.do("GET", "/v0/models/budget", "admin", nil)
	if v := field(body, "spent", "keys", "laptop"); v != 0.6 || len(sent) != 0 || stopped() != "" {
		t.Fatalf("0.6 spent: %v %v %q", body, sent, stopped())
	}
	// ci used a model nobody knows the price of: it is named, and stops no
	// one (E-935).
	if fmt.Sprint(field(body, "spent", "unpriced")) != "[free]" || field(body, "spent", "all").(float64) < 0.6 {
		t.Errorf("unpriced: %v", body)
	}
	if reason, err := h.server.budgetReached(ctx, "ops", "m1"); err != nil || reason != "" {
		t.Errorf("an agent waits for a key's model: %q %v", reason, err)
	}

	serve(900_000, 10_000)
	tick() // 0.9: nearly
	if len(sent) != 1 || sent[0] != "ann@example.org: An AI budget is nearly used up" || stopped() != "" {
		t.Fatalf("at 80 percent: %v %q", sent, stopped())
	}
	serve(100_000, 0)
	tick() // the gateway started again: 0.1 more, 1.0 in all
	if stopped() != "laptop" {
		t.Fatalf("at the budget: %q", stopped())
	}
	_, body = h.do("GET", "/v0/models/keys", "admin", nil)
	if list, _ := body.([]any); len(list) != 2 || field(list[1], "name") != "laptop" || field(list[1], "stopped") != true || field(list[0], "stopped") != false {
		t.Errorf("list: %v", body)
	}
	if _, body = h.do("GET", "/v0/models/budget", "admin", nil); nth(field(body, "spent", "keysReached"), 0) != "laptop" {
		t.Errorf("view: %v", body)
	}

	if code, body := set(2); code != 200 || stopped() != "" {
		t.Fatalf("raised: %d %v %q", code, body, stopped())
	}
	if code, _ := h.do("DELETE", "/v0/models/keys/laptop", "admin", nil); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if b, err := h.server.budget(ctx); err != nil || len(b.Keys) != 0 {
		t.Errorf("its budget stays: %+v %v", b, err)
	}
}

// An app's model budget: the gateway meters its key, and at the budget the
// operator leaves it out (E-283).
func TestAppBudget(t *testing.T) {
	var metrics string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(metrics)) }))
	defer gw.Close()
	serve := func(in int) {
		metrics = fmt.Sprintf(`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",gen_ai_request_model="m1",gen_ai_response_model="m1",route="r",account="app-wiki"} %d`+"\n", in)
	}
	keys := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}}
	budget := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}}
	h := newHarness(t, keys, budget,
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}})
	h.server.ModelsMetrics = gw.URL
	h.server.Usage = &store.Memory{}
	ctx := context.Background()
	var last map[series]sums
	tick := func() {
		t.Helper()
		next, err := h.server.meterKeys(ctx, last)
		if err != nil {
			t.Fatal(err)
		}
		last = next
		if err := h.server.stopKeysNow(ctx); err != nil {
			t.Fatal(err)
		}
		h.server.warning.Wait()
	}
	stopped := func() string {
		t.Helper()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, &cm); err != nil {
			t.Fatal(err)
		}
		return cm.Annotations[cell.ModelAppsStopped]
	}
	prices := map[string]any{"m1": map[string]any{"input": 1, "output": 1}}
	if code, _ := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "apps": map[string]any{"plain": 1}, "prices": prices}); code != 400 {
		t.Errorf("an app that calls no model: %d", code)
	}
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "apps": map[string]any{"wiki": 1}, "prices": prices}); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}
	serve(100_000)
	tick() // the first read only sets the sums
	serve(600_000)
	tick()
	_, body := h.do("GET", "/v0/models/budget", "admin", nil)
	if v := field(body, "spent", "apps", "wiki"); v != 0.5 || stopped() != "" {
		t.Fatalf("0.5 spent: %v %q", body, stopped())
	}
	serve(1_200_000)
	tick()
	if _, body := h.do("GET", "/v0/models/budget", "admin", nil); fmt.Sprint(field(body, "spent", "appsReached")) != "[wiki]" || stopped() != "wiki" {
		t.Errorf("at the budget: %v %q", body, stopped())
	}
	// A higher budget lets it go on.
	if code, _ := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "apps": map[string]any{"wiki": 5}, "prices": prices}); code != 200 || stopped() != "" {
		t.Errorf("higher budget: %d %q", code, stopped())
	}
}

// People's own apps share one limit a month per person, closed until an
// admin sets it; what a person's apps spent stays when one is gone (E-492).
func TestOwnAppsLimit(t *testing.T) {
	var metrics string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(metrics)) }))
	defer gw.Close()
	serve := func(app string, in int) {
		metrics = fmt.Sprintf(`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",gen_ai_request_model="m1",gen_ai_response_model="m1",route="r",account="app-%s"} %d`+"\n", app, in)
	}
	app := func(name, owner string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Owner: owner, Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}}
	}
	first := app("first", "viewer-user")
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}}, first, app("second", "viewer-user"), app("other", "bob"))
	h.server.ModelsMetrics, h.server.Usage = gw.URL, &store.Memory{}
	ctx := context.Background()
	var last map[series]sums
	tick := func(want string) {
		t.Helper()
		next, err := h.server.meterKeys(ctx, last)
		if err != nil {
			t.Fatal(err)
		}
		last = next
		if err := h.server.stopKeysNow(ctx); err != nil {
			t.Fatal(err)
		}
		h.server.warning.Wait()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, &cm); err != nil {
			t.Fatal(err)
		}
		if got := cm.Annotations[cell.ModelOwnAppsAllowed]; got != want {
			t.Fatalf("let in %q, want %q", got, want)
		}
	}
	tick("")
	if _, body := h.do("GET", "/v0/me/models", "viewer", nil); field(body, "closed") == nil {
		t.Errorf("closed without a limit: %v", body)
	}
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "ownApps": 1, "prices": map[string]any{"m1": map[string]any{"input": 1, "output": 1}}}); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}
	serve("first", 0)
	tick("first other second")
	serve("first", 1_100_000)
	tick("other")
	// Removing the app gives no new month, and what it spent since the
	// last tick still counts on its owner.
	if err := h.kube.Delete(ctx, first); err != nil {
		t.Fatal(err)
	}
	serve("first", 1_200_000)
	tick("other")
	if _, body := h.do("GET", "/v0/models/budget", "admin", nil); field(body, "spent", "people", "viewer-user") != 1.2 {
		t.Errorf("spent %v", field(body, "spent", "people"))
	}
}

// An assistant's spend is booked on its person's assistant account, apart
// from their own apps (E-506): it goes on while own apps are closed, and
// the gateway stops it at the limit an admin set for each.
func TestAssistantLimit(t *testing.T) {
	var metrics string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(metrics)) }))
	defer gw.Close()
	serve := func(in int) {
		metrics = fmt.Sprintf(`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",gen_ai_request_model="m1",gen_ai_response_model="m1",route="r",account="app-assistant-none-user"} %d`+"\n", in)
	}
	models := cellv1.Needs{Models: []cellv1.AppModel{{Name: "assistant"}}}
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}, Data: map[string]string{"limit": "1"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user"}, Spec: cellv1.AppSpec{Owner: "none-user", Assistant: &cellv1.AssistantSettings{}, Needs: models}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tool"}, Spec: cellv1.AppSpec{Owner: "none-user", Needs: models}})
	h.server.ModelsMetrics, h.server.Usage = gw.URL, &store.Memory{}
	ctx := context.Background()
	var last map[series]sums
	tick := func(want string) {
		t.Helper()
		next, err := h.server.meterKeys(ctx, last)
		if err != nil {
			t.Fatal(err)
		}
		last = next
		if err := h.server.stopKeysNow(ctx); err != nil {
			t.Fatal(err)
		}
		h.server.warning.Wait()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, &cm); err != nil {
			t.Fatal(err)
		}
		if got := cm.Annotations[cell.ModelOwnAppsAllowed]; got != want {
			t.Fatalf("let in %q, want %q", got, want)
		}
	}
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "prices": map[string]any{"m1": map[string]any{"input": 1, "output": 1}}}); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}
	serve(0)
	tick("assistant-none-user")
	serve(1_100_000)
	tick("")
	if _, body := h.do("GET", "/v0/me/assistant", "none", nil); field(body, "spent") != 1.1 || field(body, "reached") != true || field(body, "limit") != 1.0 {
		t.Errorf("its card: %v", body)
	}
	if _, body := h.do("GET", "/v0/models/budget", "admin", nil); field(body, "spent", "people", "none-user") != nil {
		t.Errorf("counted on the person's own apps: %v", field(body, "spent", "people"))
	}
}

// One budget holds for everything that uses AI (E-1351): the agents' spend and
// an app's add up, and once it is used up the gateway answers no app, no
// person's own app, no assistant and no key, whatever limits of their own they
// have left. A higher budget lets all of them go on.
func TestTotalBudget(t *testing.T) {
	var metrics string
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(metrics)) }))
	defer gw.Close()
	serve := func(in int) {
		metrics = fmt.Sprintf(`agentgateway_gen_ai_client_token_usage_sum{gen_ai_token_type="input",gen_ai_request_model="m1",gen_ai_response_model="m1",route="r",account="app-wiki"} %d`+"\n", in)
	}
	app := func(name, owner string, as *cellv1.AssistantSettings) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Owner: owner, Assistant: as, Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}}
	}
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, Data: map[string]string{"laptop": "hash 1764000000 ann"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"model":"m1","providers":[]}`}},
		app("wiki", "", nil), app("crm", "", nil), app("mine", "viewer-user", nil), app("assistant-none-user", "none-user", &cellv1.AssistantSettings{}),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "plain"}})
	mem := &store.Memory{}
	h.server.ModelsMetrics, h.server.Usage = gw.URL, mem
	ctx := context.Background()
	var last map[series]sums
	tick := func(when, apps, keys, own string) {
		t.Helper()
		next, err := h.server.meterKeys(ctx, last)
		if err != nil {
			t.Fatal(err)
		}
		last = next
		if err := h.server.stopKeysNow(ctx); err != nil {
			t.Fatal(err)
		}
		h.server.warning.Wait()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelKeys}, &cm); err != nil {
			t.Fatal(err)
		}
		if a := cm.Annotations; a[cell.ModelAppsStopped] != apps || a[cell.ModelKeysStopped] != keys || a[cell.ModelOwnAppsAllowed] != own {
			t.Fatalf("%s: apps stopped %q, keys stopped %q, own let in %q", when, a[cell.ModelAppsStopped], a[cell.ModelKeysStopped], a[cell.ModelOwnAppsAllowed])
		}
		if spent := h.server.searchSpent.Load(); spent != (apps != "") {
			t.Errorf("%s: the search asks no provider: %v", when, spent)
		}
	}
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "monthly": 3, "ownApps": 1, "prices": map[string]any{"m1": map[string]any{"input": 1, "output": 1}}}); code != 200 {
		t.Fatalf("set: %d %v", code, body)
	}
	serve(0)
	tick("nothing spent", "", "", "assistant-none-user mine")
	if err := mem.RecordUsage(ctx, store.Usage{Task: "t", Agent: "ops", Model: "m1", Tokens: store.Tokens{Input: 2_000_000}}); err != nil {
		t.Fatal(err)
	}
	serve(500_000)
	tick("2.5 of 3", "", "", "assistant-none-user mine")
	if reason, err := h.server.budgetReached(ctx, "ops", "", "m1"); err != nil || reason != "" {
		t.Errorf("an agent stops early: %q %v", reason, err)
	}
	serve(1_000_000)
	tick("3 of 3", "crm wiki", "laptop", "")
	if reason, err := h.server.budgetReached(ctx, "ops", "", "m1"); err != nil || !strings.Contains(reason, "3.00 of its 3.00 USD") {
		t.Errorf("an agent goes on: %q %v", reason, err)
	}
	if _, body := h.do("GET", "/v0/me/models", "viewer", nil); field(body, "reached") != true {
		t.Errorf("a person's own apps: %v", body)
	}
	if _, body := h.do("GET", "/v0/me/assistant", "none", nil); field(body, "reached") != true {
		t.Errorf("a person's assistant: %v", body)
	}
	if code, body := h.do("PUT", "/v0/models/budget", "admin", map[string]any{"monthly": 10}); code != 200 {
		t.Fatalf("raise: %d %v", code, body)
	}
	tick("raised", "", "", "assistant-none-user mine")
}
