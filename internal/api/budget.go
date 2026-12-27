package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The money budget of the cell's AI (E-169). An admin sets what all of it
// together (E-1351) and each named one may spend on models per calendar
// month in the cell's time zone (E-426), and the prices per million
// tokens. An agent sends the tokens of each model call with its
// transcript; spend is those tokens at the prices set now. Before each
// model call the agent asks GET /v0/models, which tells it when it
// reached its budget: its task waits then (budgetwait.go).
//
// ponytail: the agent enforces it, not the gateway, whose limits count
// tokens; a hard stop needs a gateway that prices calls. The call that
// crosses the budget is spent, one per running task.

// Usage keeps the tokens of agents' model calls, and of keys from outside
// as the gateway counted them (E-232); nil records nothing.
type Usage interface {
	RecordUsage(ctx context.Context, u store.Usage) error
	Spent(ctx context.Context, since time.Time) ([]store.Spend, error)
	RecordGatewayUsage(ctx context.Context, us []store.GatewayUsage) error
	GatewaySpent(ctx context.Context, since time.Time) ([]store.GatewayUsage, error)
	UsageByDay(ctx context.Context, since time.Time, loc *time.Location) ([]store.DayUsage, error)
	UsageByTask(ctx context.Context, since time.Time) ([]store.TaskUsage, error)
}

// Budget is what the cell may spend on models per month: Monthly for
// everything, and below it whatever an admin wants to bound on its own
// (E-1351).
type Budget struct {
	Currency string `json:"currency"`
	// Monthly bounds everything that asks a model: agents, apps, people's
	// own apps and assistants, keys from outside and the search of the
	// knowledge; 0 is no bound.
	Monthly float64 `json:"monthly"`
	// Agents bound each named agent: a share of Monthly when it is set.
	Agents map[string]float64 `json:"agents"`
	// Keys bound each named key from outside (E-232).
	Keys map[string]float64 `json:"keys"`
	// Apps bound each named app's calls with its own key (E-283).
	Apps map[string]float64 `json:"apps"`
	// OwnApps bounds what the own apps of each person spend together
	// (E-492); 0 closes the models to own apps.
	OwnApps float64 `json:"ownApps"`
	// Departments bound what agents spend on the tasks of each named
	// department's people, its teams' too (E-284).
	Departments map[string]float64 `json:"departments"`
	// Knowledge bounds what the platform's own search of the knowledge
	// spends at a provider (E-483); 0 is no bound.
	Knowledge float64 `json:"knowledge"`
	// Prices are per million tokens, by model.
	Prices map[string]Price `json:"prices"`
}

type Price struct {
	Input  float64 `json:"input"`
	Output float64 `json:"output"`
	// off is what the provider takes off the input price for a token it
	// reads from its cache and more what it adds for one it puts there, as
	// shares, by the release's price list.
	off, more float64
}

// cost is what t costs at p: the one place where tokens become money, for
// agents, apps, assistants and keys alike (E-1350).
func (p Price) cost(t store.Tokens) float64 {
	return ((float64(t.Input)-float64(t.Cached)*p.off+float64(t.Written)*p.more)*p.Input + float64(t.Output)*p.Output) / 1e6
}

// usedTokens are the tokens of calls, cached and written being parts of in.
func usedTokens(in, cached, written, out int64) store.Tokens {
	cached = min(cached, in)
	return store.Tokens{Input: in, Cached: cached, Written: min(written, in-cached), Output: out}
}

// UnmarshalJSON wants both rates: a missing one is no free one.
func (p *Price) UnmarshalJSON(b []byte) error {
	var v struct{ Input, Output *float64 }
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Input == nil || v.Output == nil {
		return errors.New("a price needs input and output, per million tokens")
	}
	p.Input, p.Output = *v.Input, *v.Output
	return nil
}

// cent is far below what a budget tells apart and far above the rounding
// of a float64 sum, so 80.20 and 20.10 fit into 100.30.
const cent = 1e-6

