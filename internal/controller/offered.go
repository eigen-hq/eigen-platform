package controller

import (
	"context"
	"encoding/json"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// OfferedReconciler asks each model provider for its list of models, once
// a day and when it is set, and tells it in ConfigMap cell.ModelsOffered
// (E-483). Apart from ModelsReconciler: a provider that hangs holds up no
// key of the gateway.
type OfferedReconciler struct {
	client.Client
	// List asks one provider; nil is ModelProvider.List.
	List func(context.Context, cell.ModelProvider) ([]cell.OfferedModel, error)
}

const (
	offeredFor   = 24 * time.Hour
	offeredAgain = 10 * time.Minute
)

func (r *OfferedReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("offered").
		For(&corev1.Secret{}, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && o.GetName() == cell.ModelSettings
		}))).
		Complete(r)
}

func (r *OfferedReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	var settings corev1.Secret
	if err := r.Get(ctx, system(cell.ModelSettings), &settings); err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	var told corev1.ConfigMap
	if err := r.Get(ctx, system(cell.ModelsOffered), &told); err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	list := r.List
	if list == nil {
		list = func(ctx context.Context, p cell.ModelProvider) ([]cell.OfferedModel, error) { return p.List(ctx) }
	}
	data, next := map[string]string{}, offeredFor
	for _, p := range cell.ReadModels(settings.Data).Providers {
		if p.Provider == cell.ProviderCell {
			continue
		}
		view := cell.ProviderView{Name: p.Name, Provider: p.Provider, BaseURL: p.BaseURL}
		var o cell.Offered
		// One that cannot be read is asked for anew.
		_ = json.Unmarshal([]byte(told.Data[p.Name]), &o)
		left := offeredFor - time.Since(o.At)
		if o.From != view.From() || o.Problem != "" || left <= 0 {
			models, err := list(ctx, p)
			o, left = cell.Offered{From: view.From(), At: time.Now().UTC().Truncate(time.Second), Models: models}, offeredFor
			if err != nil {
				o.Problem, o.Models, left = err.Error(), []cell.OfferedModel{}, offeredAgain
			}
		}
		next = min(next, left)
		raw, err := json.Marshal(o)
		if err != nil {
			return ctrl.Result{}, err
		}
		data[p.Name] = string(raw)
	}
	cm := corev1ac.ConfigMap(cell.ModelsOffered, cell.SystemNamespace).WithData(data)
	return ctrl.Result{RequeueAfter: next}, r.Apply(ctx, cm, client.FieldOwner(fieldOwner), client.ForceOwnership)
}
