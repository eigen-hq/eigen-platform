package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Where people are signed in: somebody's sign-ins for an admin (E-605), and
// one's own, to look at and to end (E-1143).

// sessionView is one open sign-in of a person: the apps it opened by name,
// the console and the start page apart; other login clients of the platform are left out.
type sessionView struct {
	// What they sit at, once the console or the start page was open on it.
	browserOn
	Address  string    `json:"address"`
	Started  time.Time `json:"started"`
	LastSeen time.Time `json:"lastSeen"`
	// Stays: they ticked to stay signed in on this device (E-1141).
	Stays   bool `json:"stays"`
	Console bool `json:"console"`
	Start   bool `json:"start"`
	// Terminal: the command for the terminal (E-1890).
	Terminal bool     `json:"terminal"`
	Apps     []string `json:"apps"`
}

type mySession struct {
	ID string `json:"id"`
	// Here is the one that asks.
	Here bool `json:"here"`
	sessionView
}

// browserOn is what a browser says of itself, as people call it.
type browserOn struct {
	Browser string `json:"browser,omitempty"`
	System  string `json:"system,omitempty"`
}

// deviceState is under which each sign-in's device is noted.
const deviceState = "device/"

// deviceOf reads the name of the browser and of what it runs on; the first
// that fits counts, since browsers also name the ones they descend from.
func deviceOf(agent string) (d browserOn) {
	pick := func(names [][2]string) string {
		for _, n := range names {
			if strings.Contains(agent, n[0]) {
				return n[1]
			}
		}
		return ""
	}
	d.System = pick([][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"CrOS", "Chromebook"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}})
	if d.System != "" {
		d.Browser = pick([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser/", "Samsung Internet"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}})
	}
	return d
}

// noteDevice keeps what a browser session runs on: the identity does not
// tell, and an address says nothing to the person who looks for their phone.
func (s *Server) noteDevice(r *http.Request, c *Caller) {
	d := deviceOf(r.UserAgent())
	if c.Via != "" || c.Session == "" || c.Role == RoleAgent || d.System == "" {
		return
	}
	raw, err := json.Marshal(d)
	if err == nil {
		err = s.shared().PutState(r.Context(), deviceState+c.Session, raw)
	}
	if err != nil {
		s.log().Warn("a sign-in is listed without its device", "account", c.Username, "error", err)
	}
}

func (s *Server) sessionsOf(ctx context.Context, username string) ([]mySession, error) {
	ss, err := s.Identity.Sessions(ctx, username)
	if err != nil {
		return nil, identityError(err)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	out := make([]mySession, 0, len(ss))
	for _, x := range ss {
		v := sessionView{Address: x.Address, Started: x.Started, LastSeen: x.LastSeen, Stays: x.Stays, Apps: []string{}}
		if raw, err := s.shared().State(ctx, deviceState+x.ID); err != nil {
			s.log().Warn("a sign-in is listed without its device", "account", username, "error", err)
		} else if raw != nil {
			if err := json.Unmarshal(raw, &v.browserOn); err != nil {
				return nil, err
			}
		}
		for _, c := range x.Clients {
			switch {
			case c == keycloak.ConsoleClient:
				v.Console = true
			case c == keycloak.StartClient:
				v.Start = true
			case c == keycloak.CommandClient:
				v.Terminal = true
			case slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Name == c }):
				v.Apps = append(v.Apps, c)
			}
		}
		out = append(out, mySession{ID: x.ID, sessionView: v})
	}
	return out, nil
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.Identity.CheckPerson(r.Context(), r.PathValue("name")); err != nil {
		return identityError(err)
	}
	ss, err := s.sessionsOf(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	out := make([]sessionView, len(ss))
	for i, x := range ss {
		out[i] = x.sessionView
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// here is the browser session c calls from. An assistant's sign-in carries
// the number of the browser session it was connected in, which is not where
// its person sits now.
func (c *Caller) here() string {
	if c.Via != "" {
		return ""
	}
	return c.Session
}

func (s *Server) listMySessions(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	out, err := s.sessionsOf(r.Context(), u.Username)
	if err != nil {
		return err
	}
	for i := range out {
		out[i].Here = out[i].ID == c.here()
	}
	// The one they sit at first, then as they were used.
	slices.SortStableFunc(out, func(a, b mySession) int {
		switch {
		case a.Here == b.Here:
			return 0
		case a.Here:
			return -1
		}
		return 1
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) endMySession(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	switch err := s.endOne(r.Context(), u.Username, r.PathValue("id")); {
	case errors.Is(err, keycloak.ErrNotFound):
		return errorf(http.StatusNotFound, "You are signed out there already | This sign-in is over. | See where you are still signed in (listMySessions)")
	case err != nil:
		return identityError(err)
	}
	s.askAnew(r.Context(), u.Username)
	return s.listMySessions(w, r, c)
}

// endMySessions ends all but the one that asks.
func (s *Server) endMySessions(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	ss, err := s.Identity.Sessions(ctx, u.Username)
	if err != nil {
		return identityError(err)
	}
	// Also when the last of them fails: what ended counts no more.
	defer s.askAnew(ctx, u.Username)
	n := 0
	for _, x := range ss {
		if x.ID == c.here() {
			continue
		}
		if err := s.endOne(ctx, u.Username, x.ID); errors.Is(err, keycloak.ErrNotFound) {
			continue // it ran out meanwhile
		} else if err != nil {
			return identityError(err)
		}
		n++
	}
	writeJSON(w, http.StatusOK, map[string]int{"ended": n})
	return nil
}

func (s *Server) endOne(ctx context.Context, username, id string) error {
	if err := s.Identity.EndSession(ctx, username, id); err != nil {
		return err
	}
	for _, kept := range []string{deviceState, againState} {
		if err := s.shared().PutState(ctx, kept+id, nil); err != nil {
			s.log().Warn("what is noted of an ended sign-in goes later", "error", err)
		}
	}
	return nil
}
