package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/cel-go/cel"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The gateway admits only the agent's key, by its hash, sends the alias to
// the first provider's model and, while it fails, to the next one's
// (E-280), and <provider>/<model> to that provider; a provider without a
// type is Anthropic.
func TestModelsConfig(t *testing.T) {
	ctx := context.Background()
	agentKey := strings.Repeat("a", 64)
	providerKey := "provider-" + strings.Repeat("x", 8)
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}}
	c := fakeClient(ops,
		// Its Secret is still to come: it gets no key yet.
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "packer"}},
		// Its Secret is an earlier Agent's of the name: neither gets in.
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "again", UID: "again-2"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-again", OwnerReferences: ownedBy(&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "again", UID: "again-1"}})},
			Data: map[string][]byte{"modelKey": []byte(strings.Repeat("o", 64))}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-ops", OwnerReferences: ownedBy(ops)}, Data: map[string][]byte{"modelKey": []byte(agentKey)}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-llm"}, Data: map[string][]byte{"order": []byte("anthropic"), "anthropic.apiKey": []byte(providerKey)}},
		// Keys from outside, as the API stores them (E-231); ci reached its
		// budget and stays out (E-232).
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelKeys, Annotations: map[string]string{cell.ModelKeysStopped: "ci"}},
			Data: map[string]string{"laptop": "sha256:" + strings.Repeat("c", 64) + " 1764763200 admin-user", "ci": "sha256:" + strings.Repeat("d", 64) + " 1764763200 admin-user"}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-models"},
			Status: appsv1.DeploymentStatus{ObservedGeneration: 100, Replicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1}})
	// The gateway takes each route once it was told of it.
	runs := ""
	r := &ModelsReconciler{Client: c, Lists: func(context.Context) (string, error) { return runs, nil }}
	const one = `"providers":[{"name":"anthropic","provider":"anthropic","model":"claude-sonnet-5-6"}]`
	status := func() string {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models-status"}, &cm); err != nil {
			t.Fatal(err)
		}
		runs = told(t, c)
		return cm.Data["models.json"]
	}
	// The gateway has yet to take the route: no agent takes a task before.
	if got := status(); got != `{"configured":false,"pending":true,"model":"anthropic/claude-sonnet-5-6",`+one+`}` {
		t.Errorf("before it took the route: %s", got)
	}
	if got := status(); got != `{"configured":true,"model":"anthropic/claude-sonnet-5-6",`+one+`}` {
		t.Errorf("once it took it: %s", got)
	}
	// A new key is a new route too: until the gateway took it, it holds the
	// old key, which the provider no longer takes.
	var llm corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-agent-llm"}, &llm); err != nil {
		t.Fatal(err)
	}
	providerKey = "provider-" + strings.Repeat("y", 8)
	llm.Data["anthropic.apiKey"] = []byte(providerKey)
	if err := c.Update(ctx, &llm); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != `{"configured":false,"pending":true,"model":"anthropic/claude-sonnet-5-6",`+one+`}` {
		t.Errorf("new key: %s", got)
	}
	status()
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
		t.Fatal(err)
	}
	var conf struct {
		LLM struct {
			Models []struct {
				Name, Visibility string
				Provider         any
				Params           map[string]string
				ResponseHeaders  struct{ Set map[string]string }
				PromptCaching    *struct{}
				Authorization    struct{ Rules []struct{ Allow string } }
				Transformation   map[string]string
				Health           *struct {
					UnhealthyExpression string `json:"unhealthyExpression"`
					Eviction            struct {
						ConsecutiveFailures int `json:"consecutiveFailures"`
					}
				}
			}
			VirtualModels []struct {
				Name    string
				Routing struct {
					Failover struct {
						Targets []struct {
							Model    string
							Priority int
						}
					}
				}
			} `json:"virtualModels"`
			Policies struct {
				APIKey struct {
					Mode string
					Keys []struct {
						KeyHash string `json:"keyHash"`
					}
				} `json:"apiKey"`
				Timeout struct {
					RequestTimeout string `json:"requestTimeout"`
				}
			}
		} `json:"llm"`
	}
	if err := yaml.Unmarshal(s.Data["config.yaml"], &conf); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(agentKey))
	keys := conf.LLM.Policies.APIKey.Keys
	if conf.LLM.Policies.APIKey.Mode != "strict" || len(keys) != 2 || keys[0].KeyHash != "sha256:"+hex.EncodeToString(sum[:]) || keys[1].KeyHash != "sha256:"+strings.Repeat("c", 64) {
		t.Errorf("api key policy %+v", conf.LLM.Policies.APIKey)
	}
	if strings.Contains(string(s.Data["config.yaml"]), agentKey) {
		t.Error("the agent's key is in the gateway's configuration")
	}
	// The alias goes to the provider's model, an agent's own model by its
	// name, on an agent's key only (E-201). A name of the cell's own models stays in the cell, even with no
	// model of that name (E-230).
	m := conf.LLM.Models
	if len(m) != 7 || m[0].Name != cell.LocalModelPrefix+"*" || !completions(m[0].Provider) || m[0].Params["baseUrl"] != nowhere || m[0].Params["model"] != "" ||
		len(m[0].Authorization.Rules) != 1 || m[0].Authorization.Rules[0].Allow != `request.method == "POST"` {
		t.Fatalf("models %+v", m)
	}
	m = m[1:]
	// Each answer says whose it is (E-1055).
	for _, x := range m[:3] {
		if x.ResponseHeaders.Set[cell.ProviderHeader] != "anthropic" {
			t.Errorf("answers of %s come from %v", x.Name, x.ResponseHeaders.Set)
		}
	}
	if m[0].Name != "default:anthropic" || m[0].Visibility != "internal" || m[1].Name != "anthropic/*" || m[2].Name != "*" {
		t.Fatalf("models %+v", m)
	}
	for i, want := range []string{cell.DefaultModel, "", ""} {
		if m[i].Provider != "anthropic" || m[i].Params["model"] != want || m[i].Params["apiKey"] != providerKey || m[i].PromptCaching == nil {
			t.Errorf("model %d: %+v", i, m[i])
		}
	}
	// The provider gets its own name of the model.
	if m[1].Transformation["model"] != `llmRequest.model.regexReplace("^anthropic/", "")` || m[0].Health != nil {
		t.Errorf("model %+v", m[1])
	}
	agents := `apiKey.account.startsWith("cell-agent-") || apiKey.account.startsWith("client-")`
	named := agents + ` || apiKey.account == "cell-api"`
	if r := m[1].Authorization.Rules; len(r) != 1 || r[0].Allow != named || len(m[2].Authorization.Rules) != 1 || m[2].Authorization.Rules[0].Allow != agents || len(m[0].Authorization.Rules) != 0 {
		t.Errorf("authorization %+v", m)
	}
	if v := conf.LLM.VirtualModels; len(v) != 2 || v[0].Name != cell.ModelAlias || v[1].Name != cell.FastAlias || v[1].Routing.Failover.Targets[0].Model != "default:anthropic" || len(v[0].Routing.Failover.Targets) != 1 || v[0].Routing.Failover.Targets[0].Model != "default:anthropic" {
		t.Errorf("virtual models %+v", v)
	}
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models-status"}, &cm); err != nil {
		t.Fatal(err)
	}
	if got := cm.Data["models.json"]; got != `{"configured":true,"model":"anthropic/claude-sonnet-5-6",`+one+`}` || strings.Contains(got, providerKey) {
		t.Errorf("status %s", got)
	}
	set := &corev1.Secret{}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-agent-llm"}, set); err != nil {
		t.Fatal(err)
	}
	if cm.Data["settingsVersion"] != set.ResourceVersion {
		t.Errorf("status of version %q, settings %q", cm.Data["settingsVersion"], set.ResourceVersion)
	}
	render := func(data map[string][]byte) map[string]string {
		t.Helper()
		set.Data = data
		if err := c.Update(ctx, set); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(&s), &s); err != nil {
			t.Fatal(err)
		}
		conf.LLM.Models = nil
		if err := yaml.Unmarshal(s.Data["config.yaml"], &conf); err != nil {
			t.Fatal(err)
		}
		if len(conf.LLM.Models) < 3 {
			t.Fatalf("models %+v", conf.LLM.Models)
		}
		return conf.LLM.Models[1].Params
	}
	// The gateway takes baseUrl as the whole prefix and adds /messages: the
	// Anthropic address gets the API's /v1, the one the check lists models at.
	if p := render(map[string][]byte{"order": []byte("anthropic"), "anthropic.baseUrl": []byte("https://anthropic.example.com"), "anthropic.apiKey": []byte(providerKey)}); p["baseUrl"] != "https://anthropic.example.com/v1" {
		t.Errorf("anthropic params %+v", p)
	}

	// An own model behind an OpenAI-compatible address needs no key; its
	// address already is the whole prefix.
	p := render(map[string][]byte{"order": []byte("own"), "own.provider": []byte("openai"), "own.baseUrl": []byte("http://llm.app-models.svc/v1"), "own.model": []byte("qwen3")})
	if !completions(conf.LLM.Models[1].Provider) || p["baseUrl"] != "http://llm.app-models.svc/v1" || p["apiKey"] != "" {
		t.Errorf("models %+v", conf.LLM.Models)
	}

	// Two providers: the alias goes to the first one's model and, while it
	// fails, pauses it and goes to the second one's (E-280). A name of no
	// provider goes to the first one.
	render(map[string][]byte{"order": []byte("main spare"), "main.apiKey": []byte(providerKey),
		"spare.provider": []byte("openai"), "spare.baseUrl": []byte("https://spare.example.com/v1"), "spare.model": []byte("gpt-x")})
	m = conf.LLM.Models[1:]
	if len(m) != 8 || m[0].Name != "default:main" || m[2].Name != "default:spare" || m[2].Params["model"] != "gpt-x" || m[3].Name != "spare/*" || m[4].Name != "*" || m[4].Params["apiKey"] != providerKey {
		t.Fatalf("models %+v", m)
	}
	for _, e := range []int{0, 2} {
		if m[e].Health == nil || m[e].Health.Eviction.ConsecutiveFailures != failuresBeforePause {
			t.Errorf("model %+v pauses not", m[e])
		}
	}
	// It fails where it gives no answer, and where it refuses the key or the
	// account; what is wrong with one call is no reason to pause it (E-1055).
	env, err := cel.NewEnv(cel.Variable("response", cel.MapType(cel.StringType, cel.IntType)))
	if err != nil {
		t.Fatal(err)
	}
	ast, iss := env.Compile(m[0].Health.UnhealthyExpression)
	if iss.Err() != nil {
		t.Fatal(iss.Err())
	}
	program, err := env.Program(ast)
	if err != nil {
		t.Fatal(err)
	}
	for code, fails := range map[int]bool{200: false, 400: false, 401: true, 402: true, 403: false, 404: false, 413: false, 429: true, 500: true, 503: true, 504: true, 529: true} {
		if out, _, err := program.Eval(map[string]any{"response": map[string]int{"code": code}}); err != nil || out.Value() != fails {
			t.Errorf("an answer with %d counts as a failure: %v, %v", code, out, err)
		}
	}
	// One that says nothing gets a 504 of the gateway before its caller leaves.
	if d, err := time.ParseDuration(conf.LLM.Policies.Timeout.RequestTimeout); err != nil || d < 5*time.Minute || d >= 10*time.Minute {
		t.Errorf("a silent provider fails after %q", conf.LLM.Policies.Timeout.RequestTimeout)
	}
	if tg := conf.LLM.VirtualModels[0].Routing.Failover.Targets; len(tg) != 2 || tg[0].Model != "default:main" || tg[1].Model != "default:spare" || tg[1].Priority <= tg[0].Priority {
		t.Errorf("failover %+v", tg)
	}

	// An app that needs models gets in with its own key, once its reconcile
	// made it; each account has its own token bucket.
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}}
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	res, err := r.Reconcile(ctx, ctrl.Request{})
	if err != nil || res.RequeueAfter == 0 {
		t.Errorf("without the app's key: %+v %v", res, err)
	}
	appKey := strings.Repeat("b", 64)
	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "cell-models"}, Data: map[string][]byte{"apiKey": []byte(appKey)}}); err != nil {
		t.Fatal(err)
	}
	render(map[string][]byte{"order": []byte("anthropic"), "anthropic.apiKey": []byte(providerKey), "tokensPerHour": []byte("1000")})
	var full struct {
		Config map[string]any `json:"config"`
		LLM    struct {
			Policies struct {
				APIKey struct {
					Keys []struct {
						KeyHash  string            `json:"keyHash"`
						Metadata map[string]string `json:"metadata"`
					}
				} `json:"apiKey"`
				LocalRateLimit []map[string]any `json:"localRateLimit"`
			}
		} `json:"llm"`
	}
	if err := yaml.Unmarshal(s.Data["config.yaml"], &full); err != nil {
		t.Fatal(err)
	}
	appSum := sha256.Sum256([]byte(appKey))
	ks := full.LLM.Policies.APIKey.Keys
	if len(ks) != 3 || ks[1].KeyHash != "sha256:"+hex.EncodeToString(appSum[:]) || ks[1].Metadata["account"] != "app-wiki" || ks[0].Metadata["account"] != "cell-agent-ops" ||
		ks[2].KeyHash != "sha256:"+strings.Repeat("c", 64) || ks[2].Metadata["account"] != "client-laptop" {
		t.Errorf("keys %+v", ks)
	}
	rl := full.LLM.Policies.LocalRateLimit
	// The hour's bucket per account, and the day's for app keys (E-541).
	if len(rl) != 2 || rl[0]["key"] != tokenBucket || rl[0]["maxTokens"] != float64(1000) || rl[0]["type"] != "tokens" ||
		rl[1]["key"] != appDayBucket || rl[1]["fillInterval"] != "24h" {
		t.Errorf("rate limit %+v", rl)
	}
	if full.Config == nil {
		t.Error("no usage per account in the metrics")
	}

	// A replaced app key is taken at the next resync, the old one goes; the
	// order of the apps does not change the configuration.
	if err := c.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "atlas"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}}); err != nil {
		t.Fatal(err)
	}
	if err := c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-atlas", Name: "cell-models"}, Data: map[string][]byte{"apiKey": []byte("atlas-key")}}); err != nil {
		t.Fatal(err)
	}
	var old corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-wiki", Name: "cell-models"}, &old); err != nil {
		t.Fatal(err)
	}
	newKey := strings.Repeat("c", 64)
	old.Data = map[string][]byte{"apiKey": []byte(newKey)}
	if err := c.Update(ctx, &old); err != nil {
		t.Fatal(err)
	}
	res, err = r.Reconcile(ctx, ctrl.Request{})
	if err != nil || res.RequeueAfter == 0 {
		t.Errorf("no resync: %+v %v", res, err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(&s), &s); err != nil {
		t.Fatal(err)
	}
	newSum := sha256.Sum256([]byte(newKey))
	conf1 := string(s.Data["config.yaml"])
	if !strings.Contains(conf1, hex.EncodeToString(newSum[:])) || strings.Contains(conf1, hex.EncodeToString(appSum[:])) {
		t.Error("the replaced key is not taken")
	}
	if strings.Index(conf1, "app-atlas") > strings.Index(conf1, "app-wiki") {
		t.Error("apps not in order")
	}
	if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(&s), &s); err != nil || string(s.Data["config.yaml"]) != conf1 {
		t.Errorf("configuration changed without a change: %v", err)
	}
}

