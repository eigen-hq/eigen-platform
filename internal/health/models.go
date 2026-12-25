package health

import (
	"context"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ModelsID starts the finding that an AI provider refuses the cell: its key,
// its account there or the model (E-1055). The provider's name follows.
const ModelsID = "models/"

// checkModels warns of each provider that refuses. Only a person can end it,
// and no agent can look into it: what thinks for it may be the provider.
func checkModels(ctx context.Context, rd client.Reader, now time.Time) []Result {
	refused, err := cell.RefusedProviders(ctx, rd, now)
	if err != nil {
		return []Result{{ID: "models", Layer: Platform, Component: "agents", Severity: Warn, Detail: err.Error()}}
	}
	var out []Result
	for _, p := range refused {
		out = append(out, Result{ID: ModelsID + p.Name, Layer: Platform, Component: p.Name, Severity: Warn, Detail: Refuses(p) + " " + RefusedMeans(p) + " " + RefusedHelp(p)})
	}
	return out
}

// Refuses says what a provider refuses, in a sentence.
func Refuses(p cell.RefusedProvider) string {
	switch p.Reason {
	case cellv1.WaitCredit:
		return "The AI provider " + p.Name + " says that your account there has no credit left, or reached a limit set there."
	case cellv1.WaitUnknown:
		return "The AI provider " + p.Name + " does not have the model that is chosen for it."
	}
	return "The AI provider " + p.Name + " no longer takes the key the cell has. It was deleted there, or it ran out."
}

// RefusedMeans says what that means for the cell.
func RefusedMeans(p cell.RefusedProvider) string {
	if p.Instead != "" {
		return "Until this is solved, " + p.Instead + " answers in its place, so the agents go on."
	}
	return "Until this is solved, what the agents work on waits, and apps get no answers from it. Nothing is lost: the agents go on where they were."
}

// RefusedHelp says what a person does about it.
func RefusedHelp(p cell.RefusedProvider) string {
	switch p.Reason {
	case cellv1.WaitCredit:
		return "What to do: add credit in your account at " + p.Name + ", or raise the limit there. The agents notice it by themselves within an hour."
	case cellv1.WaitUnknown:
		return "What to do: open AI in the console and choose another model for " + p.Name + "."
	}
	return "What to do: make a new key in your account at " + p.Name + ", then open AI in the console and enter it there."
}
