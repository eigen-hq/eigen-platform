package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ModelsReconciler writes the model gateway's configuration (E-80) from the
// provider in Secret cell.ModelSettings, each agent's key in its account's
// Secret (E-97) and the keys of the apps that need models (E-81), and tells
// what is set in ConfigMap cell.ModelsStatus. The
// configuration holds the provider's key, so it is a Secret too; the
// gateway reloads it when it changes. A model of the cell's own (E-211) is
// one of its Models, which ModelReconciler runs.
type ModelsReconciler struct {
	client.Client
	// PlatformKey is the API's own key (cell.PlatformModelKey).
	PlatformKey string
	// Lists asks the running gateway for the models the platform may use
	// (GatewayModels); nil asks nobody.
	Lists func(ctx context.Context) (string, error)
	// asked is the route the gateway was last asked for, since when.
	asked      string
	askedSince time.Time
}

// answersChanged is a Model whose first copy began to answer or whose last one
// stopped: agents on it start or wait.
var answersChanged = predicate.Funcs{UpdateFunc: func(e event.UpdateEvent) bool {
	was, ok := e.ObjectOld.(*cellv1.Model)
	now, also := e.ObjectNew.(*cellv1.Model)
	return ok && also && (was.Status.Ready > 0) != (now.Status.Ready > 0)
}}

// GatewayModels asks the running model gateway for its list of models, with
// the platform's key.
func GatewayModels(key string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cell.ModelsURL+"/v1/models", nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return string(raw), err
	}
}

func (r *ModelsReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system(cell.ModelsSecret)}}
	})
	names := []string{cell.ModelSettings, cell.ModelsSecret}
	return ctrl.NewControllerManagedBy(mgr).
		Named("models").
		Watches(&corev1.Secret{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && (slices.Contains(names, o.GetName()) || strings.HasPrefix(o.GetName(), cell.AgentPrefix))
		}))).
		// By name: the reconcile writes another ConfigMap there.
		Watches(&corev1.ConfigMap{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && (o.GetName() == cell.ModelKeys || o.GetName() == cell.ProtectionConfig)
		}))).
		Watches(&cellv1.App{}, one, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Watches(&cellv1.Agent{}, one).
		Watches(&cellv1.Model{}, one, builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, answersChanged))).
		Watches(&appsv1.Deployment{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && o.GetName() == modelGateway
		}))).
		Complete(r)
}

// startNamed starts the models of the list that a provider names and the cell
// lacks: the settings of an older release or of a lost cell name one that
// nobody picked here, and the agents would wait for it forever (E-670).
func (r *ModelsReconciler) startNamed(ctx context.Context, m cell.Models, own []cellv1.Model) error {
	for _, p := range m.Providers {
		name := strings.TrimPrefix(p.Model, cell.LocalModelPrefix)
		known := cell.OpenModelOf(name)
		if p.Provider != cell.ProviderCell || known == nil || slices.ContainsFunc(own, func(o cellv1.Model) bool { return o.Name == name }) {
			continue
		}
		if err := r.Create(ctx, known.Model()); err != nil && !apierrors.IsAlreadyExists(err) {
			return err
		}
	}
	return nil
}

