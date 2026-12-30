package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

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
// admin that they are one; whom it was done to reads it as theirs (E-1139), and
// so does whoever had an assistant do it: somebody else may have told it to
// (E-1142).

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
	switch {
	case a.ActorKind == store.ByAgent:
		who = "an agent"
	case a.ActorKind == store.ByPerson && a.Actor != "":
		who = cmp.Or(called(a.Actor), who)
		if throughAssistant(a) {
			who = "the assistant of " + who
		}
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
		if strings.HasSuffix(a.Detail, "removed 0") { // nothing was there to reset (E-1352)
			return ""
		}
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
	// A plan or a proposal an agent runs keeps the admin move in its parts
	// (E-1352): joinGroup and leaveGroup into the admins say it the way
	// changeGroupMembers does above.
	case (a.Action == partJoins || a.Action == partLeaves) && slices.Contains(a.Targets, "group/"+GroupAdmins):
		if mine {
			if a.Action == partJoins {
				return "" // a new admin hears it from whoever did it
			}
			return "You are no admin any more, taken off the list by " + who
		}
		// Whole sentences: halves of them have no words in another language.
		var out []string
		for _, u := range them {
			if a.Action == partLeaves {
				out = append(out, u+" is no admin any more, taken off the list by "+who)
			} else {
				out = append(out, u+" is a new admin, added by "+who)
			}
		}
		return cmp.Or(strings.Join(out, ", and "), "The list of admins was changed by "+who)
	// Only from the identity's own console (importIdentityChanges).
	case a.Action == "grantIdentityRights":
		return say("%s may now manage how everyone signs in, allowed by %s", "You may now manage how everyone signs in, allowed by %s")
	case a.Action == "revokeIdentityRights":
		return say("%s may no longer manage how everyone signs in, revoked by %s", "You may no longer manage how everyone signs in, revoked by %s")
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
	case a.Action == "setLoginPolicy" && pastMark(a.Detail) != "":
		return policySays(a.Detail, who)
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
	list := a.Detail
	if past := pastMark(list); past != "" {
		list, _, _ = strings.Cut(list, ", "+past)
	}
	for _, part := range strings.Split(list, "; ") {
		// The first follows what via says.
		if _, l, ok := strings.Cut(part, "added "); ok {
			came = strings.Split(l, ", ")
		} else if _, l, ok := strings.Cut(part, "removed "); ok {
			went = strings.Split(l, ", ")
		}
	}
	return came, went
}

// throughAssistant tells whether whoever did a had their assistant do it.
func throughAssistant(a store.Action) bool {
	return a.ActorKind == store.ByPerson && strings.HasPrefix(a.Detail, viaAssistant)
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
	case partJoins:
		if slices.Contains(a.Targets, "group/"+GroupAdmins) {
			return accountsOf(a)
		}
	}
	return nil
}

// partAsAction reads a part of a call that carried out several things as an
// action of its own: by the part's own name and targets, but the actor,
// task and time of the call it was part of. The detail of that call is about
// the call, not the part, so it is dropped; only whether an assistant did it
// is kept, as it holds for every part.
func partAsAction(a store.Action, p store.Part) store.Action {
	assistant := throughAssistant(a)
	a.Action, a.Targets, a.Parts, a.Outcome, a.Detail = p.Action, p.Targets, nil, store.Succeeded, ""
	if assistant {
		a.Detail = viaAssistant
	}
	return a
}

// securityItem is a security event to tell the admins of: an action, or one
// read from a part of a bigger call, and the key of the mail that tells of it.
type securityItem struct {
	a   store.Action
	key string
}