// Spent is what the cell's AI spent this month at the prices set now: the
// company's month, in the cell's time zone (E-426).
type Spent struct {
	Since    time.Time `json:"since"`
	TimeZone string    `json:"timeZone"`
	// All is everything, what Monthly bounds.
	All    float64            `json:"all"`
	Agents map[string]float64 `json:"agents"`
	// Unpriced are the models used whose price nobody knows: their tokens
	// count at Guess, which is more than most models cost (E-935).
	Unpriced []string `json:"unpriced"`
	Guess    Price    `json:"guess"`
	// Keys is what each key from outside spent (E-232), Apps each app
	// (E-283).
	Keys map[string]float64 `json:"keys"`
	Apps map[string]float64 `json:"apps"`
	// People is what the own apps of each person spent together (E-492),
	// also apps that are gone.
	People map[string]float64 `json:"people"`
	// Departments is what agents spent on each department's tasks (E-284).
	Departments map[string]float64 `json:"departments"`
	// Enough is the budget for everything that would last to the end of the
	// month: what to set where the one they have does not (E-1037).
	Enough float64 `json:"enough"`
	// Reached tells whether everything together reached Monthly;
	// AgentsReached are the agents that reached their own.
	Reached       bool     `json:"reached"`
	AgentsReached []string `json:"agentsReached"`
	// Nearly and AgentsNearly are the same at softShare of a budget, the
	// ones that reached it included.
	Nearly       bool     `json:"nearly"`
	AgentsNearly []string `json:"agentsNearly"`
	// KeysReached are the keys at their budget: the gateway refuses them.
	// KeysNearly are the keys at softShare of theirs, the ones that reached
	// it included.
	KeysReached []string `json:"keysReached"`
	KeysNearly  []string `json:"keysNearly"`
	// AppsReached and AppsNearly are the same for apps (E-283).
	AppsReached []string `json:"appsReached"`
	AppsNearly  []string `json:"appsNearly"`
	// PeopleReached and PeopleNearly are the same for people's own apps.
	PeopleReached []string `json:"peopleReached"`
	PeopleNearly  []string `json:"peopleNearly"`
	// DepartmentsReached are the departments at their budget: their
	// people's tasks wait. DepartmentsNearly are those at softShare (E-284).
	DepartmentsReached []string `json:"departmentsReached"`
	DepartmentsNearly  []string `json:"departmentsNearly"`
	// Knowledge is what the search of the knowledge spent; at its budget
	// it finds words alone.
	Knowledge        float64 `json:"knowledge"`
	KnowledgeReached bool    `json:"knowledgeReached"`
	KnowledgeNearly  bool    `json:"knowledgeNearly"`
	// membersOf are the people of each department with a budget, its
	// teams' too.
	membersOf map[string][]string
	// month is the company's month, 2006-01, the key of its warnings, and
	// zone where its days begin.
	month string
	zone  *time.Location
}

type budgetView struct {
	Budget
	Spent Spent `json:"spent"`
}

// tokens are what model calls used, and the model the gateway named in
// its answers; without one, the model the cell uses now.
type tokens struct {
	// Call names the model calls, so a post sent again counts once and a
	// turn made again after a restart counts anew (E-184).
	Call    string `json:"call"`
	Model   string `json:"model"`
	Input   int64  `json:"inputTokens"`
	Cached  int64  `json:"cachedTokens"`
	Written int64  `json:"writtenTokens"`
	Output  int64  `json:"outputTokens"`
}

var currency = regexp.MustCompile(`^[A-Z]{3}$`)

