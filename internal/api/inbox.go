package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// inboxLater is the ConfigMap in cell-system that keeps, per person and
// item, until when they put it off (E-532): key <account id>.<item id with
// _ for :>, value an RFC 3339 time. It ships without data.
const inboxLater = "cell-inbox-later"

// maxLater is how far ahead a person puts an item off: the key then goes by
// itself at their next one.
const maxLater = 30 * 24 * time.Hour

// inboxRef names an operation and its path parameters.
type inboxRef struct {
	Operation string            `json:"operation"`
	Params    map[string]string `json:"params,omitempty"`
}

// inboxAction is one answer to an item: the call, its body as far as the
// platform knows it, and the fields the person still gives.
type inboxAction struct {
	Answer string `json:"answer"`
	Label  string `json:"label" said:"platform,Ours"`
	inboxRef
	Body  map[string]any `json:"body,omitempty"`
	Input []string       `json:"input,omitempty"`

	// Ours says that the platform wrote the label, not an app.
	Ours bool `json:"-"`
}

type inboxBy struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// inboxItem is one thing that waits for a person (E-532).
type inboxItem struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title" said:"platform,Ours"`
	// Means is what a yes takes for good, or what it leaves behind, in the
	// platform's own words (E-1035); Why is what whoever asks says.
	Means string `json:"means,omitempty" said:"platform"`
	Why   string `json:"why,omitempty" said:"mixed"`
	// Does are the steps of what waits, when it takes several: nobody says
	// yes to a list they have not seen.
	Does []inboxStep `json:"does,omitempty"`
	// Text is all an app shows before the yes, word for word, such as the
	// mail that goes out (E-1205); its first line is the title.
	Text string `json:"text,omitempty"`
	// With are the values of a call of the platform that the title does not
	// name (E-1283).
	With []callValue `json:"with,omitempty"`
	App  string      `json:"app,omitempty"`
	// AppTitle, UID, Priority, Due and URL are those of what waits in an app
	// (E-1210): UID is the app's own name for it, URL its page there.
	// InApp says that a yes does something inside App and nowhere else (E-1216).
	InApp    bool       `json:"inApp,omitempty"`
	AppTitle string     `json:"appTitle,omitempty"`
	UID      string     `json:"uid,omitempty"`
	Priority int        `json:"priority,omitempty"`
	Due      *time.Time `json:"due,omitempty"`
	URL      string     `json:"url,omitempty"`
	// Task is the task it came up in.
	Task    string        `json:"task,omitempty"`
	By      inboxBy       `json:"by"`
	At      time.Time     `json:"at"`
	Open    *inboxRef     `json:"open,omitempty"`
	Actions []inboxAction `json:"actions"`
	Later   *time.Time    `json:"later,omitempty"`

	// Ours says that the platform wrote the title: it is no name of an app
	// and not what an agent or a person wrote.
	Ours bool `json:"-"`
	// asked is the turn in which its agent asks for the yes once more.
	asked string
	// deploy is the deploy a change belongs to.
	deploy string
}

// inboxStep is one thing a yes does: what, what follows from it for good, and
// all the app shows about it.
type inboxStep struct {
	Says  string `json:"says" said:"platform"`
	Means string `json:"means,omitempty" said:"platform"`
	Text  string `json:"text,omitempty"`
	// With are the values of a call of the platform that Says does not name.
	With []callValue `json:"with,omitempty"`
}

type inboxView struct {
	Count int `json:"count"`
	// Apps is how many of them wait in each app: who reads a long list
	// miscounts, an AI most of all.
	Apps  []waitCount `json:"apps,omitempty"`
	Items []inboxItem `json:"items"`
	Later []inboxItem `json:"later"`
	// Unreached are the apps that did not say what waits in them.
	Unreached []quietApp `json:"unreached"`
	// silent are those and the ones they do not read of: any may still have
	// what they knew of (still).
	silent []quietApp
}

type waitCount struct {
	App   string `json:"app"`
	Title string `json:"title"`
	Count int    `json:"count"`
}

