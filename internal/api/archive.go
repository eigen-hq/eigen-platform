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
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A cell's history (E-1057). Every change and task is an object of the
// cluster, which the operator and the API hold in memory, all of them. What
// ended a month ago moves into the platform database, unless something in
// the cluster still reads it; the API shows both as one log.

// History keeps the changes and tasks that left the cluster.
type History interface {
	KeepPast(ctx context.Context, ps []store.Past, at time.Time) error
	KeptPast(ctx context.Context, uids []string) (map[string]store.Kept, error)
	Past(ctx context.Context, f store.PastFilter) ([]store.Past, error)
}

const (
	// leaveAfter is how long what ended stays in the cluster.
	leaveAfter = 30 * 24 * time.Hour
	// changesHere is how many changes the cluster holds before the oldest
	// go sooner, and soonest how long they stay all the same (E-1069): k3s
	// and our programs hold every one in memory, and on a busy cell a month
	// is thousands.
	changesHere = 500
	soonest     = 7 * 24 * time.Hour
	// inBoth is how long it lies in the cluster and in the database before it
	// goes from the first: a database that is lost comes back from its archive,
	// which is some minutes behind.
	inBoth = 24 * time.Hour
	// leaveAtOnce bounds how many of a kind are written, and how many leave,
	// in one pass.
	leaveAtOnce = 300
	// lastChanges of an app stay whatever their age: one is undone after the
	// other, and the operator goes by how the last ones went.
	lastChanges = 20
	// pastPage is how many changes or tasks a list with before answers.
	pastPage = 100
)

// archive moves what ended long ago and nothing needs any more from the
// cluster into the platform database. It is written there first and leaves a
// day later: a pass that breaks off, or a database that is away or lost, loses
// nothing, and the next one goes on.
func (s *Server) archive(ctx context.Context) error {
	if s.History == nil {
		return nil
	}
	n, err := s.stillNeeded(ctx)
	if err != nil {
		return err
	}
	var tasks cellv1.TaskList
	var changes cellv1.ChangeRequestList
	if err := errors.Join(s.Kube.List(ctx, &tasks, client.UnsafeDisableDeepCopy), s.Kube.List(ctx, &changes, client.UnsafeDisableDeepCopy)); err != nil {
		return err
	}
	// The changes of a task that goes on stay with it.
	oldTasks := n.oldTasks(tasks.Items)
	if err := leave(ctx, s, store.PastTask, oldTasks, func(t *cellv1.Task) store.Past {
		p := store.Past{App: t.Spec.App, Ended: taskEnd(t)}
		if by := t.Person(); by.Kind == "Human" {
			p.Person = by.ID
		}
		return p
	}); err != nil {
		return err
	}
	return leave(ctx, s, store.PastChange, n.oldChanges(changes.Items), func(cr *cellv1.ChangeRequest) store.Past {
		return store.Past{App: cr.Spec.App, Task: cr.Spec.Task, Ended: changeEnd(cr)}
	})
}

// leave writes the first of old into the database, and takes those out of the
// cluster that lie there for long enough as they are here: one that changed
// since is written again.
func leave[T any, P interface {
	*T
	client.Object
}](ctx context.Context, s *Server, kind string, old []T, about func(P) store.Past) error {
	if len(old) == 0 {
		return nil
	}
	uids := make([]string, len(old))
	for i := range old {
		uids[i] = string(P(&old[i]).GetUID())
	}
	kept, err := s.History.KeptPast(ctx, uids)
	if err != nil {
		return err
	}
	var ps []store.Past
	var leaves []P
	for i := range old {
		o := P(&old[i])
		k, ok := kept[uids[i]]
		if ok && k.Version == o.GetResourceVersion() {
			if s.now().Sub(k.At) >= inBoth && len(leaves) < leaveAtOnce {
				leaves = append(leaves, o)
			}
			continue
		}
		if len(ps) == leaveAtOnce {
			continue
		}
		o.SetManagedFields(nil)
		raw, err := json.Marshal(o)
		if err != nil {
			return err
		}
		p := about(o)
		p.Kind, p.UID, p.Name, p.Created, p.Object = kind, uids[i], o.GetName(), o.GetCreationTimestamp().UTC(), raw
		ps = append(ps, p)
	}
	if err := s.History.KeepPast(ctx, ps, s.now()); err != nil {
		return err
	}
	for _, o := range leaves {
		uid, version := o.GetUID(), o.GetResourceVersion()
		if err := s.Kube.Delete(ctx, o, client.Preconditions{UID: &uid, ResourceVersion: &version}); client.IgnoreNotFound(err) != nil && !apierrors.IsConflict(err) {
			return err
		}
	}
	if len(ps)+len(leaves) > 0 {
		s.log().Info("what ended long ago goes from the cluster to the platform database", "kind", kind, "written", len(ps), "left", len(leaves))
	}
	return nil
}

