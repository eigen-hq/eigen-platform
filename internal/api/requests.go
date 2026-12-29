package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// What staff ask for (E-494): the person's side. Every operation works with
// the rights of the signed-in person alone, whichever tool calls it: the
// company's workspace app, their own assistant or the platform's console.

const (
	// maxOpenRequests is the most requests one person has open.
	maxOpenRequests = 5
	// maxRequestText is the most characters of what they write at once.
	maxRequestText = 2000
	// maxRequestMessages is status.messages MaxItems.
	maxRequestMessages = 50
)

// aPerson refuses callers who are no person of the company.
func aPerson(c *Caller) error {
	if c.Role == RoleAgent || c.Support != "" || c.ID == "" {
		return errorf(http.StatusForbidden, "Only people of the company ask for software | %s is not one of them. | Ask from your own account.", c.Username)
	}
	return nil
}

// --- what there is ----------------------------------------------------------

// How an app of findSoftware stands to the person.
const (
	softwareOpen      = "open"      // they may open it
	softwareClosed    = "closed"    // it runs, they may not open it yet
	softwareAvailable = "available" // the catalog has it
)

type software struct {
	State string `json:"state"`
	// Name is the app's, or the catalog entry's for an available one.
	Name  string `json:"name"`
	Title string `json:"title"`
	// UsedFor is what people call it, in the reader's language.
	UsedFor      string `json:"usedFor,omitempty"`
	Description  string `json:"description,omitempty"`
	URL          string `json:"url,omitempty"`
	Capabilities []job  `json:"capabilities"`
	// Ask is the body of createMyRequest that asks for it, without the
	// person's own words; nil for an app they open already.
	Ask *createRequest `json:"ask,omitempty"`
	// Request is their open request for it.
	Request string `json:"request,omitempty"`
}

// requestFor is one way to fill for and groups of a request.
type requestFor struct {
	For    string   `json:"for"`
	Groups []string `json:"groups,omitempty"`
	Title  string   `json:"title" said:"platform,Ours"`
	// Ours is false for a group, whose name it is.
	Ours bool `json:"-"`
}

