package api

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Figures per day, for the curves of the console and for "what grew?"
// (E-533). Each comes from what the platform recorded: the model calls in
// the platform database, the identity's sign-in events. Days are UTC days,
// except the spend's, which are the days of the budget month in the cell's
// time zone (E-426).

// historyDays is how many days the token and sign-in series cover, today
// included.
const historyDays = 30

// minUsualDay is the fewest tokens a usual day needs to compare with: a
// chat call or two, below which any day looks like a jump.
const minUsualDay = 1000

// days are the midnights from start, a midnight in its location, to before
// end.
func days(start, end time.Time) []time.Time {
	var out []time.Time
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

// utcDays are the historyDays UTC days up to now's, today last.
func utcDays(now time.Time) []time.Time {
	y, m, d := now.UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return days(today.AddDate(0, 0, 1-historyDays), today.AddDate(0, 0, 1))
}

// spendDay is what the cell spent on models on one day at the prices set
// now: All of it, and of it Agents, the part the budget of all agents
// bounds.
type spendDay struct {
	Day    time.Time `json:"day"`
	Agents float64   `json:"agents"`
	All    float64   `json:"all"`
}

type modelsSpend struct {
	Currency string `json:"currency"`
	TimeZone string `json:"timeZone"`
	// Monthly is the budget of all agents, 0 without one.
	Monthly   float64    `json:"monthly"`
	ThisMonth []spendDay `json:"thisMonth"`
	LastMonth []spendDay `json:"lastMonth"`
	// Unpriced are the models used in the two months without a price:
	// their tokens are not in.
	Unpriced []string `json:"unpriced"`
	// Models is this month's use per account and model (E-566), the most
	// spent first.
	Models []modelSpend `json:"models"`
}

// modelSpend is what one account used of one model this month: Spent at
// the prices set now (0 for a model without a price or one in the cell),
// and its tokens.
type modelSpend struct {
	Account string  `json:"account"`
	Model   string  `json:"model"`
	Spent   float64 `json:"spent"`
	Tokens  int64   `json:"tokens"`
}

// getModelsSpend is the spend per day of this month and the last, and
// this month's per account and model.
func (s *Server) getModelsSpend(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return err
	}
	now := s.now().In(loc)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	last := month.AddDate(0, -1, 0)
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, loc)
	only, err := s.onlyAccount(ctx, c)
	if err != nil {
		return err
	}
	v := modelsSpend{Currency: b.Currency, TimeZone: loc.String(), Monthly: b.Monthly, Unpriced: []string{}, Models: []modelSpend{}}
	byModel := map[[2]string]*modelSpend{}
	byDay := map[int64]*spendDay{}
	for _, l := range []struct {
		out      *[]spendDay
		from, to time.Time
	}{{&v.LastMonth, last, month}, {&v.ThisMonth, month, tomorrow}} {
		*l.out = []spendDay{}
		for _, d := range days(l.from, l.to) {
			*l.out = append(*l.out, spendDay{Day: d.UTC()})
		}
	}
	for _, l := range [][]spendDay{v.LastMonth, v.ThisMonth} {
		for i := range l {
			byDay[l[i].Day.Unix()] = &l[i]
		}
	}
	if s.Usage != nil {
		rows, err := s.Usage.UsageByDay(ctx, last.UTC(), loc)
		if err != nil {
			return err
		}
		for _, u := range rows {
			d := byDay[u.Day.Unix()]
			if d == nil {
				continue
			}
			var m *modelSpend
			if acc := accountOf(u.Agent, u.Account); !u.Day.Before(month) && (only == "" || acc == only) {
				k := [2]string{acc, u.Model}
				if m = byModel[k]; m == nil {
					m = &modelSpend{Account: acc, Model: u.Model}
					byModel[k] = m
				}
				m.Tokens += u.Input + u.Output
			}
			// As spent prices them: the platform's own search by the
			// name a provider answered with (E-483).
			p, ok := b.price(u.Model)
			if u.Account == cell.PlatformAccount {
				p, ok = b.answered(u.Model)
			}
			if !ok {
				if !slices.Contains(v.Unpriced, u.Model) {
					v.Unpriced = append(v.Unpriced, u.Model)
				}
				continue
			}
			cost := p.cost(u.Input, u.Cached, u.Output)
			d.All += cost
			if u.Agent != "" {
				d.Agents += cost
			}
			if m != nil {
				m.Spent += cost
			}
		}
		slices.Sort(v.Unpriced)
	}
	for _, m := range byModel {
		v.Models = append(v.Models, *m)
	}
	slices.SortFunc(v.Models, func(a, b modelSpend) int {
		return cmp.Or(cmp.Compare(b.Spent, a.Spent), cmp.Compare(b.Tokens, a.Tokens), strings.Compare(a.Account, b.Account), strings.Compare(a.Model, b.Model))
	})
	writeJSON(w, http.StatusOK, v)
	return nil
}