// check refuses a budget that does not add up.
func (b Budget) check() error {
	if !currency.MatchString(b.Currency) {
		return fmt.Errorf("currency: a three-letter code such as USD or EUR")
	}
	if _, ok := modelprices.Rate(b.Currency); !ok {
		return errorf(http.StatusBadRequest, "The cell cannot count money in %s | AI providers take US dollars, and the cell has no rate for this currency. | Choose dollars, euros or another of the currencies it knows (setModelsBudget) | raw: %s",
			b.Currency, strings.Join(modelprices.Currencies(), ", "))
	}
	if b.Monthly < 0 {
		return fmt.Errorf("monthly: 0 for no bound, or more")
	}
	sum := 0.0
	for name, v := range b.Agents {
		if v <= 0 {
			return fmt.Errorf("agents.%s: more than 0; leave the agent out for no budget of its own", name)
		}
		sum += v
	}
	if b.Monthly > 0 && sum > b.Monthly+cent {
		return fmt.Errorf("the agents' budgets add up to %.2f, more than the %.2f for all AI", sum, b.Monthly)
	}
	for name, v := range b.Keys {
		if v <= 0 {
			return fmt.Errorf("keys.%s: more than 0; leave the key out for no budget of its own", name)
		}
	}
	for name, v := range b.Apps {
		if v <= 0 {
			return fmt.Errorf("apps.%s: more than 0; leave the app out for no budget of its own", name)
		}
	}
	if b.OwnApps < 0 {
		return fmt.Errorf("ownApps: 0 closes the models to people's own apps, or more")
	}
	for name, v := range b.Departments {
		if v <= 0 {
			return fmt.Errorf("departments.%s: more than 0; leave the department out for no budget of its own", name)
		}
	}
	if b.Knowledge < 0 {
		return fmt.Errorf("knowledge: 0 for no bound, or more")
	}
	for m, p := range b.Prices {
		if p.Input < 0 || p.Output < 0 {
			return fmt.Errorf("prices.%s: 0 or more", m)
		}
	}
	return nil
}

// refused answers a budget check's refusal: its own answer, else a 400.
func refused(err error) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return unfit(err)
}

// budget reads the budget; a cell without one has no bound.
func (s *Server) budget(ctx context.Context) (Budget, error) {
	b := Budget{Currency: "USD"}
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Budget}, &cm)
	if apierrors.IsNotFound(err) || err == nil && cm.Data[cell.BudgetKey] == "" {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal([]byte(cm.Data[cell.BudgetKey]), &b); err != nil {
		return b, fmt.Errorf("ConfigMap %s: %w", cell.Budget, err)
	}
	return b, nil
}

// over tells whether spent reached a budget; cent absorbs float sums.
func over(spent, budget float64) bool { return budget > 0 && spent+cent >= budget }

// softShare is the share of a budget at which the admins are warned.
const softShare = 0.8

func nearly(spent, budget float64) bool { return budget > 0 && spent+cent >= softShare*budget }

// dated is a model name with the date of its version, as providers name
// what they served: gpt-5-2025-08-07, claude-sonnet-4-5-20250929.
var dated = regexp.MustCompile(`^(.+)-(\d{4}-\d{2}-\d{2}|\d{8})$`)

// price is the price of a model a provider named: its own, or that of the
// name without the date of its version.
func (b Budget) price(model string) (Price, bool) {
	// The models in the cell (E-211, E-230) cost no tokens, whatever a
	// provider's model of the name cost.
	if strings.HasPrefix(model, cell.LocalModelPrefix) {
		return Price{}, true
	}
	p, ok := b.Prices[model]
	if m := dated.FindStringSubmatch(model); !ok && m != nil {
		p, ok = b.Prices[m[1]]
	}
	p.off, p.more = modelprices.CacheOff(model), modelprices.CacheMore(model)
	return p, ok
}

// counts is what a model's tokens cost for a budget: the price an admin
// set or the platform took from the list; a model used under another name
// or by a provider that is gone, the list's dearest of that name; and one
// nobody knows, a guess above most models of its mode, which known tells.
// So a missing price never stops the company's AI and a limit still holds
// (E-935).
func (b Budget) counts(model, mode string) (p Price, known bool) {
	p, ok := b.price(model)
	if ok {
		return p, true
	}
	// A provider may answer with a name without the maker or in other
	// letters, openai/Embed as embed. Of several it is the dearest.
	for name, q := range b.Prices {
		if strings.EqualFold(path.Base(name), path.Base(model)) && (!ok || q.Input+q.Output > p.Input+p.Output) {
			p.Input, p.Output, ok = q.Input, q.Output, true
		}
	}
	if ok {
		return p, true
	}
	l, known := modelprices.Named(model)
	if !known {
		l = modelprices.Guess(mode)
	}
	l = l.In(b.Currency)
	p.Input, p.Output = l.Input, l.Output
	return p, known
}

// modeOf is the kind of model an account calls: the platform's own search
// is the one that only makes vectors (E-483).
func modeOf(account string) string {
	if account == cell.PlatformAccount {
		return modelprices.Embedding
	}
	return ""
}