func (r *ModelsReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	var settings corev1.Secret
	if err := r.Get(ctx, system(cell.ModelSettings), &settings); err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	m := cell.ReadModels(settings.Data)
	if m.Check() != nil {
		m = cell.Models{}
	}
	p, _, err := readProtection(ctx, r.Client)
	if err != nil {
		return ctrl.Result{}, err
	}
	m.AppTokensPerDay = p.AIDay
	view := m.View()
	// The gateway gets the route of the cell's own model at once; agents
	// start once the model answers and the gateway runs the route (E-211).
	routed := len(m.Providers) > 0
	var agents cellv1.AgentList
	if err := r.List(ctx, &agents); err != nil {
		return ctrl.Result{}, err
	}
	slices.SortFunc(agents.Items, func(a, b cellv1.Agent) int { return strings.Compare(a.Name, b.Name) })
	var keys []modelsKey
	for _, a := range agents.Items {
		if a.DeletionTimestamp != nil {
			continue
		}
		var s corev1.Secret
		// The agent's reconcile makes it; the watch brings it.
		if err := r.Get(ctx, system(cell.AgentPrefix+a.Name), &s); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return ctrl.Result{}, err
		}
		// A Secret an earlier Agent of the name left for the garbage
		// collector holds that Agent's key, not this one's.
		if !metav1.IsControlledBy(&s, &a) {
			continue
		}
		keys = append(keys, modelsKey{account: cell.AgentPrefix + a.Name, key: s.Data[cell.AgentModelKey], asks: a.Spec.Model})
	}
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	// Sorted, so the same keys render the same configuration. The app's own
	// reconcile makes its key; until then it gets none. Secrets in app
	// namespaces are not watched (E-70): a replaced key is picked up by the
	// next resync.
	slices.SortFunc(apps.Items, func(a, b cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	// Keys from outside (E-231): the API keeps only their hashes.
	var outside corev1.ConfigMap
	if err := r.Get(ctx, system(cell.ModelKeys), &outside); err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	// An app at its budget is left out, so the gateway refuses it (E-283).
	stoppedApps := strings.Fields(outside.Annotations[cell.ModelAppsStopped])
	// A person's own app only once the API let it, within its owner's limit
	// (E-492).
	ownAllowed := strings.Fields(outside.Annotations[cell.ModelOwnAppsAllowed])
	var wait ctrl.Result
	for _, app := range apps.Items {
		if !app.Spec.Needs.ModelKey() || app.DeletionTimestamp != nil || slices.Contains(stoppedApps, app.Name) ||
			app.Spec.Owner != "" && !slices.Contains(ownAllowed, app.Name) {
			continue
		}
		var s corev1.Secret
		err := r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: cell.AppModelsSecret}, &s)
		// Forbidden: the app's namespace or the operator's grant in it is not
		// there yet (a held subdomain, say); the others still get in.
		if apierrors.IsNotFound(err) || apierrors.IsForbidden(err) {
			wait.RequeueAfter = 10 * time.Second
			continue
		}
		if err != nil {
			return ctrl.Result{}, err
		}
		if wait.RequeueAfter == 0 {
			wait.RequeueAfter = time.Minute
		}
		keys = append(keys, modelsKey{account: Namespace(app.Name), key: s.Data[cell.AppModelsKey], app: app.Name, models: app.Spec.Needs.Models, speech: app.Spec.Needs.Speech, traced: app.Spec.TracesModels()})
	}
	// A key at its budget is left out, so the gateway refuses it (E-232).
	stopped := strings.Fields(outside.Annotations[cell.ModelKeysStopped])
	for _, name := range slices.Sorted(maps.Keys(outside.Data)) {
		if slices.Contains(stopped, name) {
			continue
		}
		hash, _, _ := strings.Cut(outside.Data[name], " ")
		keys = append(keys, modelsKey{account: cell.ClientPrefix + name, hash: hash})
	}
	var own cellv1.ModelList
	if err := r.List(ctx, &own); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.startNamed(ctx, m, own.Items); err != nil {
		return ctrl.Result{}, err
	}
	keys = append(keys, modelsKey{account: cell.PlatformAccount, key: []byte(r.PlatformKey)})
	own.Items = slices.DeleteFunc(own.Items, func(m cellv1.Model) bool { return m.DeletionTimestamp != nil })
	slices.SortFunc(own.Items, func(a, b cellv1.Model) int { return strings.Compare(a.Name, b.Name) })
	// The key is part of the route: a running gateway may hold the key
	// before, which the provider no longer takes after a rotation.
	var route []string
	for _, p := range m.Providers {
		route = append(route, p.Name, p.Provider, p.BaseURL, p.Model, p.APIKey)
		if p.Fast != "" {
			route = append(route, "fast", p.Fast)
		}
	}
	if len(m.Ways) > 0 {
		ways, err := json.Marshal(m.Ways) // a map's keys come sorted
		if err != nil {
			return ctrl.Result{}, err
		}
		route = append(route, string(ways))
	}
	h := sha256.Sum256([]byte(strings.Join(route, " ")))
	mark := routeMark + hex.EncodeToString(h[:])[:16]
	conf, err := modelsConfig(m, keys, own.Items, mark)
	if err != nil {
		return ctrl.Result{}, err
	}
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsSecret}}
	err = r.Get(ctx, client.ObjectKeyFromObject(s), s)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	changed := string(s.Data["config.yaml"]) != string(conf)
	s.Data = map[string][]byte{"config.yaml": conf}
	switch {
	case apierrors.IsNotFound(err):
		s.Type = corev1.SecretTypeOpaque
		err = r.Create(ctx, s)
	case changed:
		err = r.Update(ctx, s)
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := r.tellGateway(ctx, conf); err != nil {
		return ctrl.Result{}, err
	}
	taken, err := r.taken(ctx, mark)
	if err != nil {
		return ctrl.Result{}, err
	}
	// A provider counts once the gateway runs its route: no agent takes a
	// task before. A model of the cell also once it answers.
	answers := slices.ContainsFunc(m.Providers, func(p cell.ModelProvider) bool {
		return p.Provider == cell.ProviderCell && slices.ContainsFunc(own.Items, func(o cellv1.Model) bool {
			return cell.LocalModelPrefix+o.Name == p.Model && !o.Spec.Embeddings && o.Status.Ready > 0
		})
	})
	view.Configured = taken && (view.Configured || answers)
	view.Pending = routed && !view.Configured
	raw, err := json.Marshal(view)
	if err != nil {
		return ctrl.Result{}, err
	}
	// Nothing changes when the reload time is up: look again.
	if again := 15 * time.Second; view.Pending && (wait.RequeueAfter == 0 || wait.RequeueAfter > again) {
		if !taken {
			again = 2 * time.Second
		}
		wait.RequeueAfter = again
	}
	cm := corev1ac.ConfigMap(cell.ModelsStatus, cell.SystemNamespace).WithData(map[string]string{cell.ModelsStatusKey: string(raw), cell.ModelsVersionKey: settings.ResourceVersion})
	return wait, r.Apply(ctx, cm, client.FieldOwner(fieldOwner), client.ForceOwnership)
}

