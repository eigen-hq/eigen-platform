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
	"unicode/utf8"

	"golang.org/x/sync/errgroup"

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
			if e := (*Error)(nil); err != nil && !errors.As(err, &e) {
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

// removeUser locks a person and marks them removed; the platform deletes
// them 20 days later, and an unlock restores them until then (E-271). With
// now=true it deletes them at once. The mail passwords go first either way,
// and the name is held before anything changes (E-215).
func (s *Server) removeUser(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	if err := notYourself(name, c, "remove"); err != nil {
		return err
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if errors.Is(s.Identity.CheckPerson(r.Context(), name), keycloak.ErrNotPerson) {
		// A script's account holds nothing to bring back: it goes at once,
		// and its password with it (E-880).
		err := s.Identity.RemoveUser(r.Context(), name)
		if errors.Is(err, keycloak.ErrServiceAccount) {
			return errorf(http.StatusBadRequest, "This account belongs to an agent | It goes when the agent goes. | Remove the agent instead. | raw: %v", err)
		}
		if err != nil {
			return identityError(err)
		}
		s.accessChanged(r.Context(), name)
		actionDetail(r.Context(), "a program's account, deleted at once")
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	// The mailbox goes with the account (E-272), so a later person of the
	// name starts with an empty one; at once only on a cell with its own
	// mail server.
	dropMailbox := r.URL.Query().Get("mailbox") == "true"
	if dropMailbox {
		if _, _, err := s.mailServer(r.Context()); err != nil {
			return err
		}
	}
	// Their own apps go first: one that cannot leaves the person as they
	// are, and the removal can be tried again.
	apps, deploys, err := s.takeOwnApps(r.Context(), c, name)
	if err != nil {
		return err
	}
	if r.URL.Query().Get("now") == "true" {
		actionDetail(r.Context(), "deleted at once")
		if !dropMailbox {
			// A removal that took the mailbox along keeps its word.
			users, err := s.Identity.ListUsers(r.Context())
			if err != nil {
				return identityError(err)
			}
			i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
			dropMailbox = i >= 0 && users[i].DropMailbox
		}
		if dropMailbox {
			if err := s.dropMailbox(r.Context(), name); err != nil {
				return err
			}
			actionDetail(r.Context(), "deleted at once, with the mailbox")
		}
		// Before the account goes: after it, nothing says whose they are.
		computers, err := s.closeDevicesOf(r.Context(), name)
		if err != nil {
			return err
		}
		waits, err := s.deleteUser(r.Context(), name)
		if err != nil {
			return err
		}
		if waits || len(apps)+len(deploys)+len(computers) > 0 {
			writeJSON(w, http.StatusOK, deletedView{MailRevoking: waits, OwnApps: apps, CancelledDeploys: deploys, LockedComputers: computers})
			return nil
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	ctx, cancel := detached(r.Context())
	defer cancel()
	v, detail, err := s.closeAccess(ctx, name, dropMailbox)
	if err != nil {
		return err
	}
	// It happened now: a date set for later is over (E-627).
	if v.Leave != nil {
		if _, err := s.Identity.SetLeave(ctx, name, nil); err != nil {
			return identityError(err)
		}
		v.Leave = nil
	}
	v.OwnApps, v.CancelledDeploys = apps, deploys
	actionDetail(r.Context(), detail)
	writeJSON(w, http.StatusOK, v)
	return nil
}

// closeDevicesOf locks the computers of the person of this name.
func (s *Server) closeDevicesOf(ctx context.Context, name string) ([]string, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	u, _ := userNamed(users, name) // nobody of the name: the deletion says so
	computers, err := s.closeDevices(ctx, u.UID)
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "%s is still here, because their computers could not be locked", cmp.Or(u.Name, name))
	}
	return computers, nil
}

// closeAccess locks a person, marks them removed, revokes their mail
// passwords and locks their computers, under lockMail, for a removal now or
// on its date (E-627). It is safe to repeat, and says what it did for the
// record.
func (s *Server) closeAccess(ctx context.Context, name string, dropMailbox bool) (userView, string, error) {
	if err := s.holdMail(ctx, name); err != nil {
		return userView{}, "", err
	}
	u, err := s.Identity.RemoveLater(ctx, name, s.now(), dropMailbox)
	if err != nil {
		return userView{}, "", identityError(err)
	}
	s.accessChanged(ctx, name)
	waits, err := s.revokeMail(ctx, name, name+" is removed")
	if err != nil {
		return userView{}, "", err
	}
	computers, err := s.closeDevices(ctx, u.UID)
	if err != nil {
		return userView{}, "", upstream(http.StatusBadGateway, err, "%s is locked out, but their computers are not locked yet", cmp.Or(u.Name, name))
	}
	v := viewUser(u)
	v.MailRevoking, v.LockedComputers = waits, computers
	detail := "locked"
	if v.DeleteAt != nil {
		detail += ", deleted on " + v.DeleteAt.Format("January 2")
	}
	if u.DropMailbox {
		detail += ", with the mailbox"
	}
	if len(computers) > 0 {
		detail += "; locks once it is on: " + strings.Join(computers, ", ")
	}
	return v, detail, nil
}

// deletedView answers a deletion at once that has something to say.
type deletedView struct {
	MailRevoking     bool       `json:"mailRevoking,omitempty"`
	OwnApps          []ownedApp `json:"ownApps,omitempty"`
	CancelledDeploys []string   `json:"cancelledDeploys,omitempty"`
	LockedComputers  []string   `json:"lockedComputers,omitempty"`
}

// takeOwnApps removes a person's own apps with them, their assistant too,
// and cancels their own deploys under way (E-524): nobody could open them
// any more, and an app nobody uses is one more thing reachable from
// outside. The admin's removal of the person decides each removal; an app
// whose removal already runs keeps that one.
func (s *Server) takeOwnApps(ctx context.Context, c *Caller, person string) ([]ownedApp, []string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, nil, err
	}
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return nil, nil, err
	}
	var out []ownedApp
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Spec.Owner != person {
			continue
		}
		o := owned(a)
		if j := slices.IndexFunc(crs.Items, func(cr cellv1.ChangeRequest) bool {
			return cr.Spec.App == a.Name && cr.Spec.Action == "remove" && !cr.Status.Phase.Ended()
		}); j >= 0 {
			o.Change = crs.Items[j].Name
			out = append(out, o)
			continue
		}
		cr, err := s.newChange(ctx, c, cellv1.ChangeRequestSpec{App: a.Name, Action: "remove", DeleteData: true, Risk: "high",
			Reason: fmt.Sprintf("%s goes with %s, who was removed: an own app is its owner's alone", o.Title, person)}, a)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.approveNew(ctx, cr.Name, c, "removed "+person); err != nil {
			return nil, nil, err
		}
		o.Change = cr.Name
		out = append(out, o)
	}
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return nil, nil, err
	}
	var cancelled []string
	for i := range deploys.Items {
		d := &deploys.Items[i]
		switch d.Status.Stage {
		case cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled:
			continue
		}
		if d.Spec.Start == nil || d.Spec.Start.Owner != person || d.Spec.Cancelled {
			continue
		}
		d.Spec.Cancelled, d.Spec.CancelledBy = true, c.Username
		if err := s.Kube.Update(ctx, d); err != nil {
			return nil, nil, err
		}
		affects(ctx, "deploy/"+d.Name)
		cancelled = append(cancelled, d.Name)
	}
	return out, cancelled, nil
}

