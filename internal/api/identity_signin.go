package api

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// How a person signs in: locks, sessions, second factor, password, and the rules for all.

// mayChange runs under lockMail, before a lock, second-factor reset or
// removal holds the mail passwords (E-215). A request that ended while it
// waited, or a person the identity refuses (missing, a machine account, a
// superuser), changes nothing and holds nothing.
func (s *Server) mayChange(r *http.Request, name string) error {
	if err := r.Context().Err(); err != nil {
		return fmt.Errorf("nothing is changed for %s: the request ended while it waited: %w", name, err)
	}
	if err := s.Identity.CheckPerson(r.Context(), name); err != nil {
		return identityError(err)
	}
	return nil
}

func (s *Server) lockUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := notYourself(name, c, "lock"); err != nil {
		return err
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	// Neither a client that goes away nor an API that ends after the lock
	// may leave the mail passwords valid (E-215).
	ctx, cancel := detached(r.Context())
	defer cancel()
	if err := s.holdMail(ctx, name); err != nil {
		return err
	}
	u, err := s.Identity.LockUser(ctx, name)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(ctx, name)
	waits, err := s.revokeMail(ctx, name, name+" is locked")
	if err != nil {
		return err
	}
	v := viewUser(u)
	v.MailRevoking = waits
	writeJSON(w, http.StatusOK, v)
	return nil
}

// unlockUser also restores a removed person (E-271); it takes the mail
// lock, so the deletion of a person due waits for it or sees them restored.
func (s *Server) unlockUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	// Not even with a token from before the removal.
	if err := notYourself(name, c, "unlock"); err != nil {
		return err
	}
	// A support account opens only through support access (E-392).
	if _, err := s.supportAccount(r.Context(), name); err == nil {
		return errorf(http.StatusConflict, "%s is a support account | Support gets in for a while, not for good. | Let them in under Support, for as long as you need them.", name)
	} else if apiErr := (*Error)(nil); !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		return err
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	u, err := s.Identity.UnlockUser(r.Context(), name)
	if err != nil {
		return identityError(err)
	}
	// The shared mailboxes they read come back (E-573).
	s.syncSharedNow(r.Context())
	if err := s.openDevices(r.Context(), u.UID); err != nil {
		return upstream(http.StatusBadGateway, err, "%s can sign in again, but their computers are still locked", cmp.Or(u.Name, name))
	}
	writeJSON(w, http.StatusOK, viewUser(u))
	return nil
}

func (s *Server) endSessions(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := notYourself(name, c, "sign out"); err != nil {
		return err
	}
	n, err := s.Identity.EndSessions(r.Context(), name)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context(), name)
	writeJSON(w, http.StatusOK, map[string]int{"ended": n})
	return nil
}

