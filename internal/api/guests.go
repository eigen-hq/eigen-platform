package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People from outside (E-939): a tax adviser, a freelancer, a customer. They
// open only the apps they were let in to by name, and what a group they were
// put in opens. The identity holds that at every sign-in (internal/keycloak,
// guests.go); here they are made, let in and shut out, and the platform's own
// API shows them their apps and their account, nothing of the company.

// GroupGuests are the people from outside.
const GroupGuests = cell.GuestGroup

// guestCalls are what the API answers someone from outside: who they are,
// their apps and what waits for them there, their own sign-in, address and
// preferences, and what is kept about them (E-1261).
var guestCalls = map[string]bool{
	"GET /v0/whoami":                    true,
	"GET /v0/me/apps":                   true,
	"POST " + appToolPath:               true,
	"GET /v0/inbox":                     true,
	"POST /v0/inbox/snooze":             true,
	"POST " + toolsPath:                 true,
	"GET /v0/me/preferences":            true,
	"PUT /v0/me/preferences":            true,
	"GET /v0/me/companies":              true,
	"POST /v0/me/companies":             true,
	"DELETE /v0/me/companies/{domain}":  true,
	"GET /v0/me/notices":                true,
	"POST /v0/me/notices":               true,
	"DELETE /v0/me/notices/{id}":        true,
	"POST /v0/me/notices/{id}/try":      true,
	"GET /v0/me/mail-address":           true,
	"PUT /v0/me/mail-address":           true,
	"GET /v0/me/sign-in":                true,
	"DELETE /v0/me/sign-in/phones/{id}": true,
	"GET /v0/me/sessions":               true,
	"DELETE /v0/me/sessions":            true,
	"DELETE /v0/me/sessions/{id}":       true,
	"POST /v0/me/data":                  true,
}

func isGuest(groups []string) bool { return slices.Contains(groups, GroupGuests) }

// guestMay refuses someone from outside what is only for who works here.
func guestMay(c *Caller, call string) error {
	if !isGuest(c.Groups) || c.Role != RoleNone || guestCalls[call] {
		return nil
	}
	return &Error{Status: http.StatusForbidden, Code: "from-outside", Msg: "This is only for people who work here",
		Detail: "You were let in to single apps. They are on your start page.",
		Next:   []Step{{Text: "Ask the person who invited you for anything else."}}, Raw: call}
}

// guestApp is the app someone from outside is to be let in to, or why that
// does not go.
func (s *Server) guestApp(ctx context.Context, name string) (*cellv1.App, error) {
	a, err := s.app(ctx, name)
	if err != nil {
		return nil, err
	}
	title := titleOf(a)
	switch {
	case a.Spec.Owner != "":
		return nil, errorf(http.StatusConflict, "%s belongs to one person | Only they open it. | Share it with the company first, then let others in (createDeploy)", title)
	case a.Block(), a.Spec.CopyOf != nil, a.Status.URL == "" && a.Spec.Access.Auth.Mode == "none" && !a.Spec.Guarded():
		return nil, errorf(http.StatusConflict, "%s is nothing people open | It has no page to sign in to. | Choose an app they work in (listApps)", title)
	case a.Spec.Guarded():
		return nil, errorf(http.StatusConflict, "%s is still being set up | Until that is done only admins open it. | Finish its setup, then let them in (setAppSetup)", title)
	case a.Spec.Open():
		return nil, errorf(http.StatusConflict, "%s needs nobody let in | The cell's sign-in does not guard it: whoever has the address opens it. | Send them the address: %s", title, cmp.Or(a.Status.URL, "it comes once the app runs"))
	}
	return a, nil
}

