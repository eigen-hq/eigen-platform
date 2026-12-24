package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// What drives a move (E-960, switchover.go): every step it can take by
// itself, one after the other, again after a while where one fails. It runs
// on one pod at a time and writes each result at once, so another pod goes
// on where this one ends.

const (
	// switchAgain is how long what failed waits, and what is looked at now
	// and then: DNS, the app for files.
	switchAgain = time.Minute
	// readyEvery is how often Google is asked whether the key is allowed.
	readyEvery = 10 * time.Second
	// lastPass is how long the switch waits for what is new in the old
	// place at most, tellFor how long it tries to send an invite.
	lastPass, tellFor = 30 * time.Minute, 15 * time.Minute
	// lastTry is how long what fails on that day is tried again.
	lastTry = 12 * time.Minute
)

// KeepSwitchover drives a move while there is one.
func (s *Server) KeepSwitchover(ctx context.Context, every time.Duration) {
	for {
		if err := s.driveSwitch(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, errSwitchGone) {
			s.log().Warn("the move from the old provider waits", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (s *Server) driveSwitch(ctx context.Context) error {
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	s.switching.want(v)
	if !v.runs() {
		return nil
	}
	unlock, free, err := s.tryLock(ctx, lockSwitching)
	if err != nil || !free {
		return err
	}
	defer unlock()
	if v, err = s.lastSwitch(ctx); err != nil || !v.runs() {
		return err
	}
	switch v.Stage {
	case switchConnect:
		return s.driveConnect(ctx, v)
	case switchLook:
		return s.driveLook(ctx, v)
	case switchCopy:
		return s.driveCopy(ctx, v)
	case switchDay:
		return s.driveDay(ctx, v)
	case switchTrail:
		return s.driveTrail(ctx, v)
	}
	return nil
}

// soon tells whether what is named was not looked at within d on this pod.
func (s *Server) soon(what string, d time.Duration) bool {
	s.switching.mu.Lock()
	defer s.switching.mu.Unlock()
	if s.now().Sub(s.switching.looked[what]) < d {
		return false
	}
	if s.switching.looked == nil {
		s.switching.looked = map[string]time.Time{}
	}
	s.switching.looked[what] = s.now()
	return true
}

// trouble notes what stands in the way of the move, nil that nothing does.
func (s *Server) switchTrouble(ctx context.Context, v *switchRun, err error) error {
	t := failedAs(err)
	if t == nil && v.Trouble == nil || t != nil && v.Trouble != nil && t.Error == v.Trouble.Error && t.Raw == v.Trouble.Raw {
		return nil
	}
	_, err = s.alterSwitch(ctx, v.ID, func(v *switchRun) error { v.Trouble = t; return nil })
	return err
}

// driveConnect waits until the admin let the cell in.
func (s *Server) driveConnect(ctx context.Context, v *switchRun) error {
	open := s.now().Sub(v.Started) < connectFor
	switch {
	case v.Code != nil && open:
		if !s.soon("code", max(v.Code.Every, 5*time.Second)) {
			return nil
		}
		token, err := s.provider().MicrosoftSignedIn(ctx, v.Code.Device)
		switch switchover.KindOf(err) {
		case switchover.Pending:
			return nil
		case switchover.Expired:
			// It lasts for fifteen minutes only: a new one, on the page at once.
			code, err := s.provider().MicrosoftCode(ctx)
			if err != nil {
				return s.switchTrouble(ctx, v, providerSaid(v.Provider, err))
			}
			_, err = s.alterSwitch(ctx, v.ID, func(v *switchRun) error { v.Code = &code; return nil })
			return err
		}
		if err == nil {
			err = s.registerMicrosoft(ctx, v, token)
			if err == nil {
				return nil
			}
		} else {
			err = providerSaid(v.Provider, err)
		}
		// This code is used up; the admin gets another with one click.
		_, serr := s.alterSwitch(ctx, v.ID, func(v *switchRun) error { v.Code, v.Trouble = nil, failedAs(err); return nil })
		return serr
	case v.Allow != "":
		if !s.soon("allow", readyEvery) {
			return nil
		}
		a, err := s.access(ctx)
		if err != nil {
			return err
		}
		err = s.provider().GoogleReady(ctx, a)
		switch switchover.KindOf(err) {
		case switchover.NotAllowed:
			return s.switchTrouble(ctx, v, nil) // the page asks for it anyway
		case "":
			if err != nil {
				return err
			}
			return s.lookSoon(ctx, v.ID)
		}
		return s.switchTrouble(ctx, v, providerSaid(v.Provider, err))
	case !open && (v.Code != nil || v.Link != "" || v.Pass != ""):
		_, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
			v.Code, v.Link, v.Verifier, v.Pass = nil, "", "", ""
			v.Trouble = failedAs(errorf(http.StatusConflict, "This way in has closed | Nobody came through it for two hours. | Start again (startSwitchover)"))
			return nil
		})
		return err
	}
	return nil
}

// driveLook reads who and what is at the provider and recommends who comes
// along.
func (s *Server) driveLook(ctx context.Context, v *switchRun) error {
	if v.Trouble != nil && !s.soon("look", switchAgain) {
		return nil
	}
	a, err := s.access(ctx)
	if err != nil {
		return s.switchTrouble(ctx, v, err)
	}
	long, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	d, err := s.provider().Look(long, a)
	if err != nil {
		s.soon("look", 0)
		return s.switchTrouble(ctx, v, providerSaid(v.Provider, err))
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	mail := o != nil && s.Mailboxes != nil
	_, err = s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		v.found(d, mail)
		v.Stage, v.Trouble = switchChoose, nil
		return nil
	})
	return err
}

// found takes what the provider has into the move, with who comes along as
// the platform recommends it: everyone who works there, everything they
// share. Who can no longer sign in there has left the company.
func (v *switchRun) found(d *switchover.Directory, mail bool) {
	v.Company, v.Domains, v.Rooms, v.People, v.Teams, v.Elsewhere = d.Company, d.Domains, d.Rooms, nil, nil, nil
	at := map[string]int{}
	for _, a := range d.Accounts {
		_, dom, _ := strings.Cut(strings.ToLower(a.Address), "@")
		at[dom]++
	}
	// The domain most people are at is the company's.
	v.Domain = ""
	for _, dom := range slices.Sorted(maps.Keys(at)) {
		if at[dom] > at[v.Domain] && !strings.HasSuffix(dom, ".onmicrosoft.com") || v.Domain == "" {
			v.Domain = dom
		}
	}
	elsewhere := func(address string) {
		if _, dom, _ := strings.Cut(address, "@"); !strings.EqualFold(dom, v.Domain) && !strings.HasSuffix(strings.ToLower(dom), ".onmicrosoft.com") {
			v.Elsewhere = append(v.Elsewhere, address)
		}
	}
	taken := map[string]bool{}
	for _, a := range d.Accounts {
		p := switchPerson{Account: a}
		if !mail {
			p.NoMail = true
		}
		switch a.Kind {
		case switchover.Person:
			p.Take = !a.Locked && (!p.NoMail || a.FileBytes > 0 || a.Drive != "")
		default:
			p.Take = mail
		}
		if p.Take {
			taken[strings.ToLower(a.Address)] = true
			for _, x := range append([]string{a.Address}, a.Aliases...) {
				elsewhere(x)
			}
		}
		v.People = append(v.People, p)
	}
	for _, t := range d.Drives {
		v.Teams = append(v.Teams, switchTeam{Drive: t, Take: len(t.Members) == 0 || slices.ContainsFunc(t.Members, func(m string) bool { return taken[strings.ToLower(m)] })})
	}
}

// person is the one at address, nil for none.
func (v *switchRun) person(address string) *switchPerson {
	i := slices.IndexFunc(v.People, func(p switchPerson) bool { return strings.EqualFold(p.Address, address) })
	if i < 0 {
		return nil
	}
	return &v.People[i]
}

// notePerson writes what became of one address.
func (s *Server) notePerson(ctx context.Context, v *switchRun, address string, change func(p *switchPerson)) error {
	n, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		if p := v.person(address); p != nil {
			change(p)
		}
		return nil
	})
	if err == nil {
		*v = *n
	}
	return err
}

