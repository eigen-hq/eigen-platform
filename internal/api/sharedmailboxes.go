package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// Shared mailboxes (E-573): an address such as contact@ that several
// people read and send from, each with their own login. The mail server
// holds the mailbox; ConfigMap cell.SharedMailboxes holds who uses it, by
// the fixed id of each person, and the platform keeps the server so
// (syncShared): a person reads it while they are active and have their own
// mailbox here, and sends as it only if allowed too. An app that answers
// mail by itself is let in the same way (E-985), under appReader and its
// name, and reads with the login it sends mail with.

// Rights a person has on a shared mailbox, as the record keeps them.
const (
	sharedReads = "reads"
	sharedSends = "sends"
)

// appReader starts an app's key in the record; a person's is their id.
const appReader = "app:"

type sharedView struct {
	Name        string         `json:"name"`
	Address     string         `json:"address"`
	Description string         `json:"description"`
	Created     time.Time      `json:"created"`
	Used        int64          `json:"used"`
	People      []sharedPerson `json:"people"`
	Apps        []sharedApp    `json:"apps"`
}

type sharedApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Sends: may answer as the shared address, not only read it.
	Sends bool `json:"sends"`
	// State is reads (it reads it now) or noLogin: it has no login on the
	// mail server yet, or its manifest asks for no shared mailboxes any more.
	State string `json:"state"`
}

type sharedPerson struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	// Sends: may send as the shared address, not only read it.
	Sends bool `json:"sends"`
	// State is reads (they read it now), locked, or noMailbox: they need
	// a mailbox of their own here first.
	State string `json:"state"`
}

// sharedRecords are who uses each shared mailbox: name, then the person's
// fixed id and sharedReads or sharedSends.
func (s *Server) sharedRecords(ctx context.Context) (map[string]map[string]string, error) {
	cm := &corev1.ConfigMap{}
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.SharedMailboxes}, cm); err != nil {
		return nil, err
	}
	out := map[string]map[string]string{}
	for name, raw := range cm.Data {
		people := map[string]string{}
		if err := json.Unmarshal([]byte(raw), &people); err != nil {
			return nil, fmt.Errorf("configmap %s/%s, key %s: %w", cell.SystemNamespace, cell.SharedMailboxes, name, err)
		}
		out[name] = people
	}
	return out, nil
}

// writeShared writes who uses the shared mailbox name; nil removes its
// record.
func (s *Server) writeShared(ctx context.Context, name string, people map[string]string) error {
	if people == nil {
		return s.patchConfig(ctx, cell.SharedMailboxes, map[string]any{name: nil})
	}
	raw, err := json.Marshal(people)
	if err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.SharedMailboxes, map[string]string{name: string(raw)})
}

// sharedState is what the people of a shared mailbox are now: reads,
// locked or noMailbox. A person reads only with an active account and
// their own mailbox here, made for them.
func sharedState(u keycloak.User, owners map[string]string, boxes []stalwart.Mailbox) string {
	if !u.Active {
		return "locked"
	}
	i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == u.Username })
	if i < 0 {
		return "noMailbox"
	}
	if _, ok := owner([]keycloak.User{u}, owners, boxes[i]); !ok {
		return "noMailbox"
	}
	return "reads"
}

// readsShared tells whether an app may be let into a shared mailbox: a
// company app that asks for it, never a copy, which would answer twice.
func readsShared(a *cellv1.App) bool {
	return a.Spec.Needs.SharedMailboxes && a.Spec.Needs.Mail && a.Spec.Owner == "" && a.Spec.CopyOf == nil
}

// appState is what an app of a shared mailbox is now: reads or noLogin.
func appState(a *cellv1.App) string {
	if !readsShared(a) || a.Status.Mail == nil || !a.Status.Mail.Sends {
		return "noLogin"
	}
	return "reads"
}

