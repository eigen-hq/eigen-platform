package cli

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type caller struct {
	Username string   `json:"username"`
	Role     string   `json:"role"`
	Groups   []string `json:"groups"`
}

// signIn is what the API says about how people sign in (login).
type signIn struct {
	Authorize string `json:"authorizationEndpoint"`
	Token     string `json:"tokenEndpoint"`
	Client    string `json:"clientId"`
	Redirect  string `json:"redirectUri"`
	Scope     string `json:"scope"`
	Company   string `json:"company"`
}

// loginAsk is one sign-in: to which company, how fresh (RFC 9470), and
// whether a browser can open here.
type loginAsk struct {
	domain, maxAge, account string
	noBrowser               bool
	// stay: from now on commands work with this company.
	stay bool
}

func (c *client) signInOf(ctx context.Context) (*signIn, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v0/login?client=cli", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Language", language)
	resp, err := c.http.Do(req)
	if err != nil {
		f := c.unreachable(err).(*failure)
		return nil, f
	}
	if resp.StatusCode != http.StatusOK {
		return nil, refusal(resp)
	}
	defer func() { _ = resp.Body.Close() }()
	var l signIn
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&l) != nil || l.Token == "" {
		return nil, &failure{Title: say("No platform answers at %s", c.domain), Detail: say("It is the part behind console. in the browser, such as example.com.")}
	}
	return &l, nil
}

func (a *app) loginCmd() *cobra.Command {
	var ask loginAsk
	c := &cobra.Command{Use: "login [company]", Short: say("Sign in to your company"), Args: takes(1),
		Long: say("Sign in with your account in the browser. The sign-in stays in the keychain of this computer.\nA program signs in with the name of its account; its app password comes from the input, never as an option."),
		Example: Name + " login example.com\n" +
			"printf %s \"$PASSWORD\" | " + Name + " login example.com --account ci",
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			if a.cfg, err = loadConfig(); err != nil {
				return err
			}
			if len(args) > 0 {
				ask.domain = args[0]
			}
			if ask.domain = cmp.Or(ask.domain, a.company, env("COMPANY")); ask.domain == "" && !a.talks {
				return missing(cmd, say("company"))
			}
			ask.stay = true
			at, err := a.login(cmd.Context(), ask)
			if err != nil {
				return err
			}
			return a.own(a.companyView(at), func() error { a.hint(Name + " status"); return nil })
		}}
	c.Flags().StringVar(&ask.account, "account", "", say("Sign in as an account for programs"))
	c.Flags().BoolVar(&ask.noBrowser, "no-browser", false, say("Show the address instead of opening it, for a computer without a browser"))
	return ops(c, "login", "whoami")
}

// login signs in and says to which company.
func (a *app) login(ctx context.Context, ask loginAsk) (string, error) {
	if ask.domain == "" {
		ask.domain = a.cfg.Current
		if err := a.ask(huh.NewInput().Title(say("Which company?")).Description(say("The part behind console. in your browser")).Placeholder("example.com").Value(&ask.domain).
			Validate(func(s string) error { _, _, err := apiOf(s); return err })); err != nil {
			return "", err
		}
	}
	base, domain, err := apiOf(ask.domain)
	if err != nil {
		return "", err
	}
	c := &client{a: a, base: base, domain: domain, http: newHTTP()}
	l, err := c.signInOf(ctx)
	if err != nil {
		return "", err
	}
	at := &company{API: base, Token: l.Token, Client: l.Client, Name: safe(l.Company), User: ask.account, Machine: ask.account != ""}
	var t *tokenAnswer
	if at.Machine {
		password, err := a.secret(say("App password of %s", ask.account))
		if err != nil {
			return "", err
		}
		if t, err = c.tokens(ctx, l.Token, url.Values{"grant_type": {"password"}, "client_id": {"cell-api"}, "username": {ask.account}, "password": {password}, "scope": {"openid"}}); err != nil {
			return "", err
		}
		t.Refresh = password
	} else {
		if l.Client == "cell-console" {
			return "", &failure{Title: say("The platform at %s is too old for this command", domain), Detail: say("It updates by itself, mostly within a day.")}
		}
		if t, err = a.inBrowser(ctx, c, l, ask); err != nil {
			return "", err
		}
	}
	// Who it is shows whether the sign-in works before anything is kept.
	c.token, c.until = t.Access, a.now().Add(time.Duration(t.Expires)*time.Second)
	var me caller
	if _, err := c.get(ctx, "/v0/whoami", &me); err != nil {
		return "", err
	}
	at.User = me.Username
	if err := a.secrets.set(domain, t.Refresh); err != nil {
		return "", err
	}
	a.cfg.Companies[domain] = at
	if ask.stay || a.cfg.Current == "" {
		a.cfg.Current = domain
	}
	if err := a.cfg.save(); err != nil {
		return "", err
	}
	c.company = at
	keep := *t
	keep.Refresh = ""
	if err := c.keep(&keep); err != nil {
		return "", err
	}
	if !a.json {
		a.done(say("Signed in to %s as %s", a.paint(bold, cmp.Or(at.Name, domain)), me.Username))
	}
	return domain, nil
}

