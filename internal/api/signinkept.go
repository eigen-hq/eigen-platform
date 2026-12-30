package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What the platform itself set about signing in (E-1783): the sign-in rules
// and who is an admin. It is noted before the identity hears of it. What the
// identity holds and nobody noted was made past the platform, in the
// identity's own admin console or with the platform's own key, and the admins
// hear of it once, with since when. The identity's own events cannot tell the
// two apart: what somebody does with the platform's key looks there like the
// platform.

const (
	// Neither name begins like one that ends by itself (PruneShared).
	policyKept = "kept/sign-in-rules"
	adminsKept = "kept/admins"
	// settles is how long a noted admin may take to be one in the identity.
	settles = 10 * time.Minute
	// clocksDiffer is how far the clocks of two machines may be apart.
	clocksDiffer = time.Minute
)

// keptPolicy is the sign-in rules as they were set last.
type keptPolicy struct {
	keycloak.LoginPolicy
	At time.Time `json:"at"`
	// Cell is whose rules they are: a lost cell's database says nothing of the
	// one it is restored into.
	Cell string `json:"cell"`
	// Changed is what the identity was found to hold instead, once the admins
	// are told of it.
	Changed *foundPolicy `json:"changed,omitempty"`
}

// foundPolicy is a change of the rules nobody made through the platform.
type foundPolicy struct {
	keycloak.LoginPolicy
	At time.Time `json:"at"`
	By string    `json:"by"`
}

// keptAdmins is who the platform knows as an admin, with since when.
type keptAdmins struct {
	Cell string `json:"cell"`
	// Looked: who was one before anybody noted it is among them.
	Looked bool                 `json:"looked"`
	Names  map[string]time.Time `json:"names"`
}

// noting is the identity as the platform changes it: it notes what it sets.
type noting struct {
	Identity
	s *Server
}

// Noting is i for the platform's own use.
func (s *Server) Noting(i Identity) Identity { return noting{i, s} }

func (n noting) SetLoginPolicy(ctx context.Context, p keycloak.LoginPolicy) (keycloak.LoginPolicy, error) {
	id, err := n.s.cellID(ctx)
	if err != nil {
		return keycloak.LoginPolicy{}, err
	}
	note := keptPolicy{LoginPolicy: p, At: n.s.now().UTC(), Cell: id}
	var before *keptPolicy
	if err := n.s.changePolicy(ctx, func(there *keptPolicy) *keptPolicy {
		before = there
		return &note
	}); err != nil {
		return keycloak.LoginPolicy{}, err
	}
	now, err := n.Identity.SetLoginPolicy(ctx, p)
	if err != nil {
		// Some of it may be set, and whoever asked knows that it failed: the
		// next look starts from what is there. What the admins were told of and
		// could not turn back stays told.
		err = errors.Join(err, n.s.changePolicy(context.WithoutCancel(ctx), func(there *keptPolicy) *keptPolicy {
			switch {
			case there == nil || !there.At.Equal(note.At):
				return there // set again meanwhile
			case before != nil && before.Cell == id && before.Changed != nil:
				return before
			}
			return nil
		}))
		return now, err
	}
	n.s.policyRead.Store(&readPolicy{now, n.s.now()})
	return now, nil
}

func (n noting) CreateUser(ctx context.Context, u keycloak.User, password string) (keycloak.User, error) {
	if slices.ContainsFunc(u.Groups, adminGroup) {
		if err := n.s.NoteAdmins(ctx, u.Username); err != nil {
			return keycloak.User{}, err
		}
	}
	return n.Identity.CreateUser(ctx, u, password)
}

func (n noting) ChangeGroupMembers(ctx context.Context, group string, add, remove []string) (keycloak.Group, error) {
	if adminGroup(group) && len(add) > 0 {
		if err := n.s.NoteAdmins(ctx, add...); err != nil {
			return keycloak.Group{}, err
		}
	}
	return n.Identity.ChangeGroupMembers(ctx, group, add, remove)
}

