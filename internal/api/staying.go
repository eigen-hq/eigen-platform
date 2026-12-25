package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People stay signed in for weeks on a device of their own, if they ticked it
// (E-1141, keycloak.LongestStay). What a role gives is not carried around that
// long: who has one signs in again after keycloak.LongestSession.

// codeSignInAgain: the sign-in is too old for what was asked. A client has the
// person sign in, no longer ago than the max_age beside it (RFC 9470), and
// makes the call again.
const codeSignInAgain = "sign-in-again"

// weekly tells whether an account of role signs in anew every week. Agents
// sign in with a password of their own each time.
func weekly(role string) bool { return role != RoleNone && role != RoleAgent }

// tooLong is the failure of a call with a sign-in that is older than c's role
// allows, which ends with it: then every client, one that knows nothing of
// this too, gets to the sign-in page. Nil for a sign-in that will do. An
// assistant's own ends when its person removes it (E-503).
func (s *Server) tooLong(ctx context.Context, c *Caller) error {
	if !weekly(c.Role) || c.Via == ViaAssistant || c.SignedIn.IsZero() || s.now().Before(c.SignedIn.Add(keycloak.LongestSession)) {
		return nil
	}
	if _, err := s.Identity.EndStays(ctx, c.Username, s.now().Add(-keycloak.LongestSession)); err != nil {
		s.log().Warn("a sign-in that is over a week old stays open", "account", c.Username, "error", err)
	}
	e := errorf(http.StatusUnauthorized, "Please sign in again | With your rights here you do so once a week, also on a device where you stay signed in. Nothing is lost. | Sign in.")
	e.Code, e.SignedInFor = codeSignInAgain, keycloak.LongestSession
	return e
}

// endStays ends every sign-in that is older than the role of whose it is
// allows, also one that only ever opens apps and never asks the API.
func (s *Server) endStays(ctx context.Context) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, u := range users {
		if u.Machine || !u.Active || !u.Superuser && u.Support == nil && !weekly(RoleOf(u.Groups)) {
			continue
		}
		n, err := s.Identity.EndStays(ctx, u.Username, s.now().Add(-keycloak.LongestSession))
		if n > 0 {
			s.accessChanged(ctx, u.Username)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// staysEvery is how long after its week such a sign-in may last.
const staysEvery = 15 * time.Minute