// findSoftware answers what does the job a person names: what they may
// open, what runs but is closed to them, and what the catalog has. So
// nobody asks for a second app where one is there (E-464, E-494).
func (s *Server) findSoftware(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := aPerson(c); err != nil {
		return err
	}
	ctx := r.Context()
	asks := wanted(r)
	if asks == nil {
		return errorf(http.StatusBadRequest, "for: what the person wants to do, or the product they name; listMyApps has every app they may open")
	}
	now, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	does, err := s.jobs(ctx)
	if err != nil {
		return err
	}
	named, err := s.namedHere(ctx)
	if err != nil {
		return err
	}
	mine := map[string]string{} // target to open request
	for i := range now.reqs {
		if q := &now.reqs[i]; q.Open() && q.Spec.Person.ID == c.ID {
			mine[now.target(q).key(q)] = q.Name
		}
	}
	out := struct {
		Items     []software    `json:"items"`
		Audiences []requestFor  `json:"audiences"`
		Ask       createRequest `json:"ask"`
	}{Items: []software{}, Audiences: audiencesOf(c, now.apps, s.groupTitles(ctx)), Ask: createRequest{Kind: cellv1.RequestApp}}
	runs := map[string]bool{}
	for _, name := range now.names {
		a := now.apps[name]
		if a.Status.URL == "" || !mapped(a) {
			continue
		}
		for i := range now.entries {
			if sameSource(&now.entries[i].Spec, &a.Spec) {
				runs[now.entries[i].Name] = true
			}
		}
		jobs := does(a).seenBy(&Caller{Role: RoleNone}).Capabilities
		byName := named(a)
		if !asks(a, jobs, now.entries) && !byName {
			continue
		}
		it := software{State: softwareOpen, Name: a.Name, Title: titleOf(a), UsedFor: now.usedFor(a), Capabilities: jobs, URL: a.Status.URL}
		ok, err := s.opens(ctx, c.Username, a)
		wait := aboutOne(err) // it is there and just gets its sign-in: nobody can ask for it now
		if wait {
			ok, err = s.meantFor(ctx, a, c.Username, c.Groups), nil
			it.Description = say.In(languageOf(ctx), "It is just being changed. Try again in a few minutes.")
		}
		if err != nil {
			return err
		}
		if !ok {
			if !nameable(a) && !calledSo(r, a) && !byName {
				continue
			}
			it.State, it.URL, it.Ask = softwareClosed, "", &createRequest{Kind: cellv1.RequestAccess, App: a.Name}
			it.Request = mine[target{Way: wayAccess, App: a}.key(nil)]
			if wait {
				it.Ask = nil
			}
		}
		out.Items = append(out.Items, it)
	}
	for i := range now.entries {
		e := &now.entries[i]
		jobs := jobsOf(catalogJobs(e))
		if runs[e.Name] || !asks(e, jobs, now.entries) {
			continue
		}
		out.Items = append(out.Items, software{State: softwareAvailable, Name: e.Name, Title: titleOf(e), UsedFor: now.usedFor(e), Capabilities: jobs,
			Description: entryWords(e, languageOf(ctx)).Description, Ask: &createRequest{Kind: cellv1.RequestApp, Catalog: e.Name},
			Request: mine[target{Way: wayCatalog, Entry: e}.key(nil)]})
	}
	order := []string{softwareOpen, softwareClosed, softwareAvailable}
	slices.SortStableFunc(out.Items, func(a, b software) int {
		return cmp.Or(slices.Index(order, a.State)-slices.Index(order, b.State), strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)))
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// opens is whether the person gets into a now: its login lets them, and it
// does not wait for an admin's first setup. An app without a login is open.
func (s *Server) opens(ctx context.Context, username string, a *cellv1.App) (bool, error) {
	if a.Spec.Open() && len(a.Spec.Access.Groups) > 0 && !a.Spec.Guarded() {
		return false, nil // nobody can check its groups
	}
	return s.mayUse(ctx, username, a)
}

// nameable is whether staff who may not open a hear of it by its job: a
// company app that is more than a tool of those who run the cell.
func nameable(a *cellv1.App) bool {
	return mapped(a) && a.Status.URL != "" && (len(a.Spec.Access.Groups) == 0 || slices.ContainsFunc(a.Spec.Access.Groups, ofCompany))
}

// calledSo is whether the caller asks for a by its own name: they know of it
// then, and "it is not here" would be wrong and bring it in twice (E-937).
func calledSo(r *http.Request, a *cellv1.App) bool {
	return namedIn(r.URL.Query().Get("for"), a)
}

func namedIn(text string, a *cellv1.App) bool {
	return mapped(a) && a.Status.URL != "" && (capability.Names(text, a.Name) || capability.Names(text, a.Spec.Title))
}

// namedHere tells which apps the person named in the conversation whose agent
// asks (E-945). An agent looks with words of its own ("survey poll" for "I
// need Team Pulse"): what the person called by its name is found all the same.
// None for a call no agent makes.
func (s *Server) namedHere(ctx context.Context) (func(*cellv1.App) bool, error) {
	name := agentsTask(ctx)
	if name == "" {
		return func(*cellv1.App) bool { return false }, nil
	}
	wrote, _, err := s.wrote(ctx, name)
	return func(a *cellv1.App) bool {
		return slices.ContainsFunc(wrote, func(text string) bool { return namedIn(text, a) })
	}, err
}

// ofCompany is whether a group is the company's, not one of the cell's own
// for its roles.
func ofCompany(g string) bool { return !strings.HasPrefix(g, "cell-") }

func titleOf(a *cellv1.App) string { return cmp.Or(a.Spec.Title, a.Name) }

// toldApart is what a is called where c decides about it: its title, and its
// name beside it when another app of apps has the same one, as a copy to try
// things on has (E-1496). That is an app c can know of: nobody learns from it
// what somebody else calls what they made for themselves.
func toldApart(c *Caller, a *cellv1.App, apps []cellv1.App) string {
	title, role := titleOf(a), roleAs(c)
	if slices.ContainsFunc(apps, func(o cellv1.App) bool {
		knows := role == RoleAdmin || role == RoleAgent || o.Spec.Owner == "" && rank[role] >= rank[RoleViewer] || o.Spec.Owner != "" && o.Spec.Owner == c.Username
		return knows && o.Name != a.Name && strings.EqualFold(titleOf(&o), title)
	}) {
		return strings.Join([]string{title, "(" + a.Name + ")"}, " ") // a name, no sentence with a German one
	}
	return title
}

// toldApart is toldApart among all apps of the cell.
func (s *Server) toldApart(ctx context.Context, c *Caller, a *cellv1.App) (string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return "", err
	}
	return toldApart(c, a, apps.Items), nil
}

// calledTo is how the platform calls a when it turns username away: what
// somebody else made for themselves only by the name they asked with, as its
// title is none of their business.
func calledTo(username string, a *cellv1.App) string {
	if a.Spec.Owner != "" && a.Spec.Owner != username {
		return a.Name
	}
	return titleOf(a)
}

// calledApart is calledTo for what c decides about: no other app here is called
// the same.
func (s *Server) calledApart(ctx context.Context, c *Caller, a *cellv1.App) string {
	if title := calledTo(c.Username, a); title == a.Name {
		return title
	}
	title, err := s.toldApart(ctx, c, a)
	if err != nil {
		return a.Name // which nothing else has
	}
	return title
}

