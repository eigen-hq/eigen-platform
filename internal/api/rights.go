package api

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// rightsTTL is how long an answer of the identity about a person's access
// to an app counts, as long as the app's settings stay as they are.
const rightsTTL = 30 * time.Second

// rights caches what the identity said about who may use which app.
// ponytail: one map without eviction, bounded by people times apps
type rights struct {
	mu sync.Mutex
	m  map[[2]string]rightsEntry
}

type rightsEntry struct {
	ok    bool
	until time.Time
	// of is which of the app's settings the identity knew when it answered:
	// once it knows others, they are asked for anew.
	of int64
}

// forget drops what is known of a person's access, after it changed; of
// everybody's without a username.
func (r *rights) forget(username string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.m, func(k [2]string, _ rightsEntry) bool { return username == "" || k[0] == username })
}

// reached says that what these people may open changed in the identity, for
// nobody named everybody's: every API pod asks it anew, and the pages they
// have open show it (E-1135).
func (s *Server) reached(ctx context.Context, usernames ...string) {
	if len(usernames) > 50 {
		usernames = nil // a word between the pods is short
	}
	s.rights.forget("") // here at once, whatever becomes of the word
	s.tellPods(ctx, strings.Join(append([]string{toldReach}, usernames...), " "))
}

// mayUse tells whether a person may use an app (E-144): the check of the
// app's login, so an agent working for them reaches what they reach. An
// app without a login has nothing to check; it is open only if it names no
// access groups.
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
