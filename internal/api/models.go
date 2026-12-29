package api

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/resourceversion"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// The model providers (E-80, E-280): an admin sets them, the API checks
// each key against its provider and writes it; the operator configures
// the gateway. The API never reads a key back.

func (s *Server) getModels(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	a := agentOf(r.Context())
	if a == nil {
		refused, err := cell.RefusedProviders(r.Context(), s.Kube, s.now())
		if err != nil {
			return err
		}
		for _, p := range refused {
			if i := slices.IndexFunc(v.Providers, func(x cell.ProviderView) bool { return x.Name == p.Name }); i >= 0 {
				v.Providers[i].Refused = &cell.ProviderRefuses{Refusal: p.Refusal, Detail: health.Refuses(p) + " " + health.RefusedMeans(p), Next: health.RefusedHelp(p)}
			}
		}
		writeJSON(w, http.StatusOK, v)
		return nil
	}
	// Before a model call of a running task: is it still for its person?
	// A pending one's claim tells that (E-280).
	task := r.URL.Query().Get("task")
	var t cellv1.Task
	if task != "" {
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: task}, &t); client.IgnoreNotFound(err) != nil {
			return err
		}
		if t.Status.Phase != cellv1.RunPending && t.Status.Phase != "" {
			if err := s.stillFor(r.Context(), task); err != nil {
				return err
			}
		}
	}
	m, err := s.modelFor(r.Context(), a, task)
	if err != nil {
		return err
	}
	// A long call goes to the model for long ones: it answers, or not,
	// and its budget counts (E-280).
	long := r.URL.Query().Get("long") != "" && v.LongContext != nil
	route := m
	if long {
		route = v.LongContext.Model
	}
	// An agent on a model the cell runs waits for that model, not for the
	// providers (E-230).
	if strings.HasPrefix(route, cell.LocalModelPrefix) {
		name := strings.TrimPrefix(route, cell.LocalModelPrefix)
		var model cellv1.Model
		// A name no Model can have is one that does not run.
		var err error = apierrors.NewNotFound(cellv1.GroupVersion.WithResource("models").GroupResource(), name)
		if cell.LocalModelName.MatchString(name) {
			err = s.Kube.Get(r.Context(), client.ObjectKey{Name: name}, &model)
		}
		switch {
		// One that still downloads is pending: a running task waits for it.
		case err == nil:
			v.Configured = model.Status.Ready > 0
			v.Pending = !v.Configured && (model.Spec.Replicas == nil || *model.Spec.Replicas > 0)
		case !apierrors.IsNotFound(err):
			return err
		default:
			v.Configured, v.Pending = false, false
		}
	}
	// A model of a provider no longer set reaches nothing.
	if strings.Contains(route, "/") && !v.Settings().Names(route) {
		v.Configured, v.Pending = false, false
	}
	// An agent asks before each model call whether it may (E-169).
	// Every model that may answer the call counts: its own, or the
	// providers' in turn for the cell's, and for a long conversation the
	// one for long ones (E-280).
	reached, others := "", false
	if v.Configured || v.Pending {
		gated := v.Answering(m)
		// A long call goes to the model for long ones alone.
		if long {
			gated = []string{cell.ProviderModel(v.LongContext.Model)}
		}
		// A person's task counts toward their departments (E-284).
		requester := ""
		if t.Spec.Requester.Kind == "Human" {
			requester = t.Spec.Requester.Name
		}
		if reached, err = s.budgetReached(r.Context(), a.Name, requester, gated...); err != nil {
			return err
		}
		if reached != "" && task != "" {
			if others, err = s.othersMay(r.Context(), a, &t, requester, v); err != nil {
				return err
			}
		}
	}
	room := modelRoom(v, m, long)
	// Its model, asked for at each call (E-201): a change counts in running
	// tasks too, and no task asks for a model nobody names.
	writeJSON(w, http.StatusOK, struct {
		cell.ModelsView
		BudgetReached string `json:"budgetReached" said:"platform"`
		OthersMay     bool   `json:"othersMay,omitempty"`
		AgentModel    string `json:"agentModel,omitempty"`
		Context       int    `json:"context,omitempty"`
	}{v, reached, others, m, room})
	return nil
}

