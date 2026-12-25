package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Human support (E-392): the people who support the cell from outside have
// accounts in GroupSupport, locked until an admin lets one in, at a level
// and for a while. Then the API gives them a support role, call by call,
// so the grant ends at its time whatever token they still hold, and every
// call they make is in the action record, reads too. A sweep locks the
// account again once its time is up.

const (
	GroupSupport = "cell-support"
	// Look reads what a viewer reads and an app's pods, logs, events and
	// usage; fix also restarts, backs up and restores an app.
	SupportLook = "look"
	SupportFix  = "fix"
	// The roles of a support account while let in. They have no rank: a
	// route opens to them only through supportMay.
	RoleSupportLook = "support-look"
	RoleSupportFix  = "support-fix"
	// supportMax is how long one grant lasts at most.
	supportMax = 72 * time.Hour
)

// supportWrites are the changing calls a support role may make. An
// allowlist: a route added later stays closed to support until it is named
// here. Nothing here outlives the grant: no people, rights, agents,
// tokens, settings or support access itself.
var supportWrites = map[string]map[string]bool{
	RoleSupportLook: {},
	RoleSupportFix: {"POST /v0/apps/{name}/restart": true, "POST /v0/apps/{name}/backups": true,
		"POST /v0/apps/{name}/restore": true},
}

// supportReads are the reads past a viewer's that a support role makes
// to find a fault. Not the action record: who did what to whom is the
// auditors'.
var supportReads = map[string]bool{"GET /v0/apps/{name}/pods": true, "GET /v0/apps/{name}/logs": true,
	"GET /v0/apps/{name}/events": true, "GET /v0/apps/{name}/usage": true}

// supportMay tells whether a support role may call rt: every read a viewer
// may, the reads above, who it is and its level's writes. Not the reads
// open to everyone signed in (E-405): they read by the caller's own
// groups, and the context index would give support what the company
// shares with all.
func supportMay(role string, rt route) bool {
	writes, ok := supportWrites[role]
	if !ok {
		return false
	}
	call := rt.method + " " + rt.path
	if rt.method == http.MethodGet && (rt.role != RoleNone && rank[rt.role] <= rank[RoleViewer] || supportReads[call] || call == "GET /v0/whoami") {
		return true
	}
	// Its assistant's tools: each call of one asks here again.
	return writes[call] || call == "POST "+toolsPath
}

// asSupport is c with the role its grant gives now: a copy, as the
// caller is cached past the grant's end. A member of GroupSupport who is
// also in a role group keeps that role.
func (s *Server) asSupport(ctx context.Context, c *Caller) (*Caller, error) {
	if c.Role != RoleNone || !slices.Contains(c.Groups, GroupSupport) {
		return c, nil
	}
	sc := *c
	sc.Support = "support, not let in"
	g, err := s.Identity.Support(ctx, c.Username)
	if err != nil {
		return nil, identityError(err)
	}
	if g != nil && g.Until.After(s.now()) {
		sc.Role = map[string]string{SupportLook: RoleSupportLook, SupportFix: RoleSupportFix}[g.Level]
		if sc.Role == "" {
			sc.Role = RoleNone
		}
		sc.Support = fmt.Sprintf("support (%s until %s, let in by %s)", g.Level, g.Until.UTC().Format(cell.Stamp), g.By)
	}
	return &sc, nil
}

type supportView struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email,omitempty"`
	// Open: let in now; the rest describes the grant.
	Open   bool       `json:"open"`
	Level  string     `json:"level,omitempty"`
	Since  *time.Time `json:"since,omitempty"`
	Until  *time.Time `json:"until,omitempty"`
	Reason string     `json:"reason,omitempty"`
	By     string     `json:"by,omitempty"`
	// Invite says, in a grant's answer, whether the invite went out.
	Invite string `json:"invite,omitempty" said:"platform"`
}

func (s *Server) viewSupport(u keycloak.User) supportView {
	v := supportView{Username: u.Username, Name: u.Name, Email: u.Email}
	if g := u.Support; g != nil && u.Active && g.Until.After(s.now()) {
		since, until := g.Since, g.Until
		v.Open, v.Level, v.Since, v.Until, v.Reason, v.By = true, g.Level, &since, &until, g.Reason, g.By
	}
	return v
}

