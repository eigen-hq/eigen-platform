package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"reflect"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// Reach rules per app (E-545): who reaches it and where it connects, in a
// model agents translate people's words into, checked before anything is
// recorded, explained and tried by the platform, never by the model.

// ruleEnv is what rules name beyond the app: the cell's places, and the
// company network as reach network takes it.
func (s *Server) ruleEnv(ctx context.Context) (*cellv1.RuleEnv, []cell.Place, error) {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return nil, nil, err
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return nil, nil, err
	}
	places, err := s.places(ctx)
	if err != nil {
		return nil, nil, err
	}
	a, err := netip.ParseAddr(cfg.Address)
	return cell.RuleEnv(places, cellv1.NetworkOf(nodes.Items), err == nil && !oci.Public(a), cfg.Domain), places, nil
}

func (s *Server) places(ctx context.Context) ([]cell.Place, error) {
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.PlacesConfig}, &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	return cell.ReadPlaces(cm.Data)
}

// refusal is a rule refusal as the API answers it (E-519).
func refusal(app string, why *cellv1.RuleRefusal) *Error {
	status := http.StatusConflict
	switch why.Code {
	case "rule-address", "rule-path", "rule-name", "rule-limit", "rule-condition", "rule-target", "rule-effect", "rule-name-server":
		status = http.StatusBadRequest
	}
	e := &Error{Status: status, Code: why.Code, Msg: why.Msg, Detail: why.Detail}
	if app != "" {
		e.Evidence = "/v0/apps/" + app + "/rules"
	}
	for _, n := range why.Next {
		e.Next = append(e.Next, Step{Text: n.Text, Operation: n.Operation})
	}
	return e
}

// rulesFit refuses rules the cell cannot hold on the app as spec has it
// (E-545): what CheckRules refuses, groups and people the cell does not
// know, and a port limited by address on an app that may not run on the
// machine that holds the cell's address.
func (s *Server) rulesFit(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec) error {
	if len(spec.Rules) == 0 {
		return nil
	}
	env, _, err := s.ruleEnv(ctx)
	if err != nil {
		return err
	}
	if why := spec.CheckRules(env, app.Block()); why != nil {
		return refusal(app.Name, why)
	}
	// Groups and people as they are named when the rules change: a group
	// gone since keeps out its old members and holds up no other change.
	var groups, people []string
	for _, r := range spec.Rules {
		if slices.ContainsFunc(app.Spec.Rules, func(o cellv1.Rule) bool { return reflect.DeepEqual(o, r) }) {
			continue
		}
		for _, m := range slices.Concat(r.When, r.Except) {
			groups, people = append(groups, m.Groups...), append(people, m.People...)
		}
	}
	if len(groups) > 0 {
		all, err := s.Identity.ListGroups(ctx)
		if err != nil {
			return err
		}
		for _, g := range groups {
			if !slices.ContainsFunc(all, func(k keycloak.Group) bool { return k.Name == g }) {
				return &Error{Status: http.StatusConflict, Code: "rule-group", Msg: fmt.Sprintf("There is no group %q", g),
					Detail: "A rule names it; groups are the cell's departments, teams and plain groups.", Evidence: "/v0/groups",
					Next: []Step{{Text: "Name one of the cell's groups.", Operation: "listGroups"}}}
			}
		}
	}
	if len(people) > 0 {
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return err
		}
		for _, p := range people {
			if !slices.ContainsFunc(users, func(u keycloak.User) bool { return u.Username == p }) {
				return &Error{Status: http.StatusConflict, Code: "rule-person", Msg: fmt.Sprintf("Nobody in the cell is called %q", p),
					Detail: "A rule names them by their username.", Evidence: "/v0/users",
					Next: []Step{{Text: "Name a username of the cell.", Operation: "listUsers"}}}
			}
		}
	}
	if spec.SourceRules() {
		ok, err := s.serverAllows(ctx, spec)
		if err != nil {
			return err
		}
		if !ok {
			return &Error{Status: http.StatusConflict, Code: "rule-port-placement", Msg: titleOf(app) + " cannot run where its port sees who connects",
				Detail: "A port limited by address keeps each visitor's own address only on the machine that holds the cell's address, so the app runs there; its placement (site or trusted machines) rules that machine out.",
				Next:   []Step{{Text: "Let the app run on the cell's first machine.", Operation: "updateApp"}, {Text: "Or leave the port open to everyone and let the app check who connects.", Operation: "setReachRules"}}}
		}
	}
	return nil
}

