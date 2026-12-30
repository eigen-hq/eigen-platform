package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// Users and groups live in the identity; the API passes them through. An
// identity change is not an app change and has no ChangeRequest; the
// identity keeps its own event log.

func identityError(err error) error {
	var ke *keycloak.Error
	if errors.As(err, &ke) && ke.Status < 500 {
		return errorf(ke.Status, "The sign-in service did not accept this | Something in it does not fit its rules. | Check what you entered. | raw: %s", ke.Body)
	}
	for _, k := range identityRefusals {
		if errors.Is(err, k.err) {
			return errorf(k.status, k.says+" | raw: %v", err)
		}
	}
	return err
}

// identityRefusals is what the sign-in service refuses, as people read it.
var identityRefusals = []struct {
	err    error
	status int
	says   string
}{
	{keycloak.ErrNotFound, http.StatusNotFound, "Nobody and no group of this name is here | It has another name, or was removed. | See who is there (listUsers)"},
	{keycloak.ErrSuperuser, http.StatusForbidden, "This account cannot be changed here | It holds the highest rights over the sign-in itself. | Change it in the sign-in service, under Apps."},
	{keycloak.ErrInvalidName, http.StatusBadRequest, "This name does not work | It has characters nobody can see. | Type it again instead of pasting it."},
	{keycloak.ErrNotPerson, http.StatusBadRequest, "This account belongs to a program | Only people can do this. | Pick a person (listUsers)"},
	{keycloak.ErrPerson, http.StatusBadRequest, "People have no app password for this | They sign in with their own password and a code from their phone. | Make an account for the program instead."},
	{keycloak.ErrWeakPassword, http.StatusBadRequest, "This password is too short | Someone could guess it. | Take a longer one; three or four words are easy to remember."},
	{keycloak.ErrFactorStep, http.StatusConflict, "One way to sign in cannot ask for the code | Somebody took that step out of it in the sign-in service. All the others are set. | Put the step back there, under Apps."},
	{keycloak.ErrReserved, http.StatusConflict, "This name is reserved | The platform needs it itself. | Pick another one."},
	{keycloak.ErrExists, http.StatusConflict, "This name is taken | There is one of this name already. | Pick another one."},
	{keycloak.ErrLocked, http.StatusConflict, "This account is locked | So it cannot do this. | Unlock it under Team first (listUsers)"},
	{keycloak.ErrStructure, http.StatusConflict, "Teams and departments do not fit like this | A team belongs to one department, and a department stands by itself. A department with teams stays one. | Move its teams first."},
}

type userView struct {
	Username  string     `json:"username"`
	Name      string     `json:"name"`
	Email     string     `json:"email,omitempty"`
	Address   string     `json:"address,omitempty"`
	Groups    []string   `json:"groups"`
	Active    bool       `json:"active"`
	LastLogin *time.Time `json:"lastLogin,omitempty"`
	// Opens are the apps they open, only for one person (getUser).
	Opens []openedApp `json:"opens,omitzero"`
	// NotInvited is why the invitation asked for did not go out.
	NotInvited string `json:"notInvited,omitempty" said:"platform"`
	// Machine: an account for a script or an agent; it signs in with an
	// app password and no second factor.
	Machine bool `json:"machine,omitempty"`
	// Guest: from outside, opens only Apps, those they were let in to by
	// name, and what their groups open (E-939).
	Guest bool     `json:"guest,omitempty"`
	Apps  []string `json:"apps,omitempty"`
	// MailRevoking: a lock whose mail passwords wait for a mail server
	// that is gone (E-215).
	MailRevoking bool `json:"mailRevoking,omitempty"`
	// DeleteAt: a removed person, locked until the platform deletes them
	// then; an unlock restores them (E-271).
	DeleteAt *time.Time `json:"deleteAt,omitempty"`
	// MailboxGoes: the mailbox goes with the removed person (E-272).
	MailboxGoes bool `json:"mailboxGoes,omitempty"`
	// Leave: their access closes by itself then (E-627).
	Leave *leaveView `json:"leave,omitempty"`
	// OwnApps are the person's own apps, their assistant among them,
	// which a removal takes along (E-524); in a removal's answer each
	// names the change that removes it.
	OwnApps []ownedApp `json:"ownApps,omitempty"`
	// CancelledDeploys: their own deploys under way, which a removal
	// cancels.
	CancelledDeploys []string `json:"cancelledDeploys,omitempty"`
	// LockedComputers: their computers, which a removal locks (E-898).
	LockedComputers []string `json:"lockedComputers,omitempty"`
	// Invite is the last invite: waiting, expired or taken up (E-563).
	Invite *inviteState `json:"invite,omitempty"`
}