// spent is what the cell's AI spent of b this month.
func (s *Server) spent(ctx context.Context, b Budget) (Spent, error) {
	loc, err := s.zone(ctx)
	if err != nil {
		return Spent{}, err
	}
	// From local midnight on the 1st, kept in UTC like every time (E-426).
	now := s.now().In(loc)
	sp := Spent{Since: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).UTC(), TimeZone: loc.String(), zone: loc, month: now.Format("2006-01"), Agents: map[string]float64{}, Unpriced: []string{}, Keys: map[string]float64{}, Apps: map[string]float64{},
		AgentsReached: []string{}, AgentsNearly: []string{}, KeysReached: []string{}, KeysNearly: []string{}, AppsReached: []string{}, AppsNearly: []string{}, People: map[string]float64{}, PeopleReached: []string{}, PeopleNearly: []string{},
		Departments: map[string]float64{}, DepartmentsReached: []string{}, DepartmentsNearly: []string{}}
	guess := modelprices.Guess("").In(b.Currency)
	sp.Guess = Price{Input: guess.Input, Output: guess.Output}
	if sp.membersOf, err = s.departmentMembers(ctx, b); err != nil || s.Usage == nil {
		return sp, err
	}
	rows, err := s.Usage.Spent(ctx, sp.Since)
	if err != nil {
		return sp, err
	}
	keyRows, err := s.Usage.GatewaySpent(ctx, sp.Since)
	if err != nil {
		return sp, err
	}
	price := func(account, model string) Price {
		p, known := b.counts(model, modeOf(account))
		if !known && !slices.Contains(sp.Unpriced, model) {
			sp.Unpriced = append(sp.Unpriced, model)
		}
		return p
	}
	for _, r := range rows {
		// A person's task counts toward each department they are in.
		var deps []string
		for d, people := range sp.membersOf {
			if r.Requester != "" && slices.Contains(people, r.Requester) {
				deps = append(deps, d)
			}
		}
		cost := price("", r.Model).cost(r.Tokens)
		sp.Agents[r.Agent] += cost
		sp.All += cost
		for _, d := range deps {
			sp.Departments[d] += cost
		}
	}
	// What the gateway metered: keys from outside (E-232), apps (E-283) and
	// the platform's own search, the one account of its kind (E-483).
	search, searchCap := map[string]float64{}, map[string]float64{}
	var searchReached, searchNearly []string
	if b.Knowledge > 0 {
		searchCap[""] = b.Knowledge
	}
	people := map[string]float64{}
	metered := []struct {
		prefix                 string
		caps, spent            map[string]float64
		reached, nearlyReached *[]string
	}{
		{cell.ClientPrefix, b.Keys, sp.Keys, &sp.KeysReached, &sp.KeysNearly},
		{cell.AppAccountPrefix, b.Apps, sp.Apps, &sp.AppsReached, &sp.AppsNearly},
		{cell.OwnAccountPrefix, people, sp.People, &sp.PeopleReached, &sp.PeopleNearly},
		{cell.PlatformAccount, searchCap, search, &searchReached, &searchNearly},
	}
	for _, r := range keyRows {
		cost := price(r.Account, r.Model).cost(r.Tokens)
		sp.All += cost
		for _, m := range metered {
			name, ok := strings.CutPrefix(r.Account, m.prefix)
			if !ok {
				continue
			}
			if m.prefix == cell.OwnAccountPrefix {
				// own-<person>/<app>: what one person's apps spend counts
				// together, also after one is gone.
				name = name[:max(strings.LastIndex(name, "/"), 0)]
				if b.OwnApps > 0 {
					people[name] = b.OwnApps
				}
			}
			m.spent[name] += cost
		}
	}
	sp.Reached, sp.Nearly = over(sp.All, b.Monthly), nearly(sp.All, b.Monthly)
	for _, m := range metered {
		for name, own := range m.caps {
			if over(m.spent[name], own) {
				*m.reached = append(*m.reached, name)
			}
			if nearly(m.spent[name], own) {
				*m.nearlyReached = append(*m.nearlyReached, name)
			}
		}
		slices.Sort(*m.reached)
		slices.Sort(*m.nearlyReached)
	}
	sp.Knowledge, sp.KnowledgeReached, sp.KnowledgeNearly = search[""], len(searchReached) > 0, len(searchNearly) > 0
	for name, own := range b.Agents {
		if over(sp.Agents[name], own) {
			sp.AgentsReached = append(sp.AgentsReached, name)
		}
		if nearly(sp.Agents[name], own) {
			sp.AgentsNearly = append(sp.AgentsNearly, name)
		}
	}
	slices.Sort(sp.AgentsReached)
	slices.Sort(sp.AgentsNearly)
	for name, own := range b.Departments {
		if over(sp.Departments[name], own) {
			sp.DepartmentsReached = append(sp.DepartmentsReached, name)
		}
		if nearly(sp.Departments[name], own) {
			sp.DepartmentsNearly = append(sp.DepartmentsNearly, name)
		}
	}
	slices.Sort(sp.DepartmentsReached)
	slices.Sort(sp.DepartmentsNearly)
	return sp, nil
}

