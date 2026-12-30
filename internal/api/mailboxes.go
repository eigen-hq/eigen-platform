package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// People's mailboxes on the cell's own mail server (E-120). A mailbox is
// named like its person, <username>@<domain>; mail clients log in with the
// address and an app password made here.

// Mailboxes is the own mail server's side; *stalwart.Client.
type Mailboxes interface {
	List(ctx context.Context) ([]stalwart.Mailbox, error)
	Create(ctx context.Context, name, description string) (stalwart.Mailbox, error)
	Remove(ctx context.Context, name string) error
	AddPassword(ctx context.Context, name, description string) (stalwart.Password, string, error)
	RemovePassword(ctx context.Context, name, id string) error
	// RevokePasswords returns the names it could not revoke, with their errors.
	RevokePasswords(ctx context.Context, names ...string) map[string]error
	// AdminMail and SetAdminMail read and set who gets the mail to the
	// list stalwart.Postmaster or stalwart.Abuse (E-273).
	AdminMail(ctx context.Context, list string) ([]string, error)
	SetAdminMail(ctx context.Context, list string, to []string) error
	// SetDomain changes the mail domain, which Setup moves the server to
	// (E-340).
	SetDomain(domain string)
	// SetRelay sends apps' mail through the admin's outside server, nil
	// for none (E-341).
	SetRelay(r *stalwart.Relay)
	// SetScanner has every mail checked by the milter at addr (E-470).
	SetScanner(addr string)
	// SetLater says which mail of other servers Setup has the server put
	// off, and PutsOff whether it does (E-630).
	SetLater(l stalwart.Later)
	PutsOff(ctx context.Context) (bool, error)
	Setup(ctx context.Context) error
	// AddAliases lets mail to more names of the mail domain reach a mailbox,
	// a person's or a shared one (E-960).
	AddAliases(ctx context.Context, name string, aliases []string) error
	// Nobodys are those of names no mail reaches on the mail domain (E-1649).
	Nobodys(ctx context.Context, names []string) ([]string, error)
	// Shared mailboxes (E-573).
	ListShared(ctx context.Context) ([]stalwart.Shared, error)
	CreateShared(ctx context.Context, name, description string) (stalwart.Shared, error)
	RemoveShared(ctx context.Context, name string) error
	ShareMailbox(ctx context.Context, name, description string) (stalwart.Shared, error)
	// SetShared makes who reads and sends as each shared mailbox so.
	SetShared(ctx context.Context, access map[string]stalwart.SharedAccess) error
}

// Ports mail clients use; deploy/base/mail.yaml opens them.
const (
	imapPort = 993
	smtpPort = 465
)

// mailboxName is a name that is a plain address: lowercase letters, digits
// and . _ - inside.
var mailboxName = regexp.MustCompile(`^[a-z0-9]([a-z0-9_-]|\.[a-z0-9_-])*$`)

type mailboxesView struct {
	Domain string `json:"domain"`
	// Host is the server mail clients set for IMAP and SMTP.
	Host      string        `json:"host"`
	IMAPPort  int           `json:"imapPort"`
	SMTPPort  int           `json:"smtpPort"`
	Mailboxes []mailboxView `json:"mailboxes"`
	// AdminMail is who gets the mail to postmaster@ and abuse@ (E-273).
	AdminMail adminMail `json:"adminMail"`
	// Shared are the shared mailboxes and who uses them (E-573).
	Shared []sharedView `json:"shared"`
	// MailApps are the apps that can read a shared mailbox by themselves
	// (E-985).
	MailApps []mailboxApp `json:"mailApps"`
}

type adminMail struct {
	Postmaster []string `json:"postmaster"`
	Abuse      []string `json:"abuse"`
}

type mailboxView struct {
	stalwart.Mailbox
	// Person is active or locked, or removed: the person is gone, the mail
	// is left.
	Person string `json:"person"`
	// Apps are the apps that reach the mailbox as its person (E-446).
	Apps []mailboxApp `json:"apps"`
}