func (v *inboxView) tally() {
	v.Count, v.Apps = len(v.Items), nil
	for _, it := range v.Items {
		if it.Kind != "app" {
			continue
		}
		i := slices.IndexFunc(v.Apps, func(a waitCount) bool { return a.App == it.App })
		if i < 0 {
			i, v.Apps = len(v.Apps), append(v.Apps, waitCount{App: it.App, Title: it.AppTitle})
		}
		v.Apps[i].Count++
	}
}

func (s *Server) listInbox(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.inbox(r.Context(), c)
	if err != nil {
		return err
	}
	if item := r.URL.Query().Get("item"); item != "" {
		other := func(it inboxItem) bool { return it.ID != item }
		v.Items, v.Later = slices.DeleteFunc(v.Items, other), slices.DeleteFunc(v.Later, other)
		if len(v.Items)+len(v.Later) == 0 {
			return notWaiting(item)
		}
		v.tally()
	}
	s.sees(r.Context(), c, v)
	writeJSON(w, http.StatusOK, v)
	return nil
}

func notWaiting(item string) error {
	return errorf(http.StatusNotFound, "This does not wait for you any more | Someone took care of it, or it settled itself. | Load the page again. | raw: %q; listInbox names what waits", item)
}

// inbox is what waits for c: a person's own, an agent's that of the person
// its task works for, as the role the task ran under, with their snoozes.
// An operator's task works for nobody, so nothing waits for its agent.
func (s *Server) inbox(ctx context.Context, c *Caller) (inboxView, error) {
	out := inboxView{Items: []inboxItem{}, Later: []inboxItem{}, Unreached: []quietApp{}}
	who := c
	if task := taskOf(ctx); c.Role == RoleAgent {
		switch {
		case task.Requester.Kind == "Human":
			var err error
			if who, err = s.asker(ctx, task); err != nil {
				return out, err
			}
		case task.Kind == cellv1.TaskRound:
			// It looks after what waits for the cell's admins (E-891).
			who = &Caller{Role: RoleAdmin}
		default:
			return out, nil
		}
	}
	var items []inboxItem
	var later *corev1.ConfigMap
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) { items, out.silent, err = s.waiting(ctx, c, who); return },
		func(ctx context.Context) (err error) { later, err = s.systemConfig(ctx, inboxLater); return },
	); err != nil {
		return out, err
	}
	out.Unreached = slices.DeleteFunc(slices.Clone(out.silent), func(a quietApp) bool { return a.untold })
	now := s.now()
	for _, it := range items {
		if until, err := time.Parse(time.RFC3339, laterOf(later, who.ID, it.ID)); err == nil && until.After(now) {
			it.Later = &until
			out.Later = append(out.Later, it)
			continue
		}
		out.Items = append(out.Items, it)
	}
	out.tally()
	return out, nil
}

func laterKey(person, item string) string {
	return person + "." + strings.ReplaceAll(item, ":", "_")
}

func laterOf(cm *corev1.ConfigMap, person, item string) string {
	if person == "" || cm == nil {
		return ""
	}
	return cm.Data[laterKey(person, item)]
}

