package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Apps is the listener apps send through (E-341): port AppsPort inside the
// cell, plain like Internal (traffic between machines is WireGuard), but
// only after the login of the app's own, which may send only as the app's
// address. It offers AUTH LOGIN only: Go's PLAIN client, which Forgejo
// uses, refuses to send a password without TLS.
const (
	Apps     = "apps"
	AppsPort = 2525
)

// appMarker starts the description of an app's account: our build of the
// server refuses externalId, an enterprise field (E-208). People's
// accounts carry their name there, which Create keeps from starting so.
const appMarker = "cell-app:"

// Login is an app's own login on the mail server. Secret is set only when
// the password is new.
type Login struct {
	Address    string
	PasswordID string
	Secret     string
}

// Reserved are the names the server or the cell needs for itself: cell@
// sends the cell's mail, postmaster@ and abuse@ are for other mail servers
// (RFC 5321, RFC 2142) and reach the admins (E-273). admin@,
// administrator@, hostmaster@, postmaster@ and webmaster@ are kept so no
// person or app but the admins receives CA domain-validation mail
// (CA/Browser Forum BR 3.2.2.4.4).
var Reserved = []string{"abuse", "admin", "administrator", "cell", "hostmaster", "mailer-daemon", "noreply", "postmaster", "root", "webmaster"}

// ErrTaken: the name is a person's mailbox, a list or kept for the server.
var ErrTaken = errors.New("the address is a person's mailbox or kept for the mail server")

// AppLogin makes sure app has an account of its own on the mail domain and
// a password; have is the password the app holds. While the account has
// it, nothing changes; else the account's passwords are revoked and a new
// one is made, which only this answer holds.
func (c *Client) AppLogin(ctx context.Context, app, have string) (Login, error) {
	return c.login(ctx, app, appMarker+app, have)
}

// AssistantLogin is AppLogin for a person's assistant (E-505): its account
// receives mail, but only from person (their addresses), and sends only to
// them. A change of the addresses takes effect at once.
func (c *Client) AssistantLogin(ctx context.Context, app string, person []string, have string) (Login, error) {
	if len(person) == 0 {
		return Login{}, errors.New("mail server: an assistant needs its person's address")
	}
	for _, a := range person {
		if err := CheckAddress(a); err != nil {
			return Login{}, err
		}
	}
	return c.login(ctx, app, assistantMarker+app+" "+strings.ToLower(strings.Join(person, " ")), have)
}

// login makes sure app has an account with description and a password.
func (c *Client) login(ctx context.Context, app, description, have string) (Login, error) {
	if slices.Contains(Reserved, app) {
		return Login{}, ErrTaken
	}
	a, err := c.appAccount(ctx, app)
	if err != nil {
		return Login{}, err
	}
	if a == nil {
		domain, err := c.domainID(ctx)
		if err != nil {
			return Login{}, err
		}
		if _, err := c.create(ctx, "Account", map[string]any{"@type": "User", "name": app, "domainId": domain,
			"description": description}); err != nil {
			if errors.Is(err, ErrExists) {
				return Login{}, ErrTaken
			}
			return Login{}, err
		}
		if a, err = c.appAccount(ctx, app); err != nil {
			return Login{}, err
		}
		if a == nil {
			return Login{}, errors.New("mail server: the app's account is not there after it was made")
		}
		if err := c.noReply(ctx); err != nil {
			return Login{}, err
		}
	} else if a.Description != description {
		// The person's addresses changed: the rules follow at once.
		if _, err := c.set(ctx, "Account", map[string]any{"update": map[string]any{a.ID: map[string]any{"description": description}}}); err != nil {
			return Login{}, err
		}
		if err := c.noReply(ctx); err != nil {
			return Login{}, err
		}
	}
	login := Login{Address: a.Address}
	var ids []string
	for _, p := range a.mailbox().Passwords {
		ids = append(ids, p.ID)
	}
	if have != "" && slices.Contains(ids, have) {
		login.PasswordID = have
		return login, nil
	}
	// The old ones go first: a password that fails to arrive is made again.
	if len(ids) > 0 {
		if _, err := c.set(ctx, "AppPassword", map[string]any{"accountId": a.ID, "destroy": ids}); err != nil {
			return Login{}, err
		}
	}
	r, err := c.set(ctx, "AppPassword", map[string]any{"accountId": a.ID, "create": map[string]any{"p": map[string]any{"description": "cell"}}})
	if err != nil {
		return Login{}, err
	}
	var made struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(r.Created["p"], &made); err != nil || made.ID == "" || made.Secret == "" {
		return Login{}, errors.New("mail server: AppPassword: created without an id or secret")
	}
	login.PasswordID, login.Secret = made.ID, made.Secret
	return login, nil
}

// RemoveApp deletes the app's account, its password and the mail it got;
// an app without one has nothing to remove.
func (c *Client) RemoveApp(ctx context.Context, app string) error {
	a, err := c.appAccount(ctx, app)
	if errors.Is(err, ErrTaken) || errors.Is(err, ErrNotReady) {
		// A person's name or no domain yet: the app never had an account.
		return nil
	}
	if err != nil || a == nil {
		return err
	}
	if _, err = c.set(ctx, "Account", map[string]any{"destroy": []string{a.ID}}); err != nil {
		return err
	}
	return c.noReply(ctx)
}

