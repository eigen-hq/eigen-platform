package api

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The page of who gets in and what leaves the cell (E-511): one read that
// gathers what the platform records, for admins and auditors. A source that
// fails leaves its part empty and says so in Problems.

type boundaryView struct {
	At time.Time `json:"at"`
	// Reach is how far people reach the cell's address: internet, network
	// (a private network and the mesh's devices) or none.
	Reach    string           `json:"reach"`
	People   []boundaryPerson `json:"people"`
	Apps     []boundaryApp    `json:"apps"`
	Models   boundaryModels   `json:"models"`
	Platform []boundaryPart   `json:"platform"`
	Exits    []boundaryExit   `json:"exits"`
	Lookups  boundaryLookups  `json:"lookups"`
	Problems []string         `json:"problems"`
}

type boundaryPerson struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
}

type boundaryApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Owner string `json:"owner,omitempty"`
	URL   string `json:"url,omitempty"`
	// WayIn is its sign-in: proxy (the cell's, in front), oidc (its own,
	// with cell accounts) or none (anyone with the link).
	WayIn string `json:"wayIn"`
	// Reach is from where people open it (E-528): anyone, signedIn or
	// network; empty for one nobody opens in a browser.
	Reach string `json:"reach,omitempty"`
	// Rules is how many reach rules the app has beyond its reach and needs
	// (E-545); getReachRules says them in words.
	Rules int `json:"rules,omitempty"`
	// AdminsOnly: its setup is not done, so only admins reach it (E-420).
	AdminsOnly bool     `json:"adminsOnly,omitempty"`
	Groups     []string `json:"groups"`
	// MayOpen and SignedIn are usernames: who may open it, who signed in
	// within 30 days. SignedIn is missing when not known, with Unknown.
	MayOpen  []string `json:"mayOpen"`
	SignedIn []string `json:"signedIn,omitempty"`
	Unknown  string   `json:"unknown,omitempty" said:"platform"`
	// Guests were let in to it from outside, by name (E-939).
	Guests []boundaryPerson `json:"guests,omitempty"`
	// Ports and Names skip the sign-in; Domain and Aliases are the
	// company's own names for it.
	Ports    []boundaryPort     `json:"ports"`
	Names    []string           `json:"names"`
	Domain   string             `json:"domain,omitempty"`
	Aliases  []string           `json:"aliases,omitempty"`
	Internet bool               `json:"internet"`
	Outbound []cellv1.Outbound  `json:"outbound"`
	Hosts    []boundaryHost     `json:"hosts"`
	Models   []cellv1.AppModel  `json:"models"`
	Jobs     []string           `json:"jobs" said:"platform"`
	Expected []string           `json:"expected"`
	Waiting  int                `json:"waiting"`
	Copy     string             `json:"copyOf,omitempty"`
	Kind     string             `json:"kind,omitempty"`
	Reaches  []boundaryDeviceTo `json:"devices,omitempty"`
	// AppTools and UsedBy: the apps whose tools it uses for people, and
	// those that use its tools so (E-529).
	AppTools []appToolsUse `json:"appTools"`
	UsedBy   []appToolsUse `json:"usedBy"`
}

type boundaryPort struct {
	Name     string `json:"name"`
	Port     int32  `json:"port"`
	Protocol string `json:"protocol"`
}

// boundaryDeviceTo is an office device an app may reach (E-419).
type boundaryDeviceTo struct {
	Purpose string `json:"purpose"`
	Address string `json:"address"`
	Port    int32  `json:"port"`
}