// supportAccounts are the members of the support group who are nothing
// else: a person with a role from another group, a machine account or a
// superuser put in it keeps what they are, stays open and is never swept.
func (s *Server) supportAccounts(ctx context.Context) ([]keycloak.User, error) {
	all, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	return supportOf(all), nil
}

func supportOf(all []keycloak.User) []keycloak.User {
	return slices.DeleteFunc(all, func(u keycloak.User) bool {
		return !slices.Contains(u.Groups, GroupSupport) || RoleOf(u.Groups) != RoleNone || u.Machine || u.Superuser
	})
}

// supportAccount is the support account of the name; with none, the only
// one there is.
func (s *Server) supportAccount(ctx context.Context, name string) (keycloak.User, error) {
	all, err := s.supportAccounts(ctx)
	if err != nil {
		return keycloak.User{}, identityError(err)
	}
	if name == "" {
		if len(all) != 1 {
			return keycloak.User{}, errorf(http.StatusBadRequest, "Whom to let in is not chosen | There are %d support accounts. | Choose one. | raw: account, group %s", len(all), GroupSupport)
		}
		return all[0], nil
	}
	i := slices.IndexFunc(all, func(u keycloak.User) bool { return strings.EqualFold(u.Username, name) })
	if i < 0 {
		return keycloak.User{}, errorf(http.StatusNotFound, "%s is not from support | Only support accounts get in this way. | An admin adds them to the group %s first.", name, GroupSupport)
	}
	return all[i], nil
}

func (s *Server) listSupport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	all, err := s.supportAccounts(r.Context())
	if err != nil {
		return identityError(err)
	}
	out := []supportView{}
	for _, u := range all {
		out = append(out, s.viewSupport(u))
	}
	slices.SortFunc(out, func(a, b supportView) int { return strings.Compare(a.Username, b.Username) })
	writeJSON(w, http.StatusOK, out)
	return nil
}