// modelGateway is the model gateway's Deployment; annotationRoute on its
// pods is the route they were restarted for, annotationConfig a hash of the
// configuration they were last told of.
var (
	modelGateway     = cell.ModelsSecret
	annotationRoute  = cellv1.GroupVersion.Group + "/route"
	annotationConfig = cellv1.GroupVersion.Group + "/config"
)

// tellGateway brings a new configuration into the running gateway within
// seconds (E-875): left alone, the kubelet refreshes a mounted Secret about
// once a minute, and so long a removed key would still work. A changed
// annotation on the pod makes it refresh at once, and the gateway reloads
// the file without a restart, so no call is cut off.
func (r *ModelsReconciler) tellGateway(ctx context.Context, conf []byte) error {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": modelGateway}); err != nil {
		return err
	}
	h := sha256.Sum256(conf)
	sum := hex.EncodeToString(h[:])[:16]
	for _, pod := range pods.Items {
		if pod.DeletionTimestamp != nil || pod.Annotations[annotationConfig] == sum {
			continue
		}
		patch := client.MergeFrom(pod.DeepCopy())
		metav1.SetMetaDataAnnotation(&pod.ObjectMeta, annotationConfig, sum)
		if err := r.Patch(ctx, &pod, patch); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

// routeMark begins the name of a model that says which route the running
// gateway has: only the platform sees it in the list, and it answers nobody.
const routeMark = cell.LocalModelPrefix + "route-"

// routePatience is how long the gateway may take for a new route: the kubelet
// brings one it was not told of within a minute and a half.
const routePatience = 3 * time.Minute

// taken tells whether the running gateway has the route with mark. It takes
// a changed one by itself within a second (tellGateway), so nobody's answer
// is cut off when an admin picks another model (E-1241). One that does not is
// restarted, once: the agents wait for it.
func (r *ModelsReconciler) taken(ctx context.Context, mark string) (bool, error) {
	if r.Lists == nil {
		return false, nil
	}
	list, err := r.Lists(ctx)
	if err == nil && strings.Contains(list, `"`+mark+`"`) {
		r.asked = ""
		return true, nil
	}
	if r.asked != mark {
		r.asked, r.askedSince = mark, time.Now()
	}
	if time.Since(r.askedSince) < routePatience {
		return false, nil
	}
	var gw appsv1.Deployment
	if err := r.Get(ctx, system(modelGateway), &gw); err != nil || gw.Spec.Template.Annotations[annotationRoute] == mark {
		return false, client.IgnoreNotFound(err)
	}
	log.FromContext(ctx).Info("the model gateway does not take its new route: it starts again", "error", err)
	patch := client.MergeFrom(gw.DeepCopy())
	metav1.SetMetaDataAnnotation(&gw.Spec.Template.ObjectMeta, annotationRoute, mark)
	return false, r.Patch(ctx, &gw, patch)
}

// nowhere is an address nothing in the gateway's pod listens on: a request
// sent there fails at once.
const nowhere = "http://127.0.0.1:1/v1"

// modelsKey is a key to the gateway, the account it counts for and, for
// an app, its name, the models it declared and whether it speaks; for an agent
// the model of its own it asks for (E-201).
type modelsKey struct {
	account string
	key     []byte
	// hash stands in for key where only it is kept: sha256:<hex>.
	hash   string
	app    string
	models []cellv1.AppModel
	speech bool
	asks   string
	// traced: its calls go to the apps that take traces (E-777).
	traced bool
}

// jobOf is the job an alias stands for, "" for any other name.
func jobOf(alias string) string {
	return map[string]string{cell.ModelAlias: cell.JobThink, cell.FastAlias: cell.JobQuick}[alias]
}

// appModel renders how the gateway reaches the model an app declared:
// default and fast for the first provider's, cell-<name> for one the cell
// runs, <provider>/<model> or a model of the first hosted provider by its
// name.
// ok is false for a name no provider set can answer.
func appModel(target string, m cell.Models, routes map[string]map[string]any, hosted *cell.ModelProvider) (kind any, params map[string]any, ok bool) {
	provider, model, qualified := strings.Cut(target, "/")
	alias := target == cell.ModelAlias || target == cell.FastAlias
	if w := m.Ways[jobOf(target)]; alias && len(w.Models) > 0 {
		return appModel(w.Models[0].Model, m, routes, hosted)
	}
	switch {
	case strings.HasPrefix(target, cell.LocalModelPrefix):
		if params = maps.Clone(routes[target]); params == nil {
			params = map[string]any{"baseUrl": nowhere}
		}
		return cellModels, params, true
	case alias && len(m.Providers) > 0:
		kind, params = gatewayProvider(m.Providers[0], routes)
		params["model"] = m.Providers[0].Model
		if target == cell.FastAlias && m.Providers[0].Fast != "" {
			params["model"] = m.Providers[0].Fast
		}
	case qualified && m.Provider(provider) != nil && m.Provider(provider).Provider != cell.ProviderCell:
		kind, params = gatewayProvider(*m.Provider(provider), routes)
		params["model"] = model
	case !qualified && !alias && hosted != nil:
		kind, params = gatewayProvider(*hosted, routes)
		params["model"] = target
	default:
		return nil, nil, false
	}
	return kind, params, true
}

// Failover between providers (E-280): a provider that fails (5xx, no
// connection or no word within firstWord), is busy (429) or refuses the
// cell's key or account (401, 402; E-1055) this many times in a row pauses for
// pauseFor, and calls to the cell's model go to the next one. Two, so an
// agent's retries reach the next provider within one call. A 403 is about the
// call more often than the key: a prompt its filter turned down.
const (
	failuresBeforePause = 2
	providerFails       = "response.code in [401, 402, 429] || response.code >= 500"
	// firstWord is just under the 10 minutes after which agents and the usual
	// SDKs give up: a call its client ended tells the gateway nothing. A
	// streamed answer may take longer once it began.
	firstWord = "9m"
	pauseFor  = "1m"
)

// answerRoom is how long an answer may get, its thinking included, where the
// caller names no limit. Anthropic wants one with each call, and the gateway
// puts 4096 there: longer answers of apps were cut off and paid for twice
// (E-1664). Every model that is not retired takes this much.
const answerRoom = 32_000

func longAnswers(models []any) []any {
	for _, m := range models {
		if m := m.(map[string]any); m["provider"] == "anthropic" {
			m["defaults"] = map[string]any{"max_tokens": answerRoom}
		}
	}
	return models
}

// An OpenAI-compatible server is reached through Chat Completions alone,
// which every such server has (E-447): the gateway's openAI provider turns
// the Anthropic Messages API into the Responses API, which llama.cpp
// answers in a shape the gateway cannot read (an empty 200, checked
// against v1.7.0). A model of the cell answers or makes vectors (E-482); a
// hosted provider may do both.
var (
	cellModels   = map[string]any{"custom": map[string]any{"formats": []any{map[string]any{"type": "completions"}}}}
	cellVectors  = map[string]any{"custom": map[string]any{"formats": []any{map[string]any{"type": "embeddings"}}}}
	hostedOpenAI = map[string]any{"custom": map[string]any{"formats": []any{map[string]any{"type": "completions"}, map[string]any{"type": "embeddings"}}}}
)

// gatewayProvider renders how the gateway reaches p: its provider and
// params, without a model but for the cell's own. The one place that
// knows a provider's API (guardrail 9).
func gatewayProvider(p cell.ModelProvider, routes map[string]map[string]any) (any, map[string]any) {
	if p.Provider == cell.ProviderCell {
		if r := routes[p.Model]; r != nil {
			return cellModels, maps.Clone(r)
		}
		return cellModels, map[string]any{"model": p.Model, "baseUrl": nowhere}
	}
	params := map[string]any{}
	if p.APIKey != "" {
		params["apiKey"] = p.APIKey
	}
	// The gateway takes baseUrl as the whole prefix: the Anthropic API's
	// is /v1, which an OpenAI-compatible address already has.
	if p.Provider == cell.ProviderOpenAI {
		if p.BaseURL != "" {
			params["baseUrl"] = p.BaseURL
		}
		return hostedOpenAI, params
	}
	if p.BaseURL != "" {
		params["baseUrl"] = p.BaseURL + "/v1"
	}
	return "anthropic", params
}

// mediaRoutes are the ways for pictures and films (E-1731), on a port of
// their own since no model answers there: what an app or a key from outside
// asks goes to the API with the name of its account, and what the API asks a
// provider goes there with that provider's key. Only the platform takes the
// second one: nobody else spends a provider's money past the budget.
func mediaRoutes(m cell.Models, keys []any) []any {
	route := func(prefixes []string, rewrite, allow, host string, policies, backend map[string]any) any {
		policies["apiKey"] = map[string]any{"mode": "strict", "keys": keys}
		policies["authorization"] = map[string]any{"rules": []any{map[string]any{"allow": allow}}}
		if rewrite != "" {
			// The provider's own name as the host: many share one address.
			policies["urlRewrite"] = map[string]any{"path": map[string]any{"prefix": rewrite}, "authority": map[string]any{"full": strings.TrimSuffix(host, ":443")}}
		}
		to := map[string]any{"host": host}
		if len(backend) > 0 {
			to["policies"] = backend
		}
		matches := []any{}
		for _, p := range prefixes {
			matches = append(matches, map[string]any{"path": map[string]any{"pathPrefix": p}})
		}
		return map[string]any{"gateways": []string{"media"}, "matches": matches,
			"policies": policies, "backends": []any{to}}
	}
	out := []any{}
	for _, p := range m.Providers {
		u, err := url.Parse(p.BaseURL)
		if p.Provider != cell.ProviderOpenAI || err != nil || u.Host == "" {
			continue
		}
		port, backend := cmp.Or(u.Port(), map[bool]string{true: "443", false: "80"}[u.Scheme == "https"]), map[string]any{}
		if u.Scheme == "https" {
			backend["backendTLS"] = map[string]any{}
		}
		if p.APIKey != "" {
			backend["backendAuth"] = map[string]any{"key": p.APIKey}
		}
		out = append(out, route([]string{"/to/" + p.Name + "/"}, strings.TrimSuffix(u.Path, "/")+"/", fmt.Sprintf("apiKey.account == %q", cell.PlatformAccount), net.JoinHostPort(u.Hostname(), port), map[string]any{}, backend))
	}
	// Only these: the same port of the API takes traces and the news of mail,
	// and asks nobody who they are.
	return append(out, route([]string{"/v1/images", "/v1/videos"}, "", fmt.Sprintf("apiKey.account.startsWith(%q) || apiKey.account.startsWith(%q)", cell.AppAccountPrefix, cell.ClientPrefix), cell.MediaHost,
		map[string]any{"transformations": map[string]any{"request": map[string]any{"set": map[string]string{cell.AccountHeader: "apiKey.account"}}}}, nil))
}

// speechBucket picks the bucket a request counts in for the speech limit
// (E-447): the account's for audio, else one of the account and second.
const speechBucket = `request.path.startsWith("/v1/audio/") ? apiKey.account : apiKey.account + " " + string(request.startTime).substring(0, 19)`

// appDayBucket is the bucket of an app's tokens for its day (E-541): the
// app's account; every other account gets one per second, never emptied.
var appDayBucket = fmt.Sprintf(`apiKey.account.startsWith(%q) ? apiKey.account : apiKey.account + " " + string(request.startTime).substring(0, 19)`, cell.AppAccountPrefix)

// tokenBucket is the bucket a request's tokens count in: the account's. The
// platform's own gets one per second, which it never empties: the hour's
// limit is for agents and apps, and the knowledge is read once (E-482).
var tokenBucket = fmt.Sprintf(`apiKey.account == %q ? apiKey.account + " " + string(request.startTime).substring(0, 19) : apiKey.account`, cell.PlatformAccount)

// budgetThinkers are the Claude models that think within a budget of tokens;
// every one after them takes an effort instead and refuses a budget.
var budgetThinkers = regexp.MustCompile(`claude-(instant|[0-3]|(opus|sonnet|haiku)-4(-[015])?([-@]\d{8}.*)?$)`)

// modelCatalog tells the gateway which models take an effort (E-1059). It
// turns the effort a call asks for into a budget for each Claude model its
// own list does not name yet, so on the day a new one came out it refused
// every call. The gateway knows whole names only: those the cell has set. It
// takes a change without a restart.
func modelCatalog(m cell.Models, accounts []modelsKey) []any {
	asked := []string{m.LongContext.Model}
	for _, p := range m.Providers {
		asked = append(asked, p.Model, p.Fast)
	}
	for _, job := range []string{cell.JobThink, cell.JobQuick} {
		for _, x := range m.Ways[job].Models {
			asked = append(asked, x.Model)
		}
	}
	for _, a := range accounts {
		asked = append(asked, a.asks)
		for _, am := range a.models {
			asked = append(asked, am.Target())
		}
	}
	models := map[string]any{}
	for _, name := range asked {
		for _, p := range m.Providers {
			name = strings.TrimPrefix(name, p.Name+"/")
		}
		if strings.Contains(name, "claude-") && !budgetThinkers.MatchString(name) {
			models[name] = map[string]any{"tags": []string{"adaptive_thinking"}}
		}
	}
	if len(models) == 0 {
		return nil
	}
	return []any{map[string]any{"inline": map[string]any{"providers": map[string]any{"anthropic": map[string]any{"models": models}}}}}
}

// modelsConfig renders the gateway's configuration: the name of a model
// the cell runs goes to its copies (E-230), the aliases to the first
// provider's usual or fast model (E-485) and, while that one fails, to the
// next one's (E-280), <provider>/<model> to that provider, every other name
// to the model an app declared or, for an agent or a key from outside, by
// itself to the first provider of the internet; only a known key gets through, and its
// tokens count for its account. Without a provider the gateway serves
// only the cell's models. They are not part of the route a change of which
// restarts the gateway: it reloads them, and agents go on.
func modelsConfig(m cell.Models, accounts []modelsKey, own []cellv1.Model, mark string) ([]byte, error) {
	keys := []any{}
	for _, a := range accounts {
		hash := a.hash
		if hash == "" {
			if len(a.key) == 0 {
				continue
			}
			sum := sha256.Sum256(a.key)
			hash = "sha256:" + hex.EncodeToString(sum[:])
		}
		keys = append(keys, map[string]any{"keyHash": hash, "metadata": map[string]string{"account": a.account}})
	}
	policies := map[string]any{"apiKey": map[string]any{
		// Bearer in Authorization, as the OpenAI SDKs send it and the
		// Anthropic ones with an auth token; the gateway removes it and
		// sends the provider's own key.
		"mode": "strict",
		"keys": keys,
	}}
	// One bucket per account: a runaway agent or app stops at its own
	// limit, not at everyone's.
	limits := []any{}
	if m.TokensPerHour > 0 {
		limits = append(limits, map[string]any{
			"type": "tokens", "key": tokenBucket,
			"maxTokens": m.TokensPerHour, "tokensPerFill": m.TokensPerHour, "fillInterval": "1h",
		})
	}
	if m.AppTokensPerDay > 0 && slices.ContainsFunc(accounts, func(a modelsKey) bool { return a.app != "" }) {
		limits = append(limits, map[string]any{
			"type": "tokens", "key": appDayBucket,
			"maxTokens": m.AppTokensPerDay, "tokensPerFill": m.AppTokensPerDay, "fillInterval": "24h",
		})
	}
	if slices.ContainsFunc(accounts, func(a modelsKey) bool { return a.speech }) {
		// Speech counts no tokens, so its calls are counted. The gateway
		// applies a limit to every request: any other one gets a bucket
		// for its second, which it never empties.
		limits = append(limits, map[string]any{
			"type": "requests", "key": speechBucket,
			"maxTokens": cell.SpeechPerHour, "tokensPerFill": cell.SpeechPerHour, "fillInterval": "1h",
		})
	}
	if len(limits) > 0 {
		policies["localRateLimit"] = limits
	}
	if len(m.Providers) > 1 || len(m.Ways[cell.JobThink].Models) > 1 || len(m.Ways[cell.JobQuick].Models) > 1 {
		policies["timeout"] = map[string]any{"requestTimeout": firstWord}
	}
	models := []any{}
	// The params of each name of the cell's own that runs.
	routes := map[string]map[string]any{}
	for _, o := range own {
		route, kind := cell.LocalModelPrefix+o.Name, cellModels
		if o.Spec.Embeddings {
			kind = cellVectors
		}
		routes[route] = map[string]any{"model": route, "baseUrl": cell.ModelURL(o.Name)}
		models = append(models, map[string]any{"name": route, "provider": kind, "params": routes[route]})
	}
	// Any other name of the cell's own fails in the gateway, so a model
	// removed or not yet there never sends its prompts to the provider, nor
	// gets an answer from another model. The gateway takes the most
	// specific name, before list order. Only a call takes it: the model
	// list (a GET) leaves out what nobody can use.
	models = append(models, map[string]any{"name": cell.LocalModelPrefix + "*", "provider": cellModels, "params": map[string]any{"baseUrl": nowhere},
		"authorization": map[string]any{"rules": []any{map[string]any{"allow": `request.method == "POST"`}}}})
	// hosted is the first provider of the internet: names of no provider
	// go there.
	var hosted *cell.ModelProvider
	allow := fmt.Sprintf("apiKey.account.startsWith(%q) || apiKey.account.startsWith(%q)", cell.AgentPrefix, cell.ClientPrefix)
	agents := map[string]any{"rules": []any{map[string]any{"allow": allow}}}
	// The platform reaches a provider by its name alone: once the one an
	// admin chose for the knowledge is gone, no other gets its texts (E-483).
	named := map[string]any{"rules": []any{map[string]any{"allow": fmt.Sprintf("%s || apiKey.account == %q", allow, cell.PlatformAccount)}}}
	// The gateway marks what the provider keeps, where it needs asking
	// (Anthropic, Bedrock); the agent sends none of it (E-94). The tools have
	// a mark of their own: they come first and are most of a call, while the
	// system prompt after them names the task, so without it every task pays
	// for them in full, and again when it opens a topic (E-776).
	caching := map[string]any{"cacheTools": true}
	// Whose answer it is, so that a refusal names its provider (E-1055).
	from := func(provider string) map[string]any {
		return map[string]any{"set": map[string]string{cell.ProviderHeader: provider}}
	}
	// What serves each alias, in turn: each provider's model, or the ones an
	// admin named for the job (E-1730). One alone is never paused.
	targets := map[string][]any{}
	serves := func(alias, name string, p cell.ModelProvider, model string, alone bool) {
		kind, params := gatewayProvider(p, routes)
		params["model"] = model
		target := map[string]any{"name": name, "visibility": "internal", "provider": kind, "params": params, "promptCaching": caching, "responseHeaders": from(p.Name)}
		if !alone {
			target["health"] = map[string]any{"unhealthyExpression": providerFails,
				"eviction": map[string]any{"consecutiveFailures": failuresBeforePause, "duration": pauseFor}}
		}
		models = append(models, target)
		targets[alias] = append(targets[alias], map[string]any{"model": name, "priority": len(targets[alias])})
	}
	for _, alias := range []string{cell.ModelAlias, cell.FastAlias} {
		way := m.Ways[jobOf(alias)].Models
		for _, x := range way {
			p, model := cell.ModelProvider{Name: cell.ProviderCell, Provider: cell.ProviderCell, Model: x.Model}, x.Model
			if !strings.HasPrefix(x.Model, cell.LocalModelPrefix) {
				name, own, _ := strings.Cut(x.Model, "/")
				p, model = *m.Provider(name), own
			}
			serves(alias, alias+":"+x.Model, p, model, len(way) == 1)
		}
	}
	for i, p := range m.Providers {
		kind, params := gatewayProvider(p, routes)
		alone := len(m.Providers) == 1
		if len(m.Ways[cell.JobThink].Models) == 0 {
			serves(cell.ModelAlias, cell.ModelAlias+":"+p.Name, p, p.Model, alone)
		}
		switch {
		case len(m.Ways[cell.JobQuick].Models) > 0:
		case p.Fast == "" && len(m.Ways[cell.JobThink].Models) == 0:
			// The same model: it pauses for both at once.
			targets[cell.FastAlias] = append(targets[cell.FastAlias], map[string]any{"model": cell.ModelAlias + ":" + p.Name, "priority": i})
		default:
			serves(cell.FastAlias, cell.FastAlias+":"+p.Name, p, cmp.Or(p.Fast, p.Model), alone)
		}
		if p.Provider == cell.ProviderCell {
			continue
		}
		if hosted == nil {
			hosted = &m.Providers[i]
		}
		// An agent's own model (E-201) and any model a key from outside
		// asks for (E-231) go by name, so a new one needs no new
		// configuration and no reload; the provider gets its own name.
		models = append(models, map[string]any{"name": p.Name + "/*", "provider": kind, "params": params, "promptCaching": caching, "responseHeaders": from(p.Name),
			"transformation": map[string]any{"model": fmt.Sprintf("llmRequest.model.regexReplace(%q, \"\")", "^"+p.Name+"/")},
			"authorization":  named})
	}
	// An app reaches each model it declared under its own name for it
	// (E-447), and the first one under any other name: software that sends
	// a name of its own still works, and its key reaches no other hosted
	// model (E-230). The gateway takes the most specific name first, then
	// the first entry of a name the key may use.
	speech := map[string]map[string]any{
		cell.TranscriptionModel: {"model": cell.SpeechModelName, "baseUrl": cell.SpeechURL + "/v1"},
		cell.SpeechModel:        {"model": cell.SpeechModel, "baseUrl": cell.VoiceURL},
	}
	paths := map[string]string{cell.TranscriptionModel: "/v1/audio/transcriptions", cell.SpeechModel: "/v1/audio/speech"}
	// The cell's speech model and voice, only for apps that declared speech
	// (E-447): what is said stays in the cell unless an
	// admin named others for it. An app's audio goes there by
	// its path whatever model it names, before its first model's catch-all.
	var speakers []string
	jobs := map[string]string{cell.TranscriptionModel: cell.JobListen, cell.SpeechModel: cell.JobSpeak}
	for _, a := range accounts {
		if !a.speech || len(a.key) == 0 {
			continue
		}
		speakers = append(speakers, fmt.Sprintf("%q", a.account))
		// Where an admin named who listens or reads aloud, the API has it done
		// and counts it with the app (E-1732).
		for _, name := range []string{cell.TranscriptionModel, cell.SpeechModel} {
			if len(m.Ways[jobs[name]].Models) == 0 {
				continue
			}
			for _, as := range []string{name, "*"} {
				models = append(models, map[string]any{"name": as, "provider": "openAI", "params": map[string]any{"model": name, "baseUrl": "http://" + cell.MediaHost + cell.SoundPath},
					"requestHeaders": map[string]any{"set": map[string]string{cell.AccountHeader: a.account}},
					"authorization":  map[string]any{"rules": []any{map[string]any{"allow": fmt.Sprintf("apiKey.account == %q && request.path == %q", a.account, paths[name])}}}})
			}
		}
	}
	if len(speakers) > 0 {
		them := "apiKey.account in [" + strings.Join(speakers, ", ") + "]"
		for _, name := range []string{cell.TranscriptionModel, cell.SpeechModel} {
			if len(m.Ways[jobs[name]].Models) > 0 {
				continue
			}
			// The gateway serves /audio/speech without /v1 too, which the
			// speech limit does not count: only the full path passes.
			rule := map[string]any{"rules": []any{map[string]any{"allow": fmt.Sprintf("%s && request.path == %q", them, paths[name])}}}
			models = append(models,
				map[string]any{"name": name, "provider": "openAI", "params": speech[name], "authorization": rule},
				map[string]any{"name": "*", "provider": "openAI", "params": speech[name], "authorization": rule})
		}
	}
	routing := map[string]map[string]any{}
	virtual := []any{}
	for alias, ts := range targets {
		routing[alias] = map[string]any{"failover": map[string]any{"targets": ts}}
	}
	// Work that is shared goes to each model by its weight, and while that
	// one fails to the others in turn (E-1730).
	for _, alias := range []string{cell.ModelAlias, cell.FastAlias} {
		w := m.Ways[jobOf(alias)]
		if !w.Share || len(w.Models) < 2 {
			continue
		}
		var parts []any
		for i, x := range w.Models {
			name := fmt.Sprintf("%s:part-%d", alias, i+1)
			var ts []any
			for j := range w.Models {
				ts = append(ts, map[string]any{"model": alias + ":" + w.Models[(i+j)%len(w.Models)].Model, "priority": j})
			}
			virtual = append(virtual, map[string]any{"name": name, "routing": map[string]any{"failover": map[string]any{"targets": ts}}})
			parts = append(parts, map[string]any{"model": name, "weight": x.Weight})
		}
		routing[alias] = map[string]any{"weighted": map[string]any{"targets": parts}}
	}
	var appVirtual []any
	for _, a := range accounts {
		if len(a.key) == 0 {
			continue
		}
		own := map[string]any{"rules": []any{map[string]any{"allow": fmt.Sprintf("apiKey.account == %q", a.account)}}}
		for i, am := range a.models {
			kind, params, ok := appModel(am.Target(), m, routes, hosted)
			if !ok {
				continue
			}
			e := map[string]any{"name": cell.AppModelName(a.app, am.Name), "provider": kind, "params": params, "authorization": own}
			if !strings.HasPrefix(am.Target(), cell.LocalModelPrefix) {
				e["promptCaching"] = caching
			}
			if to := routing[am.Target()]; to != nil {
				// The cell's models fail over as for everyone (E-280): a
				// virtual model of the app's name, which reaches nothing
				// any key does not reach as default or fast.
				appVirtual = append(appVirtual, map[string]any{"name": e["name"], "routing": to})
			} else {
				models = append(models, e)
			}
			if i == 0 {
				first := maps.Clone(e)
				first["name"] = "*"
				models = append(models, first)
			}
		}
	}
	if hosted != nil {
		kind, params := gatewayProvider(*hosted, routes)
		models = append(models, map[string]any{"name": "*", "provider": kind, "params": params, "promptCaching": caching, "responseHeaders": from(hosted.Name), "authorization": agents})
	}
	// Any other key asking for the speech names fails in the gateway
	// instead of falling through to a hosted provider with the recording.
	for _, name := range []string{cell.TranscriptionModel, cell.SpeechModel} {
		models = append(models, map[string]any{"name": name, "provider": "openAI", "params": map[string]any{"baseUrl": nowhere},
			"authorization": map[string]any{"rules": []any{map[string]any{"allow": `request.method == "POST"`}}}})
	}
	if mark != "" { // which route this is, for the platform alone to see (taken)
		models = append(models, map[string]any{"name": mark, "provider": "openAI", "params": map[string]any{"baseUrl": nowhere},
			"authorization": map[string]any{"rules": []any{map[string]any{"allow": fmt.Sprintf("apiKey.account == %q", cell.PlatformAccount)}}}})
	}
	llm := map[string]any{
		"port":     3000,
		"models":   longAnswers(models),
		"policies": policies,
	}
	// The cell's models, failing over in the providers' order; one
	// provider alone is never paused.
	for _, alias := range []string{cell.ModelAlias, cell.FastAlias} {
		if to := routing[alias]; to != nil {
			virtual = append(virtual, map[string]any{"name": alias, "routing": to})
		}
	}
	if virtual = append(virtual, appVirtual...); len(virtual) > 0 {
		llm["virtualModels"] = virtual
	}
	// Agent conversations grow, and a task's files go along on each call
	// (up to 13 MiB, E-209); the default buffer is too small for them.
	front := map[string]any{"http": map[string]any{"maxBufferSize": 32 << 20}}
	traced := []string{}
	for _, a := range accounts {
		if a.traced && len(a.key) > 0 {
			traced = append(traced, fmt.Sprintf("%q", a.account))
		}
	}
	if len(traced) > 0 {
		// What the apps an admin looks into ask their models goes to the
		// API, which passes it on (E-777); every other account's calls stay
		// out. Sampling comes before the key is read, so the filter tells
		// them apart.
		front["tracing"] = map[string]any{
			"host": cell.ModelTracesHost, "path": cell.ModelTracesPath, "protocol": "http",
			"randomSampling": "true", "clientSampling": "true", "parentNotSampled": "true",
			"filter": "apiKey.account in [" + strings.Join(traced, ", ") + "]",
			"attributes": map[string]string{
				cell.TraceAccount: "apiKey.account", cell.TracePrompt: "toJson(llm.prompt)",
				cell.TraceCompletion: "toJson(llm.completion)", cell.TraceToolCalls: "toJson(llm.toolCalls)",
			},
		}
	}
	// Token usage per account, read by the API (GET /v0/models/usage).
	conf := map[string]any{"metrics": map[string]any{"fields": map[string]any{"add": map[string]any{"account": "apiKey.account"}}}}
	if c := modelCatalog(m, accounts); c != nil {
		conf["modelCatalog"] = c
	}
	return yaml.Marshal(map[string]any{
		"config":           conf,
		"frontendPolicies": front,
		"llm":              llm,
		"gateways":         map[string]any{"media": map[string]any{"port": cell.MediaPort}},
		"routes":           mediaRoutes(m, keys),
	})
}