// driveCopy makes accounts and mailboxes, readies the app for files, and
// tells when everything is here.
func (s *Server) driveCopy(ctx context.Context, v *switchRun) error {
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if s.Mailboxes == nil {
		o = nil
	}
	if err := s.makePeople(ctx, v, o); err != nil {
		return err
	}
	if err := s.readyFiles(ctx, v); err != nil {
		return err
	}
	if err := s.lookDomain(ctx, v, o); err != nil {
		return err
	}
	if v.Here == nil && v.all(func(p *switchover.Part) bool { return p.At != nil && p.State != switchover.Waiting }) && !v.filesWait() {
		if _, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
			now := s.now().UTC()
			v.Here = &now
			return nil
		}); err != nil {
			return err
		}
	}
	return s.shareTeams(ctx, v)
}

// all tells whether every part of everything that comes along is there and
// passes ok.
func (v *switchRun) all(ok func(p *switchover.Part) bool) bool {
	for i := range v.People {
		p := &v.People[i]
		if !p.Take {
			continue
		}
		if !p.Ready {
			return false
		}
		if v.mails(p) && (p.Progress.Mail == nil || !ok(p.Progress.Mail)) ||
			v.files(p) && (p.Progress.Files == nil || !ok(p.Progress.Files)) {
			return false
		}
	}
	for i := range v.Teams {
		t := &v.Teams[i]
		if t.Take && v.App != "" && t.Keeper != "" && (t.Files == nil || !ok(t.Files)) {
			return false
		}
	}
	return true
}