// modelRoom is how much one call for m takes, 0 for what a provider's does: a
// model the cell runs takes far less (E-890).
func modelRoom(v cell.ModelsView, m string, long bool) int {
	names := v.Answering(m)
	if m == "" || m == cell.ModelAlias || m == cell.FastAlias {
		// The others in the providers' order only step in; the models an admin
		// named for the job may each get any call.
		job := cell.JobThink
		if m == cell.FastAlias {
			job = cell.JobQuick
		}
		if len(v.Ways[job].Models) == 0 && len(names) > 0 {
			names = names[:1]
		}
	}
	if !long && slices.ContainsFunc(names, func(x string) bool { return strings.HasPrefix(x, cell.LocalModelPrefix) }) {
		return cell.LocalModelContext
	}
	return 0
}

// modelFor is the model agent a calls in task: the task's, its own, or ""
// for the cell's (E-280); fast is the cell's too (E-485).
func (s *Server) modelFor(ctx context.Context, a *cellv1.Agent, task string) (string, error) {
	var t cellv1.Task
	if task != "" {
		// A task gone takes no more calls: its agent's model counts.
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: task}, &t); client.IgnoreNotFound(err) != nil {
			return "", err
		}
	}
	return cmp.Or(t.Spec.Model, modelOf(a, "")), nil
}

// checkModel checks a model an agent or a task names: empty for the
// cell's usual, fast for its fast one, a model the cell runs, or
// <provider>/<model> of a provider set (E-280).
func checkModel(name string, v cell.ModelsView) error {
	switch {
	case name == "", name == cell.FastAlias:
		return nil
	case name == cell.ModelAlias:
		return errorf(http.StatusBadRequest, "This name is taken by the cell | %s stands for the cell's own choice. | Leave the field empty to use it.", cell.ModelAlias)
	case strings.HasPrefix(name, cell.LocalModelPrefix) && !cell.LocalModelName.MatchString(strings.TrimPrefix(name, cell.LocalModelPrefix)):
		return errorf(http.StatusBadRequest, "There is no model of this name | A model the cell runs itself starts with %s, then small letters, digits and dashes. | Pick one from the list.", cell.LocalModelPrefix)
	case v.Settings().Names(name):
		return nil
	}
	var names []string
	for _, p := range v.Providers {
		if p.Provider != cell.ProviderCell {
			names = append(names, p.Name)
		}
	}
	return errorf(http.StatusBadRequest, "There is no model of this name | None of your providers has it, and the cell does not run it itself. | Pick one from the list, or leave the field empty for the usual one. | raw: <provider>/<model> of %s, fast, or %s<name>", strings.Join(names, ", "), cell.LocalModelPrefix)
}

// models is the providers, and the version of the settings they are of:
// the ones an admin saved until the operator tells them or a later version
// (one bootstrap wrote, say), then what the operator tells.
func (s *Server) models(ctx context.Context) (cell.ModelsView, string, error) {
	v, version, err := s.told(ctx)
	if err != nil {
		return v, version, err
	}
	// Unread while the database does not answer: a save is rare, and the
	// operator tells it within moments.
	raw, err := s.shared().State(ctx, modelsSaved)
	if err != nil {
		s.log().Warn("a model save under way is not read", "error", err)
		return v, version, nil
	}
	var saved savedModels
	if raw != nil {
		if err := json.Unmarshal(raw, &saved); err != nil {
			return v, version, err
		}
		if c, cerr := resourceversion.CompareResourceVersion(version, saved.At); version != saved.At && (cerr != nil || c < 0) {
			return saved.View, saved.At, nil
		}
	}
	return v, version, nil
}

