package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// What moves a request on without anyone (E-494, E-496): its preparation,
// the carrying out of a yes up to the running app, who left, and who hears
// of each step. All of it reads what is, so a restart loses nothing.

// requestWork is the requests' share of the Server.
type requestWork struct {
	kick chan struct{}
	once sync.Once
	// retry is, by listener (an app, or mail), when to try it again; only
	// the leader's loop (keepRequests) keeps it.
	mu    sync.Mutex
	retry map[string]tries
}

type tries struct {
	n    int
	next time.Time
}

func (s *Server) kicks() chan struct{} {
	s.requests.once.Do(func() { s.requests.kick = make(chan struct{}, 1) })
	return s.requests.kick
}

// kickRequests has the next round start now, in the pod that leads.
func (s *Server) kickRequests() {
	s.tellPods(context.Background(), toldRequests)
}

// requestsKept is how long a closed request stays on record.
const requestsKept = 365 * 24 * time.Hour

// keepRequests moves requests on until ctx ends: what runs at each tick,
// what waits for a decision once a minute and when somebody did something.
// ponytail: reads the cell every few seconds while a request runs; watches
// of requests, changes and deploys once that shows in the cluster's load.
func (s *Server) keepRequests(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var looked time.Time
	ctx = context.WithValue(ctx, looksOver{}, true)
	for all := true; ; {
		if all = all || time.Since(looked) > time.Minute; all {
			looked = time.Now()
		}
		if err := cell.Try(ctx, func(ctx context.Context) error { return s.moveRequests(ctx, all) }); err != nil && ctx.Err() == nil {
			s.log().Error("moving requests on", "error", err)
		}
		if err := cell.Try(ctx, s.tellRequests); err != nil && ctx.Err() == nil {
			s.log().Error("telling of requests", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			all = false
		case <-s.kicks():
			all = true
		}
	}
}

// anyRequest is the requests now when one is what f looks for, nil when not,
// so a round with nothing to do reads nothing else.
func (s *Server) anyRequest(ctx context.Context, f func(*cellv1.Request) bool) (*requestsNow, error) {
	var list cellv1.RequestList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(list.Items, func(q cellv1.Request) bool { return f(&q) }) {
		return nil, nil
	}
	return s.requestsFrom(ctx, list)
}

// moveRequests is one round over the requests that run, with all over every
// one.
func (s *Server) moveRequests(ctx context.Context, all bool) error {
	now, err := s.anyRequest(ctx, func(q *cellv1.Request) bool { return all || q.Runs() })
	if err != nil || now == nil {
		return err
	}
	var errs []error
	users := sync.OnceValues(func() ([]keycloak.User, error) {
		u, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return nil, identityError(err)
		}
		return u, nil
	})
	prepared := map[string]bool{}
	for i := range now.reqs {
		switch q := &now.reqs[i]; {
		case q.Runs():
			errs = append(errs, s.carryOut(ctx, now, q, users))
		case q.Open() && all:
			errs = append(errs, s.moveOpen(ctx, now, q, users, prepared))
		case all && s.now().Sub(q.Status.ChangedAt.Time) > requestsKept:
			errs = append(errs, client.IgnoreNotFound(s.Kube.Delete(ctx, q)))
		case all && q.Status.Deploy != "":
			errs = append(errs, s.dropRead(ctx, now, q))
		}
	}
	return errors.Join(errs...)
}

// dropRead ends the reading of a source nobody waits for any more: its
// request closed without starting it.
func (s *Server) dropRead(ctx context.Context, now *requestsNow, q *cellv1.Request) error {
	if slices.ContainsFunc(now.reqs, func(o cellv1.Request) bool {
		return o.Status.Deploy == q.Status.Deploy && (o.Open() || o.Runs())
	}) {
		return nil
	}
	var d cellv1.Deploy
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: q.Status.Deploy}, &d); err != nil {
		return client.IgnoreNotFound(err)
	}
	if d.Spec.Start != nil || d.Spec.Cancelled || d.Status.Stage == cellv1.DeployFailed {
		return nil
	}
	d.Spec.Cancelled = true
	return s.Kube.Update(ctx, &d) // a conflict: the next round
}