// changePolicy changes the note of the rules, nil for none, in one go.
func (s *Server) changePolicy(ctx context.Context, change func(*keptPolicy) *keptPolicy) error {
	return s.shared().ChangeState(ctx, policyKept, func(raw []byte) ([]byte, error) {
		var there *keptPolicy
		if raw != nil {
			if err := json.Unmarshal(raw, &there); err != nil {
				return nil, err
			}
		}
		v := change(there)
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	})
}

// policyNoted is the note of this cell's rules, nil when there is none.
func (s *Server) policyNoted(ctx context.Context) (*keptPolicy, error) {
	raw, err := s.shared().State(ctx, policyKept)
	if err != nil || raw == nil {
		return nil, err
	}
	id, err := s.cellID(ctx)
	if err != nil {
		return nil, err
	}
	var v keptPolicy
	if err := json.Unmarshal(raw, &v); err != nil || v.Cell != id {
		return nil, err
	}
	return &v, nil
}

// NoteAdmins notes that the platform makes these accounts admins.
func (s *Server) NoteAdmins(ctx context.Context, names ...string) error {
	_, err := s.changeAdmins(ctx, func(k *keptAdmins) {
		for _, n := range names {
			k.Names[strings.ToLower(n)] = s.now().UTC()
		}
	})
	return err
}

// changeAdmins changes who is known as an admin in one go, and returns who is.
func (s *Server) changeAdmins(ctx context.Context, change func(*keptAdmins)) (keptAdmins, error) {
	id, err := s.cellID(ctx)
	if err != nil {
		return keptAdmins{}, err
	}
	var k keptAdmins
	err = s.shared().ChangeState(ctx, adminsKept, func(raw []byte) ([]byte, error) {
		k = keptAdmins{}
		if raw != nil {
			if err := json.Unmarshal(raw, &k); err != nil {
				return nil, err
			}
		}
		if k.Cell != id || k.Names == nil {
			k = keptAdmins{Cell: id, Names: map[string]time.Time{}}
		}
		change(&k)
		return json.Marshal(k)
	})
	return k, err
}

// unlike is what a look found the identity to hold instead of the note made at
// noted.
type unlike struct {
	keycloak.LoginPolicy
	noted time.Time
}

// watchSignIn looks whether the identity still holds what was set. The first
// look at a cell takes what is there: nobody knows who set it.
func (s *Server) watchSignIn() func(context.Context) error {
	var last *unlike
	return func(ctx context.Context) error {
		if s.Actions == nil {
			return nil
		}
		return errors.Join(s.watchPolicy(ctx, &last), s.watchAdmins(ctx))
	}
}

// watchPolicy finds sign-in rules that are not the ones set last. last is what
// the look before found instead of the same note: a change under way through
// the platform is over by the next one.
func (s *Server) watchPolicy(ctx context.Context, last **unlike) error {
	now, err := s.Identity.LoginPolicy(ctx)
	if err != nil {
		return err
	}
	set, err := s.policyNoted(ctx)
	if err != nil {
		return err
	}
	id, err := s.cellID(ctx)
	if err != nil {
		return err
	}
	before, at := *last, s.now().UTC()
	*last = nil
	// Only over what this look read: somebody may set them meanwhile.
	write := func(v keptPolicy) error {
		return s.changePolicy(ctx, func(there *keptPolicy) *keptPolicy {
			ours := there
			if ours != nil && ours.Cell != id {
				ours = nil
			}
			if (ours == nil) != (set == nil) || ours != nil && !ours.At.Equal(set.At) {
				return there
			}
			return &v
		})
	}
	fresh := keptPolicy{LoginPolicy: now, At: at, Cell: id}
	switch {
	case set == nil:
		return write(fresh)
	case now == set.LoginPolicy && set.Changed == nil:
		return nil
	case now == set.LoginPolicy: // back, in the identity itself: the next change is news again
		return write(fresh)
	case set.Changed != nil && set.Changed.LoginPolicy == now:
		return nil // they know
	}
	*last = &unlike{now, set.At}
	if before == nil || *before != **last {
		return nil
	}
	if own, err := s.setHere(ctx, set.At); err != nil {
		return err
	} else if own {
		return write(fresh)
	}
	found, how, key := foundPolicy{LoginPolicy: now, At: at, By: someone}, unsaid, ""
	ch, err := s.Identity.PolicyChanged(ctx, set.LoginPolicy, now, set.At)
	switch {
	case errors.Is(err, keycloak.ErrAway):
		return err
	case err != nil: // they hear of it without who and since when
		s.log().Warn("who changed the sign-in rules past the platform is unknown", "error", err)
	case ch != nil && ch.Key:
		found.At, found.By, how = ch.At, someKey, withKey
	case ch != nil:
		found.At, found.By, how = ch.At, cmp.Or(ch.By, someAdmin), outside
	}
	if set.Changed != nil { // the same rules once more, after others
		key = fmt.Sprintf("%d/", set.Changed.At.UnixMilli())
	}
	if _, err := s.Actions.RecordAction(ctx, store.Action{Key: fmt.Sprintf("identity/policy/%d/%s%t-%d/", set.At.UnixMilli(), key, now.SecondFactorRequired, now.PasswordMinLength),
		ActorKind: store.ByPerson, Actor: found.By, Action: "setLoginPolicy", Targets: []string{"cell"},
		Detail: pastPlatform(policyMoved(set.LoginPolicy, now), how, found.At, at), Outcome: store.Succeeded, StartedAt: at, EndedAt: &at}); err != nil {
		return err
	}
	set.Changed = &found
	return write(*set)
}

