package api

import (
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The wiring of the cell (E-530): which app, agent or person's assistant
// uses which app, shared database or model, as the apps and agents declare
// it and as the cell measured it over a span. A rule joins them, no model:
// every number is the platform's own record.

type wiringView struct {
	At    time.Time `json:"at"`
	Since time.Time `json:"since"`
	Range string    `json:"range"`
	// App is the app asked about; its links alone are in the view.
	App      string       `json:"app,omitempty"`
	Nodes    []wiringNode `json:"nodes"`
	Links    []wiringLink `json:"links"`
	Problems []string     `json:"problems"`
}

type wiringNode struct {
	// ID is app/<name>, database/<app> (an app's own database),
	// agent/<name>, model/<name>, person/<username> (their own assistant),
	// platform/<part>, or cell for an address in the cell that belongs to
	// no app or part the platform knows.
	ID string `json:"id"`
	// Kind is app, database (a database apps share, or an app's own),
	// agent, model, person, platform or other.
	Kind  string `json:"kind"`
	Title string `json:"title" said:"mixed"`
}

type wiringLink struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Via is how From uses To: ownDatabase (declared only, not measured),
	// sharedDatabase, model, platformApi, agent
	// (an agent's actions on an app), calls (through the ingress) or tools
	// (tool calls of a person's assistant, or of an app for the person
	// signed in to it, E-529).
	Via string `json:"via"`
	// Declared: the app's manifest or the agent's settings name it.
	Declared bool `json:"declared"`
	// Used is what the cell measured in the span; missing when nothing.
	Used *wiringUse `json:"used,omitempty"`
}

type wiringUse struct {
	// Count is how much, in Unit: calls, toolCalls, actions, tokens, or
	// busyMinutes (per minute, the connections that ran a query). Not n:
	// YAML 1.1 reads that name as false, and the contract goes through it.
	Count int64  `json:"count"`
	Unit  string `json:"unit"`
	// Peak is, for a shared database, the most connections open at once.
	Peak int64 `json:"peak,omitempty"`
	// Last is the newest hour it was measured in, for what the cell
	// measures per hour.
	Last *time.Time `json:"last,omitempty"`
}

// wiringRanges are the spans the wiring is read over.
var wiringRanges = map[string]time.Duration{"1h": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}