// movedTo has the requests that deploy old carried out follow the one an
// admin adjusted it to.
func (s *Server) movedTo(ctx context.Context, old, next string) error {
	var list cellv1.RequestList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	for _, q := range list.Items {
		if q.Status.Deploy != old {
			continue
		}
		if _, err := s.onRequest(ctx, q.Name, func(q *cellv1.Request) error { q.Status.Deploy = next; return nil }); err != nil {
			return err
		}
	}
	return nil
}

// everyone answers the cell's accounts, read once a round.
type everyone func() ([]keycloak.User, error)

// move changes a request as it was read: one that somebody changed since
// waits for the next round.
func (s *Server) move(ctx context.Context, seen *cellv1.Request, change func(*cellv1.Request)) error {
	_, err := s.changeRequest(ctx, seen.Name, func(q *cellv1.Request) error {
		if !q.Status.ChangedAt.Equal(&seen.Status.ChangedAt) {
			return errorf(http.StatusConflict, "This request moved on meanwhile | You see an older state. | Look at it again. | raw: request %s", q.Name)
		}
		change(q)
		return nil
	})
	var e *Error
	if errors.As(err, &e) && (e.Status == http.StatusConflict || e.Status == http.StatusNotFound) {
		return nil
	}
	return err
}

func activePerson(users []keycloak.User, id string) *keycloak.User {
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == id && u.Active && u.Removed == nil })
	if i < 0 {
		return nil
	}
	return &users[i]
}

// moveOpen closes what nobody has to decide any more, and has the agent
// look for what no rule knows.
func (s *Server) moveOpen(ctx context.Context, now *requestsNow, q *cellv1.Request, users everyone, prepared map[string]bool) error {
	all, err := users()
	if err != nil {
		return err
	}
	withdraw := func(why string) error {
		return s.move(ctx, q, func(q *cellv1.Request) { q.Status.State, q.Status.Why = cellv1.RequestWithdrawn, why })
	}
	person := activePerson(all, q.Spec.Person.ID)
	if person == nil {
		return withdraw("The account of who asked is locked or gone.")
	}
	t := now.target(q)
	if t.Way == "" && q.Spec.Kind != cellv1.RequestApp {
		return withdraw("The app " + q.Spec.App + " was removed.")
	}
	if t.Way == wayAccess {
		// An admin let them in another way, or the app came for someone else.
		ok, err := s.opens(ctx, person.Username, t.App)
		if err != nil || !ok || !runs(t.App) {
			return err
		}
		return s.move(ctx, q, func(q *cellv1.Request) { q.Status.State, q.Status.App = cellv1.RequestReady, t.App.Name })
	}
	if t.Way != "" || q.Spec.Kind != cellv1.RequestApp || q.Status.Task != "" || q.Status.Found != nil ||
		q.Spec.Product == "" && len(now.choices(q)) > 0 {
		return nil
	}
	// People who ask for the same are prepared once.
	key := t.key(q)
	if prepared[key] {
		return nil
	}
	prepared[key] = true
	g := now.group(q)
	if i := slices.IndexFunc(g, func(o *cellv1.Request) bool { return o.Status.Task != "" }); i >= 0 {
		return s.prepareWith(ctx, g, g[i].Status.Task)
	}
	ready, err := s.preparer(ctx)
	if err != nil || !ready {
		return err
	}
	task := requestTask(q)
	if err := s.Kube.Create(ctx, task); err != nil {
		return err
	}
	return s.prepareWith(ctx, g, task.Name)
}

// prepareWith notes the agent's task on each request of g that has none.
func (s *Server) prepareWith(ctx context.Context, g []*cellv1.Request, task string) error {
	for _, q := range g {
		if q.Status.Task != "" {
			continue
		}
		if err := s.move(ctx, q, func(q *cellv1.Request) {
			q.Status.Task = task
			if q.Status.State == cellv1.RequestSent {
				q.Status.State = cellv1.RequestLooking
			}
		}); err != nil {
			return err
		}
	}
	return nil
}

// preparer is whether an agent could prepare a request: one that takes
// them, and a model, or an assistant that comes by for it (E-893).
func (s *Server) preparer(ctx context.Context) (bool, error) {
	v, _, err := s.models(ctx)
	if err != nil {
		return false, err
	}
	if len(v.Providers) == 0 {
		if d, err := s.dutyHeld(ctx); err != nil || d == nil {
			return false, err
		}
	}
	var list cellv1.AgentList
	if err := s.Kube.List(ctx, &list); err != nil {
		return false, err
	}
	return slices.ContainsFunc(list.Items, func(a cellv1.Agent) bool { return !a.Spec.Paused && a.Spec.Takes(cellv1.TaskRequest, "") }), nil
}