// mails and files tell what of p's comes along.
func (v *switchRun) mails(p *switchPerson) bool {
	return !p.NoMail && p.Kind != switchover.Group
}

func (v *switchRun) files(p *switchPerson) bool {
	return v.App != "" && !p.Barred && p.Kind == switchover.Person && (p.Drive != "" || v.Provider == switchover.Google && p.FileBytes > 0)
}

// makePeople makes the accounts, mailboxes and shared mailboxes that are not
// there yet: people first, since what they share names them.
func (s *Server) makePeople(ctx context.Context, v *switchRun, o *ownMail) error {
	due := func(p *switchPerson) bool {
		return p.Take && !p.Ready && (p.Tried == nil || s.now().Sub(*p.Tried) > switchAgain)
	}
	if !slices.ContainsFunc(v.People, func(p switchPerson) bool { return due(&p) }) {
		return nil
	}
	if o != nil {
		// A little at a time: the page shows what is so now, not what stood
		// in the way before the mail server was asked to start.
		soon, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.mailRuns(soon)
		cancel()
		var starts *Error
		if errors.As(err, &starts) && starts.Code == codeMailStarts && s.MailStarting(ctx) {
			return s.switchTrouble(ctx, v, nil)
		}
		if err != nil {
			return s.switchTrouble(ctx, v, err)
		}
	}
	if err := s.switchTrouble(ctx, v, nil); err != nil {
		return err
	}
	made := false
	for _, shared := range []bool{false, true} {
		for i := range v.People {
			p := v.People[i]
			if !due(&p) || (p.Kind != switchover.Person) != shared || ctx.Err() != nil {
				continue
			}
			do := s.makePerson
			if shared {
				do = s.makeShared
			}
			err := do(ctx, v, p, o)
			if errors.Is(err, errSwitchGone) {
				return err
			}
			now := s.now().UTC()
			if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Ready, p.Trouble, p.Tried = err == nil, failedAs(err), &now }); err != nil {
				return err
			}
			made = made || err == nil
		}
	}
	if made && o != nil {
		if err := s.shareAgain(ctx, v); err != nil {
			return err
		}
		s.syncMailboxes(ctx)
		s.syncSharedNow(ctx)
	}
	return ctx.Err()
}

