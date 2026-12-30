package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// client calls the API of one cell as whoever is signed in.
type client struct {
	a       *app
	base    string
	domain  string
	company *company // nil for a token from the environment
	token   string
	until   time.Time
	http    *http.Client
}

// newHTTP has no overall limit: a log that is followed and an upload last. It
// goes to one host: a token never follows a redirect to another.
func newHTTP() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 90 * time.Second
	return &http.Client{Transport: t, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != via[0].URL.Host || r.URL.Scheme != via[0].URL.Scheme || len(via) > 5 {
			return errors.New("redirect to another address refused")
		}
		return nil
	}}
}

func env(name string) string { return os.Getenv(strings.ToUpper(Name) + "_" + name) }

// connect finds out which cell a call goes to and who makes it: the options,
// then the environment, then the last sign-in.
func (a *app) connect(ctx context.Context) (*client, error) {
	if a.api != nil {
		return a.api, nil
	}
	var err error
	if a.cfg, err = loadConfig(); err != nil {
		return nil, err
	}
	want := cmp.Or(a.company, env("COMPANY"))
	if token := env("TOKEN"); token != "" {
		if want == "" {
			return nil, &failure{code: exitUsage, Title: say("Missing: %s", strings.ToUpper(Name)+"_COMPANY"), Detail: say("A token alone does not say which company it is for.")}
		}
		base, domain, err := apiOf(want)
		if err != nil {
			return nil, err
		}
		a.api = &client{a: a, base: base, domain: domain, token: token, until: a.now().Add(time.Hour), http: newHTTP()}
		return a.api, nil
	}
	if account, password := env("ACCOUNT"), env("PASSWORD"); account != "" || password != "" {
		// Never as the person signed in here instead.
		for _, x := range [][2]string{{"ACCOUNT", account}, {"PASSWORD", password}, {"COMPANY", want}} {
			if x[1] == "" {
				return nil, &failure{code: exitUsage, Title: say("Missing: %s", strings.ToUpper(Name)+"_"+x[0])}
			}
		}
		base, domain, err := apiOf(want)
		if err != nil {
			return nil, err
		}
		c := &client{a: a, base: base, domain: domain, http: newHTTP()}
		if err := c.asMachine(ctx, account, password); err != nil {
			return nil, err
		}
		a.api = c
		return c, nil
	}
	domain := a.cfg.Current
	if want != "" {
		var ok bool
		if domain, ok = a.cfg.find(want); !ok {
			f := &failure{code: exitSignIn, Title: say("You are not signed in to %s", want), Next: []step{{Command: Name + " login " + want}}}
			if a.talks {
				return a.signInNow(ctx, f, want)
			}
			return nil, f
		}
	}
	at := a.cfg.Companies[domain]
	if at == nil {
		if len(a.cfg.Companies) > 0 {
			return nil, &failure{code: exitUsage, Title: say("Which company?"), Detail: strings.Join(a.cfg.domains(), ", "), Next: []step{{Command: Name + " switch"}}}
		}
		f := &failure{code: exitSignIn, Title: say("You are not signed in"), Next: []step{{Command: Name + " login"}}}
		if a.talks {
			return a.signInNow(ctx, f, "")
		}
		return nil, f
	}
	a.api = &client{a: a, base: at.API, domain: domain, company: at, http: newHTTP()}
	return a.api, nil
}

// signInNow has the person sign in right where a command needs it, and the
// command goes on.
func (a *app) signInNow(ctx context.Context, why *failure, domain string) (*client, error) {
	a.tell("%s %s", a.paint(hue, "●"), why.Title)
	at, err := a.login(ctx, loginAsk{domain: domain})
	if err != nil {
		return nil, err
	}
	a.tell("")
	a.api = &client{a: a, base: a.cfg.Companies[at].API, domain: at, company: a.cfg.Companies[at], http: newHTTP()}
	return a.api, nil
}

