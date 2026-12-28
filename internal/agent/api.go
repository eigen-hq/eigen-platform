package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TaskHeader names the task an agent's API call belongs to; the API records
// the call as a step of it (internal/api.TaskHeader).
const TaskHeader = "X-Cell-Task"

// StepHeader is the number of the step the API recorded a call as
// (internal/api.StepHeader).
const StepHeader = "X-Cell-Step"

// ZoneHeader is the company's time zone (internal/api.ZoneHeader).
const ZoneHeader = "X-Cell-Zone"

// CallHeader names a tool call by its place in the task's transcript, so
// the API runs a change once though the agent restarts (internal/api.
// CallHeader, E-184).
const CallHeader = "X-Cell-Call"

// AskedForHeader carries the person's words that ask for a call, URL-encoded
// (internal/api.AskedForHeader, E-690).
const AskedForHeader = "X-Cell-Asked-For"

type askedForKey struct{}

// AttemptHeader carries the claim the agent runs a task under
// (internal/api.AttemptHeader, E-184).
const AttemptHeader = "X-Cell-Attempt"

type callKey struct{}

type attemptKey struct{}

// withAttempt sends the claim attempt with the API calls made with ctx.
func withAttempt(ctx context.Context, attempt int) context.Context {
	return context.WithValue(ctx, attemptKey{}, strconv.Itoa(attempt))
}

// withCall names the API calls made with ctx as the tool call at position
// at of the task's transcript.
func withCall(ctx context.Context, at int) context.Context {
	return context.WithValue(ctx, callKey{}, strconv.Itoa(at))
}

// API is the platform API as the agent's account sees it. The account logs
// in with username and app password (client credentials grant).
type API struct {
	URL      string // e.g. http://cell-api.cell-system.svc
	TokenURL string // the identity's token endpoint
	ClientID string // the API's client in the identity
	Username string
	Password string
	HTTP     *http.Client
	// Patience is how long a call goes on asking while the API is away, as
	// while an update restarts it (E-1055).
	Patience time.Duration

	mu      sync.Mutex
	token   string
	expires time.Time
}