// makePerson gives p an account and a mailbox, or finds the one they have.
func (s *Server) makePerson(ctx context.Context, v *switchRun, p switchPerson, o *ownMail) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	u, have := theirs(users, &p)
	switch {
	case have && u.Removed != nil:
		return errorf(http.StatusConflict, "%s was removed here before | The account waits to be deleted, and the address belongs to it until then. | Restore it or delete it for good under Team (listUsers)", u.Username)
	case have && !u.Active:
		return errorf(http.StatusConflict, "%s is locked here | Nobody can sign in with the account. | Unlock it under Team (unlockUser)", u.Username)
	case !have:
		name := p.Username
		if name == "" {
			name = usernameFor(p.Address, append(users, s.namesTaken(ctx, o)...))
		}
		// Written before the account is there: whoever goes on after a crash
		// knows that it is the move's own.
		password, err := s.firstPassword(ctx, p.Address)
		if err != nil {
			return err
		}
		if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Username, p.Made = name, true }); err != nil {
			return err
		}
		if err := s.asOperator(ctx, "createUser", "user/"+name, "Moves over from "+v.title()+", asked for by "+v.By, func() error {
			err := s.nameFree(ctx, name, p.Address)
			if err == nil {
				u, err = s.Identity.CreateUser(ctx, keycloak.User{Username: name, Name: cmp.Or(strings.TrimSpace(p.Name), name), Email: strings.ToLower(p.Address)}, password)
			}
			return err
		}); err != nil {
			return identityError(err)
		}
	case !p.Made && s.neverCame(u):
		// Invited and not here yet, or from a move that was stopped: as good
		// as new, so their files need not wait for them either.
		password, err := s.firstPassword(ctx, p.Address)
		if err != nil {
			return err
		}
		if err := s.asOperator(ctx, "createUser", "user/"+u.Username, "Moves over from "+v.title()+", asked for by "+v.By, func() error {
			return s.Identity.SwitchPassword(ctx, u.Username, password)
		}); err != nil {
			return identityError(err)
		}
		if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Made = true }); err != nil {
			return err
		}
	}
	if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Username, p.UID = u.Username, u.UID }); err != nil {
		return err
	}
	if o == nil || p.NoMail {
		return nil
	}
	if !mailboxName.MatchString(u.Username) || slices.Contains(stalwart.Reserved, u.Username) {
		return errorf(http.StatusConflict, "%s cannot have a mailbox under this name | The mail server does not take %s as an address. | Leave them out here and make them a new account under Team (createUser)", cmp.Or(u.Name, u.Username), u.Username)
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return mailboxError(err)
	}
	if i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == u.Username }); i < 0 {
		if err := s.asOperator(ctx, "createMailbox", "mailbox/"+u.Username, "Moves over from "+v.title()+", asked for by "+v.By, func() error {
			_, err := s.newMailbox(ctx, u.Username, u)
			return err
		}); err != nil {
			return err
		}
	} else if owners, err := s.mailboxOwners(ctx); err != nil {
		return err
	} else if _, mine := owner([]keycloak.User{u}, owners, boxes[i]); !mine {
		return errorf(http.StatusConflict, "Somebody else's mail lies under this name | The mailbox %s was made for an earlier person. | Share it with a team or delete it under Mail, then they get their own (shareMailbox)", u.Username)
	}
	return s.giveAliases(ctx, v, u.Username, &p, append(users, u))
}

