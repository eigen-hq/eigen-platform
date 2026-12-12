package api

import (
	"context"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"net/http"
	"slices"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The cell's AI models for people's own apps (E-492): each app calls them
// with its own key, what one person's apps spend counts together against
// the monthly limit an admin sets once, and no limit means closed.

// ownModelApps are the people's own apps that call models, each with the
// account its spend is booked on: own-<person>/<app>, or for a person's
// assistant assistant-<person> (E-506).
func (s *Server) ownModelApps(ctx context.Context) (map[string]string, error) {
	var l cellv1.AppList
	if err := s.Kube.List(ctx, &l); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, a := range l.Items {
		switch {
		case a.Spec.IsAssistant():
			out[a.Name] = cell.AssistantAccountPrefix + a.Spec.Owner
		case a.Spec.Owner != "" && a.Spec.Needs.ModelKey():
			out[a.Name] = cell.OwnAccountPrefix + a.Spec.Owner + "/" + a.Name
		}
	}
	return out, nil
}

// ownLimit is the AI limit of a person's own apps (E-492): Closed says why
// they may not call the models at all, in words for the person.
type ownLimit struct {
	Closed   string  `json:"closed,omitempty"`
	Limit    float64 `json:"limit"`
	Spent    float64 `json:"spent"`
	Currency string  `json:"currency"`
	Reached  bool    `json:"reached"`
}

func (s *Server) ownLimit(ctx context.Context, person string) (ownLimit, error) {
	b, err := s.budget(ctx)
	if err != nil {
		return ownLimit{}, err
	}
	out := ownLimit{Limit: b.OwnApps, Currency: b.Currency}
	v, _, err := s.models(ctx)
	switch {
	case err != nil:
		return out, err
	case b.OwnApps <= 0:
		out.Closed = "The AI models are closed to people's own apps: an admin opens them with a monthly limit per person, under Organization, Budget."
		return out, nil
	case !v.Configured:
		out.Closed = "The cell has no AI model yet: an admin adds one under Organization."
		return out, nil
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return out, err
	}
	out.Spent, out.Reached = sp.People[person], slices.Contains(sp.PeopleReached, person)
	return out, nil
}

// getMyModels is the AI limit of the caller's own apps.
func (s *Server) getMyModels(w http.ResponseWriter, r *http.Request, c *Caller) error {
	l, err := s.ownLimit(r.Context(), c.Username)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

// ownModelsOpen refuses with the reason while person's own apps may not
// call the models: closed, or their limit used up.
func (s *Server) ownModelsOpen(ctx context.Context, person string) error {
	l, err := s.ownLimit(ctx, person)
	switch {
	case err != nil:
		return err
	case l.Closed != "":
		return errorf(http.StatusConflict, "%s", l.Closed)
	case l.Reached:
		return errorf(http.StatusConflict, "Your own apps used this month's AI limit of %.2f %s: they get no answers until next month, or until an admin raises it under Organization, Budget.", l.Limit, l.Currency)
	}
	return nil
}