// carryOut takes a yes one step further.
func (s *Server) carryOut(ctx context.Context, now *requestsNow, q *cellv1.Request, users everyone) error {
	d := q.Status.Decision
	if d == nil {
		return s.backToAdmin(ctx, q, "The decision is not on record.")
	}
	if d.Way == wayShare || d.Way == waySource {
		return s.carryDeploy(ctx, now, q, users)
	}
	if d.Change != "" {
		cr, err := s.change(ctx, d.Change)
		if err != nil {
			var e *Error
			if errors.As(err, &e) && e.Status == http.StatusNotFound {
				return s.backToAdmin(ctx, q, "Change "+d.Change+" is gone.")
			}
			return err
		}
		switch cr.Status.Phase {
		case cellv1.RunSucceeded:
		case cellv1.RunFailed, cellv1.RunRolledBack, cellv1.RunRejected:
			return s.backToAdmin(ctx, q, cmp.Or(cr.Status.Message, "Change "+d.Change+" did not go through."))
		default:
			return s.setRequest(ctx, q, cellv1.RequestSetup, "")
		}
	}
	return s.arrive(ctx, now, q, d.App, d.Change, users)
}

// runs is whether people can work in the app now. An install that failed
// leaves its app, so there is something to repair.
func runs(a *cellv1.App) bool { return a.Status.URL != "" && a.Status.Phase == cellv1.PhaseReady }

// letInWithin is how long the sign-in may take to let people into an app
// once the change that brought it is through.
const letInWithin = 10 * time.Minute

// arrive closes the request once the person gets into the app that change
// brought, or none when there was nothing to change.
func (s *Server) arrive(ctx context.Context, now *requestsNow, q *cellv1.Request, name, change string, users everyone) error {
	a := now.apps[name]
	if a == nil {
		return s.backToAdmin(ctx, q, "App "+name+" was removed.")
	}
	if !runs(a) || a.Spec.Guarded() {
		return s.setRequest(ctx, q, cellv1.RequestSetup, name)
	}
	ok, err := s.opens(ctx, q.Spec.Person.Name, a)
	if err != nil {
		return err
	}
	if !ok {
		all, err := users()
		if err != nil {
			return err
		}
		// Who got in just now is known once the cached answer is old. Who
		// left since never gets in: the app is there all the same.
		if activePerson(all, q.Spec.Person.ID) != nil {
			since := q.Status.Decision.At
			if change != "" {
				cr, err := s.change(ctx, change)
				if err != nil {
					return err
				}
				since = *cmp.Or(cr.Status.FinishedAt, &since)
			}
			if s.now().Sub(since.Time) < letInWithin {
				return s.setRequest(ctx, q, cellv1.RequestSetup, name)
			}
			if ok, err = s.Identity.CheckAccess(ctx, name, q.Spec.Person.Name); err != nil {
				return identityError(err)
			}
			if !ok {
				// The admin let others in. Which groups is not theirs to read.
				why := titleOf(a) + " runs now, but it is not open to you. Ask for access to it if you need it too."
				return s.move(ctx, q, func(q *cellv1.Request) {
					q.Status.State, q.Status.App, q.Status.Why = cellv1.RequestDeclined, name, why
				})
			}
		}
	}
	return s.setRequest(ctx, q, cellv1.RequestReady, name)
}

func (s *Server) setRequest(ctx context.Context, q *cellv1.Request, state, app string) error {
	if q.Status.State == state && (app == "" || q.Status.App == app) {
		return nil
	}
	return s.move(ctx, q, func(q *cellv1.Request) { q.Status.State, q.Status.App = state, cmp.Or(app, q.Status.App) })
}

// backToAdmin opens a request again whose yes did not work out, and the
// admins hear of it.
func (s *Server) backToAdmin(ctx context.Context, q *cellv1.Request, why string) error {
	return s.move(ctx, q, func(q *cellv1.Request) {
		q.Status.State, q.Status.Decision, q.Status.App, q.Status.Failed, q.Status.Told = cellv1.RequestLooking, nil, "", cut(why, 2000), false
	})
}