// ownedBy is the owner of what an Agent's reconcile makes.
func ownedBy(a *cellv1.Agent) []metav1.OwnerReference {
	return []metav1.OwnerReference{*metav1.NewControllerRef(a, cellv1.GroupVersion.WithKind("Agent"))}
}

// An app whose namespace has no grant for the operator yet (a held
// subdomain, say) waits; the other accounts still get their configuration.
func TestModelsAppWithoutGrant(t *testing.T) {
	ctx := context.Background()
	// The operator's real rights answer so (TestRightsStayOutOfOtherNamespaces).
	forbidden := apierrors.NewForbidden(corev1.Resource("secrets"), "cell-models", nil)
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}}
	base := fakeClient(ops,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-ops", OwnerReferences: ownedBy(ops)}, Data: map[string][]byte{"modelKey": []byte("agent")}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "held"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "cell-models"}, Data: map[string][]byte{"apiKey": []byte("wiki")}})
	c := interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
		if key.Namespace == "app-held" {
			return forbidden
		}
		return c.Get(ctx, key, o, opts...)
	}})
	res, err := (&ModelsReconciler{Client: c}).Reconcile(ctx, ctrl.Request{})
	if err != nil || res.RequeueAfter != 10*time.Second {
		t.Fatalf("reconcile: %+v %v", res, err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil || !strings.Contains(string(s.Data["config.yaml"]), "app-wiki") {
		t.Errorf("the other app is not in: %v", err)
	}
}

// An app at its model budget stays out of the gateway, which refuses its
// key; the others still get in (E-283).
func TestModelsAppStopped(t *testing.T) {
	ctx := context.Background()
	ops := &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops", UID: "ops-1"}}
	c := fakeClient(ops,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-ops", OwnerReferences: ownedBy(ops)}, Data: map[string][]byte{"modelKey": []byte("agent")}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Models: []cellv1.AppModel{{Name: "default"}}}}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-notes", Name: "cell-models"}, Data: map[string][]byte{"apiKey": []byte("notes")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-wiki", Name: "cell-models"}, Data: map[string][]byte{"apiKey": []byte("wiki")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelKeys, Annotations: map[string]string{cell.ModelAppsStopped: "notes"}}})
	if _, err := (&ModelsReconciler{Client: c}).Reconcile(ctx, ctrl.Request{}); err != nil {
		t.Fatal(err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
		t.Fatal(err)
	}
	if conf := string(s.Data["config.yaml"]); !strings.Contains(conf, "app-wiki") || strings.Contains(conf, "app-notes") {
		t.Errorf("config:\n%s", conf)
	}
}

// A removed key leaves the running gateway at once (E-875): its pod is told
// of each new configuration, and only of a new one.
func TestModelsTellGateway(t *testing.T) {
	ctx := context.Background()
	hash := "sha256:" + strings.Repeat("ab", 32)
	keys := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelKeys}, Data: map[string]string{"laptop": hash + " 2026-12-23T08:00:00Z anna"}}
	pod := func(name, app string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: name, Labels: map[string]string{"app.kubernetes.io/name": app}}}
	}
	gw, other := pod("cell-models-1", "cell-models"), pod("cell-api-1", "cell-api")
	c := fakeClient(keys, gw, other)
	told := func() (string, string) {
		t.Helper()
		if _, err := (&ModelsReconciler{Client: c}).Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		for _, p := range []*corev1.Pod{gw, other} {
			if err := c.Get(ctx, client.ObjectKeyFromObject(p), p); err != nil {
				t.Fatal(err)
			}
		}
		if len(other.Annotations) > 0 {
			t.Errorf("another pod was told: %v", other.Annotations)
		}
		return gw.Annotations[annotationConfig], gw.ResourceVersion
	}
	with, version := told()
	if with == "" {
		t.Fatal("the gateway was not told")
	}
	if again, v := told(); again != with || v != version {
		t.Error("told again of the same configuration")
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(keys), keys); err != nil {
		t.Fatal(err)
	}
	keys.Data = nil
	if err := c.Update(ctx, keys); err != nil {
		t.Fatal(err)
	}
	if without, _ := told(); without == with {
		t.Error("the gateway was not told of the removed key")
	}
}