// dropMailbox removes a person's mailbox and its mail; one that is gone
// counts as removed.
func (s *Server) dropMailbox(ctx context.Context, name string) error {
	if s.Mailboxes == nil {
		return nil
	}
	// A cell whose own mail server is gone (E-122) has none to remove it
	// from: its mail stays in the kept volume.
	if o, err := s.ownMail(ctx); err != nil || o == nil {
		return err
	}
	if err := s.noteRemoved(ctx, name); err != nil {
		return err
	}
	if err := s.Mailboxes.Remove(ctx, name); err != nil && !errors.Is(err, stalwart.ErrNotFound) {
		return mailboxError(err)
	}
	return nil
}

// deleteUser deletes a person at once, under lockMail: their mail passwords
// first, so a running mail server that does not answer leaves them as they
// are (502); a removed person is no retry target.
func (s *Server) deleteUser(ctx context.Context, name string) (bool, error) {
	hctx, cancel := detached(ctx)
	defer cancel()
	if err := s.holdMail(hctx, name); err != nil {
		return false, err
	}
	waits, err := s.revokeMail(ctx, name, "nothing is removed")
	if err != nil {
		return false, err
	}
	if err := s.forget(ctx, name); err != nil {
		return false, err
	}
	err = s.Identity.RemoveUser(ctx, name)
	if errors.Is(err, keycloak.ErrServiceAccount) {
		return false, errorf(http.StatusBadRequest, "This account belongs to an agent | It goes when the agent goes. | Remove the agent instead. | raw: %v", err)
	}
	if err != nil {
		return false, identityError(err)
	}
	s.accessChanged(ctx, name)
	// Gone, they read no shared mailbox (E-573).
	s.syncSharedNow(hctx)
	return waits, nil
}