// boundaryHost is an outside name a source looked up (E-512).
type boundaryHost struct {
	Host string `json:"host"`
	// Lookups the DNS answered, and Refused the ones it refused, in the
	// last 7 days; Days the answered and refused ones per day, the oldest
	// first.
	Lookups int64     `json:"lookups"`
	Refused int64     `json:"refused"`
	Days    []int64   `json:"days"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
	// New: first looked up more than a day after the source's first
	// lookup, within the last 7 days, and not marked expected.
	New      bool `json:"new"`
	Expected bool `json:"expected"`
}

type boundaryLookups struct {
	// Since is the first day recorded; missing before the first lookup.
	Since *time.Time `json:"since,omitempty"`
	// From is the first of the 7 days the numbers count.
	From time.Time `json:"from"`
}

// boundaryPart is a part of the platform and the outside names it looked up.
type boundaryPart struct {
	Part  string         `json:"part"`
	Hosts []boundaryHost `json:"hosts"`
}

type boundaryModels struct {
	Since     time.Time          `json:"since"`
	TimeZone  string             `json:"timeZone"`
	Currency  string             `json:"currency"`
	Providers []boundaryProvider `json:"providers"`
	// Targets are what an app's models may move to: the cell's own models
	// and each hosted provider's usual one, as needs.models names them.
	Targets []boundaryTarget `json:"targets"`
}

type boundaryTarget struct {
	Model    string `json:"model"`
	Title    string `json:"title"`
	Provider string `json:"provider"`
	Inside   bool   `json:"inside"`
}

type boundaryProvider struct {
	// Name is the provider's name in the cell; "cell" for the models the
	// cell runs itself, "" for models no provider names.
	Name string `json:"name"`
	// Kind is anthropic, openai, cell or unknown.
	Kind string `json:"kind"`
	Host string `json:"host,omitempty"`
	// Country it is based in (ISO 3166), empty when not known (E-513).
	Country string `json:"country,omitempty"`
	// Inside: the cell runs it, nothing leaves.
	Inside bool          `json:"inside"`
	Models []string      `json:"models"`
	Users  []boundaryUse `json:"users"`
	Input  int64         `json:"input"`
	Output int64         `json:"output"`
	// Unpriced are the models whose price nobody knows: their tokens count
	// in Cost at a guess (E-935).
	Cost     float64  `json:"cost"`
	Unpriced []string `json:"unpriced"`
}

// boundaryUse is who sent a provider what this month. Person rows are the
// tasks agents did for that person: part of the agents' rows, not added.
type boundaryUse struct {
	// Kind is app, agent, person, key, own, assistant or knowledge.
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Data   string   `json:"data" said:"platform"`
	Models []string `json:"models"`
	Input  int64    `json:"input"`
	Output int64    `json:"output"`
	Cost   float64  `json:"cost"`
}

// boundaryExit is something else that leaves the cell or comes in.
type boundaryExit struct {
	// Kind is backup, mail, channel, agent, tool, web, assistant, service
	// or support.
	Kind string `json:"kind"`
	Name string `json:"name" said:"platform,Ours"`
	// Ours says that the name is what it is, not what somebody called it.
	Ours bool `json:"-"`
	// Host is where it goes, without a path, key or user.
	Host string `json:"host,omitempty"`
	// Service names the product or provider, for its logo.
	Service string `json:"service,omitempty"`
	// Data is what goes there, in words.
	Data      string     `json:"data" said:"platform"`
	Encrypted *bool      `json:"encrypted,omitempty"`
	Region    string     `json:"region,omitempty"`
	Who       []string   `json:"who,omitempty"`
	Since     *time.Time `json:"since,omitempty"`
	Until     *time.Time `json:"until,omitempty"`
	LastUsed  *time.Time `json:"lastUsed,omitempty"`
}

// wayIn is how an app signs people in as they meet it: the cell's login
// in front where its reach puts it there (E-528).
func wayIn(s *cellv1.AppSpec) string {
	switch {
	case s.CellLogin():
		return "proxy"
	case s.Open():
		return "none"
	}
	return "oidc"
}

// lookupDays is how many days the page counts lookups for.
const lookupDays = 7

func (s *Server) getBoundary(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	now := s.now().UTC()
	out := boundaryView{At: now, Reach: "none", People: []boundaryPerson{}, Apps: []boundaryApp{}, Platform: []boundaryPart{}, Exits: []boundaryExit{}, Problems: []string{}}
	problem := func(what string, err error) {
		out.Problems = append(out.Problems, what+": "+err.Error())
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	switch {
	case cfg.Address == "":
	case cfg.Public():
		out.Reach = "internet"
	default:
		out.Reach = "network"
	}
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	apps := slices.DeleteFunc(list.Items, func(a cellv1.App) bool { return a.DeletionTimestamp != nil })
	slices.SortFunc(apps, func(a, b cellv1.App) int {
		return strings.Compare(strings.ToLower(cmp.Or(a.Spec.Title, a.Name)), strings.ToLower(cmp.Or(b.Spec.Title, b.Name)))
	})

	// The sources are read at once; each that fails is a problem, told
	// below in the page's order.
	var all, users []keycloak.User
	var used appsSeen
	var changes cellv1.ChangeRequestList
	var lookups []store.Lookup
	var exits, assistants []boundaryExit
	jobs := func(*cellv1.App) readJobs { return readJobs{} }
	expected := map[string][]string{}
	from := now.Truncate(24*time.Hour).AddDate(0, 0, 1-lookupDays)
	out.Lookups.From = from
	guests := map[string][]boundaryPerson{}
	var guestsErr error
	var usersErr, usesErr, jobsErr, changesErr, expectedErr, lookupsErr, modelsErr, assistantsErr error
	var exitProblems []string
	var wg sync.WaitGroup
	wg.Go(func() {
		if all, usersErr = s.Identity.ListUsers(ctx); usersErr != nil {
			return
		}
		users = inside(slices.Clone(all))
		wg.Go(func() { assistants, assistantsErr = s.boundaryAssistants(ctx, users) })
		wg.Go(func() { guests, guestsErr = s.guestsByApp(ctx, all) })
	})
	wg.Go(func() { used, usesErr = s.seen(ctx, apps) })
	wg.Go(func() {
		read, err := s.jobs(ctx)
		if jobsErr = err; err == nil {
			jobs = read
		}
		out.Models, modelsErr = s.boundaryModels(ctx, apps, jobs)
	})
	wg.Go(func() { changesErr = s.Kube.List(ctx, &changes) })
	if s.Lookups != nil {
		wg.Go(func() {
			if m, err := s.Lookups.ExpectedHosts(ctx); err != nil {
				expectedErr = err
			} else {
				expected = m
			}
		})
		wg.Go(func() { lookups, lookupsErr = s.Lookups.Lookups(ctx, now.Add(-store.LookupKeep)) })
	}
	wg.Go(func() {
		exits = s.boundaryExits(ctx, func(what string, err error) { exitProblems = append(exitProblems, what+": "+err.Error()) })
	})
	wg.Wait()

	// Who gets in.
	if usersErr != nil {
		problem("Who may open each app", identityError(usersErr))
	}
	if guestsErr != nil {
		problem("Who comes in from outside", guestsErr)
	}
	byID := map[string]string{}
	var admins []string
	for _, u := range users {
		if slices.Contains(u.Groups, cell.AdminGroup) {
			admins = append(admins, u.Username)
		}
		out.People = append(out.People, boundaryPerson{Username: u.Username, Name: u.Name})
		byID[u.UID] = u.Username
	}
	if usesErr != nil && usersErr == nil {
		problem("Who signed in", usesErr)
	}
	if jobsErr != nil {
		problem("What each app is for", jobsErr)
	}
	var uses []appUse
	if usersErr == nil && usesErr == nil {
		uses = usesOf(apps, users, used)
	}
	waiting := map[string]int{}
	if changesErr != nil {
		problem("Changes waiting for a decision", changesErr)
	}
	for _, c := range changes.Items {
		if c.Status.Phase == cellv1.RunWaitingForApproval && c.Spec.Approval.Decision == "" {
			waiting[c.Spec.App]++
		}
	}
	if expectedErr != nil {
		problem("Names marked expected", expectedErr)
	}
	if lookupsErr != nil {
		problem("Where apps went", lookupsErr)
	}
	if len(lookups) > 0 {
		out.Lookups.Since = &lookups[0].Day
	}
	hosts := hostsBySource(lookups, from, now, expected)

	for i := range apps {
		a := &apps[i]
		v := boundaryApp{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Owner: a.Spec.Owner, URL: a.Status.URL,
			WayIn: wayIn(&a.Spec), Reach: reachOf(a), Rules: len(a.Spec.Rules), AdminsOnly: a.Spec.Guarded(), Groups: orEmpty(a.Spec.Access.Groups),
			MayOpen: []string{}, Ports: []boundaryPort{}, Names: []string{}, Domain: a.Spec.Access.Domain, Aliases: a.Spec.Access.Aliases,
			Internet: a.Spec.Internet(), Outbound: []cellv1.Outbound{}, Hosts: orEmpty(hosts[sourceApp+a.Name]),
			Models: orEmpty(a.Spec.Needs.Models), Jobs: []string{}, Expected: orEmpty(expected[a.Name]), Waiting: waiting[a.Name]}
		v.AppTools, v.UsedBy = s.appToolsOf(a, apps)
		if !v.AdminsOnly {
			v.Guests = guests[a.Name]
		}
		if a.Spec.CopyOf != nil {
			v.Copy = a.Spec.CopyOf.App
		}
		switch {
		case a.Block():
			// A database of its own: the apps that share it and the
			// connections made for it reach it, never people's browsers.
			v.WayIn, v.Kind = "none", "block"
		case a.Unaddressed(), a.Spec.Access.Subdomain == "" && a.Status.URL == "":
			v.WayIn, v.Kind = "none", "noWeb"
		}
		for _, o := range a.Spec.Needs.Outbound {
			if o.Address != "" {
				v.Reaches = append(v.Reaches, boundaryDeviceTo{Purpose: o.Purpose, Address: o.Address, Port: o.Port})
			} else {
				v.Outbound = append(v.Outbound, o)
			}
		}
		for _, p := range a.Spec.Access.Ports {
			v.Ports = append(v.Ports, boundaryPort{Name: p.Name, Port: p.Port, Protocol: string(cmp.Or(p.Protocol, "TCP"))})
		}
		for _, h := range a.Spec.Access.Hosts {
			v.Names = append(v.Names, cfg.Host(h.Subdomain))
		}
		for _, j := range jobs(a).Capabilities {
			v.Jobs = append(v.Jobs, j.Title)
		}
		if uses != nil {
			u := uses[i]
			v.Unknown = u.Unknown
			for id := range u.who {
				v.MayOpen = append(v.MayOpen, byID[id])
			}
			// Its groups do not count while only its owner or the admins
			// reach it.
			v.MayOpen = slices.DeleteFunc(v.MayOpen, func(name string) bool {
				return (v.Owner != "" && name != v.Owner) || (v.AdminsOnly && !slices.Contains(admins, name))
			})
			slices.Sort(v.MayOpen)
			if u.SignedIn != nil {
				v.SignedIn = []string{}
				for id := range u.signed {
					if name := byID[id]; name != "" {
						v.SignedIn = append(v.SignedIn, name)
					}
				}
				slices.Sort(v.SignedIn)
			}
		}
		out.Apps = append(out.Apps, v)
	}
	for _, src := range slices.Sorted(maps.Keys(hosts)) {
		if part, ok := strings.CutPrefix(src, sourcePlatform); ok {
			out.Platform = append(out.Platform, boundaryPart{Part: part, Hosts: hosts[src]})
		} else if src == sourceCell {
			out.Platform = append(out.Platform, boundaryPart{Part: sourceCell, Hosts: hosts[src]})
		}
	}

	if modelsErr != nil {
		problem("What went to the model providers", modelsErr)
	}
	out.Problems = append(out.Problems, exitProblems...)
	if usersErr != nil {
		problem("Support access", identityError(usersErr))
	}
	if assistantsErr != nil {
		problem("Assistants", identityError(assistantsErr))
	}
	out.Exits = append(append(exits, s.boundarySupport(all)...), assistants...) // exits is never nil
	slices.SortStableFunc(out.Exits, func(a, b boundaryExit) int {
		return cmp.Or(cmp.Compare(exitOrder(a.Kind), exitOrder(b.Kind)), strings.Compare(a.Name, b.Name), strings.Compare(strings.Join(a.Who, ","), strings.Join(b.Who, ",")))
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// hostsBySource folds the kept lookups into each source's names: the 7
// days from from, and whether each name is new to its source.
func hostsBySource(ls []store.Lookup, from, now time.Time, expected map[string][]string) map[string][]boundaryHost {
	type key struct{ source, host string }
	firstOf := map[string]time.Time{}
	by := map[key]*boundaryHost{}
	for _, l := range ls {
		if f, ok := firstOf[l.Source]; !ok || l.First.Before(f) {
			firstOf[l.Source] = l.First
		}
		k := key{l.Source, l.Host}
		h := by[k]
		if h == nil {
			h = &boundaryHost{Host: l.Host, Days: make([]int64, lookupDays), First: l.First, Last: l.Last}
			by[k] = h
		}
		if l.First.Before(h.First) {
			h.First = l.First
		}
		h.Last = latest(h.Last, l.Last)
		if d := int(l.Day.Sub(from).Hours() / 24); d >= 0 && d < lookupDays {
			h.Days[d] += l.Lookups
			if l.Refused {
				h.Refused += l.Lookups
			} else {
				h.Lookups += l.Lookups
			}
		}
	}
	out := map[string][]boundaryHost{}
	for k, h := range by {
		if h.Lookups+h.Refused == 0 {
			continue
		}
		app, isApp := strings.CutPrefix(k.source, sourceApp)
		h.Expected = isApp && slices.Contains(expected[app], h.Host)
		h.New = !h.Expected && h.First.After(firstOf[k.source].Add(24*time.Hour)) && h.First.After(now.Add(-lookupDays*24*time.Hour))
		out[k.source] = append(out[k.source], *h)
	}
	for src := range out {
		slices.SortFunc(out[src], func(a, b boundaryHost) int {
			return cmp.Or(cmp.Compare(b.Lookups+b.Refused, a.Lookups+a.Refused), strings.Compare(a.Host, b.Host))
		})
		// ponytail: the 100 names looked up most; a source with more shows
		// the rest once someone asks for them.
		if len(out[src]) > 100 {
			out[src] = out[src][:100]
		}
	}
	return out
}

// providerCountry is the country each known provider is based in, by its
// API host (E-513): display data, never a guess for another host.
var providerCountry = map[string]string{
	"api.anthropic.com": "US", "api.openai.com": "US", "generativelanguage.googleapis.com": "US", "api.x.ai": "US",
	"api.groq.com": "US", "api.together.xyz": "US", "api.fireworks.ai": "US", "openrouter.ai": "US",
	"api.mistral.ai": "FR", "api.scaleway.ai": "FR", "endpoints.kepler.ai.cloud.ovh.net": "FR",
	"inference.de-txl.ionos.com": "DE", "openai.inference.de-txl.ionos.com": "DE", "api.openai-compat.model-serving.eu01.onstackit.cloud": "DE",
	"api.langdock.com": "DE", "api.deepseek.com": "CN",
}

// countryOf is the country of host or of the domain it belongs to.
func countryOf(host string) string {
	host = strings.ToLower(host)
	for h := host; h != ""; {
		if c, ok := providerCountry[h]; ok {
			return c
		}
		_, rest, ok := strings.Cut(h, ".")
		if !ok || !strings.Contains(rest, ".") {
			break
		}
		h = rest
	}
	return ""
}

// boundaryModels is what went to each provider this month (E-513).
func (s *Server) boundaryModels(ctx context.Context, apps []cellv1.App, jobs func(*cellv1.App) readJobs) (boundaryModels, error) {
	out := boundaryModels{Providers: []boundaryProvider{}, Targets: []boundaryTarget{}}
	mv, _, err := s.models(ctx)
	if err != nil {
		return out, err
	}
	b, err := s.budget(ctx)
	if err != nil {
		return out, err
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return out, err
	}
	out.Since, out.TimeZone, out.Currency = sp.Since, sp.TimeZone, b.Currency
	var cellModels cellv1.ModelList
	if err := s.Kube.List(ctx, &cellModels); err != nil {
		return out, err
	}
	for _, m := range cellModels.Items {
		if !m.Spec.Embeddings {
			out.Targets = append(out.Targets, boundaryTarget{Model: cell.LocalModelPrefix + m.Name, Title: m.Name, Provider: "cell", Inside: true})
		}
	}

	// Which provider a model belongs to.
	owner := map[string]string{}
	providers := map[string]*boundaryProvider{}
	var order []string
	add := func(p boundaryProvider) *boundaryProvider {
		if x := providers[p.Name]; x != nil {
			return x
		}
		p.Models, p.Users, p.Unpriced = []string{}, []boundaryUse{}, []string{}
		providers[p.Name] = &p
		order = append(order, p.Name)
		return &p
	}
	hosted := 0
	for _, p := range mv.Providers {
		bp := boundaryProvider{Name: p.Name, Kind: p.Provider, Inside: p.Provider == cell.ProviderCell}
		if !bp.Inside {
			hosted++
			bp.Host = p.Host()
			if bp.Host == "" && p.Provider == cell.ProviderOpenAI {
				bp.Host = "api.openai.com"
			}
			bp.Country = countryOf(bp.Host)
			out.Targets = append(out.Targets, boundaryTarget{Model: p.Name + "/" + p.Model, Title: p.Model, Provider: p.Name})
		}
		add(bp)
		for _, m := range []string{p.Model, p.Fast} {
			if m != "" {
				owner[m] = cmp.Or(owner[m], p.Name)
			}
		}
	}
	if lc := mv.LongContext; lc != nil {
		if p, m, ok := strings.Cut(lc.Model, "/"); ok && providers[p] != nil {
			owner[m] = cmp.Or(owner[m], p)
		}
	}
	for _, w := range mv.Ways {
		for _, x := range w.Models {
			if p, m, ok := strings.Cut(x.Model, "/"); ok && providers[p] != nil {
				owner[m] = cmp.Or(owner[m], p)
			}
		}
	}
	for _, a := range apps {
		for _, m := range a.Spec.Needs.Models {
			if p, model, ok := strings.Cut(m.Model, "/"); ok && providers[p] != nil {
				owner[model] = cmp.Or(owner[model], p)
			}
		}
	}
	providerOf := func(model string) *boundaryProvider {
		model = strings.TrimPrefix(model, cell.MadePrefix)
		switch {
		case strings.HasPrefix(model, cell.LocalModelPrefix), model == cell.TranscriptionModel, model == cell.SpeechModel:
			return add(boundaryProvider{Name: "cell", Kind: cell.ProviderCell, Inside: true})
		case owner[model] != "":
			return providers[owner[model]]
		case hosted == 1:
			for _, name := range order {
				if p := providers[name]; !p.Inside {
					return p
				}
			}
		}
		return add(boundaryProvider{Name: "", Kind: "unknown"})
	}

	jobsOf := map[string][]string{}
	for i := range apps {
		for _, j := range jobs(&apps[i]).Capabilities {
			jobsOf[apps[i].Name] = append(jobsOf[apps[i].Name], j.Title)
		}
	}
	use := func(p *boundaryProvider, kind, name, data, model string, t store.Tokens, counts bool) {
		i := slices.IndexFunc(p.Users, func(u boundaryUse) bool { return u.Kind == kind && u.Name == name })
		if i < 0 {
			p.Users = append(p.Users, boundaryUse{Kind: kind, Name: name, Data: data, Models: []string{}})
			i = len(p.Users) - 1
		}
		u := &p.Users[i]
		if !slices.Contains(u.Models, model) {
			u.Models = append(u.Models, model)
		}
		u.Input += t.Input
		u.Output += t.Output
		mode := ""
		if kind == "knowledge" {
			mode = modelprices.Embedding
		}
		price, known := b.counts(model, mode)
		cost := price.cost(t)
		u.Cost += cost
		if !counts {
			return
		}
		if !slices.Contains(p.Models, model) {
			p.Models = append(p.Models, model)
		}
		p.Input += t.Input
		p.Output += t.Output
		p.Cost += cost
		if !known && !slices.Contains(p.Unpriced, model) {
			p.Unpriced = append(p.Unpriced, model)
		}
	}
	if s.Usage != nil {
		rows, err := s.Usage.Spent(ctx, sp.Since)
		if err != nil {
			return out, err
		}
		for _, r := range rows {
			p := providerOf(r.Model)
			use(p, "agent", r.Agent, "what it reads for its tasks: the settings, logs and records of the apps it works on", r.Model, r.Tokens, true)
			if r.Requester != "" {
				use(p, "person", r.Requester, "what they asked agents, and what the agents read for it", r.Model, r.Tokens, false)
			}
		}
		keyRows, err := s.Usage.GatewaySpent(ctx, sp.Since)
		if err != nil {
			return out, err
		}
		for _, r := range keyRows {
			p := providerOf(r.Model)
			switch name, _ := strings.CutPrefix(r.Account, cell.AppAccountPrefix); {
			case strings.HasPrefix(r.Account, cell.AppAccountPrefix):
				data := "what people put into it"
				if js := jobsOf[name]; len(js) > 0 {
					data += ": " + strings.Join(js, ", ")
				}
				use(p, "app", name, data, r.Model, r.Tokens, true)
			case strings.HasPrefix(r.Account, cell.ClientPrefix):
				use(p, "key", strings.TrimPrefix(r.Account, cell.ClientPrefix), "what the program holding this key sends", r.Model, r.Tokens, true)
			case strings.HasPrefix(r.Account, cell.OwnAccountPrefix):
				own := strings.TrimPrefix(r.Account, cell.OwnAccountPrefix)
				person, _, _ := strings.Cut(own, "/")
				use(p, "own", own, "what "+person+"'s own app sends", r.Model, r.Tokens, true)
			case strings.HasPrefix(r.Account, cell.AssistantAccountPrefix):
				person := strings.TrimPrefix(r.Account, cell.AssistantAccountPrefix)
				use(p, "assistant", person, "what "+person+"'s assistant reads and writes", r.Model, r.Tokens, true)
			case strings.HasPrefix(r.Account, cell.PersonAccountPrefix):
				use(p, "person", strings.TrimPrefix(r.Account, cell.PersonAccountPrefix), "what a picture or video is to show", r.Model, r.Tokens, true)
			case r.Account == cell.PlatformAccount:
				use(p, "knowledge", "knowledge search", "the knowledge entries it makes searchable, and what the setup was told about the company", r.Model, r.Tokens, true)
			default:
				// Nothing that leaves goes unsaid, also from an account this
				// page does not know.
				use(p, "key", r.Account, "what the program holding this key sends", r.Model, r.Tokens, true)
			}
		}
	}
	for _, name := range order {
		p := providers[name]
		slices.SortFunc(p.Users, func(a, b boundaryUse) int {
			return cmp.Or(cmp.Compare(b.Input+b.Output, a.Input+a.Output), strings.Compare(a.Name, b.Name))
		})
		// A provider nobody names and nobody used is no provider.
		if p.Name == "" && len(p.Users) == 0 {
			continue
		}
		out.Providers = append(out.Providers, *p)
	}
	return out, nil
}

// boundaryExits are the other ways out of the cell and in: each source that
// fails is a problem, and the rest still shows.
func (s *Server) boundaryExits(ctx context.Context, problem func(string, error)) []boundaryExit {
	out := []boundaryExit{}
	yes := true
	if t, err := s.backupTarget(ctx); err != nil {
		problem("Backups", err)
	} else if t.Configured {
		host := t.Host
		if u, err := url.Parse(t.Endpoint); err == nil && u.Host != "" {
			host = u.Host
		}
		// Volumes and the mail go through restic, databases through the
		// backup gateway's crypt: all are encrypted before they leave (E-67).
		out = append(out, boundaryExit{Kind: "backup", Name: "Backups", Ours: true, Host: host, Service: cmp.Or(t.Vendor, t.Kind), Region: t.Region,
			Data: "a copy of every app's files and databases, and of the mail", Encrypted: &yes})
	}
	if m, err := s.Identity.GetMail(ctx); err != nil {
		problem("Mail", identityError(err))
	} else if m != nil {
		if m.Own() {
			out = append(out, boundaryExit{Kind: "mail", Name: "Mail", Ours: true, Service: "own",
				Data: "mail to people outside, which the cell's own mail server delivers to theirs"})
		} else {
			out = append(out, boundaryExit{Kind: "mail", Name: "Mail", Ours: true, Host: m.Host,
				Data: "every mail the cell and its apps send outside, handed to this relay"})
		}
	}
	if channels, err := notify.Read(ctx, s.Kube); err != nil {
		problem("Warning channels", err)
	} else {
		for _, name := range slices.Sorted(maps.Keys(channels)) {
			out = append(out, boundaryExit{Kind: "channel", Name: name, Service: notify.Service(channels[name]), Data: "warnings about the cell: what failed and where"})
		}
	}
	if address, err := notify.PingAddress(ctx, s.Kube); err != nil {
		problem("Ping address", err)
	} else if address != "" {
		out = append(out, boundaryExit{Kind: "channel", Name: "ping", Host: hostOf(address), Data: "a call every minute that says the cell is alive, and nothing else"})
	}
	var agents cellv1.RemoteAgentList
	if err := s.Kube.List(ctx, &agents); err != nil {
		problem("Outside agents", err)
	}
	for _, a := range agents.Items {
		out = append(out, boundaryExit{Kind: "agent", Name: a.Name, Host: hostOf(a.Spec.URL), Who: a.Spec.Agents, Data: "what the cell's agents ask it"})
	}
	var tools cellv1.MCPServerList
	if err := s.Kube.List(ctx, &tools); err != nil {
		problem("Outside tools", err)
	}
	for _, t := range tools.Items {
		out = append(out, boundaryExit{Kind: "tool", Name: t.Name, Host: hostOf(t.Spec.Endpoint), Who: t.Spec.Agents, Data: "what agents send its tools"})
	}
	if on, err := s.webOn(ctx); err != nil {
		problem("Web search", err)
	} else if on {
		out = append(out, boundaryExit{Kind: "web", Name: "Web search", Ours: true, Data: "the words agents search for and the addresses of the pages they read"})
	}
	if sso, err := s.Identity.ListSSO(ctx); err != nil {
		problem("Outside services", identityError(err))
	} else {
		for _, c := range sso {
			who := c.Groups
			if c.Everyone {
				who = []string{"everyone"}
			}
			host := ""
			if len(c.RedirectURIs) > 0 {
				host = hostOf(c.RedirectURIs[0])
			}
			out = append(out, boundaryExit{Kind: "service", Name: cmp.Or(c.Title, c.Name), Host: host, Who: who,
				Data: "the name and email address of each person who signs in there with their cell account"})
		}
	}
	return out
}

// boundarySupport are the support accounts let in now.
func (s *Server) boundarySupport(all []keycloak.User) []boundaryExit {
	var out []boundaryExit
	for _, u := range supportOf(slices.Clone(all)) {
		if v := s.viewSupport(u); v.Open {
			out = append(out, boundaryExit{Kind: "support", Name: cmp.Or(v.Name, v.Username), Who: []string{v.By}, Since: v.Since, Until: v.Until,
				Data: "support staff reach the console with " + cmp.Or(v.Level, "their") + " rights"})
		}
	}
	return out
}

// boundaryAssistants are the assistants people connected.
func (s *Server) boundaryAssistants(ctx context.Context, people []keycloak.User) ([]boundaryExit, error) {
	ids := make([]string, len(people))
	for i, p := range people {
		ids[i] = p.UID
	}
	of, err := s.Identity.AssistantsOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	var out []boundaryExit
	for i, p := range people {
		for _, a := range of[i] {
			out = append(out, boundaryExit{Kind: "assistant", Name: a.Name, Who: []string{p.Username}, Since: &a.Since, LastUsed: a.LastUsed,
				Data: "what " + p.Username + "'s assistant reads and does in the cell, with their rights"})
		}
	}
	return out, nil
}

func exitOrder(kind string) int {
	return slices.Index([]string{"backup", "mail", "channel", "agent", "tool", "web", "service", "assistant", "support"}, kind)
}

// hostOf is the host of an address, never its path, query or user.
func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname()
}

// setExpectedHosts marks the outside names an app looks up as expected
// (E-512): they are no longer shown as new.
func (s *Server) setExpectedHosts(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if s.Lookups == nil {
		return errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	a, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Hosts []string `json:"hosts"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(req.Hosts) > 200 {
		return errorf(http.StatusBadRequest, "These are too many addresses | 200 are the most, and this would be %d. | Take out those the app no longer uses.", len(req.Hosts))
	}
	hosts := []string{}
	for _, h := range req.Hosts {
		n := outsideName(h)
		if n == "" {
			return errorf(http.StatusBadRequest, "%q is no address on the internet | It looks like api.example.com. | Check it for a typo.", h)
		}
		if !slices.Contains(hosts, n) {
			hosts = append(hosts, n)
		}
	}
	slices.Sort(hosts)
	if err := s.Lookups.SetExpectedHosts(r.Context(), a.Name, hosts, c.Username); err != nil {
		return fmt.Errorf("names marked expected: %w", err)
	}
	writeJSON(w, http.StatusOK, map[string][]string{"hosts": hosts})
	return nil
}