// told reads what the operator tells about the providers, and the version
// of the settings it told it from; until it told anything, there is none.
func (s *Server) told(ctx context.Context) (cell.ModelsView, string, error) {
	v := cell.ModelsView{Providers: []cell.ProviderView{}}
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, &cm)
	if apierrors.IsNotFound(err) {
		return v, "", nil
	}
	if err != nil {
		return v, "", err
	}
	if err := json.Unmarshal([]byte(cm.Data[cell.ModelsStatusKey]), &v); err != nil {
		return v, "", fmt.Errorf("ConfigMap %s: %w", cell.ModelsStatus, err)
	}
	return v, cm.Data[cell.ModelsVersionKey], nil
}

type modelsRequest struct {
	// Name names the provider: its models are <name>/<model>. Empty: its
	// type, open for the cell's.
	Name     string `json:"name"`
	Provider string `json:"provider"`
	BaseURL  string `json:"baseUrl"`
	Model    string `json:"model"`
	// Fast is its model for short, simple work (E-485); empty for none.
	Fast string `json:"fast"`
	// APIKey empty keeps the key set before, for the same provider and
	// address.
	APIKey string `json:"apiKey"`
	// Monthly is what all AI together may spend per month, set with
	// the provider; nil keeps the budget, or gives the first one a limit.
	Monthly *float64 `json:"monthly"`
}

// firstMonthly bounds what AI costs from the first provider that costs money
// on (E-897), in the budget's currency: hundreds of short questions or
// dozens of repairs a month, and never a bill that surprises. An admin sets
// another amount in the same form, or any time later.
const firstMonthly = 50

// firstOwnApps is what each person's own apps may spend a month from the
// first provider on (E-1670), within the limit for everything.
const firstOwnApps = 5

// limit is b with the month's limit that comes with provider p: the one
// asked for, else the first one for a cell that never paid for a model.
// changed says whether it is another. A server of their own costs nothing
// and brings none. The very first provider also opens the models to
// people's own apps, unless somebody set a budget before.
func (req modelsRequest) limit(b Budget, before cell.ModelsView, p cell.ModelProvider) (_ Budget, changed bool) {
	was, own := b.Monthly, b.OwnApps
	if len(before.Providers) == 0 && b.Monthly == 0 && len(b.Agents)+len(b.Departments)+len(b.Apps)+len(b.Keys) == 0 && b.OwnApps == 0 {
		b.OwnApps = firstOwnApps
	}
	switch {
	case req.Monthly != nil:
		b.Monthly = *req.Monthly
	case b.Monthly > 0 || len(b.Agents)+len(b.Departments) > 0:
	case slices.ContainsFunc(before.Providers, func(x cell.ProviderView) bool { return x.Provider != cell.ProviderCell }):
	case cell.ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Near():
	default:
		b.Monthly = firstMonthly
	}
	return b, b.Monthly != was || b.OwnApps != own
}

// provider is the request's provider, checked as far as it goes without
// the cell.
func (req modelsRequest) provider() (cell.ModelProvider, error) {
	req.BaseURL = strings.TrimSuffix(req.BaseURL, "/")
	if req.Provider == "" || req.Provider == cell.ProviderAnthropic {
		// The gateway adds the Anthropic API's /v1 itself.
		req.BaseURL = strings.TrimSuffix(req.BaseURL, "/v1")
	}
	if req.Provider == cell.ProviderCell && req.Model != "" && !strings.HasPrefix(req.Model, cell.LocalModelPrefix) {
		req.Model = cell.LocalModelPrefix + req.Model // as the list of open models names it
	}
	p := cell.ModelProvider{Name: req.Name, Provider: req.Provider, BaseURL: req.BaseURL, Model: req.Model, Fast: req.Fast, APIKey: req.APIKey}.WithDefaults()
	if p.Name == "" {
		p.Name = p.Provider
		if p.Provider == cell.ProviderCell {
			p.Name = "open"
		}
	}
	if err := p.Check(); err != nil {
		return p, unfit(err)
	}
	return p, nil
}

