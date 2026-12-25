// Package switchover reads a company's Microsoft 365 or Google Workspace for
// the move into the cell (E-960): it signs in with an admin's help, says who
// and what is there and takes its own access away again. It never writes to
// anything but its own access. internal/program/mover copies.
package switchover

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The two providers people leave.
const (
	Microsoft = "microsoft"
	Google    = "google"
)

// Access is what the cell holds of the old provider while it moves. It lives
// in one Secret and goes with the move.
type Access struct {
	Provider string `json:"provider"`
	// Tenant, ClientID and ClientSecret are the cell's own registration at
	// Microsoft; ObjectID is set when the cell made it and so removes it.
	Tenant       string `json:"tenant,omitempty"`
	ClientID     string `json:"clientId,omitempty"`
	ClientSecret string `json:"clientSecret,omitempty"`
	ObjectID     string `json:"objectId,omitempty"`
	// Key is the key file of the service account at Google, Admin the super
	// admin it reads the directory as.
	Key   string `json:"key,omitempty"`
	Admin string `json:"admin,omitempty"`
}

// What a mailbox or an address is for.
const (
	Person = "person"
	Shared = "shared"
	Group  = "group"
)

// Account is one address of the company with what belongs to it.
type Account struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	// Kind is Person, Shared or Group.
	Kind    string   `json:"kind"`
	Aliases []string `json:"aliases,omitempty"`
	Admin   bool     `json:"admin,omitempty"`
	// Locked cannot sign in at the old provider any more.
	Locked bool `json:"locked,omitempty"`
	// Members are who gets the mail of a group, Outside those of them with
	// an address elsewhere.
	Members []string `json:"members,omitempty"`
	Outside []string `json:"outside,omitempty"`

	Mails     int64 `json:"mails,omitempty"`
	MailBytes int64 `json:"mailBytes,omitempty"`
	FileBytes int64 `json:"fileBytes,omitempty"`
	// Drive is what Microsoft calls their files; empty: they have none.
	Drive string `json:"drive,omitempty"`
	// NoMail tells of an account without a mailbox.
	NoMail bool `json:"noMail,omitempty"`
}

// Drive is files that belong to a team, not to a person.
type Drive struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes,omitempty"`
	// Members are who uses it, as far as the provider says.
	Members []string `json:"members,omitempty"`
}

// Directory is what the company has at the provider.
type Directory struct {
	Company  string    `json:"company"`
	Domains  []string  `json:"domains"`
	Accounts []Account `json:"accounts"`
	Drives   []Drive   `json:"drives"`
	// Rooms are the names of rooms and devices one can book there.
	Rooms []string `json:"rooms,omitempty"`
}

// Why a provider said no, as far as it matters for what to do next.
const (
	Pending      = "pending"       // the admin has not confirmed yet
	Expired      = "expired"       // the code or link is too old
	Declined     = "declined"      // the admin said no
	NotAdmin     = "not-admin"     // signed in, but may not allow this
	NotAllowed   = "not-allowed"   // Google: the access is not authorized yet
	WrongKey     = "wrong-key"     // the key or secret does not work
	WrongAdmin   = "wrong-admin"   // Google: the admin's address is none
	SwitchedOff  = "switched-off"  // Google: a service of theirs is off
	Unreachable  = "unreachable"   // no answer
	TooFast      = "too-fast"      // it wants a pause
	Refused      = "refused"       // anything else
	notYetThere  = "not-yet-there" // a fresh registration, known soon
	noneThere    = "none-there"
	maxErrorBody = 2000
)

// Problem is a no of the provider.
type Problem struct {
	Kind string
	// Raw is what the provider said, for Details.
	Raw string
	// Wait is how long it asks to wait, for TooFast.
	Wait time.Duration
}

func (p *Problem) Error() string { return p.Kind + ": " + p.Raw }

// KindOf is the kind of the provider's no in err, "" for another error.
func KindOf(err error) string {
	var p *Problem
	if errors.As(err, &p) {
		return p.Kind
	}
	return ""
}

// Client speaks with both providers.
type Client struct {
	HTTP *http.Client
	// Pause waits before another try; nil sleeps. Tests make it short.
	Pause func(ctx context.Context, d time.Duration) error

	mu     sync.Mutex
	tokens map[string]token
}

type token struct {
	value string
	until time.Time
}