// neverCame tells whether nobody ever signed in with u, as far back as the
// identity remembers.
func (s *Server) neverCame(u keycloak.User) bool {
	return !u.Superuser && u.LastLogin == nil && s.now().Sub(u.Joined) < 100*24*time.Hour
}

// theirs is the account p has here already.
func theirs(users []keycloak.User, p *switchPerson) (keycloak.User, bool) {
	if p.Username != "" && p.Made {
		// Made by this move, or about to be.
		i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == p.Username && strings.EqualFold(u.Email, p.Address) })
		if i >= 0 {
			return users[i], true
		}
	}
	for _, a := range append([]string{p.Address}, p.Aliases...) {
		if u, ok := byEmail(users, a); ok && !u.Machine {
			return u, true
		}
	}
	// Somebody who signed up here with another address: the same name and
	// the username their address would give.
	local, _, _ := strings.Cut(strings.ToLower(p.Address), "@")
	i := slices.IndexFunc(users, func(u keycloak.User) bool {
		return !u.Machine && !u.Superuser && u.Username == local && strings.EqualFold(strings.TrimSpace(u.Name), strings.TrimSpace(p.Name))
	})
	if i < 0 {
		return keycloak.User{}, false
	}
	return users[i], true
}

// namesTaken are the names no new person may get, as people for usernameFor:
// the mail server's own, shared mailboxes and mailboxes left behind.
func (s *Server) namesTaken(ctx context.Context, o *ownMail) []keycloak.User {
	names := slices.Clone(stalwart.Reserved)
	if o != nil {
		if boxes, err := s.Mailboxes.List(ctx); err == nil {
			for _, m := range boxes {
				names = append(names, m.Name)
			}
		}
		if shared, err := s.Mailboxes.ListShared(ctx); err == nil {
			for _, m := range shared {
				names = append(names, m.Name)
			}
		}
	}
	out := make([]keycloak.User, len(names))
	for i, n := range names {
		out[i].Username = n
	}
	return out
}

// firstPassword is the password a move gives the account for address: kept
// until the move ends, so that the platform signs in as them for their
// files, and never shown to anyone.
func (s *Server) firstPassword(ctx context.Context, address string) (string, error) {
	data, err := s.switchSecret(ctx)
	if err != nil {
		return "", err
	}
	all := map[string]string{}
	if raw := data[switchPasswords]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &all); err != nil {
			return "", err
		}
	}
	if p := all[strings.ToLower(address)]; p != "" {
		return p, nil
	}
	p := rand.Text()
	all[strings.ToLower(address)] = p
	raw, err := json.Marshal(all)
	if err != nil {
		return "", err
	}
	return p, s.upsertSecret(ctx, cell.SystemNamespace, cell.Switchover, map[string][]byte{switchPasswords: raw})
}

// giveAliases lets mail to every address p had reach the mailbox name, but
// for what somebody else is called here.
func (s *Server) giveAliases(ctx context.Context, v *switchRun, name string, p *switchPerson, users []keycloak.User) error {
	var want []string
	for _, a := range append([]string{p.Address}, p.Aliases...) {
		l, dom, _ := strings.Cut(strings.ToLower(a), "@")
		if !strings.EqualFold(dom, v.Domain) || l == name || slices.Contains(want, l) || !mailboxName.MatchString(l) || slices.Contains(stalwart.Reserved, l) ||
			slices.ContainsFunc(users, func(u keycloak.User) bool { return u.Username == l }) ||
			slices.ContainsFunc(v.People, func(x switchPerson) bool {
				return x.Take && !strings.EqualFold(x.Address, p.Address) && strings.EqualFold(x.Address, l+"@"+dom)
			}) {
			continue
		}
		want = append(want, l)
	}
	if len(want) == 0 {
		return nil
	}
	if err := s.Mailboxes.AddAliases(ctx, name, want); err != nil {
		return mailboxError(err)
	}
	return nil
}