// lifts says what a person has to say yes to when a provider comes with a
// month's limit for all AI above the one that holds now, or with none (E-710):
// that costs money, as setModelsBudget does. "" for less, and where none held.
func (b Budget) lifts(monthly *float64) string {
	if monthly == nil || b.Monthly <= 0 || *monthly > 0 && *monthly <= b.Monthly {
		return ""
	}
	if *monthly <= 0 {
		return "All AI together may then spend without a limit; until now " + amount(b.Monthly, b.Currency) + " a month"
	}
	return "All AI together may then spend " + amount(*monthly, b.Currency) + " a month; until now " + amount(b.Monthly, b.Currency)
}

// liftsBudget is Budget.lifts of a call of op with body.
func (s *Server) liftsBudget(ctx context.Context, op *callable, body map[string]json.RawMessage) (string, error) {
	var monthly *float64
	if raw := body["monthly"]; op.ID != "setModels" || raw == nil || json.Unmarshal(raw, &monthly) != nil {
		return "", nil // what does not read is refused as it runs
	}
	b, err := s.budget(ctx)
	return b.lifts(monthly), err
}

// setModels adds a provider or changes one, by its name (E-280).
func (s *Server) setModels(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req modelsRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	p, err := req.provider()
	if err != nil {
		return err
	}
	before, version, err := s.models(r.Context())
	if err != nil {
		return err
	}
	next := before.Settings()
	var old *cell.ProviderView
	if i := slices.IndexFunc(before.Providers, func(x cell.ProviderView) bool { return x.Name == p.Name }); i >= 0 {
		old = &before.Providers[i]
		next.Providers[i] = p
	} else {
		next.Providers = append(next.Providers, p)
	}
	// At another address its models are others: no job waits for one that is
	// not there. An agent's own model is one of its provider's (E-201) too.
	moved := old != nil && old.From() != cell.ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.From()
	var ways map[string]any
	if moved {
		ways = pruned(&next, p.Name)
	}
	if err := next.Check(); err != nil {
		return unfit(err)
	}
	var agents cellv1.AgentList
	if err := s.Kube.List(r.Context(), &agents); err != nil {
		return err
	}
	b, _, err := s.pricedFor(r.Context(), p)
	if err != nil {
		return err
	}
	if why := b.lifts(req.Monthly); why != "" {
		if err := saidYes(r.Context(), c, why); err != nil {
			return err
		}
	}
	b, _ = req.limit(b, before, p)
	if err := b.check(); err != nil {
		return refused(err)
	}
	if moved {
		if err := providerUnused(agents.Items, *old); err != nil {
			return err
		}
	}
	// A key stays only with its provider and address: a key that follows a
	// new address would go wherever an admin points it. The status may lag
	// behind the settings, so the key is kept only on top of the version the
	// status was made from.
	keep := p.APIKey == "" && old != nil && !moved && version != ""
	if p.APIKey == "" && p.Provider == cell.ProviderAnthropic && !keep {
		return errorf(http.StatusBadRequest, "The key is missing | Without it the provider does not answer. | Copy it from your account there.")
	}
	// A kept key was checked when it was set; a new one is checked now. The
	// model in the cell has none and starts once it is set.
	if p.Provider == cell.ProviderCell {
		if err := s.ensureOpenModel(r.Context(), p.Model); err != nil {
			return err
		}
	} else if !keep {
		if err := s.firstQuestion(r.Context(), p); err != nil {
			return err
		}
	}
	f := p.Name + "."
	data := map[string]any{f + "provider": []byte(p.Provider), f + "model": []byte(p.Model), f + "fast": nil, f + "baseUrl": nil}
	if p.Fast != "" {
		data[f+"fast"] = []byte(p.Fast)
	}
	if p.BaseURL != "" {
		data[f+"baseUrl"] = []byte(p.BaseURL)
	}
	maps.Copy(data, ways)
	switch {
	case p.APIKey != "":
		data[f+"apiKey"] = []byte(p.APIKey)
	case !keep:
		// Another provider's or address's key must not go to this one.
		data[f+"apiKey"] = nil
	}
	if old == nil {
		data[cell.ModelsOrder] = []byte(order(next))
	}
	// Read anew: the provider took its time to answer, and a budget an admin
	// saved meanwhile stays.
	if b, priced, err := s.pricedFor(r.Context(), p); err != nil {
		return err
	} else if b, limited := req.limit(b, before, p); priced || limited {
		if err := s.saveBudget(r.Context(), b); err != nil {
			return err
		}
	}
	if err := s.writeModels(w, r, data, version, before, next); err != nil {
		return err
	}
	s.noteProviders(r.Context(), nil, p.Name, nil) // the next call tells anew
	return nil
}