func (c *Client) pause(ctx context.Context, d time.Duration) error {
	if c.Pause != nil {
		return c.Pause(ctx, d)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// cached is the token kept under key, or a new one from get.
func (c *Client) cached(key string, get func() (string, time.Duration, error)) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.tokens[key]; time.Now().Before(t.until) {
		return t.value, nil
	}
	v, d, err := get()
	if err != nil {
		return "", err
	}
	if c.tokens == nil {
		c.tokens = map[string]token{}
	}
	c.tokens[key] = token{v, time.Now().Add(d - 5*time.Minute)}
	return v, nil
}

// Forget drops the tokens kept, when the access changed.
func (c *Client) Forget() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens = nil
}

// form posts form to a token endpoint and reads the answer into out.
func (c *Client) form(ctx context.Context, u string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.send(req, out)
}

// call asks an API of the provider, and again when it says to slow down.
func (c *Client) call(ctx context.Context, method, u, bearer string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, u, strings.NewReader(string(body)))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		err = c.send(req, out)
		var p *Problem
		if try == 5 || !errors.As(err, &p) || p.Kind != TooFast {
			return err
		}
		if err := c.pause(ctx, max(p.Wait, time.Duration(1<<try)*time.Second)); err != nil {
			return err
		}
	}
}

func (c *Client) send(req *http.Request, out any) error {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if ctx := req.Context().Err(); ctx != nil {
			return ctx
		}
		return &Problem{Kind: Unreachable, Raw: err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return &Problem{Kind: Unreachable, Raw: err.Error()}
	}
	if resp.StatusCode/100 != 2 {
		return refusal(resp, raw)
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: %w", req.Method, req.URL.Path, err)
	}
	return nil
}

// refusal reads a no. Both token endpoints answer {error, error_description},
// both APIs {error: {code or status, message}}.
func refusal(resp *http.Response, raw []byte) error {
	var v struct {
		Error       json.RawMessage `json:"error"`
		Description string          `json:"error_description"`
	}
	_ = json.Unmarshal(raw, &v)
	var code string
	var e struct {
		Code    any    `json:"code"`
		Status  string `json:"status"`
		Message string `json:"message"`
		Errors  []struct {
			Reason string `json:"reason"`
		} `json:"errors"`
	}
	if json.Unmarshal(v.Error, &code) != nil && json.Unmarshal(v.Error, &e) == nil {
		code = fmt.Sprint(e.Code)
		if len(e.Errors) > 0 {
			code = e.Errors[0].Reason
		}
	}
	p := &Problem{Kind: Refused, Raw: fmt.Sprintf("%s %s: HTTP %d %s", resp.Request.Method, resp.Request.URL.Host+resp.Request.URL.Path, resp.StatusCode, string(raw[:min(len(raw), maxErrorBody)]))}
	text := v.Description + e.Message
	has := func(any ...string) bool {
		return slices.ContainsFunc(any, func(s string) bool { return strings.Contains(text, s) })
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode == http.StatusServiceUnavailable, code == "rateLimitExceeded", code == "userRateLimitExceeded", code == "quotaExceeded":
		p.Kind = TooFast
		if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			p.Wait = time.Duration(min(n, 300)) * time.Second
		}
	case code == "authorization_pending", code == "slow_down":
		p.Kind = Pending
	case code == "expired_token", code == "code_expired", code == "bad_verification_code", has("AADSTS70008", "AADSTS70020", "AADSTS54005"):
		p.Kind = Expired
	case code == "authorization_declined", code == "access_denied":
		p.Kind = Declined
	// A registration Microsoft made a moment ago, or a secret of one.
	case has("AADSTS700016", "AADSTS7000215", "AADSTS7000229"):
		p.Kind = notYetThere
	case has("AADSTS7000222", "AADSTS90002", "AADSTS900023"):
		p.Kind = WrongKey
	case code == "unauthorized_client":
		p.Kind = NotAllowed
	case code == "invalid_grant" && has("Invalid email", "Account not found", "User ID"):
		p.Kind = WrongAdmin
	case code == "invalid_grant", code == "invalid_client":
		p.Kind = WrongKey
	case code == "accessNotConfigured", e.Status == "PERMISSION_DENIED" && has("has not been used in project", "it is disabled"):
		p.Kind = SwitchedOff
	case resp.StatusCode == http.StatusNotFound:
		p.Kind = noneThere
	case resp.StatusCode == http.StatusForbidden:
		p.Kind = NotAdmin
	}
	return p
}

// each runs do for every i below n, eight at a time, and ends at the first
// error.
func each(ctx context.Context, n int, do func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(8, n) {
		wg.Go(func() {
			for i := range next {
				if err := do(ctx, i); err != nil {
					cancel(err)
				}
			}
		})
	}
	for i := range n {
		select {
		case next <- i:
			continue
		case <-ctx.Done():
		}
		break
	}
	close(next)
	wg.Wait()
	return context.Cause(ctx)
}
