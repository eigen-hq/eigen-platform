package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Security warnings from the action record (E-261): the admins hear of a
// change to who is an admin and of a reset second factor, once each, by
// mail. The mail is an action of its own (warnAdmins), keyed by the action
// it tells of, so a restart of the API mails nothing twice and the audit
// log shows who was told. Nobody is told what they did themself, nor a new
// admin that they are one; whom it was done to reads it as theirs (E-1139).

// securityWindow: an action older than this is not mailed any more, so a
// mail server set later or an API that was down does not mail old ones
// (E-82).
const securityWindow = time.Hour

// guardWho names the cell's own rule that acted, "" for a person or agent.
func guardWho(a store.Action) string {
	if a.ActorKind == store.ByOperator {
		return a.Actor
	}
	return ""
}

// securityEvent says what a recorded action means for the cell's security,
// or "" when nothing. Only actions that went through count, and a leave
// that did not: someone may still have access (E-627). called is what an
// account goes by where it is read (asRecorded, team.called).
func securityEvent(a store.Action, called func(string) string) string {
	who := "a person"
	if a.ActorKind == store.ByAgent {
		who = "an agent"
	}
	return securityWords(a, who, called)
}

// asRecorded is an account as the record has it, by its user name.
func asRecorded(u string) string { return u }

// securityWords says it with who did it, and with what called says of each
// account: "" is whoever reads it.
func securityWords(a store.Action, who string, called func(string) string) string {
	var them []string
	mine := false
	for _, u := range accountsOf(a) {
		n := called(u)
		mine = mine || n == ""
		them = append(them, n)
	}
	names := strings.Join(them, ", ")
	if a.Action == leaveAction && a.ActorKind == store.ByOperator {
		if a.Outcome == store.Failed {
			return names + " left, but may still have access"
		}
		return names + " left as planned and has no access any more"
	}
	if a.Outcome != store.Succeeded {
		return ""
	}
	say := func(theirs, yours string) string {
		if mine {
			return fmt.Sprintf(yours, who)
		}
		return fmt.Sprintf(theirs, names, who)
	}
	switch {
	case a.Action == "resetSecondFactor":
		return say("The second step to sign in was reset for %s by %s", "Your second step to sign in was reset by %s")
	case a.Action == "createUser" && slices.Contains(a.Targets, "group/"+GroupAdmins):
		return fmt.Sprintf("%s is a new admin, added by %s", names, who)
	case a.Action == "changeGroupMembers" && slices.Contains(a.Targets, "group/"+GroupAdmins):
		if mine { // a new admin is not told
			return "You are no admin any more, taken off the list by " + who
		}
		came, went := adminsMoved(a)
		var out []string
		for _, u := range came {
			out = append(out, called(u)+" is a new admin, added by "+who)
		}
		for _, u := range went {
			out = append(out, called(u)+" is no admin any more, taken off the list by "+who)
		}
		return cmp.Or(strings.Join(out, ", and "), "The list of admins was changed by "+who)
	// Only from the identity's own console (importIdentityChanges).
	case a.Action == "grantIdentityRights":
		return say("%s may now manage how everyone signs in, allowed by %s", "You may now manage how everyone signs in, allowed by %s")
	case a.Action == "revokeIdentityRights":
		return say("%s may no longer manage how everyone signs in, taken back by %s", "You may no longer manage how everyone signs in, taken back by %s")
	case a.Action == "removeCredential":
		return say("A way to sign in was removed for %s by %s", "One of your ways to sign in was removed by %s")
	case a.Action == "setPassword":
		return say("The password of %s was set by %s", "Your password was set by %s")
	case a.Action == "impersonate":
		return say("The account of %s was used by %s", "Your account was used by %s")
	// The edge's own protection (E-541): an admin hears when mail is held
	// and when an app checks its visitors, and when a protection goes off.
	case a.Action == "holdMailSender":
		return fmt.Sprintf("Mail from %s is held back by %s: %s", strings.TrimPrefix(strings.Join(a.Targets, ", "), "sender/"), cmp.Or(guardWho(a), who), a.Detail)
	case a.Action == "setUnderAttack" && strings.HasPrefix(a.Detail, "visitor check on"):
		return fmt.Sprintf("%s now checks its visitors, switched on by %s (%s)", strings.TrimPrefix(strings.Join(a.Targets, ", "), "app/"), cmp.Or(guardWho(a), who), a.Detail)
	case a.Action == "setProtection" && strings.Contains(a.Detail, "now open: "):
		_, open, _ := strings.Cut(a.Detail, "now open: ")
		return fmt.Sprintf("The cell is less protected now, changed by %s: %s", who, open)
	case a.Action == "auditOn":
		return "The record of who changes sign-ins was off, and the cell turned it on again"
	}
	return ""
}

