package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// rightsTTL is how long an answer of the identity about a person's access
// to an app counts, as long as the app's settings stay as they are.
const rightsTTL = 30 * time.Second

// rights caches what the identity said about who may use which app.
// ponytail: one map without eviction, bounded by people times apps
type rights struct {
	mu sync.Mutex
	m  map[[2]string]rightsEntry
	// changed is when the platform last changed a person's access: what the
	// identity said about them before no longer counts.
	changed map[string]time.Time
}

type rightsEntry struct {
	ok    bool
	until time.Time
	// of is which of the app's settings the identity knew when it answered:
	// once it knows others, they are asked for anew.
	of int64
}

// forget drops what is known of a person's access, which changed at now; of
// everybody's without a username.
func (r *rights) forget(username string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.changed == nil {
		r.changed = map[string]time.Time{}
	}
	r.changed[username] = now
	maps.DeleteFunc(r.m, func(k [2]string, _ rightsEntry) bool { return username == "" || k[0] == username })
}

// accessChanged makes a change of people's access count at once, for nobody
// named everybody's: on every API pod, for their apps, for whoever comes with
// a token of theirs, and on the pages they have open (E-1135). It is called
// after the change.
func (s *Server) accessChanged(ctx context.Context, usernames ...string) {
	if len(usernames) == 0 || len(usernames) > 50 { // a word between the pods is short
		usernames = []string{""}
	}
	for _, name := range usernames {
		s.rights.forget(name, s.now()) // here at once, whatever becomes of the word
	}
	s.tellPods(ctx, toldAccess+" "+strings.Join(usernames, " "))
}

// caller is who a token belongs to. What the identity said about it is
// remembered for moments (Tokens), but not from before their access changed.
func (s *Server) caller(ctx context.Context, token string) (*Caller, error) {
	c, err := s.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	s.teamKept.greet(c.Username)
	s.rights.mu.Lock()
	changed := s.rights.changed[c.Username]
	if all := s.rights.changed[""]; all.After(changed) {
		changed = all
	}
	s.rights.mu.Unlock()
	if !changed.IsZero() && !c.Checked.After(changed) {
		return s.Authenticate(context.WithValue(ctx, anew{}, true), token)
	}
	return c, nil
}

// mayUse tells whether a person may use an app (E-144): the check of the
// app's login, so an agent working for them reaches what they reach. An
// app without a login has nothing to check; it is open only if it names no
// access groups. An error that is about this app alone (aboutOne) is one that
// a list of apps goes on without.
func (s *Server) mayUse(ctx context.Context, username string, app *cellv1.App) (bool, error) {
	// While it waits for its setup, its proxy's client says (E-420).
	slug := app.Name
	if app.Spec.Access.Auth.Mode == "none" && (app.Spec.Guarded() || app.Spec.CellLogin()) {
		slug = cell.SetupClient(app.Name)
	} else if app.Spec.Open() && !app.Spec.Guarded() {
		if len(app.Spec.Access.Groups) > 0 {
			return false, errorf(http.StatusForbidden, "Nobody can tell who may open this | %s has no sign-in, so there are no groups to check. | An admin puts the cell's sign-in in front, on its page.", app.Name)
		}
		return true, nil
	}
	key, now := [2]string{username, app.Name}, s.now()
	s.rights.mu.Lock()
	e, ok := s.rights.m[key]
	s.rights.mu.Unlock()
	if ok && now.Before(e.until) && e.of == app.Status.ObservedGeneration {
		return e.ok, nil
	}
	pass, err := s.Identity.CheckAccess(ctx, slug, username)
	if errors.Is(err, keycloak.ErrNotFound) {
		// It is the app that the sign-in does not know, not the person: it is
		// being installed or removed, or gets its sign-in right now.
		return false, errorf(http.StatusConflict, "%s does not open right now | The sign-in has no way in to it yet, as it is just being set up or removed. | Try again in a few minutes. | raw: %v", calledTo(username, app), err)
	}
	if err != nil {
		return false, err
	}
	s.rights.mu.Lock()
	if s.rights.m == nil {
		s.rights.m = map[[2]string]rightsEntry{}
	}
	s.rights.m[key] = rightsEntry{ok: pass, until: now.Add(rightsTTL), of: app.Status.ObservedGeneration}
	s.rights.mu.Unlock()
	return pass, nil
}

// aboutOne tells what mayUse says of one app from a sign-in that does not
// answer at all.
func aboutOne(err error) bool {
	var e *Error
	return errors.As(err, &e)
}