// forget deletes what the platform keeps for the person of this name alone:
// their keys for apps, which work on without the account, what agents noted
// about them, knowledge and conversations nobody else reads, their ratings. It goes before the account,
// since nobody could find it after.
func (s *Server) forget(ctx context.Context, name string) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	u, ok := userNamed(users, name)
	if !ok || u.UID == "" { // the deletion says so
		return nil
	}
	if err = s.forgetAppKeys(ctx, u.UID); err == nil && s.Notes != nil {
		err = s.Notes.ForgetPerson(ctx, u.UID)
	}
	if err == nil {
		err = s.forgetTalks(ctx, &Caller{Username: operator, Role: RoleAdmin}, u.UID)
	}
	if err != nil {
		return upstream(http.StatusServiceUnavailable, err, "%s is still here, because what the platform kept about them could not be deleted", cmp.Or(u.Name, name))
	}
	return nil
}

// deleteRemoved deletes the people removed 20 days ago or more who are
// still locked, each with a record in the audit log (E-271).
func (s *Server) deleteRemoved(ctx context.Context) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, u := range users {
		if s.due(u) {
			errs = append(errs, s.deleteRemovedOne(ctx, u.Username))
		}
	}
	return errors.Join(errs...)
}

func (s *Server) due(u keycloak.User) bool {
	return !u.Active && u.Removed != nil && s.now().Sub(*u.Removed) >= removeAfter
}