func mailboxError(err error) error {
	switch {
	case errors.Is(err, stalwart.ErrNotFound):
		return errorf(http.StatusNotFound, "This mail password is not there any more | It was removed already. | Nothing to do here.")
	case errors.Is(err, stalwart.ErrExists):
		return errorf(http.StatusConflict, "There is already such a mailbox | Each address has one. | Open the one that is there (getMail)")
	case errors.Is(err, stalwart.ErrNotReady), errors.Is(err, stalwart.ErrDown), errors.Is(err, stalwart.ErrAsleep):
		return mailStarts(err)
	case errors.Is(err, stalwart.ErrSilent):
		return errorf(http.StatusBadGateway, "The mail server does not answer | It should run, but takes no connection. Mail and mailboxes are kept. | Have Ops look into it. | raw: %v", err)
	}
	return err
}

// mailServer is the own mail server, or 409 on a cell without one.
func (s *Server) mailServer(ctx context.Context) (Mailboxes, *ownMail, error) {
	o, err := s.ownMail(ctx)
	if err != nil {
		return nil, nil, err
	}
	if s.Mailboxes == nil || o == nil {
		return nil, nil, errorf(http.StatusConflict, "This cell sends its mail through another server | So there are no mailboxes here. | An admin can set up the cell's own under Mail (getMail)")
	}
	return s.Mailboxes, o, nil
}

// person is the active person of that name: 404 without one, 409 while
// locked. Superusers and machine accounts get no mailbox, as they get no
// invite: mail to their address could reset their sign-in.
func (s *Server) person(ctx context.Context, name string) (keycloak.User, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return keycloak.User{}, identityError(err)
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
	switch {
	case i < 0:
		return keycloak.User{}, errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
	case users[i].Superuser || users[i].Machine:
		return keycloak.User{}, errorf(http.StatusForbidden, "This account gets no mailbox | %s belongs to the system or a program. | Pick a person.", name)
	case !users[i].Active:
		return keycloak.User{}, errorf(http.StatusConflict, "%s is locked | A locked account cannot do this. | Unlock it under Team first.", name)
	}
	return users[i], nil
}

// ownerRecord is what MailboxOwners keeps under a mailbox's name: when it
// was made and the fixed id of the person it was made for. A record that
// outlives its mailbox matches no later one of the name, made at another
// time.
func ownerRecord(m stalwart.Mailbox, uid string) string {
	return m.Created.UTC().Format(time.RFC3339) + " " + uid
}

// mailboxOwners reads the records of MailboxOwners.
func (s *Server) mailboxOwners(ctx context.Context) (map[string]string, error) {
	cm := &corev1.ConfigMap{}
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailboxOwners}, cm); err != nil {
		return nil, err
	}
	return cm.Data, nil
}

// owner is the person a mailbox was made for: the account of its username
// and the fixed id its record names. A later account of the same username, or another
// one renamed to it, is not: the mail is the earlier person's.
func owner(users []keycloak.User, owners map[string]string, m stalwart.Mailbox) (keycloak.User, bool) {
	i := slices.IndexFunc(users, func(u keycloak.User) bool {
		return u.Username == m.Name && u.UID != "" && !m.Created.IsZero() && owners[m.Name] == ownerRecord(m, u.UID)
	})
	if i < 0 {
		return keycloak.User{}, false
	}
	return users[i], true
}

