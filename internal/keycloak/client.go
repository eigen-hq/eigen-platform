// Package keycloak is the platform's one adapter to its identity (E-207):
// people, groups, sign-in rules and the login clients of apps, all in the
// realm "cell" of Keycloak, read and written through its admin API.
package keycloak

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Realm is the cell's realm; deploy/base/identity.yaml declares it.
const Realm = "cell"

// PlatformClient is the client operator and API act as (E-235): it holds
// manage-users, manage-clients, manage-realm and view-events of the realm,
// not realm-admin (E-390), and introspects tokens.
const PlatformClient = "cell-platform"

// GatewayClient is the MCP gateway's client: the audience of the tokens of
// people's assistants (E-430), and the one whose tokens an app takes from
// whoever acts in it for a person (E-445).
const GatewayClient = "cell-mcp"

// ConsoleClient is the console's login client; an invite link ends there.
const ConsoleClient = "cell-console"

// CommandClient is the login client of the command people use in a terminal
// (E-1891).
const CommandClient = "cell-cli"

// PlatformClients are the clients of the platform's own pages and programs,
// where people sign in as themselves.
var PlatformClients = []string{ConsoleClient, StartClient, CommandClient}

// StartClient is the login client of the start page (E-981).
const StartClient = "cell-start"

type Client struct {
	// BaseURL of Keycloak inside the cell, e.g.
	// http://keycloak.cell-system.svc.cluster.local:8080.
	BaseURL string
	// ClientSecret of PlatformClient.
	ClientSecret string
	HTTP         *http.Client
	// ConsoleURL is the console's address; invites send people there.
	ConsoleURL string
	// StartURL is the start page's address (E-981); "" while the cell serves
	// none. Invites send people there who have nothing to do in the console:
	// AtStart tells by their groups.
	StartURL string
	AtStart  func(groups []string) bool
	// Lock holds a name across every API process (E-537), around changes
	// that read before they write: the structure of departments and teams
	// and the login policy. nil holds it in this process.
	Lock func(ctx context.Context, name string) (func(), error)

	mu      sync.Mutex
	token   string
	expires time.Time
	asking  singleflight.Group
	// eventsOn: this process saw the realm's admin events on; selfID is
	// the platform's own account (events.go).
	eventsOn bool
	selfID   string

	// asked is what several parts of one page read now, together; writes
	// are the changes this process made in the identity (now).
	asked  singleflight.Group
	writes atomic.Int64

	// emptied is when this process last had the identity forget what it
	// remembers (unstick).
	emptied atomic.Int64
	// gaveBack is when it last looked for roles whose client is gone.
	gaveBack atomic.Int64

	// known are the sign-ins read so far (signedin.go).
	knownMu sync.Mutex
	known   known
}

// each asks f about every item, a few at a time, and returns the answers in
// the items' order.
func each[T, R any](ctx context.Context, items []T, f func(context.Context, T) (R, error)) ([]R, error) {
	out := make([]R, len(items))
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for i, item := range items {
		g.Go(func() (err error) {
			out[i], err = f(ctx, item)
			return err
		})
	}
	return out, g.Wait()
}

// LockStructure and LockPolicy are the names Lock holds.
const (
	LockStructure = "structure"
	LockPolicy    = "policy"
)

// localLocks stand in for Lock in one process.
var localLocks sync.Map