// departmentMembers are the people of each department b bounds, its teams'
// people too (E-284); none without such a budget.
func (s *Server) departmentMembers(ctx context.Context, b Budget) (map[string][]string, error) {
	if len(b.Departments) == 0 {
		return nil, nil
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	out := map[string][]string{}
	for _, g := range groups {
		for _, d := range []string{g.Name, g.Parent} {
			if _, bounded := b.Departments[d]; bounded && (d == g.Name || g.Kind == keycloak.KindTeam) {
				out[d] = append(out[d], g.Members...)
			}
		}
	}
	return out, nil
}

// budgetReached is why agent may not call model now for requester, the
// person its task works for ("" for the platform's), or "".
func (s *Server) budgetReached(ctx context.Context, agent, requester string, models ...string) (string, error) {
	b, err := s.budget(ctx)
	if err != nil {
		return "", err
	}
	// A model that costs nothing passes no cap: an agent whose money ran
	// out goes on with the cell's open model (E-211). Only if every model
	// that may answer its call costs nothing (E-280).
	free := true
	for _, m := range models {
		if p, ok := b.price(m); !ok || p.Input != 0 || p.Output != 0 {
			free = false
		}
	}
	if free {
		return "", nil
	}
	own := b.Agents[agent]
	if b.Monthly == 0 && own == 0 && (requester == "" || len(b.Departments) == 0) {
		return "", nil
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return "", err
	}
	gone := b.gone(sp, agent, requester)
	if gone == nil {
		return "", nil
	}
	switch gone.of {
	case ofAgent:
		return fmt.Sprintf("agent %s spent %.2f of its %.2f %s this month", gone.name, gone.spent, gone.limit, b.Currency) + sp.guessed(" (", ")"), nil
	case ofDepartment:
		return fmt.Sprintf("the tasks of department %s spent %.2f of its %.2f %s this month", gone.name, gone.spent, gone.limit, b.Currency) + sp.guessed(" (", ")"), nil
	}
	return fmt.Sprintf("all AI together spent %.2f of its %.2f %s this month", gone.spent, gone.limit, b.Currency) + sp.guessed(" (", ")"), nil
}

// guessed says which models' price is a guess, so that whoever meets the
// limit knows it may be too early; "" for none.
func (sp Spent) guessed(before, after string) string {
	if len(sp.Unpriced) == 0 {
		return ""
	}
	return before + "part of it is a guess, since nobody told the cell what " + strings.Join(sp.Unpriced, ", ") + " costs: an admin sets the price on the AI page" + after
}

func (s *Server) getBudget(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	b, err := s.budget(r.Context())
	if err != nil {
		return err
	}
	return s.writeBudget(w, r.Context(), b)
}

func (s *Server) writeBudget(w http.ResponseWriter, ctx context.Context, b Budget) error {
	sp, err := s.spent(ctx, b)
	if err != nil {
		return err
	}
	p, err := s.pace(ctx, b, sp.zone)
	if err != nil {
		return err
	}
	sp.Enough = p.enough(sp.All, b.Monthly == 0)
	if b.Agents == nil {
		b.Agents = map[string]float64{}
	}
	if b.Prices == nil {
		b.Prices = map[string]Price{}
	}
	if b.Keys == nil {
		b.Keys = map[string]float64{}
	}
	if b.Apps == nil {
		b.Apps = map[string]float64{}
	}
	if b.Departments == nil {
		b.Departments = map[string]float64{}
	}
	writeJSON(w, http.StatusOK, budgetView{Budget: b, Spent: sp})
	return nil
}

// setBudget changes the budget. A person decides it, never an agent (E-95).
func (s *Server) setBudget(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	b, err := s.sentBudget(r)
	if err != nil {
		return err
	}
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	// Nobody types a price the release's list knows (E-485), also for a
	// provider set before the cell had a budget.
	for _, p := range v.Providers {
		if _, err := s.listPrices(r.Context(), p, &b, p.Model, p.Fast); err != nil {
			return err
		}
	}
	if err := b.check(); err != nil {
		return refused(err)
	}
	var l cellv1.AgentList
	if err := s.Kube.List(r.Context(), &l); err != nil {
		return err
	}
	names := make([]string, 0, len(l.Items))
	for i := range l.Items {
		names = append(names, l.Items[i].Name)
	}
	// A cap needs an agent of the cell, else it bounds nobody; one kept as
	// it was stays, for an agent that went and may come back.
	before, err := s.budget(r.Context())
	if err != nil {
		return err
	}
	for name, v := range b.Agents {
		if !slices.Contains(names, name) && before.Agents[name] != v {
			return errorf(http.StatusBadRequest, "There is no agent %s | It may have been removed meanwhile. | Load the page again. | raw: agents are %s", name, strings.Join(names, ", "))
		}
	}
	keys, err := s.modelKeys(r.Context())
	if err != nil {
		return err
	}
	for name := range b.Keys {
		if _, ok := keys[name]; !ok {
			return errorf(http.StatusBadRequest, "There is no key %s | It may have been removed meanwhile. | Load the page again.", name)
		}
	}
	// An app's cap needs an app that calls models, or one kept as it was.
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	for name, v := range b.Apps {
		if !slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Name == name && a.Spec.Owner == "" && len(a.Spec.Needs.Models) > 0 }) && before.Apps[name] != v {
			return errorf(http.StatusBadRequest, "%s cannot get an AI budget | Only an app of the company that uses AI has one. | Load the page again to see which do.", name)
		}
	}
	// A department's cap needs a department of the cell, or one kept as it was.
	if len(b.Departments) > 0 {
		groups, err := s.Identity.ListGroups(r.Context())
		if err != nil {
			return identityError(err)
		}
		for name, v := range b.Departments {
			if !slices.ContainsFunc(groups, func(g keycloak.Group) bool { return g.Name == name && g.Kind == keycloak.KindDepartment }) && before.Departments[name] != v {
				return errorf(http.StatusBadRequest, "There is no department %s | It may have been removed or renamed. | Load the page again.", name)
			}
		}
	}
	if err := s.saveBudget(r.Context(), b); err != nil {
		return err
	}
	// A lower budget may stop a key or be at 80 percent of spend already
	// made; a higher one lets a stopped key go on, and what waits for it.
	if err := s.stopKeys(r.Context(), b); err != nil {
		return err
	}
	s.tryWaiting(r.Context())
	s.warnLater(r.Context())
	return s.writeBudget(w, r.Context(), b)
}

