package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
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
// a list of apps goes on without; for as long as nobody can say who gets in,
// seemsIn and mayHear tell who reads of the app all the same.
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
		return false, s.noWayIn(username, app, err)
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

// codeNoWayIn: the sign-in does not know the app yet, or any more, so nobody
// can say who may open it.
const codeNoWayIn = "no-way-in-yet"

// noWayIn is what mayUse says then. It is the app that the sign-in does not
// know, not the person: it is being installed or removed, gets its sign-in
// right now, or its setup stopped before that.
func (s *Server) noWayIn(username string, app *cellv1.App, err error) error {
	called := app.Name
	if s.mayHear(username, app) {
		called = titleOf(app)
	}
	e := errorf(http.StatusConflict, "%s does not open right now | The sign-in has no way in to it yet, as it is just being set up or removed. | Try again in a few minutes. | raw: %v", called, err)
	if isDown(app) {
		e = errorf(http.StatusConflict, "%s does not open right now | Its setup stopped halfway, so the sign-in has no way in to it yet. The platform keeps trying. | An admin sees the cause on its page and can have it repaired. | raw: %v", called, err)
	}
	e.Code = codeNoWayIn
	return e
}

// aboutOne tells what mayUse says of one app from a sign-in that does not
// answer at all.
func aboutOne(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// lastSaid is what mayUse last found about a person and an app, however long
// ago. What needs no asking is always known: their own app, and one without a
// login.
func (s *Server) lastSaid(username string, app *cellv1.App) (in, known bool) {
	if app.Spec.Owner != "" && app.Spec.Owner == username || app.Spec.Open() && !app.Spec.Guarded() && len(app.Spec.Access.Groups) == 0 {
		return true, true
	}
	s.rights.mu.Lock()
	defer s.rights.mu.Unlock()
	e, ok := s.rights.m[[2]string{username, app.Name}]
	return e.ok, ok
}

// seemsIn is whether a person in groups gets into app as far as one can tell
// while the sign-in cannot: so an app they work in does not vanish from their
// lists. It opens nothing.
func (s *Server) seemsIn(username string, groups []string, app *cellv1.App) bool {
	in, known := s.lastSaid(username, app)
	if known || !mapped(app) {
		return in
	}
	if len(app.Spec.Access.Groups) == 0 {
		return !isGuest(groups)
	}
	return slices.ContainsFunc(app.Spec.Access.Groups, func(g string) bool { return slices.Contains(groups, g) })
}

// mayHear is whether a person may read what app is called, and that it does
// not answer, while nobody can say if they get in: not of one that was closed
// to them, that is somebody else's own, or a copy on trial.
func (s *Server) mayHear(username string, app *cellv1.App) bool {
	in, known := s.lastSaid(username, app)
	return in || !known && nameable(app)
}

// missed is whether p reads that app did not answer, when it was asked for
// them and ended in err: not of an app that is none for them, or that works
// for no one through the platform.
func (s *Server) missed(p whom, app *cellv1.App, err error) bool {
	var e *Error
	if errors.As(err, &e) && e.Status < http.StatusInternalServerError && e.Code != codeNoSignIn && e.Code != codeNoWayIn {
		return false
	}
	return s.mayHear(p.Username, app)
}
