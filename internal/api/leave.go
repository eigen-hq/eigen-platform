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
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A leave on a set date (E-627): the admin says once when a person goes,
// and at that moment the platform does what removeUser does now, under the
// same lock and on the same path. The date is a note on the account, so it
// goes with the account and needs no store of its own.

// leaveFar is how far ahead a leave may be: a later one is a typo in the
// year.
const leaveFar = 2 * 366 * 24 * time.Hour

// leaveAction is the pass's entry in the action record, once when a leave
// is done and once when it did not go through.
const leaveAction = "leave"

type leaveView struct {
	At time.Time `json:"at"`
	// Mailbox is "stays", "goes" or "shared", then with Reader.
	Mailbox string `json:"mailbox"`
	Reader  string `json:"reader,omitempty"`
	By      string `json:"by"`
	// Failed is what did not work at the last try; the platform goes on
	// trying.
	Failed string `json:"failed,omitempty" said:"platform"`
}

func viewLeave(l *keycloak.Leave) *leaveView {
	if l == nil {
		return nil
	}
	return &leaveView{At: l.At.UTC(), Mailbox: l.Mailbox, Reader: l.Reader, By: l.By, Failed: l.Failed}
}

type leaveRequest struct {
	At      time.Time `json:"at"`
	Mailbox string    `json:"mailbox"`
	Reader  string    `json:"reader"`
}

type leaveProposal struct {
	Name string `json:"name"`
	leaveRequest
}

// setLeave sets or moves when a person's access closes by itself. For an
// agent it is a proposal: who loses their access a person decides, as with
// a removal (E-202).
func (s *Server) setLeave(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	var q leaveRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := notYourself(name, c, "set the leave of"); err != nil {
		return err
	}
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.appSaysGoodbye(ctx, c, name, &q); err != nil {
		return err
	}
	q.Mailbox = cmp.Or(q.Mailbox, keycloak.MailboxStays)
	u, reader, err := s.leaveFits(r, name, q)
	if err != nil {
		return err
	}
	if c.Role == RoleAgent {
		raw, err := json.Marshal(leaveProposal{Name: name, leaveRequest: q})
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "setLeave", raw, nil)
	}
	was := u.Leave
	u, err = s.Identity.SetLeave(ctx, name, &keycloak.Leave{At: q.At.UTC().Truncate(time.Second), Mailbox: q.Mailbox,
		Reader: q.Reader, ReaderID: reader.UID, By: c.Username, ByID: c.ID})
	if err != nil {
		return identityError(err)
	}
	detail, back := "leaves on "+q.At.UTC().Format(cell.Stamp), calling("cancelLeave", name, nil)
	if was != nil {
		detail += ", before on " + was.At.UTC().Format(cell.Stamp)
		back = leaveAsBefore(name, was)
	}
	did(ctx, back, "setLeave", "user/"+name)
	actionDetail(ctx, detail)
	writeJSON(w, http.StatusOK, viewUser(u))
	return nil
}

// leaveAsked tells whether request q says that somebody goes, the way body
// sets it. The name alone is none: it stands in any request about them, and
// what they made for themselves goes with them for good.
func (s *Server) leaveAsked(q request, body []byte) bool {
	var l leaveRequest
	if json.Unmarshal(body, &l) != nil {
		return false
	}
	said := spoken(q.Words + " " + q.Seen)
	ends := leaves.MatchString(said) || account.MatchString(said) && (closes.MatchString(said) || deletes.MatchString(said))
	if !ends || l.Mailbox == keycloak.MailboxGoes && !deletes.MatchString(said) {
		return false
	}
	// One within the day leaves nobody time to look at it.
	return l.At.After(s.now().Add(24*time.Hour)) || soon.MatchString(said) || mentions(said, strconv.Itoa(l.At.Day()))
}

