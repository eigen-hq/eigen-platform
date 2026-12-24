package keycloak

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// known are the sign-ins this process read from the identity's log (E-593).
// Each account's last one and who signed in to each app are read once; from
// then on the log's new entries carry them on, one call for all of them.
type known struct {
	// upTo is until when the log was read.
	upTo time.Time
	// last is each account's newest sign-in, by id; zero for none.
	last map[string]time.Time
	// apps is who signed in to an app since from, and when last.
	apps map[string]visits
}

type visits struct {
	from time.Time
	who  map[string]time.Time
}

const (
	// logAgain is how much of the log is read again: an entry may reach it
	// a moment late, and the machines' clocks differ a little.
	logAgain = 5 * time.Minute
	// logMost is how many new entries are read. A cell whose agents signed
	// in more often since is read anew.
	logMost = 1000
)

type login struct {
	Type     string `json:"type"`
	Time     int64  `json:"time"`
	UserID   string `json:"userId"`
	ClientID string `json:"clientId"`
}

// logins reads the newest sign-ins the filters let through.
func (c *Client) logins(ctx context.Context, q url.Values) ([]login, error) {
	q.Set("type", "LOGIN")
	var out []login
	if err := c.do(ctx, http.MethodGet, "events?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	for _, e := range out {
		// A caller removes apps by it (E-192): a result that ignores its
		// filters is an error, never a date.
		if e.Type != "LOGIN" || q.Has("user") && e.UserID != q.Get("user") || q.Has("client") && e.ClientID != q.Get("client") {
			return nil, fmt.Errorf("keycloak: the event list ignored its filters (%s, user %q, client %q)", e.Type, e.UserID, e.ClientID)
		}
	}
	return out, nil
}

// catchUp carries what is known on to now.
func (c *Client) catchUp(ctx context.Context) error {
	_, err := cell.Together(ctx, &c.asked, "log", func(ctx context.Context) (none struct{}, err error) {
		c.knownMu.Lock()
		from := c.known.upTo
		c.knownMu.Unlock()
		now := time.Now()
		var news []login
		if !from.IsZero() {
			if news, err = c.logins(ctx, url.Values{"dateFrom": {millis(from.Add(-logAgain))}, "max": {strconv.Itoa(logMost)}}); err != nil {
				return none, err
			}
		}
		c.knownMu.Lock()
		defer c.knownMu.Unlock()
		if from.IsZero() || len(news) == logMost {
			c.known = known{last: map[string]time.Time{}, apps: map[string]visits{}}
		}
		c.known.upTo = now
		for _, e := range news {
			if e.ClientID == SwitchClient {
				continue // the platform itself, not the person (E-960)
			}
			at := time.UnixMilli(e.Time).UTC()
			later(c.known.last, e.UserID, at)
			if v, ok := c.known.apps[e.ClientID]; ok {
				later(v.who, e.UserID, at)
			}
		}
		return none, nil
	})
	return err
}

func millis(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

// later keeps the later of two times.
func later(m map[string]time.Time, id string, at time.Time) {
	if was, ok := m[id]; !ok || at.After(was) {
		m[id] = at
	}
}

// lastLogins is when each account last signed in, by id. One not known yet
// is asked for by itself, which the identity answers from an index: the
// sign-ins of all of them are tens of thousands, most of them the agents'.
func (c *Client) lastLogins(ctx context.Context, users []kuser) (map[string]time.Time, error) {
	if err := c.catchUp(ctx); err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	var ask []string
	c.knownMu.Lock()
	for _, u := range users {
		if t, ok := c.known.last[u.ID]; !ok {
			ask = append(ask, u.ID)
		} else if !t.IsZero() {
			out[u.ID] = t
		}
	}
	c.knownMu.Unlock()
	times, err := each(ctx, ask, func(ctx context.Context, id string) (*time.Time, error) { return c.lastLogin(ctx, id, "") })
	if err != nil {
		return nil, err
	}
	c.knownMu.Lock()
	defer c.knownMu.Unlock()
	for i, t := range times {
		if t == nil {
			t = &time.Time{} // asked, and never signed in
		} else {
			out[ask[i]] = *t
		}
		later(c.known.last, ask[i], *t)
	}
	return out, nil
}

// lastLogin is one account's newest sign-in, to the client clientID when
// it is set; nil for never.
func (c *Client) lastLogin(ctx context.Context, userID, clientID string) (*time.Time, error) {
	q := url.Values{"user": {userID}, "max": {"50"}}
	if clientID != "" {
		q.Set("client", clientID)
	}
	es, err := c.logins(ctx, q)
	es = slices.DeleteFunc(es, func(e login) bool { return e.ClientID == SwitchClient })
	if err != nil || len(es) == 0 {
		return nil, err
	}
	t := time.UnixMilli(es[0].Time).UTC()
	return &t, nil
}

// SignedIn are the accounts that signed in to each app since then, by id,
// as far as the app's newest 5000 sign-ins tell when it is first asked for.
// ponytail: one page; more than 5000 sign-ins to one app in 30 days would
// miss those who came only early, then page through the log.
func (c *Client) SignedIn(ctx context.Context, apps []string, since time.Time) (map[string][]string, error) {
	if err := c.catchUp(ctx); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	add := func(app string, v visits) {
		for id, at := range v.who {
			if !at.Before(since) {
				out[app] = append(out[app], id)
			}
		}
	}
	var ask []string
	c.knownMu.Lock()
	for _, a := range apps {
		if v, ok := c.known.apps[a]; !ok || v.from.After(since) {
			ask = append(ask, a)
		} else {
			add(a, v)
		}
	}
	c.knownMu.Unlock()
	read, err := each(ctx, ask, func(ctx context.Context, app string) ([]login, error) {
		return c.logins(ctx, url.Values{"client": {app}, "dateFrom": {millis(since)}, "max": {"5000"}})
	})
	if err != nil {
		return nil, err
	}
	c.knownMu.Lock()
	defer c.knownMu.Unlock()
	for i, a := range ask {
		v := visits{from: since, who: map[string]time.Time{}}
		for _, e := range read[i] {
			if e.UserID != "" {
				later(v.who, e.UserID, time.UnixMilli(e.Time).UTC())
			}
		}
		c.known.apps[a] = v
		add(a, v)
	}
	return out, nil
}
