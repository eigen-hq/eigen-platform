package api

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// workplace is what a person needs to know about the place they work at
// (E-981).
type workplace struct {
	Company string `json:"company"`
	// Admins are the people who look after the IT, by name, without the
	// caller: whom to ask.
	Admins []string `json:"admins"`
	// Voice says that the cell writes down what one says (transcribe).
	Voice bool `json:"voice"`
	// Console is where those with a role in the cell do that work.
	Console string `json:"console,omitempty"`
}

// getMyWorkplace is open to everyone who works here: who runs the IT is no
// secret among colleagues, unlike the list of people (listUsers).
func (s *Server) getMyWorkplace(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	models, _, err := s.models(ctx)
	if err != nil {
		return err
	}
	v := workplace{Company: company, Admins: []string{}, Voice: s.voiceAway(ctx, models, cell.JobListen) == nil}
	for _, u := range users {
		if worksHere(u) && slices.Contains(u.Groups, GroupAdmins) && u.Username != c.Username {
			v.Admins = append(v.Admins, cmp.Or(u.Name, u.Username))
		}
	}
	slices.Sort(v.Admins)
	if c.Role != RoleNone && s.Console != nil {
		v.Console = "https://" + s.Console.Host + "/"
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}