// inviteState is the last invite a person got. State is "pending" (not
// used yet and still valid), "expired" (a mailed link that ran out unused)
// or "accepted" (they signed in after it was sent).
type inviteState struct {
	State   string     `json:"state"`
	SentAt  time.Time  `json:"sentAt"`
	Expires *time.Time `json:"expires,omitempty"`
	By      string     `json:"by,omitempty"`
}

func viewInvite(n *keycloak.InviteNote, last *time.Time, now time.Time) *inviteState {
	if n == nil {
		return nil
	}
	v := &inviteState{State: "pending", SentAt: n.At.UTC(), By: n.By}
	if !n.Expires.IsZero() {
		e := n.Expires.UTC()
		v.Expires = &e
	}
	switch {
	case last != nil && !last.Before(n.At):
		v.State = "accepted"
	case v.Expires != nil && !now.Before(*v.Expires):
		v.State = "expired"
	}
	return v
}

// ownedApp is one of a person's own apps.
type ownedApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Image is the repository of its image, for its logo.
	Image     string `json:"image,omitempty"`
	Assistant bool   `json:"assistant,omitempty"`
	Change    string `json:"change,omitempty"`
}

func owned(a *cellv1.App) ownedApp {
	o := ownedApp{Name: a.Name, Title: titleOf(a), Assistant: a.Spec.IsAssistant()}
	if img := a.Spec.Source.Image; img != nil {
		o.Image = img.Repository
	}
	return o
}

// removeAfter is how long a removed person stays restorable (E-271).
const removeAfter = 20 * 24 * time.Hour