type supportRequest struct {
	// Account is the support account to let in; empty for the only one.
	Account string `json:"account,omitempty"`
	Reason  string `json:"reason"`
	Level   string `json:"level,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

// check fills the defaults (look, four hours) and refuses the rest.
func (q *supportRequest) check() error {
	q.Reason = strings.TrimSpace(q.Reason)
	if q.Reason == "" {
		return errorf(http.StatusBadRequest, "One sentence is missing | Support should know where to look. | Say in a few words what it is about.")
	}
	if q.Level == "" {
		q.Level = SupportLook
	}
	if q.Level != SupportLook && q.Level != SupportFix {
		return errorf(http.StatusBadRequest, "level: %q is neither %s nor %s", q.Level, SupportLook, SupportFix)
	}
	if q.Minutes == 0 {
		q.Minutes = 240
	}
	if q.Minutes < 1 || time.Duration(q.Minutes)*time.Minute > supportMax {
		return errorf(http.StatusBadRequest, "This is no time they can stay | %d minutes are the most. | Choose a shorter time.", int(supportMax/time.Minute))
	}
	return nil
}

// proposeSupport checks an agent's proposal to let support in (E-202).
func proposeSupport(body []byte) (any, []string, error) {
	var q supportRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	return q, nil, q.check()
}

func (s *Server) grantSupport(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if !s.SupportGate.Load() {
		return errorf(http.StatusServiceUnavailable, "The sign-in is still getting ready | Support would get further than it should right now. | Try again in a minute.")
	}
	var q supportRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := q.check(); err != nil {
		return err
	}
	u, err := s.supportAccount(r.Context(), q.Account)
	if err != nil {
		return err
	}
	if strings.EqualFold(u.Username, c.Username) {
		return errorf(http.StatusForbidden, "You cannot let yourself in | Someone else has to agree, so %s cannot do it alone. | Ask another admin.", c.Username)
	}
	if u.Removed != nil {
		return errorf(http.StatusConflict, "%s was removed | Their account waits to be deleted. | Delete it now and add them again.", u.Username)
	}
	now := s.now().UTC().Truncate(time.Second)
	g := keycloak.SupportGrant{Level: q.Level, Since: now, Until: now.Add(time.Duration(q.Minutes) * time.Minute), Reason: q.Reason, By: c.Username}
	u, err = s.Identity.GrantSupport(r.Context(), u.Username, g)
	if err != nil {
		return identityError(err)
	}
	v := s.viewSupport(u)
	v.Invite = s.supportInvite(r.Context(), u, g.Until)
	actionDetail(r.Context(), fmt.Sprintf("%s until %s: %s; %s", g.Level, g.Until.UTC().Format(cell.Stamp), g.Reason, v.Invite))
	writeJSON(w, http.StatusOK, v)
	return nil
}

// supportInvite mails the account let in the people's invite, with a link
// that works until the grant ends. Without mail it sends nothing: a
// one-time password in the grant's answer would reach no one when an
// admin approves an agent's proposal.
func (s *Server) supportInvite(ctx context.Context, u keycloak.User, until time.Time) string {
	m, err := s.Identity.GetMail(ctx)
	switch {
	case err != nil:
		return "the invite failed: " + err.Error() + "; invite them from People"
	case m == nil:
		return "no invite went out: the cell sends no mail; invite them from People for a one-time password"
	case u.Email == "":
		return "no invite went out: " + u.Username + " has no address; invite them from People for a one-time password"
	}
	inv, err := s.invite(ctx, u.Username, until.Sub(s.now()))
	switch {
	case err != nil:
		return "the invite failed: " + err.Error() + "; invite them from People"
	case !inv.Mailed:
		// Mail went away since the check: the one-time password is lost.
		return "no invite went out: the cell stopped sending mail; invite them from People for a one-time password"
	}
	return "an invite went to " + u.Email + ", valid until the access ends"
}

func (s *Server) endSupport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if r.PathValue("name") == "" {
		return errorf(http.StatusBadRequest, "Nobody is chosen yet | Support comes in with an account of its own. | Pick one.")
	}
	u, err := s.supportAccount(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if u, err = s.Identity.EndSupport(r.Context(), u.Username); err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context(), u.Username)
	writeJSON(w, http.StatusOK, s.viewSupport(u))
	return nil
}

// expireSupport locks the support accounts whose time is up, and any open
// without a grant (one an admin unlocked in the identity, or added to the
// group while open).
func (s *Server) expireSupport(ctx context.Context) error {
	all, err := s.supportAccounts(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, u := range all {
		if !u.Active || u.Support != nil && u.Support.Until.After(s.now()) {
			continue
		}
		detail := "open without support access"
		if u.Support != nil {
			detail = "support access ended at " + u.Support.Until.UTC().Format(cell.Stamp)
		}
		errs = append(errs, s.endSupportNow(ctx, u.Username, detail))
	}
	return errors.Join(errs...)
}

// endSupportNow locks a support account for the sweep.
func (s *Server) endSupportNow(ctx context.Context, name, detail string) error {
	return s.asOperator(ctx, "endSupport", "user/"+name, detail, func() error {
		_, err := s.Identity.EndSupport(ctx, name)
		s.accessChanged(ctx, name)
		return err
	})
}

// asOperator runs do, a change the platform makes by itself, recorded
// first: without the record it does not run.
func (s *Server) asOperator(ctx context.Context, action, target, detail string, do func() error) error {
	if s.Actions == nil {
		return do()
	}
	id, err := s.Actions.StartAction(ctx, store.Action{ActorKind: store.ByOperator, Actor: operator, Action: action, Targets: []string{target}, StartedAt: s.now().UTC()})
	if err != nil {
		return fmt.Errorf("%s of %s not done: its record in the audit log: %w", action, target, err)
	}
	outcome := store.Succeeded
	// Also a panic is an end: the record would say running until the API restarts.
	if err = cell.Try(ctx, func(context.Context) error { return do() }); err != nil {
		outcome, detail = store.Failed, err.Error()
	}
	return errors.Join(err, s.Actions.EndAction(ctx, id, s.now().UTC(), outcome, detail, nil))
}

// supportDone says whom an approval let in, from grantSupport's answer.
func supportDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v supportView
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", fmt.Errorf("reading the grant's answer: %w", err)
	}
	if !v.Open || v.Until == nil {
		return "", errors.New("the grant answered without an open account")
	}
	return fmt.Sprintf("%s from support is let in to %s until %s; %s", v.Username, v.Level, v.Until.UTC().Format(cell.Stamp), v.Invite), nil
}