// needed is what in the cluster still reads old changes and tasks.
type needed struct {
	now  time.Time
	apps map[string]*cellv1.App
	// busy are the apps something is up with: all of theirs stays.
	busy map[string]bool
	// named are the changes and tasks another object names.
	named map[string]bool
	// owed are the tasks an agent promised to come back to.
	owed map[string]bool
	// base are the changes, by their own name or their deploy's, that the
	// next deploy of an app compares with (DeployReconciler.from).
	base map[string]bool
	// backups are the ones the cell has, and undo is, by app, since when its
	// changes tell whether its oldest restore can still be undone.
	backups map[string]bool
	undo    map[string]time.Time
	// degraded is when the cell's health began to fail; zero while it is well.
	degraded time.Time
	// tasks stay (oldTasks), and talks are those whose changes do; last
	// counts what stays by what for.
	tasks map[string]bool
	talks map[string]bool
	last  map[string]int
}

func (s *Server) stillNeeded(ctx context.Context) (*needed, error) {
	n := &needed{now: s.now(), apps: map[string]*cellv1.App{}, busy: map[string]bool{}, named: map[string]bool{}, owed: map[string]bool{}, base: map[string]bool{}, backups: map[string]bool{},
		undo: map[string]time.Time{}, tasks: map[string]bool{}, talks: map[string]bool{}, last: map[string]int{}}
	var apps cellv1.AppList
	var backups cellv1.BackupList
	var deploys cellv1.DeployList
	var alerts cellv1.AlertList
	var requests cellv1.RequestList
	for _, l := range []client.ObjectList{&apps, &backups, &deploys, &alerts, &requests} {
		if err := s.Kube.List(ctx, l, client.UnsafeDisableDeepCopy); err != nil {
			return nil, err
		}
	}
	for i := range apps.Items {
		a := &apps.Items[i]
		n.apps[a.Name] = a
		n.busy[a.Name] = a.Status.Phase == cellv1.PhaseNeedsAttention || a.Spec.Paused || a.CutOff()
	}
	for i := range backups.Items {
		n.backups[backups.Items[i].Name] = true
	}
	// A deploy is followed once, and has what it compares with from then on.
	followed := map[string]bool{}
	for i := range deploys.Items {
		if st := deploys.Items[i].Spec.Start; st != nil {
			followed[st.Follows] = true
		}
	}
	for i := range deploys.Items {
		d := &deploys.Items[i]
		if !followed[d.Name] {
			n.base[d.Name] = true
			if from := d.Status.From; from != nil {
				n.base[from.Change] = true
			}
		}
		if slices.Contains([]string{cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled}, d.Status.Stage) {
			continue
		}
		n.named[d.Status.Task], n.named[d.Status.Change] = true, true
		for _, app := range []string{d.Status.App, d.Status.Name} {
			n.busy[app] = true
		}
		if d.Spec.Start != nil {
			n.busy[d.Spec.Start.Name] = true
		}
	}
	for i := range alerts.Items {
		n.named[alerts.Items[i].Status.Task], n.named[alerts.Items[i].Status.Cut] = true, true
	}
	for i := range requests.Items {
		if q := &requests.Items[i]; q.Open() || q.Runs() {
			n.named[q.Status.Task] = true
		}
	}
	if s.Promises != nil {
		ps, err := s.Promises.Promises(ctx, store.PromiseFilter{})
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			n.owed[p.Task] = n.owed[p.Task] || p.State == store.PromiseOpen
		}
	}
	st, err := health.Load(ctx, s.Kube, n.now)
	if err != nil {
		return nil, err
	}
	if st.State == health.StateDegraded {
		n.degraded = st.Since
	}
	for _, f := range st.Findings {
		n.named[f.Task] = true
	}
	delete(n.busy, "")
	delete(n.named, "")
	delete(n.base, "")
	return n, nil
}

