package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A conversation is deleted for good (E-1078): by the person it is with, and
// by an admin where they can read it. Every word, step, file and rating goes,
// also what its agent asked other agents for. What it changed stays, with the
// words the change rests on, and the audit log says who deleted it and nothing
// it held.

func (s *Server) deleteTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	release, err := s.claim(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	talk, err := s.talkToDelete(ctx, c, name)
	if err != nil {
		return err
	}
	if by := talk[0].Person(); by.Kind == "Human" && by.ID != c.ID {
		actionDetail(ctx, "the conversation of "+by.Name)
	}
	if err := s.dropTalk(ctx, c, talk); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// talkToDelete is the conversation name with what it asked other agents for,
// itself first, or why c does not delete it now.
func (s *Server) talkToDelete(ctx context.Context, c *Caller, name string) ([]cellv1.Task, error) {
	t, _, err := s.taskToRead(ctx, name)
	if err != nil {
		return nil, err
	}
	if !seesTask(c, t) {
		return nil, notYours(name)
	}
	if err := mayListen(c, t); err != nil {
		return nil, err
	}
	talk, err := s.wholeTalk(ctx, t)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	for _, x := range talk {
		named[x.Name] = true
	}
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes, client.UnsafeDisableDeepCopy); err != nil {
		return nil, err
	}
	for i := range changes.Items {
		cr := &changes.Items[i]
		if !named[cr.Spec.Task] || cr.Status.Phase.Ended() {
			continue
		}
		app, err := s.appNow(ctx, cr.Spec.App)
		if err != nil {
			return nil, err
		}
		title := changeTitle(cr, app)
		if cr.Spec.Approval.Decision == "" && cr.Status.Phase == cellv1.RunWaitingForApproval {
			return nil, errorf(http.StatusConflict, "Something in this conversation still waits for a yes | “%s” rests on what is said in it. | Say yes or no to it first, then delete the conversation (rejectChange) | raw: change %s", title, cr.Name)
		}
		return nil, errorf(http.StatusConflict, "What came of this conversation is not done yet | “%s” is under way and comes back here when it ends. | Delete the conversation in a few minutes. | raw: change %s", title, cr.Name)
	}
	n, err := s.stillNeeded(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range talk {
		if n.named[x.Name] {
			return nil, errorf(http.StatusConflict, "The platform still works with this conversation | An agent is on something with it that is not over: a new version, a request or a problem. | Delete it once that is done. | raw: task %s", x.Name)
		}
	}
	return talk, nil
}

// wholeTalk is t with every task it asked other agents for, down to the last:
// from the cluster, from the platform database and from a cell that was lost.
func (s *Server) wholeTalk(ctx context.Context, t *cellv1.Task) ([]cellv1.Task, error) {
	var here cellv1.TaskList
	if err := s.Kube.List(ctx, &here, client.UnsafeDisableDeepCopy); err != nil {
		return nil, err
	}
	restored, err := s.restoredTasks(ctx)
	if err != nil {
		return nil, err
	}
	talk, above := []cellv1.Task{*t}, []string{t.Name}
	for len(above) > 0 {
		past, err := s.pastTasks(ctx, store.PastFilter{Parents: above})
		if err != nil {
			return nil, err
		}
		var below []string
		for _, x := range slices.Concat(here.Items, restored, past) {
			if x.Spec.Parent == "" || !slices.Contains(above, x.Spec.Parent) || x.Person().ID != t.Person().ID ||
				slices.ContainsFunc(talk, func(o cellv1.Task) bool { return o.UID == x.UID }) {
				continue
			}
			talk, below = append(talk, *x.DeepCopy()), append(below, x.Name)
		}
		above = below
	}
	return talk, nil
}

// dropTalk ends what of talk still runs and deletes all of it.
func (s *Server) dropTalk(ctx context.Context, c *Caller, talk []cellv1.Task) error {
	db, err := s.transcripts()
	if err != nil {
		return err
	}
	// A dropped connection leaves no half behind.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	var uids, names []string
	for _, t := range talk {
		uids, names = append(uids, string(t.UID)), append(names, t.Name)
	}
	drop := func() error {
		if err := db.DropTalks(ctx, uids, names); err != nil {
			return upstream(http.StatusServiceUnavailable, err, "The conversation is still here, because the platform's database does not answer")
		}
		return nil
	}
	for i := range talk {
		t := &talk[i]
		if !stoppable(t.Status.Phase) {
			continue
		}
		if _, err := s.stopOne(ctx, c, t.Name, func(now *cellv1.Task) error {
			if now.UID != t.UID {
				return errReadOnly(whyPast) // another of that name: t is over
			}
			return nil
		}); err != nil {
			var e *Error
			if !errors.As(err, &e) || e.Status != http.StatusConflict && e.Status != http.StatusNotFound {
				return err
			}
		}
	}
	// Its words go before its task: as long as that is there, one that failed
	// halfway is found and deleted again.
	if err := drop(); err != nil {
		return err
	}
	for i := range talk {
		uid := talk[i].UID
		if err := s.Kube.Delete(ctx, &talk[i], client.Preconditions{UID: &uid}); client.IgnoreNotFound(err) != nil && !apierrors.IsConflict(err) {
			return err
		}
		affects(ctx, "task/"+talk[i].Name)
	}
	// And what was written meanwhile, by a call that still ran or a pass over
	// the cell.
	return drop()
}

// forgetTalks deletes the conversations of the account id nobody else may
// read: without them nobody would ever again.
func (s *Server) forgetTalks(ctx context.Context, c *Caller, id string) error {
	if id == "" || s.Transcripts == nil {
		return nil
	}
	private := func(t *cellv1.Task) bool {
		return t.Person().Kind == "Human" && t.Person().ID == id && staysBetween(&Caller{Role: RoleAdmin}, t)
	}
	var here cellv1.TaskList
	if err := s.Kube.List(ctx, &here); err != nil {
		return err
	}
	all, err := s.restoredTasks(ctx)
	if err != nil {
		return err
	}
	all = append(all, here.Items...)
	for f := (store.PastFilter{Person: id, Limit: pastPage}); ; {
		past, err := s.pastTasks(ctx, f)
		if err != nil {
			return err
		}
		all = append(all, slices.DeleteFunc(past, func(t cellv1.Task) bool { return !private(&t) })...)
		if len(past) < pastPage {
			break
		}
		f.Before = past[len(past)-1].CreationTimestamp.Time
	}
	all = slices.DeleteFunc(all, func(t cellv1.Task) bool { return !private(&t) })
	if len(all) == 0 {
		return nil
	}
	return s.dropTalk(ctx, c, all)
}
