package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/room"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The admin's side of what staff ask for (E-496): the requests for the same
// as one, what a yes would do by rule, and the decision.

// gain is something an app gets, in plain words.
type gain struct {
	// ID names it, so a later manifest is compared with what an admin saw.
	ID   string `json:"id"`
	Says string `json:"says" said:"platform"`
	// Wide says that it reaches past the app itself.
	Wide bool `json:"wide"`
}

// gains reads from a manifest what the app gets, what reaches past itself
// first; called gives groups the names people have for them.
func gains(app string, s *cellv1.AppSpec, called func([]string) []string) []gain {
	out := []gain{}
	wide := func(id, says string, args ...any) {
		out = append(out, gain{ID: id, Says: fmt.Sprintf(says, args...), Wide: true})
	}
	own := func(id, says string, args ...any) { out = append(out, gain{ID: id, Says: fmt.Sprintf(says, args...)}) }
	a, n := s.Access, s.Needs
	if s.Open() && s.Reach() != cellv1.AppReachNetwork {
		wide("nologin", "Is open to anyone on the internet, without the cell's sign-in")
	}
	// Its rules may open a part of it past the sign-in, or lead out to more
	// than it needs (E-545). Another rule is another yes: the id holds it.
	for _, l := range s.ExplainRules(&cellv1.RuleEnv{}) {
		if len(l.Rules) > 0 {
			wide("rules/"+l.Text, "Brings its own rule for who gets in and out: %s", l.Text)
		}
	}
	for _, p := range a.Ports {
		proto := cmp.Or(p.Protocol, corev1.ProtocolTCP)
		wide(fmt.Sprintf("port/%d/%s", p.Port, proto), "Opens port %d (%s) to the internet%s", p.Port, proto, purpose(p.Description))
	}
	for _, h := range a.Hosts {
		wide("host/"+cmp.Or(h.Kind, "http")+"/"+h.Subdomain, "Answers at a second address without the cell's sign-in: %s", h.Subdomain)
	}
	for _, name := range a.Domains() {
		wide("domain/"+name, "Answers at %s", name)
	}
	for _, x := range a.Clients {
		wide("client/"+x.Name+"/"+strings.Join(x.RedirectURIs, " "), "Lets its program %s on people's devices sign them in", x.Name)
	}
	if s.Provisioning != nil {
		wide("provisioning", "Learns the name and mail address of everyone who may open it, before they sign in")
	}
	if s.CopyOf != nil {
		wide("copy", "Starts with a copy of another app's data")
	}
	if d := n.Database; d != nil && d.CopyOf != nil {
		wide("datacopy/"+d.CopyOf.App, "Works on a copy of the data of %s, from its backup %s", d.CopyOf.App, d.CopyOf.Backup)
	}
	if len(s.Downloads) > 0 {
		wide("downloads", "Offers people programs to install on their devices")
	}
	if !reflect.DeepEqual(s.SafeConfig, cellv1.SafeConfig{}) {
		wide("safeconfig", "Lets agents change some of its settings without asking")
	}
	for _, r := range s.CommandRules {
		wide("command/"+r.Like(), "Lets agents run a command in it without asking: %s", r.Like())
	}
	if n.SFU != nil {
		wide("sfu", "Gets a call server, which opens ports for video and voice")
	}
	// Said only where the manifest says it: every company app reaches the
	// internet unless it says no, an own app only when it says so (E-491).
	if n.Internet != nil && *n.Internet {
		wide("internet", "Reaches websites and services on the internet")
	}
	for _, o := range n.Outbound {
		proto := cmp.Or(o.Protocol, corev1.ProtocolTCP)
		switch {
		case o.Address != "":
			wide(fmt.Sprintf("out/%s/%d/%s", proto, o.Port, o.Address), "Reaches %s in your own network, port %d", cmp.Or(o.Purpose, o.Address), o.Port)
		case o.Port == 0:
			wide("out/all", "Reaches every port on the internet%s", purpose(o.Purpose))
		default:
			wide(fmt.Sprintf("out/%s/%d", proto, o.Port), "Reaches port %d on the internet%s", o.Port, purpose(o.Purpose))
		}
	}
	if n.Bandwidth > cell.DefaultBandwidth {
		wide(fmt.Sprintf("bandwidth/%d", n.Bandwidth), "Sends out up to %d Mbit/s, more than the cell lets an app (%d)", n.Bandwidth, cell.DefaultBandwidth)
	}
	if n.Mailboxes {
		wide("mailboxes", "Reads and sends mail in people's mailboxes when they use it")
	}
	if n.SharedMailboxes {
		wide("sharedmailboxes", "Reads the shared mailboxes you give it by itself, and answers there")
	}
	if n.Traces != nil {
		wide("traces", "Reads what people and the cell's agents write to each other, and what the agents did")
	}
	if s.TraceModels {
		wide("tracemodels", "Shows what people write to its AI, and what it answers, to whoever opens the app for looking into AI")
	}
	if s.Knowledge != nil && s.Knowledge.Read {
		wide("knowledge", "Everything in it goes into Knowledge, also what people keep private there: whoever may open the app finds it")
	}
	for _, op := range platformOps(a.PlatformAPI) {
		wide("api/"+op.Operation, "Asks the platform in the name of who uses it: %s", strings.TrimSuffix(cmp.Or(op.Says, op.Operation), "."))
	}
	if a.PlatformEvents != nil {
		wide("events", "Hears when a request of someone who may open it changes")
	}
	// The groups are part of the id: wider ones are another yes (E-529).
	for _, t := range a.AppTools {
		names := slices.Sorted(slices.Values(t.Groups))
		whom := "everyone who may open both"
		if len(names) > 0 {
			whom = strings.Join(called(names), ", ")
		}
		wide("apptools/"+t.App+"/"+strings.Join(names, ","), "Reads and writes in %s as the person who uses it, for %s", t.App, whom)
	}
	if n.SharedDatabase != "" {
		wide("shareddb/"+n.SharedDatabase, "Shares the database %s with other apps", n.SharedDatabase)
	}
	for _, m := range n.Models {
		wide("model/"+m.Name, "Uses the cell's AI models, which can cost money")
	}
	if n.Speech {
		wide("speech", "Uses the cell's speech models")
	}
	if n.Context || s.Connector != nil || s.ContextCheck != nil {
		wide("context", "Puts its content into Knowledge, for those who may open it")
	}
	if n.BucketPublic {
		wide("bucketpublic", "Hands out links to its files that work without a sign-in")
	}
	if s.MCP != nil {
		wide("mcp", "Offers its tools to people's own assistants")
	}
	if n.Mail {
		wide("mail", "Sends mail as %s", app)
	}
	for _, c := range n.Credentials {
		if !c.Optional {
			wide("credential/"+c.Name, "Asks you for a key: %s", cmp.Or(c.Description, c.Name))
		}
	}
	// What it runs.
	if h := s.Source.Helm; h != nil {
		wide("chart/"+h.Repo+"/"+h.Chart, "Runs the chart %s of %s", h.Chart, h.Repo)
	}
	if i := s.Source.Image; i != nil {
		images := map[string]bool{}
		for _, x := range append([]string{i.Repository}, containerImages(i)...) {
			if x != "" && !images[repo(x)] {
				images[repo(x)] = true
				wide("image/"+repo(x), "Runs %s", repo(x))
			}
		}
	}
	switch {
	case s.CellLogin():
		own("login", "Stands behind the cell's sign-in")
	case a.Auth.Mode == "oidc":
		own("login", "Signs people in with their cell account")
	}
	if s.Reach() == cellv1.AppReachNetwork {
		own("network", "Opens only from the company's network")
	}
	if d := n.Database; d != nil {
		own("database", "A database of its own")
	}
	if len(n.Volumes) > 0 {
		own("volumes", "%s of storage, backed up", inwords.Size(storageOf(s)))
	}
	if n.Bucket {
		own("bucket", "A place for files of its own, backed up")
	}
	if n.Cache != nil {
		own("cache", "A cache of its own")
	}
	if n.Computer != nil {
		own("computer", "A computer of its own for what it runs, kept apart from the cell")
	}
	if n.MalwareScan {
		own("malwarescan", "Has its uploads checked for malware")
	}
	if n.Turn {
		own("turn", "Uses the cell's relay for calls")
	}
	return out
}