// pricedFor is the budget with the list's prices of p's models, so their
// cost counts from the first call and nobody types what is known (E-485);
// priced says whether one is new.
func (s *Server) pricedFor(ctx context.Context, p cell.ModelProvider) (b Budget, priced bool, err error) {
	if b, err = s.budget(ctx); err != nil {
		return b, false, err
	}
	priced, err = s.listPrices(ctx, cell.ProviderView{Name: p.Name, Provider: p.Provider, BaseURL: p.BaseURL}, &b, p.Model, p.Fast)
	return b, priced, err
}

// listPrices gives b the list's price of each of p's models it has none
// for; the cell's own models cost nothing.
func (s *Server) listPrices(ctx context.Context, p cell.ProviderView, b *Budget, models ...string) (took bool, err error) {
	if p.Provider == cell.ProviderCell {
		return false, nil
	}
	for _, m := range models {
		if m == "" {
			continue
		}
		t, err := s.takePrice(ctx, p, m, b)
		if err != nil {
			return took, err
		}
		took = took || t
	}
	return took, nil
}

// order is the providers' names in their order, as key ModelsOrder holds
// them.
func order(m cell.Models) string {
	var names []string
	for _, p := range m.Providers {
		names = append(names, p.Name)
	}
	return strings.Join(names, " ")
}

// providerUnused refuses a change of provider p while an agent's own model is one
// of p's: its calls would go where its model may not be.
func providerUnused(agents []cellv1.Agent, p cell.ProviderView) error {
	var own []string
	for i := range agents {
		if strings.HasPrefix(agents[i].Spec.Model, p.Name+"/") {
			own = append(own, agents[i].Name)
		}
	}
	if len(own) > 0 {
		return errorf(http.StatusBadRequest, "%s is still in use | These agents think with it: %s. | Give them another model first, under AI.", p.Name, strings.Join(own, ", "))
	}
	return nil
}