// serverAllows tells whether spec may run on a machine that holds the
// cell's address: the first, the platform's (E-240).
func (s *Server) serverAllows(ctx context.Context, spec *cellv1.AppSpec) (bool, error) {
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes, client.HasLabels{"node-role.kubernetes.io/control-plane"}); err != nil {
		return false, err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return cell.Allows(spec, &n, said[n.Name]) }), nil
}

type rulesView struct {
	App    string            `json:"app"`
	Title  string            `json:"title"`
	Rules  []cellv1.Rule     `json:"rules"`
	Lines  []cellv1.RuleLine `json:"lines"`
	Order  string            `json:"order"`
	Reach  string            `json:"reach,omitempty"`
	Places []cell.Place      `json:"places"`
}

// getReachRules says an app's rules as the cell holds them, in words,
// with the addresses and steps one level deeper (E-545).
func (s *Server) getReachRules(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	env, places, err := s.ruleEnv(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.rulesView(app, &app.Spec, env, places))
	return nil
}

func (s *Server) rulesView(app *cellv1.App, spec *cellv1.AppSpec, env *cellv1.RuleEnv, places []cell.Place) rulesView {
	v := rulesView{App: app.Name, Title: titleOf(app), Rules: append([]cellv1.Rule{}, spec.Rules...), Lines: spec.ExplainRules(env), Order: cellv1.RuleOrder,
		Reach: reachOf(app), Places: []cell.Place{}}
	for _, p := range places {
		if slices.ContainsFunc(spec.Rules, func(r cellv1.Rule) bool {
			return slices.ContainsFunc(slices.Concat(r.When, r.Except), func(m cellv1.Match) bool { return slices.Contains(m.Places, p.Name) })
		}) {
			v.Places = append(v.Places, p)
		}
	}
	return v
}

