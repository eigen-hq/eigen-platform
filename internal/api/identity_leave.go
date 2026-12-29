package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// A person leaves: their access ends at once, their account goes later.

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
	// First what waits: it could become an app meanwhile.
	if err := s.letAssistantGo(ctx, c, person); err != nil {
		return nil, nil, err
	}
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
	// One on its way to a shared mailbox goes by itself, once its mail is over
	// there (finishShares).
	if err := s.Mailboxes.Remove(ctx, name); err != nil && !errors.Is(err, stalwart.ErrNotFound) && !errors.Is(err, stalwart.ErrSharing) {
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
// their keys for apps, which work on without the account, their access to
// tools outside the cell, what agents noted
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
	if err = s.forgetAppKeys(ctx, u.UID); err == nil {
		err = s.forgetMyTools(ctx, u.UID)
	}
	if err == nil && s.Notes != nil {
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