func viewUser(u keycloak.User) userView {
	groups := u.Groups
	if groups == nil {
		groups = []string{}
	}
	sort.Strings(groups)
	v := userView{Username: u.Username, Name: u.Name, Email: u.Email, Address: u.Address, Groups: groups, Active: u.Active, LastLogin: u.LastLogin, Machine: u.Machine, Guest: isGuest(u.Groups), Invite: viewInvite(u.Invite, u.LastLogin, time.Now()), Leave: viewLeave(u.Leave)}
	if u.Removed != nil {
		at := u.Removed.Add(removeAfter)
		v.DeleteAt, v.MailboxGoes = &at, u.DropMailbox
	}
	return v
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	out := []userView{}
	for _, u := range users {
		v, err := s.viewPerson(r.Context(), u)
		if err != nil {
			return err
		}
		for i := range apps.Items {
			if a := &apps.Items[i]; a.Spec.Owner == u.Username {
				v.OwnApps = append(v.OwnApps, owned(a))
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// openedApp is an app a person opens, and what lets them in.
type openedApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	By    string `json:"by"`
	// Groups are those of the person's that open it, for by group.
	Groups []string `json:"groups,omitempty"`
}

// getUser is one person with the apps they open and why (E-1281): which apps
// does Lea have, and what does somebody need who is to have the same.
func (s *Server) getUser(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == r.PathValue("name") })
	if i < 0 {
		return identityError(keycloak.ErrNotFound)
	}
	u := users[i]
	v, err := s.viewPerson(ctx, u)
	if err != nil {
		return err
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return identityError(err)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	// A team opens what its department opens.
	in := map[string]bool{}
	for _, g := range groups {
		if slices.Contains(u.Groups, g.Name) {
			in[g.Name] = true
			if g.Parent != "" {
				in[g.Parent] = true
			}
		}
	}
	v.Opens = []openedApp{}
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Spec.Owner == u.Username {
			v.OwnApps = append(v.OwnApps, owned(a))
			continue
		}
		if !mapped(a) || u.Machine {
			continue
		}
		// The sign-in decides who gets in, so it is asked and not worked out.
		// An app that has none asks nobody.
		if ok, err := s.mayUse(ctx, u.Username, a); err != nil || !ok {
			if err != nil && !aboutOne(err) {
				return identityError(err)
			}
			continue
		}
		o := openedApp{Name: a.Name, Title: titleOf(a), By: "everyone"}
		if a.Spec.Guarded() {
			o.By = "setup"
		} else if len(a.Spec.Access.Groups) > 0 {
			o.By = "person"
			own := ownGroup(a.Name, a.Spec.Access.Groups, groups)
			for _, g := range a.Spec.Access.Groups {
				if in[g] && (own == nil || own.Name != g) {
					o.By, o.Groups = "group", append(o.Groups, g)
				}
			}
		} else if v.Guest && !a.Spec.Open() {
			// An open app lets everyone in, so a guest opens it like anyone
			// else, not because they were invited to it (E-1352).
			o.By = "person"
		}
		v.Opens = append(v.Opens, o)
	}
	slices.SortFunc(v.Opens, func(a, b openedApp) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	writeJSON(w, http.StatusOK, v)
	return nil
}

// userName is the username pattern the API declares.
var userName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,62}$`)

type userRequest struct {
	Username string   `json:"username"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Password string   `json:"password"`
	Groups   []string `json:"groups"`
	Machine  bool     `json:"machine"`
	// Someone from outside (E-939): the apps they open, and when their
	// access ends by itself.
	Guest bool       `json:"guest"`
	Apps  []string   `json:"apps"`
	Until *time.Time `json:"until"`
	// Invite mails their invite in the same step (E-1136).
	Invite bool `json:"invite"`
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req userRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := appTakesIn(c, &req); err != nil {
		return err
	}
	if err := s.recent(r.Context(), c, adminWithin(req.Groups...)); err != nil {
		return err
	}
	if req.Name == "" {
		return errorf(http.StatusBadRequest, "The name is missing | An account needs the name of who or what it is for. | Say the name, such as Anna Weber.")
	}
	if req.Machine && req.Password != "" {
		return errorf(http.StatusBadRequest, "Programs have no password of their own | They sign in with an app password. | Make one for it instead.")
	}
	if req.Invite && req.Machine {
		return errorf(http.StatusBadRequest, "A program gets no invitation | It signs in with an app password. | Make one for it instead (createUserToken)")
	}
	if req.Invite && req.Password != "" {
		return errorf(http.StatusBadRequest, "A password and an invitation do not go together | With the invitation, people choose their own password. | Leave the password out.")
	}
	// A removed person keeps their name until they are deleted (E-271).
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	if req.Username == "" {
		if req.Username, err = s.nameFor(r.Context(), req.Name, req.Email, users); err != nil {
			return err
		}
		if req.Username == "" {
			return errorf(http.StatusBadRequest, "%s needs a name to sign in with | None can be made from it: it takes the letters a to z. | Say one as username, such as anna.weber.", req.Name)
		}
	}
	// Checked before the owner check: the identity provider trims and
	// folds what it stores, so " ada " would become ada there.
	if !userName.MatchString(req.Username) {
		return errorf(http.StatusBadRequest, "%q does not work as a username | Small letters, digits, dots, dashes and underscores, 3 to 63 of them. | Try one like anna.weber.", req.Username)
	}
	if i := slices.IndexFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, req.Username) }); i >= 0 && users[i].Removed != nil {
		return &Error{Status: http.StatusConflict, Code: "removed-person",
			Msg:    fmt.Sprintf("%s was removed and is deleted on %s", req.Username, users[i].Removed.Add(removeAfter).Format("January 2")),
			Detail: "Until then the name stays theirs, so they can be restored.",
			Next:   []Step{{Text: "Restore them"}, {Text: "Delete them now to use the name again"}}}
	}
	if err := s.nameFree(r.Context(), req.Username, req.Email); err != nil {
		return err
	}
	apps, err := s.guestFits(r.Context(), &req)
	if err != nil {
		return err
	}
	if req.Until != nil {
		if err := s.leaveTime(*req.Until); err != nil {
			return err
		}
	}
	if req.Invite && s.RateLimits {
		if err := s.within(r.Context(), c.account(), costly["POST /v0/users/{name}/invite"]); err != nil {
			return err
		}
	}
	affects(r.Context(), "user/"+req.Username)
	for _, a := range apps {
		affects(r.Context(), "app/"+a.Name)
	}
	for _, g := range req.Groups {
		affects(r.Context(), "group/"+g)
	}
	// From here on it goes to its end, also when who asked for it is gone:
	// they would not know of an account somebody never hears of.
	ctx, cancel := detached(r.Context())
	defer cancel()
	u, err := s.Identity.CreateUser(ctx, keycloak.User{Username: req.Username, Name: req.Name, Email: req.Email, Groups: req.Groups, Machine: req.Machine}, req.Password)
	if err != nil {
		return identityError(err)
	}
	s.teamKept.greet(u.Username)
	// All of it, or no account: half of it would keep someone out, or in for
	// longer than was said.
	err = s.finishUser(ctx, &u, apps, req.Until, c)
	var uninvited string
	if err == nil && req.Invite {
		uninvited, err = s.inviteNew(ctx, &u, c)
	}
	if err != nil {
		undo, cancel := detached(ctx)
		defer cancel()
		if e := s.Identity.RemoveUser(undo, u.Username); e != nil {
			s.log().Warn("an account made halfway stays", "user", u.Username, "error", e)
		}
		return err
	}
	s.accessChanged(ctx, u.Username)
	v, err := s.viewPerson(ctx, u)
	if err != nil {
		return err
	}
	if uninvited != "" {
		v.NotInvited = "No invitation went out: " + uninvited + "."
	}
	// While nobody used it, it goes at once and its name is free again. The
	// groups go on the part too, so a warning reads a new admin from it even
	// when a plan or a proposal carried the account (E-1352).
	back := calling("removeUser", u.Username, nil)
	back.Query = strs{"now": "true"}
	target := []string{"user/" + u.Username}
	for _, g := range req.Groups {
		target = append(target, "group/"+g)
	}
	did(r.Context(), back, "createUser", target...)
	if req.Invite {
		did(r.Context(), nil, "inviteUser", "user/"+u.Username)
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

// nameFor is a free username for someone called name, the way the console
// offers it: the first name, with the last one where it is taken or too short,
// then numbers. It is empty where the name has no letter a username can hold.
func (s *Server) nameFor(ctx context.Context, name, email string, users []keycloak.User) (string, error) {
	first, _, _ := strings.Cut(strings.TrimSpace(name), " ")
	short, long := keycloak.LocalPart(first, ""), keycloak.LocalPart(name, "")
	var refused error
	for n := range 50 {
		as := []string{short, long}[min(n, 1)]
		if n > 1 {
			as += strconv.Itoa(n)
		}
		if !userName.MatchString(as) || slices.ContainsFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, as) }) {
			continue
		}
		if refused = s.nameFree(ctx, as, email); refused == nil {
			return as, nil
		}
	}
	return "", refused
}