func purpose(s string) string {
	if s == "" {
		return ""
	}
	return ": " + s
}

func containerImages(i *cellv1.ImageSource) []string {
	var out []string
	for _, c := range i.Containers {
		out = append(out, c.Repository)
	}
	return out
}

func storageOf(s *cellv1.AppSpec) int64 {
	var n int64
	for _, v := range s.Needs.Volumes {
		n += v.Size.Value()
	}
	if d := s.Needs.Database; d != nil {
		n += d.Size.Value()
	}
	return n
}

// asNamed keeps groups by their names, where nobody reads them.
func asNamed(names []string) []string { return names }

// beyond is what spec gets past the app itself that gets, the ids an admin
// saw, do not name.
func beyond(app string, spec *cellv1.AppSpec, gets []string) []string {
	out := []string{}
	for _, g := range gains(app, spec, asNamed) {
		if g.Wide && !slices.Contains(gets, g.ID) {
			out = append(out, g.Says)
		}
	}
	return out
}

// --- the admin's view -------------------------------------------------------

type requestPerson struct {
	// Request is their own request, to ask them back.
	Request  string    `json:"request"`
	Username string    `json:"username"`
	What     string    `json:"what,omitempty"`
	For      string    `json:"for"`
	Groups   []string  `json:"groups,omitempty"`
	Until    string    `json:"until,omitempty"`
	Via      string    `json:"via,omitempty"`
	State    string    `json:"state"`
	At       time.Time `json:"at"`
	// Messages are what went back and forth with them.
	Messages []requestMessage `json:"messages"`
}

// accessChoice is one way to let people in.
type accessChoice struct {
	// ID: people (only those who asked), everyone, group:<name> (open it to
	// them) or join:<name> (those who asked join the group).
	ID   string `json:"id"`
	Says string `json:"says" said:"platform"`
	// Opens are the titles of other apps it opens to them too.
	Opens       []string `json:"opens,omitempty"`
	Recommended bool     `json:"recommended"`
}

type requestRoom struct {
	Fits bool   `json:"fits"`
	Says string `json:"says" said:"platform"`
}

type requestPlan struct {
	// Way: catalog, access, share or source.
	Way string `json:"way"`
	// App is the app's name, Title what it is called.
	App         string `json:"app,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	// Source is where an app outside the catalog comes from.
	Source *cellv1.RequestSource `json:"source,omitempty"`
	// Reading says that the platform still reads the source.
	Reading bool `json:"reading,omitempty"`
	// Reuses says that it takes over what an earlier installation left.
	Reuses   bool           `json:"-"`
	Gets     []gain         `json:"gets"`
	Room     *requestRoom   `json:"room,omitempty"`
	Concerns []string       `json:"concerns" said:"platform"`
	Access   []accessChoice `json:"access"`
}

type sameJob struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// Open is whether all who asked may open it.
	Open bool `json:"open"`
}

type catalogChoice struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type requestFound struct {
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Summary  string    `json:"summary" said:"mixed"`
	Concerns []string  `json:"concerns" said:"mixed"`
	Task     string    `json:"task,omitempty"`
}

type requestDecision struct {
	Outcome string    `json:"outcome"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
	Why     string    `json:"why,omitempty" said:"mixed"`
}