// audiencesOf are those c may ask for: themselves, groups they are in, all.
func audiencesOf(c *Caller, apps map[string]*cellv1.App, titles map[string]string) []requestFor {
	out := []requestFor{{For: "me", Title: "Just me", Ours: true}}
	for _, g := range c.Groups {
		// Who opens one app one by one is no group to ask for.
		m := singlesName.FindStringSubmatch(g)
		if own := m != nil && apps[m[1]] != nil && slices.Contains(apps[m[1]].Spec.Access.Groups, g); ofCompany(g) && !own {
			out = append(out, requestFor{For: "groups", Groups: []string{g}, Title: cmp.Or(titles[g], g)})
		}
	}
	return append(out, requestFor{For: "everyone", Title: "Everyone in the company", Ours: true})
}

// --- the person's view ------------------------------------------------------

// requestedApp is the app a request is about or led to.
type requestedApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// URL is where to open it, once the person may.
	URL string `json:"url,omitempty"`
}

type requestMessage struct {
	At time.Time `json:"at"`
	// From is you, the person who asked, or admin.
	From string `json:"from"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// myRequest is a request as the person who sent it sees it.
type myRequest struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title" said:"platform,Ours"`
	Ours  bool   `json:"-"` // see titledByUs
	State string `json:"state"`
	// Says is the state in a sentence to show as it is, Next what the
	// person can do now.
	Says string   `json:"says" said:"platform"`
	Next []string `json:"next"`
	// Why is the reason of a no.
	Why string `json:"why,omitempty" said:"mixed"`
	// Deciders are the people who can say yes, by name, while it waits for
	// one: without the person themselves.
	Deciders []string      `json:"deciders,omitempty"`
	App      *requestedApp `json:"app,omitempty"`
	What     string        `json:"what,omitempty"`
	For      string        `json:"for"`
	Groups   []string      `json:"groups,omitempty"`
	Until    string        `json:"until,omitempty"`
	Product  string        `json:"product,omitempty"`
	// Catalog is the entry of the catalog it is about, by name: its logo,
	// before there is an app.
	Catalog string           `json:"catalog,omitempty"`
	Message []requestMessage `json:"messages"`
	// Others is how many more people asked for the same.
	Others    int       `json:"others"`
	CreatedAt time.Time `json:"createdAt"`
	ChangedAt time.Time `json:"changedAt"`
}

func (n *requestsNow) mine(q *cellv1.Request) myRequest {
	who := n.who()
	v := myRequest{ID: q.Name, Kind: q.Spec.Kind, Title: n.title(q), Ours: titledByUs(q), State: q.Status.State, Why: q.Status.Why, What: q.Spec.What, For: q.Spec.For,
		Groups: q.Spec.Groups, Until: q.Spec.Until, Product: q.Spec.Product, Catalog: cmp.Or(q.Spec.Catalog, foundCatalog(q)), Message: messagesOf(q, who), Next: []string{},
		CreatedAt: q.CreationTimestamp.UTC(), ChangedAt: q.Status.ChangedAt.UTC()}
	if a := n.apps[cmp.Or(q.Status.App, q.Spec.App)]; a != nil {
		v.App = &requestedApp{Name: a.Name, Title: n.called(a)}
		if q.Status.State == cellv1.RequestReady {
			v.App.URL = a.Status.URL
		}
	}
	people := map[string]bool{}
	for _, o := range n.group(q) {
		if o.Spec.Person.ID != q.Spec.Person.ID {
			people[o.Spec.Person.ID] = true
		}
	}
	v.Others = len(people)
	switch q.Status.State {
	case cellv1.RequestSent:
		v.Deciders, v.Next = who.others(q.Spec.Person.Name), []string{"add", "withdraw"}
		v.Says = "Sent. " + whoDecides(v.Deciders, slices.Contains(who.admins, q.Spec.Person.Name))
	case cellv1.RequestLooking:
		v.Deciders, v.Next = who.others(q.Spec.Person.Name), []string{"add", "withdraw"}
		v.Says = "It is being looked at. " + whoDecides(v.Deciders, slices.Contains(who.admins, q.Spec.Person.Name))
		if q.Status.Failed != "" {
			v.Says = "Setting it up did not work at the first try. An admin looks at it again."
		}
	case cellv1.RequestQuestion:
		v.Says, v.Next = "There is a question for you.", []string{"answer", "withdraw"}
		for _, m := range slices.Backward(v.Message) {
			if m.From == "admin" {
				v.Says = m.Name + " asks: " + m.Text
				break
			}
		}
	case cellv1.RequestApproved:
		v.Says = "Approved. It goes on by itself, and you hear when it is ready."
	case cellv1.RequestSetup:
		v.Says = "Approved, and being set up now. You hear when it is ready."
	case cellv1.RequestReady:
		v.Says, v.Next = v.Title+" is ready.", []string{"open"}
		if v.App != nil {
			v.Says = "You can open " + v.App.Title + " now."
		}
	case cellv1.RequestDeclined:
		v.Says = "Declined: " + q.Status.Why
	case cellv1.RequestWithdrawn:
		v.Says = cmp.Or(q.Status.Why, "You withdrew it.")
	}
	return v
}