var host = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]+)?$`)

// apiOf is where the API of a company answers: api.<domain>. A full address,
// as one copies it from the browser, does too.
func apiOf(what string) (base, domain string, err error) {
	what = strings.ToLower(strings.TrimSpace(what))
	if u, err := url.Parse("http://" + strings.TrimPrefix(what, "http://")); err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") {
		return "http://" + u.Host, u.Host, nil // a made-up cell on this computer
	}
	d := strings.TrimPrefix(strings.TrimPrefix(what, "https://"), "http://")
	d, _, _ = strings.Cut(d, "/")
	for _, page := range []string{"console.", "start.", "api.", "auth.", "assistant."} {
		if rest, ok := strings.CutPrefix(d, page); ok && strings.Contains(rest, ".") {
			d = rest
		}
	}
	if !host.MatchString(d) || !strings.Contains(d, ".") {
		return "", "", &failure{code: exitUsage, Title: say("%s is no address of a company", quote(what)), Detail: say("It is the part behind console. in the browser, such as example.com.")}
	}
	return "https://api." + d, d, nil
}

// cached is the short-lived token between two runs: it ends by itself after
// minutes, what renews it stays in the keychain.
type cached struct {
	Token string    `json:"token"`
	Until time.Time `json:"until"`
	User  string    `json:"user"`
}

func (c *client) cachePath() string {
	return filepath.Join(configDir(), "now", strings.NewReplacer("/", "_", ":", "_", "\\", "_").Replace(c.domain)+".json")
}

// bearer is the token of a call, renewed when it is about to end.
func (c *client) bearer(ctx context.Context) (string, error) {
	soon := c.a.now().Add(15 * time.Second)
	if c.token != "" && soon.Before(c.until) {
		return c.token, nil
	}
	if c.company == nil {
		return c.token, nil
	}
	var kept cached
	if b, err := os.ReadFile(c.cachePath()); c.token == "" && err == nil && json.Unmarshal(b, &kept) == nil && kept.User == c.company.User && soon.Before(kept.Until) {
		c.token, c.until = kept.Token, kept.Until
		return c.token, nil
	}
	err := c.renew(ctx)
	return c.token, err
}

func (c *client) renew(ctx context.Context) error {
	secret, err := c.a.secrets.get(c.domain)
	if err != nil {
		return c.signedOut(err)
	}
	if c.company.Machine {
		return c.asMachine(ctx, c.company.User, secret)
	}
	t, err := c.tokens(ctx, c.company.Token, url.Values{"grant_type": {"refresh_token"}, "client_id": {c.company.Client}, "refresh_token": {secret}})
	if err != nil {
		var f *failure
		if errors.As(err, &f) && f.status == http.StatusBadRequest {
			return c.signedOut(err)
		}
		return err
	}
	return c.keep(t)
}

func (c *client) signedOut(err error) error {
	return &failure{code: exitSignIn, status: http.StatusUnauthorized, Title: say("Your sign-in to %s has ended", c.domain), Raw: err.Error(), Next: []step{{Command: Name + " login " + c.domain}}}
}

// tokenAnswer is the identity's answer (RFC 6749).
type tokenAnswer struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"`
	Error   string `json:"error"`
	Why     string `json:"error_description"`
}

