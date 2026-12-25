package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Conversations that come back with a restore (E-537). The platform
// database keeps each task's header beside its transcript, by the cell it
// ran in. A new cell started from a lost cell's database shows the lost
// cell's tasks read-only: their Task resources went with the cell, so
// nothing claims, resumes or answers them, and no finished change runs
// again.

// Headers keeps the tasks' headers in the platform database.
type Headers interface {
	KeepTasks(ctx context.Context, cell string, changed []store.Header, live []string) error
	TasksBefore(ctx context.Context, cell string) ([]store.Header, error)
	AdoptCell(ctx context.Context, cell string) (bool, error)
}

// cellID names this cell: the UID of its ConfigMap cell-config, made once
// at install and kept by every update.
func (s *Server) cellID(ctx context.Context) (string, error) {
	if id, ok := s.cellIDs.Load().(string); ok {
		return id, nil
	}
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ConfigName}, &cm); err != nil {
		return "", err
	}
	s.cellIDs.Store(string(cm.UID))
	return string(cm.UID), nil
}

// keepHeaders writes the header of each task that changed into the platform
// database, and once makes the database this cell's: one a restore brought
// has the actions it held as running closed.
func (s *Server) keepHeaders(ctx context.Context, written map[string]string, adopted *bool) error {
	if s.Headers == nil {
		return nil
	}
	id, err := s.cellID(ctx)
	if err != nil {
		return err
	}
	if !*adopted {
		restored, err := s.Headers.AdoptCell(ctx, id)
		if err != nil {
			return err
		}
		if restored {
			s.log().Info("the platform database came from another cell: its tasks show read-only, its running actions are closed")
		}
		*adopted = true
	}
	var list cellv1.TaskList
	if err := s.Kube.List(ctx, &list, client.UnsafeDisableDeepCopy); err != nil {
		return err
	}
	var changed []store.Header
	live := make([]string, 0, len(list.Items))
	for i := range list.Items {
		t := &list.Items[i]
		uid := string(t.UID)
		live = append(live, uid)
		if written[uid] == t.ResourceVersion {
			continue
		}
		t.ManagedFields = nil
		raw, err := json.Marshal(t)
		if err != nil {
			return err
		}
		changed = append(changed, store.Header{UID: uid, Name: t.Name, Task: raw})
	}
	if err := s.Headers.KeepTasks(ctx, id, changed, live); err != nil {
		return err
	}
	clear(written)
	for _, t := range list.Items {
		written[string(t.UID)] = t.ResourceVersion
	}
	return nil
}

// restoredTasks are the tasks a restore brought, newest first; none
// without the database.
func (s *Server) restoredTasks(ctx context.Context) ([]cellv1.Task, error) {
	if s.Headers == nil {
		return nil, nil
	}
	id, err := s.cellID(ctx)
	if err != nil {
		return nil, err
	}
	hs, err := s.Headers.TasksBefore(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]cellv1.Task, 0, len(hs))
	for _, h := range hs {
		var t cellv1.Task
		if err := json.Unmarshal(h.Task, &t); err != nil {
			return nil, fmt.Errorf("task %s in the platform database: %w", h.Name, err)
		}
		out = append(out, t)
	}
	return out, nil
}

// Why a conversation is only there to read.
const (
	whyRestored = "It came back from the backup of a cell that was lost, so it no longer goes on."
	whyPast     = "It ended more than a month ago. You can still read all of it here, but it no longer goes on."
)

// closedTask is the newest task of that name that is no longer in the
// cluster, with why; nil when there is none.
func (s *Server) closedTask(ctx context.Context, name string) (t *cellv1.Task, why string, err error) {
	ts, err := s.restoredTasks(ctx)
	if err != nil {
		return nil, "", err
	}
	if i := slices.IndexFunc(ts, func(t cellv1.Task) bool { return t.Name == name }); i >= 0 {
		return &ts[i], whyRestored, nil
	}
	if ts, err = s.pastTasks(ctx, store.PastFilter{Name: name, Limit: 1}); err != nil || len(ts) == 0 {
		return nil, "", err
	}
	return &ts[0], whyPast, nil
}

// readOnlyView is a task that is only there to read as caller sees it: one
// that had not ended ended with its cell.
func (s *Server) readOnlyView(ctx context.Context, c *Caller, t *cellv1.Task, why string) taskView {
	v := s.taskFor(ctx, c, t)
	v.ReadOnly, v.ReadOnlyWhy, v.ReplyClosed = true, why, true
	switch cellv1.RunPhase(v.Phase) {
	case cellv1.RunCompleted, cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunRolledBack, cellv1.RunRejected:
	default:
		v.Phase, v.Result = string(cellv1.RunFailed), "Ended with the cell it ran in; the conversation came back from that cell's backup."
	}
	return v
}

// errReadOnly refuses to change a task that is only there to read.
func errReadOnly(why string) *Error {
	return &Error{Status: http.StatusConflict, Code: "task-read-only",
		Msg:    "This conversation is over",
		Detail: why,
		Next:   []Step{{Text: "Start a new task to go on", Operation: "createTask"}}}
}