// secret reads one line nobody sees: typed, or from a pipe.
func (a *app) secret(what string) (string, error) {
	var s string
	if a.talks {
		if err := a.ask(huh.NewInput().Title(what).EchoMode(huh.EchoModePassword).Value(&s)); err != nil {
			return "", err
		}
	} else {
		s, _ = bufio.NewReader(io.LimitReader(a.in, 1<<16)).ReadString('\n')
	}
	if s = strings.TrimRight(s, "\r\n"); s == "" {
		return "", &failure{code: exitUsage, Title: say("Missing: %s", what), Detail: say("Give it to the command through its input.")}
	}
	return s, nil
}

// inBrowser is the sign-in for programs on people's computers (RFC 8252):
// authorization code with PKCE, and the code comes back to this computer
// only. Where no browser can open, the page shows the code to copy.
func (a *app) inBrowser(ctx context.Context, c *client, l *signIn, ask loginAsk) (*tokenAnswer, error) {
	if !a.talks {
		return nil, &failure{code: exitSignIn, Title: say("Somebody has to sign in in the browser"), Next: []step{{Text: say("A program signs in with an account of its own:"), Command: Name + " login " + c.domain + " --account <" + say("name") + ">"}}}
	}
	if err := sameCompany(l.Authorize, c.base); err != nil {
		return nil, err
	}
	verifier, state := rand.Text()+rand.Text(), rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {l.Client}, "response_type": {"code"}, "scope": {l.Scope}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "ui_locales": {language}}
	if ask.maxAge != "" {
		q.Set("max_age", ask.maxAge)
	}
	page := func(redirect string) string {
		q.Set("redirect_uri", redirect)
		return l.Authorize + "?" + q.Encode()
	}
	exchange := func(code, redirect string) (*tokenAnswer, error) {
		return c.tokens(ctx, l.Token, url.Values{"grant_type": {"authorization_code"}, "client_id": {l.Client}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirect}})
	}

	if !ask.noBrowser && os.Getenv("SSH_CONNECTION") == "" {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		defer func() { _ = ln.Close() }()
		back := "http://" + ln.Addr().String() + "/"
		if a.open(page(back)) == nil {
			d := a.doing(say("Sign in to %s in the browser", c.domain))
			defer d.end()
			code, err := comesBack(ctx, ln, state)
			if err != nil {
				return nil, err
			}
			return exchange(code, back)
		}
	}
	a.tell("%s\n\n%s\n", say("Open this address on any computer and sign in:"), page(l.Redirect))
	var code string
	if err := a.ask(huh.NewInput().Title(say("The code from the page")).EchoMode(huh.EchoModePassword).Value(&code)); err != nil {
		return nil, err
	}
	return exchange(strings.TrimSpace(code), l.Redirect)
}

//go:embed signedin.html
var signedInPage string