// finishUser gives a new account its single apps and its last day.
func (s *Server) finishUser(ctx context.Context, u *keycloak.User, apps []*cellv1.App, until *time.Time, c *Caller) error {
	for _, a := range apps {
		if err := s.letGuestIn(ctx, a, u.Username); err != nil {
			return err
		}
	}
	if until == nil {
		return nil
	}
	next, err := s.Identity.SetLeave(ctx, u.Username, endOf(*until, c))
	if err != nil {
		return identityError(err)
	}
	*u = next
	return nil
}

// giveAddresses gives everyone without an address one on the cell (E-540),
// firstname.lastname@<mail domain>: the address apps know them by. The mail
// domain is the own mail server's, else the cell's.
func (s *Server) giveAddresses(ctx context.Context) error {
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	d := s.Domain
	if o != nil {
		d = o.domain
	}
	if d == "" {
		return errors.New("the cell's domain is not known")
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	// postmaster@, abuse@ and the like reach the admins, not the person;
	// admin@ is the start admin's own (E-274).
	var senders []string
	for _, r := range stalwart.Reserved {
		if r != "admin" {
			senders = append(senders, r+"@"+d)
		}
	}
	for _, a := range apps.Items {
		if m := a.Status.Mail; m != nil && m.Address != "" {
			senders = append(senders, m.Address)
		}
	}
	// Several people read a shared mailbox (E-573).
	shared, err := s.sharedAddresses(ctx)
	if err != nil {
		return err
	}
	for _, addr := range shared {
		senders = append(senders, addr)
	}
	// A person with a mailbox here is reached and mailed at it, one an
	// earlier person of the name left is not theirs.
	var boxes []string
	if o != nil && s.Mailboxes != nil {
		list, err := s.Mailboxes.List(ctx)
		if err != nil {
			return mailboxError(err)
		}
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return identityError(err)
		}
		owners, err := s.mailboxOwners(ctx)
		if err != nil {
			return err
		}
		for _, m := range list {
			if _, ok := owner(users, owners, m); ok {
				boxes = append(boxes, m.Name)
			}
		}
	}
	return s.Identity.GiveAddresses(ctx, d, senders, boxes)
}