// sessionView is one open sign-in of a person: the apps it opened by name,
// the console and the start page apart; other login clients of the platform are left out.
type sessionView struct {
	Address  string    `json:"address"`
	Started  time.Time `json:"started"`
	LastSeen time.Time `json:"lastSeen"`
	// Stays: they ticked to stay signed in on this device (E-1141).
	Stays   bool     `json:"stays"`
	Console bool     `json:"console"`
	Start   bool     `json:"start"`
	Apps    []string `json:"apps"`
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ss, err := s.Identity.Sessions(r.Context(), r.PathValue("name"))
	if err != nil {
		return identityError(err)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	out := make([]sessionView, 0, len(ss))
	for _, x := range ss {
		v := sessionView{Address: x.Address, Started: x.Started, LastSeen: x.LastSeen, Stays: x.Stays, Apps: []string{}}
		for _, c := range x.Clients {
			switch {
			case c == keycloak.ConsoleClient:
				v.Console = true
			case c == keycloak.StartClient:
				v.Start = true
			case slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Name == c }):
				v.Apps = append(v.Apps, c)
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) resetSecondFactor(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := notYourself(name, c, "reset the second factor of"); err != nil {
		return err
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	ctx, cancel := detached(r.Context())
	defer cancel()
	if err := s.holdMail(ctx, name); err != nil {
		return err
	}
	n, err := s.Identity.ResetSecondFactor(ctx, name)
	if err != nil {
		return identityError(err)
	}
	// Nothing was there to reset: the record says so and no admin is warned
	// of a reset that changed nothing (E-1352), on a plan's way as on this one.
	actionDetail(r.Context(), "removed "+strconv.Itoa(n))
	if n == 0 {
		actionUnchanged(r.Context())
	}
	waits, err := s.revokeMail(ctx, name, "the second factor is reset")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		Removed      int  `json:"removed"`
		MailRevoking bool `json:"mailRevoking,omitempty"`
	}{n, waits})
	return nil
}

// replacePassword is for a password someone else may know (E-930): it opens
// nothing any more, everyone signed in with it is out, and the person gets
// the way to a new one.
func (s *Server) replacePassword(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := notYourself(name, c, "replace the password of"); err != nil {
		return err
	}
	if err := s.endPassword(r, name); err != nil {
		return err
	}
	// What is shut stays shut, whatever becomes of the way back in.
	if err := s.inviteUser(w, r, c); err != nil {
		return upstream(http.StatusBadGateway, err, "The old password of %s opens nothing any more, but no way to a new one went out yet; send it again with inviteUser", name)
	}
	return nil
}

func (s *Server) endPassword(r *http.Request, name string) error {
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	ctx, cancel := detached(r.Context())
	defer cancel()
	if err := s.holdMail(ctx, name); err != nil {
		return err
	}
	if err := s.Identity.ReplacePassword(ctx, name); err != nil {
		return identityError(err)
	}
	_, err = s.revokeMail(ctx, name, "the password of "+name+" is replaced")
	return err
}

// dormantAfter is how long an account goes unused before the security
// overview names it.
const dormantAfter = 90 * 24 * time.Hour

type securityView struct {
	DormantAfterDays int      `json:"dormantAfterDays"`
	Admins           []string `json:"admins"`
	AdminScripts     []string `json:"adminScripts"`
	NoSecondFactor   []string `json:"noSecondFactor"`
	Dormant          []string `json:"dormant"`
}

// spareAdmin says that the account the installation made is only the way in
// for emergencies: an admin has an account of their own (E-681), so nobody
// counts it as a person.
func spareAdmin(users []keycloak.User) bool {
	return slices.ContainsFunc(users, func(u keycloak.User) bool { return worksHere(u) && slices.Contains(u.Groups, GroupAdmins) })
}

// security names who can change everything, which people sign in with a
// password alone, and which accounts nobody uses. Locked accounts sign in
// nowhere and are left out.
func (s *Server) security(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var users []keycloak.User
	var factors map[string]bool
	g, ctx := errgroup.WithContext(r.Context())
	g.Go(func() (err error) { users, err = s.Identity.ListUsers(ctx); return })
	g.Go(func() (err error) { factors, err = s.Identity.SecondFactors(ctx); return })
	if err := g.Wait(); err != nil {
		return identityError(err)
	}
	out := securityView{DormantAfterDays: int(dormantAfter.Hours() / 24), Admins: []string{}, AdminScripts: []string{}, NoSecondFactor: []string{}, Dormant: []string{}}
	spare := spareAdmin(users)
	for _, u := range users {
		if !u.Active || spare && u.Username == "admin" {
			continue
		}
		if u.Superuser || slices.Contains(u.Groups, GroupAdmins) {
			if u.Machine {
				out.AdminScripts = append(out.AdminScripts, u.Username)
			} else {
				out.Admins = append(out.Admins, u.Username)
			}
		}
		has, person := factors[u.Username]
		if !person {
			continue
		}
		if !has {
			out.NoSecondFactor = append(out.NoSecondFactor, u.Username)
		}
		if _, long := s.dormant(u); long {
			out.Dormant = append(out.Dormant, u.Username)
		}
	}
	for _, l := range [][]string{out.Admins, out.AdminScripts, out.NoSecondFactor, out.Dormant} {
		sort.Strings(l)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getLoginPolicy(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	p, err := s.Identity.LoginPolicy(r.Context())
	if err != nil {
		return identityError(err)
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// setLoginPolicy takes both settings; a field left out would read as off.
func (s *Server) setLoginPolicy(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		SecondFactorRequired *bool `json:"secondFactorRequired"`
		PasswordMinLength    *int  `json:"passwordMinLength"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.SecondFactorRequired == nil || req.PasswordMinLength == nil {
		return errorf(http.StatusBadRequest, "secondFactorRequired and passwordMinLength are required")
	}
	if n := *req.PasswordMinLength; n < 8 || n > 128 {
		return errorf(http.StatusBadRequest, "This length does not work | A password has 8 to 128 characters here. | Pick a number in between.")
	}
	p, err := s.Identity.SetLoginPolicy(r.Context(), keycloak.LoginPolicy{SecondFactorRequired: *req.SecondFactorRequired, PasswordMinLength: *req.PasswordMinLength})
	if err != nil {
		return identityError(err)
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// createUserToken gives a script's machine account a new app password; the
// one before stops working. An agent's account is refused: its password is
// the platform's (Secret cell-agent-<name>).
func (s *Server) createUserToken(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name := r.PathValue("name")
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	if i := slices.IndexFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, name) }); i >= 0 && slices.Contains(users[i].Groups, GroupAgents) {
		return errorf(http.StatusConflict, "%s belongs to an agent | The platform keeps its password itself, so there is none to set. | Nothing to do here.", name)
	}
	token, err := s.Identity.CreateAppPassword(r.Context(), name)
	if err != nil {
		return identityError(err)
	}
	writeJSON(w, http.StatusCreated, map[string]string{"token": token})
	return nil
}