// doneHere calls yes for what the platform's own record holds of the time
// from since to until, each part of a call that carried out several by itself,
// until it says yes. An API pod of an older version notes nothing (E-1783),
// but records what it did.
func (s *Server) doneHere(ctx context.Context, since, until time.Time, yes func(store.Action) bool) (bool, error) {
	list, err := s.Actions.Actions(ctx, store.ActionFilter{Since: since, Until: until, Limit: 1000})
	if err != nil {
		return false, err
	}
	for _, a := range list {
		if a.EndedAt != nil && a.Outcome != store.Succeeded || pastMark(a.Detail) != "" {
			continue
		}
		if yes(a) || slices.ContainsFunc(a.Parts, func(p store.Part) bool { return yes(partAsAction(a, p)) }) {
			return true, nil
		}
	}
	return false, nil
}

// setHere tells whether somebody set the rules through the platform since,
// without a note of it.
func (s *Server) setHere(ctx context.Context, since time.Time) (bool, error) {
	return s.doneHere(ctx, since, time.Time{}, func(a store.Action) bool { return a.Action == "setLoginPolicy" && a.StartedAt.After(since) })
}

// madeHere tells whether the platform made name an admin at at.
func (s *Server) madeHere(ctx context.Context, name string, at time.Time) (bool, error) {
	return s.doneHere(ctx, at.Add(-24*time.Hour), at.Add(clocksDiffer), func(a store.Action) bool {
		return (a.EndedAt == nil || !a.EndedAt.Before(at.Add(-clocksDiffer))) && slices.ContainsFunc(newAdmins(a), func(n string) bool { return strings.EqualFold(n, name) })
	})
}

// watchAdmins finds admins nobody made one through the platform. Whoever is
// no admin any more is forgotten, so that a next time is news.
func (s *Server) watchAdmins(ctx context.Context) error {
	// Who is one before who was noted: a note comes first.
	admins, err := s.Identity.Admins(ctx)
	if err != nil {
		return err
	}
	at := s.now().UTC()
	known, err := s.changeAdmins(ctx, func(k *keptAdmins) {
		maps.DeleteFunc(k.Names, func(name string, noted time.Time) bool {
			_, is := admins[name]
			return !is && at.Sub(noted) > settles
		})
		if !k.Looked {
			for name := range admins {
				k.Names[name] = at
			}
			k.Looked = true
		}
	})
	if err != nil {
		return err
	}
	var errs []error
	var told []string
	for _, name := range slices.Sorted(maps.Keys(admins)) {
		if _, ok := known.Names[name]; ok {
			continue
		}
		if err := s.tellAdmin(ctx, name, admins[name], at); err != nil {
			errs = append(errs, fmt.Errorf("how %s became an admin: %w", name, err))
			continue
		}
		told = append(told, name)
	}
	if len(told) > 0 {
		errs = append(errs, s.NoteAdmins(ctx, told...))
	}
	return errors.Join(errs...)
}