func (s *Server) listMailboxes(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	mb, o, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	var list []stalwart.Mailbox
	var users []keycloak.User
	var owners map[string]string
	var admins adminMail
	if err := sideBySide(r.Context(),
		func(ctx context.Context) (err error) {
			if list, err = mb.List(ctx); err != nil {
				return mailboxError(err)
			}
			return nil
		},
		func(ctx context.Context) (err error) {
			if users, err = s.Identity.ListUsers(ctx); err != nil {
				return identityError(err)
			}
			return nil
		},
		func(ctx context.Context) (err error) { owners, err = s.mailboxOwners(ctx); return },
		func(ctx context.Context) (err error) {
			if admins.Postmaster, err = mb.AdminMail(ctx, stalwart.Postmaster); err != nil {
				return mailboxError(err)
			}
			return nil
		},
		func(ctx context.Context) (err error) {
			if admins.Abuse, err = mb.AdminMail(ctx, stalwart.Abuse); err != nil {
				return mailboxError(err)
			}
			return nil
		},
	); err != nil {
		return err
	}
	out := mailboxesView{Domain: o.domain, Host: o.host(), IMAPPort: imapPort, SMTPPort: smtpPort, Mailboxes: []mailboxView{}, AdminMail: admins}
	for _, m := range list {
		v := mailboxView{Mailbox: m, Person: "removed", Apps: []mailboxApp{}}
		if u, ok := owner(users, owners, m); ok {
			v.Person = map[bool]string{true: "active", false: "locked"}[u.Active]
			v.Apps = s.mailboxApps(r.Context(), m.Name)
		}
		out.Mailboxes = append(out.Mailboxes, v)
	}
	if out.Shared, err = s.sharedViews(r.Context(), mb, users, owners, list); err != nil {
		return err
	}
	if out.MailApps, err = s.mailApps(r.Context()); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// adminMailTo is who gets the mail to postmaster@ and abuse@ (E-273):
// every active admin at the mailbox made for them on the own server.
// abuse@ also reaches an admin without one at their mail address, unless
// that is on the cell's domain, where only mailboxes take mail. postmaster@
// stays on the cell: certificate authorities mail it to check who owns the
// domain, so an outside inbox someone else takes over must not get it.
func adminMailTo(users []keycloak.User, owners map[string]string, boxes []stalwart.Mailbox, domain string) adminMail {
	to := adminMail{Postmaster: []string{}, Abuse: []string{}}
	for _, u := range users {
		if !u.Active || u.Machine || !slices.Contains(u.Groups, cell.AdminGroup) {
			continue
		}
		i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == u.Username })
		switch {
		case i >= 0 && owners[u.Username] == ownerRecord(boxes[i], u.UID) && u.UID != "":
			to.Postmaster = append(to.Postmaster, boxes[i].Address)
			to.Abuse = append(to.Abuse, boxes[i].Address)
		case u.Email != "" && !strings.HasSuffix(strings.ToLower(u.Email), "@"+strings.ToLower(domain)):
			to.Abuse = append(to.Abuse, u.Email)
		}
	}
	slices.Sort(to.Postmaster)
	slices.Sort(to.Abuse)
	to.Postmaster, to.Abuse = slices.Compact(to.Postmaster), slices.Compact(to.Abuse)
	return to
}

// syncAdminMail keeps postmaster@ and abuse@ on the admins, and the shared
// mailboxes on who may use them: a new admin, mailbox or address counts
// within a minute. A cell without its own mail server has neither.
// ponytail: a poll, not a hook in every handler that changes admins,
// mailboxes or addresses.
func (s *Server) syncAdminMail(ctx context.Context) error {
	if s.Mailboxes == nil {
		return nil
	}
	o, err := s.ownMail(ctx)
	if err != nil || o == nil {
		return err
	}
	if o.asleep > 0 {
		return nil // it has no store to answer from; a restore's check waits for one
	}
	// Read before the list: a restore's check noted later is for a server
	// that is stopped by then, whose store this list is not (E-276).
	sec, held, err := s.heldMail(ctx)
	if err != nil {
		return err
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return err
	}
	if err := s.relockMail(ctx, sec, held, boxes, users, owners); err != nil {
		return err
	}
	if err := s.applyShared(ctx, users, owners, boxes); err != nil {
		s.log().Info("shared mailboxes not synced", "error", err)
	}
	to := adminMailTo(users, owners, boxes, o.domain)
	// postmaster first: it may still hold abuse@ as an alias (E-273).
	if err := s.Mailboxes.SetAdminMail(ctx, stalwart.Postmaster, to.Postmaster); err != nil {
		return err
	}
	return s.Mailboxes.SetAdminMail(ctx, stalwart.Abuse, to.Abuse)
}