// securityItems are the events in an action. A direct call says what it did
// in its own name; a call that carries out others (a plan, a proposal it
// approves, a callOperation of an agent) keeps the real change in its parts
// (E-1352), so each part that counts is an event of its own, by the part's
// names and targets, not by the name of the call around it.
func securityItems(a store.Action) []securityItem {
	if withParts[a.Action] {
		var out []securityItem
		for i, p := range a.Parts {
			if pa := partAsAction(a, p); securityEvent(pa, asRecorded) != "" {
				out = append(out, securityItem{pa, warnKey(a.ID) + strconv.Itoa(i) + "/"})
			}
		}
		return out
	}
	if securityEvent(a, asRecorded) != "" {
		return []securityItem{{a, warnKey(a.ID)}}
	}
	return nil
}

// securityEventOf is what an action means for security as a reader sees it,
// the parts of a call that carried out others included (E-1352).
func securityEventOf(a store.Action, called func(string) string) string {
	out := []string{}
	if ev := securityEvent(a, called); ev != "" {
		out = append(out, ev)
	}
	if withParts[a.Action] {
		for _, p := range a.Parts {
			if ev := securityEvent(partAsAction(a, p), called); ev != "" {
				out = append(out, ev)
			}
		}
	}
	return strings.Join(out, "; ")
}

// outside marks an action that was made in the identity's own admin
// console, not through the platform, and withKey one made there with the
// platform's own key (E-1783). Of both, the identity may not know who it was;
// unsaid is what it holds no word of at all.
const (
	outside   = "in the identity's own admin console"
	withKey   = "with the platform's own key"
	unsaid    = "the identity does not say by whom"
	someAdmin = "an admin of the identity"
	someKey   = "somebody with the platform's own key"
	someone   = "someone"
	// sinceMark comes before the time of a change that was found later.
	sinceMark = ", since "
)

// pastPlatform is what became of something past the platform, as the record
// says it, by one of the marks above: with since when, for what was found
// later.
func pastPlatform(what, how string, at, found time.Time) string {
	since := at.UTC().Format(cell.Stamp)
	switch late := found.Sub(at) >= time.Minute; {
	case how == unsaid:
		return what + ", " + unsaid
	case how == withKey && late:
		return what + ", " + withKey + sinceMark + since
	case how == withKey:
		return what + ", " + withKey
	case late:
		return what + ", " + outside + sinceMark + since
	}
	return what + ", " + outside
}

// pastMark is how detail says that an action was not made through the
// platform, "" when it was.
func pastMark(detail string) string {
	for _, m := range []string{outside, withKey, unsaid} {
		if strings.Contains(detail, m) {
			return m
		}
	}
	return ""
}

// madeAt is when what a tells of happened: a change past the platform may be
// found later.
func madeAt(a store.Action) time.Time {
	if pastMark(a.Detail) != "" {
		if i := strings.LastIndex(a.Detail, sinceMark); i >= 0 {
			if t, err := time.Parse(cell.Stamp, a.Detail[i+len(sinceMark):]); err == nil {
				return t
			}
		}
	}
	return a.StartedAt.UTC()
}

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
		if _, err := s.recordIdentityChange(ctx, ch, outside, ch.At); err != nil {
			return err
		}
	}
	return nil
}