// writeModels writes data into the settings by merge patch, on top of the
// version the providers were read at: the order and a kept key are of it.
func (s *Server) writeModels(w http.ResponseWriter, r *http.Request, data map[string]any, version string, before cell.ModelsView, next cell.Models) error {
	body := map[string]any{"data": data}
	if version != "" {
		body["metadata"] = map[string]any{"resourceVersion": version}
	}
	patch, err := json.Marshal(body)
	if err != nil {
		return err
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}}
	// One save at a time, in every API pod: the saved view is of the last
	// write.
	unlock, err := s.lock(r.Context(), lockModels)
	if err != nil {
		return err
	}
	defer unlock()
	err = s.Kube.Patch(r.Context(), secret, client.RawPatch(types.MergePatchType, patch))
	if version != "" && (apierrors.IsConflict(err) || apierrors.IsNotFound(err)) {
		return errorf(http.StatusConflict, "Someone changed the models at the same time | You see an older state. | Open them again, then enter the key once more.")
	}
	if apierrors.IsNotFound(err) {
		secret.Type = corev1.SecretTypeOpaque
		secret.Data = map[string][]byte{}
		for k, v := range data {
			if b, ok := v.([]byte); ok {
				secret.Data[k] = b
			}
		}
		err = s.Kube.Create(r.Context(), secret)
	}
	if err != nil {
		return err
	}
	// Unchanged settings run as the operator tells. Changed ones are
	// pending until the operator tells them (E-211): agents take no task
	// and running tasks wait, also when another save got to the gateway in
	// between.
	v := before
	if secret.ResourceVersion != version {
		v = next.View()
		v.Configured, v.Pending = false, len(next.Providers) > 0
		raw, err := json.Marshal(savedModels{At: secret.ResourceVersion, View: v})
		if err != nil {
			return err
		}
		if err := s.shared().PutState(r.Context(), modelsSaved, raw); err != nil {
			return dbDown(err)
		}
		s.tryWaiting(r.Context())
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// noteProviders keeps which providers refuse the cell for a reason only a
// person ends, for the health check to tell them (E-1055), and forgets one
// that answered the agent of t, or that an admin saved anew (without t). One
// that lacks a model of the cell stays until that model answers: that it has
// another one says nothing. It is told again at the next call, so a failure
// only waits.
func (s *Server) noteProviders(ctx context.Context, t *cellv1.Task, answered string, refused map[string]string) {
	if answered == "" && len(refused) == 0 {
		return
	}
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsRefused}, &cm)
	noted := func(name string) (n cell.NotedRefusal) {
		_ = json.Unmarshal([]byte(cm.Data[name]), &n)
		return n
	}
	model := cell.ModelAlias
	if a := agentOf(ctx); t != nil && a != nil {
		model = cmp.Or(t.Spec.Model, modelOf(a, model))
	}
	note, now := map[string]any{}, s.now().UTC()
	if n := noted(answered); n.Reason != "" && (t == nil || n.Model == "" || n.Model == model) {
		note[answered] = nil
	}
	for name, reason := range refused {
		n := noted(name)
		same := n.Reason == reason && n.Stands(now)
		if name == answered || same && now.Sub(n.Last) < time.Hour || !cell.ProviderName.MatchString(name) ||
			!slices.Contains([]string{cellv1.WaitRefused, cellv1.WaitCredit, cellv1.WaitUnknown}, reason) {
			continue
		}
		if !same {
			n = cell.NotedRefusal{Refusal: cell.Refusal{Reason: reason, Since: now}}
			if reason == cellv1.WaitUnknown {
				n.Model = model
			}
		}
		n.Last = now
		raw, _ := json.Marshal(n)
		note[name] = string(raw)
	}
	if err == nil && len(note) > 0 {
		err = s.patchConfig(ctx, cell.ModelsRefused, note)
	}
	if err != nil {
		s.log().Warn("which AI provider refuses the cell is not kept", "error", err)
	}
}

// removeModelProvider takes a provider out (E-280); calls to the cell's
// model go to the next one.
func (s *Server) removeModelProvider(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name := r.PathValue("name")
	before, version, err := s.models(r.Context())
	if err != nil {
		return err
	}
	i := slices.IndexFunc(before.Providers, func(x cell.ProviderView) bool { return x.Name == name })
	if i < 0 {
		return errorf(http.StatusNotFound, "No provider called %s is connected | It was disconnected, or it has another name. | See what is connected (getModels)", name)
	}
	next := before.Settings()
	next.Providers = slices.Delete(next.Providers, i, i+1)
	ways := pruned(&next, name)
	if err := next.Check(); err != nil {
		return errorf(http.StatusConflict, "This provider is still needed | Long conversations go to one of its models. | Choose another model for them first, then remove it. | raw: %v", err)
	}
	var agents cellv1.AgentList
	if err := s.Kube.List(r.Context(), &agents); err != nil {
		return err
	}
	if err := providerUnused(agents.Items, before.Providers[i]); err != nil {
		return err
	}
	data := map[string]any{cell.ModelsOrder: []byte(order(next))}
	maps.Copy(data, ways)
	if len(next.Providers) == 0 {
		data[cell.ModelsOrder] = nil
	}
	for _, f := range []string{"provider", "baseUrl", "model", "fast", "apiKey"} {
		data[name+"."+f] = nil
	}
	if err := s.writeModels(w, r, data, version, before, next); err != nil {
		return err
	}
	s.noteProviders(r.Context(), nil, name, nil)
	return nil
}