func (s *Server) guestAppsNamed(ctx context.Context, names []string) ([]*cellv1.App, error) {
	var out []*cellv1.App
	for _, n := range slices.Compact(slices.Sorted(slices.Values(names))) {
		a, err := s.guestApp(ctx, n)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// signInClients are the clients people sign in to an app with, as the
// operator makes them.
func signInClients(a *cellv1.App) []string {
	out := []string{a.Name, cell.SetupClient(a.Name)}
	for _, c := range a.Spec.Access.Clients {
		out = append(out, cell.NativeClient(a.Name, c.Name))
	}
	return out
}

func (s *Server) letGuestIn(ctx context.Context, a *cellv1.App, username string) error {
	if err := s.Identity.LetIn(ctx, a.Name, signInClients(a), cell.OpensTo(&a.Spec), username); err != nil {
		return identityError(err)
	}
	s.accessChanged(ctx, username)
	return nil
}

// shutOut takes apps from someone, and what they are signed in to right now.
func (s *Server) shutOut(ctx context.Context, username string, apps []string) error {
	if len(apps) == 0 {
		return nil
	}
	defer s.accessChanged(ctx, username)
	for _, a := range apps {
		if err := s.Identity.ShutOut(ctx, a, username); err != nil {
			return identityError(err)
		}
	}
	if _, err := s.Identity.EndSessions(ctx, username); err != nil {
		return identityError(err)
	}
	return nil
}

// nowOutside ends what people who worked here until now are signed in to, their
// assistants too: the gate for those from outside stands at the sign-in, and
// what is open would never pass it (E-939, E-947). Their mailbox stays.
func (s *Server) nowOutside(ctx context.Context, usernames []string) error {
	var errs []error
	for _, name := range usernames {
		_, err1 := s.Identity.EndSessions(ctx, name)
		_, err2 := s.Identity.SignOutAssistants(ctx, name)
		s.accessChanged(ctx, name)
		errs = append(errs, err1, err2)
	}
	if err := errors.Join(errs...); err != nil {
		return identityError(err)
	}
	return nil
}

// viewPerson is viewUser with the apps someone from outside was let in to.
func (s *Server) viewPerson(ctx context.Context, u keycloak.User) (userView, error) {
	v := viewUser(u)
	if !v.Guest {
		return v, nil
	}
	apps, err := s.Identity.GuestApps(ctx, u.Username)
	if err != nil {
		return v, identityError(err)
	}
	v.Apps = apps
	return v, nil
}

// letInWords are the apps someone from outside is let in to, one a line, and
// the day until which: their invite says both in its language (E-1130). They
// know the apps, not what a cell is.
func (s *Server) letInWords(ctx context.Context, u keycloak.User) (apps, until string, err error) {
	names, err := s.Identity.GuestApps(ctx, u.Username)
	if err != nil {
		return "", "", identityError(err)
	}
	var titles []string
	for _, n := range names {
		if a, err := s.app(ctx, n); err == nil {
			titles = append(titles, titleOf(a))
		}
	}
	if u.Leave != nil {
		zone, err := s.zone(ctx)
		if err != nil {
			return "", "", err
		}
		until = u.Leave.At.In(zone).Format(time.DateOnly)
	}
	return strings.Join(titles, "\n"), until, nil
}

// outsideView is what someone from outside is told of their stay: whose
// apps they are let in to, who invited them, and when it ends by itself.
type outsideView struct {
	Company   string     `json:"company,omitempty"`
	InvitedBy string     `json:"invitedBy,omitempty"`
	Until     *time.Time `json:"until,omitempty"`
}

func (s *Server) outside(ctx context.Context, c *Caller) (*outsideView, error) {
	if !isGuest(c.Groups) || c.Role != RoleNone {
		return nil, nil
	}
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	v := &outsideView{Company: company}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	u, ok := userNamed(users, c.Username)
	if !ok {
		return v, nil
	}
	if u.Leave != nil {
		v.Until = new(u.Leave.At.UTC())
	}
	if u.Invite != nil {
		if by, ok := userNamed(users, u.Invite.By); ok && canSignIn(by) {
			v.InvitedBy = by.Name
		}
	}
	return v, nil
}

// guestsByApp are those from outside who can sign in, by the app they were
// let in to.
func (s *Server) guestsByApp(ctx context.Context, users []keycloak.User) (map[string][]boundaryPerson, error) {
	out := map[string][]boundaryPerson{}
	for _, u := range users {
		if !isGuest(u.Groups) || !canSignIn(u) {
			continue
		}
		apps, err := s.Identity.GuestApps(ctx, u.Username)
		if err != nil {
			return nil, identityError(err)
		}
		for _, a := range apps {
			out[a] = append(out[a], boundaryPerson{Username: u.Username, Name: u.Name})
		}
	}
	return out, nil
}

// guestFits checks what an account for someone from outside asks for, before
// it is made.
func (s *Server) guestFits(ctx context.Context, req *userRequest) ([]*cellv1.App, error) {
	if !req.Guest {
		if len(req.Apps) > 0 {
			return nil, errorf(http.StatusBadRequest, "Single apps go with someone from outside here | Who works here opens what everyone opens and what their groups open. | Leave the apps out, and give them single ones once they are here (setAccess). | raw: apps goes with guest")
		}
		return nil, nil
	}
	if err := s.guestsReady(); err != nil {
		return nil, err
	}
	if req.Machine {
		return nil, errorf(http.StatusBadRequest, "A program is not from outside | It gets an account of its own, with a key. | Leave one of the two out. | raw: guest and machine")
	}
	if strings.TrimSpace(req.Email) == "" {
		return nil, errorf(http.StatusBadRequest, "The mail address is missing | Someone from outside gets their invite there. | Enter the address they read. | raw: email")
	}
	if g := slices.IndexFunc(req.Groups, func(g string) bool { return roleGroup(g) && g != GroupGuests }); g >= 0 {
		return nil, noRole(req.Name, req.Groups[g])
	}
	if !slices.Contains(req.Groups, GroupGuests) {
		req.Groups = append(req.Groups, GroupGuests)
	}
	return s.guestAppsNamed(ctx, req.Apps)
}

// guestsReady refuses anyone from outside until the sign-in keeps them to
// their apps.
func (s *Server) guestsReady() error {
	if s.GuestGate.Load() {
		return nil
	}
	return errorf(http.StatusServiceUnavailable, "Nobody from outside can come in yet | The sign-in still learns to keep them to their apps, which takes a minute after a start. | Try again in a minute.")
}

func noRole(who, group string) error {
	return errorf(http.StatusConflict, "%s is from outside | They open single apps and get no part in running the platform. | If they work here now, say so first, then give them the role. | raw: %s and %s", who, GroupGuests, group)
}

// guestLoses tells whether p, a call of setGuestApps, takes an app from them:
// the list it brings replaces the one they have.
func (s *Server) guestLoses(ctx context.Context, p *planOperation) (bool, error) {
	var apps []string
	if raw := p.Body["apps"]; raw != nil && json.Unmarshal(raw, &apps) != nil {
		return true, nil // refused as it runs
	}
	have, err := s.Identity.GuestApps(ctx, p.Path["name"])
	if err != nil {
		return false, identityError(err)
	}
	return slices.ContainsFunc(have, func(a string) bool { return !slices.Contains(apps, a) }), nil
}

// setGuestApps says which apps someone from outside opens.
func (s *Server) setGuestApps(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	var req struct {
		Apps *[]string `json:"apps"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Apps == nil {
		return errorf(http.StatusBadRequest, "No app is chosen | It would stay as it is. | Say which apps they open; none closes them all. | raw: apps")
	}
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	u, ok := userNamed(users, name)
	if !ok {
		return errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
	}
	if !isGuest(u.Groups) {
		return &Error{Status: http.StatusConflict, Code: "works-here", Msg: cmp.Or(u.Name, name) + " works here",
			Detail: "They open what everyone here opens and what their groups open. This list is for people from outside.",
			Next:   []Step{{Text: "Give them the app itself: it names them among its people.", Operation: "setAccess"}, {Text: "Add them to a group that opens it.", Operation: "changeGroupMembers"}}}
	}
	have, err := s.Identity.GuestApps(ctx, name)
	if err != nil {
		return identityError(err)
	}
	want, err := s.guestAppsNamed(ctx, slices.DeleteFunc(slices.Clone(*req.Apps), func(a string) bool { return slices.Contains(have, a) }))
	if err != nil {
		return err
	}
	for _, a := range *req.Apps {
		affects(ctx, "app/"+a)
	}
	var done, gone []string
	for _, a := range want {
		if err := s.letGuestIn(ctx, a, name); err != nil {
			return err
		}
		done = append(done, "let in to "+a.Name)
	}
	for _, a := range have {
		if !slices.Contains(*req.Apps, a) {
			gone = append(gone, a)
		}
	}
	if err := s.shutOut(ctx, name, gone); err != nil {
		return err
	}
	if len(gone) > 0 {
		done = append(done, "no longer in "+strings.Join(gone, ", "))
	}
	if len(done) > 0 {
		did(ctx, calling("setGuestApps", name, map[string]any{"apps": orEmpty(have)}), "setGuestApps", "user/"+name)
	}
	actionDetail(ctx, cmp.Or(strings.Join(done, "; "), "nothing changed"))
	v, err := s.viewPerson(ctx, u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// guestGroup keeps the group of those from outside apart from the roles: who
// joins it holds none, and who is in it gets none. Who leaves it works here:
// the apps they were let in to by name go, the day it was to end too, and
// they open what everyone who works here opens.
func (s *Server) guestGroup(ctx context.Context, group string, add, remove []string) error {
	if group != GroupGuests {
		if !roleGroup(group) || len(add) == 0 {
			return nil
		}
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	if group == GroupGuests && len(add) > 0 {
		if err := s.guestsReady(); err != nil {
			return err
		}
	}
	for _, name := range add {
		u, ok := userNamed(users, name)
		if !ok {
			continue // the identity says so
		}
		if group != GroupGuests && isGuest(u.Groups) {
			return noRole(cmp.Or(u.Name, name), group)
		}
		if i := slices.IndexFunc(u.Groups, func(g string) bool { return roleGroup(g) && g != GroupGuests }); group == GroupGuests && i >= 0 {
			return errorf(http.StatusConflict, "%s has a part in running the platform | Someone from outside has none. | Take the role from them first (changeGroupMembers) | raw: %s", cmp.Or(u.Name, name), u.Groups[i])
		}
		if group == GroupGuests && u.Machine {
			return errorf(http.StatusConflict, "%s is a program | Only people are from outside. | Leave it out.", cmp.Or(u.Name, name))
		}
	}
	if group != GroupGuests {
		return nil
	}
	for _, name := range remove {
		u, ok := userNamed(users, name)
		if !ok || !isGuest(u.Groups) {
			continue
		}
		// The day was the end of what they were let in to, not of their job.
		if u.Leave != nil {
			if _, err := s.Identity.SetLeave(ctx, name, nil); err != nil {
				return identityError(err)
			}
		}
		apps, err := s.Identity.GuestApps(ctx, name)
		if err != nil {
			return identityError(err)
		}
		if err := s.shutOut(ctx, name, apps); err != nil {
			return err
		}
	}
	return nil
}

// guestSays is how a plan says what someone from outside gets.
func guestSays(apps []*cellv1.App, until *time.Time) string {
	names := make([]string, len(apps))
	for i, a := range apps {
		names[i] = titleOf(a)
	}
	s := "from outside, opens no app yet"
	if len(names) > 0 {
		s = "from outside, opens only " + cell.AndList(names)
	}
	if until != nil {
		return s + ", until " + until.UTC().Format(cell.Stamp)
	}
	return s
}

// endOf is a guest's last day as the leave their account ends with.
func endOf(at time.Time, c *Caller) *keycloak.Leave {
	return &keycloak.Leave{At: at.UTC().Truncate(time.Second), Mailbox: keycloak.MailboxStays, By: c.Username, ByID: c.ID}
}