// relockMail answers a restore of the mail server's store (E-276), once
// the restored server answers: the copy brings back mail passwords revoked
// since, so every mailbox with passwords whose person is not active
// (locked, removed or gone) is held, and DrainMail revokes them again. It
// lets go of the restore's check in the same write, made against the
// Secret as read before the list (sec): a write meanwhile is a conflict,
// and the next pass tries again.
func (s *Server) relockMail(ctx context.Context, sec *corev1.Secret, held []string, boxes []stalwart.Mailbox, users []keycloak.User, owners map[string]string) error {
	if _, ok := sec.Data[cell.MailRevokeCheck]; !ok {
		return nil
	}
	revoked, err := revokedOf(sec)
	if err != nil {
		return err
	}
	names := slices.Clone(held)
	for _, m := range boxes {
		u, ok := owner(users, owners, m)
		if len(m.Passwords) > 0 && (!ok || !u.Active) {
			if !slices.Contains(names, m.Name) {
				names = append(names, m.Name)
			}
			continue
		}
		// An active person's passwords that ended since the copy: all of
		// them at a lock, a reset or a removal, or one by one.
		rv := revoked[m.Name]
		for _, p := range m.Passwords {
			if (!rv.Before.IsZero() && !p.Created.After(rv.Before)) || slices.Contains(rv.IDs, passwordKey(p)) {
				if err := s.Mailboxes.RemovePassword(ctx, m.Name, p.ID); err != nil && !errors.Is(err, stalwart.ErrNotFound) {
					return fmt.Errorf("removing again a mail password the restored store brought back: %w", err)
				}
			}
		}
	}
	delete(sec.Data, cell.MailRevokeCheck)
	if err := s.writeHeld(ctx, sec, names); err != nil {
		return fmt.Errorf("holding the mail passwords the restored store brought back: %w", err)
	}
	s.log().Info("mail store restored: mail passwords of people who are not active wait to be revoked again", "names", names)
	return nil
}

// mailRevoked is what Secret cell.MailRevoke keeps under key
// cell.MailRevokeRecord per mailbox, for a restore of an older copy of the
// mail server's store (E-276): when all its passwords ended last (a lock, a
// reset, a removal, the mailbox removed) and each password removed alone,
// as passwordKey. ponytail: it only grows, by a line per removed password.
type mailRevoked struct {
	Before time.Time `json:"before,omitzero"`
	IDs    []string  `json:"ids,omitempty"`
	// Removed is when an admin removed the mailbox last (E-446); a lock
	// after it moves Before only.
	Removed time.Time `json:"removed,omitzero"`
}

// passwordKey names a password across restores: an id the server gives
// again after a restore has another time.
func passwordKey(p stalwart.Password) string {
	return p.ID + "@" + p.Created.UTC().Format(time.RFC3339Nano)
}

func revokedOf(sec *corev1.Secret) (map[string]mailRevoked, error) {
	out := map[string]mailRevoked{}
	if raw, ok := sec.Data[cell.MailRevokeRecord]; ok {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("secret %s/%s, key %s: %w", cell.SystemNamespace, cell.MailRevoke, cell.MailRevokeRecord, err)
		}
	}
	return out, nil
}

// setRevoked changes the record of name in sec, which the caller writes.
func setRevoked(sec *corev1.Secret, name string, change func(*mailRevoked)) error {
	all, err := revokedOf(sec)
	if err != nil {
		return err
	}
	rv := all[name]
	change(&rv)
	all[name] = rv
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if sec.Data == nil {
		sec.Data = map[string][]byte{}
	}
	sec.Data[cell.MailRevokeRecord] = raw
	return nil
}

// noteRevoked writes a change of the record of name.
func (s *Server) noteRevoked(ctx context.Context, name string, change func(*mailRevoked)) error {
	sec, names, err := s.heldMail(ctx)
	if err != nil {
		return err
	}
	if err := setRevoked(sec, name, change); err != nil {
		return err
	}
	return s.writeHeld(ctx, sec, names)
}