// whoDecides says who says yes or no, and what comes after a yes. An admin who
// asks can do it themselves.
func whoDecides(names []string, admin bool) string {
	who := "An admin of your company decides about it."
	switch {
	case admin:
		who = "You are an admin and can decide about it yourself."
	case len(names) > 0:
		who = oneOf(names) + " decides about it."
	}
	return who + " Once it is approved, the rest happens by itself, and you hear of it."
}

func messagesOf(q *cellv1.Request, who team) []requestMessage {
	out := []requestMessage{}
	for _, m := range q.Status.Messages {
		from := "you"
		if m.Admin {
			from = "admin"
		}
		out = append(out, requestMessage{At: m.At.UTC(), From: from, Name: who.called(m.By), Text: m.Text})
	}
	return out
}

// --- operations -------------------------------------------------------------

type createRequest struct {
	Kind string `json:"kind"`
	// What they want to do with it.
	What    string   `json:"what,omitempty"`
	For     string   `json:"for,omitempty"`
	Groups  []string `json:"groups,omitempty"`
	Until   string   `json:"until,omitempty"`
	Product string   `json:"product,omitempty"`
	Catalog string   `json:"catalog,omitempty"`
	App     string   `json:"app,omitempty"`
}

// createMyRequest sends a request: for something new, for access to an app
// that runs, or to share their own (E-494).
func (s *Server) createMyRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := aPerson(c); err != nil {
		return err
	}
	var req createRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	spec := cellv1.RequestSpec{Kind: req.Kind, Person: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Via: viaOf(c),
		What: strings.TrimSpace(req.What), For: cmp.Or(req.For, "me"), Groups: req.Groups, Until: req.Until, Product: strings.TrimSpace(req.Product)}
	if n := utf8.RuneCountInString(spec.What); n > maxRequestText {
		return errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d are the most. | Say it shorter.", n, maxRequestText)
	}
	if utf8.RuneCountInString(spec.Product) > 300 || strings.ContainsAny(spec.Product, "\r\n") {
		return errorf(http.StatusBadRequest, "The product does not fit | A name or a link goes here, on one line of at most 300 characters. | Shorten it.")
	}
	switch spec.For {
	case "me", "everyone":
		if len(spec.Groups) > 0 {
			return errorf(http.StatusBadRequest, "groups: only with for groups")
		}
	case "groups":
		if len(spec.Groups) == 0 {
			return errorf(http.StatusBadRequest, "Nobody is chosen yet | An app needs at least one group that opens it. | Choose one. | raw: findSoftware lists those you may name")
		}
		for _, g := range spec.Groups {
			if !ofCompany(g) || !slices.Contains(c.Groups, g) {
				return errorf(http.StatusBadRequest, "You are not in %s | You can ask only for your own groups. | Say in your own words who else needs it.", s.titled(ctx)([]string{g})[0])
			}
		}
	default:
		return errorf(http.StatusBadRequest, "for: me, groups or everyone")
	}
	if spec.Until != "" {
		if d, err := time.Parse(time.DateOnly, spec.Until); err != nil || d.AddDate(0, 0, 2).Before(s.now()) {
			return errorf(http.StatusBadRequest, "This day is over | It should be one to come. | Pick a later day.")
		}
	}
	now, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	if req.Kind != cellv1.RequestApp && (req.Catalog != "" || req.Product != "") || req.Kind == cellv1.RequestApp && req.App != "" {
		return errorf(http.StatusBadRequest, "app goes with kind access or share, catalog and product with kind app")
	}
	switch a := now.apps[req.App]; req.Kind {
	case cellv1.RequestApp:
		if spec.What == "" && spec.Product == "" && req.Catalog == "" {
			return errorf(http.StatusBadRequest, "Say what you need it for | Then the right thing comes back. | A few words are enough.")
		}
		if req.Catalog != "" {
			e, err := s.catalogEntry(req.Catalog)
			if err != nil {
				return err
			}
			spec.Catalog = e.Name
			if a := now.running(e); a != nil {
				ok, err := s.opens(ctx, c.Username, a)
				if err != nil {
					return err
				}
				if ok {
					return errorf(http.StatusConflict, "You can open %s already | It is at %s. | Open it.", now.called(a), a.Status.URL)
				}
				if mapped(a) {
					return errorf(http.StatusConflict, "%s runs here already | You only cannot open it yet. | Ask for access to it instead of a new app. | raw: ask with kind access and app %s", now.called(a), a.Name)
				}
			}
		}
	case cellv1.RequestAccess:
		if a == nil {
			return errorf(http.StatusNotFound, "There is no such app | None here is called %q. It has another name, or was removed. | See what runs under Apps (listApps)", req.App)
		}
		ok, err := s.opens(ctx, c.Username, a)
		if err != nil && (mapped(a) || a.Spec.Owner == c.Username || !aboutOne(err)) {
			return err
		}
		if ok && a.Spec.IsAssistant() {
			return errorf(http.StatusConflict, "%s is your own assistant | You write to it by mail or on your start page. | Write to it.", now.called(a))
		}
		if ok {
			return errorf(http.StatusConflict, "You can open %s already | It is at %s. | Open it.", now.called(a), a.Status.URL)
		}
		if !mapped(a) || a.Status.URL == "" {
			return errorf(http.StatusNotFound, "There is no such app | None here is called %q. It has another name, or was removed. | See what runs under Apps (listApps)", req.App)
		}
		spec.App, spec.AppUID = a.Name, string(a.UID)
	case cellv1.RequestShare:
		if a == nil || a.Spec.Owner != c.Username || !a.DeletionTimestamp.IsZero() {
			return errorf(http.StatusNotFound, "You have no such app of your own | %q belongs to someone else, or is gone. | See what is yours under Your own apps. | raw: listMyApps marks yours with personal", req.App)
		}
		if spec.For == "me" {
			return errorf(http.StatusBadRequest, "%s is yours already | You asked to share it, but not with whom. | Choose some groups or everyone.", now.called(a))
		}
		if a.Spec.IsAssistant() {
			return errorf(http.StatusBadRequest, "%s is for you alone | It is your assistant and knows your mail and your notes. | A colleague can get one of their own.", now.called(a))
		}
		spec.App, spec.AppUID = a.Name, string(a.UID)
	default:
		return errorf(http.StatusBadRequest, "kind: app (something new), access (an app that runs but is closed to you) or share (your own app, for the company)")
	}
	q := &cellv1.Request{ObjectMeta: metav1.ObjectMeta{GenerateName: "request-"}, Spec: spec}
	unlock, err := s.lock(r.Context(), lockRequests)
	if err != nil {
		return err
	}
	defer unlock()
	// Read again under the lock: a call made in parallel may have added one.
	if now, err = s.requestsNow(ctx); err != nil {
		return err
	}
	open, key := 0, now.target(q).key(q)
	for i := range now.reqs {
		o := &now.reqs[i]
		if o.Spec.Person.ID != c.ID || !o.Open() && !o.Runs() {
			continue
		}
		if now.target(o).key(o) == key && !strings.HasPrefix(key, "own/") {
			return errorf(http.StatusConflict, "You asked for this already | Your request is on its way. | Look at it under your requests. | raw: request %s is %s", o.Name, o.Status.State)
		}
		if o.Open() {
			open++
		}
	}
	if open >= maxOpenRequests {
		return errorf(http.StatusConflict, "You have %d requests open already | That is the most one person can have at a time. | Add this to one of them, or withdraw one first.", open)
	}
	if err := s.Kube.Create(ctx, q); err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	q.Status.State = cellv1.RequestSent
	if err := s.putRequest(ctx, q); err != nil {
		// Without a state it would show nowhere: it never was.
		_ = s.Kube.Delete(context.WithoutCancel(ctx), q)
		return err
	}
	s.kickRequests()
	affects(ctx, "request/"+q.Name)
	actionDetail(ctx, q.Spec.Kind)
	now.reqs = append(now.reqs, *q)
	writeJSON(w, http.StatusCreated, now.mine(q))
	return nil
}