// makeShared makes the shared mailbox a shared mailbox or a mailing list
// becomes.
func (s *Server) makeShared(ctx context.Context, v *switchRun, p switchPerson, o *ownMail) error {
	if o == nil {
		return nil
	}
	name, _, _ := strings.Cut(strings.ToLower(p.Address), "@")
	have, err := s.Mailboxes.ListShared(ctx)
	if err != nil {
		return mailboxError(err)
	}
	if !slices.ContainsFunc(have, func(m stalwart.Shared) bool { return m.Name == name }) {
		if err := s.sharedName(ctx, name, o.domain); err != nil {
			return err
		}
		title := strings.TrimSpace(p.Name)
		if title == "" {
			title = name
		}
		if err := s.asOperator(ctx, "createSharedMailbox", "mailbox/"+name, "Moves over from "+v.title()+", asked for by "+v.By, func() error {
			_, err := s.Mailboxes.CreateShared(ctx, name, string([]rune(title)[:min(len([]rune(title)), 60)]))
			if err == nil {
				err = s.writeShared(ctx, name, map[string]string{})
			}
			return err
		}); err != nil {
			return mailboxError(err)
		}
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Username, p.Made = name, true }); err != nil {
		return err
	}
	return s.giveAliases(ctx, v, name, &p, users)
}

// shareAgain gives the people of each mailing list its mailbox, as far as
// they are here by now. Who was taken out here since is not put back: only
// new ones are added.
func (s *Server) shareAgain(ctx context.Context, v *switchRun) error {
	records, err := s.sharedRecords(ctx)
	if err != nil {
		return err
	}
	for i := range v.People {
		g := v.People[i]
		if !g.Take || !g.Ready || g.Kind == switchover.Person || len(g.Members) == 0 {
			continue
		}
		people, add := maps.Clone(records[g.Username]), []string{}
		if people == nil {
			people = map[string]string{}
		}
		for _, m := range g.Members {
			if p := v.person(m); p != nil && p.UID != "" && p.Ready && !slices.Contains(g.Given, p.UID) {
				people[p.UID] = sharedSends
				add = append(add, p.UID)
			}
		}
		if len(add) == 0 {
			continue
		}
		if err := s.writeShared(ctx, g.Username, people); err != nil {
			return err
		}
		if err := s.notePerson(ctx, v, g.Address, func(p *switchPerson) { p.Given = append(p.Given, add...) }); err != nil {
			return err
		}
	}
	return nil
}

// lookDomain looks up the DNS records of the company's domain now and then,
// and notes when its mail starts to come here.
func (s *Server) lookDomain(ctx context.Context, v *switchRun, o *ownMail) error {
	if o == nil || v.Domain == "" || !hasMail(v) || v.Looked != nil && s.now().Sub(*v.Looked) < switchAgain {
		return nil
	}
	lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	dns, err := s.publicDNS(lookup)
	if err != nil {
		return err
	}
	rs := o.on(v.Domain).records(lookup, dns)
	n, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		now := s.now().UTC()
		v.Records, v.Looked = rs, &now
		if v.Arrives == nil && v.Stage == switchTrail && slices.ContainsFunc(rs, func(r dnsRecord) bool { return r.Type == "MX" && r.Set }) {
			v.Arrives = &now
		}
		return nil
	})
	if err == nil {
		*v = *n
	}
	return err
}