func (s *Server) createMailbox(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name := r.PathValue("name")
	_, o, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	if !mailboxName.MatchString(name) || len(name) > 64 {
		return errorf(http.StatusBadRequest, "%q does not work as an address | A mailbox takes small letters, digits, dots, dashes and underscores. | Change the username first.", name)
	}
	if slices.Contains(stalwart.Reserved, name) {
		return errorf(http.StatusConflict, "This address is reserved | The mail server needs %s@ itself. | Pick another one.", name)
	}
	u, err := s.person(r.Context(), name)
	if err != nil {
		return err
	}
	// Another person's address of that name on the mail domain would
	// land here (E-340).
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	for _, x := range users {
		if l, d, ok := strings.Cut(x.Email, "@"); ok && x.Username != name && strings.ToLower(l) == name && strings.EqualFold(d, o.domain) {
			return errorf(http.StatusConflict, "This address belongs to someone else | %s is the address of %s, and their mail would land in this mailbox. | Give %s another address first.", x.Email, x.Username, x.Username)
		}
	}
	if err := s.startMail(r.Context(), o); err != nil {
		return err
	}
	// Once made, the mailbox gets its note or goes again, also when the
	// caller leaves.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	m, err := s.newMailbox(ctx, name, u)
	if err != nil {
		return err
	}
	s.syncMailboxes(ctx)
	// The shared mailboxes they may read open in it (E-573).
	s.syncSharedNow(ctx)
	writeJSON(w, http.StatusCreated, mailboxView{Mailbox: m, Person: "active", Apps: s.mailboxApps(ctx, name)})
	return nil
}

// newMailbox makes the person's mailbox and notes them as its owner.
func (s *Server) newMailbox(ctx context.Context, name string, u keycloak.User) (stalwart.Mailbox, error) {
	m, err := s.Mailboxes.Create(ctx, name, u.Name)
	if err != nil {
		return m, mailboxError(err)
	}
	// Without the record the mailbox would be nobody's: take it back.
	if err := s.patchConfig(ctx, cell.MailboxOwners, map[string]string{name: ownerRecord(m, u.UID)}); err != nil {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if rerr := s.Mailboxes.Remove(ctx, name); rerr != nil {
			err = fmt.Errorf("%w; the new mailbox stays without an owner: %v", err, rerr)
		}
		return m, err
	}
	return m, nil
}

// noteRemoved notes that a mailbox goes, before it does: a restore brings
// none of its passwords back (E-276), and no app's token the mailbox
// (SyncMailboxes).
func (s *Server) noteRemoved(ctx context.Context, name string) error {
	if err := s.noteRevoked(ctx, name, func(rv *mailRevoked) { rv.Before = s.now(); rv.Removed = rv.Before }); err != nil {
		return upstream(http.StatusBadGateway, err, "Nothing is changed: the platform could not note that the mailbox of %s goes", name)
	}
	return nil
}

func (s *Server) removeMailbox(w http.ResponseWriter, r *http.Request, _ *Caller) error {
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
	if err := s.noteRemoved(r.Context(), name); err != nil {
		return err
	}
	if err := mb.Remove(r.Context(), name); errors.Is(err, stalwart.ErrSharing) {
		return halfShared(name, err)
	} else if err != nil {
		return mailboxError(err)
	}
	s.syncMailboxes(r.Context())
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// SyncMailboxes gives the identity's mailbox role to exactly the people a
// mailbox was made for (E-446), active or locked (a locked account gets
// no token): the apps that reach people's mailboxes reach theirs, and no
// token opens a mailbox its person does not own. The server makes the
// account of a token it takes, so an app still holding a token brings back
// the mailbox an admin just removed, empty: that one goes again. The setup
// pass runs it with the identity before the server holds it.
func (s *Server) SyncMailboxes(ctx context.Context, id Identity) error {
	if s.Mailboxes == nil {
		return nil
	}
	if o, err := s.ownMail(ctx); err != nil || o == nil {
		return err
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return err
	}
	users, err := id.ListUsers(ctx)
	if err != nil {
		return err
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, m := range boxes {
		if u, ok := owner(users, owners, m); ok {
			ids = append(ids, u.UID)
		}
	}
	if err := id.SetMailboxes(ctx, ids); err != nil {
		return err
	}
	sec, _, err := s.heldMail(ctx)
	if err != nil {
		return err
	}
	revoked, err := revokedOf(sec)
	if err != nil {
		return err
	}
	for _, m := range boxes {
		// The platform notes each mailbox it makes, within the minute, and
		// each removal. One from a restored copy is older than its removal.
		// The mail server's times are whole seconds.
		noted := strings.HasPrefix(owners[m.Name], ownerRecord(m, ""))
		gone := revoked[m.Name].Removed.Truncate(time.Second)
		if noted || gone.IsZero() || m.Created.Before(gone) || s.now().Sub(m.Created) < time.Minute {
			continue
		}
		if err := s.Mailboxes.Remove(ctx, m.Name); err != nil && !errors.Is(err, stalwart.ErrNotFound) {
			return fmt.Errorf("removing again mailbox %s, which an app's token brought back: %w", m.Name, err)
		}
		s.log().Info("removed again a mailbox an app's token brought back", "name", m.Name)
	}
	return nil
}

// syncMailboxes runs SyncMailboxes after a mailbox came or went; the setup
// pass tries again within 10 minutes.
func (s *Server) syncMailboxes(ctx context.Context) {
	if err := s.SyncMailboxes(ctx, s.Identity); err != nil {
		s.log().Error("mailbox role not synced", "error", err)
	}
}

// mailboxApp is an app that reaches a person's mailbox (E-446).
type mailboxApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// mailboxApps are the apps that reach the mailbox of the person name: the
// ones with needs.mailboxes they may sign in to. An unreadable list or
// access reads as none and is logged. ponytail: a few identity calls per
// mailbox and app; one read per app if cells grow past a few dozen people.
func (s *Server) mailboxApps(ctx context.Context, name string) []mailboxApp {
	out := []mailboxApp{}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		s.log().Error("apps that reach mailboxes", "error", err)
		return out
	}
	for _, a := range apps.Items {
		if !a.Spec.Needs.Mailboxes || a.DeletionTimestamp != nil {
			continue
		}
		ok, err := s.Identity.CheckAccess(ctx, a.Name, name)
		if err != nil {
			s.log().Error("whether an app reaches a mailbox", "app", a.Name, "mailbox", name, "error", err)
		}
		if !ok {
			continue
		}
		out = append(out, mailboxApp{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name)})
	}
	return out
}