// viaOf names the tool c asks through.
func viaOf(c *Caller) string {
	switch c.Via {
	case ViaApp:
		return "app/" + c.App
	case ViaAssistant:
		return ViaAssistant
	}
	return ""
}

// maxRequestPage is the most requests one answer lists.
const maxRequestPage = 100

// listMyRequests lists the caller's requests in the order of their last
// change: from the start, or from a cursor what changed since.
func (s *Server) listMyRequests(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := aPerson(c); err != nil {
		return err
	}
	q := r.URL.Query()
	limit := maxRequestPage
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxRequestPage {
			return errorf(http.StatusBadRequest, "limit: 1 to %d", maxRequestPage)
		}
		limit = n
	}
	var after time.Time
	if v := q.Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 36, 64)
		if err != nil {
			return errorf(http.StatusBadRequest, "after: the cursor of an earlier answer")
		}
		after = time.UnixMicro(n)
	}
	now, err := s.requestsNow(r.Context())
	if err != nil {
		return err
	}
	out := struct {
		Items []myRequest `json:"items"`
		// Cursor is where the next call goes on, also when nothing is left.
		Cursor string `json:"cursor"`
		More   bool   `json:"more"`
	}{Items: []myRequest{}, Cursor: q.Get("after")}
	for i := range now.reqs { // in the order of their last change
		x := &now.reqs[i]
		if x.Spec.Person.ID != c.ID || !x.Status.ChangedAt.After(after) {
			continue
		}
		if len(out.Items) == limit {
			out.More = true
			break
		}
		out.Items, out.Cursor = append(out.Items, now.mine(x)), cursorOf(x)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func cursorOf(q *cellv1.Request) string {
	return strconv.FormatInt(q.Status.ChangedAt.UnixMicro(), 36)
}

// myOwn is the caller's request the path names: another person's is none.
func (n *requestsNow) myOwn(c *Caller, id string) (*cellv1.Request, error) {
	for i := range n.reqs {
		if q := &n.reqs[i]; q.Name == id && q.Spec.Person.ID == c.ID {
			return q, nil
		}
	}
	return nil, errorf(http.StatusNotFound, "You have no such request | It was withdrawn, or belongs to someone else. | Look at your open requests. | raw: %q", id)
}

func (s *Server) getMyRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if err := aPerson(c); err != nil {
		return err
	}
	now, err := s.requestsNow(r.Context())
	if err != nil {
		return err
	}
	q, err := now.myOwn(c, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, now.mine(q))
	return nil
}

