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
	policyKept = "signin/policy"
	adminsKept = "signin/admins"
	// settles is how long a noted admin may take to be one in the identity.
	settles = 10 * time.Minute
)

// keptPolicy is the sign-in rules as they were set last.
type keptPolicy struct {
	keycloak.LoginPolicy
	At time.Time `json:"at"`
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

// noting is the identity as the platform changes it: it notes what it sets.
type noting struct {
	Identity
	s *Server
}

// Noting is i for the platform's own use.
func (s *Server) Noting(i Identity) Identity { return noting{i, s} }

func (n noting) SetLoginPolicy(ctx context.Context, p keycloak.LoginPolicy) (keycloak.LoginPolicy, error) {
	if err := n.s.keepState(ctx, policyKept, keptPolicy{LoginPolicy: p, At: n.s.now().UTC()}); err != nil {
		return keycloak.LoginPolicy{}, err
	}
	now, err := n.Identity.SetLoginPolicy(ctx, p)
	if err != nil {
		// Some of it may be set, and whoever asked knows that it failed: the
		// next look starts from what is there.
		return now, errors.Join(err, n.s.shared().PutState(context.WithoutCancel(ctx), policyKept, nil))
	}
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

// keepState writes v under name.
func (s *Server) keepState(ctx context.Context, name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.shared().PutState(ctx, name, raw)
}

// NoteAdmins notes that the platform makes these accounts admins. Before the
// first look at who is one there is no list to add them to.
func (s *Server) NoteAdmins(ctx context.Context, names ...string) error {
	return s.changeAdmins(ctx, func(known map[string]time.Time) {
		for _, n := range names {
			known[strings.ToLower(n)] = s.now().UTC()
		}
	})
}

func (s *Server) changeAdmins(ctx context.Context, change func(map[string]time.Time)) error {
	return s.shared().ChangeState(ctx, adminsKept, func(raw []byte) ([]byte, error) {
		if raw == nil {
			return nil, nil
		}
		known := map[string]time.Time{}
		if err := json.Unmarshal(raw, &known); err != nil {
			return nil, err
		}
		change(known)
		return json.Marshal(known)
	})
}

// watchSignIn looks whether the identity still holds what was set. The first
// look at a cell takes what is there: nobody knows who set it.
func (s *Server) watchSignIn() func(context.Context) error {
	var last *keycloak.LoginPolicy
	return func(ctx context.Context) error {
		if s.Actions == nil {
			return nil
		}
		return errors.Join(s.watchPolicy(ctx, &last), s.watchAdmins(ctx))
	}
}

// watchPolicy finds sign-in rules that are not the ones set last. last is what
// the look before found instead of them: a change under way through the
// platform is over by the next one.
func (s *Server) watchPolicy(ctx context.Context, last **keycloak.LoginPolicy) error {
	now, err := s.Identity.LoginPolicy(ctx)
	if err != nil {
		return err
	}
	raw, err := s.shared().State(ctx, policyKept)
	if err != nil {
		return err
	}
	var set keptPolicy
	if raw != nil {
		if err := json.Unmarshal(raw, &set); err != nil {
			return err
		}
	}
	at := s.now().UTC()
	// Only over what this look read: somebody may set them meanwhile.
	write := func(v keptPolicy) error {
		return s.shared().ChangeState(ctx, policyKept, func(is []byte) ([]byte, error) {
			var there keptPolicy
			if is != nil {
				if err := json.Unmarshal(is, &there); err != nil {
					return nil, err
				}
			}
			if (is == nil) != (raw == nil) || !there.At.Equal(set.At) {
				return is, nil
			}
			return json.Marshal(v)
		})
	}
	before := *last
	*last = &now
	switch {
	case raw == nil:
		return write(keptPolicy{LoginPolicy: now, At: at})
	case now == set.LoginPolicy && set.Changed == nil:
		return nil
	case now == set.LoginPolicy: // back, in the identity itself: the next change is news again
		return write(keptPolicy{LoginPolicy: now, At: at})
	case set.Changed != nil && set.Changed.LoginPolicy == now:
		return nil // they know
	case before == nil || *before != now:
		return nil
	}
	found, key := foundPolicy{LoginPolicy: now, At: at, By: someAdmin}, false
	if ch, err := s.Identity.PolicyChanged(ctx, set.LoginPolicy, now, set.At); err != nil {
		return err
	} else if ch != nil {
		found.At, found.By, key = ch.At, cmp.Or(ch.By, someAdmin), ch.Key
		if key {
			found.By = someKey
		}
	}
	if _, err := s.Actions.RecordAction(ctx, store.Action{Key: fmt.Sprintf("identity/policy/%d/%t-%d/", set.At.UnixMilli(), now.SecondFactorRequired, now.PasswordMinLength),
		ActorKind: store.ByPerson, Actor: found.By, Action: "setLoginPolicy", Targets: []string{"cell"},
		Detail: pastPlatform(policyMoved(set.LoginPolicy, now), key, found.At, at), Outcome: store.Succeeded, StartedAt: at, EndedAt: &at}); err != nil {
		return err
	}
	set.Changed = &found
	return write(set)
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
	raw, err := s.shared().State(ctx, adminsKept)
	if err != nil {
		return err
	}
	if raw == nil {
		first := map[string]time.Time{}
		for name := range admins {
			first[name] = at
		}
		return s.keepState(ctx, adminsKept, first)
	}
	known := map[string]time.Time{}
	if err := json.Unmarshal(raw, &known); err != nil {
		return err
	}
	var errs []error
	told := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(admins)) {
		if _, ok := known[name]; ok {
			continue
		}
		ch, err := s.Identity.AdminMade(ctx, admins[name])
		if err == nil {
			if ch == nil {
				ch = &keycloak.AdminChange{ID: fmt.Sprintf("admin-%s-%d", name, at.UnixMilli()), At: at, Kind: keycloak.AdminJoined, User: name}
			}
			err = s.recordIdentityChange(ctx, *ch, at)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("how %s became an admin: %w", name, err))
			continue
		}
		told[name] = true
	}
	gone := func(name string, noted time.Time) bool {
		_, is := admins[name]
		return !is && at.Sub(noted) > settles
	}
	left := maps.Clone(known)
	maps.DeleteFunc(left, gone)
	if len(told) > 0 || len(left) < len(known) {
		errs = append(errs, s.changeAdmins(ctx, func(known map[string]time.Time) {
			maps.DeleteFunc(known, gone)
			for name := range told {
				known[name] = at
			}
		}))
	}
	return errors.Join(errs...)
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
// them.
func (s *Server) foundChanged(ctx context.Context, now keycloak.LoginPolicy) (policyNow, error) {
	v := policyNow{LoginPolicy: now}
	raw, err := s.shared().State(ctx, policyKept)
	if err != nil || raw == nil {
		return v, err
	}
	var set keptPolicy
	if err := json.Unmarshal(raw, &set); err != nil {
		return v, err
	}
	if set.Changed != nil && set.Changed.LoginPolicy == now {
		v.Changed = &policyWas{At: set.Changed.At, By: set.Changed.By, Was: set.LoginPolicy}
	}
	return v, nil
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