// sentBudget is the budget r asks for.
func (s *Server) sentBudget(r *http.Request) (Budget, error) {
	var raw json.RawMessage
	if err := readJSON(r, &raw); err != nil {
		return Budget{}, err
	}
	before, err := s.budget(r.Context())
	if err != nil {
		return Budget{}, err
	}
	b, err := before.with(raw)
	return b, bodyError(err, &b)
}

// with is b changed by the body raw: what that leaves out stays as it is
// (E-932). "Set the limit to 50 dollars" names one amount, and whoever
// carries it out must not take away the others or the prices by leaving
// them out. In another currency the rest moves along with it (E-935).
func (b Budget) with(raw []byte) (Budget, error) {
	var next Budget
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&next); err != nil {
		return next, err
	}
	var sent map[string]json.RawMessage
	if err := json.Unmarshal(raw, &sent); err != nil {
		return next, err
	}
	left := func(name string) bool { v, ok := sent[name]; return !ok || string(v) == "null" }
	if left("currency") {
		next.Currency = b.Currency
	}
	if next.Currency != b.Currency {
		b = b.in(next.Currency)
	}
	for name, keep := range map[string]func(){
		"monthly":     func() { next.Monthly = b.Monthly },
		"agents":      func() { next.Agents = b.Agents },
		"keys":        func() { next.Keys = b.Keys },
		"apps":        func() { next.Apps = b.Apps },
		"ownApps":     func() { next.OwnApps = b.OwnApps },
		"departments": func() { next.Departments = b.Departments },
		"knowledge":   func() { next.Knowledge = b.Knowledge },
		"prices":      func() { next.Prices = b.Prices },
	} {
		if left(name) {
			keep()
		}
	}
	return next, nil
}