// pruned takes the models of provider name out of the jobs an admin named
// them for (E-1730), and is what to write for it.
func pruned(m *cell.Models, name string) map[string]any {
	data := map[string]any{}
	for _, job := range m.PruneWays(func(model string) bool { return strings.HasPrefix(model, name+"/") }) {
		data[cell.ModelsWay+job] = nil
		if w, ok := m.Ways[job]; ok {
			raw, _ := json.Marshal(w)
			data[cell.ModelsWay+job] = raw
		}
	}
	return data
}

type routingRequest struct {
	// Order names every provider once: the first serves the cell's model.
	Order []string `json:"order"`
	// TokensPerHour limits each agent and app; 0 means no limit.
	TokensPerHour int64             `json:"tokensPerHour"`
	LongContext   *cell.LongContext `json:"longContext"`
}

// setModelRouting sets how calls go to the providers (E-280): their order,
// the model for long conversations and the tokens per hour.
func (s *Server) setModelRouting(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req routingRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	before, version, err := s.models(r.Context())
	if err != nil {
		return err
	}
	next := before.Settings()
	if req.Order != nil {
		var sorted []cell.ModelProvider
		for _, name := range req.Order {
			if p := next.Provider(name); p != nil && !slices.ContainsFunc(sorted, func(x cell.ModelProvider) bool { return x.Name == name }) {
				sorted = append(sorted, *p)
			}
		}
		if len(sorted) != len(req.Order) || len(sorted) != len(next.Providers) {
			return errorf(http.StatusBadRequest, "One provider is missing or there twice | The order needs each of them once: %s. | Put them in order again.", order(next))
		}
		next.Providers = sorted
	}
	next.TokensPerHour, next.LongContext = req.TokensPerHour, cell.LongContext{}
	if req.LongContext != nil {
		next.LongContext = *req.LongContext
	}
	if err := next.Check(); err != nil {
		return unfit(err)
	}
	data := map[string]any{cell.ModelsTokensPerHour: nil, cell.ModelsLongContextModel: nil, cell.ModelsLongContextTokens: nil}
	if len(next.Providers) > 0 {
		data[cell.ModelsOrder] = []byte(order(next))
	}
	if next.TokensPerHour > 0 {
		data[cell.ModelsTokensPerHour] = []byte(strconv.FormatInt(next.TokensPerHour, 10))
	}
	if lc := next.LongContext; lc.Model != "" {
		data[cell.ModelsLongContextModel], data[cell.ModelsLongContextTokens] = []byte(lc.Model), []byte(strconv.FormatInt(lc.Tokens, 10))
	}
	return s.writeModels(w, r, data, version, before, next)
}

// modelsUsage tells the tokens each account used, from the gateway's
// metrics: they count since the gateway last started.
func (s *Server) modelsUsage(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ts, err := s.gatewayTokens(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": perAccount(ts)})
	return nil
}

// gatewayTokens reads the gateway's token sums by account and model.
func (s *Server) gatewayTokens(ctx context.Context) (map[series]sums, error) {
	u := s.ModelsMetrics
	if u == "" {
		u = cell.ModelsMetricsURL
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, upstream(http.StatusServiceUnavailable, err, "The AI does not answer right now")
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, errorf(http.StatusServiceUnavailable, "The AI does not answer right now | The part of the cell that talks to the models sent an error. | Try again in a minute. | raw: HTTP %d", res.StatusCode)
	}
	ts, err := tokenSeries(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("model gateway metrics: %w", err)
	}
	return ts, nil
}

// AccountUsage is the tokens one account used, over its models and per
// model.
type AccountUsage struct {
	Account      string       `json:"account"`
	InputTokens  int64        `json:"inputTokens"`
	OutputTokens int64        `json:"outputTokens"`
	Models       []ModelUsage `json:"models"`
}

// ModelUsage is one account's use of one model: its answered requests and
// tokens. The operation tells what the model did: chat, embeddings,
// transcription or speech; the speech model and voice count requests only.
type ModelUsage struct {
	Model        string `json:"model"`
	Operation    string `json:"operation"`
	Requests     int64  `json:"requests"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
}

// series is one account's calls to one model; sums are its input and
// output tokens, its answered requests and what they did. Of the input,
// cached was read from the provider's cache and written went into it.
type (
	series struct{ account, model string }
	sums   struct {
		input, cached, written, output, requests int64
		operation                                string
	}
)

var metricLabel = regexp.MustCompile(`(\w+)="((?:[^"\\]|\\.)*)"`)

