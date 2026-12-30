package api

import (
	"cmp"
	"context"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"net/http"
	"slices"
	"strings"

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
	Closed   string  `json:"closed,omitempty" said:"platform"`
	Limit    float64 `json:"limit"`
	Spent    float64 `json:"spent"`
	Currency string  `json:"currency"`
	Reached  bool    `json:"reached"`
	// all: the budget for everything is used up, not this one.
	all bool
	// none: there is no AI to open to them.
	none bool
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
		out.Closed = "The AI models are closed to people's own apps: an admin opens them with a monthly limit per person, on the AI page."
		return out, nil
	case !v.Configured:
		out.none = true
		out.Closed = "The cell has no AI model yet: an admin adds one on the AI page."
		return out, nil
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return out, err
	}
	out.Spent, out.Reached, out.all = sp.People[person], sp.Reached || slices.Contains(sp.PeopleReached, person), sp.Reached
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
	case l.none:
		return noAI("Your own apps have no AI yet | The cell has no AI to answer with. | An admin connects one under AI (setModels)")
	case l.Closed != "":
		return errorf(http.StatusConflict, "Your own apps have no AI yet | %s", l.Closed)
	case l.all:
		return errorf(http.StatusConflict, "This month's AI budget is used up | It holds for all AI in the company, so your own apps get no answers either until next month. | An admin can raise it under AI (setModelsBudget)")
	case l.Reached:
		return errorf(http.StatusConflict, "Your own apps used up this month's AI budget | They had %.2f %s and get no answers until next month. | An admin can raise it under AI (setModelsBudget)", l.Limit, l.Currency)
	}
	return nil
}

// ownAppsPerPerson is how many own apps one person runs at most (E-500).
const ownAppsPerPerson = 5

// ownAppsLeft refuses a new own app of person once they run
// ownAppsPerPerson; name is the one being started, which may replace one of
// theirs.
func (s *Server) ownAppsLeft(ctx context.Context, person, name string) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	var theirs, names []string
	for _, a := range apps.Items {
		// A person's assistant is no app they started (E-503).
		if a.Spec.Owner == person && a.Name != name && !a.Spec.IsAssistant() {
			theirs, names = append(theirs, cmp.Or(a.Spec.Title, a.Name)), append(names, a.Name)
		}
	}
	// Starts on their way count too: several at once pass no check alone.
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return err
	}
	for _, d := range starting(deploys.Items, person) {
		if n := d.Spec.Start.Name; n != name && !slices.Contains(names, n) {
			theirs, names = append(theirs, n), append(names, n)
		}
	}
	if len(theirs) >= ownAppsPerPerson {
		return errorf(http.StatusConflict, "That is one app too many | %s has %d own apps already, the most one person can have: %s. | Remove one under Your own apps first.", person, len(theirs), strings.Join(theirs, ", "))
	}
	return nil
}