// sharedAccess is who reads and sends as each shared mailbox, as the
// server is to have it.
func sharedAccess(records map[string]map[string]string, users []keycloak.User, owners map[string]string, boxes []stalwart.Mailbox, apps []cellv1.App) map[string]stalwart.SharedAccess {
	out := map[string]stalwart.SharedAccess{}
	for name, people := range records {
		var a stalwart.SharedAccess
		for _, u := range users {
			right, ok := people[u.UID]
			if !ok || u.UID == "" || sharedState(u, owners, boxes) != "reads" {
				continue
			}
			a.Readers = append(a.Readers, u.Username)
			if right == sharedSends {
				a.Senders = append(a.Senders, u.Username)
			}
		}
		for i := range apps {
			right, ok := people[appReader+apps[i].Name]
			if !ok || appState(&apps[i]) != "reads" {
				continue
			}
			a.Readers = append(a.Readers, apps[i].Name)
			if right == sharedSends {
				a.Senders = append(a.Senders, apps[i].Name)
			}
		}
		slices.Sort(a.Readers)
		slices.Sort(a.Senders)
		out[name] = a
	}
	return out
}

func sharedOf(m stalwart.Shared, people map[string]string, users []keycloak.User, owners map[string]string, boxes []stalwart.Mailbox, apps []cellv1.App) sharedView {
	v := sharedView{Name: m.Name, Address: m.Address, Description: m.Description, Created: m.Created, Used: m.Used, People: []sharedPerson{}, Apps: []sharedApp{}}
	for i := range apps {
		if right, ok := people[appReader+apps[i].Name]; ok {
			v.Apps = append(v.Apps, sharedApp{Name: apps[i].Name, Title: cmp.Or(apps[i].Spec.Title, apps[i].Name), Sends: right == sharedSends, State: appState(&apps[i])})
		}
	}
	for _, u := range users {
		if right, ok := people[u.UID]; ok && u.UID != "" {
			v.People = append(v.People, sharedPerson{Username: u.Username, Name: u.Name, Sends: right == sharedSends, State: sharedState(u, owners, boxes)})
		}
	}
	slices.SortFunc(v.People, func(a, b sharedPerson) int {
		return cmp.Or(strings.Compare(strings.ToLower(cmp.Or(a.Name, a.Username)), strings.ToLower(cmp.Or(b.Name, b.Username))), strings.Compare(a.Username, b.Username))
	})
	return v
}

// syncShared brings the mail server to the records: who reads and sends
// as each shared mailbox. Records of people who are gone go too. It runs
// every minute with the admins' mail, after every change of a record and
// whenever a person is locked, removed or reset.
func (s *Server) syncShared(ctx context.Context) error {
	if s.Mailboxes == nil {
		return nil
	}
	if o, err := s.ownMail(ctx); err != nil || o == nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return err
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return err
	}
	return s.applyShared(ctx, users, owners, boxes)
}

// applyShared is syncShared with the people, mailboxes and their owners
// the caller already loaded.
func (s *Server) applyShared(ctx context.Context, users []keycloak.User, owners map[string]string, boxes []stalwart.Mailbox) error {
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	ids := map[string]bool{}
	for _, u := range users {
		ids[u.UID] = true
	}
	for _, a := range apps.Items {
		ids[appReader+a.Name] = true
	}
	for name, people := range records {
		left := maps.Clone(people)
		maps.DeleteFunc(left, func(uid, _ string) bool { return !ids[uid] })
		if len(left) < len(people) {
			if err := s.writeShared(ctx, name, left); err != nil {
				return err
			}
			records[name] = left
		}
	}
	return s.Mailboxes.SetShared(ctx, sharedAccess(records, users, owners, boxes, apps.Items))
}

// syncSharedNow is syncShared after a change; the next pass tries again
// within a minute.
func (s *Server) syncSharedNow(ctx context.Context) {
	if err := s.syncShared(ctx); err != nil {
		s.log().Error("shared mailboxes not synced", "error", err)
	}
}

// sharedViews are the shared mailboxes with who uses them.
func (s *Server) sharedViews(ctx context.Context, mb Mailboxes, users []keycloak.User, owners map[string]string, boxes []stalwart.Mailbox) ([]sharedView, error) {
	list, err := mb.ListShared(ctx)
	if err != nil {
		return nil, mailboxError(err)
	}
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return nil, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	out := []sharedView{}
	for _, m := range list {
		out = append(out, sharedOf(m, records[m.Name], users, owners, boxes, apps.Items))
	}
	return out, nil
}