func (s *Server) getWiring(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	q := r.URL.Query()
	rng := cmp.Or(q.Get("range"), "7d")
	span, ok := wiringRanges[rng]
	if !ok {
		return errorf(http.StatusBadRequest, "range must be 1h, 24h, 7d or 30d")
	}
	only := q.Get("app")
	// An agent working on one app reads that app's links.
	if t := taskOf(ctx).only(); c.Role == RoleAgent && t != "" {
		if only != "" && only != t {
			return errorf(http.StatusForbidden, "this task is about app %s and reads no other's wiring", t)
		}
		only = t
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	var agents cellv1.AgentList
	if err := s.Kube.List(ctx, &agents); err != nil {
		return err
	}
	now := s.now().UTC()
	// The hours that hold the span: the newest is under way.
	since := now.Add(-span).Truncate(time.Hour)
	v := wiringView{At: now, Since: since, Range: rng, App: only, Nodes: []wiringNode{}, Links: []wiringLink{}, Problems: []string{}}
	if only != "" && !slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Name == only }) {
		return errorf(http.StatusNotFound, "There is no such app | None here is called %s. It has another name, or was removed. | See what runs under Apps (listApps)", only)
	}

	links := map[[3]string]*wiringLink{}
	var order [][3]string
	link := func(from, to, via string) *wiringLink {
		k := [3]string{from, to, via}
		if l := links[k]; l != nil {
			return l
		}
		links[k] = &wiringLink{From: from, To: to, Via: via}
		order = append(order, k)
		return links[k]
	}
	use := func(from, to, via, unit string, n, peak int64, last time.Time) {
		l := link(from, to, via)
		if l.Used == nil {
			l.Used = &wiringUse{Unit: unit}
		}
		l.Used.Count += n
		l.Used.Peak = max(l.Used.Peak, peak)
		if !last.IsZero() && (l.Used.Last == nil || last.After(*l.Used.Last)) {
			l.Used.Last = &last
		}
	}

	// What the apps and agents declare. An app may name others it works with
	// before they are installed (E-1003): without them there is no link yet.
	here := map[string]bool{}
	for _, a := range apps.Items {
		here[a.Name] = a.DeletionTimestamp.IsZero()
	}
	for _, a := range apps.Items {
		if a.Hidden() {
			continue
		}
		id := sourceApp + a.Name
		if d := a.Spec.Needs.SharedDatabase; d != "" {
			link(id, sourceApp+d, "sharedDatabase").Declared = true
		}
		// A shared database is an app around its database: it is the node.
		if a.Spec.Needs.Database != nil && !a.Block() {
			link(id, "database/"+a.Name, "ownDatabase").Declared = true
		}
		for _, m := range a.Spec.Needs.Models {
			link(id, "model/"+m.Target(), "model").Declared = true
		}
		for _, t := range a.Spec.Access.AppTools {
			if here[t.App] {
				link(id, sourceApp+t.App, "tools").Declared = true
			}
		}
		if len(a.Spec.Access.PlatformAPI) > 0 {
			link(id, sourcePlatform+"api", "platformApi").Declared = true
		}
	}
	for _, ag := range agents.Items {
		for _, app := range ag.Spec.Apps {
			if here[app] {
				link("agent/"+ag.Name, sourceApp+app, "agent").Declared = true
			}
		}
	}

	// What the cell measured.
	if s.Traffic != nil {
		ts, err := s.Traffic.TrafficSince(ctx, since)
		if err != nil {
			v.Problems = append(v.Problems, "the traffic between apps could not be read: "+err.Error())
		}
		for _, t := range ts {
			switch t.Kind {
			case store.TrafficCalls:
				use(t.Source, t.Target, "calls", "calls", t.N, 0, t.Hour)
			case store.TrafficTools:
				use(t.Source, t.Target, "tools", "toolCalls", t.N, 0, t.Hour)
			case store.TrafficConnections:
				use(t.Source, t.Target, "sharedDatabase", "busyMinutes", t.N, t.Peak, t.Hour)
			}
		}
		work, err := s.Traffic.AgentWork(ctx, since)
		if err != nil {
			v.Problems = append(v.Problems, "the agents' actions could not be read: "+err.Error())
		}
		for _, w := range work {
			// An agent acts as its account, cell-agent-<name>.<uid> (E-97).
			name, ok := strings.CutPrefix(w.Agent, cell.AgentPrefix)
			name, _, _ = strings.Cut(name, ".")
			if ok && strings.HasPrefix(w.Target, sourceApp) {
				use("agent/"+name, w.Target, "agent", "actions", w.N, 0, time.Time{})
			}
		}
	}
	if s.Usage != nil {
		spent, err := s.Usage.Spent(ctx, since)
		if err != nil {
			v.Problems = append(v.Problems, "the agents' model use could not be read: "+err.Error())
		}
		for _, sp := range spent {
			use("agent/"+sp.Agent, "model/"+sp.Model, "model", "tokens", sp.Input+sp.Output, 0, time.Time{})
		}
		keys, err := s.Usage.GatewaySpent(ctx, since)
		if err != nil {
			v.Problems = append(v.Problems, "the apps' model use could not be read: "+err.Error())
		}
		for _, k := range keys {
			if app, ok := strings.CutPrefix(k.Account, cell.AppAccountPrefix); ok {
				use(sourceApp+app, "model/"+k.Model, "model", "tokens", k.Input+k.Output, 0, time.Time{})
			}
		}
	}

	for _, k := range order {
		l := links[k]
		if only == "" || l.From == sourceApp+only || l.To == sourceApp+only {
			v.Links = append(v.Links, *l)
		}
	}
	slices.SortStableFunc(v.Links, func(a, b wiringLink) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To), cmp.Compare(a.Via, b.Via))
	})
	v.Nodes = wiringNodes(apps.Items, v.Links, only)
	writeJSON(w, http.StatusOK, v)
	return nil
}

// wiringTitles name what people would not recognize by its id.
var wiringTitles = map[string]string{
	sourcePlatform + "api":         "The platform API",
	sourcePlatform + "cell-probes": "The platform's health checks",
	"model/default":                "The cell's usual model",
	"model/fast":                   "The cell's fast model",
}

// engineTitles name a database's engine as people know it.
var engineTitles = map[string]string{"postgres": "PostgreSQL", "mariadb": "MariaDB", "mysql": "MySQL"}

// wiringNodes are the apps (all of them, or the one asked about) and what
// the links name besides.
func wiringNodes(apps []cellv1.App, links []wiringLink, only string) []wiringNode {
	known := map[string]wiringNode{}
	ids := map[string]bool{}
	for _, a := range apps {
		kind := "app"
		if a.Block() {
			kind = "database"
		}
		known[sourceApp+a.Name] = wiringNode{ID: sourceApp + a.Name, Kind: kind, Title: cmp.Or(a.Spec.Title, a.Name)}
		if d := a.Spec.Needs.Database; d != nil && !a.Block() {
			known["database/"+a.Name] = wiringNode{ID: "database/" + a.Name, Kind: "database", Title: engineTitles[d.Engine]}
		}
		if !a.Hidden() && (only == "" || a.Name == only) {
			ids[sourceApp+a.Name] = true
		}
	}
	for _, l := range links {
		ids[l.From], ids[l.To] = true, true
	}
	out := make([]wiringNode, 0, len(ids))
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		n, ok := known[id]
		if !ok {
			// An app removed since keeps its name.
			kind, name, _ := strings.Cut(id, "/")
			if !slices.Contains([]string{"app", "agent", "model", "person", "platform"}, kind) {
				kind, name = "other", "something else in the cell"
			}
			n = wiringNode{ID: id, Kind: kind, Title: cmp.Or(wiringTitles[id], name)}
		}
		out = append(out, n)
	}
	return out
}