// leaveTime checks when someone's access is to end.
func (s *Server) leaveTime(at time.Time) error {
	switch now := s.now(); {
	case at.IsZero():
		return errorf(http.StatusBadRequest, "The day is missing | The cell has to know when they leave. | Choose a day and a time. | raw: at, RFC 3339")
	case !at.After(now):
		return &Error{Status: http.StatusBadRequest, Code: "leave-past", Msg: "That time is over",
			Detail: at.UTC().Format(cell.Stamp) + " lies in the past.",
			Next:   []Step{{Text: "Choose a later time, or remove the person now.", Operation: "removeUser"}}}
	case at.After(now.Add(leaveFar)):
		return errorf(http.StatusBadRequest, "This is more than two years away | You chose %s. | Check the year.", at.UTC().Format(cell.Stamp))
	}
	return nil
}

// leaveFits checks a leave before it is set, so that what can be known
// today does not fail on the evening it runs. It gives the person and who
// reads their mailbox on, if anyone.
func (s *Server) leaveFits(r *http.Request, name string, q leaveRequest) (u, reader keycloak.User, err error) {
	ctx := r.Context()
	if err := s.mayChange(r, name); err != nil {
		return u, reader, err
	}
	if err := s.leaveTime(q.At); err != nil {
		return u, reader, err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return u, reader, identityError(err)
	}
	u, ok := userNamed(users, name)
	if !ok {
		return u, reader, errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
	}
	if u.Removed != nil {
		return u, reader, &Error{Status: http.StatusConflict, Code: "leave-removed", Msg: cmp.Or(u.Name, name) + " is removed already",
			Detail: "Their access is closed.", Next: []Step{{Text: "Bring them back first if they go later.", Operation: "unlockUser"}}}
	}
	switch q.Mailbox {
	case keycloak.MailboxStays, keycloak.MailboxGoes, keycloak.MailboxShared:
	default:
		return u, reader, errorf(http.StatusBadRequest, "What happens to the mailbox is not chosen | It can stay, go, or be read by a colleague. | Choose one. | raw: mailbox: stays, goes or shared")
	}
	if (q.Mailbox == keycloak.MailboxShared) != (q.Reader != "") {
		return u, reader, errorf(http.StatusBadRequest, "Who reads the mailbox does not fit | A colleague is needed only if the mailbox is shared. | Choose one, or let the mailbox stay or go. | raw: reader goes with mailbox shared")
	}
	if q.Mailbox == keycloak.MailboxStays {
		return u, reader, nil
	}
	mb, _, err := s.mailServer(ctx)
	if err != nil {
		return u, reader, err
	}
	if q.Mailbox == keycloak.MailboxShared {
		reader, err = s.mailReader(ctx, mb, users, name, q.Reader)
	}
	return u, reader, err
}

func userNamed(users []keycloak.User, name string) (keycloak.User, bool) {
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
	if i < 0 {
		return keycloak.User{}, false
	}
	return users[i], true
}

// mailReader is who reads the mailbox of name on: someone else who is here
// and can open a shared mailbox.
func (s *Server) mailReader(ctx context.Context, mb Mailboxes, users []keycloak.User, name, reader string) (keycloak.User, error) {
	u, ok := userNamed(users, reader)
	if !ok || u.UID == "" || reader == name {
		return u, errorf(http.StatusNotFound, "Nobody else here has this name | %q is not known, or it is you. | Pick someone from Team (listUsers)", reader)
	}
	if !u.Active {
		return u, &Error{Status: http.StatusConflict, Code: "reader-locked", Msg: cmp.Or(u.Name, reader) + " cannot sign in",
			Detail: "Nobody would read the mailbox.", Next: []Step{{Text: "Choose someone else to read it.", Operation: "setLeave"}}}
	}
	return u, s.maySeeShared(ctx, mb, u)
}