// accountsOf are the accounts an action was done to.
func accountsOf(a store.Action) []string {
	var out []string
	for _, t := range a.Targets {
		if u, ok := strings.CutPrefix(t, "user/"); ok {
			out = append(out, u)
		}
	}
	return out
}

// adminsMoved are who became an admin and who is none any more, as
// changeGroupMembers and importIdentityChanges write it down.
func adminsMoved(a store.Action) (came, went []string) {
	list, _, _ := strings.Cut(a.Detail, ", "+outside)
	for _, part := range strings.Split(list, "; ") {
		if l, ok := strings.CutPrefix(part, "added "); ok {
			came = strings.Split(l, ", ")
		} else if l, ok := strings.CutPrefix(part, "removed "); ok {
			went = strings.Split(l, ", ")
		}
	}
	return came, went
}

// newAdmins are who an action made an admin: they learn it from whoever
// did it, never as a warning.
func newAdmins(a store.Action) []string {
	switch a.Action {
	case "createUser":
		return accountsOf(a)
	case "changeGroupMembers":
		came, _ := adminsMoved(a)
		return came
	}
	return nil
}

// outside marks an action that was made in the identity's own admin
// console, not through the platform.
const outside = "in the identity's own admin console"

// importIdentityChanges records the changes to who may do what that were
// made in the identity itself (E-264), so the audit log shows them and the
// admins are mailed of them as of any other. Keyed by the identity's
// event, each is recorded once.
func (s *Server) importIdentityChanges(ctx context.Context, since time.Time) error {
	changes, err := s.Identity.AdminChanges(ctx, since)
	if err != nil {
		return err
	}
	for _, ch := range changes {
		a := store.Action{Key: "identity/" + ch.ID + "/", ActorKind: store.ByPerson, Actor: cmp.Or(ch.By, "an admin of the identity"),
			Targets: []string{"user/" + ch.User}, Detail: outside, Outcome: store.Succeeded, StartedAt: ch.At, EndedAt: &ch.At}
		if ch.Group != "" {
			a.Targets = []string{"group/" + ch.Group}
		}
		roles := strings.Join(ch.Roles, ", ")
		switch ch.Kind {
		case keycloak.AdminJoined, keycloak.AdminLeft:
			a.Action, a.Targets = "changeGroupMembers", []string{"group/" + GroupAdmins, "user/" + ch.User}
			a.Detail = map[string]string{keycloak.AdminJoined: "added ", keycloak.AdminLeft: "removed "}[ch.Kind] + ch.User + ", " + outside
		case keycloak.AdminCreated:
			a.Action, a.Targets = "createUser", []string{"user/" + ch.User, "group/" + GroupAdmins}
		case keycloak.RightsGranted:
			a.Action, a.Detail = "grantIdentityRights", roles+", "+outside
		case keycloak.RightsRevoked:
			a.Action, a.Detail = "revokeIdentityRights", roles+", "+outside
		case keycloak.SecondFactorRemoved:
			a.Action = "resetSecondFactor"
		case keycloak.CredentialRemoved:
			a.Action = "removeCredential"
		case keycloak.PasswordSet:
			a.Action = "setPassword"
		case keycloak.Impersonated:
			a.Action = "impersonate"
		case keycloak.AuditOff:
			// Who turned it off is in no record the cell reads.
			a.ActorKind, a.Actor, a.Action, a.Targets = store.ByOperator, operator, "auditOn", []string{"cell"}
			a.Detail = "the identity recorded no admin changes; switched back on"
		default:
			continue
		}
		if _, err := s.Actions.RecordAction(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

// warnKey is the key of the mail that told the admins of action id.
func warnKey(id int64) string { return "warned/" + strconv.FormatInt(id, 10) + "/" }

// warnSecurity mails the admins of each security event in the action record.
func (s *Server) warnSecurity(ctx context.Context) error {
	if s.Actions == nil {
		return nil
	}
	now := s.now().UTC()
	// An identity that does not answer holds up no mail of the record's own.
	importErr := s.importIdentityChanges(ctx, now.Add(-securityWindow))
	list, err := s.Actions.Actions(ctx, store.ActionFilter{Since: now.Add(-securityWindow), Limit: 1000})
	if err != nil {
		return err
	}
	var due []store.Action
	for _, a := range list {
		if securityEvent(a, asRecorded) == "" {
			continue
		}
		told, err := s.Actions.Actions(ctx, store.ActionFilter{KeyPrefix: warnKey(a.ID), Limit: 1})
		if err != nil {
			return err
		}
		if len(told) == 0 {
			due = append(due, a)
		}
	}
	if len(due) == 0 {
		return importErr
	}
	// Mail when a mail server is set, and every channel (E-267).
	var m *cell.Mail
	var secret corev1.Secret
	err = s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &secret)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err == nil {
		mail, err := cell.ReadMail(secret.Data)
		if err != nil {
			return err
		}
		m = &mail
	}
	channels, err := notify.Read(ctx, s.Kube)
	if err != nil {
		return err
	}
	if m == nil && len(channels) == 0 {
		return importErr // nowhere to tell: tried again until the hour is over
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	var admins []keycloak.User
	for _, u := range users {
		if m != nil && u.Active && u.Email != "" && slices.Contains(u.Groups, GroupAdmins) {
			admins = append(admins, u)
		}
	}
	send := s.Send
	if send == nil {
		send = func(ctx context.Context, m cell.Mail, to []string, subject, body string) error {
			return m.Send(ctx, to, subject, body)
		}
	}
	// Admins read the times in the cell's zone, UTC beside them (E-426).
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return err
	}
	var errs []error
	for _, a := range due {
		what, subject, body := securityLetter(a, users, nil, cfg)
		body = cell.LocalTimes(body, loc)
		// Whoever did it knows, and so does a new admin. Whom it was done to
		// reads it as theirs, also without a part in running the cell.
		knows, theirs := newAdmins(a), accountsOf(a)
		if a.ActorKind == store.ByPerson {
			knows = append(knows, a.Actor)
		}
		if a.Action == leaveAction {
			theirs = nil
		}
		var to []string
		for _, u := range admins {
			if !slices.Contains(knows, u.Username) && !slices.Contains(theirs, u.Username) {
				to = append(to, u.Email)
			}
		}
		// Told before it is recorded (E-82): a record that fails tells
		// again, a mail that fails is tried again.
		var went []string
		if len(to) > 0 {
			if err := send(ctx, *m, to, subject, body); err != nil {
				errs = append(errs, fmt.Errorf("action %d: %w", a.ID, err))
				continue
			}
			went = append(went, "mailed "+count(len(to), "admin", "admins"))
		}
		var refused error
		for i, u := range users {
			if m == nil || u.Email == "" || !canSignIn(u) || slices.Contains(knows, u.Username) || !slices.Contains(theirs, u.Username) {
				continue
			}
			_, subject, body := securityLetter(a, users, &users[i], cfg)
			if err := send(ctx, *m, []string{u.Email}, subject, cell.LocalTimes(body, loc)); err != nil {
				refused = errors.Join(refused, fmt.Errorf("action %d: to %s: %w", a.ID, u.Username, err))
				continue
			}
			went = append(went, "told "+cmp.Or(u.Name, u.Username))
		}
		if refused != nil {
			errs = append(errs, refused)
			if len(went) == 0 {
				continue // tried again; else the others have theirs, not all of it again
			}
		}
		sent, chErr := notify.All(ctx, channels, subject, body)
		if sent > 0 {
			went = append(went, "sent to "+count(sent, "channel", "channels"))
		}
		detail := "nobody: no admin has a mail address"
		if len(admins) > 0 {
			detail = "nobody: every admin knows, they did it or it is about them"
		}
		switch {
		case len(went) == 0 && chErr != nil:
			// Nothing went out: tried again, the channels that failed too.
			errs = append(errs, fmt.Errorf("action %d: %w", a.ID, chErr))
			continue
		case len(went) > 0:
			detail = strings.Join(went, ", ") + ": " + what
		}
		if chErr != nil {
			// Once it went out, a channel that failed is said, not tried again.
			detail += "; " + chErr.Error()
		}
		at := now
		if _, err := s.Actions.RecordAction(ctx, store.Action{Key: warnKey(a.ID), ActorKind: store.ByOperator, Actor: operator,
			Action: "warnAdmins", Targets: a.Targets, Detail: detail, Outcome: store.Succeeded, StartedAt: at, EndedAt: &at}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(append(errs, importErr)...)
}

// securityLetter writes a warning for whom it was done to, and without a
// reader for the admins who hear of it: what happened in a line, the subject
// and the text.
func securityLetter(a store.Action, users []keycloak.User, reader *keycloak.User, cfg cell.Config) (what, subject, body string) {
	called := func(name string) string {
		if reader != nil && name == reader.Username {
			return ""
		}
		u, _ := userNamed(users, name)
		return cmp.Or(u.Name, name)
	}
	who, ask := cmp.Or(called(a.Actor), "someone"), ""
	switch a.ActorKind {
	case store.ByAgent:
		who = cell.Who(a.Actor)
	case store.ByOperator:
		who = "the cell itself"
	default:
		ask = "ask " + who + ". If they do not know either, "
	}
	what = securityWords(a, who, called)
	at := fmt.Sprintf("%s. That was on %s.", strings.TrimSuffix(what, "."), a.StartedAt.UTC().Format(cell.Stamp))
	subject = "Did you know? " + what
	if reader != nil && !slices.Contains(reader.Groups, GroupAdmins) {
		// They run nothing here: whom to ask is all that helps, no page.
		var admins []string
		for _, u := range users {
			if worksHere(u) && slices.Contains(u.Groups, GroupAdmins) {
				admins = append(admins, cmp.Or(u.Name, u.Username))
			}
		}
		slices.Sort(admins)
		return what, subject, cell.Letter{Say: []string{at,
			"If you know about it, all is well. If not, ask " + cmp.Or(oneOf(admins), "an admin of your company") + " right away: they see what happened, and can undo it."},
			Domain: cfg.Domain}.Text()
	}
	l := cell.Letter{Say: []string{at,
		"If you know about it, all is well. If not, " + ask + "tell the Ops agent right away: it checks what else happened and helps you undo it."},
		See: "See what happened before and after", Link: fmt.Sprintf("https://%s/audit", cfg.Host("console")),
		Raw: fmt.Sprintf("%s by %s on %s", a.Action, a.Actor, strings.Join(a.Targets, ", ")), Domain: cfg.Domain}
	if a.Detail != "" {
		l.Raw += ", " + a.Detail
	}
	if a.Task != "" {
		l.Raw += ", task " + a.Task
	}
	if a.Action == leaveAction {
		subject = what
		l.Say[1] = "You do not have to do anything."
		if a.Outcome == store.Failed {
			l.Say[1] = "Something could not be closed, so they may still get in somewhere. Open Team and look at them: it says what is still open."
		}
	}
	return what, subject, l.Text()
}