// newest says whether this is one of the last so many of its sort: what is
// asked about comes newest first.
func (n *needed) newest(sort string, last int) bool {
	n.last[sort]++
	return n.last[sort] <= last
}

// oldTasks are the tasks that may leave, the oldest first.
func (n *needed) oldTasks(all []cellv1.Task) []cellv1.Task {
	all = slices.Clone(all)
	slices.SortFunc(all, func(a, b cellv1.Task) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	for i := range all {
		t := &all[i]
		operator := t.Spec.Requester.Kind == "Operator"
		// The operator opens no second task for a trouble that has one, and
		// a round goes on from the last one and from its last letter.
		last := operator && n.newest("task/"+t.Spec.Kind+"/"+t.Spec.App, 1)
		letter := t.Spec.Kind == cellv1.TaskRound && t.Status.Phase == cellv1.RunSucceeded && t.Status.Answer != nil && n.newest("letter", 1)
		stays := last || letter || !t.Status.Phase.Ended() || waitsForPerson(t) ||
			t.Annotations[followsAnnotation] != "" || t.Annotations[newsAnnotation] != "" ||
			n.named[t.Name] || n.owed[t.Name] || n.busy[t.Spec.App] ||
			operator && t.Spec.App == "" && !n.degraded.IsZero() && !t.CreationTimestamp.Time.Before(n.degraded.Add(-time.Hour))
		ago := n.now.Sub(taskEnd(t))
		n.tasks[t.Name], n.talks[t.Name] = stays || ago < leaveAfter, stays || ago < soonest
	}
	var old []cellv1.Task
	for _, t := range slices.Backward(all) {
		// What a task asked other agents for goes with it; it is the older one.
		n.tasks[t.Name] = n.tasks[t.Name] || n.tasks[t.Spec.Parent]
		n.talks[t.Name] = n.talks[t.Name] || n.talks[t.Spec.Parent]
		if !n.tasks[t.Name] && t.DeletionTimestamp.IsZero() {
			old = append(old, t)
		}
	}
	return old
}

// waitsForPerson tells whether t asks a person for something, ended or not.
func waitsForPerson(t *cellv1.Task) bool {
	p := t.Status.Proposed()
	return p != nil && p.Sent == nil || slices.ContainsFunc(t.Status.Todos, func(d cellv1.TaskTodo) bool { return d.Waits() }) ||
		slices.ContainsFunc(t.Status.Rights, func(r cellv1.TaskRight) bool { return r.State == cellv1.RightOpen })
}

// oldChanges are the changes that may leave, the oldest first. Those of an
// app that is gone go once they are old enough; of one that is there, some
// stay for as long as the platform goes by them.
func (n *needed) oldChanges(all []cellv1.ChangeRequest) []cellv1.ChangeRequest {
	all = slices.Clone(all)
	slices.SortFunc(all, func(a, b cellv1.ChangeRequest) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	// How an app is doing says the change that ended last, of all and of those
	// that touched it (AppReconciler.activity): without it an older failure
	// that stays would count as the last.
	last := map[string]*cellv1.ChangeRequest{}
	ended := func(sort string, cr *cellv1.ChangeRequest) {
		app, at := n.apps[cr.Spec.App], cr.Status.FinishedAt
		if app == nil || at == nil || !cr.Status.Phase.Ended() || cr.Status.Phase == cellv1.RunRejected ||
			cr.Status.AppUID != string(app.UID) && (cr.Status.AppUID != "" || cr.CreationTimestamp.Before(&app.CreationTimestamp)) {
			return
		}
		if l := last[sort+app.Name]; l == nil || at.After(l.Status.FinishedAt.Time) {
			last[sort+app.Name] = cr
		}
	}
	// A restore is undone as long as its backup is there and nothing came
	// after it (undoRestore): what came after has to be there to say so.
	for i := range all {
		cr := &all[i]
		ended("any/", cr)
		if cr.Status.AppliedGeneration > 0 || cr.Status.Restore != "" {
			ended("touched/", cr)
		}
		if at := cr.Status.FinishedAt; cr.Spec.Action == "restore" && at != nil && n.backups[cr.Status.Backup] {
			if since, ok := n.undo[cr.Spec.App]; !ok || at.Time.Before(since) {
				n.undo[cr.Spec.App] = at.Time
			}
		}
	}
	for _, cr := range last {
		n.named[cr.Name] = true
	}
	var old []cellv1.ChangeRequest
	for i := range all {
		cr := &all[i]
		stays := soonest
		if cr.Spec.Action == "update" && versionOf(cr.Spec.Patch) != "" {
			stays = leaveAfter // Updates shows a month of new versions.
		}
		if n.appNeeds(cr) || !cr.Status.Phase.Ended() || n.now.Sub(changeEnd(cr)) < stays || !cr.DeletionTimestamp.IsZero() ||
			slices.ContainsFunc(cr.Status.Checks, func(c cellv1.CheckResult) bool { return c.State == "" }) ||
			cr.Status.FollowedBy == cellv1.FollowTask && cr.Status.Told == "" ||
			n.named[cr.Name] || n.talks[cr.Spec.Task] || cr.Labels[cellv1.LabelMovedIn] != "" {
			continue
		}
		old = append(old, *cr)
	}
	slices.Reverse(old)
	due := func(cr *cellv1.ChangeRequest) bool { return n.now.Sub(changeEnd(cr)) >= leaveAfter }
	here := len(all)
	for i := range old {
		if due(&old[i]) {
			here--
		}
	}
	return slices.DeleteFunc(old, func(cr cellv1.ChangeRequest) bool {
		if due(&cr) {
			return false
		}
		here--
		return here < changesHere
	})
}

// appNeeds tells whether the platform still goes by cr for the app it
// changed. It is asked once about every change, the newest first.
func (n *needed) appNeeds(cr *cellv1.ChangeRequest) bool {
	name := cr.Spec.App
	app := n.apps[name]
	if app == nil && name != cell.MailBackupKey || app != nil && cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID) {
		return false
	}
	stays := n.newest("app/"+name, lastChanges) || n.busy[name] ||
		// Its page says what was there before (BringBack.svelte), and brings
		// it back.
		cr.Spec.Action == "restore" && n.backups[cr.Status.Backup] ||
		n.base[cr.Name] || n.base[cr.Labels[cellv1.LabelDeploy]] ||
		// What the app was installed as is what a new source is compared with.
		cr.Spec.Action == "install"
	if since, ok := n.undo[name]; ok && cr.Status.StartedAt != nil && cr.Status.StartedAt.After(since) {
		stays = true
	}
	// The catalog leaves alone what people and agents set (cell.Kept): the
	// last change of each setting says so.
	if cr.Spec.Requester.Kind != "Operator" && cr.Labels[cell.LabelUpdateForm] == "" {
		for _, key := range cr.Sets() {
			stays = n.newest("set/"+name+"/"+key, 1) || stays
		}
	}
	// What the catalog asked or tried does not come again.
	for _, l := range []string{cell.LabelUpdateForm, cell.LabelNewRights, cell.LabelUpdateTo} {
		if cr.Labels[l] != "" && (l != cell.LabelUpdateTo || cr.Status.Phase == cellv1.RunRolledBack) {
			stays = n.newest(l+"/"+name, 3) || stays
		}
	}
	// An agent learns from a person's last answers to it (learningOffers).
	if cr.Spec.Requester.Kind == "Agent" && cr.Spec.Approval.Decision != "" && !strings.HasPrefix(cr.Spec.Approval.By, "policy:") {
		stays = n.newest("learn/"+cr.Spec.Requester.Name+"/"+changeKind(cr), learnYes) || stays
	}
	return stays
}

// taskEnd is when t ended, changeEnd when cr did; one that does not say ended
// when it was made, at the earliest.
func taskEnd(t *cellv1.Task) time.Time {
	return cmp.Or(t.Status.FinishedAt, &t.CreationTimestamp).UTC()
}

func changeEnd(cr *cellv1.ChangeRequest) time.Time {
	return cmp.Or(cr.Status.FinishedAt, cr.Spec.Approval.At, &cr.CreationTimestamp).UTC()
}

// past reads what f picks of the kind called of in the API, newest first, in
// today's form: what left the cluster does not move along with it (E-670).
func past[T any](ctx context.Context, s *Server, kind, of string, f store.PastFilter) ([]T, error) {
	if s.History == nil {
		return nil, nil
	}
	f.Kind = kind
	ps, err := s.History.Past(ctx, f)
	if err != nil {
		return nil, upstream(http.StatusServiceUnavailable, err, "The older history cannot be read right now")
	}
	out := make([]T, len(ps))
	for i, p := range ps {
		raw, err := format.JSON(of, p.Object)
		if err == nil {
			err = json.Unmarshal(raw, &out[i])
		}
		if err != nil {
			return nil, fmt.Errorf("%s %s in the platform database: %w", kind, p.Name, err)
		}
	}
	return out, nil
}

func (s *Server) pastChanges(ctx context.Context, f store.PastFilter) ([]cellv1.ChangeRequest, error) {
	return past[cellv1.ChangeRequest](ctx, s, store.PastChange, "ChangeRequest", f)
}

func (s *Server) pastTasks(ctx context.Context, f store.PastFilter) ([]cellv1.Task, error) {
	return past[cellv1.Task](ctx, s, store.PastTask, "Task", f)
}

// withPast is what left the cluster and then live, read before it: one that
// left between the two reads is in both.
func withPast[T any, P interface {
	*T
	client.Object
}](live, left []T) []T {
	here := map[types.UID]bool{}
	for i := range live {
		here[P(&live[i]).GetUID()] = true
	}
	return append(slices.DeleteFunc(left, func(o T) bool { return here[P(&o).GetUID()] }), live...)
}

// pageBefore is the page of the log that ends before f.Before, newest first:
// of live, what is in the cluster, and of what read finds in the database,
// the ones shown.
func pageBefore[T any, P interface {
	*T
	client.Object
}](ctx context.Context, live []T, read func(context.Context, store.PastFilter) ([]T, error), f store.PastFilter, shown func(P) bool) ([]T, error) {
	made := func(o *T) time.Time { return P(o).GetCreationTimestamp().Time }
	var page []T
	here := map[string]bool{}
	for i := range live {
		here[P(&live[i]).GetName()] = true
		if made(&live[i]).Before(f.Before) && shown(&live[i]) {
			page = append(page, live[i])
		}
	}
	f.Limit = pastPage
	for found := 0; found < pastPage; {
		old, err := read(ctx, f)
		if err != nil {
			return nil, err
		}
		for i := range old {
			// A later one of the same name is the one a link opens.
			if name := P(&old[i]).GetName(); !here[name] && shown(&old[i]) {
				here[name] = true
				page = append(page, old[i])
				found++
			}
		}
		if len(old) < pastPage {
			break
		}
		f.Before = made(&old[len(old)-1])
	}
	slices.SortStableFunc(page, func(a, b T) int { return made(&b).Compare(made(&a)) })
	n := min(pastPage, len(page))
	for n > 0 && n < len(page) && made(&page[n]).Equal(made(&page[n-1])) {
		n++
	}
	return page[:n], nil
}

// readBefore is the query's before, zero without one.
func readBefore(r *http.Request) (time.Time, error) {
	v := r.URL.Query().Get("before")
	if v == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return at, errorf(http.StatusBadRequest, "This is no time to go back from | before is a time such as 2026-12-01T00:00:00Z. | Take the createdAt of the last one on the page before. | raw: %v", err)
	}
	return at, nil
}