func (c *Client) lock(ctx context.Context, name string) (func(), error) {
	if c.Lock != nil {
		return c.Lock(ctx, name)
	}
	m, _ := localLocks.LoadOrStore(name, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock, nil
}

// ErrAway: the identity does not answer now (it restarts, or its database is
// away). It says nothing about whoever or whatever was asked for.
var ErrAway = errors.New("the identity does not answer")

// Error is a non-2xx answer of the API.
type Error struct {
	Method, Path string
	Status       int
	Body         string
}

func (e *Error) Error() string {
	return fmt.Sprintf("keycloak %s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
}

func (e *Error) Is(target error) bool { return target == ErrAway && e.Status >= 500 }

// Issuer is the realm's issuer under base, e.g. https://auth.example.com/realms/cell.
func Issuer(base string) string { return strings.TrimSuffix(base, "/") + "/realms/" + Realm }

// Endpoints are the realm's OAuth 2.0 endpoints under its issuer, for apps
// that take them one by one instead of reading the discovery document.
func Endpoints(issuer string) (authorize, token, userinfo string) {
	p := strings.TrimSuffix(issuer, "/") + "/protocol/openid-connect/"
	return p + "auth", p + "token", p + "userinfo"
}

// accessToken returns the platform's token, fetched anew 30 seconds before
// the old one expires.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	token, good := c.token, time.Now().Before(c.expires)
	c.mu.Unlock()
	if good {
		return token, nil
	}
	token, err := cell.Together(ctx, &c.asking, "token", c.newToken)
	if err != nil && ctx.Err() != nil {
		return "", fmt.Errorf("%w: %w", ErrAway, err)
	}
	return token, err
}

// newToken asks the identity for the platform's token. The lock is not held
// meanwhile: a call that hangs would hold up everyone's.
func (c *Client) newToken(ctx context.Context) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {PlatformClient}, "client_secret": {c.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Issuer(c.BaseURL)+"/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", &Error{Method: http.MethodPost, Path: "token", Status: resp.StatusCode, Body: string(body)}
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.AccessToken == "" {
		return "", fmt.Errorf("keycloak: the platform's token: %v", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token, c.expires = tok.AccessToken, time.Now().Add(time.Duration(tok.ExpiresIn)*time.Second-30*time.Second)
	return c.token, nil
}

// do calls the realm's admin API at path (relative to /admin/realms/cell/).
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	_, err := c.send(ctx, method, path, in, out)
	for _, mend := range []func(context.Context) error{c.unstick, c.giveBack} {
		if method != http.MethodGet || !broke(err) || mend(ctx) != nil {
			return err
		}
		_, err = c.send(ctx, method, path, in, out)
	}
	return err
}

// broke tells an answer that the identity failed at.
func broke(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusInternalServerError
}

// unstickEvery is how long unstick waits before it empties the cache again: an
// identity that fails for another reason is not slowed down on top.
const unstickEvery = 10 * time.Second

// unstick has the identity read the realm anew from its database (E-1903). A
// client deleted while its role is given to a group can stay in its cache as
// a role without a client: from then on every read of the groups fails, until
// it restarts or its cache is emptied.
func (c *Client) unstick(ctx context.Context) error {
	_, err := cell.Together(ctx, &c.asking, "unstick", func(ctx context.Context) (struct{}, error) {
		if time.Since(time.UnixMilli(c.emptied.Load())) < unstickEvery {
			return struct{}{}, nil
		}
		_, err := c.send(ctx, http.MethodPost, "clear-realm-cache", nil, nil)
		if err == nil {
			c.emptied.Store(time.Now().UnixMilli())
		}
		return struct{}{}, err
	})
	return err
}

// giveBack mends what an empty cache does not (E-1907). A client deleted in the
// moment its role is made can leave that role in the database, given to a group
// that nothing can read from then on. The identity refuses to delete such a
// role, so its client comes back under its old id for a moment and takes the
// role along when it goes. Which one it was say the realm's admin events.
func (c *Client) giveBack(ctx context.Context) error {
	_, err := cell.Together(ctx, &c.asking, "giveBack", func(ctx context.Context) (struct{}, error) {
		if time.Since(time.UnixMilli(c.gaveBack.Load())) < unstickEvery {
			return struct{}{}, nil
		}
		c.gaveBack.Store(time.Now().UnixMilli())
		var events []kevent
		if _, err := c.send(ctx, http.MethodGet, "admin-events?max=1000&operationTypes=CREATE&resourceTypes=CLIENT_ROLE_MAPPING", nil, &events); err != nil {
			return struct{}{}, err
		}
		seen, reads := map[string]bool{}, map[string]bool{}
		for _, e := range events {
			p := strings.Split(e.ResourcePath, "/") // groups/<id>/role-mappings/clients/<id>
			if len(p) != 5 || p[0] != "groups" || p[3] != "clients" || seen[e.ResourcePath] || reads[p[1]] {
				continue
			}
			seen[e.ResourcePath] = true
			if _, err := c.send(ctx, http.MethodGet, "groups/"+p[1], nil, nil); !broke(err) {
				reads[p[1]] = true
				continue
			}
			if _, err := c.send(ctx, http.MethodGet, "clients/"+p[4], nil, nil); !notFound(err) {
				continue
			}
			if _, err := c.send(ctx, http.MethodPost, "clients", map[string]any{"id": p[4], "clientId": "gone-" + p[4], "enabled": false}, nil); err != nil {
				return struct{}{}, err
			}
			if err := c.deleteGone(ctx, "clients/"+p[4]); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

func (c *Client) send(ctx context.Context, method, path string, in, out any) (http.Header, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.BaseURL, "/")+"/admin/realms/"+Realm+"/"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		// Also when it fails: it may have changed something.
		defer c.writes.Add(1)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, &Error{Method: method, Path: path, Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("keycloak %s %s: %w", method, path, err)
		}
	}
	return resp.Header, nil
}

// create posts a new object and returns its id from the Location header.
func (c *Client) create(ctx context.Context, path string, obj any) (string, error) {
	h, err := c.send(ctx, http.MethodPost, path, obj, nil)
	if err != nil {
		return "", err
	}
	loc := h.Get("Location")
	if loc == "" {
		return "", fmt.Errorf("keycloak POST %s: no Location in the answer", path)
	}
	return loc[strings.LastIndex(loc, "/")+1:], nil
}

// deleteGone deletes an object; one that is gone already counts as done.
func (c *Client) deleteGone(ctx context.Context, path string) error {
	if err := c.do(ctx, http.MethodDelete, path, nil, nil); !notFound(err) {
		return err
	}
	return nil
}

func notFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// esc is s as one segment of a path or one value of a query: PathEscape
// alone leaves the & and + of a query as they are.
func esc(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
