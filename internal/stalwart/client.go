// Package stalwart is the platform's one adapter to the cell's own mail
// server (E-120). It speaks Stalwart's management API, JMAP with Stalwart's
// own method names, as the server's recovery admin.
package stalwart

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

var (
	// ErrNotFound: no such mailbox or app password.
	ErrNotFound = errors.New("not found")
	// ErrExists: a mailbox of that name is there already.
	ErrExists = errors.New("exists already")
	// ErrFull: the server lets nobody have more of it.
	ErrFull = errors.New("no more of it")
	// ErrNotReady: the server is not set up yet (no domain).
	ErrNotReady = errors.New("the mail server is not set up yet; try again in a minute")
	// ErrDown: it takes no connection, as while it starts.
	ErrDown = errors.New("the mail server is starting; try again in a minute")
	// ErrSilent: it takes no connection though it should have started by now.
	ErrSilent = errors.New("the mail server does not answer")
	// ErrAsleep: it is stopped and holds nothing, since nothing uses it
	// (E-797).
	ErrAsleep = errors.New("the mail server is stopped, since nothing uses it")
)

// Client reaches the mail server's management API.
type Client struct {
	// URL is the management API's base, http://<host>:8080.
	URL string
	// Password is the recovery admin's (Secret cell-mail-admin).
	Password string
	// Domain is the cell's mail domain: the cell domain or the company's
	// own (E-340). SetDomain changes it while the client is in use.
	Domain string
	// Host is the server's own name, mail.<cell domain>, which stays when
	// the mail domain changes; empty means mail.<Domain>.
	Host string
	// Issuer is the cell identity's issuer, whose access tokens with the
	// audience Audience log people in to their mailboxes (E-446); empty:
	// none.
	Issuer, Audience string
	HTTP             *http.Client
	// Asleep tells whether the platform stopped the server because nothing
	// uses it (E-797); it is asked before every request.
	Asleep func(context.Context) bool
	// Starting tells whether a server that takes no connection may still be
	// starting; nil: it always may.
	Starting func(context.Context) bool
	// SMTP is where other servers deliver (PutsOff); empty means port 25
	// of URL's host.
	SMTP string
	// Log is told what Setup found and put right by itself; nil: nobody.
	Log *slog.Logger

	mu    sync.Mutex // guards Domain, relay, zone, later, scanner, reputation, office, access and the blob paths
	relay *Relay
	zone  *time.Location
	// later is the mail from other servers put off (SetLater).
	later Later
	// scanner is the milter every mail goes through (SetScanner).
	scanner string
	// reputation are the lists the spam filter asks, repKey their key
	// (SetReputation).
	reputation []cell.ReputationList
	repKey     string
	// office are the company's own addresses (SetOffice).
	office []netip.Prefix
	// access is who reads and sends as each shared mailbox (SetShared);
	// nil until the platform said, and then no shared address sends.
	access map[string]SharedAccess
	// download and upload are the session's blob paths, asked once.
	download, upload string
	// setup runs one Setup at a time and guards settled: the server
	// reloaded its settings after this client's last change to them. Until
	// then every Setup reloads, also after a reload that failed or a
	// restart of the API.
	setup   sync.Mutex
	settled bool
}

// SetDomain makes d the mail domain; the next Setup moves the server to it.
func (c *Client) SetDomain(d string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Domain = d
}

// SetZone is the cell's time zone (E-416); the next Setup moves the
// server's nightly copy to 02:30 there (E-426).
func (c *Client) SetZone(loc *time.Location) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.zone = loc
}

// copyAt is when the server writes its nightly copy, in UTC, its own clock:
// 02:30 in the cell's zone (UTC while none is set) on the day of now, so
// the hour follows daylight saving from the next Setup on (E-426).
func (c *Client) copyAt(now time.Time) time.Time {
	c.mu.Lock()
	loc := c.zone
	c.mu.Unlock()
	if loc == nil {
		loc = time.UTC
	}
	l := now.In(loc)
	return time.Date(l.Year(), l.Month(), l.Day(), 2, 30, 0, 0, loc).UTC()
}

func (c *Client) domain() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Domain
}

func (c *Client) host() string {
	if c.Host != "" {
		return c.Host
	}
	return "mail." + c.domain()
}

// call runs one JMAP method of Stalwart's management and decodes its
// result into out.
func (c *Client) call(ctx context.Context, method string, args, out any) error {
	return c.callWith(ctx, []string{"urn:ietf:params:jmap:core", "urn:stalwart:jmap"}, method, args, out)
}