// answerMyRequest answers the question of an open request, or adds to it.
func (s *Server) answerMyRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	text, err := requestText(req.Text)
	if err != nil {
		return err
	}
	return s.onMine(w, r, c, func(q *cellv1.Request) error {
		if err := addMessage(q, cellv1.RequestMessage{At: metav1.NewTime(s.now()), By: c.Username, Text: text}); err != nil {
			return err
		}
		if q.Status.State == cellv1.RequestQuestion {
			q.Status.State = cellv1.RequestLooking
		}
		return nil
	})
}

func (s *Server) withdrawMyRequest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.onMine(w, r, c, func(q *cellv1.Request) error {
		q.Status.State = cellv1.RequestWithdrawn
		return nil
	})
}

// onMine changes an open request of the caller and answers with it.
func (s *Server) onMine(w http.ResponseWriter, r *http.Request, c *Caller, change func(*cellv1.Request) error) error {
	if err := aPerson(c); err != nil {
		return err
	}
	ctx := r.Context()
	now, err := s.requestsNow(ctx)
	if err != nil {
		return err
	}
	if _, err := now.myOwn(c, r.PathValue("id")); err != nil {
		return err
	}
	if _, err := s.changeRequest(ctx, r.PathValue("id"), func(q *cellv1.Request) error {
		if !q.Open() {
			return errorf(http.StatusConflict, "This request is closed | Nothing can be added or withdrawn. | Make a new one if something is still open. | raw: request %s is %s", q.Name, q.Status.State)
		}
		return change(q)
	}); err != nil {
		return err
	}
	s.kickRequests()
	affects(ctx, "request/"+r.PathValue("id"))
	return s.getMyRequest(w, r, c)
}

func requestText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n == 0 || n > maxRequestText {
		return "", errorf(http.StatusBadRequest, "Your message does not fit | It has 1 to %d characters. | Write a few words.", maxRequestText)
	}
	return s, nil
}

func addMessage(q *cellv1.Request, m cellv1.RequestMessage) error {
	if len(q.Status.Messages) >= maxRequestMessages {
		return errorf(http.StatusConflict, "This conversation is full | A request holds %[2]d messages at most. | Make a new request for what is still open. | raw: request %[1]s", q.Name, maxRequestMessages)
	}
	q.Status.Messages = append(q.Status.Messages, m)
	return nil
}

// --- the store --------------------------------------------------------------

// changeRequest changes the status of request id, again on a conflict, and
// gives the change its place in the order people follow.
func (s *Server) changeRequest(ctx context.Context, id string, change func(*cellv1.Request) error) (*cellv1.Request, error) {
	unlock, err := s.lock(ctx, lockRequests)
	if err != nil {
		return nil, err
	}
	defer unlock()
	q, err := s.onRequest(ctx, id, func(q *cellv1.Request) error {
		if err := change(q); err != nil {
			return err
		}
		return s.stamp(ctx, q)
	})
	return q, err
}

// onRequest changes what the platform keeps beside the person's view.
func (s *Server) onRequest(ctx context.Context, id string, change func(*cellv1.Request) error) (*cellv1.Request, error) {
	var q cellv1.Request
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: id}, &q); err != nil {
			if apierrors.IsNotFound(err) {
				return errorf(http.StatusNotFound, "This request is not there any more | It was withdrawn, or the link is old. | Look at your open requests. | raw: %q", id)
			}
			return err
		}
		if err := change(&q); err != nil {
			return err
		}
		err := s.Kube.Status().Update(ctx, &q)
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	})
	return &q, err
}