// cancelLeave takes the date off: the person stays. After their access
// closed it ends what the platform still tries to do with the mailbox.
func (s *Server) cancelLeave(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	if err := notYourself(name, c, "cancel the leave of"); err != nil {
		return err
	}
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.mayChange(r, name); err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	if _, err := s.Identity.SetLeave(ctx, name, nil); err != nil {
		return identityError(err)
	}
	if u, _ := userNamed(users, name); u.Leave != nil && u.Removed == nil {
		did(ctx, leaveAsBefore(name, u.Leave), "cancelLeave", "user/"+name)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// leaveAsBefore sets the day name was to leave on again.
func leaveAsBefore(name string, was *keycloak.Leave) *planOperation {
	body := map[string]any{"at": was.At.UTC(), "mailbox": cmp.Or(was.Mailbox, keycloak.MailboxStays)}
	if was.Reader != "" {
		body["reader"] = was.Reader
	}
	return calling("setLeave", name, body)
}

func leaveApproval(_ *Server, r *http.Request, values []byte) (*http.Request, error) {
	var q leaveProposal
	if err := json.Unmarshal(values, &q); err != nil {
		return nil, fmt.Errorf("proposed leave: %w", err)
	}
	return askedWith(r, "name", q.Name, q.leaveRequest)
}

func leaveDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var u userView
	if err := json.Unmarshal(answer, &u); err != nil {
		return "", err
	}
	if u.Leave == nil {
		return "", errors.New("the leave answered without its date")
	}
	return fmt.Sprintf("%s leaves on %s: the platform closes their access then", cmp.Or(u.Name, u.Username), u.Leave.At.Format(cell.Stamp)), nil
}

// runLeaves closes the access of everyone whose date has come. A cell that
// was off catches up with its first pass.
func (s *Server) runLeaves(ctx context.Context) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, u := range users {
		if s.leaveDue(u) {
			if err := s.runLeave(ctx, u.Username); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", u.Username, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Server) leaveDue(u keycloak.User) bool { return u.Leave != nil && !u.Leave.At.After(s.now()) }

// runLeave carries one leave out under lockMail. The note goes last: an API
// that ends halfway, or a step that fails, leaves it for the next pass, and
// every step is safe to repeat. The record is keyed by person and date, so
// the admins hear once that it is done and once that it is not.
func (s *Server) runLeave(ctx context.Context, name string) error {
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	// Again under the lock: it may be moved, cancelled or done by now.
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	u, ok := userNamed(users, name)
	if !ok || !s.leaveDue(u) {
		return nil
	}
	l := *u.Leave
	detail, failed := s.carryOutLeave(ctx, u, &l, users)
	outcome, key := store.Succeeded, fmt.Sprintf("leave/%s/%d/", u.UID, l.At.Unix())
	if failed != nil {
		outcome, detail = store.Failed, failed.String()
	}
	// The record first: the identity takes no note for a person it no longer
	// lets the platform manage, and the admins hear of that leave too.
	if s.Actions != nil {
		now := s.now().UTC()
		if _, err := s.Actions.RecordAction(ctx, store.Action{Key: key + outcome, ActorKind: store.ByOperator, Actor: operator, Action: leaveAction,
			Targets: []string{"user/" + name}, Detail: detail, Outcome: outcome, StartedAt: now, EndedAt: &now}); err != nil {
			return err
		}
	}
	if failed != nil {
		// The identity keeps 2048 characters of the note; the record has it all.
		short := strings.ToValidUTF8(detail[:min(len(detail), 600)], "")
		if l.Failed != short || l.Closed != u.Leave.Closed {
			l.Failed = short
			if _, err := s.Identity.SetLeave(ctx, name, &l); err != nil {
				return errors.Join(errors.New(detail), err)
			}
		}
		return errors.New(detail)
	}
	_, err = s.Identity.SetLeave(ctx, name, nil)
	return err
}

// carryOutLeave closes the access first, so nothing that fails after it
// keeps a door open, then sees to the person's own apps and mailbox. It
// says what it did, or what did not work.
func (s *Server) carryOutLeave(ctx context.Context, u keycloak.User, l *keycloak.Leave, users []keycloak.User) (string, *cell.Failure) {
	who := cmp.Or(u.Name, u.Username)
	done := "their access is closed"
	if !l.Closed {
		stays := &cell.Failure{What: who + " still has access", State: "Nothing is changed"}
		if err := s.Identity.CheckPerson(ctx, u.Username); err != nil {
			stays.Why, stays.Next = failureText(identityError(err)), "Remove them in the identity itself"
			return "", stays
		}
		// Whoever set the date was an admin then; they may be gone too.
		if slices.Contains(u.Groups, GroupAdmins) && !slices.ContainsFunc(users, func(o keycloak.User) bool {
			return o.Username != u.Username && o.Active && !o.Machine && slices.Contains(o.Groups, GroupAdmins)
		}) {
			stays.Why, stays.Next = "nobody else is an admin, and a cell without one cannot be run", "Make someone else an admin; the access then closes by itself"
			return "", stays
		}
		v, detail, err := s.closeAccess(ctx, u.Username, l.Mailbox == keycloak.MailboxGoes)
		if err != nil {
			stays.What, stays.State = "The access of "+who+" is not closed in full", ""
			stays.Why, stays.Next = failureText(err), "The platform tries again every minute"
			return "", stays
		}
		l.Closed, done = true, detail
		if v.MailRevoking {
			done += "; their mail passwords go once the mail server is back"
		}
	}
	// The removal is the decision of the admin who set the date.
	by := &Caller{Username: operator, Role: RoleAdmin}
	if a, ok := userNamed(users, l.By); ok && a.UID == l.ByID {
		by = &Caller{ID: a.UID, Username: a.Username, Role: RoleAdmin}
	}
	apps, _, appsErr := s.takeOwnApps(ctx, by, u.Username)
	var titles []string
	for _, a := range apps {
		titles = append(titles, a.Title)
	}
	if len(titles) > 0 {
		done += "; their own apps go: " + strings.Join(titles, ", ")
	}
	if appsErr != nil {
		return "", &cell.Failure{What: "The own apps of " + who + " are not removed", Why: failureText(appsErr), State: "Their access is closed", Next: "The platform tries again every minute"}
	}
	if l.Mailbox == keycloak.MailboxShared {
		says, err := s.handOverMail(ctx, u, l, users)
		if err != nil {
			return "", &cell.Failure{What: "The mailbox of " + who + " is not handed over", Why: failureText(err), State: "Their access is closed and no mail is lost",
				Next: "The platform tries again every minute; you can also choose who reads it on Mail"}
		}
		done += "; " + says
	}
	return done, nil
}

// handOverMail makes the mailbox a shared one that reader reads. The reader
// is checked first: until someone can read it, it stays as it is.
func (s *Server) handOverMail(ctx context.Context, u keycloak.User, l *keycloak.Leave, users []keycloak.User) (string, error) {
	mb, _, err := s.mailServer(ctx)
	if err != nil {
		return "", err
	}
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return "", err
	}
	people, shared := records[u.Username]
	if len(people) > 0 {
		return "their mailbox is shared", nil // by an admin meanwhile, or the last try
	}
	if !shared {
		boxes, err := mb.List(ctx)
		if err != nil {
			return "", mailboxError(err)
		}
		if !slices.ContainsFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == u.Username }) {
			if m, err := s.sharedUnnoted(ctx, mb, u.Username); err != nil {
				return "", err
			} else if m == nil {
				return "they had no mailbox to hand over", nil
			}
		}
	}
	to, err := s.mailReader(ctx, mb, users, u.Username, l.Reader)
	if err != nil {
		return "", err
	}
	if to.UID != l.ReaderID {
		return "", errorf(http.StatusConflict, "The person this was meant for is gone | %s left, and someone else is called %s now. | Choose who should read it.", l.Reader, l.Reader)
	}
	if !shared {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		if err := s.share(ctx, mb, u.Username, u.Name); err != nil {
			return "", err
		}
	}
	people = maps.Clone(people)
	if people == nil {
		people = map[string]string{}
	}
	people[to.UID] = sharedReads
	if err := s.writeShared(ctx, u.Username, people); err != nil {
		return "", err
	}
	// The record counts; the mail server has it within a minute.
	s.syncSharedNow(ctx)
	return cmp.Or(to.Name, to.Username) + " reads their mailbox", nil
}