// tellAdmin records that the account id, found at the time at, was made an
// admin past the platform, unless the platform did it.
func (s *Server) tellAdmin(ctx context.Context, name, id string, at time.Time) error {
	ch, err := s.Identity.AdminMade(ctx, id)
	if errors.Is(err, keycloak.ErrAway) {
		return err
	} else if err != nil { // they hear of it without who and since when
		s.log().Warn("who made an admin past the platform is unknown", "account", name, "error", err)
	}
	if ch != nil && ch.Key {
		if own, err := s.madeHere(ctx, name, ch.At); err != nil || own {
			return err
		}
	}
	if ch != nil {
		added, err := s.recordIdentityChange(ctx, *ch, outside, at)
		// An old event that was told is not how they became one this time.
		if err != nil || added || at.Sub(ch.At) < securityWindow {
			return err
		}
	}
	_, err = s.recordIdentityChange(ctx, keycloak.AdminChange{ID: fmt.Sprintf("admin-%s-%d", name, at.UnixMilli()), At: at, Kind: keycloak.AdminJoined, User: name}, unsaid, at)
	return err
}

// The sign-in rules as the record says what became of them.
const (
	factorOff = "two-factor sign-in not required"
	factorOn  = "two-factor sign-in required"
	lengthNow = "passwords of %d characters, %d before"
)

func policyMoved(before, now keycloak.LoginPolicy) string {
	var out []string
	if before.SecondFactorRequired != now.SecondFactorRequired {
		out = append(out, map[bool]string{false: factorOff, true: factorOn}[now.SecondFactorRequired])
	}
	if before.PasswordMinLength != now.PasswordMinLength {
		out = append(out, fmt.Sprintf(lengthNow, now.PasswordMinLength, before.PasswordMinLength))
	}
	return strings.Join(out, "; ")
}

// policyNow is what getLoginPolicy answers: the rules, and what they were
// before somebody changed them past the platform.
type policyNow struct {
	keycloak.LoginPolicy
	Changed *policyWas `json:"changed,omitempty"`
}

type policyWas struct {
	At  time.Time            `json:"at"`
	By  string               `json:"by" said:"mixed"`
	Was keycloak.LoginPolicy `json:"was"`
}

// foundChanged adds to the rules as they are what the admins were told of
// them. Without the note the rules are still an answer.
func (s *Server) foundChanged(ctx context.Context, now keycloak.LoginPolicy) policyNow {
	v := policyNow{LoginPolicy: now}
	set, err := s.policyNoted(ctx)
	if err != nil {
		s.log().Warn("whether the sign-in rules changed past the platform is unknown", "error", err)
	} else if set != nil && set.Changed != nil && set.Changed.LoginPolicy == now {
		v.Changed = &policyWas{At: set.Changed.At, By: set.Changed.By, Was: set.LoginPolicy}
	}
	return v
}

// readPolicy is what was read of the rules a moment ago.
type readPolicy struct {
	keycloak.LoginPolicy
	at time.Time
}

// loginPolicySoon are the rules as they were within the last minute, for a page
// everyone opens: reading them asks the identity for every app's sign-in.
func (s *Server) loginPolicySoon(ctx context.Context) (keycloak.LoginPolicy, error) {
	if r := s.policyRead.Load(); r != nil && s.now().Sub(r.at) < time.Minute {
		return r.LoginPolicy, nil
	}
	p, err := s.Identity.LoginPolicy(ctx)
	if err == nil {
		s.policyRead.Store(&readPolicy{p, s.now()})
	}
	return p, err
}

// policySays is a change of the rules past the platform for whoever reads of
// it.
func policySays(detail, who string) string {
	moved, _, _ := strings.Cut(detail, ", "+pastMark(detail))
	switch moved {
	case factorOff:
		return "Two-factor sign-in is not required any more, changed outside the platform by " + who
	case factorOn:
		return "Two-factor sign-in is required now, changed outside the platform by " + who
	}
	return fmt.Sprintf("The sign-in rules were changed outside the platform by %s: %s", who, moved)
}