// putRequest writes the status of a request just made; the caller holds
// the lock.
func (s *Server) putRequest(ctx context.Context, q *cellv1.Request) error {
	if err := s.stamp(ctx, q); err != nil {
		return err
	}
	return s.Kube.Status().Update(ctx, q)
}

// stamp gives q a time of change later than that of every request, so a
// cursor never passes one by. The caller holds lockRequests, in every API
// process.
func (s *Server) stamp(ctx context.Context, q *cellv1.Request) error {
	// Read every time: another API process may have stamped one since.
	var list cellv1.RequestList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	last := time.UnixMicro(1)
	for _, o := range list.Items {
		if o.Status.ChangedAt.After(last) {
			last = o.Status.ChangedAt.Time
		}
	}
	t := s.now().Truncate(time.Microsecond)
	if !t.After(last) {
		t = last.Add(time.Microsecond)
	}
	q.Status.ChangedAt = metav1.NewMicroTime(t)
	return nil
}

// --- what a request stands for ----------------------------------------------

// The ways a yes is carried out (RequestDecision.Way).
const (
	wayCatalog = "catalog"
	wayAccess  = "access"
	wayShare   = "share"
	waySource  = "source"
)

// requestsNow is what requests are read against: each other, the apps and
// the catalog.
type requestsNow struct {
	reqs    []cellv1.Request // by their last change, oldest first
	apps    map[string]*cellv1.App
	names   []string // of apps, sorted
	entries []cellv1.App
	// who are the people, asked for once somebody's name is needed.
	who func() team
	// lang is the language the answer is read in.
	lang string
}

// in is n for who reads lang: they know an app by the word on its tile there.
func (n *requestsNow) in(lang string) *requestsNow {
	theirs := *n
	theirs.lang = lang
	return &theirs
}

func (s *Server) requestsNow(ctx context.Context) (*requestsNow, error) {
	var reqs cellv1.RequestList
	if err := s.Kube.List(ctx, &reqs); err != nil {
		return nil, err
	}
	return s.requestsFrom(ctx, reqs)
}