// mailApps are the apps an admin can let into a shared mailbox (E-985).
func (s *Server) mailApps(ctx context.Context) ([]mailboxApp, error) {
	out := []mailboxApp{}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	for i := range apps.Items {
		if a := &apps.Items[i]; readsShared(a) && a.DeletionTimestamp == nil {
			out = append(out, mailboxApp{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name)})
		}
	}
	return out, nil
}

func (s *Server) createMailPassword(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Description == "" || len(req.Description) > 100 {
		return errorf(http.StatusBadRequest, "Say where this password is for | So you know later which one to remove. | Enter something like Phone.")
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
	u, err := s.person(r.Context(), name)
	if err != nil {
		return err
	}
	// The next pass revokes every password of a held name, a new one too.
	_, held, err := s.heldMail(r.Context())
	if err != nil {
		return upstream(http.StatusBadGateway, err, "I cannot tell whose mail passwords are still being switched off")
	}
	if slices.Contains(held, name) {
		return errorf(http.StatusConflict, "Old mail passwords are still being switched off | Until then %s could be read with them. | Try again in a few minutes.", name)
	}
	list, err := mb.List(r.Context())
	if err != nil {
		return mailboxError(err)
	}
	has := 0
	if i := slices.IndexFunc(list, func(m stalwart.Mailbox) bool { return m.Name == name }); i >= 0 {
		has = len(list[i].Passwords)
		owners, err := s.mailboxOwners(r.Context())
		if err != nil {
			return err
		}
		if _, ok := owner([]keycloak.User{u}, owners, list[i]); !ok {
			return errorf(http.StatusConflict, "This mailbox still holds someone else's mail | %s@ belonged to an earlier person of that name. | Remove that mailbox first, or pick another name.", name)
		}
	}
	p, secret, err := mb.AddPassword(r.Context(), name, req.Description)
	if errors.Is(err, stalwart.ErrFull) {
		return coded("too-many-mail-passwords", errorf(http.StatusConflict, "This mailbox has no room for another mail password | It holds %d, the most there can be. | End one that is no longer used, then create this one (removeMailPassword) | raw: %v", has, err))
	}
	if err != nil {
		return mailboxError(err)
	}
	affects(r.Context(), "password/"+p.ID)
	writeJSON(w, http.StatusCreated, struct {
		stalwart.Password
		Secret string `json:"secret"`
	}{p, secret})
	return nil
}

func (s *Server) removeMailPassword(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	mb, _, err := s.mailServer(r.Context())
	if err != nil {
		return err
	}
	name, id := r.PathValue("name"), r.PathValue("id")
	list, err := mb.List(r.Context())
	if err != nil {
		return mailboxError(err)
	}
	var p *stalwart.Password
	for _, m := range list {
		if i := slices.IndexFunc(m.Passwords, func(p stalwart.Password) bool { return p.ID == id }); m.Name == name && i >= 0 {
			p = &m.Passwords[i]
		}
	}
	if p == nil {
		return mailboxError(stalwart.ErrNotFound)
	}
	// Noted first: a restore of an older copy would bring it back (E-276).
	if err := s.noteRevoked(r.Context(), name, func(rv *mailRevoked) { rv.IDs = append(rv.IDs, passwordKey(*p)) }); err != nil {
		return upstream(http.StatusBadGateway, err, "Nothing is changed: the platform could not note that the password ends")
	}
	if err := mb.RemovePassword(r.Context(), name, id); err != nil {
		return mailboxError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// revokeMail takes a person's mail passwords away when they are locked,
// removed or start over with their second factor; the mail stays. The
// caller held the name first (holdMail), so from before the change the
// mail server starts in recovery mode, closed to mail apps (internal/program/mailgate),
// and DrainMail revokes the passwords later if this does not, also after the
// API ended halfway (E-215). A revocation that works lets go of the name. A
// mail server that does not answer is enough only with no pod of it left; a
// running one still takes the passwords, so the answer is 502. True: the
// passwords wait for a mail server that is gone, and the caller says so. A
// client that goes away does not stop it.
func (s *Server) revokeMail(ctx context.Context, name, done string) (bool, error) {
	if s.Mailboxes == nil {
		return false, nil
	}
	rctx, cancel := detached(ctx)
	err := s.Mailboxes.RevokePasswords(rctx, name)[name]
	// Nor does the person read a shared mailbox any longer (E-573).
	s.syncSharedNow(rctx)
	cancel()
	// What follows gets a time of its own: a mail server that used up the
	// first must not stop it.
	ctx, cancel = detached(ctx)
	defer cancel()
	if err == nil {
		if uerr := s.unholdMail(ctx, name); uerr != nil {
			// The name stays held until DrainMail lets go of it.
			s.log().Error("let go of mail passwords that are revoked", "name", name, "error", uerr)
		}
		return false, nil
	}
	pod, perr := s.mailPod(ctx)
	if perr != nil {
		return false, errorf(http.StatusBadGateway, "The mail passwords may still work for a moment | %s, but the mail server does not answer right now. The cell takes them back once it does. | Look again in a few minutes. | raw: %v; %v", done, err, perr)
	}
	if pod != nil {
		return false, upstream(http.StatusBadGateway, err, "%s; the mail server runs but does not answer, so the mail passwords still work until it does; the platform keeps trying", done)
	}
	return true, nil
}

// mailPod is the mail server's pod, whether it answers or not; nil without
// one.
func (s *Server) mailPod(ctx context.Context) (*corev1.Pod, error) {
	var pods corev1.PodList
	if err := s.Kube.List(ctx, &pods, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": cell.OwnMailApp}); err != nil {
		return nil, err
	}
	for i := range pods.Items {
		if p := &pods.Items[i]; p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed {
			return p, nil
		}
	}
	return nil, nil
}

// detached keeps a change to a person and their mail passwords going when
// the client goes away halfway, for at most detachFor per step.
func detached(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), detachFor)
}

// detachFor is a variable for the tests.
var detachFor = time.Minute

// holdMail adds a name to Secret cell.MailRevoke before the person changes:
// from then on the mail server starts closed to mail apps, and DrainMail
// revokes the passwords if revokeMail does not get to it. A failed hold
// changes nothing, so the caller stops; a write it cannot confirm may still
// have arrived, and then the next pass revokes the passwords.
func (s *Server) holdMail(ctx context.Context, name string) error {
	if s.Mailboxes == nil {
		return nil
	}
	sec, names, err := s.heldMail(ctx)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "Nothing is changed: the platform could not note that the mail passwords of %s are to be revoked", name)
	}
	if slices.Contains(names, name) {
		return nil
	}
	// Every password the name has now ends; a restore must not bring one
	// back (E-276). None is made while the name is held.
	if err := setRevoked(sec, name, func(rv *mailRevoked) { rv.Before = s.now() }); err != nil {
		return upstream(http.StatusBadGateway, err, "Nothing is changed: the mail server did not answer")
	}
	if err := s.writeHeld(ctx, sec, append(names, name)); err != nil {
		return errorf(http.StatusBadGateway, "%s stays as before, but look at their mail passwords | The cell was already switching them off when it was interrupted. | Check them under Mail, then try again (getMail) | raw: %v", name, err)
	}
	return nil
}