// readyFiles finds the app that keeps files, gives it the room for them, and
// each team's files somebody who keeps them.
func (s *Server) readyFiles(ctx context.Context, v *switchRun) error {
	if !s.soon("files", switchAgain) {
		return nil
	}
	app, dav, err := s.filesApp(ctx)
	if err != nil {
		return err
	}
	name := ""
	if app != nil {
		name = app.Name
	}
	barred := map[string]bool{}
	if app != nil {
		for i := range v.People {
			if p := &v.People[i]; p.Take && p.Ready && p.Kind == switchover.Person {
				ok, err := s.mayUse(ctx, p.Username, app)
				if err != nil {
					return err
				}
				barred[p.Address] = !ok
			}
		}
	}
	n, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		if v.App != name {
			v.App, v.Files, v.Grows, v.Here = name, 0, "", nil
		}
		for i := range v.People {
			v.People[i].Barred = barred[v.People[i].Address]
		}
		for i := range v.Teams {
			if t := &v.Teams[i]; t.Keeper == "" {
				t.Keeper = v.keeper(t)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	*v = *n
	if app == nil || dav.Volume == "" {
		return nil
	}
	return s.growFiles(ctx, v, app, dav)
}

// keeper is who keeps the files of t: a member whose account the move made,
// else the one who started it. "" while the members have no account yet.
func (v *switchRun) keeper(t *switchTeam) string {
	wait := false
	for _, m := range t.Members {
		p := v.person(m)
		switch {
		case p == nil || !p.Take || p.Kind != switchover.Person || p.Barred:
		case !p.Ready:
			wait = wait || p.Trouble == nil
		case p.Made:
			return p.Username
		}
	}
	if wait {
		return ""
	}
	return v.By
}

// growFiles makes the volume of the app for files large enough for what
// comes: the yes to the copy is the yes to this too.
func (s *Server) growFiles(ctx context.Context, v *switchRun, app *cellv1.App, dav *davApp) error {
	i := slices.IndexFunc(app.Spec.Needs.Volumes, func(x cellv1.Volume) bool { return x.Name == dav.Volume })
	if i < 0 || app.Status.Data == nil {
		return nil // nothing here has a size that can change
	}
	have := app.Spec.Needs.Volumes[i].Size.Value()
	if v.Grows != "" {
		if have >= v.Files {
			_, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error { v.Grows, v.Trouble = "", nil; return nil })
			return err
		}
		cr, err := s.change(ctx, v.Grows)
		if err != nil {
			return err
		}
		if p := cr.Status.Phase; p.Ended() && p != cellv1.RunSucceeded {
			return s.switchTrouble(ctx, v, errorf(http.StatusConflict, "%s got no more room | The files wait until it has %s. Mail goes on. | Give it the room on its page (updateApp) | raw: change %s: %s", titleOf(app), health.Bytes(v.Files), cr.Name, cr.Status.Message))
		}
		return nil
	}
	if v.Files != 0 {
		return nil
	}
	const step = int64(1) << 30
	want := have + (v.fileRoom()+step-1)/step*step
	if v.fileRoom() < have/4 {
		want = have
	}
	change := ""
	if want > have {
		vols := slices.Clone(app.Spec.Needs.Volumes)
		vols[i].Size = *resource.NewQuantity(want, resource.BinarySI)
		patch, err := json.Marshal(map[string]any{"needs": map[string]any{"volumes": vols}})
		if err != nil {
			return err
		}
		c := &Caller{ID: v.ByID, Username: v.By, Role: RoleAdmin}
		cr, err := s.newChange(ctx, c, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Risk: "low", Patch: &apiextensionsv1.JSON{Raw: patch},
			Reason: "Room for the files that come over from " + v.title()})
		if err != nil {
			return s.switchTrouble(ctx, v, err)
		}
		if err := s.approveAs(ctx, c, cr.Name); err != nil {
			return err
		}
		change = cr.Name
	}
	_, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error { v.Files, v.Grows = want, change; return nil })
	return err
}

// filesWait tells whether the app for files still gets its room.
func (v *switchRun) filesWait() bool { return v.App != "" && v.Grows != "" }