// carryDeploy starts the deploy an admin said yes to once the platform has
// read it, and approves its change in their name while it wants nothing
// past the app itself that they did not see (E-496).
func (s *Server) carryDeploy(ctx context.Context, now *requestsNow, q *cellv1.Request, users everyone) error {
	d := q.Status.Decision
	dep, err := s.deployOf(ctx, []*cellv1.Request{q})
	if err != nil {
		return err
	}
	if dep == nil {
		return s.backToAdmin(ctx, q, "What was read of it is gone.")
	}
	// The admin the rest is done for, nil once they are none any more.
	admin := func() (*Caller, error) {
		all, err := users()
		if err != nil {
			return nil, err
		}
		a := activePerson(all, d.ByID)
		if a == nil || RoleOf(a.Groups) != RoleAdmin {
			return nil, nil
		}
		return &Caller{Username: a.Username, ID: a.UID, Role: RoleAdmin, Groups: a.Groups}, nil
	}
	switch st := dep.Status.Stage; {
	case st == cellv1.DeployFailed || st == cellv1.DeployCancelled:
		return s.backToAdmin(ctx, q, cmp.Or(dep.Status.Summary, "It could not be set up."))
	case dep.Spec.Start == nil && st != cellv1.DeployUnderstood:
		return nil // still being read
	case dep.Spec.Start == nil:
		c, err := admin()
		if err != nil {
			return err
		}
		if c == nil {
			return s.backToAdmin(ctx, q, d.By+", who approved it, is no admin any more.")
		}
		if err := s.startRequested(ctx, c, now, q, dep); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Status < 500 && e.Status != http.StatusTooManyRequests {
				return s.backToAdmin(ctx, q, e.Error())
			}
			return err
		}
		return s.setRequest(ctx, q, cellv1.RequestSetup, "")
	case st == cellv1.DeployReady:
		return s.arrive(ctx, now, q, dep.Status.App, dep.Status.Change, users)
	case st == cellv1.DeployWaitingForApproval && dep.Status.Change != "" && dep.Spec.Start.ByID == d.ByID: // else another admin adjusted it
		if c, err := admin(); err != nil || c == nil {
			return err
		} else if err := s.approveWithin(ctx, c, q, dep); err != nil {
			return err
		}
	}
	return s.setRequest(ctx, q, cellv1.RequestSetup, "")
}