// comesBack waits for the browser to bring the code of this very sign-in.
func comesBack(ctx context.Context, ln net.Listener, state string) (string, error) {
	type back struct {
		code string
		err  error
	}
	got := make(chan back, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// Another page's guess, or a favicon: not ours.
		if r.URL.Path != "/" || q.Get("state") != state {
			http.NotFound(w, r)
			return
		}
		b, title, text := back{code: q.Get("code")}, say("You are signed in"), say("Go back to the terminal. You can close this page.")
		if b.code == "" {
			b.err = &failure{code: exitSignIn, Title: say("The sign-in did not go through"), Raw: q.Get("error") + " " + q.Get("error_description")}
			title, text = b.err.Error(), say("Try again in the terminal.")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = fmt.Fprint(w, strings.NewReplacer("{{lang}}", language, "{{title}}", title, "{{text}}", text).Replace(signedInPage))
		select {
		case got <- b:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	select {
	case b := <-got:
		return b.code, b.err
	case <-ctx.Done():
		return "", errCanceled
	case <-time.After(10 * time.Minute):
		return "", &failure{code: exitSignIn, Title: say("Nobody signed in within ten minutes"), Next: []step{{Command: Name + " login"}}}
	}
}

func (a *app) logoutCmd() *cobra.Command {
	return ops(&cobra.Command{Use: "logout [company]", Short: say("Sign out"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) (err error) {
		if a.cfg, err = loadConfig(); err != nil {
			return err
		}
		domain := a.cfg.Current
		if want := cmp.Or(strings.Join(args, ""), a.company); want != "" {
			var ok bool
			if domain, ok = a.cfg.find(want); !ok {
				return &failure{code: exitUsage, Title: say("You are not signed in to %s", want), Detail: strings.Join(a.cfg.domains(), ", ")}
			}
		}
		at := a.cfg.Companies[domain]
		if at == nil {
			return a.nothing(say("You are not signed in"))
		}
		c := &client{a: a, base: at.API, domain: domain, company: at, http: newHTTP()}
		// The platform ends the sign-in too; out of reach, it stays forgotten here.
		if secret, err := a.secrets.get(domain); err == nil && !at.Machine {
			end := strings.TrimSuffix(at.Token, "/token") + "/logout"
			if sameCompany(end, at.API) == nil {
				resp, err := c.http.PostForm(end, url.Values{"client_id": {at.Client}, "refresh_token": {secret}})
				if err == nil {
					_ = resp.Body.Close()
				}
				if (err != nil || resp.StatusCode >= 400) && !a.json {
					a.tell("%s %s", a.paint(care, "!"), say("%s could not be told. The sign-in is gone from this computer and ends there by itself.", domain))
				}
			}
		}
		if err := errors.Join(a.secrets.drop(domain), dropFile(c.cachePath())); err != nil {
			return err
		}
		was := a.companyView(domain)
		was.Current = false
		delete(a.cfg.Companies, domain)
		// Which one comes next is for the person to say.
		if left := a.cfg.domains(); len(left) == 1 {
			a.cfg.Current = left[0]
		} else if a.cfg.Current == domain {
			a.cfg.Current = ""
		}
		if err := a.cfg.save(); err != nil {
			return err
		}
		return a.own(was, func() error { a.done(say("Signed out of %s", cmp.Or(at.Name, domain))); return nil })
	}})
}

func dropFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// companyView is a company one is signed in to, for programs.
type companyView struct {
	Company string `json:"company"`
	Name    string `json:"name"`
	User    string `json:"username"`
	Current bool   `json:"current"`
}

func (a *app) companyView(domain string) companyView {
	at := a.cfg.Companies[domain]
	return companyView{Company: domain, Name: at.Name, User: at.User, Current: domain == a.cfg.Current}
}

func (a *app) switchCmd() *cobra.Command {
	return &cobra.Command{Use: "switch [company]", Short: say("Change to another company"), Args: takes(1), ValidArgsFunction: a.completeCompanies, RunE: func(cmd *cobra.Command, args []string) (err error) {
		if a.cfg, err = loadConfig(); err != nil {
			return err
		}
		all := a.cfg.domains()
		to := ""
		switch {
		case len(args) > 0:
			var ok bool
			if to, ok = a.cfg.find(args[0]); !ok {
				return &failure{code: exitSignIn, Title: say("You are not signed in to %s", args[0]), Next: []step{{Command: Name + " login " + args[0]}}}
			}
		case len(all) < 2 || !a.talks:
			views := []companyView{}
			for _, d := range all {
				views = append(views, a.companyView(d))
			}
			return a.own(views, func() error {
				for _, d := range all {
					_, _ = fmt.Fprintln(a.out, d)
				}
				if len(all) < 2 && a.talks {
					a.hint(Name + " login <" + say("company") + ">")
				}
				return nil
			})
		default:
			var options []huh.Option[string]
			for _, d := range all {
				label := d
				if n := a.cfg.Companies[d].Name; n != "" {
					label = n + "  " + d
				}
				options = append(options, huh.NewOption(label, d).Selected(d == a.cfg.Current))
			}
			if to, err = choose(a, say("Which company?"), options); err != nil {
				return err
			}
		}
		a.cfg.Current = to
		if err := a.cfg.save(); err != nil {
			return err
		}
		return a.own(a.companyView(to), func() error {
			a.done(say("You now work with %s", a.paint(bold, cmp.Or(a.cfg.Companies[to].Name, to))))
			return nil
		})
	}}
}

func (a *app) whoamiCmd() *cobra.Command {
	return ops(&cobra.Command{Use: "whoami", Short: say("Who you are signed in as"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var me caller
		raw, err := c.get(cmd.Context(), "/v0/whoami", &me)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			a.facts(say("Account"), me.Username, say("Company"), c.domain, say("Role"), me.Role, say("Groups"), strings.Join(me.Groups, ", "))
			return nil
		})
	}}, "whoami")
}
