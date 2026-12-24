package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// One's own password and phones, without an admin (E-933). They change at
// the sign-in itself, which asks who it is once more; the API tells what
// there is and the way there, and takes an old phone out.

type mySignIn struct {
	Username       string     `json:"username"`
	Email          string     `json:"email,omitempty"`
	PasswordSet    *time.Time `json:"passwordSet,omitempty"`
	PasswordLength int        `json:"passwordLength"`
	Phones         []myPhone  `json:"phones"`
	PhoneRequired  bool       `json:"phoneRequired"`
	ChangePassword string     `json:"changePassword"`
	AddPhone       string     `json:"addPhone"`
	Forgotten      string     `json:"forgotten"`
}

type myPhone struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Added time.Time `json:"added"`
}

func (s *Server) getMySignIn(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	in, err := s.Identity.CredentialsOf(ctx, u.Username)
	if err != nil {
		return identityError(err)
	}
	policy, err := s.Identity.LoginPolicy(ctx)
	if err != nil {
		return identityError(err)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	here := "https://" + cfg.Host("console") + "/me?change="
	if p := s.start(); p != nil && c.Role == RoleNone {
		here = "https://" + p.Host + "/me?change="
	}
	v := mySignIn{Username: u.Username, Email: u.Email, PasswordLength: policy.PasswordMinLength, PhoneRequired: policy.SecondFactorRequired,
		Phones: []myPhone{}, ChangePassword: here + "password", AddPhone: here + "phone", Forgotten: "mail"}
	if !in.PasswordSet.IsZero() {
		v.PasswordSet = &in.PasswordSet
	}
	for _, f := range in.Factors {
		v.Phones = append(v.Phones, myPhone(f))
	}
	if s.mailsInvites(ctx, u.Username, u.Email) != nil {
		v.Forgotten = "admin"
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) removeMyPhone(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "Only you take a phone out of your sign-in | An app asked for it in your name. | Do it in Settings.")
	}
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	switch err := s.Identity.RemoveFactor(r.Context(), u.Username, r.PathValue("id")); {
	case errors.Is(err, keycloak.ErrLastFactor):
		return &Error{Status: http.StatusConflict, Code: "only-phone", Msg: "This is your only phone",
			Detail: "Without it nobody would ask for a code when you sign in, or you could not get in at all.",
			Next:   []Step{{Text: "Connect the new phone first, then take this one out", Operation: "getMySignIn"}, {Text: "It is lost? An admin removes it and lets you in again", Operation: "resetSecondFactor"}}}
	case errors.Is(err, keycloak.ErrNotFound):
		return errorf(http.StatusNotFound, "This phone is not in your sign-in | It may be out already. | See which ones there are (getMySignIn)")
	case err != nil:
		return identityError(err)
	}
	return s.getMySignIn(w, r, c)
}