// in is b in another currency: its limits at the rate, its prices a little
// above it, as the list's (modelprices.Rate). Without a rate for one of the
// two nothing of b holds.
func (b Budget) in(currency string) Budget {
	from, known := modelprices.Rate(b.Currency)
	to, ok := modelprices.Rate(currency)
	if !known || !ok {
		return Budget{Currency: currency}
	}
	amount := func(v float64) float64 {
		if v <= 0 {
			return v
		}
		return max(math.Round(modelprices.Convert(v, b.Currency, currency)*100)/100, 0.01)
	}
	amounts := func(of map[string]float64) map[string]float64 {
		out := make(map[string]float64, len(of))
		for name, v := range of {
			out[name] = amount(v)
		}
		return out
	}
	next := Budget{Currency: currency, Monthly: amount(b.Monthly), OwnApps: amount(b.OwnApps), Knowledge: amount(b.Knowledge),
		Agents: amounts(b.Agents), Keys: amounts(b.Keys), Apps: amounts(b.Apps), Departments: amounts(b.Departments), Prices: make(map[string]Price, len(b.Prices))}
	for name, p := range b.Prices {
		p.Input, p.Output = modelprices.Round(p.Input*to/from), modelprices.Round(p.Output*to/from)
		next.Prices[name] = p
	}
	return next
}

func (s *Server) saveBudget(ctx context.Context, b Budget) error {
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.Budget, map[string]string{cell.BudgetKey: string(data)})
}

// warnLater runs warnBudget beside the answer: the mail may take a while,
// and a failed one must not fail the call; the next post tries again.
func (s *Server) warnLater(ctx context.Context) {
	ctx = context.WithoutCancel(ctx)
	s.warning.Go(func() {
		if err := s.warnBudget(ctx); err != nil {
			s.log().Error("budget warning", "err", err)
		}
	})
}