// tokenSeries sums the gateway's token histogram and its answered requests
// per account and model, over routes. The model is the one that answered,
// else the one asked for.
func tokenSeries(in io.Reader) (map[series]sums, error) {
	const (
		tokens   = "agentgateway_gen_ai_client_token_usage_sum{"
		requests = "agentgateway_gen_ai_server_request_duration_count{"
	)
	out := map[series]sums{}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), tokens)
		counted := false
		if !ok {
			line, counted = strings.CutPrefix(sc.Text(), requests)
		}
		if !ok && !counted {
			continue
		}
		i := strings.LastIndex(line, "} ")
		if i < 0 {
			return nil, fmt.Errorf("unreadable line %q", sc.Text())
		}
		f := strings.Fields(line[i+2:])
		if len(f) == 0 {
			return nil, fmt.Errorf("unreadable line %q", sc.Text())
		}
		v, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			return nil, fmt.Errorf("unreadable line %q", sc.Text())
		}
		labels := map[string]string{}
		for _, m := range metricLabel.FindAllStringSubmatch(line[:i], -1) {
			labels[m[1]] = m[2]
		}
		// Requests without a known key are refused before they reach a model;
		// a failed one counts nothing.
		if labels["account"] == "" || (counted && labels["error_type"] != "") {
			continue
		}
		answered := labels["gen_ai_response_model"]
		if answered == "unknown" {
			answered = ""
		}
		k := series{labels["account"], cmp.Or(answered, labels["gen_ai_request_model"])}
		t := out[k]
		t.operation = cmp.Or(t.operation, labels["gen_ai_operation_name"])
		switch {
		case counted:
			t.requests += int64(v)
		case labels["gen_ai_token_type"] == "input":
			t.input += int64(v)
		case labels["gen_ai_token_type"] == "input_cache_read":
			t.cached += int64(v)
		case labels["gen_ai_token_type"] == "input_cache_write":
			t.written += int64(v)
		case labels["gen_ai_token_type"] == "output":
			t.output += int64(v)
		}
		out[k] = t
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// perAccount sums the series per account, over models, sorted by account.
func perAccount(ts map[series]sums) []AccountUsage {
	by := map[string]*AccountUsage{}
	for k, t := range ts {
		a := by[k.account]
		if a == nil {
			a = &AccountUsage{Account: k.account, Models: []ModelUsage{}}
			by[k.account] = a
		}
		a.InputTokens += t.input
		a.OutputTokens += t.output
		a.Models = append(a.Models, ModelUsage{Model: k.model, Operation: t.operation, Requests: t.requests, InputTokens: t.input, OutputTokens: t.output})
	}
	out := make([]AccountUsage, 0, len(by))
	for _, a := range by {
		slices.SortFunc(a.Models, func(x, y ModelUsage) int { return strings.Compare(x.Model, y.Model) })
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b AccountUsage) int { return strings.Compare(a.Account, b.Account) })
	return out
}

// checkTaskModel checks that the cell reaches the model a task asks for.
func (s *Server) checkTaskModel(ctx context.Context, model string) error {
	v, _, err := s.models(ctx)
	if err != nil {
		return err
	}
	return checkModel(model, v)
}