// told is what the gateway lists for the platform once it took the route it
// was told of.
func told(t *testing.T, c client.Client) string {
	t.Helper()
	var s corev1.Secret
	if err := c.Get(context.Background(), client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
		t.Fatal(err)
	}
	return `"id":"` + regexp.MustCompile(routeMark+"[0-9a-f]{16}").FindString(string(s.Data["config.yaml"])) + `"`
}

// A provider of type cell is one of the cell's Models (E-211, E-1560): agents
// get it once it answers, under its own name and as the cell's model.
func TestOpenModel(t *testing.T) {
	ctx := context.Background()
	set := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-llm"}, Data: map[string][]byte{"order": []byte("own"), "own.provider": []byte("cell"), "own.model": []byte("cell-qwen")}}
	qwen := &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: "qwen"}, Spec: cellv1.ModelSpec{File: "https://x/qwen.gguf"}}
	gw := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-models"}}
	c := fakeClient(set, gw, qwen)
	// What the gateway runs: a route it was told of, once it took it.
	runs := ""
	r := &ModelsReconciler{Client: c, Lists: func(context.Context) (string, error) { return runs, nil }}
	open := true
	reconcile := func() (string, int) {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var cm corev1.ConfigMap
		var s corev1.Secret
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models-status"}, &cm); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
			t.Fatal(err)
		}
		var conf struct {
			LLM struct {
				Models []struct {
					Provider any
					Params   map[string]string
				}
			}
		}
		if err := yaml.Unmarshal(s.Data["config.yaml"], &conf); err != nil {
			t.Fatal(err)
		}
		if m := conf.LLM.Models; open && len(m) > 5 && (!completions(m[0].Provider) || m[0].Params["baseUrl"] != cell.ModelURL("qwen") || m[0].Params["model"] != "cell-qwen" ||
			m[2].Params["baseUrl"] != cell.ModelURL("qwen") || m[2].Params["model"] != "cell-qwen") {
			t.Errorf("models %+v", m)
		}
		return cm.Data["models.json"], len(conf.LLM.Models)
	}
	// Starting: agents wait; the gateway sends both names there already.
	const own = `"model":"cell-qwen","providers":[{"name":"own","provider":"cell","model":"cell-qwen"}]`
	if got, n := reconcile(); got != `{"configured":false,"pending":true,`+own+`}` || n != 6 {
		t.Errorf("starting: %s, %d models", got, n)
	}
	qwen.Status.Ready = 1
	if err := c.Status().Update(ctx, qwen); err != nil {
		t.Fatal(err)
	}
	// Answering, but the gateway still runs the route before.
	runs = `"id":"` + routeMark + `0123456789abcdef"`
	if got, _ := reconcile(); got != `{"configured":false,"pending":true,`+own+`}` {
		t.Errorf("before it took the route: %s", got)
	}
	route := func() string {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(gw), gw); err != nil {
			t.Fatal(err)
		}
		return gw.Spec.Template.Annotations[annotationRoute]
	}
	runs = told(t, c)
	if got, n := reconcile(); got != `{"configured":true,`+own+`}` || n != 6 {
		t.Errorf("running: %s, %d models", got, n)
	}
	// Another provider alone is another route.
	open = false
	set.Data = map[string][]byte{"order": []byte("anthropic"), "anthropic.apiKey": []byte("k")}
	if err := c.Update(ctx, set); err != nil {
		t.Fatal(err)
	}
	if got, _ := reconcile(); !strings.HasPrefix(got, `{"configured":false,"pending":true,`) || told(t, c) == runs {
		t.Errorf("a gateway that still sends to the provider before counts: %s", got)
	}
	// It takes the new route by itself, so nobody's answer is cut off; it
	// starts again only when it does not.
	if route() != "" {
		t.Error("the gateway was restarted for the new route")
	}
	r.askedSince = r.askedSince.Add(-routePatience)
	reconcile()
	if again := route(); !strings.Contains(told(t, c), again) || again == "" {
		t.Errorf("a gateway that never takes its route is not restarted: %q", again)
	}
	runs = told(t, c)
	if got, _ := reconcile(); !strings.HasPrefix(got, `{"configured":true,`) {
		t.Errorf("the new route: %s", got)
	}
}

