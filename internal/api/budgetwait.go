package api

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The money of a month is spent (E-1037). The agents' tasks wait for the next
// month then, as they wait for an AI provider that is away (E-1055), and go on
// at once when somebody raises the budget. The admins see that once, as one
// thing to decide, with the budget that would last.

// gone is a budget with nothing left this month: that of all agents, of the
// agent name, or of the department name.
type gone struct {
	of, name     string
	spent, limit float64
}

const (
	ofAll        = "all"
	ofAgent      = "agent"
	ofDepartment = "department"
)

// gone is the budget that stops agent as it works for requester, the person
// its task is for ("" for the platform's): its own, that of all agents, or one
// of the person's departments (E-284). nil lets it go on.
func (b Budget) gone(sp Spent, agent, requester string) *gone {
	switch {
	case over(sp.Agents[agent], b.Agents[agent]):
		return &gone{ofAgent, agent, sp.Agents[agent], b.Agents[agent]}
	case sp.Reached:
		return &gone{ofAll, "", sp.All, b.Monthly}
	}
	for _, d := range slices.Sorted(maps.Keys(sp.membersOf)) {
		if requester != "" && slices.Contains(sp.membersOf[d], requester) && over(sp.Departments[d], b.Departments[d]) {
			return &gone{ofDepartment, d, sp.Departments[d], b.Departments[d]}
		}
	}
	return nil
}

// othersMay tells whether another agent than a may take t, which nobody took
// yet, and has money for requester: t is left to it then.
func (s *Server) othersMay(ctx context.Context, a *cellv1.Agent, t *cellv1.Task, requester string, v cell.ModelsView) (bool, error) {
	if t.Status.Assignee != "" || t.Spec.Agent != "" {
		return false, nil
	}
	var list cellv1.AgentList
	if err := s.Kube.List(ctx, &list); err != nil {
		return false, err
	}
	for i := range list.Items {
		x := &list.Items[i]
		if x.Name == a.Name || x.Spec.Paused || !x.DeletionTimestamp.IsZero() || !x.Spec.Takes(t.Spec.Kind, t.Spec.App) {
			continue
		}
		reached, err := s.budgetReached(ctx, x.Name, requester, v.Answering(cmp.Or(t.Spec.Model, modelOf(x, "")))...)
		if err != nil || reached == "" {
			return err == nil, err
		}
	}
	return false, nil
}

// nextMonth is when the next month starts where the company is (E-426).
func (s *Server) nextMonth(ctx context.Context) (time.Time, error) {
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return time.Time{}, err
	}
	now := s.now().In(loc)
	return time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, loc).UTC(), nil
}

// pace is what the agents spent this month by now, what they will have by its
// end if they go on so, and what they spent last month.
type pace struct{ now, end, last float64 }

// pace reads it from the days. Today is under way and counts as a usual day at
// least; before three full days it is too early to tell.
func (s *Server) pace(ctx context.Context, b Budget, loc *time.Location) (p pace, err error) {
	if s.Usage == nil {
		return p, nil
	}
	now := s.now().In(loc)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	rows, err := s.Usage.UsageByDay(ctx, first.AddDate(0, -1, 0).UTC(), loc)
	if err != nil {
		return p, err
	}
	today := 0.0
	for _, u := range rows {
		if u.Agent == "" {
			continue
		}
		price, _ := b.counts(u.Model, modeOf(u.Account))
		cost := price.cost(u.Input, u.Cached, u.Output)
		if u.Day.Before(first) {
			p.last += cost
			continue
		}
		p.now += cost
		if u.Day.In(loc).Day() == now.Day() {
			today += cost
		}
	}
	p.end = p.now
	if full := now.Day() - 1; full >= 3 {
		usual := (p.now - today) / float64(full)
		p.end += max(usual-today, 0) + usual*float64(first.AddDate(0, 1, -1).Day()-now.Day())
	}
	return p, nil
}

// enough is the budget that lasts to the month's end where spent of it is gone
// by now, with a tenth to spare. Without a budget so far (first) it holds a
// month like the last one too.
func (p pace) enough(spent float64, first bool) float64 {
	if p.now > 0 {
		spent *= p.end / p.now
	}
	if first {
		spent = max(spent, p.last)
	}
	// In tens up to 200, in fifties up to 1000, in hundreds beyond, as the
	// console counts it up and down (lib/spend.ts).
	v := 10.0
	for v < spent*1.1 {
		switch {
		case v < 200:
			v += 10
		case v < 1000:
			v += 50
		default:
			v += 100
		}
	}
	return v
}

// raised is b with more for g, as much as lasts, and what a call sends for it.
func (b Budget) raised(g *gone, p pace) (to float64, body map[string]any) {
	to = p.enough(g.spent, false)
	with := func(of map[string]float64) map[string]float64 {
		out := maps.Clone(of)
		out[g.name] = to
		return out
	}
	switch g.of {
	case ofAll:
		return to, map[string]any{"monthly": to}
	case ofDepartment:
		return to, map[string]any{"departments": with(b.Departments)}
	}
	agents := with(b.Agents)
	body = map[string]any{"agents": agents}
	// The agents' own budgets are shares of that of all.
	sum := 0.0
	for _, v := range agents {
		sum += v
	}
	if b.Monthly > 0 && sum > b.Monthly+cent {
		body["monthly"] = sum
	}
	return to, body
}