// warnBudget mails the admins once per budget and month when spend reaches
// softShare of it, and once more when it is used up (E-1037), through the mail
// server of the cell (E-82). What went out is kept in the budget's ConfigMap;
// without a mail server or an admin with an address nothing is kept, and the
// next call tries again.
//
// One call at a time in every API process (lockBudget), so no mark is lost
// to another, and at most one waits in each: it reads the spend of every
// post that came before it.
func (s *Server) warnBudget(ctx context.Context) error {
	if s.warnWaits.Swap(true) {
		return nil
	}
	unlock, err := s.lock(ctx, lockBudget)
	if err != nil {
		s.warnWaits.Store(false)
		return err
	}
	defer unlock()
	s.warnWaits.Store(false)
	b, err := s.budget(ctx)
	if err != nil || b.Monthly == 0 && len(b.Agents) == 0 && len(b.Keys) == 0 && len(b.Apps) == 0 && b.OwnApps == 0 && len(b.Departments) == 0 && b.Knowledge == 0 {
		return err
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return err
	}
	month := sp.month + "/"
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Budget}, &cm); err != nil {
		return err
	}
	// The budgets at 80 percent or more and those used up, with what to tell
	// about each. One that was raised and is used up again is told again.
	type due struct{ key, line string }
	var nearBy, usedUp []due
	add := func(key, what string, spent, cap float64) {
		line := fmt.Sprintf("%s: %.2f of %.2f %s spent this month.", what, spent, cap, b.Currency)
		switch {
		case over(spent, cap):
			usedUp = append(usedUp, due{fmt.Sprintf("%s%s/used-%g", month, key, cap), line})
		case nearly(spent, cap):
			nearBy = append(nearBy, due{month + key, line})
		}
	}
	add("all", "All AI together", sp.All, b.Monthly)
	for _, name := range slices.Sorted(maps.Keys(b.Agents)) {
		add("agent/"+name, "The agent "+name, sp.Agents[name], b.Agents[name])
	}
	for _, name := range slices.Sorted(maps.Keys(b.Keys)) {
		add("key/"+name, "The key from outside "+name, sp.Keys[name], b.Keys[name])
	}
	for _, name := range slices.Sorted(maps.Keys(b.Apps)) {
		add("app/"+name, "The app "+name, sp.Apps[name], b.Apps[name])
	}
	if b.OwnApps > 0 {
		for _, name := range slices.Sorted(maps.Keys(sp.People)) {
			add("person/"+name, "The own apps of "+s.team(ctx).called(name), sp.People[name], b.OwnApps)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(b.Departments)) {
		add("department/"+name, "The tasks of department "+name, sp.Departments[name], b.Departments[name])
	}
	add("knowledge", "The search of the knowledge", sp.Knowledge, b.Knowledge)
	if len(nearBy)+len(usedUp) == 0 {
		return nil
	}
	var secret corev1.Secret
	err = s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &secret)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := cell.ReadMail(secret.Data)
	if err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	// A mark is one budget told to one admin, kept for this month only: a
	// server that refuses one address neither keeps the others from their
	// mail nor mails them again when the next post tries the refused one.
	var failed []error
	marks := []string{}
	for _, k := range strings.Fields(cm.Data[cell.BudgetWarnedKey]) {
		if strings.HasPrefix(k, month) {
			marks = append(marks, k)
		}
	}
	n := len(marks)
	for _, u := range users {
		if !u.Active || u.Email == "" || !slices.Contains(u.Groups, cell.AdminGroup) {
			continue
		}
		for _, l := range []struct {
			due     []due
			subject string
			feels   cell.Feeling
			say     []string
		}{
			{usedUp, "An AI budget is used up", cell.Asks, []string{
				"An AI budget for this month is used up:",
				"Agents, apps and tools that use it pause now, and the search of the knowledge finds exact words only. What people ask the agents waits and is not lost. The rest keeps running: your apps, your backups and your updates.",
				"At the start of next month everything goes on by itself. If it should go on now, raise the budget: what waits goes on at once."}},
			{nearBy, "An AI budget is nearly used up", "", []string{
				"An AI budget for this month is nearly used up:",
				"Everything still works. Once a budget is used up, agents, apps and tools that use it pause until next month, and the search of the knowledge finds exact words only.",
				"Is that fine for you? Then you do not have to do anything. If they should go on, raise the budget."}},
		} {
			var lines, mine []string
			for _, d := range l.due {
				if k := d.key + "|" + u.Email; !slices.Contains(marks, k) {
					lines, mine = append(lines, d.line), append(mine, k)
				}
			}
			if len(lines) == 0 {
				continue
			}
			say, more := slices.Clone(l.say), []string(nil)
			say[0] += "\n\n- " + strings.Join(lines, "\n- ")
			if len(sp.Unpriced) > 0 {
				more = append(more, "I do not know what "+strings.Join(sp.Unpriced, ", ")+" costs, so I count it as expensive and may warn you too early. Your provider's page has the price; enter it under \"What a model costs\".")
			}
			mail := cell.Letter{Subject: l.subject, Feels: l.feels, Say: say, More: more,
				See: "See the AI budget", Link: "https://" + cfg.Host("console") + "/ai", Domain: cfg.Domain}
			if err := s.post(ctx, m, []cell.Reader{reader(u)}, mail); err != nil {
				failed = append(failed, fmt.Errorf("%s: %w", u.Email, err))
				continue
			}
			marks = append(marks, mine...)
		}
	}
	if len(marks) > n {
		if err := s.patchConfig(ctx, cell.Budget, map[string]string{cell.BudgetWarnedKey: strings.Join(marks, " ")}); err != nil {
			return err
		}
	}
	return errors.Join(failed...)
}