// Settings that name a model of the list which the cell does not run, of an
// older release or a lost cell, start it: nobody picks it again (E-670).
func TestNamedModelStarts(t *testing.T) {
	ctx := context.Background()
	c := fakeClient(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-llm"},
		Data: map[string][]byte{"order": []byte("own"), "own.provider": []byte("cell"), "own.model": []byte("cell-" + cell.DefaultOpenModel)}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-models"}})
	r := &ModelsReconciler{Client: c}
	for range 2 {
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
	}
	var m cellv1.Model
	if err := c.Get(ctx, client.ObjectKey{Name: cell.DefaultOpenModel}, &m); err != nil || m.Spec.File != cell.OpenModelOf(cell.DefaultOpenModel).File {
		t.Errorf("%q: %v", m.Spec.File, err)
	}
}

// An app reaches each model it declared under its own name for it, and
// the first one under any other name: software that sends a name of its
// own still works, and its key reaches no other hosted model (E-230,
// E-447). The speech model and the voice answer only apps that declared
// speech.
// The gateway learns of each Claude model the cell names that it takes an
// effort, not of the older ones that think within a budget, nor of other
// models (E-1059).
func TestModelCatalog(t *testing.T) {
	m := cell.Models{LongContext: cell.LongContext{Model: "main/claude-opus-9"},
		Providers: []cell.ModelProvider{{Name: "main", Provider: cell.ProviderAnthropic, Model: "claude-opus-5-6", Fast: "claude-haiku-4-5"}, {Name: "eu", Provider: cell.ProviderOpenAI, Model: "mistral-large"}}}
	raw, err := json.Marshal(modelCatalog(m, []modelsKey{
		{asks: "main/claude-sonnet-5-6"}, {asks: "claude-opus-4-1-20250805"}, {asks: "claude-3-5-sonnet-latest"},
		{models: []cellv1.AppModel{{Name: "default"}, {Name: "tags", Model: "claude-opus-4-6"}, {Name: "old", Model: "main/claude-sonnet-4-20250514"}}},
	}))
	want := `[{"inline":{"providers":{"anthropic":{"models":{`
	for i, name := range []string{"claude-opus-4-6", "claude-opus-5-6", "claude-opus-9", "claude-sonnet-5-6"} {
		if i > 0 {
			want += ","
		}
		want += `"` + name + `":{"tags":["adaptive_thinking"]}`
	}
	if want += `}}}}}]`; err != nil || string(raw) != want {
		t.Errorf("%s, %v, want %s", raw, err, want)
	}
	if got := modelCatalog(cell.Models{Providers: m.Providers[1:]}, nil); got != nil {
		t.Errorf("a list without a Claude model: %v", got)
	}
}

func TestModelsConfigPinsApps(t *testing.T) {
	p := cell.Models{Providers: []cell.ModelProvider{{Name: "main", Provider: cell.ProviderAnthropic, Model: "m-default", Fast: "m-quick", APIKey: "pk"},
		{Name: "spare", Provider: cell.ProviderOpenAI, BaseURL: "https://spare.example.com/v1", Model: "m-spare"}}}
	one := func(model string) []cellv1.AppModel { return []cellv1.AppModel{{Name: "default", Model: model}} }
	keys := []modelsKey{
		{account: "cell-agent-ops", key: []byte("a")},
		{account: "app-wiki", key: []byte("w"), app: "wiki", models: one("")},
		{account: "app-chat", key: []byte("c"), app: "chat", models: one("m-small")},
		{account: "app-spare", key: []byte("s"), app: "spare", models: one("spare/vendor/m")},
		{account: "app-unknown", key: []byte("u"), app: "unknown", models: one("nobody/m")},
		{account: "app-local", key: []byte("l"), app: "local", models: one("cell-qwen")},
		{account: "app-gone", key: []byte("g"), app: "gone", models: one("cell-gone")},
		{account: "app-nokey", app: "nokey", models: one("m-small"), speech: true},
		{account: "app-office", key: []byte("o"), app: "office", models: []cellv1.AppModel{{Name: "default"}, {Name: "fast", Model: "spare/vendor/fast"}, {Name: "tags", Model: "fast"}}, speech: true},
		{account: "app-tagger", key: []byte("t"), app: "tagger", models: one("fast")},
		{account: "app-dictate", key: []byte("d"), app: "dictate", speech: true},
		{account: "client-laptop", hash: "sha256:abc"},
	}
	raw, err := modelsConfig(p, keys, []cellv1.Model{{ObjectMeta: metav1.ObjectMeta{Name: "qwen"}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	var conf struct {
		LLM struct {
			Models []struct {
				Name          string            `json:"name"`
				Provider      any               `json:"provider"`
				Defaults      map[string]int    `json:"defaults"`
				Params        map[string]string `json:"params"`
				Caching       map[string]bool   `json:"promptCaching"`
				Authorization struct {
					Rules []struct{ Allow string } `json:"rules"`
				} `json:"authorization"`
			} `json:"models"`
			Policies struct {
				LocalRateLimit []struct {
					Type, Key string
					MaxTokens int `json:"maxTokens"`
				} `json:"localRateLimit"`
			} `json:"policies"`
			VirtualModels []struct {
				Name    string
				Routing struct {
					Failover struct{ Targets []struct{ Model string } }
				}
			} `json:"virtualModels"`
		} `json:"llm"`
	}
	if err := yaml.Unmarshal(raw, &conf); err != nil {
		t.Fatal(err)
	}
	// An answer without a limit of its caller has room at Anthropic, and any
	// other provider hears of none (E-1664).
	for _, m := range conf.LLM.Models {
		if want := map[bool]int{true: answerRoom}[m.Provider == "anthropic"]; m.Defaults["max_tokens"] != want {
			t.Errorf("%s of %v: room %v, want %d", m.Name, m.Provider, m.Defaults, want)
		}
	}
	// Speech counts no tokens, so an app's calls for it have a limit of
	// their own (E-447).
	if l := conf.LLM.Policies.LocalRateLimit; len(l) != 1 || l[0].Type != "requests" || l[0].Key != speechBucket || l[0].MaxTokens != cell.SpeechPerHour {
		t.Errorf("speech limit %+v", l)
	}
	// An app's name for the cell's model fails over as default does (E-280).
	virtual := []string{}
	for _, v := range conf.LLM.VirtualModels {
		if len(v.Routing.Failover.Targets) != 2 {
			t.Errorf("virtual model %s: %+v", v.Name, v.Routing)
		}
		// The second provider has no fast model: its usual one takes over.
		virtual = append(virtual, v.Name+" "+v.Routing.Failover.Targets[0].Model+" "+v.Routing.Failover.Targets[1].Model)
	}
	if !slices.Equal(virtual, []string{"default default:main default:spare", "fast fast:main default:spare", "wiki/default default:main default:spare",
		"office/default default:main default:spare", "office/tags fast:main default:spare", "tagger/default fast:main default:spare"}) {
		t.Errorf("virtual models %v", virtual)
	}
	type entry struct{ name, model, baseURL, allow string }
	const agents = `apiKey.account.startsWith("cell-agent-") || apiKey.account.startsWith("client-")`
	const named = agents + ` || apiKey.account == "cell-api"`
	got := []entry{}
	for _, m := range conf.LLM.Models {
		e := entry{m.Name, m.Params["model"], m.Params["baseUrl"], ""}
		if len(m.Authorization.Rules) == 1 {
			e.allow = m.Authorization.Rules[0].Allow
		}
		// Whatever goes to a provider keeps the tools in its cache (E-776).
		if e.model == "m-default" || strings.HasSuffix(e.name, "/*") {
			if !m.Caching["cacheTools"] {
				t.Errorf("%s does not cache the tools", e.name)
			}
		}
		got = append(got, e)
	}
	app := func(name string) string { return fmt.Sprintf("apiKey.account == %q", "app-"+name) }
	const spare = "https://spare.example.com/v1"
	speakers := `apiKey.account in ["app-office", "app-dictate"]`
	post := `request.method == "POST"`
	want := []entry{
		{"cell-qwen", "cell-qwen", cell.ModelURL("qwen"), ""},
		{"cell-*", "", nowhere, post},
		{"default:main", "m-default", "", ""},
		{"fast:main", "m-quick", "", ""},
		{"main/*", "", "", named},
		{"default:spare", "m-spare", spare, ""},
		{"spare/*", "", spare, named},
		// Audio of an app with speech goes to the cell by its path,
		// whatever model it names.
		{cell.TranscriptionModel, cell.SpeechModelName, cell.SpeechURL + "/v1", speakers + ` && request.path == "/v1/audio/transcriptions"`},
		{"*", cell.SpeechModelName, cell.SpeechURL + "/v1", speakers + ` && request.path == "/v1/audio/transcriptions"`},
		{cell.SpeechModel, cell.SpeechModel, cell.VoiceURL, speakers + ` && request.path == "/v1/audio/speech"`},
		{"*", cell.SpeechModel, cell.VoiceURL, speakers + ` && request.path == "/v1/audio/speech"`},
		// wiki/default is a virtual model, below.
		{"*", "m-default", "", app("wiki")},
		{"chat/default", "m-small", "", app("chat")},
		{"*", "m-small", "", app("chat")},
		{"spare/default", "vendor/m", spare, app("spare")},
		{"*", "vendor/m", spare, app("spare")},
		{"local/default", "cell-qwen", cell.ModelURL("qwen"), app("local")},
		{"*", "cell-qwen", cell.ModelURL("qwen"), app("local")},
		{"gone/default", "", nowhere, app("gone")},
		{"*", "", nowhere, app("gone")},
		{"*", "m-default", "", app("office")},
		{"office/fast", "vendor/fast", spare, app("office")},
		{"*", "m-quick", "", app("tagger")},
		{"*", "", "", agents},
		{cell.TranscriptionModel, "", nowhere, post},
		{cell.SpeechModel, "", nowhere, post},
	}
	if !slices.Equal(got, want) {
		t.Errorf("models\n got %v\nwant %v", got, want)
	}
	// OpenAI-compatible servers are reached through Chat Completions, which
	// every one has: the Responses route reads llama.cpp's answers as empty
	// (E-447). A hosted one also embeds.
	if n := strings.Count(string(raw), "provider: openAI"); n != 6 || strings.Count(string(raw), "- type: embeddings") != 5 {
		t.Errorf("OpenAI-compatible providers not through Chat Completions:\n%s", raw)
	}
	// A key from outside counts by its hash alone (E-231).
	if !strings.Contains(string(raw), "keyHash: sha256:abc") {
		t.Errorf("no hash of the outside key:\n%s", raw)
	}
	// Nobody's calls are told on while no app is looked into; then only that
	// app's are (E-777).
	if strings.Contains(string(raw), "tracing") {
		t.Errorf("traces nobody asked for:\n%s", raw)
	}
	looked := slices.Clone(keys)
	for i := range looked {
		looked[i].traced = looked[i].app == "office" || looked[i].app == "nokey"
	}
	if raw, err = modelsConfig(p, looked, nil, ""); err != nil || !strings.Contains(string(raw), `filter: apiKey.account in ["app-office"]`) || !strings.Contains(string(raw), "host: "+cell.ModelTracesHost) {
		t.Errorf("the calls of the app looked into: %v\n%s", err, raw)
	}
	raw, err = modelsConfig(cell.Models{}, keys, []cellv1.Model{{ObjectMeta: metav1.ObjectMeta{Name: "qwen"}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	// Without a provider an app on a model of the cell still gets it, and
	// speech still answers by its path.
	if n := strings.Count(string(raw), "name: '*'"); n != 4 {
		t.Errorf("without a provider %d pinned entries:\n%s", n, raw)
	}
}

// completions tells whether a rendered provider reaches its server through
// Chat Completions, as every OpenAI-compatible one does (E-447).
func completions(p any) bool {
	c, _ := p.(map[string]any)["custom"].(map[string]any)
	f, _ := c["formats"].([]any)
	return len(f) > 0 && f[0].(map[string]any)["type"] == "completions"
}
