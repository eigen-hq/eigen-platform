package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// madeKeyHow is how a call went with a key the app made for the person.
const madeKeyHow = "a key the app made for them"

// madeKeyWait is how long a call waits for the app to make a person's key.
const madeKeyWait = 75 * time.Second

// madeKey is the key app makes for p (E-1196), nil for an app whose manifest
// names no way: have when it is there, or a new one the operator has the app
// make, which takes seconds and happens once per person and app.
func (s *Server) madeKey(ctx context.Context, app *cellv1.App, p whom, have *cell.AppKey) (*cell.AppKey, error) {
	how := app.Spec.Access.Auth.PersonKey
	if how == nil || p.ID == "" {
		return nil, nil
	}
	if have != nil && have.Key != "" {
		return have, nil
	}
	name := cell.AppKeyName(app.Name, p.ID)
	// One asked for a moment ago is waited for; an older one got no answer.
	if have == nil || have.Problem != "" || have.Unknown || stale(have.At, s.now()) {
		u, err := s.requesterOf(ctx, cellv1.Requester{Kind: "Human", ID: p.ID, Name: p.Username})
		if err != nil {
			return nil, err
		}
		if u == nil {
			return nil, mayNotOpen(app, p)
		}
		raw, err := json.Marshal(cell.AppKey{Scheme: how.Scheme, At: s.now().UTC().Format(time.RFC3339), For: &cell.AppKeyFor{Username: u.Username, Email: u.Address, Name: u.Name}})
		if err != nil {
			return nil, err
		}
		if err := s.patchAppKeys(ctx, name, raw); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, madeKeyWait)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return nil, &Error{Status: http.StatusServiceUnavailable, Code: notReady,
				Msg:    fmt.Sprintf("%s takes longer than usual to let %s's agents in", titleOf(app), p.Username),
				Detail: "It makes them a key of their own, once. Nothing was done in it yet.",
				Next:   []Step{{Text: "Try again in a minute."}}}
		case <-time.After(200 * time.Millisecond):
		}
		k, err := s.appKey(ctx, app.Name, p.ID)
		if err != nil && ctx.Err() == nil {
			return nil, err
		}
		switch {
		case k == nil:
		case k.Key != "":
			return k, nil
		case k.Unknown:
			return nil, &Error{Status: http.StatusConflict, Code: codeNoSignIn,
				Msg:    fmt.Sprintf("%s does not know %s yet", titleOf(app), p.Username),
				Detail: "An app knows people from the first time they open it. After that, agents and assistants work in it for them.",
				Next:   []Step{{Text: p.Username + " opens " + titleOf(app) + " once: " + app.Status.URL}, {Text: "Then try again."}}}
		case k.Problem != "":
			return nil, &Error{Status: http.StatusBadGateway, Code: "no-key-made",
				Msg:    fmt.Sprintf("%s could not let %s's agents in", titleOf(app), p.Username),
				Detail: "The app makes them a key of their own the first time, and that did not work. Nothing was done in it.", Raw: k.Problem,
				Next: []Step{{Text: "Try again in a minute."}, {Text: "Then read in the app's logs what went wrong.", Operation: "appLogs"},
					{Text: "Or " + p.Username + " makes a key in the app's own settings and gives it to the platform once.", Operation: "setMyAppKey"}}}
		}
	}
}

// stale is whether what was asked for at got no answer in time.
func stale(at string, now time.Time) bool {
	t, err := time.Parse(time.RFC3339, at)
	return err != nil || now.Sub(t) > 2*madeKeyWait
}