// unholdMail takes a name out of Secret cell.MailRevoke.
func (s *Server) unholdMail(ctx context.Context, name string) error {
	sec, names, err := s.heldMail(ctx)
	if err != nil {
		return err
	}
	left := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
	if len(left) == len(names) {
		return nil
	}
	return s.writeHeld(ctx, sec, left)
}

// heldMail is Secret cell.MailRevoke, new if there is none, and its names.
func (s *Server) heldMail(ctx context.Context) (*corev1.Secret, []string, error) {
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailRevoke}, Type: corev1.SecretTypeOpaque}
	err := s.Kube.Get(ctx, client.ObjectKeyFromObject(sec), sec)
	if apierrors.IsNotFound(err) {
		return sec, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	names, err := cell.MailRevokeHeld(sec)
	return sec, names, err
}

// writeHeld writes the names into Secret sec, as heldMail read it; a
// restore's check beside them stays (E-276).
func (s *Server) writeHeld(ctx context.Context, sec *corev1.Secret, names []string) error {
	delete(sec.Data, cell.MailRevokeNames)
	if len(names) > 0 {
		slices.Sort(names)
		raw, err := json.Marshal(names)
		if err != nil {
			return err
		}
		if sec.Data == nil {
			sec.Data = map[string][]byte{}
		}
		sec.Data[cell.MailRevokeNames] = raw
	}
	if sec.ResourceVersion == "" {
		return s.Kube.Create(ctx, sec)
	}
	// Update, not patch: a name added by another API meanwhile is a conflict.
	return s.Kube.Update(ctx, sec)
}

