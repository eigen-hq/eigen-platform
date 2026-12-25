package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// preferencesView is a person's preferences (E-554) and what they govern
// for them: the zone the quiet hours count in, and whether and where the
// platform mails them its warnings.
type preferencesView struct {
	cell.Preferences
	TimeZone string `json:"timeZone"`
	// Warned: the person gets the cell's warnings, as an admin.
	Warned bool `json:"warned"`
	// Mail is the address warnings and emergencies go to; "" for none.
	Mail string `json:"mail"`
}

// self is the caller's own account; 404 for one that is no person.
func (s *Server) self(r *http.Request, c *Caller) (*keycloak.User, error) {
	if c.Role == RoleAgent {
		return nil, errorf(http.StatusForbidden, "these settings are a person's; an agent has none")
	}
	u, err := s.requesterOf(r.Context(), cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID})
	if err != nil {
		return nil, err
	}
	if u == nil || u.Machine {
		return nil, errorf(http.StatusNotFound, "Your account cannot do this | It is locked, or belongs to a program. | Ask an admin to look at it under Team.")
	}
	return u, nil
}

func (s *Server) viewPreferences(r *http.Request, u *keycloak.User) (preferencesView, error) {
	loc, err := cell.Zone(r.Context(), s.Kube)
	if err != nil {
		return preferencesView{}, err
	}
	v := preferencesView{Preferences: preferencesOf(u), TimeZone: loc.String(), Warned: slices.Contains(u.Groups, GroupAdmins)}
	if v.Warned {
		v.Mail = u.Email
	}
	return v, nil
}

// preferencesOf are u's, the defaults where the identity gave none.
func preferencesOf(u *keycloak.User) cell.Preferences {
	p := u.Preferences
	if p.Check() != nil {
		p = cell.DefaultPreferences
		p.Language = cell.LanguageOf(u.Preferences.Language)
	}
	p.Morning = cmp.Or(p.Morning, cell.MorningOn)
	return p
}

func (s *Server) getMyPreferences(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	v, err := s.viewPreferences(r, u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// setMyPreferences keeps the caller's preferences on their account; their
// next task, mail and warning follow them. Not for apps: how a person is
// spoken to is theirs to say.
func (s *Server) setMyPreferences(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "a person sets their preferences themselves")
	}
	var p cell.Preferences
	if err := readJSON(r, &p); err != nil {
		return err
	}
	if err := p.Check(); err != nil {
		return unfit(err)
	}
	if _, err := s.self(r, c); err != nil {
		return err
	}
	u, err := s.Identity.SetPreferences(r.Context(), c.Username, p)
	if err != nil {
		return identityError(err)
	}
	v, err := s.viewPreferences(r, &u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// quietNow tells who is in their quiet hours now (E-554): what can wait
// reaches them later, or in the console.
func (s *Server) quietNow(ctx context.Context) (func(keycloak.User) bool, error) {
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	now := s.now()
	return func(u keycloak.User) bool { return u.Preferences.Quiet(now, loc) }, nil
}
