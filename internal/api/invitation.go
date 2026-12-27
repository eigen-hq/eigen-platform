package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The page behind the link an invite mails (E-1132). It asks nobody to sign
// in: who holds the link is who the invite is for, until they chose a
// password or a newer invite took its place.

type invitationView struct {
	Name     string    `json:"name"`
	Username string    `json:"username"`
	By       string    `json:"by,omitempty"`
	Company  string    `json:"company,omitempty"`
	Expires  time.Time `json:"expires"`
	Again    bool      `json:"again"`
}

type invitationOpened struct {
	Username string `json:"username"`
	// Password works once: the sign-in asks for one of their own.
	Password string `json:"password"`
}

func shownLink(r *http.Request) string {
	shown, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return shown
}

// getInvitation only looks: a mail program that opens every link uses
// nothing up.
func (s *Server) getInvitation(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	inv, err := s.Identity.Invitation(r.Context(), shownLink(r))
	if err != nil {
		return invitationOver(err)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, invitationView{Name: inv.Name, Username: inv.Username, By: inv.By, Company: inv.Company, Expires: inv.Expires.UTC(), Again: inv.Again})
	return nil
}

func (s *Server) openInvitation(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	// Who holds no link does not even wait for the lock, nor make others wait.
	if _, err := s.Identity.Invitation(ctx, shownLink(r)); err != nil {
		return invitationOver(err)
	}
	// A lock or a corrected address waits, or is seen here.
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	inv, err := s.Identity.Invitation(ctx, shownLink(r))
	if err != nil {
		return invitationOver(err)
	}
	var out invitationOpened
	if err := s.asOperator(ctx, "openInvitation", "user/"+inv.Username, "one-time password for who holds the link", func() (err error) {
		out.Username, out.Password, err = s.Identity.OpenInvitation(ctx, shownLink(r))
		return err
	}); err != nil {
		return invitationOver(err)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// invitationOver says why a link opens nothing, and who helps. Whoever holds
// an old one may be anybody, so it names nobody.
func invitationOver(err error) error {
	over := func(why, helps string) error {
		return &Error{Status: http.StatusNotFound, Code: "link-over", Msg: "This link does not work any more", Detail: why, Next: []Step{{Text: helps}}}
	}
	switch {
	case errors.Is(err, keycloak.ErrNoInvite), errors.Is(err, keycloak.ErrNotFound), errors.Is(err, keycloak.ErrNotPerson), errors.Is(err, keycloak.ErrSuperuser):
		return over("A newer invitation took its place, or a part of the link is missing.", "Open the link in the newest mail. If there is none, ask whoever invited you for a new one.")
	case errors.Is(err, keycloak.ErrInviteExpired):
		return over("It worked for seven days.", "Ask whoever invited you for a new one.")
	case errors.Is(err, keycloak.ErrInviteUsed):
		return over("You chose your password already.", "Sign in with it. If you forgot it, the sign-in page helps you to a new one.")
	case errors.Is(err, keycloak.ErrLocked):
		return over("Your account is locked for now.", "Ask whoever invited you to unlock it.")
	}
	return identityError(err)
}