// DrainMail revokes the mail passwords Secret cell.MailRevoke holds and
// lets go of each name whose revocation worked: the mail server leaves
// recovery mode at its next start with none held, which its liveness probe
// brings. One call revokes all names (stalwart.Client.RevokePasswords:
// one account list, a few at a time); a name that fails or does not answer
// stays held, and the others are let go. It holds the mail lock for at
// most twice drainFor: one for reading and revoking, one for writing; what
// it could not confirm in time stays held.
func (s *Server) DrainMail(ctx context.Context) error {
	// Nothing held needs no lock, so the pass runs before the platform
	// database answers (E-537).
	pctx, cancel := context.WithTimeout(ctx, drainFor)
	sec, _, err := s.heldMail(pctx)
	cancel()
	if err != nil {
		return err
	}
	if _, ok := sec.Data[cell.MailRevokeNames]; !ok {
		return nil
	}
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	rctx, cancel := context.WithTimeout(ctx, drainFor)
	defer cancel()
	sec, names, err := s.heldMail(rctx)
	if err != nil {
		return err
	}
	if _, ok := sec.Data[cell.MailRevokeNames]; !ok {
		return nil
	}
	failed := s.Mailboxes.RevokePasswords(rctx, names...)
	left := slices.Sorted(maps.Keys(failed))
	var errs []error
	for _, name := range left {
		errs = append(errs, failed[name])
	}
	if len(left) < len(names) || len(names) == 0 {
		wctx, cancel := context.WithTimeout(ctx, drainFor)
		defer cancel()
		if err := s.writeHeld(wctx, sec, left); err != nil {
			return errors.Join(append(errs, err)...)
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("the mail passwords of %s wait to be revoked: %w", strings.Join(left, ", "), errors.Join(errs...))
	}
	return nil
}

// drainFor is a variable for the tests.
var drainFor = 30 * time.Second

// heldFor is how long GET /v0/mail/revoking waits for the list; a variable
// for the tests.
var heldFor = 5 * time.Second