type tokenDay struct {
	Day    time.Time `json:"day"`
	Tokens int64     `json:"tokens"`
}

// accountTokens is what one account used of the models per day, and how
// its last 24 hours compare with its usual day.
type accountTokens struct {
	Account string     `json:"account"`
	Days    []tokenDay `json:"days"`
	Last24h int64      `json:"last24h"`
	// UsualDay is the tokens of the 7 days before the last 24 hours,
	// divided by 7.
	UsualDay int64 `json:"usualDay"`
	// Growth is Last24h over UsualDay; missing when the usual day is
	// under minUsualDay.
	Growth *float64 `json:"growth,omitempty"`
}

type modelsTokens struct {
	Since    time.Time       `json:"since"`
	Accounts []accountTokens `json:"accounts"`
}

// getModelsTokens is the tokens each account used per day over 30 days.
func (s *Server) getModelsTokens(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	ds := utcDays(s.now())
	v := modelsTokens{Since: ds[0], Accounts: []accountTokens{}}
	only, err := s.onlyAccount(ctx, c)
	if err != nil {
		return err
	}
	if s.Usage == nil {
		writeJSON(w, http.StatusOK, v)
		return nil
	}
	rows, err := s.Usage.UsageByDay(ctx, ds[0], time.UTC)
	if err != nil {
		return err
	}
	now := s.now()
	recent, err := s.tokensSince(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	week, err := s.tokensSince(ctx, now.Add(-8*24*time.Hour))
	if err != nil {
		return err
	}
	byAccount := map[string]*accountTokens{}
	for _, u := range rows {
		acc := accountOf(u.Agent, u.Account)
		if only != "" && acc != only {
			continue
		}
		a := byAccount[acc]
		if a == nil {
			a = &accountTokens{Account: acc}
			for _, d := range ds {
				a.Days = append(a.Days, tokenDay{Day: d})
			}
			byAccount[acc] = a
		}
		if i := int(u.Day.Sub(ds[0]) / (24 * time.Hour)); i >= 0 && i < len(ds) {
			a.Days[i].Tokens += u.Input + u.Output
		}
	}
	for acc, a := range byAccount {
		a.Last24h = recent[acc]
		usual := float64(week[acc]-recent[acc]) / 7
		a.UsualDay = int64(math.Round(usual))
		if usual >= minUsualDay {
			g := math.Round(float64(a.Last24h)/usual*10) / 10
			a.Growth = &g
		}
		v.Accounts = append(v.Accounts, *a)
	}
	// What grew most first, then those without a usual day by their last
	// 24 hours, a new app's included.
	slices.SortFunc(v.Accounts, func(a, b accountTokens) int {
		switch {
		case a.Growth != nil && b.Growth != nil && *a.Growth != *b.Growth:
			return cmp.Compare(*b.Growth, *a.Growth)
		case (a.Growth == nil) != (b.Growth == nil):
			if a.Growth == nil {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(b.Last24h, a.Last24h), strings.Compare(a.Account, b.Account))
	})
	writeJSON(w, http.StatusOK, v)
	return nil
}

// onlyAccount is the one account an agent working on one app reads the
// use of, "" for every account: a person's own app counts on its owner's
// account (E-492).
func (s *Server) onlyAccount(ctx context.Context, c *Caller) (string, error) {
	t := taskOf(ctx).only()
	if c.Role != RoleAgent || t == "" {
		return "", nil
	}
	own, err := s.ownModelApps(ctx)
	if err != nil {
		return "", err
	}
	return cmp.Or(own[t], cell.AppAccountPrefix+t), nil
}

// accountOf is the gateway's name of whose calls they were: cell-agent-<name>
// for an agent's.
func accountOf(agent, account string) string {
	if agent != "" {
		return cell.AgentPrefix + agent
	}
	return account
}

// tokensSince is the tokens each account used since a time.
func (s *Server) tokensSince(ctx context.Context, since time.Time) (map[string]int64, error) {
	out := map[string]int64{}
	agents, err := s.Usage.Spent(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, a := range agents {
		out[accountOf(a.Agent, "")] += a.Input + a.Output
	}
	keys, err := s.Usage.GatewaySpent(ctx, since)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		out[k.Account] += k.Input + k.Output
	}
	return out, nil
}

// signInDay counts one UTC day's sign-ins, the different people who
// signed in, and the failed tries.
type signInDay struct {
	Day     time.Time `json:"day"`
	SignIns int       `json:"signIns"`
	People  int       `json:"people"`
	Failed  int       `json:"failed"`
}

type appSignIns struct {
	App    string `json:"app"`
	People int    `json:"people"`
}

type signInsView struct {
	Since time.Time   `json:"since"`
	Days  []signInDay `json:"days"`
	// Today is how many different people signed in to each app today;
	// an app nobody signed in to today is left out.
	Today []appSignIns `json:"today"`
}

// getSignIns is the people's sign-ins per day over 30 days.
func (s *Server) getSignIns(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	ds := utcDays(s.now())
	// An agent working on one app reads that app's sign-ins.
	only := ""
	if t := taskOf(ctx).only(); c.Role == RoleAgent && t != "" {
		only = t
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	names := map[string]bool{}
	clients := []string{keycloak.ConsoleClient}
	for _, a := range apps.Items {
		if !a.Hidden() {
			names[a.Name] = true
			clients = append(clients, a.Name)
		}
	}
	if only != "" {
		clients = []string{only}
	}
	events, err := s.Identity.SignIns(ctx, clients, ds[0])
	if err != nil {
		return upstream(http.StatusServiceUnavailable, err, "The sign-in service does not answer")
	}
	v := signInsView{Since: ds[0], Days: make([]signInDay, len(ds)), Today: []appSignIns{}}
	people := make([]map[string]bool, len(ds))
	for i, d := range ds {
		v.Days[i].Day, people[i] = d, map[string]bool{}
	}
	today := map[string]map[string]bool{}
	for _, e := range events {
		i := int(e.At.Sub(ds[0]) / (24 * time.Hour))
		if i < 0 || i >= len(ds) {
			continue
		}
		if e.Failed {
			v.Days[i].Failed++
			continue
		}
		v.Days[i].SignIns++
		people[i][e.UserID] = true
		if i == len(ds)-1 && names[e.Client] {
			if today[e.Client] == nil {
				today[e.Client] = map[string]bool{}
			}
			today[e.Client][e.UserID] = true
		}
	}
	for i := range v.Days {
		v.Days[i].People = len(people[i])
	}
	for app, who := range today {
		v.Today = append(v.Today, appSignIns{App: app, People: len(who)})
	}
	slices.SortFunc(v.Today, func(a, b appSignIns) int {
		return cmp.Or(cmp.Compare(b.People, a.People), strings.Compare(a.App, b.App))
	})
	writeJSON(w, http.StatusOK, v)
	return nil
}