// driveDay switches: once the last of it came over, everyone gets their
// invite in the mailbox they still read, and the company's addresses move
// here.
func (s *Server) driveDay(ctx context.Context, v *switchRun) error {
	late := s.now().Sub(*v.Asked)
	if late < lastPass && !v.all(func(p *switchover.Part) bool {
		// What failed is tried a second time before the switch goes on
		// without it.
		return p.Round >= v.Round && (p.State == switchover.Done || p.State == switchover.Failed && late > lastTry)
	}) {
		return nil
	}
	if err := s.shareTeams(ctx, v); err != nil {
		return err
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return identityError(err)
	}
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	waits := false
	for i := range v.People {
		p := v.People[i]
		if !p.Take || !p.Made || !p.Ready || p.Kind != switchover.Person || p.Invited != nil || p.NoInvite {
			continue
		}
		if slices.ContainsFunc(users, func(u keycloak.User) bool { return u.UID == p.UID && u.LastLogin != nil }) {
			// They found their way here before the day.
			if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) { p.Made = false }); err != nil {
				return err
			}
			continue
		}
		var said error
		if m == nil || o.holds(p.Address) {
			said = errors.New("the cell sends no mail there")
		} else {
			said = s.asOperator(ctx, "inviteUser", "user/"+p.Username, "Works here from now on", func() error {
				_, err := s.invite(keycloak.WithInviter(ctx, v.By, cmp.Or(company, v.Company)), p.Username, inviteValid)
				return err
			})
			if said != nil && late < tellFor {
				waits = true
				continue
			}
		}
		now := s.now().UTC()
		if err := s.notePerson(ctx, v, p.Address, func(p *switchPerson) {
			if p.NoInvite = said != nil; !p.NoInvite {
				p.Invited = &now
			}
		}); err != nil {
			return err
		}
	}
	if waits {
		return nil
	}
	if o != nil && s.Mailboxes != nil && hasMail(v) && v.Domain != o.domain {
		if err := s.asOperator(ctx, "setMailDomain", "mail", "Mail of "+v.Domain+" lives here now", func() error { return s.moveMailDomain(ctx, o, v.Domain) }); err != nil {
			return s.switchTrouble(ctx, v, err)
		}
	}
	_, err = s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		now := s.now().UTC()
		v.Stage, v.Switched, v.Trouble, v.Looked = switchTrail, &now, nil, nil
		if !hasMail(v) {
			v.Arrives = &now
		}
		return nil
	})
	return err
}

// driveTrail ends the move by itself once late mail has stopped mattering.
func (s *Server) driveTrail(ctx context.Context, v *switchRun) error {
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if err := s.lookDomain(ctx, v, o); err != nil {
		return err
	}
	if err := s.shareTeams(ctx, v); err != nil {
		return err
	}
	if v.ends(s.now()) {
		return s.asOperator(ctx, "finishSwitchover", "switchover", "The move is done: the access at "+v.title()+" is removed", func() error { return s.endSwitch(ctx, v, false) })
	}
	return nil
}

// ends tells whether the time after the switch is over. Without mail there
// is nothing to wait for.
func (v *switchRun) ends(now time.Time) bool {
	return !hasMail(v) || v.Arrives != nil && now.Sub(*v.Arrives) > trailFor || now.Sub(*v.Switched) > trailMost
}

// switchRoomView is whether what comes along fits on the server.
type switchRoomView struct {
	Needs int64 `json:"needs"`
	Free  int64 `json:"free"`
	Fits  bool  `json:"fits"`
}

// switchRoom judges the disk; nil where nobody measures it. The mail is
// there twice while it comes: as the mover read it, and in the mailboxes.
func (s *Server) switchRoom(ctx context.Context, v *switchRun) (*switchRoomView, error) {
	disks, ok, err := health.Disks(ctx, s.Kube)
	if err != nil || !ok {
		return nil, err
	}
	var free, most int64
	for _, d := range disks {
		free += d.Room()
		most = max(most, d.Room())
	}
	needs := 2*v.mailRoom() + v.fileRoom()
	return &switchRoomView{Needs: needs, Free: free, Fits: needs <= free && v.fileRoom() <= most && v.mailRoom() <= most}, nil
}

func sameKey(want, got string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