// waiting are the items who must decide or do, as c may read them, and the
// apps that did not say: a model reads what staff wrote only for an admin who
// talks to it, never another task's private conversation, and an agent in a
// task about one app only that app's.
func (s *Server) waiting(ctx context.Context, c, who *Caller) ([]inboxItem, []quietApp, error) {
	model := c.Role == RoleAgent || c.Via != ""
	hides, err := s.hidesWords(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	offered, err := s.offeredTo(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	type from func(context.Context, func(inboxItem)) error
	sources := []from{func(ctx context.Context, add func(inboxItem)) error { return s.waitingChanges(ctx, who, add) }}
	if who.Role == RoleAdmin {
		sources = append(sources,
			func(ctx context.Context, add func(inboxItem)) error { return s.waitingRequests(ctx, hides, add) },
			func(ctx context.Context, add func(inboxItem)) error { return s.waitingInTasks(ctx, c, who, add) },
			s.waitingAlerts, s.waitingHolds, s.waitingMail, s.waitingSends, s.waitingArrivals, s.waitingAttacks, s.waitingBudget, s.waitingBreaches,
			func(ctx context.Context, add func(inboxItem)) error { return s.waitingAI(ctx, who, add) })
	}
	// What waits for this one person: what others ask them, and what their
	// apps list. An agent the platform set to work reads neither for them.
	quiet := []quietApp{}
	if who.ID != "" && who.Support == "" && (c.Role != RoleAgent || !hides) {
		sources = append(sources,
			func(ctx context.Context, add func(inboxItem)) error { return s.askedOf(ctx, who, add) },
			func(ctx context.Context, add func(inboxItem)) (err error) {
				var items []inboxItem
				items, quiet, err = s.waitsInApps(ctx, whom{ID: who.ID, Username: who.Username, Groups: who.Groups, Token: who.Token}, taskOf(ctx).only())
				for _, it := range items {
					add(it)
				}
				return err
			})
	}
	var mu sync.Mutex
	var out []inboxItem
	add := func(it inboxItem) {
		if app := taskOf(ctx).only(); c.Role == RoleAgent && app != "" && it.App != app {
			return
		}
		if model && it.Why != "" && it.Kind != "app" { // an app says how it is now
			it.Why = saidThen(it.Why, it.At)
		}
		it.Actions = slices.DeleteFunc(slices.Clone(it.Actions), func(a inboxAction) bool { return !offered(a.Operation) })
		if it.Open != nil && !offered(it.Open.Operation) {
			it.Open = nil
		}
		mu.Lock()
		defer mu.Unlock()
		out = append(out, it)
	}
	reads := make([]func(context.Context) error, len(sources))
	for i, read := range sources {
		reads[i] = func(ctx context.Context) error { return read(ctx, add) }
	}
	if err := sideBySide(ctx, reads...); err != nil {
		return nil, nil, err
	}
	slices.SortFunc(out, func(a, b inboxItem) int {
		return cmp.Or(a.when()-b.when(), b.At.Compare(a.At), strings.Compare(a.ID, b.ID))
	})
	return out, quiet, nil
}

// when is whether an item comes first, as what is urgent does, among the
// usual or last: within each the newest is first.
func (it *inboxItem) when() int {
	switch {
	case it.Kind == "alert", it.Kind == "attack", it.Kind == "breach", it.Priority == 1:
		return 0
	case it.Priority > usualPriority:
		return 2
	}
	return 1
}

// saidThen gives a model an agent's or a person's reason as words of their
// day (E-844): the thing asked for may still be right while the state it
// names is over, and a bare sentence reads like news.
func saidThen(why string, at time.Time) string {
	return "Written on " + at.UTC().Format(time.DateOnly) + ", how things were then: “" + why + "”"
}

// offeredTo tells which calls c may make: a model every operation the
// contract does not close, with callOperation where it is no tool of its own
// (E-710), an app acting for a person those its manifest names (E-445).
func (s *Server) offeredTo(ctx context.Context, c *Caller) (func(id string) bool, error) {
	if c.Role != RoleAgent && c.Via == "" {
		return func(string) bool { return true }, nil
	}
	ops, err := operations()
	if err != nil {
		return nil, err
	}
	var named []string
	if c.Via == ViaApp {
		app, err := s.app(ctx, c.App)
		if err != nil {
			return nil, err
		}
		named = app.Spec.Access.PlatformAPI
	}
	may := map[string]bool{}
	for _, o := range ops {
		if c.Via == ViaApp {
			may[o.ID] = forApps(o) && slices.Contains(named, o.ID)
		} else {
			may[o.ID] = o.Closed == ""
		}
	}
	return func(id string) bool { return may[id] }, nil
}

func byOf(r cellv1.Requester) inboxBy {
	switch r.Kind {
	case "Human":
		return inboxBy{Kind: "person", Name: r.Name}
	case "Agent":
		return inboxBy{Kind: "agent", Name: r.Name}
	}
	return inboxBy{Kind: "operator", Name: "Operator"}
}

func ref(op string, kv ...string) inboxRef {
	r := inboxRef{Operation: op, Params: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		r.Params[kv[i]] = kv[i+1]
	}
	return r
}

func refp(op string, kv ...string) *inboxRef {
	r := ref(op, kv...)
	return &r
}

func act(answer, label string, r inboxRef, body map[string]any, input ...string) inboxAction {
	return inboxAction{Answer: answer, Label: label, inboxRef: r, Body: body, Input: input, Ours: true}
}

// waitingChanges are the changes who decides that wait for a decision.
func (s *Server) waitingChanges(ctx context.Context, who *Caller, add func(inboxItem)) error {
	var list cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	byName := map[string]*cellv1.App{}
	for i := range apps.Items {
		byName[apps.Items[i].Name] = &apps.Items[i]
	}
	mine, _, err := s.decider(ctx, who)
	if err != nil {
		return err
	}
	for i := range list.Items {
		cr := &list.Items[i]
		a := byName[cr.Spec.App]
		if cr.Status.Phase != cellv1.RunWaitingForApproval || cr.Spec.Approval.Decision != "" || !mine(cr, a) {
			continue
		}
		name, title := ref("", "name", cr.Name), ""
		if a != nil {
			title = toldApart(who, a, apps.Items)
		}
		means := ""
		if goes, err := s.removal(ctx, who, cr, a); err != nil {
			return err
		} else if goes != nil {
			means = goes.line()
		}
		add(inboxItem{ID: "change:" + cr.Name, asked: cr.Annotations[askedAgainAnnotation], deploy: cr.Labels[cellv1.LabelDeploy], Kind: "change", Task: cr.Spec.Task, Title: changeTitle(cr, title), Ours: true, Means: means, Why: cr.Spec.Reason, App: cr.Spec.App,
			By: byOf(cr.Spec.Requester), At: cr.CreationTimestamp.UTC(), Open: refp("getChange", "name", cr.Name),
			Actions: []inboxAction{
				act("yes", "Approve", with(name, "approveChange"), map[string]any{"revision": revisionOf(a)}),
				act("no", "Decline", with(name, "rejectChange"), nil),
			}})
	}
	return nil
}

func with(r inboxRef, op string) inboxRef {
	r.Operation = op
	return r
}

// changeTitle is a change in plain words, as the console says it; title is what
// its app is called (toldApart), "" for one that is not there.
func changeTitle(cr *cellv1.ChangeRequest, title string) string {
	title = cmp.Or(title, cr.Spec.App)
	if cr.Labels[cell.LabelNewRights] != "" {
		return "Let " + title + " do more since its update"
	}
	switch cr.Spec.Action {
	case "install":
		return "Install " + title
	case "remove":
		if cr.Spec.DeleteData {
			return "Remove " + title + " and delete its data"
		}
		return "Remove " + title + ", keep its data"
	case "restore":
		if strings.HasSuffix(cr.Spec.Path, "/") {
			return "Restore a folder of " + title + " from a backup"
		} else if cr.Spec.Path != "" {
			return "Restore a file of " + title + " from a backup"
		}
		return "Restore " + title + " from a backup"
	case "restart":
		return "Restart " + title
	case "password":
		return "Make a new admin password for " + title
	case "isolate":
		return "Cut " + title + " off from the network"
	case "reconnect":
		return "Put " + title + " back on the network"
	case "command":
		return commandTitle(title, cr.Spec.Command)
	case "direct":
		return directTitle(title, cr.Spec.Direct)
	}
	var p map[string]any
	if cr.Spec.Patch == nil || json.Unmarshal(cr.Spec.Patch.Raw, &p) != nil {
		return "Change the settings of " + title
	}
	// A version comes with the digest it was fixed to and the machines its
	// image runs on (E-417).
	delete(p, "digests")
	delete(p, "architectures")
	access, _ := p["access"].(map[string]any)
	needs, _ := p["needs"].(map[string]any)
	only := func(m map[string]any, keys ...string) bool {
		for k := range m {
			if !slices.Contains(keys, k) {
				return false
			}
		}
		return len(p) == 1 && len(m) > 0
	}
	version, _ := p["version"].(string)
	reach, _ := access["reach"].(string)
	second, isSecond := p["secondCopy"].(bool)
	switch {
	case version != "" && (len(p) == 1 || cr.Labels[cell.LabelUpdateForm] != ""):
		return "Update " + title + " to " + version
	case len(p) == 1 && memoryTo(p["source"]) != "":
		return "Give " + title + " " + memoryTo(p["source"]) + " of memory"
	case only(access, "groups"):
		return "Change who can open " + title
	case reach == "anyone" && only(access, "reach", "groups"):
		return "Open " + title + " to anyone who reaches the cell"
	case reach == "network" && only(access, "reach", "groups"):
		return "Open " + title + " only from the company's network"
	case reach != "" && only(access, "reach", "groups"):
		return "Open " + title + " only to people signed in to the cell"
	case only(access, "ports"):
		return "Change the ports of " + title
	case only(access, "appTools"):
		return "Change which apps " + title + " uses for people"
	case only(needs, "volumes", "database"):
		return "Give " + title + " more room"
	case only(needs, "outbound") && onlyAddress(needs["outbound"]) != "":
		return "Let " + title + " reach " + onlyAddress(needs["outbound"])
	case only(needs, "outbound"):
		return "Change what " + title + " reaches outside the cell"
	case only(access, "limits"):
		return "Change what one visitor may do on " + title
	case only(needs, "bandwidth"):
		return "Change what " + title + " sends out at most"
	case isSecond && len(p) == 1 && second:
		return "Keep a second copy of the data of " + title
	case isSecond && len(p) == 1:
		return "Drop the second copy of the data of " + title
	}
	return "Change the settings of " + title
}

// onlyAddress is the device a patch lets an app reach; "" when it names
// none or several.
func onlyAddress(outbound any) string {
	l, _ := outbound.([]any)
	if len(l) != 1 {
		return ""
	}
	m, _ := l[0].(map[string]any)
	at, _ := m["address"].(string)
	if purpose, _ := m["purpose"].(string); at != "" && purpose != "" {
		return purpose + " (" + at + ")"
	}
	return at
}

// memoryTo is the one memory limit a patch of an app's source sets, as
// people say it ("1 GB"); "" when it sets several, none or anything else.
func memoryTo(source any) string {
	limits := memoryLimits(source)
	if len(limits) == 0 {
		return ""
	}
	return memorySays(limits[0].value)
}

// memoryLimit is a memory limit in an app's source and where it stands.
type memoryLimit struct {
	path  []string
	value string
}

// memoryLimits are the memory limits a patch of an app's source sets, all to
// the same; none when they differ or it sets anything else.
func memoryLimits(source any) []memoryLimit {
	var found []memoryLimit
	other := false
	var walk func(v any, path []string)
	walk = func(v any, path []string) {
		if m, ok := v.(map[string]any); ok {
			for k, x := range m {
				walk(x, append(slices.Clone(path), k))
			}
			return
		}
		s, _ := v.(string)
		switch n := len(path); {
		case n < 3 || path[n-1] != "memory" || path[n-3] != "resources" || path[n-2] != "limits" && path[n-2] != "requests":
			other = true
		case path[n-2] == "limits":
			other = other || len(found) > 0 && found[0].value != s
			found = append(found, memoryLimit{path, s})
		}
	}
	walk(source, nil)
	if other {
		return nil
	}
	return found
}

// memorySays is an amount of memory as people say it: "1Gi" is "1 GB".
func memorySays(v string) string {
	if n, ok := strings.CutSuffix(strings.TrimSuffix(v, "i"), "G"); ok {
		return n + " GB"
	}
	if n, ok := strings.CutSuffix(strings.TrimSuffix(v, "i"), "M"); ok {
		return n + " MB"
	}
	return ""
}

// waitingRequests are what staff asked for that waits for an admin (E-496).
func (s *Server) waitingRequests(ctx context.Context, hides bool, add func(inboxItem)) error {
	n, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range n.reqs {
		q := &n.reqs[i]
		if seen[q.Name] {
			continue
		}
		g := n.group(q)
		for _, o := range g {
			seen[o.Name] = true
		}
		first := g[0]
		if !first.Open() || stateOf(g) == cellv1.RequestQuestion {
			continue
		}
		busy := false
		for _, o := range g {
			if o.Open() && o.Status.Task != "" && o.Status.Found == nil && !busy {
				if busy, err = s.prepares(ctx, o.Status.Task); err != nil {
					return err
				}
			}
		}
		if busy {
			continue
		}
		title, why := n.title(first), first.Spec.What
		if hides {
			title, why = n.titled(first, "An app"), ""
		}
		if len(g) > 1 {
			why = strconv.Itoa(len(g)) + " people ask for it"
		}
		id := ref("", "id", first.Name)
		add(inboxItem{ID: "request:" + first.Name, Kind: "request", Title: title, Ours: titledByUs(first), Why: why, App: first.Status.App,
			By: inboxBy{Kind: "person", Name: first.Spec.Person.Name}, At: first.CreationTimestamp.UTC(), Open: refp("getRequest", "id", first.Name),
			Actions: []inboxAction{
				act("yes", "Yes", with(id, "decideRequest"), map[string]any{"outcome": "yes"}, "revision"),
				act("no", "No", with(id, "decideRequest"), map[string]any{"outcome": "no"}),
			}})
	}
	return nil
}

// askedOf are the questions others have about what who asked for (E-494).
func (s *Server) askedOf(ctx context.Context, who *Caller, add func(inboxItem)) error {
	n, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	for i := range n.reqs {
		q := &n.reqs[i]
		if q.Spec.Person.ID != who.ID || q.Status.State != cellv1.RequestQuestion {
			continue
		}
		for _, m := range slices.Backward(q.Status.Messages) {
			if !m.Admin {
				continue
			}
			id := ref("", "id", q.Name)
			add(inboxItem{ID: "asked:" + q.Name + ":" + strconv.FormatInt(m.At.Unix(), 10), Kind: "question", Title: begin(m.Text, 200), Why: "About what you asked for: " + n.title(q), App: q.Status.App,
				By: inboxBy{Kind: "person", Name: m.By}, At: m.At.UTC(), Open: refp("getMyRequest", "id", q.Name),
				Actions: []inboxAction{act("reply", "Reply", with(id, "answerMyRequest"), nil, "text")}})
			break
		}
	}
	return nil
}

// proposalTitles say what an agent's proposal (E-202) would set.
var proposalTitles = map[string]string{
	"setBackupTarget": "Set the backup target", "setMail": "Set the mail server", "setMailDomain": "Move the mail domain", "setLeave": "Set when someone leaves",
	"setDNSZone": "Let the cell set its DNS records", "setDNSRecords": "Change DNS records",
	"setModels": "Set the model provider", "setCellModel": "Run a model in the cell", "callMCPTool": "Call a tool outside the cell",
	"createDeploy": "Prepare an app to install", "grantSupport": "Let support in for a while", "runPlan": "Carry out a plan",
	"setProtection": "Change how the cell protects itself", "setSenderLimit": "Give a mail sender a limit of its own",
}

// proposalSays puts what an agent's proposal does into its item: a plan of
// one step is that step, one of several names the first and lists them all.
func (it *inboxItem) proposalSays(p *cellv1.TaskProposal) {
	var plan struct {
		Steps []inboxStep `json:"steps"`
	}
	if p.Operation == "runPlan" {
		_ = json.Unmarshal([]byte(p.Values), &plan)
		if app := appOfSteps(p.Values); app != "" {
			it.App, it.InApp = app, true
		}
	}
	for i := range plan.Steps {
		st := &plan.Steps[i]
		st.Says, st.Text, _ = strings.Cut(st.Says, "\n\n")
		st.Says = strings.ReplaceAll(st.Says, "`", "")
	}
	switch n := len(plan.Steps); {
	case n == 0 || plan.Steps[0].Says == "":
		it.Title = cmp.Or(proposalTitles[p.Operation], p.Operation)
	case n == 1:
		st := plan.Steps[0]
		it.Title, it.Means, it.Text, it.With = begin(st.Says, 200), st.Means, st.Text, st.With
	default:
		it.Title, it.Does = begin(plan.Steps[0].Says, 160)+", and "+count(n-1, "more step", "more steps"), plan.Steps
	}
}

// appOfSteps is the app all of a plan's steps act in, "" when one acts
// elsewhere.
func appOfSteps(values string) (app string) {
	var p plan
	_ = json.Unmarshal([]byte(values), &p)
	for i := range p.Steps {
		in, inside := strings.CutPrefix(p.Steps[i].on(nil)[0], "app/")
		if !inside || app != "" && in != app {
			return ""
		}
		app = in
	}
	return app
}

// waitingInTasks are what agents' tasks wait for: a question, a proposal,
// a right, a to-do. A child task's question is its parent agent's to
// answer, and a private task's are its requester's alone (E-236).
func (s *Server) waitingInTasks(ctx context.Context, c, who *Caller, add func(inboxItem)) error {
	var list cellv1.TaskList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	for i := range list.Items {
		t := &list.Items[i]
		if t.IsPrivate() && (c.Role == RoleAgent || onlyRequester(ctx, who, t) != nil) || c.Role == RoleAgent && !agentSees(ctx, c, t) {
			continue
		}
		s.taskWaits(t, add)
	}
	return nil
}

// taskWaits are what task t waits for.
func (s *Server) taskWaits(t *cellv1.Task, add func(inboxItem)) {
	agent, _, _ := cell.AgentOf(t.Status.Assignee)
	by := inboxBy{Kind: "agent", Name: cmp.Or(agent, "An agent")}
	task := ref("", "name", t.Name)
	open := refp("getTask", "name", t.Name)
	// A decision reaches the agent once it answered, asked or had to wait.
	if p := t.Status.Proposed(); p != nil && p.Sent == nil && t.Status.Rests() && (p.ApprovingUntil == nil || !p.ApprovingUntil.After(s.now())) {
		step := int(p.Step)
		var input []string
		if len(p.Credentials) > 0 {
			input = []string{"credentials"}
		}
		it := inboxItem{ID: "proposal:" + t.Name + ":" + strconv.Itoa(step), Kind: "proposal", Task: t.Name, Ours: true,
			Why: summaryOf(t), App: t.Spec.App, By: by, At: p.At.UTC(), Open: open,
			Actions: []inboxAction{
				act("yes", "Approve", with(task, "approveProposal"), map[string]any{"step": step}, input...),
				act("no", "Decline", with(task, "replyTask"), map[string]any{"text": "Rejected.", "proposal": step}),
			}}
		it.proposalSays(p)
		add(it)
	} else if p == nil && t.Status.Phase == cellv1.RunWaitingForInput && t.Spec.Parent == "" {
		at := t.CreationTimestamp.UTC()
		if t.Status.FinishedAt != nil {
			at = t.Status.FinishedAt.UTC()
		}
		asks := summaryOf(t)
		add(inboxItem{ID: "question:" + t.Name + ":" + strconv.FormatInt(at.Unix(), 10), Kind: "question", Task: t.Name, Title: cmp.Or(asks, "The agent asks you something"), Ours: asks == "",
			App: t.Spec.App, By: by, At: at, Open: open,
			Actions: []inboxAction{act("reply", "Reply", with(task, "replyTask"), nil, "text")}})
	}
	for _, r := range t.Status.Rights {
		if r.State != cellv1.RightOpen {
			continue
		}
		id := strconv.Itoa(int(r.ID))
		right := ref("answerRight", "name", t.Name, "id", id)
		add(inboxItem{ID: "right:" + t.Name + ":" + id, Kind: "right", Task: t.Name, Title: r.What, Why: r.Why, App: cmp.Or(r.App, t.Spec.App), By: by,
			At: r.AskedAt.UTC(), Open: open,
			Actions: []inboxAction{
				act("task", "Yes, for this task", right, map[string]any{"answer": "task"}),
				act("always", "Yes, always", right, map[string]any{"answer": "always"}),
				act("no", "No", right, map[string]any{"answer": "no"}),
			}})
	}
	for _, d := range t.Status.Todos {
		if !d.Waits() {
			continue
		}
		id := strconv.Itoa(int(d.ID))
		todo := ref("answerTodo", "name", t.Name, "id", id)
		add(inboxItem{ID: "todo:" + t.Name + ":" + id, Kind: "todo", Task: t.Name, Title: d.Title, Why: d.Why, App: t.Spec.App, By: by,
			At: d.CreatedAt.UTC(), Open: open,
			Actions: []inboxAction{
				act("done", "Done", todo, map[string]any{"outcome": "done"}),
				act("declined", "Will not do it", todo, map[string]any{"outcome": "declined"}),
			}})
	}
}

// stepRef points at a step of the task, which only the task's page shows.
var stepRef = regexp.MustCompile(`\s*\[step \d+\]`)

// summaryOf is the first line of the agent's answer or question.
func summaryOf(t *cellv1.Task) string {
	s := t.Status.Result
	if a := t.Status.Answer; a != nil && a.Summary != "" {
		s = a.Summary
	}
	return begin(stepRef.ReplaceAllString(firstLine(s), ""), 200)
}

// waitingAlerts are the sensor's alerts an admin has to judge (E-517): the
// agent was unsure, or the sensor cut the app off, and nobody decided yet.
// One of a removed app waits as long as the app's data is in the cell.
func (s *Server) waitingAlerts(ctx context.Context, add func(inboxItem)) error {
	var alerts cellv1.AlertList
	if err := s.Kube.List(ctx, &alerts); err != nil {
		return err
	}
	// What a person decided waits for nobody, nor what an agent found harmless
	// before anything was cut off: nearly all of them, and nothing more is read.
	alerts.Items = slices.DeleteFunc(alerts.Items, func(a cellv1.Alert) bool {
		return a.Status.Decided != nil || a.Status.Verdict == cellv1.VerdictHarmless && a.Status.Cut == ""
	})
	if len(alerts.Items) == 0 {
		return nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	byName := map[string]*cellv1.App{}
	for i := range apps.Items {
		byName[apps.Items[i].Name] = &apps.Items[i]
	}
	around, err := s.aroundAlerts(ctx, alerts.Items, byName)
	if err != nil {
		return err
	}
	for i := range alerts.Items {
		a := &alerts.Items[i]
		v := around.view(a)
		if v.State != "unsure" && v.State != "cut" && v.State != "left" {
			continue
		}
		name := ref("decideAlert", "name", a.Name)
		why, does := v.Text.Why, act("malicious", "Disconnect it", name, map[string]any{"verdict": cellv1.VerdictMalicious})
		if v.State == "left" {
			why = "The app was removed, and its data is still in the cell. " + why
			does = act("delete", "Delete its data", ref("removeLeftover", "name", a.Spec.App), nil)
		}
		answers := []inboxAction{does, act("harmless", "It is harmless", name, map[string]any{"verdict": cellv1.VerdictHarmless})}
		if v.State == "cut" { // disconnected already: how it comes back is decided where its story is
			answers = answers[1:]
		}
		at := a.CreationTimestamp.UTC()
		if v.LastAt != nil {
			at = *v.LastAt
		}
		add(inboxItem{ID: "alert:" + a.Name, Kind: "alert", Title: v.Title + ": " + cmp.Or(v.Text.Short, a.Spec.Rule), Ours: true, Why: why, App: a.Spec.App,
			By: inboxBy{Kind: "operator", Name: "Sensor"}, At: at, Open: refp("getAlert", "name", a.Name),
			Actions: answers})
	}
	return nil
}

type snoozeBody struct {
	Item  string     `json:"item"`
	Until *time.Time `json:"until"`
}

// snoozeInbox puts an item of the caller's inbox off until a time, or
// brings it back without one (E-532). Each person's own: an agent never
// hides a person's decisions of itself.
func (s *Server) snoozeInbox(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if c.Role == RoleAgent || c.Via == ViaApp || c.ID == "" {
		return errorf(http.StatusForbidden, "a person puts off what waits for them")
	}
	var req snoozeBody
	if err := readJSON(r, &req); err != nil {
		return err
	}
	now := s.now()
	if req.Until != nil && (!req.Until.After(now) || req.Until.After(now.Add(maxLater))) {
		return errorf(http.StatusBadRequest, "until is a time in the next 30 days; leave it out to restore the item now")
	}
	v, err := s.inbox(ctx, c)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(append(v.Items, v.Later...), func(it inboxItem) bool { return it.ID == req.Item }) {
		return notWaiting(req.Item)
	}
	cm, err := s.systemConfig(ctx, inboxLater)
	if err != nil {
		return err
	}
	data := map[string]any{}
	// The person's own that ended go with this write.
	if cm != nil {
		for k, at := range cm.Data {
			if t, err := time.Parse(time.RFC3339, at); strings.HasPrefix(k, c.ID+".") && (err != nil || !t.After(now)) {
				data[k] = nil
			}
		}
	}
	data[laterKey(c.ID, req.Item)] = nil
	if req.Until != nil {
		data[laterKey(c.ID, req.Item)] = req.Until.UTC().Format(time.RFC3339)
	}
	if err := s.patchConfig(ctx, inboxLater, data); err != nil {
		return err
	}
	if v, err = s.inbox(ctx, c); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}