// startRequested starts a deploy as the admin's yes said: under the name
// the platform proposes, open to those the admin chose.
func (s *Server) startRequested(ctx context.Context, c *Caller, now *requestsNow, q *cellv1.Request, dep *cellv1.Deploy) error {
	name, err := s.freeName(ctx, now, dep)
	if err != nil {
		return err
	}
	g, dec := now.group(q), q.Status.Decision.DeepCopy()
	if dec.Group == "people" {
		if dec.Group, err = s.addUsers(ctx, name, nil, g); err != nil {
			return err
		}
		dec.Groups = append(dec.Groups, dec.Group)
	}
	if err := s.as(ctx, c, s.startDeploy, map[string]string{"name": dep.Name}, startRequest{Name: name, Mode: "company", Groups: dec.Groups}, nil); err != nil {
		return err
	}
	for _, o := range g {
		if _, err := s.onRequest(ctx, o.Name, func(q *cellv1.Request) error {
			q.Status.Decision, q.Status.Deploy = dec.DeepCopy(), dep.Name
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// freeName is the name the platform proposes for dep, with a number when an
// app has it, or left its data under it: a person's own app keeps its name
// next to the company's, and a new app never takes over another's data.
func (s *Server) freeName(ctx context.Context, now *requestsNow, dep *cellv1.Deploy) (string, error) {
	base := cmp.Or(dep.Status.Name, "app")
	name := base
	for i := 2; ; i++ {
		left, err := s.leftData(ctx, name)
		if err != nil || !left && now.apps[name] == nil {
			return name, err
		}
		n := fmt.Sprintf("-%d", i)
		name = strings.TrimRight(base[:min(len(base), 40-len(n))], "-") + n
	}
}

// approveWithin approves the install a yes led to, unless it wants more
// than its admin saw: then it waits under Changes as a question of its own.
func (s *Server) approveWithin(ctx context.Context, c *Caller, q *cellv1.Request, dep *cellv1.Deploy) error {
	cr, err := s.change(ctx, dep.Status.Change)
	if err != nil {
		return err
	}
	if cr.Spec.Approval.Decision != "" || cr.Spec.Action != "install" || cr.Spec.Patch == nil {
		return nil
	}
	if left, err := s.leftData(ctx, cr.Spec.App); err != nil || left {
		return err
	}
	var spec cellv1.AppSpec
	if err := json.Unmarshal(cr.Spec.Patch.Raw, &spec); err != nil {
		return fmt.Errorf("change %s: %w", cr.Name, err)
	}
	gets := slices.Clone(q.Status.Decision.Gets)
	if q.Status.Decision.Way == waySource {
		// What comes from the repository the admin saw.
		its := itsImages(dep, cr.Spec.App)
		if cr.Spec.Requester.Kind != "Agent" {
			its = append(its, repo(dep.Status.Image)) // the rules read it there
		}
		for _, image := range its {
			gets = append(gets, "image/"+image)
		}
	}
	if more := beyond(spec.Access.Subdomain, &spec, gets); len(more) > 0 {
		return nil
	}
	if in := q.Status.Decision.Groups; len(in) > 0 && (len(spec.Access.Groups) == 0 || slices.ContainsFunc(spec.Access.Groups, func(x string) bool { return !slices.Contains(in, x) })) {
		return nil // open to more people than the admin let in
	}
	return s.approveAs(ctx, c, cr.Name)
}

// --- who hears of it --------------------------------------------------------

// tellRequests tells apps, people and admins what changed: each what it has
// not taken yet.
func (s *Server) tellRequests(ctx context.Context) error {
	// Closed ones too, as long as an app may not have heard of them.
	now, err := s.anyRequest(ctx, func(q *cellv1.Request) bool { return q.Open() || s.now().Sub(q.Status.ChangedAt.Time) < eventsFor })
	if err != nil || now == nil {
		return err
	}
	var apps []*cellv1.App
	for _, name := range now.names {
		if a := now.apps[name]; a.Spec.Access.PlatformEvents != nil && a.Status.URL != "" && a.DeletionTimestamp.IsZero() {
			apps = append(apps, a)
		}
	}
	// Side by side: one that hangs holds up no other.
	errs := make([]error, len(apps))
	var wg sync.WaitGroup
	for i, a := range apps {
		wg.Go(func() { errs[i] = s.tellApp(ctx, now, a) })
	}
	wg.Wait()
	return errors.Join(append(errs, s.mailRequests(ctx, now, apps))...)
}

// waitsFor is whether the listener failed lately; failed and took note how
// it went. The waits are E-495's.
func (s *Server) waitsFor(listener string) bool {
	s.requests.mu.Lock()
	defer s.requests.mu.Unlock()
	return s.now().Before(s.requests.retry[listener].next)
}

var retryAfter = []time.Duration{5 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

func (s *Server) heard(listener string, err error) {
	s.requests.mu.Lock()
	defer s.requests.mu.Unlock()
	if err == nil {
		delete(s.requests.retry, listener)
		return
	}
	if s.requests.retry == nil {
		s.requests.retry = map[string]tries{}
	}
	t := s.requests.retry[listener]
	t.next = s.now().Add(retryAfter[min(t.n, len(retryAfter)-1)])
	t.n++
	s.requests.retry[listener] = t
}

// mailed are the states the person gets a mail about, with the mark of the
// step: a yes is one step until the app is there.
func mailStep(q *cellv1.Request) string {
	switch q.Status.State {
	case cellv1.RequestQuestion:
		return fmt.Sprintf("question/%d", len(q.Status.Messages))
	case cellv1.RequestApproved, cellv1.RequestSetup:
		return "yes"
	case cellv1.RequestReady, cellv1.RequestDeclined:
		return q.Status.State
	}
	return ""
}

// mailRequests mails each person the steps no app of theirs told them, and
// the admins what waits for them.
func (s *Server) mailRequests(ctx context.Context, now *requestsNow, apps []*cellv1.App) error {
	if s.waitsFor("mail") {
		return nil
	}
	var due []*cellv1.Request
	for i := range now.reqs {
		q := &now.reqs[i]
		news := q.Open() && !q.Status.Told
		if news && q.Status.Task != "" && q.Status.Found == nil {
			// Not while an agent prepares it: the admins read it whole.
			busy, err := s.prepares(ctx, q.Status.Task)
			if err != nil {
				return err
			}
			news = !busy
		}
		if step := mailStep(q); step != "" && step != q.Status.Mailed || news {
			due = append(due, q)
		}
	}
	if len(due) == 0 {
		return nil
	}
	r, err := s.adminReach(ctx)
	if err != nil {
		return err
	}
	err = func() error {
		told := map[string]bool{}
		for _, q := range due {
			if q.Open() && !q.Status.Told {
				if err := s.tellAdmins(ctx, now, r, q, told); err != nil {
					return err
				}
			}
			if step := mailStep(q); step != "" && step != q.Status.Mailed {
				if err := s.mailPerson(ctx, now, r, q, apps, step); err != nil {
					return err
				}
			}
		}
		return nil
	}()
	s.heard("mail", err)
	return err
}

func (s *Server) mailPerson(ctx context.Context, now *requestsNow, r *outreach, q *cellv1.Request, apps []*cellv1.App, step string) error {
	byApp := false
	for _, a := range apps {
		ok, err := s.opens(ctx, q.Spec.Person.Name, a)
		// While nobody can say, the mail goes out: hearing of it twice, once
		// the app takes the event too, is better than not at all.
		if err != nil && !aboutOne(err) {
			return err
		}
		byApp = byApp || ok
	}
	if p := activePerson(r.users, q.Spec.Person.ID); !byApp && p != nil && p.Email != "" && r.mail != nil {
		company, err := cell.ReadCompanyLanguage(ctx, s.Kube)
		if err != nil {
			return err
		}
		v := now.in(cmp.Or(p.Preferences.Language, company)).mine(q)
		l := cell.Letter{Subject: "About your request: " + v.Title, Say: []string{v.Says}, Domain: r.cfg.Domain}
		// The way back to where they asked: the app they did it in, or words
		// for their assistant.
		back := func(inApp, byWord string) {
			name, ok := strings.CutPrefix(q.Spec.Via, "app/")
			if a := now.apps[name]; ok && a != nil && runs(a) {
				l.See, l.Link = fmt.Sprintf(inApp, titleOf(a)), a.Status.URL
				return
			}
			l.Say = append(l.Say, byWord)
		}
		switch q.Status.State {
		case cellv1.RequestReady:
			l.Subject, l.Feels = v.Title+" is ready for you", cell.Glad
		case cellv1.RequestQuestion:
			l.Subject, l.Feels = "A question about your request: "+v.Title, cell.Asks
			back("Answer in %s", "Please answer where you asked for it. If you use your own assistant, tell it: \"answer the question about my request\".")
		case cellv1.RequestDeclined:
			if q.Status.App != "" {
				// It came for others: what is left to ask for is the way in.
				l.Subject = v.Title + " is here, but not open to you yet"
				l.Say = []string{q.Status.Why}
				back("Ask for access in %s", "You can ask where you asked before. If you use your own assistant, tell it: \"ask for access to "+v.Title+"\".")
				break
			}
			l.Subject = "Not this time: " + v.Title
			l.Say = []string{"An admin of your company looked at your request and said no. Their reason: " + q.Status.Why}
			if firstLine(q.Spec.What) != v.Title && q.Spec.What != "" {
				l.More = append(l.More, "You had written: "+q.Spec.What)
			}
			l.Say = append(l.Say, "If you still need it, ask again and say what you need it for. That helps them decide.")
			back("Ask again in %s", "You can ask where you asked before. If you use your own assistant, tell it: \"ask again for my last request\", and why it matters.")
		}
		if v.App != nil && v.App.URL != "" {
			l.See, l.Link = "Open it", v.App.URL
		}
		if err := s.post(ctx, *r.mail, []cell.Reader{reader(*p)}, l); err != nil {
			return fmt.Errorf("mail for request %s: %w", q.Name, err)
		}
	}
	_, err := s.onRequest(ctx, q.Name, func(q *cellv1.Request) error { q.Status.Mailed = step; return nil })
	return err
}

// tellAdmins mails the admins, and tells the warning channels, once that a
// request waits: not again for who joins.
func (s *Server) tellAdmins(ctx context.Context, now *requestsNow, r *outreach, q *cellv1.Request, told map[string]bool) error {
	g := now.group(q)
	key := g[0].Name
	if !told[key] && !slices.ContainsFunc(g, func(o *cellv1.Request) bool { return o.Status.Told }) {
		who := q.Spec.Person.Name
		if p := activePerson(r.users, q.Spec.Person.ID); p != nil && p.Name != "" {
			who = p.Name
		}
		if err := r.tell(ctx, s, q.Spec.Person.ID, func(lang string) cell.Letter {
			title := now.in(lang).title(q)
			l := cell.Letter{Subject: who + " asks for: " + title, Feels: cell.Asks, Say: []string{who + " asks for: " + title + "."}, See: "Look at it and decide",
				Link: fmt.Sprintf("https://%s/changes/requests/%s", r.cfg.Host("console"), q.Name), Raw: q.Status.Failed, Domain: r.cfg.Domain}
			if q.Spec.What != "" {
				l.Say = []string{"In their own words: " + q.Spec.What}
			}
			if q.Status.Failed != "" {
				l.Say = append(l.Say, "It was approved before, but setting it up did not work. It needs another look.")
			}
			return l
		}); err != nil {
			return err
		}
	}
	told[key] = true
	_, err := s.onRequest(ctx, q.Name, func(q *cellv1.Request) error { q.Status.Told = true; return nil })
	return err
}

// outreach is how the cell reaches its people: its mail server, if any, the
// warning channels (E-267) and everyone's address.
type outreach struct {
	mail     *cell.Mail
	channels map[string]string
	users    []keycloak.User
	cfg      cell.Config
	// quiet tells who is in their quiet hours now (E-554).
	quiet func(keycloak.User) bool
}

func (s *Server) adminReach(ctx context.Context) (*outreach, error) {
	r := &outreach{}
	var secret corev1.Secret
	switch err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &secret); {
	case err == nil:
		m, err := cell.ReadMail(secret.Data)
		if err != nil {
			return nil, err
		}
		r.mail = &m
	case !apierrors.IsNotFound(err):
		return nil, err
	}
	var err error
	if r.channels, err = notify.Read(ctx, s.Kube); err != nil {
		return nil, err
	}
	if r.users, err = s.Identity.ListUsers(ctx); err != nil {
		return nil, identityError(err)
	}
	if r.quiet, err = s.quietNow(ctx); err != nil {
		return nil, err
	}
	r.cfg, err = cell.LoadConfig(ctx, s.Kube)
	return r, err
}

// tell mails the admins and sends to every channel, by the account id
// without the one whose own doing it is (E-1139). Once it went out
// somewhere it counts (E-267); with nowhere to go it counts too. A request
// can wait: an admin in their quiet hours finds it in the console (E-554).
func (r *outreach) tell(ctx context.Context, s *Server, by string, l cell.Letters) error {
	var to []cell.Reader
	for _, u := range r.users {
		if u.Active && u.Email != "" && slices.Contains(u.Groups, GroupAdmins) && (by == "" || u.UID != by) && (r.quiet == nil || !r.quiet(u)) {
			to = append(to, reader(u))
		}
	}
	company, zone, err := cell.Reads(ctx, s.Kube)
	if err != nil {
		return err
	}
	subject, body := l(company).In(company, zone)
	var mailErr error
	if mailed := r.mail != nil && len(to) > 0; mailed {
		if mailErr = l.Post(ctx, *r.mail, to, company, zone, s.send); mailErr == nil {
			_, err := notify.All(ctx, r.channels, subject, body)
			if err != nil {
				s.log().Warn("a warning channel did not take a request", "error", err)
			}
			return nil
		}
	}
	sent, err := notify.All(ctx, r.channels, subject, body)
	if sent > 0 {
		return nil
	}
	return errors.Join(mailErr, err)
}

// hello is how a letter to a person starts.
func hello(u keycloak.User) string {
	if first, _, _ := strings.Cut(u.Name, " "); first != "" {
		return "Hi " + first + ","
	}
	return "Hi,"
}

// reader is a person as the cell writes to them.
func reader(u keycloak.User) cell.Reader {
	return cell.Reader{Address: u.Email, Language: u.Preferences.Language}
}

// post mails a letter to each in the language they read (E-1134).
func (s *Server) post(ctx context.Context, m cell.Mail, to []cell.Reader, l cell.Letter) error {
	company, zone, err := cell.Reads(ctx, s.Kube)
	if err != nil {
		return err
	}
	return l.Alike().Post(ctx, m, to, company, zone, s.send)
}

// send is the Server's way to send a mail, or the mail server's. A mail that
// reached some of its people went out.
func (s *Server) send(ctx context.Context, m cell.Mail, to []string, subject, body string) error {
	if s.Send != nil {
		return cell.Reached(s.Send(ctx, m, to, subject, body))
	}
	return cell.Reached(m.Send(ctx, to, subject, body))
}