func (c *API) bearer(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	form := url.Values{"grant_type": {"password"}, "client_id": {c.ClientID},
		"username": {c.Username}, "password": {c.Password}, "scope": {"openid profile"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("login: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("login: %w", err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &tok) != nil || tok.AccessToken == "" {
		return "", &platformError{resp.StatusCode, fmt.Errorf("login as %s: HTTP %d: %s", c.Username, resp.StatusCode, body)}
	}
	c.token = tok.AccessToken
	c.expires = time.Now().Add(time.Duration(tok.ExpiresIn)*time.Second - time.Minute)
	return c.token, nil
}

// Event is what the event stream tells of a change (GET /v0/events): of a
// task, only that it moved.
type Event struct {
	Type  string `json:"type"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Phase string `json:"phase"`
}

// Events follows the event stream until it ends or ctx does; up is called
// once the stream is open.
func (c *API) Events(ctx context.Context, up func(), on func(Event)) error {
	token, err := c.bearer(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/v0/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	stream := *c.HTTP
	stream.Timeout = 0 // the stream stays open; ctx ends it
	resp, err := stream.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized {
			c.mu.Lock()
			c.token = "" // log in again at the next try
			c.mu.Unlock()
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return fmt.Errorf("event stream: HTTP %d: %s", resp.StatusCode, body)
	}
	up()
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue // event names, keepalives
		}
		var e Event
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			return fmt.Errorf("event stream: %w", err)
		}
		on(e)
	}
	return lines.Err()
}

// Do calls the API on behalf of task ("" outside a task) and returns status
// and body.
func (c *API) Do(ctx context.Context, method, path, task string, in any) (int, []byte, error) {
	code, body, _, err := c.do(ctx, method, path, task, in)
	return code, body, err
}

// platformError is an answer of the platform other than the one asked for.
type platformError struct {
	Code int
	error
}

// passing tells whether err is the platform being away, which passes: no
// connection, one that broke, or a failure of its own (5xx).
func passing(err error) bool {
	var said *platformError
	if errors.As(err, &said) {
		return said.Code >= http.StatusInternalServerError || said.Code == http.StatusTooManyRequests
	}
	var lost *url.Error
	return !errors.Is(err, context.Canceled) && (errors.As(err, &lost) || errors.Is(err, io.ErrUnexpectedEOF))
}

// unbegun tells whether the API says that it did nothing of a call and takes
// the same one in a moment: an update is at the cell's data (E-1580), or the
// sign-in restarts (E-1056).
func unbegun(code int, body []byte) bool {
	var said struct{ Code string }
	return code == http.StatusServiceUnavailable && json.Unmarshal(body, &said) == nil && (said.Code == "updating" || said.Code == "sign-in-away")
}

// do is Do with the answer's headers. While the platform is away it asks
// again what may be asked twice (E-1055): a read, a call of the model's,
// which has a key the API runs a change once by (E-184), and any call the API
// did not begin. What else changes something is its caller's to send again.
func (c *API) do(ctx context.Context, method, path, task string, in any) (int, []byte, http.Header, error) {
	var payload []byte
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return 0, nil, nil, err
		}
	}
	read, tool := method == http.MethodGet, ctx.Value(callKey{}) != nil
	began := time.Now()
	for attempt := 0; ; attempt++ {
		code, body, head, err := c.once(ctx, method, path, task, payload)
		wait := pause(attempt)
		again := false
		switch {
		case err != nil:
			// What takes a tool too long takes it as long again.
			var slow net.Error
			tooLong := errors.As(err, &slow) && slow.Timeout()
			again = passing(err) && (read || tool) && (!tool || !tooLong)
		case unbegun(code, body):
			again = true
			if s, err := strconv.Atoi(head.Get("Retry-After")); err == nil {
				wait = time.Duration(s) * time.Second
			}
		case code >= http.StatusInternalServerError:
			// The model may do without a read that keeps failing.
			again = read && (!tool || attempt < 2)
		}
		again = again && time.Since(began)+wait < c.Patience
		// The API's rate limit (E-437), or what a read needs still starts, such
		// as the search on the web right after a yes to it (E-943): wait as it
		// asks, when that is short, rather than spend a step of the task on the
		// refusal and leave the person with "ask me again in a minute".
		if (code == http.StatusTooManyRequests || code == http.StatusServiceUnavailable && read) && attempt < 3 {
			if s, err := strconv.Atoi(head.Get("Retry-After")); err == nil && s <= 60 {
				again, wait = true, time.Duration(s)*time.Second
			}
		}
		// A token the identity revoked early: log in again, once.
		if code == http.StatusUnauthorized && attempt == 0 {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
			again, wait = true, 0
		}
		if !again {
			return code, body, head, err
		}
		select {
		case <-ctx.Done():
			return 0, nil, nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// once makes the call one time.
func (c *API) once(ctx context.Context, method, path, task string, payload []byte) (int, []byte, http.Header, error) {
	token, err := c.bearer(ctx)
	if err != nil {
		return 0, nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if a, ok := ctx.Value(attemptKey{}).(string); ok {
		req.Header.Set(AttemptHeader, a)
	}
	if task != "" {
		req.Header.Set(TaskHeader, task)
		if k, ok := ctx.Value(callKey{}).(string); ok {
			req.Header.Set(CallHeader, k)
		}
		if q, ok := ctx.Value(askedForKey{}).(string); ok && q != "" {
			req.Header.Set(AskedForHeader, url.QueryEscape(q))
		}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// The platform's own API bounds what it answers (logs, events); the
	// tools cap what reaches the model. A cap here would break lists.
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, body, resp.Header, nil
}
