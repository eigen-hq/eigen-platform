package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// WaitsFor says what a task waits for by its reason (E-1055), in words that
// go on from "waits for".
var WaitsFor = map[string]string{
	cellv1.WaitAway:     "the AI provider, which does not answer",
	cellv1.WaitBusy:     "the AI provider, which takes no more requests for now",
	cellv1.WaitLimit:    "the next hour, because the cell's own limit of tokens per hour is used up; an admin can raise it on the AI page, under Models and budgets",
	cellv1.WaitPlatform: "the platform, a part of which does not answer",
	cellv1.WaitRefused:  "a new key for the AI provider, which refuses the one it has",
	cellv1.WaitCredit:   "credit at the AI provider",
	cellv1.WaitUnknown:  "another model, because the AI provider does not have the one chosen",
	cellv1.WaitCut:      "a whole answer from the AI provider, because the last one got lost on the way",
}

// ModelsRefused is the ConfigMap of the AI providers that refuse the cell for
// a reason only a person ends, a Refusal as JSON by the provider's name
// (E-1055): the API notes what an agent met, and forgets it once the provider
// answers one again or an admin saves it anew.
const ModelsRefused = "cell-models-refused"

// Refusal is why a provider refuses (cellv1.WaitRefused, WaitCredit or
// WaitUnknown), and since when.
type Refusal struct {
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

// RefusedProvider is a provider that refuses, and the one that answers in its
// place, "" for none.
type RefusedProvider struct {
	Refusal
	Name, Instead string
}

// RefusedProviders are the ones of the cell that refuse now, in their order.
func RefusedProviders(ctx context.Context, c client.Reader) ([]RefusedProvider, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: ModelsRefused}, &cm); err != nil || len(cm.Data) == 0 {
		return nil, client.IgnoreNotFound(err)
	}
	set, err := toldModels(ctx, c)
	if err != nil {
		return nil, err
	}
	instead := ""
	var out []RefusedProvider
	for _, p := range set.Providers {
		raw := cm.Data[p.Name]
		if raw == "" {
			if instead == "" {
				instead = p.Name
			}
			continue
		}
		r := RefusedProvider{Name: p.Name}
		if err := json.Unmarshal([]byte(raw), &r.Refusal); err != nil {
			return nil, fmt.Errorf("ConfigMap %s: %w", ModelsRefused, err)
		}
		out = append(out, r)
	}
	for i := range out {
		out[i].Instead = instead
	}
	return out, nil
}