// requestsFrom is requestsNow for requests already read.
func (s *Server) requestsFrom(ctx context.Context, reqs cellv1.RequestList) (*requestsNow, error) {
	n := &requestsNow{apps: map[string]*cellv1.App{}, who: sync.OnceValue(func() team { return s.team(ctx) }), lang: languageOf(ctx)}
	var err error
	if n.entries, err = s.catalog(); err != nil {
		return nil, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	for i := range apps.Items {
		n.apps[apps.Items[i].Name], n.names = &apps.Items[i], append(n.names, apps.Items[i].Name)
	}
	slices.Sort(n.names)
	// One without a state is being written right now.
	n.reqs = slices.DeleteFunc(reqs.Items, func(q cellv1.Request) bool { return q.Status.State == "" })
	slices.SortFunc(n.reqs, func(a, b cellv1.Request) int { return a.Status.ChangedAt.Compare(b.Status.ChangedAt.Time) })
	return n, nil
}

// running is the company app installed from a catalog entry, nil for none.
func (n *requestsNow) running(e *cellv1.App) *cellv1.App {
	for _, name := range n.names {
		if a := n.apps[name]; mapped(a) && sameSource(&e.Spec, &a.Spec) {
			return a
		}
	}
	return nil
}

// target is what a request stands for, by rule; Way is empty while nobody
// knows.
type target struct {
	Way    string
	App    *cellv1.App
	Entry  *cellv1.App
	Source *cellv1.RequestSource
}

// target resolves q: the app it names, the catalog entry it or its product
// names, the only one of the catalog that does the job, or what the agent
// found. A catalog app that runs already is asked for access.
func (n *requestsNow) target(q *cellv1.Request) target {
	switch q.Spec.Kind {
	case cellv1.RequestAccess, cellv1.RequestShare:
		way := wayAccess
		if q.Spec.Kind == cellv1.RequestShare {
			way = wayShare
		}
		if a := n.apps[q.Spec.App]; a != nil && string(a.UID) == q.Spec.AppUID {
			return target{Way: way, App: a}
		}
		return target{}
	}
	var e *cellv1.App
	named := cmp.Or(q.Spec.Catalog, foundCatalog(q))
	for i := range n.entries {
		if x := &n.entries[i]; x.Name == named || named == "" && q.Spec.Product != "" && (capability.Names(q.Spec.Product, x.Name) || capability.Names(q.Spec.Product, titleOf(x))) {
			e = x
			break
		}
	}
	if f := q.Status.Found; e == nil && f != nil && f.Source != nil {
		return target{Way: waySource, Source: f.Source}
	}
	// One that runs is no answer to words alone: findSoftware showed it to
	// them, and they asked all the same.
	if does := n.choices(q); e == nil && q.Spec.Product == "" && len(does) == 1 && n.running(does[0]) == nil {
		e = does[0]
	}
	if e == nil {
		return target{}
	}
	if a := n.running(e); a != nil {
		return target{Way: wayAccess, App: a}
	}
	return target{Way: wayCatalog, Entry: e}
}

func foundCatalog(q *cellv1.Request) string {
	if q.Status.Found == nil {
		return ""
	}
	return q.Status.Found.Catalog
}

// choices are the catalog's apps that do the job q describes.
func (n *requestsNow) choices(q *cellv1.Request) []*cellv1.App {
	ids := capability.For(q.Spec.What + " " + q.Spec.Product)
	var out []*cellv1.App
	for i := range n.entries {
		if slices.ContainsFunc(catalogJobs(&n.entries[i]), func(id string) bool { return slices.Contains(ids, id) }) {
			out = append(out, &n.entries[i])
		}
	}
	return out
}

// key is the same for requests that ask for the same (E-494).
func (t target) key(q *cellv1.Request) string {
	switch {
	case t.App != nil:
		return t.Way + "/" + t.App.Name
	case t.Entry != nil:
		return t.Way + "/" + t.Entry.Name
	case t.Source != nil:
		return t.Way + "/" + strings.ToLower(strings.TrimSuffix(t.Source.URL, ".git"))
	case q != nil && q.Spec.Product != "":
		return "product/" + strings.ToLower(strings.Join(strings.Fields(q.Spec.Product), " "))
	case q != nil:
		return "own/" + q.Name
	}
	return ""
}

// group are the requests for the same as q, q among them: the open ones by
// what they ask for, those decided by the decision they share.
func (n *requestsNow) group(q *cellv1.Request) []*cellv1.Request {
	same := func(o *cellv1.Request) bool { return o.Name == q.Name }
	switch d := q.Status.Decision; {
	case q.Open():
		key := n.target(q).key(q)
		same = func(o *cellv1.Request) bool { return o.Open() && n.target(o).key(o) == key }
	case d != nil:
		same = func(o *cellv1.Request) bool {
			x := o.Status.Decision
			return o.Name == q.Name || !o.Open() && x != nil && x.At.Equal(&d.At) && x.ByID == d.ByID && x.App == d.App
		}
	}
	var out []*cellv1.Request
	for i := range n.reqs {
		if same(&n.reqs[i]) {
			out = append(out, &n.reqs[i])
		}
	}
	slices.SortStableFunc(out, func(a, b *cellv1.Request) int {
		return cmp.Or(a.CreationTimestamp.Compare(b.CreationTimestamp.Time), strings.Compare(a.Name, b.Name))
	})
	return out
}

// usedFor is the short word for what a, an app or an entry of the catalog, is
// for, in the reader's language.
func (n *requestsNow) usedFor(a *cellv1.App) string { return appWords(n.entries).usedFor(a, n.lang) }

// called names a in one go, for whoever knows only one of its names: what
// people call it and, beside that, the product, such as Passwords
// (Vaultwarden).
func (n *requestsNow) called(a *cellv1.App) string {
	word, title := n.usedFor(a), titleOf(a)
	if word == "" || strings.EqualFold(word, title) {
		return title
	}
	return word + " (" + title + ")"
}

// title names a request in a few words: the app, the product, or the start
// of what the person wrote.
func (n *requestsNow) title(q *cellv1.Request) string {
	return n.titled(q, cmp.Or(q.Spec.Product, begin(firstLine(q.Spec.What), 60), q.Spec.App, "An app"))
}

// titled is title with other where the platform knows no app for the
// request: a model reads "An app" there, never the person's words (E-496).
func (n *requestsNow) titled(q *cellv1.Request, other string) string {
	what := func() string {
		if a := n.apps[q.Status.App]; a != nil {
			return n.called(a)
		}
		switch t := n.target(q); {
		case t.App != nil:
			return n.called(t.App)
		case t.Entry != nil && (q.Spec.Catalog != "" || q.Spec.Product != "" || foundCatalog(q) != ""):
			return n.called(t.Entry)
		}
		return other
	}()
	switch q.Spec.Kind {
	case cellv1.RequestAccess:
		return "Access to " + what
	case cellv1.RequestShare:
		return what + " for the company"
	}
	return what
}

// titledByUs tells whether the title of a request has words of the platform
// around what it is for: alone, that is a name or the person's own words.
func titledByUs(q *cellv1.Request) bool {
	return q.Spec.Kind == cellv1.RequestAccess || q.Spec.Kind == cellv1.RequestShare
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

// count of people, such as "Ana and 2 others".
func people(names []string) string {
	switch {
	case len(names) == 0:
		return "nobody"
	case len(names) < 3:
		return cell.AndList(names)
	}
	return fmt.Sprintf("%s and %d others", names[0], len(names)-1)
}
