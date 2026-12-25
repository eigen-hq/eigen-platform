package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Codes of an account that signs in no more. A client says so and stops
// asking: the sign-in would only refuse the person.
const (
	codeAccountClosed = "account-closed"
	codeAccountLocked = "account-locked"
	codeGuestClosed   = "guest-closed"
)

// signedOut answers a token that does not count. Mostly its sign-in ran out;
// but whose account was closed or locked while their page was open reads
// that, and who of the people here can open it again.
func (s *Server) signedOut(ctx context.Context, err error) *Error {
	ranOut := errorf(http.StatusUnauthorized, "Your sign-in ran out | That happens after a while without use. | Sign in again. | raw: %v", err)
	var ended *endedToken
	if !errors.As(err, &ended) {
		return ranOut
	}
	was := ended.was
	// An agent's account and a support account end with what they are for.
	if was.Role == RoleAgent || slices.Contains(was.Groups, GroupSupport) {
		return ranOut
	}
	users, lerr := s.Identity.ListUsers(ctx)
	if lerr != nil {
		s.log().Warn("why a sign-in ended stays unsaid", "error", lerr)
		return ranOut
	}
	var u *keycloak.User // nil once it is deleted
	if at := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == was.ID }); at >= 0 {
		if u = &users[at]; u.Active && u.Removed == nil {
			return ranOut
		}
	}
	here := "the company"
	if company, cerr := cell.ReadCompany(ctx, s.Kube); cerr == nil && company != "" {
		here = company
	}
	who := opensAgain(users, u, was)
	out := &Error{Status: http.StatusUnauthorized, Raw: err.Error()}
	say := func(code, what, why, next string) *Error {
		out.Code, out.Msg, out.Detail, out.Next = code, what, why, []Step{{Text: next, People: who.names}}
		return out
	}
	switch {
	case u != nil && u.Removed == nil:
		return say(codeAccountLocked, "Your account is locked for now", "Nothing opens until it is unlocked. Nothing of yours is deleted.", "Ask "+who.called+" to unlock it.")
	case isGuest(was.Groups):
		can := ", who can let you in again."
		if who.invited {
			can = ", who invited you and can let you in again."
		}
		return say(codeGuestClosed, "Your time as a guest here is over", "The apps of "+here+" you were let in to no longer open for you.", "If you still need them, ask "+who.called+can)
	}
	can := ", who can invite you again."
	if u != nil {
		can = ", who can open it again until " + u.Removed.Add(removeAfter).UTC().Format("2 January 2006") + "."
	}
	return say(codeAccountClosed, "Your account here is closed", "The apps of "+here+" no longer open for you.", "If that is a mistake, ask "+who.called+can)
}

// opener is who opens a closed account again, as its person knows them.
type opener struct {
	names  []string
	called string
	// invited: it is who invited someone from outside.
	invited bool
}

// opensAgain is whoever invited someone from outside, who knows nobody else
// here, as long as they are an admin; and the admins for everyone else. u is
// nil for a deleted account.
func opensAgain(users []keycloak.User, u *keycloak.User, was Caller) opener {
	k := teamOf(users)
	if isGuest(was.Groups) && u != nil && u.Invite != nil {
		if by, ok := userNamed(users, u.Invite.By); ok && slices.Contains(k.admins, by.Username) {
			name := k.called(by.Username)
			return opener{names: []string{name}, called: name, invited: true}
		}
	}
	names := k.others(was.Username)
	return opener{names: names, called: cmp.Or(oneOf(names), "whoever looks after the IT here")}
}