func (s *Server) deleteRemovedOne(ctx context.Context, name string) error {
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	// Read again under the lock, which an unlock takes too: a person
	// restored meanwhile stays.
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
	if i < 0 || !s.due(users[i]) {
		return nil
	}
	detail := "removed on " + users[i].Removed.Format("January 2") + ", deleted after 20 days"
	if users[i].DropMailbox {
		detail += " with the mailbox"
	}
	// The record starts before the deletion: one that cannot be written
	// stops it, so no person goes without a trace.
	return s.asOperator(ctx, "deleteUser", "user/"+name, detail, func() error {
		// The mailbox first: one that cannot go keeps the person for the next
		// pass (E-272). The removal revoked the mail passwords, or the drain
		// still revokes them; a locked person gets no new one.
		if users[i].DropMailbox {
			if err := s.dropMailbox(ctx, name); err != nil {
				return err
			}
		}
		if err := s.forget(ctx, name); err != nil {
			return err
		}
		return identityError(s.Identity.RemoveUser(ctx, name))
	})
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

type groupView struct {
	Name string `json:"name"`
	// Title is what people call it; Name stays when it changes (E-911).
	Title   string   `json:"title"`
	Members []string `json:"members"`
	Kind    string   `json:"kind"`
	Parent  string   `json:"parent,omitempty"`
	// Platform marks the platform's own, a role or its agents and devices;
	// App one that holds the people an app opens to one by one (E-1137).
	// Neither is a group of the company to pick.
	Platform bool   `json:"platform,omitempty"`
	App      string `json:"app,omitempty"`
}

func viewGroup(g keycloak.Group) groupView {
	members := g.Members
	if members == nil {
		members = []string{}
	}
	sort.Strings(members)
	kind := g.Kind
	if kind == "" {
		kind = "group"
	}
	return groupView{Name: g.Name, Title: groupCalled(g), Members: members, Kind: kind, Parent: g.Parent, Platform: roleGroup(g.Name), App: g.App}
}

// groupKind checks a kind and parent from a request: a team has its
// department as parent, nothing else has one. "group" is a plain group.
func groupKind(kind, parent string) (string, error) {
	switch {
	case kind == keycloak.KindTeam && parent == "":
		return "", errorf(http.StatusBadRequest, "Which department is this team part of? | A team belongs to a department. | Name its department, or make it a department or a group of its own.")
	case kind != keycloak.KindTeam && parent != "":
		return "", errorf(http.StatusBadRequest, "Only teams belong to a department | This is not a team. | Make it a team, or leave the department out.")
	}
	switch kind {
	case keycloak.KindDepartment, keycloak.KindTeam:
		return kind, nil
	case "", "group":
		return "", nil
	}
	return "", errorf(http.StatusBadRequest, "kind: department, team or group")
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	groups, err := s.Identity.ListGroups(r.Context())
	if err != nil {
		return identityError(err)
	}
	var users []keycloak.User
	if slices.ContainsFunc(groups, func(g keycloak.Group) bool { return g.App != "" }) {
		if users, err = s.Identity.ListUsers(r.Context()); err != nil {
			return identityError(err)
		}
	}
	out := []groupView{}
	for _, g := range groups {
		// Who is from outside stands with each person: this is no group to
		// pick for an app or a budget.
		if g.Name == GroupGuests {
			continue
		}
		v := viewGroup(g)
		if g.App != "" {
			v.Title = appGroupCalled(g, users)
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Name   string `json:"name"`
		Title  string `json:"title"`
		Kind   string `json:"kind"`
		Parent string `json:"parent"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.Name) == "" {
		return errorf(http.StatusBadRequest, "The name is missing | Every group needs one. | Type a name.")
	}
	kind, err := groupKind(req.Kind, req.Parent)
	if err != nil {
		return err
	}
	if err := groupTitle(req.Title); err != nil {
		return err
	}
	affects(r.Context(), "group/"+req.Name)
	if req.Parent != "" {
		affects(r.Context(), "group/"+req.Parent)
	}
	g, err := s.Identity.CreateGroup(r.Context(), keycloak.Group{Name: req.Name, Title: req.Title, Kind: kind, Parent: req.Parent})
	if err != nil {
		return identityError(err)
	}
	did(r.Context(), calling("deleteGroup", g.Name, nil), "createGroup", "group/"+g.Name)
	writeJSON(w, http.StatusCreated, viewGroup(g))
	return nil
}

// groupTitle refuses a title no list has the room for.
func groupTitle(title string) error {
	if utf8.RuneCountInString(title) > 60 {
		return errorf(http.StatusBadRequest, "This name is too long | Lists have room for 60 letters. | Take a shorter one.")
	}
	return nil
}

// setGroupStructure changes what people call a group (E-911), and makes it
// a department, a team or a plain group.
func (s *Server) setGroupStructure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Title  *string `json:"title"`
		Kind   *string `json:"kind"`
		Parent string  `json:"parent"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Title == nil && req.Kind == nil {
		return errorf(http.StatusBadRequest, "Nothing is chosen yet | The group would stay as it is. | Give it a new name, or say what it is: a department, a team or a group.")
	}
	name := r.PathValue("name")
	was, err := s.groupNow(r.Context(), name)
	if err != nil {
		return err
	}
	if req.Kind != nil && req.Parent != was.Parent {
		if err := s.recent(r.Context(), c, underWithin(req.Parent)); err != nil {
			return err
		}
	}
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			return errorf(http.StatusBadRequest, "The name is missing | Every group needs one. | Type a name.")
		}
		if err := groupTitle(*req.Title); err != nil {
			return err
		}
		g, err := s.Identity.RenameGroup(r.Context(), name, *req.Title)
		if err != nil {
			return identityError(err)
		}
		if title := cmp.Or(was.Title, was.Name); title != g.Title {
			did(r.Context(), calling("setGroupStructure", g.Name, map[string]any{"title": title}), "setGroupStructure", "group/"+g.Name)
		}
		actionDetail(r.Context(), "called "+g.Title)
		if req.Kind == nil {
			writeJSON(w, http.StatusOK, viewGroup(g))
			return nil
		}
	}
	kind, err := groupKind(*req.Kind, req.Parent)
	if err != nil {
		return err
	}
	if req.Parent != "" {
		affects(r.Context(), "group/"+req.Parent)
	}
	g, err := s.Identity.SetGroupStructure(r.Context(), name, kind, req.Parent)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context())
	if was.Kind != g.Kind || was.Parent != g.Parent {
		did(r.Context(), calling("setGroupStructure", g.Name, map[string]any{"kind": cmp.Or(was.Kind, "group"), "parent": was.Parent}), "setGroupStructure", "group/"+g.Name)
	}
	actionDetail(r.Context(), strings.TrimSpace(kind+" "+req.Parent))
	writeJSON(w, http.StatusOK, viewGroup(g))
	return nil
}