func (c *client) tokens(ctx context.Context, endpoint string, form url.Values) (*tokenAnswer, error) {
	if err := sameCompany(endpoint, c.base); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.unreachable(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var t tokenAnswer
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = json.Unmarshal(b, &t)
	if resp.StatusCode != http.StatusOK || t.Access == "" {
		status := resp.StatusCode
		if status == http.StatusUnauthorized {
			status = http.StatusBadRequest // Keycloak: wrong app password
		}
		return nil, &failure{status: status, code: exitSignIn, Title: say("The sign-in was refused"), Detail: safe(t.Why), Raw: fmt.Sprintf("%s: HTTP %d %s", endpoint, resp.StatusCode, t.Error)}
	}
	return &t, nil
}

// sameCompany holds what a cell says about its sign-in to the cell itself:
// both answer below one domain, over https.
func sameCompany(endpoint, base string) error {
	e, err := url.Parse(endpoint)
	b, _ := url.Parse(base)
	if err == nil && (e.Host == b.Host && e.Scheme == b.Scheme ||
		e.Scheme == "https" && strings.HasSuffix(e.Hostname(), "."+strings.TrimPrefix(b.Hostname(), "api."))) {
		return nil
	}
	return &failure{Title: say("The sign-in of this company is somewhere else"), Detail: say("It names an address outside its own domain, so nothing was sent there."), Raw: endpoint}
}

// keep holds on to a new sign-in.
func (c *client) keep(t *tokenAnswer) error {
	c.token, c.until = t.Access, c.a.now().Add(time.Duration(t.Expires)*time.Second)
	if c.company == nil {
		return nil
	}
	if t.Refresh != "" && !c.company.Machine {
		if err := c.a.secrets.set(c.domain, t.Refresh); err != nil {
			return err
		}
	}
	b, err := json.Marshal(cached{Token: c.token, Until: c.until, User: c.company.User})
	if err != nil {
		return err
	}
	return writePrivate(c.cachePath(), b)
}

// asMachine signs a program's account in with its app password.
func (c *client) asMachine(ctx context.Context, account, password string) error {
	at := ""
	if c.company != nil {
		at = c.company.Token
	} else {
		l, err := c.signInOf(ctx)
		if err != nil {
			return err
		}
		at = l.Token
	}
	t, err := c.tokens(ctx, at, url.Values{"grant_type": {"password"}, "client_id": {"cell-api"}, "username": {account}, "password": {password}, "scope": {"openid"}})
	if err != nil {
		return err
	}
	return c.keep(t)
}

// call makes one call of the API. body may be nil, a value for JSON, or an
// io.Reader. The answer comes as it is.
func (c *client) call(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	resp, err := c.send(ctx, method, path, body, "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, c.unreachable(err)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("null")
	}
	return b, nil
}

// send is call with the answer still to be read. It waits for a cell that
// updates itself or whose sign-in restarts (nothing of such a call was done),
// and has the person sign in again where the API wants it.
func (c *client) send(ctx context.Context, method, path string, body any, kind string) (*http.Response, error) {
	var sent []byte
	stream, streams := body.(io.Reader)
	if body != nil && !streams {
		var err error
		if sent, err = json.Marshal(body); err != nil {
			return nil, err
		}
		kind = "application/json"
	}
	again, until := false, c.a.now().Add(3*time.Minute)
	for {
		token, err := c.bearer(ctx)
		var resp *http.Response
		if err == nil {
			var r io.Reader
			if streams {
				r = stream
			} else if sent != nil {
				r = bytes.NewReader(sent)
			}
			req, bad := http.NewRequestWithContext(ctx, method, c.base+path, r)
			if bad != nil {
				return nil, bad
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Accept-Language", language)
			req.Header.Set("User-Agent", Name+"-cli")
			if kind != "" {
				req.Header.Set("Content-Type", kind)
			}
			began := time.Now()
			if resp, err = c.http.Do(req); err != nil {
				return nil, c.unreachable(err)
			}
			if c.a.debug {
				c.a.tell("%s", c.a.paint(dim, fmt.Sprintf("%s %s  %d  %s", method, path, resp.StatusCode, time.Since(began).Round(time.Millisecond))))
			}
			if resp.StatusCode < 400 {
				return resp, nil
			}
			err = refusal(resp)
		}
		var f *failure
		if !errors.As(err, &f) || streams {
			return nil, err
		}
		switch {
		case f.status == http.StatusServiceUnavailable && (f.Code == "updating" || f.Code == "sign-in-away") && c.a.now().Before(until):
			d := c.a.doing(f.Title)
			err := sleep(ctx, max(f.retryIn, time.Second))
			d.end()
			if err != nil {
				return nil, err
			}
		case f.status == http.StatusUnauthorized && !again && c.company != nil && f.maxAge == "" && f.code != exitSignIn:
			// Ended early, such as by a changed password: what renews it says.
			again, c.token = true, ""
			if err := c.renew(ctx); err != nil && !c.a.talks {
				return nil, err
			}
		case f.status == http.StatusUnauthorized && c.company != nil && !c.company.Machine && c.a.talks && !strings.HasSuffix(f.Code, "-closed") && f.Code != "account-locked":
			c.a.tell("%s %s", c.a.paint(hue, "●"), f.Title)
			if _, err := c.a.login(ctx, loginAsk{domain: c.domain, maxAge: f.maxAge}); err != nil {
				return nil, err
			}
			c.company, c.token, again = c.a.cfg.Companies[c.domain], "", true
		default:
			if f.status == http.StatusUnauthorized {
				f.code = exitSignIn
				if len(f.Next) == 0 {
					f.Next = []step{{Command: Name + " login " + c.domain}}
				}
			}
			return nil, f
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return errCanceled
	case <-time.After(d):
		return nil
	}
}

var maxAge = regexp.MustCompile(`max_age="?([0-9]+)`)

// refusal reads the API's Error.
func refusal(resp *http.Response) error {
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	f := &failure{status: resp.StatusCode}
	if json.Unmarshal(b, f) != nil || f.Title == "" {
		f = &failure{status: resp.StatusCode, Title: say("The platform gave no usable answer"), Detail: say("Mostly it restarts, which takes a minute or two."), Raw: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, safe(cut(string(b), 400)))}
	}
	f.Title, f.Detail, f.Raw = safe(f.Title), safe(f.Detail), safe(f.Raw)
	for i, n := range f.Next {
		f.Next[i].Text = safe(n.Text)
		if c, ok := commandOf[n.Operation]; ok {
			f.Next[i].Command = Name + " " + c
		}
	}
	if m := maxAge.FindStringSubmatch(resp.Header.Get("WWW-Authenticate")); m != nil {
		f.maxAge = m[1]
	}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
		f.retryIn = time.Duration(s) * time.Second
	}
	return f
}

func (c *client) unreachable(err error) error {
	if errors.Is(err, context.Canceled) {
		return errCanceled
	}
	return &failure{Title: say("%s does not answer", c.domain), Detail: say("Check the address and your connection. A company that works only in its own network needs you in it."), Raw: err.Error()}
}

// get reads into out and gives the answer as it came along.
func (c *client) get(ctx context.Context, path string, out any) (json.RawMessage, error) {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

func (c *client) do(ctx context.Context, method, path string, body, out any) (json.RawMessage, error) {
	raw, err := c.call(ctx, method, path, body)
	if err != nil || out == nil {
		return raw, err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, &failure{Title: say("This command is older than the platform"), Raw: err.Error(), Next: []step{{Command: Name + " update"}}}
	}
	return raw, nil
}

// at puts names into a path.
func at(path string, names ...string) string {
	for _, n := range names {
		i, j := strings.Index(path, "{"), strings.Index(path, "}")
		path = path[:i] + url.PathEscape(n) + path[j+1:]
	}
	return path
}

// with adds the parameters that hold something.
func with(path string, pairs ...string) string {
	q := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			q.Set(pairs[i], pairs[i+1])
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}
