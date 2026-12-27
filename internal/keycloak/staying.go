package keycloak

import (
	"context"
	"net/http"
	"time"
)

// How long people stay signed in (E-1141). Without the tick on the sign-in
// page a sign-in ends after LongestSession, and after 12 hours without use
// (ssoSessionMaxLifespan and ssoSessionIdleTimeout in
// deploy/base/identity.yaml). With it, on a device of one's own, it lasts for
// StaysUnused after they last came by, and for LongestStay at most. Who has a
// role signs in again after LongestSession all the same: the API sees to it.
const (
	LongestSession = 7 * 24 * time.Hour
	StaysUnused    = 30 * 24 * time.Hour
	LongestStay    = 90 * 24 * time.Hour
)

// stayRealm is what the realm says about it.
type stayRealm struct {
	Offered bool `json:"rememberMe"`
	Unused  int  `json:"ssoSessionIdleTimeoutRememberMe"`
	Longest int  `json:"ssoSessionMaxLifespanRememberMe"`
}

// EnsureStaying has the sign-in page offer to stay signed in, also on a cell
// set up before it did. It changes only what is not so yet.
func (c *Client) EnsureStaying(ctx context.Context) error {
	var is stayRealm
	if err := c.do(ctx, http.MethodGet, "", nil, &is); err != nil {
		return err
	}
	want := stayRealm{Offered: true, Unused: int(StaysUnused.Seconds()), Longest: int(LongestStay.Seconds())}
	if is == want {
		return nil
	}
	return c.do(ctx, http.MethodPut, "", want, nil)
}

// EndStays ends the sign-ins an account stays signed in with that began before
// before, wherever they opened something, and answers how many. It is for every
// account, the one with the highest rights first of all; assistants stay.
func (c *Client) EndStays(ctx context.Context, username string, before time.Time) (int, error) {
	u, err := c.user(ctx, username)
	if err != nil {
		return 0, err
	}
	var open []session
	if err := c.do(ctx, http.MethodGet, "users/"+u.ID+"/sessions", nil, &open); err != nil {
		return 0, err
	}
	ended := 0
	for _, s := range open {
		if !s.RememberMe || !time.UnixMilli(s.Start).Before(before) {
			continue
		}
		if err := c.deleteGone(ctx, "sessions/"+esc(s.ID)); err != nil {
			return ended, err
		}
		ended++
	}
	return ended, nil
}

// SignedInSince is when the open session sid of the account with that id began,
// zero when it has no such one open. client is whose token names it: one that
// asked for offline access has its session beside the others. A renewed token keeps its session,
// so this tells of the password typed at its start.
func (c *Client) SignedInSince(ctx context.Context, id, client, sid string) (time.Time, error) {
	began := func(path string) (time.Time, error) {
		var open []session
		if err := c.do(ctx, http.MethodGet, "users/"+esc(id)+path, nil, &open); err != nil {
			return time.Time{}, err
		}
		for _, s := range open {
			if s.ID == sid {
				return time.UnixMilli(s.Start), nil
			}
		}
		return time.Time{}, nil
	}
	if at, err := began("/sessions"); err != nil || !at.IsZero() {
		return at, err
	}
	of, err := c.clientID(ctx, client)
	if err != nil || of == "" {
		return time.Time{}, err
	}
	return began("/offline-sessions/" + esc(of))
}