// recordIdentityChange records ch, which was made past the platform and found
// at the time found, how by one of the marks above: the admins are told of what
// is new in the record, which it returns.
func (s *Server) recordIdentityChange(ctx context.Context, ch keycloak.AdminChange, mark string, found time.Time) (bool, error) {
	by := cmp.Or(ch.By, someAdmin)
	switch {
	case mark == unsaid:
		by = someone
	case ch.Key:
		by, mark = someKey, withKey
	}
	how := func(what string) string { return pastPlatform(what, mark, ch.At, found) }
	a := store.Action{Key: "identity/" + ch.ID + "/", ActorKind: store.ByPerson, Actor: by,
		Targets: []string{"user/" + ch.User}, Detail: mark, Outcome: store.Succeeded, StartedAt: found, EndedAt: &found}
	if ch.Group != "" {
		a.Targets = []string{"group/" + ch.Group}
	}
	roles := strings.Join(ch.Roles, ", ")
	switch ch.Kind {
	case keycloak.AdminJoined, keycloak.AdminLeft:
		a.Action, a.Targets = "changeGroupMembers", []string{"group/" + GroupAdmins, "user/" + ch.User}
		a.Detail = how(map[string]string{keycloak.AdminJoined: "added ", keycloak.AdminLeft: "removed "}[ch.Kind] + ch.User)
	case keycloak.AdminCreated:
		a.Action, a.Targets, a.Detail = "createUser", []string{"user/" + ch.User, "group/" + GroupAdmins}, how("made an admin")
	case keycloak.RightsGranted:
		a.Action, a.Detail = "grantIdentityRights", how(roles)
	case keycloak.RightsRevoked:
		a.Action, a.Detail = "revokeIdentityRights", how(roles)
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
		return false, nil
	}
	return s.Actions.RecordAction(ctx, a)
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
	var due []securityItem
	for _, a := range list {
		for _, it := range securityItems(a) {
			told, err := s.Actions.Actions(ctx, store.ActionFilter{KeyPrefix: it.key, Limit: 1})
			if err != nil {
				return err
			}
			if len(told) == 0 {
				due = append(due, it)
			}
		}
	}
	if len(due) == 0 {
		return importErr
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	// While the identity is away the admins are those it named last, and
	// everyone goes by the name in the record.
	users, away := s.Identity.ListUsers(ctx)
	admins, unknown := notify.Admins(ctx, s.Kube, func(context.Context) ([]keycloak.User, error) { return users, away })
	var errs []error
	for _, it := range due {
		a := it.a
		what, letter := securityLetter(a, users, nil, cfg)
		// Whoever did it knows, and so does a new admin. Whom it was done to,
		// or whose assistant did it, reads it as theirs, also without a part in
		// running the cell.
		knows, theirs := newAdmins(a), accountsOf(a)
		if throughAssistant(a) {
			theirs = append(theirs, a.Actor)
		} else if a.ActorKind == store.ByPerson {
			knows = append(knows, a.Actor)
		}
		if a.Action == leaveAction || away != nil {
			theirs = nil
		}
		var to []cell.Reader
		for _, u := range admins {
			if !slices.Contains(knows, u.Username) && !slices.Contains(theirs, u.Username) {
				to = append(to, u.Reader())
			}
		}
		// Told before it is recorded (E-82): a record that fails tells
		// again. A way that fails gets it later (notify.Later).
		told, err := notify.Tell(ctx, s.Kube, s.Send, notify.Message{Letter: letter, To: to, Unknown: unknown}, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("action %d: %w", a.ID, err))
			continue
		}
		if told.Nowhere {
			break // tried again until the hour is over
		}
		var went []string
		if told.Admins > 0 {
			went = append(went, "mailed "+count(told.Admins, "admin", "admins"))
		}
		if told.Channels > 0 {
			went = append(went, "sent to "+count(told.Channels, "channel", "channels"))
		}
		for i, u := range users {
			if u.Email == "" || !canSignIn(u) || slices.Contains(knows, u.Username) || !slices.Contains(theirs, u.Username) {
				continue
			}
			_, letter := securityLetter(a, users, &users[i], cfg)
			own, err := notify.Tell(ctx, s.Kube, s.Send, notify.Message{Letter: letter, To: []cell.Reader{reader(u)}, Alone: true}, now)
			told.Missed = errors.Join(told.Missed, cmp.Or(err, own.Missed))
			if own.Admins > 0 {
				went = append(went, "told "+cmp.Or(u.Name, u.Username))
			}
		}
		detail := "nobody: no admin has a mail address"
		if len(admins) > 0 {
			detail = "nobody: every admin knows, they did it or it is about them"
		}
		switch {
		case len(went) > 0:
			detail = strings.Join(went, ", ") + ": " + what
		case told.Missed != nil:
			detail = "nobody at first: " + what
		}
		if told.Missed != nil {
			detail += "; not yet everywhere, the cell tries again: " + told.Missed.Error()
		}
		at := now
		if _, err := s.Actions.RecordAction(ctx, store.Action{Key: it.key, ActorKind: store.ByOperator, Actor: operator,
			Action: "warnAdmins", Targets: a.Targets, Detail: detail, Outcome: store.Succeeded, StartedAt: at, EndedAt: &at}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(append(errs, importErr)...)
}

// securityLetter writes a warning for whom it was done to, and without a
// reader for the admins who hear of it; what is what happened, in a line.
func securityLetter(a store.Action, users []keycloak.User, reader *keycloak.User, cfg cell.Config) (what string, l cell.Letter) {
	called := func(name string) string {
		if reader != nil && name == reader.Username {
			return ""
		}
		u, _ := userNamed(users, name)
		return cmp.Or(u.Name, name)
	}
	who, help := cmp.Or(called(a.Actor), someone), "If not, tell the Ops agent right away: it checks what else happened and helps you undo it."
	switch a.ActorKind {
	case store.ByAgent:
		who = cell.Who(a.Actor)
	case store.ByOperator:
		who = "the cell itself"
	default:
		if mine := reader != nil && a.Actor == reader.Username; mine && throughAssistant(a) {
			who, help = "your assistant", "If you did not ask it to, sign it out right away under Your assistant, then tell the Ops agent: it checks what else happened and helps you undo it."
			break
		}
		if who == someone || who == someKey || who == someAdmin { // nobody to ask
			break
		}
		help = "If not, ask " + who + ". If they do not know either, tell the Ops agent right away: it checks what else happened and helps you undo it."
		if throughAssistant(a) {
			who = "the assistant of " + who
		}
	}
	what = securityWords(a, who, called)
	at := []cell.Fact{{Name: "When", Is: madeAt(a).Format(cell.Stamp)}}
	if reader != nil && !slices.Contains(reader.Groups, GroupAdmins) {
		// They run nothing here: whom to ask is all that helps, no page.
		var admins []string
		for _, u := range users {
			if worksHere(u) && slices.Contains(u.Groups, GroupAdmins) {
				admins = append(admins, cmp.Or(u.Name, u.Username))
			}
		}
		slices.Sort(admins)
		return what, cell.Letter{Subject: "Did you know? " + what, Feels: cell.Asks, Facts: at, Say: []string{"If not, ask " + cmp.Or(oneOf(admins), "an admin of your company") + " right away: they see what happened, and can undo it."},
			Domain: cfg.Domain}
	}
	l = cell.Letter{Subject: "Did you know? " + what, Feels: cell.Asks, Facts: at, Say: []string{help},
		See: "See what happened", Link: fmt.Sprintf("https://%s/audit", cfg.Host("console")),
		Raw: fmt.Sprintf("%s by %s on %s", a.Action, a.Actor, strings.Join(a.Targets, ", ")), Domain: cfg.Domain}
	if a.Action == "setLoginPolicy" {
		// The page that says it, with the way back (E-1783).
		l.See, l.Link = "See the sign-in rules", fmt.Sprintf("https://%s/access", cfg.Host("console"))
		if strings.Contains(a.Detail, factorOff) {
			l.See = "Turn it back on"
		}
	}
	if came := newAdmins(a); len(came) == 1 {
		// Their page has the roles, so taking it back is one click there.
		l.See, l.Link = "Change their role", fmt.Sprintf("https://%s/team/%s", cfg.Host("console"), url.PathEscape(came[0]))
	}
	if a.Detail != "" {
		l.Raw += ", " + a.Detail
	}
	if a.Task != "" {
		l.Raw += ", task " + a.Task
	}
	if a.Action == leaveAction {
		l.Subject, l.Feels = what, ""
		l.Say = nil
		if a.Outcome == store.Failed {
			l.Feels = cell.Worried
			l.Say = []string{"Something could not be closed, so they may still get in somewhere. Their page under Team says where."}
		}
	}
	return what, l
}