// appAccount is the app's account on the mail domain, nil without one;
// ErrTaken when the name is a person's.
func (c *Client) appAccount(ctx context.Context, app string) (*account, error) {
	domain, err := c.domainID(ctx)
	if err != nil {
		return nil, err
	}
	if domain == "" {
		return nil, ErrNotReady
	}
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return nil, err
	}
	for _, a := range all {
		if a.Name != app || a.DomainID != domain {
			continue
		}
		if a.Description != appMarker+app && !strings.HasPrefix(a.Description, assistantMarker+app+" ") {
			return nil, ErrTaken
		}
		return &a, nil
	}
	return nil, nil
}

// isApp: an app's or an assistant's account, not a person's mailbox.
func (a account) isApp() bool {
	return strings.HasPrefix(a.Description, appMarker) || a.isAssistant()
}

// assistantMarker starts the description of an assistant's account
// (E-505), its person's addresses after its name: "cell-assistant:<app>
// <address> ...".
const assistantMarker = "cell-assistant:"

func (a account) isAssistant() bool {
	return strings.HasPrefix(a.Description, assistantMarker)
}

// assistantMail is what the mail server lets an assistant's account do.
type assistantMail struct {
	login, address string
	person         []string
}

// assistants are the assistants' accounts, sorted by address.
func (c *Client) assistants(ctx context.Context) ([]assistantMail, error) {
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return nil, err
	}
	var out []assistantMail
	for _, a := range all {
		f := strings.Fields(strings.TrimPrefix(a.Description, assistantMarker))
		if !a.isAssistant() || a.Address == "" || len(f) < 2 {
			continue
		}
		out = append(out, assistantMail{login: a.Name, address: strings.ToLower(a.Address), person: f[1:]})
	}
	slices.SortFunc(out, func(x, y assistantMail) int { return strings.Compare(x.address, y.address) })
	return out, nil
}

// fromScript is the system Sieve script every session with a login runs
// at DATA, apps' and people's alike: the login binds the envelope sender
// (mustMatchSender), this binds the From header people see to it, one
// address only, so nobody with a login writes as another address of the
// domain under the domain's DKIM signature (E-341). The server lets the
// readers of a shared mailbox use its address too; this lets only those
// of them send as it whom the platform allows (E-573).
const fromScript = "own-from"

const fromDescription = "Mail only from the address of the login (E-341), or a shared one it may send as (E-573)"

func fromSieve(shared []sharedSenders) string {
	s := `require ["variables", "envelope", "reject", "relational", "comparator-i;ascii-numeric"];
if anyof (address :all :count "ne" :comparator "i;ascii-numeric" "from" "1",
          not address :all :comparator "i;unicode-casemap" :is "from" "${envelope.from}") {
    reject "550 5.7.1 Mail goes out only from the address you log in with, in the From header too.";
}
`
	for _, x := range shared {
		refuse := `reject "550 5.7.1 Only the people allowed to send as ` + x.address + ` do; ask an admin.";`
		s += `if envelope :all :comparator "i;unicode-casemap" :is "from" ` + sieveQuote(x.address) + ` {
`
		if len(x.senders) == 0 {
			s += "    " + refuse + "\n}\n"
			continue
		}
		s += `    if not string :comparator "i;unicode-casemap" :is "${env.authenticated_as}" ` + sieveList(x.senders) + ` {
        ` + refuse + `
    }
}
`
	}
	return s
}

// noReplyScript refuses mail to an app's address while the sender is still
// connected (E-341): an app only sends, and nobody reads its account. At
// RCPT TO, the sending server tells its user; a bounce of ours after the
// fact would go to forged senders too (backscatter) and risk the cell's
// address on a blocklist. Every session runs it (MtaStageRcpt), so a
// person on the cell who replies hears it from their mail app at once.
const noReplyScript = "app-no-reply"

// noReplySieve refuses mail to addrs, the apps' addresses, and keeps each
// assistant to its person (E-505): its login writes to them alone, and
// mail to it comes from them alone.
func noReplySieve(addrs []string, as []assistantMail) string {
	s := `require ["envelope", "reject", "variables"];` + "\n"
	if len(addrs) > 0 {
		s += `if envelope :all :comparator "i;unicode-casemap" :is "to" ` + sieveList(addrs) + ` {
    reject "550 5.1.1 ${envelope.to} only sends an app's notifications: nobody reads mail to it.";
}
`
	}
	for _, a := range as {
		s += `if string :comparator "i;unicode-casemap" :is "${env.authenticated_as}" ` + sieveList([]string{a.login, a.address}) + ` {
    if not envelope :all :comparator "i;unicode-casemap" :is "to" ` + sieveList(a.person) + ` {
        reject "550 5.7.1 ` + a.address + ` writes only to its person.";
    }
}
if envelope :all :comparator "i;unicode-casemap" :is "to" ` + sieveQuote(a.address) + ` {
    if not envelope :all :comparator "i;unicode-casemap" :is "from" ` + sieveList(a.person) + ` {
        reject "550 5.7.1 ` + a.address + ` takes mail from its person only.";
    }
}
`
	}
	return s
}