type requestView struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title" said:"platform,Ours"`
	Ours  bool   `json:"-"` // see titledByUs
	State string `json:"state"`
	// Waits says that it waits for an admin's decision; Preparing that the
	// agent still looks for what it would be.
	Waits     bool   `json:"waits"`
	Preparing bool   `json:"preparing"`
	Product   string `json:"product,omitempty"`
	// Catalog is the entry of the catalog it is about, by name: its logo.
	Catalog string          `json:"catalog,omitempty"`
	People  []requestPerson `json:"people"`
	// Plan is what a yes does; nil while only an admin can say.
	Plan *requestPlan `json:"plan,omitempty"`
	// Same are the company's apps that do the job, Choices the catalog's.
	Same     []sameJob        `json:"same"`
	Choices  []catalogChoice  `json:"choices"`
	Found    *requestFound    `json:"found,omitempty"`
	Failed   string           `json:"failed,omitempty" said:"platform"`
	Decision *requestDecision `json:"decision,omitempty"`
	App      *requestedApp    `json:"app,omitempty"`
	Change   string           `json:"change,omitempty"`
	Deploy   string           `json:"deploy,omitempty"`
	// Revision names what the admin saw; a yes sends it back.
	Revision  string    `json:"revision,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// preparingFor is how long a request stays out of the admin's way while an
// agent prepares it: one that is paused or stuck holds nobody up.
const preparingFor = 10 * time.Minute

// requestDesk is what the admin's view of open requests needs beside them.
type requestDesk struct {
	*requestsNow
	jobs   func(*cellv1.App) readJobs
	groups []keycloak.Group
	room   *room.Machines
}

// groupsCalled are the groups as people know them.
func (d *requestDesk) groupsCalled(names []string) []string { return calledAll(names, d.groups) }

func (s *Server) desk(ctx context.Context) (*requestDesk, error) {
	now, err := s.requestsNow(ctx)
	if err != nil {
		return nil, err
	}
	d := &requestDesk{requestsNow: now}
	if !slices.ContainsFunc(now.reqs, func(q cellv1.Request) bool { return q.Open() }) {
		return d, nil
	}
	if d.jobs, err = s.jobs(ctx); err != nil {
		return nil, err
	}
	if d.groups, err = s.Identity.ListGroups(ctx); err != nil {
		return nil, identityError(err)
	}
	if d.room, err = s.roomNow(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// listRequests is what staff asked for, the newest first, people who ask
// for the same as one (E-494).
func (s *Server) listRequests(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.desk(r.Context())
	if err != nil {
		return err
	}
	out, seen := []requestView{}, map[string]bool{}
	for i := range slices.Backward(d.reqs) {
		q := &d.reqs[i]
		if seen[q.Name] {
			continue
		}
		g := d.group(q)
		for _, o := range g {
			seen[o.Name] = true
		}
		v, err := s.viewRequest(r.Context(), d, g)
		if err != nil {
			return err
		}
		if !v.Waits && r.URL.Query().Get("waits") == "true" {
			continue
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getRequest answers one request; with ?catalog=, ?app=, ?git= or ?image= its
// plan is that of a yes with this instead, so the admin sees what they say
// yes to.
func (s *Server) getRequest(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.desk(r.Context())
	if err != nil {
		return err
	}
	g, err := d.groupOf(r.PathValue("id"))
	if err != nil {
		return err
	}
	v, err := s.viewRequest(r.Context(), d, g)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	in := insteadBody{Catalog: q.Get("catalog"), App: q.Get("app")}
	for _, kind := range []string{"git", "image"} {
		if from := q.Get(kind); from != "" {
			in.Source = &cellv1.RequestSource{Kind: kind, URL: from, Ref: q.Get("ref")}
		}
	}
	if g[0].Open() && in != (insteadBody{}) {
		t, err := s.instead(d, &in)
		if err != nil {
			return err
		}
		if v.Plan, err = s.plan(r.Context(), d, g, t); err != nil {
			return err
		}
		v.Revision = revisionOfRequest(g, v.Plan)
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// groupOf are the requests joined with the one named id.
func (n *requestsNow) groupOf(id string) ([]*cellv1.Request, error) {
	for i := range n.reqs {
		if n.reqs[i].Name == id {
			return n.group(&n.reqs[i]), nil
		}
	}
	return nil, errorf(http.StatusNotFound, "This request is not there any more | It was withdrawn, or the link is old. | Look at your open requests. | raw: %q", id)
}

// stateOf is where a group stands: a question to one of them holds it, then
// what someone has to do comes first.
func stateOf(g []*cellv1.Request) string {
	order := []string{cellv1.RequestQuestion, cellv1.RequestLooking, cellv1.RequestSent, cellv1.RequestApproved, cellv1.RequestSetup, cellv1.RequestReady, cellv1.RequestDeclined, cellv1.RequestWithdrawn}
	return slices.MinFunc(g, func(a, b *cellv1.Request) int {
		return slices.Index(order, a.Status.State) - slices.Index(order, b.Status.State)
	}).Status.State
}

func (s *Server) viewRequest(ctx context.Context, d *requestDesk, g []*cellv1.Request) (requestView, error) {
	first := g[0]
	v := requestView{ID: first.Name, Kind: first.Spec.Kind, Title: d.title(first), Ours: titledByUs(first), State: stateOf(g), People: []requestPerson{}, Same: []sameJob{}, Choices: []catalogChoice{},
		CreatedAt: first.CreationTimestamp.UTC()}
	for _, q := range g {
		v.Product, v.Catalog = cmp.Or(v.Product, q.Spec.Product), cmp.Or(v.Catalog, q.Spec.Catalog, foundCatalog(q))
		v.Failed, v.Deploy = cmp.Or(v.Failed, q.Status.Failed), cmp.Or(v.Deploy, q.Status.Deploy)
		if at := q.Status.ChangedAt.UTC(); at.After(v.ChangedAt) {
			v.ChangedAt = at
		}
		p := requestPerson{Request: q.Name, Username: q.Spec.Person.Name, What: q.Spec.What, For: q.Spec.For, Groups: q.Spec.Groups, Until: q.Spec.Until,
			Via: q.Spec.Via, State: q.Status.State, At: q.CreationTimestamp.UTC(), Messages: messagesOf(q, team{})}
		v.People = append(v.People, p)
		if f := q.Status.Found; f != nil && v.Found == nil {
			v.Found = &requestFound{By: f.By, At: f.At.UTC(), Summary: f.Summary, Concerns: append([]string{}, f.Concerns...), Task: q.Status.Task}
		}
		if q.Open() && q.Status.Task != "" && q.Status.Found == nil {
			busy, err := s.prepares(ctx, q.Status.Task)
			if err != nil {
				return v, err
			}
			v.Preparing = v.Preparing || busy
		}
		if x := q.Status.Decision; x != nil && v.Decision == nil {
			outcome := "yes"
			if x.Way == "" {
				outcome = "no"
			}
			v.Decision, v.Change = &requestDecision{Outcome: outcome, By: x.By, At: x.At.UTC(), Why: q.Status.Why}, x.Change
		}
		if a := d.apps[q.Status.App]; a != nil {
			v.App = &requestedApp{Name: a.Name, Title: d.called(a), URL: a.Status.URL}
		}
	}
	if !first.Open() {
		return v, nil
	}
	v.Waits = v.State != cellv1.RequestQuestion && !v.Preparing
	open := g
	plan, err := s.plan(ctx, d, open, d.target(first))
	if err != nil {
		return v, err
	}
	v.Plan = plan
	for _, e := range d.choices(first) {
		if d.running(e) == nil {
			v.Choices = append(v.Choices, catalogChoice{Name: e.Name, Title: d.called(e), Description: entryWords(e, languageOf(ctx)).Description})
		}
	}
	if v.Same, err = s.same(ctx, d, open, plan); err != nil {
		return v, err
	}
	v.Revision = revisionOfRequest(g, plan)
	return v, nil
}

// prepares is whether the agent's task still looks for what a request is.
func (s *Server) prepares(ctx context.Context, task string) (bool, error) {
	var t cellv1.Task
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: task}, &t); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return (t.Status.Phase == "" || t.Status.Phase == cellv1.RunPending || t.Status.Phase == cellv1.RunRunning) && s.now().Sub(t.CreationTimestamp.Time) < preparingFor, nil
}

// revisionOfRequest names who asks and what a yes does.
func revisionOfRequest(g []*cellv1.Request, p *requestPlan) string {
	h := sha256.New()
	for _, q := range g {
		_, _ = fmt.Fprintln(h, q.Name)
	}
	if p != nil {
		_, _ = fmt.Fprintln(h, p.Way, p.App, p.Source, p.Reading, p.Reuses)
		for _, x := range p.Gets {
			_, _ = fmt.Fprintln(h, x.ID)
		}
		for _, x := range p.Access {
			_, _ = fmt.Fprintln(h, x.ID, x.Recommended)
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// same are the company's apps that do what g asks for, but the one a yes is
// about.
func (s *Server) same(ctx context.Context, d *requestDesk, g []*cellv1.Request, p *requestPlan) ([]sameJob, error) {
	out := []sameJob{}
	if g[0].Spec.Kind == cellv1.RequestAccess {
		return out, nil
	}
	ids := map[string]bool{}
	for _, c := range d.choices(g[0]) {
		for _, id := range catalogJobs(c) {
			ids[id] = true
		}
	}
	if t := d.target(g[0]); t.Entry != nil {
		ids = map[string]bool{}
		for _, id := range catalogJobs(t.Entry) {
			ids[id] = true
		}
	} else if t.App != nil {
		for _, id := range d.jobs(t.App).ids() {
			ids[id] = true
		}
	}
	for _, name := range d.names {
		a := d.apps[name]
		if !mapped(a) || a.Status.URL == "" || p != nil && p.App == name || !slices.ContainsFunc(d.jobs(a).ids(), func(id string) bool { return ids[id] }) {
			continue
		}
		x := sameJob{App: name, Title: d.called(a), Open: true}
		for _, q := range g {
			ok, err := s.opens(ctx, q.Spec.Person.Name, a)
			if err != nil && !aboutOne(err) {
				return nil, err
			}
			x.Open = x.Open && ok
		}
		out = append(out, x)
	}
	return out, nil
}

// plan is what a yes to g does with target t, nil when nobody knows yet.
func (s *Server) plan(ctx context.Context, d *requestDesk, g []*cellv1.Request, t target) (*requestPlan, error) {
	p := &requestPlan{Way: t.Way, Gets: []gain{}, Concerns: []string{}, Access: []accessChoice{}}
	switch t.Way {
	case wayAccess:
		p.App, p.Title = t.App.Name, d.called(t.App)
		if len(t.App.Spec.Access.Groups) > 0 { // else it is open to everyone who signs in
			p.Access = d.access(g, t.App, nil)
		}
		if !runs(t.App) {
			p.Concerns = append(p.Concerns, "It does not run right now: look at it on its page, or have Ops repair it. They get in once it runs.")
		}
		if t.App.Spec.Guarded() {
			p.Concerns = append(p.Concerns, "Its first setup is not done: until then only the cell's admins get in.")
		}
		return p, nil
	case wayCatalog:
		e := t.Entry
		p.App, p.Title, p.Description = e.Name, d.called(e), entryWords(e, languageOf(ctx)).Description
		p.Gets, p.Room, p.Access = gains(e.Name, &e.Spec, d.groupsCalled), d.fits(&e.Spec), d.access(g, nil, e.Spec.Access.Groups)
		// What it runs and offers is the catalog's, which we tested.
		p.Gets = slices.DeleteFunc(p.Gets, func(x gain) bool {
			return strings.HasPrefix(x.ID, "image/") || strings.HasPrefix(x.ID, "chart/") || x.ID == "downloads" || x.ID == "safeconfig"
		})
		if left, err := s.leftData(ctx, e.Name); err != nil {
			return nil, err
		} else if left {
			p.Reuses = true
			p.Concerns = append(p.Concerns, "An earlier "+titleOf(e)+" left its data here. The new one takes it over, and who gets in finds it there.")
		}
		if e.Spec.Claimable() {
			p.Concerns = append(p.Concerns, "It needs a first setup by an admin before anyone else gets in.")
		}
		if a := d.apps[e.Name]; a != nil {
			p.Concerns = append(p.Concerns, "An app named "+e.Name+" runs already: remove it first, or install this one by hand under another name.")
		}
	case wayShare:
		a := t.App
		p.App, p.Title = a.Name, d.called(a)
		spec := *a.Spec.DeepCopy()
		p.Gets, p.Room, p.Access = gains(a.Name, &spec, d.groupsCalled), d.fits(&spec), d.access(g, nil, nil)
		p.Concerns = append(p.Concerns, "It was built by "+g[0].Spec.Person.Name+" or their coding tool, and nobody else has reviewed it.", "It starts without the data of the personal app.")
	case waySource:
		p.Source, p.Title = t.Source, cmp.Or(g[0].Spec.Product, t.Source.URL)
		p.Access = d.access(g, nil, nil)
		p.Concerns = append(p.Concerns, "It is not from the catalog: nobody tested it here. Check who makes it before you approve.")
		var dep *cellv1.Deploy
		if slices.ContainsFunc(g, func(q *cellv1.Request) bool { return q.Status.Found != nil && q.Status.Found.Source == t.Source }) {
			var err error // what the agent named is read; what an admin names is after their yes
			if dep, err = s.deployOf(ctx, g); err != nil {
				return nil, err
			}
		}
		if err := p.read(dep, t.Source, d); err != nil {
			return nil, err
		}
	default:
		return nil, nil
	}
	if p.Room != nil && !p.Room.Fits {
		p.Concerns = append(p.Concerns, p.Room.Says)
	}
	return p, nil
}

// read puts what the platform read of an outside source into the plan.
func (p *requestPlan) read(dep *cellv1.Deploy, src *cellv1.RequestSource, d *requestDesk) error {
	if src.Kind == "image" {
		p.Gets = append(p.Gets, gain{ID: "image/" + repo(src.URL), Says: "Runs " + repo(src.URL), Wide: true})
	} else {
		// Its name is what a colleague typed: the yes is for this address.
		from := gain{ID: "source/" + src.URL + "@" + src.Ref, Says: "Is built from " + strings.TrimPrefix(src.URL, "https://"), Wide: true}
		if src.Ref != "" {
			from.Says += ", version " + src.Ref
		}
		p.Gets = append(p.Gets, from)
	}
	const later = "What it needs shows as it is prepared. If that reaches past the app itself, you are asked about it then."
	if dep == nil {
		p.Concerns = append(p.Concerns, later)
		return nil
	}
	p.App = dep.Status.Name
	switch dep.Status.Stage {
	case "", cellv1.DeployQueued, cellv1.DeployReading:
		p.Reading = true
		return nil
	case cellv1.DeployFailed, cellv1.DeployCancelled:
		p.Concerns = append(p.Concerns, "The platform could not read it: "+dep.Status.Summary)
		return nil
	}
	if open := dep.Status.Malware.Open(dep.Accepts()); len(open) > 0 {
		p.Concerns = append(p.Concerns, "It brings "+open[0].Name+", a package known as malicious.")
	}
	if dep.Status.Manifest == nil {
		p.Concerns = append(p.Concerns, later)
		return nil
	}
	var spec cellv1.AppSpec
	if err := json.Unmarshal(dep.Status.Manifest.Raw, &spec); err != nil {
		return fmt.Errorf("deploy %s: %w", dep.Name, err)
	}
	gets := gains(dep.Status.Name, &spec, d.groupsCalled)
	if src.Kind != "image" { // which gains names itself
		gets = append(p.Gets, gets...)
	}
	p.Gets, p.Room = gets, d.fits(&spec)
	return nil
}

// deployOf is the deploy that reads what g asks for, nil for none.
func (s *Server) deployOf(ctx context.Context, g []*cellv1.Request) (*cellv1.Deploy, error) {
	for _, q := range g {
		if q.Status.Deploy == "" {
			continue
		}
		var d cellv1.Deploy
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: q.Status.Deploy}, &d); client.IgnoreNotFound(err) != nil {
			return nil, err
		} else if err == nil && (d.Spec.Start == nil || d.Spec.Start.Mode == "company") {
			return &d, nil // not one they set up for themselves meanwhile
		}
	}
	return nil, nil
}

// fits says whether the machines have room for an app (E-791).
func (d *requestDesk) fits(spec *cellv1.AppSpec) *requestRoom {
	if d.room == nil {
		return nil
	}
	f := d.room.Clone().Judge(room.Wish{Spec: spec})[0]
	switch {
	case f.Fits == room.No:
		return &requestRoom{Says: "There is no room. " + f.Why}
	case f.Fits == room.Unknown && f.Why == "":
		return nil
	case f.Fits == room.Unknown:
		return &requestRoom{Fits: true, Says: f.Why}
	}
	var needs []string
	if f.Memory > 0 {
		needs = append(needs, fmt.Sprintf("%s of memory of %s free", inwords.Size(f.Memory), inwords.Size(d.room.Free(spec))))
	}
	if free, ok := d.room.Disk(); ok && f.Disk > 0 {
		needs = append(needs, fmt.Sprintf("%s of disk of %s", inwords.Size(f.Disk), inwords.Size(free)))
	}
	if len(needs) == 0 {
		return &requestRoom{Fits: true, Says: "It fits."}
	}
	return &requestRoom{Fits: true, Says: "It fits: " + strings.Join(needs, ", ") + "."}
}

// access are the ways to let the people of g in: into app, or into a new
// one whose manifest keeps it to groups. What they asked for is
// recommended, and for an app that runs only they get in: the least.
func (d *requestDesk) access(g []*cellv1.Request, app *cellv1.App, keep []string) []accessChoice {
	var names, called, asked, theirs []string
	everyone, alone := false, false
	for _, q := range g {
		if !slices.Contains(names, q.Spec.Person.Name) {
			names, called = append(names, q.Spec.Person.Name), append(called, d.who().called(q.Spec.Person.Name))
		}
		switch q.Spec.For {
		case "everyone":
			everyone = true
		case "groups":
			asked = append(asked, q.Spec.Groups...)
		default:
			alone = true
		}
	}
	for _, x := range d.groups {
		if x.App == "" && ofCompany(x.Name) && (slices.Contains(asked, x.Name) || slices.ContainsFunc(names, func(n string) bool { return slices.Contains(x.Members, n) })) {
			theirs = append(theirs, x.Name)
		}
	}
	slices.Sort(theirs)
	out := []accessChoice{{ID: "people", Says: "Only " + people(called), Recommended: alone}}
	if app != nil {
		own := ownGroup(app.Name, app.Spec.Access.Groups, d.groups)
		if own != nil {
			out[0].Opens = d.opensToo(own.Name, app.Name)
		}
		for _, x := range app.Spec.Access.Groups {
			if ofCompany(x) && (own == nil || x != own.Name) && slices.ContainsFunc(d.groups, func(k keycloak.Group) bool { return k.Name == x }) {
				out = append(out, accessChoice{ID: "join:" + x, Says: people(called) + " joins " + d.groupsCalled([]string{x})[0], Opens: d.opensToo(x, app.Name)})
			}
		}
	}
	for _, x := range theirs {
		if app != nil && slices.Contains(app.Spec.Access.Groups, x) {
			continue
		}
		i := slices.IndexFunc(d.groups, func(k keycloak.Group) bool { return k.Name == x })
		out = append(out, accessChoice{ID: "group:" + x, Says: fmt.Sprintf("Everyone in %s (%s)", d.groupsCalled([]string{x})[0], count(len(d.groups[i].Members), "person", "people")), Recommended: slices.Contains(asked, x) && !everyone})
	}
	if len(keep) == 0 {
		out = append(out, accessChoice{ID: "everyone", Says: "Everyone in the company", Recommended: everyone})
	}
	if everyone && len(keep) == 0 {
		for i := range out[:len(out)-1] {
			out[i].Recommended = false
		}
	}
	// A group they named is gone, or has it already: the least.
	if !slices.ContainsFunc(out, func(x accessChoice) bool { return x.Recommended }) {
		out[0].Recommended = true
	}
	return out
}

// opensToo are the titles of the other apps that members of group open.
func (d *requestDesk) opensToo(group, but string) []string {
	var out []string
	for _, name := range d.names {
		if a := d.apps[name]; name != but && mapped(a) && slices.Contains(a.Spec.Access.Groups, group) {
			out = append(out, d.called(a))
		}
	}
	return out
}

// --- the decision -----------------------------------------------------------

type decideRequestBody struct {
	// Outcome: yes, no or ask.
	Outcome string `json:"outcome"`
	// Text is the reason of a no, or the question.
	Text string `json:"text"`
	// Revision is the request's as the admin saw it, for a yes.
	Revision string `json:"revision"`
	// Access are the ids of the ways to let people in; none: as
	// recommended.
	Access []string `json:"access"`
	// Instead has something else than the plan done.
	Instead *insteadBody `json:"instead"`
}

type insteadBody struct {
	// Catalog is an entry of the catalog, App an app that runs: they get
	// access to it. Source is an image or a repository outside the catalog.
	Catalog string                `json:"catalog"`
	App     string                `json:"app"`
	Source  *cellv1.RequestSource `json:"source"`
}

// decideRequest is an admin's yes, no or question to a request, and to
// everyone's who asks for the same. The question goes to the one person the
// path names.
func (s *Server) decideRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req decideRequestBody
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx, id := r.Context(), r.PathValue("id")
	// One decision at a time: two admins at once would install twice.
	unlock, err := s.lock(ctx, lockDeciding)
	if err != nil {
		return err
	}
	defer unlock()
	d, err := s.desk(ctx)
	if err != nil {
		return err
	}
	g, err := d.groupOf(id)
	if err != nil {
		return err
	}
	if !g[0].Open() {
		return errorf(http.StatusConflict, "This was decided already | Someone was faster. | Look at it again. | raw: request %s is %s", id, stateOf(g))
	}
	switch req.Outcome {
	case "yes":
		err = s.approveRequest(ctx, c, d, g, &req)
	case "no", "ask":
		text, terr := requestText(req.Text)
		if terr != nil {
			return errorf(http.StatusBadRequest, "A few words are missing | The person wants to know why, or what you ask. | Write 1 to %d characters.", maxRequestText)
		}
		if req.Outcome == "no" && utf8.RuneCountInString(text) > 1000 {
			return errorf(http.StatusBadRequest, "The reason is too long | 1000 characters are the most. | Say it shorter.")
		}
		now := metav1.NewTime(s.now())
		if req.Outcome == "no" {
			err = s.putDecision(ctx, g, func(q *cellv1.Request) {
				q.Status.State, q.Status.Why, q.Status.Decision = cellv1.RequestDeclined, text, &cellv1.RequestDecision{By: c.Username, ByID: c.ID, At: now}
			})
			break
		}
		_, err = s.changeRequest(ctx, id, func(q *cellv1.Request) error {
			if !q.Open() {
				return errorf(http.StatusConflict, "This is not possible any more | The request moved on. | Look at it again. | raw: request %s is %s", q.Name, q.Status.State)
			}
			q.Status.State = cellv1.RequestQuestion
			return addMessage(q, cellv1.RequestMessage{At: now, By: c.Username, Admin: true, Text: text})
		})
	default:
		return errorf(http.StatusBadRequest, "outcome: yes, no or ask")
	}
	if err != nil {
		return err
	}
	s.kickRequests()
	affects(ctx, "request/"+id)
	actionDetail(ctx, req.Outcome)
	return s.getRequest(w, r, c)
}

// putDecision writes a decision to every request of the group that is
// still open.
func (s *Server) putDecision(ctx context.Context, g []*cellv1.Request, change func(*cellv1.Request)) error {
	for _, q := range g {
		// The person who left keeps nobody else from the decision.
		if _, err := s.changeRequest(context.WithoutCancel(ctx), q.Name, func(q *cellv1.Request) error {
			if q.Open() {
				q.Status.Failed = ""
				change(q)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) approveRequest(ctx context.Context, c *Caller, d *requestDesk, g []*cellv1.Request, req *decideRequestBody) error {
	t := d.target(g[0])
	if req.Instead != nil {
		var err error
		if t, err = s.instead(d, req.Instead); err != nil {
			return err
		}
	}
	p, err := s.plan(ctx, d, g, t)
	if err != nil {
		return err
	}
	switch {
	case p == nil:
		var fits []string
		for _, e := range d.choices(g[0]) {
			fits = append(fits, e.Name)
		}
		return errorf(http.StatusConflict, "It is not clear yet what this would be | Nobody has said which app it is. | Choose one from the catalog, one that runs already, or say where it comes from. | raw: %s; in the catalog for it: %s", g[0].Name, cmp.Or(strings.Join(fits, ", "), "none"))
	case req.Revision == "":
		return errorf(http.StatusConflict, "Nobody has looked at this request yet | Your approval counts for what it says now: which app it is, what the app gets and who may open it. | Look at it first, with the app you choose where that is another one, and give the revision it answers (getRequest) | raw: request %s", g[0].Name)
	case req.Revision != revisionOfRequest(g, p):
		return errorf(http.StatusConflict, "This request changed since you looked at it | Your decision might mean something else now. | Look at it again, then decide. | raw: request %s", g[0].Name)
	case p.Reading:
		return errorf(http.StatusConflict, "I am still reading %s | That takes a few seconds. | Try again in a moment.", p.Source.URL)
	}
	access := slices.Clone(req.Access)
	for _, a := range p.Access {
		if len(req.Access) == 0 && a.Recommended {
			access = append(access, a.ID)
		}
	}
	for _, id := range access {
		if !slices.ContainsFunc(p.Access, func(a accessChoice) bool { return a.ID == id }) {
			return errorf(http.StatusBadRequest, "This choice is not there any more | Who gets access was changed meanwhile. | Load the page again and choose. | raw: %q", id)
		}
	}
	dec := &cellv1.RequestDecision{By: c.Username, ByID: c.ID, At: metav1.NewTime(s.now()), Way: p.Way, App: p.App}
	for _, x := range p.Gets {
		if x.Wide {
			dec.Gets = append(dec.Gets, x.ID)
		}
	}
	deploy := ""
	switch p.Way {
	case wayAccess:
		err = s.letIn(ctx, c, g, t.App, access, dec)
	case wayCatalog:
		if d.apps[p.App] != nil {
			return errorf(http.StatusConflict, "There is already an app of this name | %s runs here, and each app needs a name of its own. | Pick another name.", p.App)
		}
		if err = s.whoOpens(ctx, g, p.App, t.Entry.Spec.Access.Groups, access, dec); err != nil {
			return err
		}
		var ch struct{ Name, Revision string }
		body := map[string]any{"catalog": t.Entry.Name, "reason": requestReason(g), "groups": append([]string{}, dec.Groups...),
			"whenRoom": true} // the request said whether it fits (E-791)
		if err = s.as(ctx, c, s.installApp, nil, body, &ch); err == nil {
			dec.Change = ch.Name
			err = s.approveAs(ctx, c, ch.Name)
		}
	default:
		dep, derr := s.deployOf(ctx, g)
		if derr != nil {
			return derr
		}
		if dep == nil || req.Instead != nil || dep.Status.Stage == cellv1.DeployFailed || dep.Status.Stage == cellv1.DeployCancelled {
			in := deployRequest{Kind: "app", App: p.App}
			if t.Source != nil {
				in = deployRequest{Kind: t.Source.Kind, URL: t.Source.URL, Ref: t.Source.Ref}
			}
			if deploy, err = s.readSource(ctx, c, in); err != nil {
				return err
			}
		} else {
			deploy = dep.Name
		}
		// The name follows once the platform read it; the group with it.
		dec.App = ""
		dec.Groups, err = wantedGroups(access, nil)
		dec.Group = pickPeople(access)
	}
	if err != nil {
		return err
	}
	return s.putDecision(ctx, g, func(q *cellv1.Request) {
		q.Status.State, q.Status.Why, q.Status.Decision, q.Status.App = cellv1.RequestApproved, "", dec.DeepCopy(), dec.App
		if deploy != "" {
			q.Status.Deploy = deploy
		}
	})
}

// requestReason says in the change log who asked.
func requestReason(g []*cellv1.Request) string {
	var names []string
	for _, q := range g {
		if !slices.Contains(names, q.Spec.Person.Name) {
			names = append(names, q.Spec.Person.Name)
		}
	}
	// It reaches the change as JSON, so the source does not show the way.
	return say.Ours("asked for by " + people(names) + " (" + g[0].Name + ")")
}

// instead is what an admin wants done in place of the plan.
func (s *Server) instead(d *requestDesk, in *insteadBody) (target, error) {
	switch {
	case in.Catalog != "" && in.App == "" && in.Source == nil:
		if _, err := s.catalogEntry(in.Catalog); err != nil {
			return target{}, err
		}
		i := slices.IndexFunc(d.entries, func(e cellv1.App) bool { return e.Name == in.Catalog })
		if a := d.running(&d.entries[i]); a != nil {
			return target{Way: wayAccess, App: a}, nil
		}
		return target{Way: wayCatalog, Entry: &d.entries[i]}, nil
	case in.App != "" && in.Catalog == "" && in.Source == nil:
		a := d.apps[in.App]
		if a == nil || !mapped(a) {
			return target{}, errorf(http.StatusNotFound, "There is no such company app | %q was removed, or belongs to one person. | See what runs under Apps (listApps)", in.App)
		}
		return target{Way: wayAccess, App: a}, nil
	case in.Source != nil && in.Catalog == "" && in.App == "":
		if err := checkSource(in.Source); err != nil {
			return target{}, err
		}
		return target{Way: waySource, Source: in.Source}, nil
	}
	return target{}, errorf(http.StatusBadRequest, "instead: one of catalog, app or source")
}

// checkSource refuses what no deploy could read; createDeploy checks the
// rest.
func checkSource(src *cellv1.RequestSource) error {
	src.URL, src.Ref = strings.TrimSpace(src.URL), strings.TrimSpace(src.Ref)
	switch src.Kind {
	case "git":
		if u, err := url.Parse(src.URL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return errorf(http.StatusBadRequest, "This is no link to a repository | It starts with https://. | Copy it from the page of the repository.")
		}
	case "image":
		if src.URL == "" || src.Ref != "" || strings.ContainsAny(src.URL, " \t\r\n") || strings.Contains(src.URL, "://") {
			return errorf(http.StatusBadRequest, "This is no app image | It looks like ghcr.io/owner/app:1.2. | Copy it from the project's page.")
		}
	default:
		return errorf(http.StatusBadRequest, "source: kind git or image")
	}
	return nil
}

// wantedGroups are the groups of group:<name> choices; none with everyone.
func wantedGroups(access, keep []string) ([]string, error) {
	out := slices.Clone(keep)
	for _, a := range access {
		name, ok := strings.CutPrefix(a, "group:")
		switch {
		case ok && name != "":
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		case a == "everyone":
			if len(access) > 1 {
				return nil, errorf(http.StatusBadRequest, "Everyone already includes all groups | A group beside it changes nothing. | Choose everyone, or the groups.")
			}
			return keep, nil
		case a != "people":
			return nil, errorf(http.StatusBadRequest, "This choice is not there any more | Who gets access was changed meanwhile. | Load the page again and choose. | raw: %q", a)
		}
	}
	return out, nil
}

// pickPeople is people when those who asked get in one by one.
func pickPeople(access []string) string {
	if slices.Contains(access, "people") {
		return "people"
	}
	return ""
}

// whoOpens fills in who opens a new app, and makes the group of those who
// asked when only they do.
func (s *Server) whoOpens(ctx context.Context, g []*cellv1.Request, app string, keep, access []string, dec *cellv1.RequestDecision) error {
	var err error
	if dec.Groups, err = wantedGroups(access, keep); err != nil {
		return err
	}
	if pickPeople(access) == "" {
		return nil
	}
	if dec.Group, err = s.addUsers(ctx, app, keep, g); err != nil {
		return err
	}
	if !slices.Contains(dec.Groups, dec.Group) {
		dec.Groups = append(dec.Groups, dec.Group)
	}
	return nil
}

// addUsers puts the people of g into app's own group, and gives its name.
func (s *Server) addUsers(ctx context.Context, app string, open []string, g []*cellv1.Request) (string, error) {
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return "", identityError(err)
	}
	var names []string
	for _, q := range g {
		if !slices.Contains(names, q.Spec.Person.Name) {
			names = append(names, q.Spec.Person.Name)
		}
	}
	title := app
	if a, err := s.app(ctx, app); err == nil {
		title = titleOf(a)
	}
	own, there := ownGroup(app, open, groups), true
	if own == nil {
		own, there = freeGroup(app, title, groups, names)
	}
	return own.Name, s.changeOwnGroup(ctx, own, there, names, nil)
}

func (s *Server) join(ctx context.Context, group string, g []*cellv1.Request) error {
	var names []string
	for _, q := range g {
		if !slices.Contains(names, q.Spec.Person.Name) {
			names = append(names, q.Spec.Person.Name)
			affects(ctx, "user/"+q.Spec.Person.Name)
		}
	}
	if _, err := s.Identity.ChangeGroupMembers(ctx, group, names, nil); err != nil {
		return identityError(err)
	}
	s.accessChanged(ctx, names...)
	return nil
}

// letIn gives the people of g access to an app that runs.
func (s *Server) letIn(ctx context.Context, c *Caller, g []*cellv1.Request, app *cellv1.App, access []string, dec *cellv1.RequestDecision) error {
	has := app.Spec.Access.Groups
	if len(has) == 0 {
		return nil // open to everyone who signs in: they are in once it is set up
	}
	var rest []string
	for _, a := range access {
		name, ok := strings.CutPrefix(a, "join:")
		if !ok {
			rest = append(rest, a)
			continue
		}
		if !slices.Contains(has, name) || !ofCompany(name) {
			return errorf(http.StatusBadRequest, "%s does not open for %s | So that group cannot be given to this person. | Choose one of the groups shown.", titleOf(app), s.titled(ctx)([]string{name})[0])
		}
		if err := s.join(ctx, name, g); err != nil {
			return err
		}
		dec.Group = name
	}
	if slices.Contains(rest, "everyone") {
		dec.Groups = []string{}
		if len(access) > 1 {
			return errorf(http.StatusBadRequest, "Everyone already includes all groups | A group beside it changes nothing. | Choose everyone, or the groups.")
		}
	} else {
		if err := s.whoOpens(ctx, g, app.Name, has, rest, dec); err != nil {
			return err
		}
		dec.Groups = slices.Compact(slices.Sorted(slices.Values(dec.Groups)))
	}
	if slices.Equal(slices.Sorted(slices.Values(has)), dec.Groups) {
		return nil // who may open it stays; they are in
	}
	var ch struct{ Name string }
	if err := s.as(ctx, c, s.setAccess, map[string]string{"name": app.Name}, map[string]any{"groups": dec.Groups, "reason": requestReason(g)}, &ch); err != nil {
		return err
	}
	dec.Change = ch.Name
	return s.approveAs(ctx, c, ch.Name)
}

// approveAs approves a change the platform recorded for c's own decision, in
// a call of its own as admission asks.
func (s *Server) approveAs(ctx context.Context, c *Caller, change string) error {
	cr, err := s.change(ctx, change)
	if err != nil {
		return err
	}
	app, err := s.appNow(ctx, cr.Spec.App)
	if err != nil {
		return err
	}
	return s.as(ctx, c, s.approveChange, map[string]string{"name": change}, map[string]string{"revision": revisionOf(app)}, nil)
}

// readSource has the platform read an app from outside the catalog, or a
// person's own: nothing of it runs before a yes.
func (s *Server) readSource(ctx context.Context, c *Caller, in deployRequest) (string, error) {
	var d struct{ Name string }
	err := s.as(ctx, c, s.createDeploy, nil, in, &d)
	return d.Name, err
}

// answer keeps what an operation writes.
type answer struct {
	header http.Header
	body   bytes.Buffer
}

func (a *answer) Header() http.Header         { return a.header }
func (a *answer) WriteHeader(int)             {}
func (a *answer) Write(b []byte) (int, error) { return a.body.Write(b) }

// as runs one of the API's own operations for c inside the call or the
// decision that led to it, and reads its answer into out.
func (s *Server) as(ctx context.Context, c *Caller, op func(http.ResponseWriter, *http.Request, *Caller) error, path map[string]string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if body == nil {
		raw = nil
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "/", io.NopCloser(bytes.NewReader(raw)))
	if err != nil {
		return err
	}
	for k, v := range path {
		r.SetPathValue(k, v)
	}
	answer := &answer{header: http.Header{}}
	if err := op(answer, r, c); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer.body.Bytes(), out)
}

// --- what the agent found ---------------------------------------------------

// prepareRequest takes what the agent found for the request its task is
// about (E-496): an entry of the catalog or a source, checked here, and a few
// words for the admin. Nothing runs for it.
func (s *Server) prepareRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	task := taskOf(r.Context())
	if c.Role != RoleAgent || task.Kind != cellv1.TaskRequest {
		return errorf(http.StatusForbidden, "the agent of a request's task prepares it; an admin decides with decideRequest")
	}
	var req struct {
		Catalog  string                `json:"catalog"`
		Source   *cellv1.RequestSource `json:"source"`
		Summary  string                `json:"summary"`
		Concerns []string              `json:"concerns"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Summary = strings.TrimSpace(req.Summary); req.Summary == "" || utf8.RuneCountInString(req.Summary) > 400 {
		return errorf(http.StatusBadRequest, "summary: what you found, in at most 400 characters")
	}
	if len(req.Concerns) > 3 || slices.ContainsFunc(req.Concerns, func(x string) bool { return utf8.RuneCountInString(x) > 200 }) {
		return errorf(http.StatusBadRequest, "concerns: at most three, each at most 200 characters")
	}
	ctx := r.Context()
	switch {
	case req.Catalog != "" && req.Source != nil:
		return errorf(http.StatusBadRequest, "give catalog or source, not both")
	case req.Catalog != "":
		if _, err := s.catalogEntry(req.Catalog); err != nil {
			return err
		}
	case req.Source != nil:
		if err := checkSource(req.Source); err != nil {
			return err
		}
	}
	now, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	var g []*cellv1.Request
	for i := range now.reqs {
		if q := &now.reqs[i]; q.Status.Task == task.Name && q.Open() {
			g = append(g, q)
		}
	}
	if len(g) == 0 {
		return errorf(http.StatusConflict, "the request of task %s is decided or taken back: end with your answer", task.Name)
	}
	deploy := ""
	if req.Source != nil {
		// For the person who asked; an admin's yes starts it.
		p := g[0].Spec.Person
		if deploy, err = s.readSource(ctx, &Caller{Username: p.Name, ID: p.ID, Role: RoleNone}, deployRequest{Kind: req.Source.Kind, URL: req.Source.URL, Ref: req.Source.Ref}); err != nil {
			return err
		}
	}
	found := &cellv1.RequestFound{By: agentOf(ctx).Name, At: metav1.NewTime(s.now()), Catalog: req.Catalog, Source: req.Source, Summary: req.Summary, Concerns: req.Concerns}
	for _, q := range g {
		if _, err := s.onRequest(ctx, q.Name, func(q *cellv1.Request) error {
			// An admin who decided meanwhile keeps what they decided on.
			if !q.Open() || q.Status.Task != task.Name {
				return errorf(http.StatusConflict, "request %s was decided or taken back meanwhile: end with your answer", q.Name)
			}
			q.Status.Found, q.Status.Deploy = found, deploy
			return nil
		}); err != nil {
			return err
		}
		affects(ctx, "request/"+q.Name)
	}
	s.kickRequests()
	writeJSON(w, http.StatusOK, map[string]string{"request": g[0].Name})
	return nil
}

// requestTask is the task that has the agent look for what nobody knows:
// what staff wrote stands in it as data (E-227).
func requestTask(q *cellv1.Request) *cellv1.Task {
	words := fmt.Sprintf("What they want to do: %s\nA product they named: %s\nWho it is for: %s", cmp.Or(q.Spec.What, "(nothing)"), cmp.Or(q.Spec.Product, "(none)"), q.Spec.For)
	for _, m := range q.Status.Messages {
		if !m.Admin {
			words += "\nThey added: " + m.Text
		}
	}
	// No line of theirs ends the block they stand in.
	words = "> " + strings.ReplaceAll(cut(words, 8000), "\n", "\n> ")
	return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{GenerateName: "request-", Annotations: map[string]string{assistantAnnotation: "true"}},
		Spec: cellv1.TaskSpec{Kind: cellv1.TaskRequest, Input: cell.WithholdText(words), Requester: q.Spec.Person}}
}
