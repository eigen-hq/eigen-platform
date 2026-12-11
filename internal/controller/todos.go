package controller

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// TodoReconciler follows what agents left for a person (E-461), so it ends
// by itself once it is done, also when nobody says so: the to-dos of a
// warning's task close when the health check no longer finds the warning (a
// rule needs no agent), and any other wakes its task for a check when its
// time comes.
type TodoReconciler struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
}

// todoLook is how often a warning's to-do is held against the findings.
const todoLook = time.Minute

// waits tells whether task t has a to-do for a person, or, for a warning's
// task, a right an admin has yet to give (E-462): both end with the warning.
func waits(t *cellv1.Task) bool {
	return slices.ContainsFunc(t.Status.Todos, func(d cellv1.TaskTodo) bool { return d.Waits() }) ||
		t.Annotations[cellv1.AnnotationFinding] != "" && slices.ContainsFunc(t.Status.Rights, func(x cellv1.TaskRight) bool { return x.State == cellv1.RightOpen })
}

func (r *TodoReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).Named("todos").
		For(&cellv1.Task{}, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			t, ok := o.(*cellv1.Task)
			return ok && waits(t)
		}))).Complete(r)
}

func (r *TodoReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var t cellv1.Task
	if err := r.Get(ctx, req.NamespacedName, &t); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !t.DeletionTimestamp.IsZero() || !waits(&t) || t.Status.Stopped != nil {
		return ctrl.Result{}, nil
	}
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	wait := time.Duration(0)
	if t.Annotations[cellv1.AnnotationFinding] != "" {
		st, err := health.Load(ctx, r.Reader, now)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !st.Stale() && !slices.ContainsFunc(st.Findings, func(f health.Finding) bool { return f.Task == t.Name }) {
			t.Status.CloseTodos("the cell's checks no longer find the problem", operatorName, now)
			t.Status.EndRights(cellv1.RightOpen)
			return ctrl.Result{}, r.Status().Update(ctx, &t)
		}
		wait = todoLook
	}
	var due []*cellv1.TaskTodo
	for i := range t.Status.Todos {
		d := &t.Status.Todos[i]
		if d.State != cellv1.TodoOpen || d.CheckAt == nil {
			continue
		}
		if left := d.CheckAt.Sub(now); left > 0 {
			if wait == 0 || left < wait {
				wait = left
			}
			continue
		}
		due = append(due, d)
	}
	if len(due) == 0 {
		return ctrl.Result{RequeueAfter: wait}, nil
	}
	if p := t.Status.Phase; p != cellv1.RunSucceeded && p != cellv1.RunFailed || t.Status.Approving(now) {
		return ctrl.Result{RequeueAfter: followWait}, nil
	}
	why, err := cell.CannotGoOn(ctx, r, &t)
	if err != nil {
		return ctrl.Result{}, err
	}
	var lines []string
	for _, d := range due {
		d.CheckAt = nil
		if why == "" {
			d.Checks++
			d.CheckNext(now, 0)
			lines = append(lines, fmt.Sprintf("To-do %d: %s", d.ID, d.Title))
		}
	}
	if why != "" {
		logf.FromContext(ctx).Info("to-do stays for the person alone", "task", t.Name, "why", why)
		return ctrl.Result{RequeueAfter: wait}, r.Status().Update(ctx, &t)
	}
	t.Status.GoOn(&cellv1.TaskReply{By: operatorName, At: metav1.NewTime(now), Text: "Nobody said yet whether this is done. Check with your tools whether it is, and report it with checkTodo. " +
		"If it is, go on with the task; if not, end with your answer as it was.\n" + strings.Join(lines, "\n")})
	return ctrl.Result{}, r.Status().Update(ctx, &t)
}