// groupNow is the group name before a change, for the way back. One that is
// not there is empty: the identity refuses the change.
func (s *Server) groupNow(ctx context.Context, name string) (keycloak.Group, error) {
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return keycloak.Group{}, identityError(err)
	}
	i := slices.IndexFunc(groups, func(g keycloak.Group) bool { return strings.EqualFold(g.Name, name) })
	if i < 0 {
		return keycloak.Group{}, nil
	}
	return groups[i], nil
}

// moved are those of asked who are in one list of people and not in the other.
func moved(asked, in, notIn []string) []string {
	return slices.DeleteFunc(slices.Clone(in), func(u string) bool {
		return slices.Contains(notIn, u) || !slices.ContainsFunc(asked, func(a string) bool { return strings.EqualFold(a, u) })
	})
}

// changeGroupMembers adds and removes single members. It never sends the
// whole list, so two admins editing one group cannot undo each other.
func (s *Server) changeGroupMembers(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(req.Add)+len(req.Remove) == 0 {
		return errorf(http.StatusBadRequest, "Nobody is chosen yet | Nothing would change. | Choose who comes in or goes.")
	}
	for _, u := range req.Add {
		if slices.Contains(req.Remove, u) {
			return errorf(http.StatusBadRequest, "%s is on both lists | They cannot come in and go at once. | Take them off one of the two.", u)
		}
	}
	if len(req.Add) > 0 {
		if err := s.recent(r.Context(), c, adminWithin(r.PathValue("name"))); err != nil {
			return err
		}
	}
	for _, u := range append(slices.Clone(req.Add), req.Remove...) {
		affects(r.Context(), "user/"+u)
	}
	if err := s.guestGroup(r.Context(), r.PathValue("name"), req.Add, req.Remove); err != nil {
		return err
	}
	was, err := s.groupNow(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	g, err := s.Identity.ChangeGroupMembers(r.Context(), r.PathValue("name"), req.Add, req.Remove)
	if err != nil {
		return identityError(err)
	}
	s.accessChanged(r.Context(), append(slices.Clone(req.Add), req.Remove...)...)
	if g.Name == GroupGuests {
		if err := s.nowOutside(r.Context(), req.Add); err != nil {
			return err
		}
	} else {
		didMove(r.Context(), g.Name, moved(req.Add, g.Members, was.Members), moved(req.Remove, was.Members, g.Members))
	}
	done := []string{}
	if len(req.Add) > 0 {
		done = append(done, "added "+strings.Join(req.Add, ", "))
	}
	if len(req.Remove) > 0 {
		done = append(done, "removed "+strings.Join(req.Remove, ", "))
	}
	actionDetail(r.Context(), strings.Join(done, "; "))
	writeJSON(w, http.StatusOK, viewGroup(g))
	return nil
}