// assistantInScript checks mail from other servers to an assistant at
// DATA (E-505): its From header is its person's, and their mail provider
// signed it (DMARC). Mail over a login is checked by fromScript.
const assistantInScript = "assistant-in"

func assistantInSieve(as []assistantMail) string {
	s := `require ["envelope", "reject", "variables"];` + "\n"
	for _, a := range as {
		s += `if envelope :all :comparator "i;unicode-casemap" :is "to" ` + sieveQuote(a.address) + ` {
    if anyof (not string :is "${env.dmarc.result}" "pass",
              not address :all :comparator "i;unicode-casemap" :is "from" ` + sieveList(a.person) + `) {
        reject "550 5.7.1 ` + a.address + ` takes mail from its person only, signed by their mail provider (DMARC).";
    }
}
`
	}
	return s
}

// CheckAddress refuses an address that could leave its string in the
// Sieve rules or in an assistant's account description: a quote, a
// backslash, a space, a control character or a variable ("${").
func CheckAddress(a string) error {
	if strings.ContainsFunc(a, func(r rune) bool { return r == '"' || r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) }) ||
		strings.Contains(a, "${") {
		return fmt.Errorf("the mail address %q holds a quote, a backslash, a space, a control character or \"${\": "+
			"the mail server cannot match it; change it in the person's account", a)
	}
	return nil
}

// sieveQuote is s as a Sieve quoted string (RFC 5228 2.4.2).
func sieveQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// sieveList is a Sieve string list.
func sieveList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = sieveQuote(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// appAddresses are the addresses of the apps' accounts, sorted.
func (c *Client) appAddresses(ctx context.Context) ([]string, error) {
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return nil, err
	}
	var addrs []string
	for _, a := range all {
		if a.isApp() && !a.isAssistant() && a.Address != "" {
			addrs = append(addrs, strings.ToLower(a.Address))
		}
	}
	slices.Sort(addrs)
	return addrs, nil
}

// noReply puts the script noReplyScript on the apps' addresses now, for an
// app's account just made or removed, and reloads the settings when it
// changed; Setup keeps it so on every pass, after a domain switch too.
func (c *Client) noReply(ctx context.Context) error {
	changed, err := c.ensureMailScripts(ctx)
	if err != nil || !changed {
		return err
	}
	return c.action(ctx, "ReloadSettings")
}

// ensureMailScripts keeps the scripts that follow the apps', the
// assistants' and the shared mailboxes' accounts and says whether one
// changed.
func (c *Client) ensureMailScripts(ctx context.Context) (bool, error) {
	addrs, err := c.appAddresses(ctx)
	if err != nil {
		return false, err
	}
	as, err := c.assistants(ctx)
	if err != nil {
		return false, err
	}
	_, groups, people, err := c.groups(ctx)
	if err != nil {
		return false, err
	}
	c.mu.Lock()
	access := c.access
	c.mu.Unlock()
	changed := false
	for _, x := range []struct {
		name, description, contents string
		// missingOnly: a client that does not know who sends as the
		// shared mailboxes (the operator's, or the API's before it said)
		// writes the rule only where none is, refusing every shared
		// address, and never overwrites the one the API keeps.
		missingOnly bool
	}{
		{fromScript, fromDescription, fromSieve(sendersOf(groups, people, access)), access == nil},
		{noReplyScript, "No mail to apps' addresses (E-341), assistants to their person alone (E-505)", noReplySieve(addrs, as), false},
		{assistantInScript, "Mail from other servers to an assistant: its person's, DMARC passed (E-505)", assistantInSieve(as), false},
		{laterScript, "Mail put off while the cell moves (E-630)", laterSieve, false},
	} {
		ch, err := c.ensureScript(ctx, x.name, x.description, x.contents, x.missingOnly)
		if err != nil {
			return false, err
		}
		changed = changed || ch
	}
	return changed, nil
}

// ensureScript keeps the system Sieve script name as it should be and says
// whether it changed it; with missingOnly it only makes a missing one.
func (c *Client) ensureScript(ctx context.Context, name, description, contents string, missingOnly bool) (bool, error) {
	var scripts []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Contents string `json:"contents"`
		IsActive bool   `json:"isActive"`
	}
	if err := c.list(ctx, "SieveSystemScript", nil, &scripts); err != nil {
		return false, err
	}
	want := map[string]any{"name": name, "description": description, "contents": contents, "isActive": true}
	for _, x := range scripts {
		if x.Name != name {
			continue
		}
		// The server keeps a script without the white space around it.
		if strings.TrimSpace(x.Contents) == strings.TrimSpace(contents) && x.IsActive || missingOnly {
			return false, nil
		}
		_, err := c.set(ctx, "SieveSystemScript", map[string]any{"update": map[string]any{x.ID: want}})
		return true, err
	}
	_, err := c.create(ctx, "SieveSystemScript", want)
	return true, err
}
