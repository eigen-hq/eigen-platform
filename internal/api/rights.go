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
// named everybody's: on every API pod, for whoever comes with a token of
// theirs, on the pages they have open (E-1135), and in the apps that take their
// people from the cell (E-1459). It is called after the change.
func (s *Server) accessChanged(ctx context.Context, usernames ...string) {
	s.askAnew(ctx, usernames...)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.patchConfig(ctx, cell.People, map[string]string{cell.PeopleChanged: s.now().UTC().Format(time.RFC3339Nano)}); err != nil {
		s.log().Warn("the apps hear of a change of people up to a minute later", "error", err)
	}
}

// askAnew has every API pod ask the identity anew about usernames, for nobody
// named about everybody. It is enough where only sign-ins ended: no app opens
// to anyone else for that.
func (s *Server) askAnew(ctx context.Context, usernames ...string) {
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
// a list of apps goes on without; meantFor tells who reads of the app then.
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
		return false, unsure{noWayIn(app, err)}
	}
	if err != nil {
		return false, unsure{err}
	}
	s.rights.mu.Lock()
	defer s.rights.mu.Unlock()
	if !s.rights.changed[username].Before(now) || !s.rights.changed[""].Before(now) {
		return pass, nil // their access changed meanwhile: the next one asks anew
	}
	if s.rights.m == nil {
		s.rights.m = map[[2]string]rightsEntry{}
	}
	s.rights.m[key] = rightsEntry{ok: pass, until: now.Add(rightsTTL), of: app.Status.ObservedGeneration}
	return pass, nil
}

// unsure is an error of mayUse: nobody can say now who may open the app, so
// nobody gets in.
type unsure struct{ error }

func (e unsure) Unwrap() error { return e.error }

// codeNoWayIn: the sign-in does not know the app yet, or any more.
const codeNoWayIn = "no-way-in-yet"

// noWayIn is what mayUse says then. It is the app that the sign-in does not
// know, not the person: it is being installed or removed, gets its sign-in
// right now, or its setup stopped before that. It names the app as they did,
// as mayNotOpen does.
func noWayIn(app *cellv1.App, err error) error {
	e := errorf(http.StatusConflict, "%s does not open right now | The sign-in has no way in to it yet, as it is just being set up or removed. | Try again in a few minutes. | raw: %v", app.Name, err)
	if isDown(app) {
		e = errorf(http.StatusConflict, "%s does not open right now | Its setup stopped halfway, so the sign-in has no way in to it yet. The platform keeps trying. | An admin sees the cause on its page and can have it repaired. | raw: %v", app.Name, err)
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

// meantFor is whether app is for a person in groups by its settings, which is
// all the sign-in is told of it. It lets nobody in: while the sign-in cannot
// say, it decides who reads that the app is being changed or did not answer,
// and for everyone else the app is closed as ever.
func (s *Server) meantFor(ctx context.Context, app *cellv1.App, username string, groups []string) bool {
	if app.Spec.Owner != "" || app.Spec.CopyOf != nil {
		return app.Spec.Owner != "" && app.Spec.Owner == username
	}
	open := cell.OpensTo(&app.Spec)
	if isGuest(groups) && !app.Spec.Guarded() {
		if let, err := s.Identity.GuestApps(ctx, username); err == nil && slices.Contains(let, app.Name) {
			return true
		}
	}
	if len(open) == 0 {
		return !isGuest(groups)
	}
	in := func(g string) bool { return slices.Contains(open, g) }
	if slices.ContainsFunc(groups, in) {
		return true
	}
	// A team opens what its department opens. Without an answer their own
	// groups are all one knows.
	parent, err := s.Identity.GroupParents(ctx)
	return err == nil && slices.ContainsFunc(groups, func(g string) bool { return parent[g] != "" && in(parent[g]) })
}

// missed is whether p reads that app did not answer, when it was asked for
// them and ended in err: not of an app that is none for them, or that works
// for no one through the platform.
func (s *Server) missed(ctx context.Context, p whom, app *cellv1.App, err error) bool {
	var u unsure
	if errors.As(err, &u) {
		return s.meantFor(ctx, app, p.Username, p.Groups)
	}
	var e *Error
	return !errors.As(err, &e) || e.Status >= http.StatusInternalServerError || e.Code == codeNoSignIn || turnedAway(err)
}
