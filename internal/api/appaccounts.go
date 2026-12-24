package api

import (
	"cmp"
	"context"
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What an app does with accounts for the admin signed in to it (E-1020): it
// takes in who starts here, invites them, and says when someone leaves. It
// gives nobody more than what everyone here has, and gets into no account
// that somebody uses.

// appTakesIn refuses an app everything about a new account but the person:
// groups, other apps and accounts of programs open things that are not the
// app's to give.
func appTakesIn(c *Caller, q *userRequest) error {
	if c.Via != ViaApp || !q.Machine && !q.Guest && q.Password == "" && len(q.Groups)+len(q.Apps) == 0 {
		return nil
	}
	return errorf(http.StatusForbidden, "An app only takes in people who work here | What they open beyond what everyone has, and accounts for guests and programs, are not an app's to give. | Add the rest on the People page of the console (changeGroupMembers)")
}

// appInvites lets an app invite only who never came and holds no role in the
// cell. An invite replaces the password: any other would let the app into an
// account that is in use, or into an admin's.
func (s *Server) appInvites(ctx context.Context, c *Caller, name string) error {
	if c.Via != ViaApp {
		return nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	// Nobody by that name: the invite itself says so.
	u, ok := userNamed(users, name)
	if !ok || s.neverCame(u) && RoleOf(u.Groups) == RoleNone {
		return nil
	}
	return &Error{Status: http.StatusConflict, Code: "has-a-way-in", Msg: cmp.Or(u.Name, u.Username) + " already has a way in",
		Detail: "A new invitation would replace their password, and an app may not do that.",
		Next:   []Step{{Text: "Did they lose it? Invite them again on the People page of the console.", Operation: "inviteUser"}}}
}

// appSaysGoodbye lets an app set only the day. Who reads the mailbox on opens
// somebody's mail, so what an admin said about it stays as it is.
func (s *Server) appSaysGoodbye(ctx context.Context, c *Caller, name string, q *leaveRequest) error {
	if c.Via != ViaApp {
		return nil
	}
	if q.Reader != "" || q.Mailbox != "" && q.Mailbox != keycloak.MailboxStays {
		return errorf(http.StatusForbidden, "An app only says when someone leaves | What happens to their mail opens it to others, or deletes it. | Say it on the People page of the console (setLeave)")
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	if u, ok := userNamed(users, name); ok && u.Leave != nil {
		q.Mailbox, q.Reader = u.Leave.Mailbox, u.Leave.Reader
	}
	return nil
}