// setReachRules replaces an app's rules (E-545): checked first, then a
// change like any other. An agent's rules that let in and reach nothing
// new apply themselves (E-95); anything wider waits for an admin.
func (s *Server) setReachRules(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		Rules  []cellv1.Rule `json:"rules"`
		Reason string        `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	next := app.Spec
	next.Rules = req.Rules
	if reflect.DeepEqual(next.Rules, app.Spec.Rules) || len(next.Rules) == 0 && len(app.Spec.Rules) == 0 {
		return &Error{Status: http.StatusConflict, Code: "rule-same", Msg: titleOf(app) + " has these rules already", Detail: "Nothing to change.",
			Next: []Step{{Text: "See them in words.", Operation: "getReachRules"}}}
	}
	if err := s.rulesFit(r.Context(), app, &next); err != nil {
		return err
	}
	var rules any = req.Rules
	if len(req.Rules) == 0 {
		rules = nil
	}
	patch, err := json.Marshal(map[string]any{"rules": rules})
	if err != nil {
		return err
	}
	risk := "high"
	if app.Spec.RulesNarrow(&next) {
		risk = "low"
	}
	reason := fmt.Sprintf("set who reaches %s and where it connects: %s", titleOf(app), count(len(req.Rules), "rule", "rules"))
	if len(req.Rules) == 0 {
		reason = fmt.Sprintf("take %s's reach rules away: its reach and needs decide again", titleOf(app))
	}
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(req.Reason, reason), risk: risk, pinned: true})
}

type reachCheck struct {
	// Rules are rules to try instead of the app's, before setting them.
	Rules *[]cellv1.Rule `json:"rules"`
	From  *struct {
		Address string `json:"address"`
		Country string `json:"country"`
		Person  string `json:"person"`
		Mesh    bool   `json:"mesh"`
	} `json:"from"`
	Path string `json:"path"`
	Port string `json:"port"`
	To   *struct {
		Name     string          `json:"name"`
		Address  string          `json:"address"`
		App      bool            `json:"app"`
		Port     int32           `json:"port"`
		Protocol corev1.Protocol `json:"protocol"`
	} `json:"to"`
}

type reachAnswer struct {
	cellv1.Decision
	// Ahead is what stands in front of the rules now.
	Ahead []string `json:"ahead"`
	Order string   `json:"order"`
	// Tried says whether the rules were the app's or the ones sent.
	Tried string `json:"tried"`
	// Country is the one the visitor's address is registered in, as the
	// cell's country data tells it (E-547).
	Country string `json:"country,omitempty"`
}

// checkReach answers whether a visitor gets in, or the app gets out, under
// the app's rules or rules to try, and names the rule that decides (E-545):
// how an agent proves its translation of a person's words before it sets
// them.
func (s *Server) checkReach(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var q reachCheck
	if err := readJSON(r, &q); err != nil {
		return err
	}
	ask := &Error{Status: http.StatusBadRequest, Code: "check-what", Msg: "Say who asks, or where the app connects",
		Detail: "from (an address, a country, or the mesh, and the person if it matters) with a path or a port, or to (an address or the cell's apps, with a port)."}
	if (q.From == nil) == (q.To == nil) {
		return ask
	}
	spec := app.Spec
	tried := "the app's rules"
	if q.Rules != nil {
		spec.Rules, tried = *q.Rules, "the rules sent, not set"
		if err := s.rulesFit(ctx, app, &spec); err != nil {
			return err
		}
	}
	env, _, err := s.ruleEnv(ctx)
	if err != nil {
		return err
	}
	a := reachAnswer{Order: cellv1.RuleOrder, Tried: tried, Ahead: []string{}}
	switch {
	case q.From != nil && q.To == nil:
		v := cellv1.Visitor{Mesh: q.From.Mesh, Person: q.From.Person}
		if q.From.Address != "" {
			addr, err := netip.ParseAddr(q.From.Address)
			if err != nil {
				return &Error{Status: http.StatusBadRequest, Code: "check-address", Msg: "That is no address", Detail: fmt.Sprintf("%q: give one such as 203.0.113.7.", q.From.Address)}
			}
			v.Addr = addr.Unmap()
			v.Cell = slices.ContainsFunc(cellv1.CellRanges, func(p netip.Prefix) bool { return p.Contains(v.Addr) })
		} else if !q.From.Mesh && q.From.Country == "" {
			return ask
		}
		switch c := strings.ToUpper(q.From.Country); {
		case c != "":
			if !cellv1.CountryCode(c) {
				return &Error{Status: http.StatusBadRequest, Code: "check-country", Msg: "That is no country's code", Detail: fmt.Sprintf("%q: give its two letters, such as DE or US.", q.From.Country)}
			}
			v.Country = c
		case v.Addr.IsValid() && !v.Cell && spec.NamesCountries():
			// Only where a rule names a country: the data loads on first use.
			if v.Country, err = s.country(ctx, v.Addr); err != nil {
				return &Error{Status: http.StatusServiceUnavailable, Code: "geo-data", Msg: "The cell cannot tell where the address is",
					Detail: "Its country data did not load: " + err.Error(), Next: []Step{{Text: "Name the visitor's country in from.country, or try again in a minute."}}}
			}
			a.Country = cmp.Or(v.Country, "unknown")
		}
		if v.Person != "" {
			if v.Groups, err = s.personGroups(ctx, v.Person); err != nil {
				return err
			}
		}
		if q.Port != "" && !slices.ContainsFunc(app.Spec.Access.Ports, func(p cellv1.Port) bool { return p.Name == q.Port }) {
			return &Error{Status: http.StatusNotFound, Code: "check-port", Msg: titleOf(app) + " has no port " + q.Port, Detail: "Name one of its ports, or a path of its web address."}
		}
		path := cmp.Or(q.Path, "/")
		if q.Port != "" {
			path = ""
		}
		a.Decision = spec.EvalIn(env, v, path, q.Port)
		a.Ahead, err = s.ahead(ctx, app, path, q.Port)
		if err != nil {
			return err
		}
	case q.To != nil && q.From == nil:
		d := cellv1.Destination{App: q.To.App, Port: cmp.Or(q.To.Port, 443), Protocol: q.To.Protocol}
		if n := strings.TrimSuffix(strings.ToLower(q.To.Name), "."); n != "" {
			if !cellv1.ServerName(n) || strings.HasPrefix(n, "*.") {
				return &Error{Status: http.StatusBadRequest, Code: "check-name", Msg: "That is no server's name", Detail: fmt.Sprintf("%q: give one such as api.example.com.", q.To.Name)}
			}
			d.Name = n
		} else if !d.App {
			addr, err := netip.ParseAddr(q.To.Address)
			if err != nil {
				return &Error{Status: http.StatusBadRequest, Code: "check-address", Msg: "That is no address", Detail: fmt.Sprintf("%q: give one such as 203.0.113.7, or app true for the cell's other apps.", q.To.Address)}
			}
			d.Addr = addr.Unmap()
			if slices.ContainsFunc(cellv1.CellRanges, func(p netip.Prefix) bool { return p.Contains(d.Addr) }) {
				return &Error{Status: http.StatusBadRequest, Code: "check-cell", Msg: "That is inside the cell",
					Detail: "The cell's services an app needs are no destination: no rule touches them."}
			}
		}
		a.Decision = spec.EvalOut(env, d)
		if app.CutOff() {
			a.Ahead = append(a.Ahead, "the app is cut off for a malicious package: it reaches nothing outside the cell until an admin puts it back")
		}
	default:
		return ask
	}
	writeJSON(w, http.StatusOK, a)
	return nil
}

// personGroups are a person's groups and the departments of their teams.
func (s *Server) personGroups(ctx context.Context, name string) ([]string, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
	if i < 0 {
		return nil, &Error{Status: http.StatusNotFound, Code: "check-person", Msg: fmt.Sprintf("Nobody in the cell is called %q", name),
			Detail: "Name them by their username.", Next: []Step{{Text: "See the cell's people.", Operation: "listUsers"}}}
	}
	groups := slices.Clone(users[i].Groups)
	all, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	for _, g := range all {
		if g.Parent != "" && slices.Contains(groups, g.Name) {
			groups = append(groups, g.Parent)
		}
	}
	slices.Sort(groups)
	return slices.Compact(groups), nil
}

// ahead is what stands in front of an app's rules now (E-545): an answer
// "allow" proves no more than the rules.
func (s *Server) ahead(ctx context.Context, app *cellv1.App, path, port string) ([]string, error) {
	out := []string{}
	if app.CutOff() {
		out = append(out, "the app is cut off for a malicious package: nobody reaches it until an admin puts it back")
	}
	if app.Spec.Guarded() && port == "" {
		out = append(out, "until an admin marks its setup done, only the cell's admins open it")
	}
	if port == "" {
		var cm corev1.ConfigMap
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.UnderAttackConfig}, &cm); client.IgnoreNotFound(err) != nil {
			return nil, err
		}
		if at, on := cell.UnderAttackOf(cm.Data, app.Name, s.now()); on && at.Checks(path) {
			out = append(out, "it is under attack: every browser passes the visitor check first")
		}
		for _, l := range app.Spec.Access.Limits {
			if cell.Below(path, l.Path) {
				out = append(out, fmt.Sprintf("its limit on %s holds for each visitor (setRouteLimits)", l.Path))
			}
		}
		out = append(out, "an address the cell's detection caught is refused for 4 hours whatever the rules say (listBans)")
	}
	return out, nil
}

type placeView struct {
	cell.Place
	// UsedBy are the apps whose rules name the place.
	UsedBy []string `json:"usedBy"`
}

// listPlaces lists the cell's places with the apps whose rules name them.
func (s *Server) listPlaces(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	places, err := s.places(r.Context())
	if err != nil {
		return err
	}
	used, err := s.placeUsers(r.Context())
	if err != nil {
		return err
	}
	out := []placeView{}
	for _, p := range places {
		out = append(out, placeView{Place: p, UsedBy: append([]string{}, used[p.Name]...)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"places": out})
	return nil
}

// placeUsers maps each place to the apps whose rules name it.
func (s *Server) placeUsers(ctx context.Context) (map[string][]string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, a := range apps.Items {
		for _, r := range a.Spec.Rules {
			for _, m := range slices.Concat(r.When, r.Except) {
				for _, p := range m.Places {
					if !slices.Contains(out[p], a.Name) {
						out[p] = append(out[p], a.Name)
					}
				}
			}
		}
	}
	return out, nil
}

type placeRequest struct {
	Addresses []string `json:"addresses"`
	Why       string   `json:"why"`
}

type placeProposal struct {
	Name string `json:"name"`
	placeRequest
}

func placeFits(name string, q placeRequest) error {
	if name == "" || len(name) > 63 || strings.ContainsFunc(name, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune(" .-_&", c)
	}) {
		return &Error{Status: http.StatusBadRequest, Code: "place-name", Msg: "Name the place in words",
			Detail: fmt.Sprintf("%q: up to 63 letters, digits, spaces and . - _ &, such as Office Berlin.", name)}
	}
	if len(q.Addresses) == 0 || len(q.Addresses) > 64 {
		return &Error{Status: http.StatusBadRequest, Code: "place-addresses", Msg: "A place holds 1 to 64 addresses or ranges",
			Detail: "Give the office's or partner's addresses, such as 203.0.113.7 or 203.0.113.0/28, IPv6 alike."}
	}
	for _, a := range q.Addresses {
		p, err := cellv1.ParseRange(a)
		switch {
		case err != nil:
			return &Error{Status: http.StatusBadRequest, Code: "place-addresses", Msg: "That is no address or range", Detail: fmt.Sprintf("%q: %v.", a, err)}
		case slices.ContainsFunc(cellv1.CellRanges, func(c netip.Prefix) bool { return c.Overlaps(p) }):
			return &Error{Status: http.StatusBadRequest, Code: "place-addresses", Msg: "That is the cell's own network",
				Detail: fmt.Sprintf("%s lies in the cell's own networks, which every rule lets in.", a)}
		}
	}
	return nil
}

// setPlace makes or changes one of the cell's places (E-545), an admin's
// setting: every app whose rules name it follows. An agent's call proposes
// it (E-202). A change that would make an app's rules fail is refused.
func (s *Server) setPlace(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	name := r.PathValue("place")
	var q placeRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := placeFits(name, q); err != nil {
		return err
	}
	if c != nil && c.Role == RoleAgent {
		raw, err := json.Marshal(placeProposal{Name: name, placeRequest: q})
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "setPlace", raw, nil)
	}
	places, err := s.places(ctx)
	if err != nil {
		return err
	}
	place := cell.Place{Name: name, Addresses: q.Addresses, Why: q.Why}
	was := slices.IndexFunc(places, func(p cell.Place) bool { return p.Name == name })
	if was >= 0 {
		places[was] = place
	} else {
		places = append(places, place)
	}
	if err := s.placesHold(ctx, places, name); err != nil {
		return err
	}
	if err := s.writePlaces(ctx, places); err != nil {
		return err
	}
	actionDetail(ctx, fmt.Sprintf("place %s: %s", name, strings.Join(q.Addresses, ", ")))
	writeJSON(w, http.StatusOK, place)
	return nil
}

// placesHold refuses places under which an app's rules would fail.
func (s *Server) placesHold(ctx context.Context, places []cell.Place, name string) error {
	users, err := s.placeUsers(ctx)
	if err != nil {
		return err
	}
	if len(users[name]) == 0 {
		return nil
	}
	env, _, err := s.ruleEnv(ctx)
	if err != nil {
		return err
	}
	env.Places = cell.PlaceRanges(places)
	for _, n := range users[name] {
		app, err := s.app(ctx, n)
		if err != nil {
			return err
		}
		if why := app.Spec.CheckRules(env, app.Block()); why != nil {
			e := refusal(app.Name, why)
			e.Code, e.Msg = "place-breaks-rules", fmt.Sprintf("Changed so, %s breaks the rules of %s: %s", name, titleOf(app), why.Msg)
			return e
		}
	}
	return nil
}

func (s *Server) writePlaces(ctx context.Context, places []cell.Place) error {
	data, err := cell.PlacesData(places)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = cell.SystemNamespace, cell.PlacesConfig
	return s.Kube.Patch(ctx, cm, client.RawPatch("application/merge-patch+json", raw))
}

// removePlace takes a place away, once no app's rules name it.
func (s *Server) removePlace(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	name := r.PathValue("place")
	places, err := s.places(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(places, func(p cell.Place) bool { return p.Name == name })
	if i < 0 {
		return &Error{Status: http.StatusNotFound, Code: "place-none", Msg: fmt.Sprintf("There is no place %q", name), Next: []Step{{Text: "See the places.", Operation: "listPlaces"}}}
	}
	users, err := s.placeUsers(ctx)
	if err != nil {
		return err
	}
	if len(users[name]) > 0 {
		return &Error{Status: http.StatusConflict, Code: "place-in-use", Msg: fmt.Sprintf("%s is named by the rules of %s", name, strings.Join(users[name], ", ")),
			Detail: "A rule without its place would let in, or keep out, nobody: change those rules first.",
			Next:   []Step{{Text: "Change the apps' rules.", Operation: "setReachRules"}}}
	}
	if err := s.writePlaces(ctx, slices.Delete(places, i, i+1)); err != nil {
		return err
	}
	actionDetail(ctx, "place "+name+" removed")
	writeJSON(w, http.StatusOK, map[string]string{"says": name + " is gone"})
	return nil
}

func placeApproval(_ *Server, r *http.Request, values []byte) (*http.Request, error) {
	var q placeProposal
	if err := json.Unmarshal(values, &q); err != nil {
		return nil, fmt.Errorf("proposed place: %w", err)
	}
	r.SetPathValue("place", q.Name)
	body, err := json.Marshal(q.placeRequest)
	if err != nil {
		return nil, err
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return r, nil
}

func placeDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var p cell.Place
	if err := json.Unmarshal(answer, &p); err != nil {
		return "", err
	}
	return fmt.Sprintf("the place %s holds %s; the apps whose rules name it follow", p.Name, strings.Join(p.Addresses, ", ")), nil
}