// callWith runs one JMAP method with the capabilities using.
func (c *Client) callWith(ctx context.Context, using []string, method string, args, out any) error {
	body, err := json.Marshal(map[string]any{
		"using":       using,
		"methodCalls": []any{[]any{method, args, "0"}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/jmap/", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth("admin", c.Password)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("mail server: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mail server: %s %s: %s", method, resp.Status, strings.TrimSpace(string(raw[:min(len(raw), 300)])))
	}
	var r struct {
		MethodResponses [][3]json.RawMessage `json:"methodResponses"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return fmt.Errorf("mail server: %s: %w", method, err)
	}
	if len(r.MethodResponses) != 1 {
		return fmt.Errorf("mail server: %s: %d answers", method, len(r.MethodResponses))
	}
	var name string
	if err := json.Unmarshal(r.MethodResponses[0][0], &name); err != nil {
		return fmt.Errorf("mail server: %s: %w", method, err)
	}
	if name == "error" {
		var e setError
		_ = json.Unmarshal(r.MethodResponses[0][1], &e)
		return fmt.Errorf("mail server: %s: %s", method, e)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.MethodResponses[0][1], out)
}

// do sends a request, unless the server sleeps: the cell drops what is sent to
// a stopped one, so it would only wait. One that takes no connection is
// starting or broken; HTTP needs a dial limit of its own to tell
// (cell.InsideHTTP). One that cuts a connection while it may still be starting
// is in the restart that ends its first setup.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if c.Asleep != nil && c.Asleep(ctx) {
		return nil, ErrAsleep
	}
	resp, err := c.HTTP.Do(req)
	if err == nil {
		return resp, nil
	}
	var op *net.OpError
	refused := errors.As(err, &op) && op.Op == "dial"
	cut := errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET)
	switch starting := c.Starting == nil || c.Starting(ctx); {
	case (refused || cut) && starting:
		return nil, fmt.Errorf("%w: %w", ErrDown, err)
	case refused:
		return nil, fmt.Errorf("%w: %w", ErrSilent, err)
	}
	return nil, fmt.Errorf("mail server: %w", err)
}

// AppsPortOpen tells whether the server takes connections on AppsPort. A
// new server binds it only with the restart that ends its first setup. One cut
// at once was taken by something in between, not by the server.
func (c *Client) AppsPortOpen(ctx context.Context) bool {
	u, err := url.Parse(c.URL)
	if err != nil {
		return false
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), strconv.Itoa(AppsPort)))
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		return false
	}
	// It greets first; one that takes longer is there all the same.
	_, err = conn.Read(make([]byte, 1))
	return err == nil || errors.Is(err, os.ErrDeadlineExceeded)
}

type setError struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Properties  []string `json:"properties"`
}

func (e setError) String() string {
	s := e.Type
	if e.Description != "" {
		s += ": " + e.Description
	}
	if props := slices.DeleteFunc(slices.Clone(e.Properties), func(p string) bool { return p == "" }); len(props) > 0 {
		s += " (" + strings.Join(props, ", ") + ")"
	}
	return s
}

func (e setError) err() error {
	switch e.Type {
	case "notFound":
		return ErrNotFound
	case "primaryKeyViolation":
		return ErrExists
	case "overQuota":
		return fmt.Errorf("%w: %s", ErrFull, e)
	}
	return errors.New(e.String())
}

type setResult struct {
	Created      map[string]json.RawMessage `json:"created"`
	NotCreated   map[string]setError        `json:"notCreated"`
	NotUpdated   map[string]setError        `json:"notUpdated"`
	NotDestroyed map[string]setError        `json:"notDestroyed"`
}

// set runs <typ>/set and fails on any object it did not take.
func (c *Client) set(ctx context.Context, typ string, args map[string]any) (setResult, error) {
	var r setResult
	if err := c.call(ctx, "x:"+typ+"/set", args, &r); err != nil {
		return r, err
	}
	for _, m := range []map[string]setError{r.NotCreated, r.NotUpdated, r.NotDestroyed} {
		for _, e := range m {
			return r, fmt.Errorf("mail server: %s: %w", typ, e.err())
		}
	}
	return r, nil
}

// create makes one object and returns its id.
func (c *Client) create(ctx context.Context, typ string, obj map[string]any) (string, error) {
	args := map[string]any{"create": map[string]any{"n": obj}}
	r, err := c.set(ctx, typ, args)
	if err != nil {
		return "", err
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(r.Created["n"], &made); err != nil || made.ID == "" {
		return "", fmt.Errorf("mail server: %s: created without an id", typ)
	}
	return made.ID, nil
}

// list runs <typ>/get for all objects (or the given ids) into list.
func (c *Client) list(ctx context.Context, typ string, args map[string]any, list any) error {
	if args == nil {
		args = map[string]any{}
	}
	if _, ok := args["ids"]; !ok {
		args["ids"] = nil
	}
	var r struct {
		List json.RawMessage `json:"list"`
	}
	if err := c.call(ctx, "x:"+typ+"/get", args, &r); err != nil {
		return err
	}
	return json.Unmarshal(r.List, list)
}

// singleton reads the properties of a settings object such as
// SystemSettings into out.
func (c *Client) singleton(ctx context.Context, typ string, props []string, out any) error {
	var list []json.RawMessage
	if err := c.list(ctx, typ, map[string]any{"ids": []string{"singleton"}, "properties": props}, &list); err != nil {
		return err
	}
	if len(list) != 1 {
		return fmt.Errorf("mail server: %s: no settings", typ)
	}
	return json.Unmarshal(list[0], out)
}

func (c *Client) update(ctx context.Context, typ string, patch map[string]any) error {
	_, err := c.set(ctx, typ, map[string]any{"update": map[string]any{"singleton": patch}})
	return err
}

func (c *Client) action(ctx context.Context, kind string) error {
	_, err := c.set(ctx, "Action", map[string]any{"create": map[string]any{"a": map[string]any{"@type": kind}}})
	return err
}

// domainID is the id of the cell's mail domain, "" before setup made it.
func (c *Client) domainID(ctx context.Context) (string, error) {
	ds, err := c.domains(ctx)
	return ds.id(c.domain()), err
}

type domains []struct{ ID, Name string }

func (c *Client) domains(ctx context.Context) (domains, error) {
	var ds domains
	err := c.list(ctx, "Domain", map[string]any{"properties": []string{"name"}}, &ds)
	return ds, err
}

// id is the id of the domain name, "" if there is none.
func (ds domains) id(name string) string {
	for _, d := range ds {
		if strings.EqualFold(d.Name, name) {
			return d.ID
		}
	}
	return ""
}