// nameFree checks that no app or shared mailbox holds the username or the
// address of a new account.
func (s *Server) nameFree(ctx context.Context, username, email string) error {
	if err := s.notSharedMail(ctx, username, email); err != nil {
		return err
	}
	// A personal app belongs to a username (E-189): a new person under a
	// former one's name would own their apps.
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Spec.Owner == username {
			return s.heldBy(ctx, username, &a)
		}
		if err := notAppMail(&a, email); err != nil {
			return err
		}
	}
	// Only a deploy installs a personal app, so one still under way would
	// give its app to the new person.
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return err
	}
	for _, d := range deploys.Items {
		switch d.Status.Stage {
		case cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled:
			continue
		}
		if d.Spec.Start != nil && d.Spec.Start.Owner == username {
			return &Error{Status: http.StatusConflict, Code: "name-held",
				Msg:      fmt.Sprintf("The name %s is still held by their own deploy %s, which is under way", username, d.Name),
				Detail:   "A new person of the name would get the app it starts.",
				Next:     []Step{{Text: "Cancel the deploy, or add the person again once it has ended"}, {Text: "Pick another username"}},
				Evidence: "/v0/deploys/" + d.Name}
		}
	}
	return nil
}

// heldBy refuses a name the own app a still holds: a new person of the
// name would own it and its data. A removal under way says when the name
// is free.
func (s *Server) heldBy(ctx context.Context, username string, a *cellv1.App) error {
	e := &Error{Status: http.StatusConflict, Code: "name-held",
		Msg:      fmt.Sprintf("The name %s is still held by their own app %s", username, titleOf(a)),
		Detail:   "A new person of the name would own it and its data.",
		Next:     []Step{{Text: "Remove the app first; it goes with its data"}, {Text: "Pick another username"}},
		Evidence: "/v0/apps/" + a.Name}
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return err
	}
	for _, cr := range crs.Items {
		if cr.Spec.App != a.Name || cr.Spec.Action != "remove" || cr.Status.Phase.Ended() {
			continue
		}
		e.Detail += " Its removal, change " + cr.Name + ", is under way"
		if before, ok := strings.CutPrefix(cr.Status.Message, "waiting for ChangeRequest/"); ok {
			e.Detail += " and waits for change " + before + " to end first"
		}
		e.Detail += "."
		e.Next = []Step{{Text: "Add the person again once that removal has ended"}, {Text: "Pick another username"}}
		e.Evidence = "/v0/changes/" + cr.Name
		break
	}
	return e
}

// updateUser changes a person's name or mail address; a field left out
// stays, an empty address takes it away: their mailbox on the cell takes its
// place, else giveAddresses gives them an address apps know them by.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Name == nil && req.Email == nil {
		return errorf(http.StatusBadRequest, "Nothing changed yet | Name and mail are as before. | Change one of them, then save.")
	}
	if req.Email != nil {
		if err := s.notAPersons(r.Context(), *req.Email); err != nil {
			return err
		}
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	name := r.PathValue("name")
	if err := s.Identity.CheckPerson(r.Context(), name); err != nil {
		return identityError(err)
	}
	box := ""
	if req.Email != nil {
		if box, err = s.mailboxOf(r.Context(), name); err != nil {
			return err
		}
		if box != "" && *req.Email != "" && !strings.EqualFold(strings.TrimSpace(*req.Email), box) {
			box = ""
		}
	}
	var u keycloak.User
	if box != "" {
		if u, err = s.Identity.SetAddress(r.Context(), name, box, true, nil); err != nil {
			return identityError(err)
		}
		req.Email = nil
	}
	if req.Name != nil || req.Email != nil {
		if u, err = s.Identity.UpdateUser(r.Context(), name, req.Name, req.Email); err != nil {
			return identityError(err)
		}
	}
	writeJSON(w, http.StatusOK, viewUser(u))
	return nil
}

// notAPersons refuses an address whose mail goes to an app or to everyone
// who reads a shared mailbox.
func (s *Server) notAPersons(ctx context.Context, email string) error {
	if email == "" {
		return nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if err := notAppMail(&a, email); err != nil {
			return err
		}
	}
	return s.notSharedMail(ctx, "", email)
}

// notAppMail refuses a person's address that is an app's sender (E-341):
// the app's login reads the mail to it, password links included.
func notAppMail(a *cellv1.App, email string) error {
	if m := a.Status.Mail; m != nil && email != "" && strings.EqualFold(m.Address, email) {
		return errorf(http.StatusConflict, "This address belongs to an app | %s is where the app %s sends from, and answers go back to it. | Give the person another address.", email, a.Name)
	}
	return nil
}

// Account help. An admin cannot lock themself out or take away their own
// second factor; another admin can.
func notYourself(name string, c *Caller, what string) error {
	if name == c.Username {
		return errorf(http.StatusBadRequest, "You cannot %s yourself | So nobody locks themselves out. | Ask another admin.", what)
	}
	return nil
}