// oneShared is one shared mailbox with who uses it, 404 without it.
func (s *Server) oneShared(ctx context.Context, mb Mailboxes, name string) (sharedView, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return sharedView{}, identityError(err)
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return sharedView{}, err
	}
	boxes, err := mb.List(ctx)
	if err != nil {
		return sharedView{}, mailboxError(err)
	}
	all, err := s.sharedViews(ctx, mb, users, owners, boxes)
	if err != nil {
		return sharedView{}, err
	}
	if i := slices.IndexFunc(all, func(v sharedView) bool { return v.Name == name }); i >= 0 {
		return all[i], nil
	}
	return sharedView{}, errorf(http.StatusNotFound, "There is no shared mailbox called %s | It was removed, or it has another name. | See what is there (getMail)", name)
}

// sharedName checks a new shared mailbox's name: a plain address that is
// nobody's yet, also not a person's who could get a mailbox of it later.
func (s *Server) sharedName(ctx context.Context, name, domain string) error {
	if !mailboxName.MatchString(name) || len(name) > 64 {
		return errorf(http.StatusBadRequest, "%q does not work as an address | It takes small letters, digits, dots, dashes and underscores. | Try one like contact.", name)
	}
	if slices.Contains(stalwart.Reserved, name) {
		return errorf(http.StatusConflict, "This address is reserved | The mail server needs %s@ itself. | Pick another one.", name)
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	for _, u := range users {
		if u.Username == name {
			return &Error{Status: http.StatusConflict, Code: "person-has-address",
				Msg:    fmt.Sprintf("%s@%s belongs to %s", name, domain, cmp.Or(u.Name, u.Username)),
				Detail: "Their own mailbox has, or would get, this address.",
				Next: []Step{{Text: "Turn their mailbox into the shared one: the mail stays, and their mail passwords end.", Operation: "shareMailbox"},
					{Text: "Or pick another address, such as team-" + name + "."}}}
		}
		if l, d, ok := strings.Cut(u.Email, "@"); ok && strings.ToLower(l) == name && strings.EqualFold(d, domain) {
			return &Error{Status: http.StatusConflict, Code: "address-taken",
				Msg:    fmt.Sprintf("%s is the address of %s", u.Email, cmp.Or(u.Name, u.Username)),
				Detail: "Their mail would land in the shared mailbox, the links to set their password included.",
				Next: []Step{{Text: "Give " + cmp.Or(u.Name, u.Username) + " another address first.", Operation: "updateUser"},
					{Text: "Or pick another address, such as team-" + name + "."}}}
		}
	}
	return nil
}

func (s *Server) createSharedMailbox(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	mb, o, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	req.Description = strings.TrimSpace(req.Description)
	if req.Description == "" || len(req.Description) > 100 {
		return errorf(http.StatusBadRequest, "The name is missing or too long | People see it beside the address. | Enter one like Contact.")
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.sharedName(r.Context(), req.Name, o.domain); err != nil {
		return err
	}
	if err := s.startMail(r.Context(), o); err != nil {
		return err
	}
	// Once made, the mailbox gets its record, also when the caller leaves.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	if _, err := mb.CreateShared(ctx, req.Name, req.Description); err != nil {
		if errors.Is(err, stalwart.ErrExists) {
			return errorf(http.StatusConflict, "This address is taken | %s@%s belongs to a mailbox, a shared mailbox or an app. | Pick another one.", req.Name, o.domain)
		}
		return mailboxError(err)
	}
	if err := s.writeShared(ctx, req.Name, map[string]string{}); err != nil {
		return err
	}
	v, err := s.oneShared(ctx, mb, req.Name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

// shareMailbox turns a person's mailbox into a shared one of the same
// address: the mail stays, nobody reads it yet, and the person's own
// mailbox and mail passwords go. Also the mailbox of a removed person.
func (s *Server) shareMailbox(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := r.PathValue("name")
	mb, _, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	if err := s.share(ctx, mb, name, req.Description); err != nil {
		return err
	}
	v, err := s.oneShared(ctx, mb, name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

// share is shareMailbox under lockMail, for the call, for a leave on its
// date (E-627) and to finish one that broke off (finishShares).
func (s *Server) share(ctx context.Context, mb Mailboxes, name, description string) error {
	boxes, err := mb.List(ctx)
	if err != nil {
		return mailboxError(err)
	}
	was := ""
	if i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == name }); i >= 0 {
		was = boxes[i].Description
	} else if m, err := s.sharedUnnoted(ctx, mb, name); err != nil {
		return err
	} else if m != nil {
		was = m.Description
	} else {
		return errorf(http.StatusNotFound, "%s has no mailbox here | It was removed, or never made. | An admin makes one under Mail (getMail)", name)
	}
	description = cmp.Or(strings.TrimSpace(description), was, name)
	if len(description) > 100 {
		return errorf(http.StatusBadRequest, "This is too long | 100 characters are the most. | Say it shorter.")
	}
	// The person's mailbox goes as with removeMailbox: a restore of an
	// older copy must not bring its passwords back (E-276).
	if err := s.noteRemoved(ctx, name); err != nil {
		return err
	}
	if _, err := mb.ShareMailbox(ctx, name, description); errors.Is(err, stalwart.ErrSharing) {
		return halfShared(name, err)
	} else if err != nil {
		e := upstream(http.StatusBadGateway, mailboxError(err), "The mailbox of %s did not become a shared one", name)
		e.Detail = "It works as before, and no mail is lost. What is copied already counts for the next try."
		return e
	}
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return err
	}
	if _, ok := records[name]; !ok {
		if err := s.writeShared(ctx, name, map[string]string{}); err != nil {
			return err
		}
	}
	if err := s.patchConfig(ctx, cell.MailboxOwners, map[string]any{name: nil}); err != nil {
		s.log().Error("record of a mailbox that became shared", "name", name, "error", err)
	}
	// The person keeps their account but not the address: its mail, their
	// set-password links included, now reaches everyone who reads it.
	if err := s.giveAddresses(ctx); err != nil {
		s.log().Error("the person of a mailbox that became shared keeps its address until the next pass", "name", name, "error", err)
	}
	s.syncMailboxes(ctx)
	return nil
}

// sharedUnnoted is the shared mailbox name if it has no record yet, nil
// otherwise: an API that ended between the two left it (E-1483).
func (s *Server) sharedUnnoted(ctx context.Context, mb Mailboxes, name string) (*stalwart.Shared, error) {
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := records[name]; ok {
		return nil, nil
	}
	all, err := mb.ListShared(ctx)
	if err != nil {
		return nil, mailboxError(err)
	}
	if i := slices.IndexFunc(all, func(m stalwart.Shared) bool { return m.Name == name }); i >= 0 {
		return &all[i], nil
	}
	return nil, nil
}

// halfShared says that the mailbox of name is on its way to a shared one: err
// is ErrSharing.
func halfShared(name string, err error) *Error {
	return &Error{Status: http.StatusBadGateway, Code: "mailbox-half-shared", Msg: fmt.Sprintf("The mailbox of %s is not shared in full yet", name),
		Detail: "Its address has moved, and the last of its mail still has to follow. No mail is lost.",
		Next:   []Step{{Text: "The platform brings it over by itself within minutes. Look at the shared mailboxes then.", Operation: "listMailboxes"}}, Raw: err.Error()}
}

// finishShares finishes the mailboxes whose address moved to a shared one
// before all their mail did: the mail server or the API went away meanwhile,
// and nobody has to ask again (E-1483).
func (s *Server) finishShares(ctx context.Context) error {
	if s.Mailboxes == nil {
		return nil
	}
	if o, err := s.ownMail(ctx); err != nil || o == nil || o.asleep > 0 {
		return err
	}
	halfway := func() (names []string, err error) {
		boxes, err := s.Mailboxes.List(ctx)
		for _, m := range boxes {
			if m.Sharing {
				names = append(names, m.Name)
			}
		}
		return names, err
	}
	if names, err := halfway(); err != nil || len(names) == 0 {
		return err
	}
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	// Again under the lock: a call may have been at it.
	names, err := halfway()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var errs []error
	for _, name := range names {
		errs = append(errs, s.share(ctx, s.Mailboxes, name, ""))
	}
	return errors.Join(errs...)
}

func (s *Server) removeSharedMailbox(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	mb, _, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := mb.RemoveShared(r.Context(), name); err != nil {
		if errors.Is(err, stalwart.ErrNotFound) {
			return errorf(http.StatusNotFound, "There is no shared mailbox called %s | It was removed, or it has another name. | See what is there (getMail)", name)
		}
		return mailboxError(err)
	}
	if err := s.writeShared(r.Context(), name, nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// setSharedPerson lets a person read a shared mailbox and, with sends,
// send as it. They need their own mailbox here: their login opens the
// shared one.
func (s *Server) setSharedPerson(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Sends bool `json:"sends"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	return s.changeShared(w, r, func(people map[string]string, u keycloak.User) error {
		people[u.UID] = map[bool]string{true: sharedSends, false: sharedReads}[req.Sends]
		return nil
	})
}

func (s *Server) removeSharedPerson(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	return s.changeShared(w, r, func(people map[string]string, u keycloak.User) error {
		if _, ok := people[u.UID]; !ok {
			return errorf(http.StatusNotFound, "%s does not use this mailbox | So there is nothing to take away. | Look at its people again.", u.Username)
		}
		delete(people, u.UID)
		return nil
	})
}

// changeShared changes what the person username of the path may do with
// the shared mailbox name, applies it on the mail server at once and
// answers with the shared mailbox.
func (s *Server) changeShared(w http.ResponseWriter, r *http.Request, change func(map[string]string, keycloak.User) error) error {
	username := r.PathValue("username")
	return s.changeRecord(w, r, "user/"+username, func(mb Mailboxes, people map[string]string) error {
		users, err := s.Identity.ListUsers(r.Context())
		if err != nil {
			return identityError(err)
		}
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == username })
		if i < 0 || users[i].UID == "" {
			return errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", username)
		}
		u := users[i]
		// Only a newcomer needs a mailbox of their own now: someone already in
		// the record may lose theirs, and an admin still narrows what they may
		// do (the server lets them in again only with one).
		if _, known := people[u.UID]; r.Method == http.MethodPut && !known {
			if err := s.maySeeShared(r.Context(), mb, u); err != nil {
				return err
			}
		}
		return change(people, u)
	})
}

// setSharedApp lets an app read a shared mailbox by itself and, with
// sends, answer as it (E-985).
func (s *Server) setSharedApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Sends bool `json:"sends"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := r.PathValue("app")
	if err := onlyItself(c, name); err != nil {
		return err
	}
	return s.changeRecord(w, r, "app/"+name, func(_ Mailboxes, people map[string]string) error {
		a, err := s.app(r.Context(), name)
		if err != nil {
			return err
		}
		if _, known := people[appReader+name]; !known && !readsShared(a) {
			title := cmp.Or(a.Spec.Title, a.Name)
			return &Error{Status: http.StatusConflict, Code: "app-reads-no-mail", Msg: title + " does not answer mail by itself",
				Detail: "It was not made to read a shared mailbox, so mail to the address would wait there unseen.",
				Next: []Step{{Text: "Let people read it instead.", Operation: "setSharedMailboxPerson"},
					{Text: "Or pick an app that can: its page names it under Mail."}}}
		}
		people[appReader+name] = map[bool]string{true: sharedSends, false: sharedReads}[req.Sends]
		return nil
	})
}

// onlyItself keeps an app that acts for an admin (access.platformApi) from
// letting another app into a mailbox, or taking one away from it.
func onlyItself(c *Caller, app string) error {
	if c.Via != ViaApp || c.App == app {
		return nil
	}
	return errorf(http.StatusForbidden, "This app only decides about itself | It wants to change which mail %q reads. | Do it on the Mail page of the console (setSharedMailboxApp)", app)
}

func (s *Server) removeSharedApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("app")
	if err := onlyItself(c, name); err != nil {
		return err
	}
	return s.changeRecord(w, r, "app/"+name, func(_ Mailboxes, people map[string]string) error {
		if _, ok := people[appReader+name]; !ok {
			return errorf(http.StatusNotFound, "%s does not read this mailbox | So there is nothing to take away. | Look at who reads it again (listMailboxes)", name)
		}
		delete(people, appReader+name)
		return nil
	})
}

// changeRecord changes who uses the shared mailbox name of the path,
// applies it on the mail server at once and answers with the shared
// mailbox; about is who the change is about, for the log.
func (s *Server) changeRecord(w http.ResponseWriter, r *http.Request, about string, change func(Mailboxes, map[string]string) error) error {
	mb, _, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	records, err := s.sharedRecords(r.Context())
	if err != nil {
		return err
	}
	people, ok := records[name]
	if !ok {
		return errorf(http.StatusNotFound, "There is no shared mailbox called %s | It was removed, or it has another name. | See what is there (getMail)", name)
	}
	people = maps.Clone(people)
	if err := change(mb, people); err != nil {
		return err
	}
	if err := s.writeShared(r.Context(), name, people); err != nil {
		return err
	}
	affects(r.Context(), about)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	if err := s.syncShared(ctx); err != nil {
		return upstream(http.StatusBadGateway, mailboxError(err), "The change is saved, but the mail server does not have it yet; the platform tries again within a minute")
	}
	v, err := s.oneShared(ctx, mb, name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// maySeeShared checks that u can be let into a shared mailbox: with a
// mailbox of their own, whose login opens it.
func (s *Server) maySeeShared(ctx context.Context, mb Mailboxes, u keycloak.User) error {
	if u.Superuser || u.Machine {
		return errorf(http.StatusForbidden, "This account gets no mail | %s belongs to the system or a program. | Pick a person.", u.Username)
	}
	boxes, err := mb.List(ctx)
	if err != nil {
		return mailboxError(err)
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return err
	}
	if j := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == u.Username }); j < 0 {
		return &Error{Status: http.StatusConflict, Code: "no-mailbox", Msg: fmt.Sprintf("%s has no mailbox here", cmp.Or(u.Name, u.Username)),
			Detail: "People read a shared mailbox with the login of their own mailbox.",
			Next:   []Step{{Text: "Give them a mailbox, then add them again.", Operation: "createMailbox"}}}
	} else if _, ok := owner([]keycloak.User{u}, owners, boxes[j]); !ok {
		return &Error{Status: http.StatusConflict, Code: "earlier-mailbox",
			Msg:    fmt.Sprintf("%s@ holds the mail of an earlier person of that name", u.Username),
			Detail: "A shared mailbox opens only with the login of a person's own mailbox.",
			Next: []Step{{Text: "Remove that mailbox, or turn it into a shared one to keep its mail.", Operation: "removeMailbox"},
				{Text: "Then give " + cmp.Or(u.Name, u.Username) + " their own and add them again.", Operation: "createMailbox"}}}
	}
	return nil
}

// sharedAddresses are the addresses of the shared mailboxes, from their
// records: no mail server needed, so adding a person works while it is
// down.
func (s *Server) sharedAddresses(ctx context.Context) (map[string]string, error) {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return nil, err
	}
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for name := range records {
		out[name] = name + "@" + strings.ToLower(o.domain)
	}
	return out, nil
}

// notSharedMail refuses a shared mailbox's name or address for a person
// (E-573): everyone who reads it would get the mail to that person, their
// set-password links included, and could take over their account.
func (s *Server) notSharedMail(ctx context.Context, username, email string) error {
	shared, err := s.sharedAddresses(ctx)
	if err != nil {
		return err
	}
	for name, addr := range shared {
		if username == name || strings.EqualFold(strings.TrimSpace(email), addr) {
			return &Error{Status: http.StatusConflict, Code: "shared-address",
				Msg:    fmt.Sprintf("%s is a shared mailbox", addr),
				Detail: "Everyone who reads it would get this person's mail, the links to set their password included.",
				Next:   []Step{{Text: "Pick another username or address for the person."}}}
		}
	}
	return nil
}