// waitingBudget is each budget that work of the agents waits for, with the
// yes that raises it; that of all agents from the moment it is used up, since
// from then on nobody gets an answer (E-1322).
func (s *Server) waitingBudget(ctx context.Context, add func(inboxItem)) error {
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return err
	}
	stopped := slices.DeleteFunc(tasks.Items, func(t cellv1.Task) bool {
		w := t.Status.Waits
		return t.Status.Phase != cellv1.RunPending || w == nil || w.Reason != cellv1.WaitBudget
	})
	b, err := s.budget(ctx)
	if err != nil || len(stopped) == 0 && b.Monthly == 0 {
		return err
	}
	sp, err := s.spent(ctx, b)
	if err != nil || len(stopped) == 0 && !sp.Reached {
		return err
	}
	p, err := s.pace(ctx, b, sp.zone)
	if err != nil {
		return err
	}
	var agents cellv1.AgentList
	if err := s.Kube.List(ctx, &agents); err != nil {
		return err
	}
	named := map[string]string{}
	for i := range agents.Items {
		a := &agents.Items[i]
		named[cell.AgentAccount(a.Name, string(a.UID))] = a.Name
	}
	team := s.team(ctx)
	type held struct {
		*gone
		since  time.Time
		people []string // who waits for an answer, in the order they asked
		jobs   int      // what the agents do unasked
	}
	by := map[string]*held{}
	for i := range stopped {
		t := &stopped[i]
		requester := ""
		if t.Person().Kind == "Human" {
			requester = t.Person().Name
		}
		// One with money again goes on in a moment.
		g := b.gone(sp, cmp.Or(t.Spec.Agent, named[t.Status.Assignee]), requester)
		if g == nil {
			continue
		}
		h := by[g.of+"/"+g.name]
		if h == nil {
			h = &held{gone: g, since: t.Status.Waits.Since.Time}
			by[g.of+"/"+g.name] = h
		}
		if at := t.Status.Waits.Since.Time; at.Before(h.since) {
			h.since = at
		}
		if name := team.called(requester); requester == "" || t.Spec.Kind != "ask" {
			h.jobs++
		} else if !slices.Contains(h.people, name) {
			h.people = append(h.people, name)
		}
	}
	if sp.Reached && by[ofAll+"/"] == nil {
		by[ofAll+"/"] = &held{gone: &gone{ofAll, "", sp.All, b.Monthly}, since: s.now()}
	}
	everyone := sync.OnceValues(func() (peopleNow, error) { return s.peopleNow(ctx) })
	for _, key := range slices.Sorted(maps.Keys(by)) {
		h := by[key]
		title := "The AI budget for this month is used up"
		switch h.of {
		case ofAgent:
			title = "The agent " + h.name + " has used up its budget for this month"
		case ofDepartment:
			now, err := everyone()
			if err != nil {
				return err
			}
			title = now.called("group/"+h.name) + " has used up its AI budget for this month"
		}
		to, body := b.raised(h.gone, p)
		means := waitFor(h.people, h.jobs) + " With more money this goes on at once, otherwise at the start of next month. Your apps, backups and updates keep running."
		if len(h.people)+h.jobs == 0 {
			means = "The agents answer nobody and repair nothing. With more money they go on at once, otherwise at the start of next month. Your apps, backups and updates keep running."
		}
		if all, more := body["monthly"].(float64); more && h.of != ofAll {
			means += " All agents together may then spend up to " + amount(all, b.Currency) + " a month; until now it was " + amount(b.Monthly, b.Currency) + "."
		}
		if len(sp.Unpriced) > 0 {
			means += " Part of what was spent is a guess, as nobody told the cell what " + strings.Join(sp.Unpriced, ", ") + " costs. You can set the price on the AI page."
		}
		add(inboxItem{ID: fmt.Sprintf("budget:%s:%s:%g", sp.month, key, h.limit), Kind: "budget", Title: title, Ours: true, Means: means,
			By: byOf(cellv1.Requester{}), At: h.since, Open: refp("getModelsBudget"),
			Actions: []inboxAction{act("yes", "Raise it to "+amount(to, b.Currency)+" a month", ref("setModelsBudget"), body)}})
	}
	return nil
}

// waitFor says who waits for the agents, and how much of their own work does.
func waitFor(people []string, jobs int) string {
	var who string
	switch len(people) {
	case 0:
	case 1:
		who = people[0] + " waits for an answer"
	case 2:
		who = people[0] + " and " + people[1] + " wait for answers"
	default:
		who = fmt.Sprintf("%s and %d others wait for answers", people[0], len(people)-1)
	}
	work := "one job of the agents waits"
	if jobs > 1 {
		work = fmt.Sprintf("%d jobs of the agents wait", jobs)
	}
	switch {
	case jobs == 0:
		return who + "."
	case who == "":
		return strings.ToUpper(work[:1]) + work[1:] + "."
	}
	return who + ", and " + work + "."
}
