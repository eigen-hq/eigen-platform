package stalwart

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Files in the mail server's pod (deploy/base/mail.yaml).
const (
	dkimKey  = "/etc/stalwart-dkim/key"
	tlsCert  = "/etc/stalwart-tls/tls.crt"
	tlsKey   = "/etc/stalwart-tls/tls.key"
	selector = "mail"
)

// Internal is the listener the cell's own services send through: port 587,
// plain, no login, reachable only from cell-system (E-84, E-120).
const Internal = "internal"

// ErrNoCertificate: the certificate's Secret (mail-tls, or the cell's
// wildcard, E-604) is not there yet, so mail clients see
// the server's own certificate. Setup tries again on its next pass.
var ErrNoCertificate = errors.New("no certificate yet")

// rules are the server's expressions for mail through Internal: it may
// relay without a login, is signed with DKIM and skips the spam filter.
// Mail clients may log in on every port once TLS is on, port 25 too, as
// most hosts allow: Apple Mail picks 25 first and sends without a login
// where 25 offers none (E-150). A ban for failed logins ends after an hour
// instead of never: one phone with an old password would otherwise lock a
// whole office behind one address out for good (E-250). The other bans (a
// scanner, a guesser of addresses, connections held open) end after a day,
// for the same reason: whoever goes on is out again at once (E-952). Whoever logs in
// sends only from that address, in the From header too (E-341). Each night
// the server writes a consistent copy of its store to backup/ of its volume,
// which the operator puts into the backup target (E-276); copySchedule says
// when. The rest keeps Stalwart's defaults.
type rule struct {
	typ, prop string
	value     string
}

var rules = []rule{
	{"MtaStageAuth", "saslMechanisms", `{"match":{"0":{"if":"listener == 'apps'","then":"[login]"},"1":{"if":"is_tls","then":"[plain, login, oauthbearer, xoauth2]"}},"else":"false"}`},
	{"MtaStageAuth", "require", `{"match":{"0":{"if":"listener == 'internal'","then":"false"}},"else":"local_port != 25"}`},
	{"MtaStageRcpt", "allowRelaying", `{"match":{"0":{"if":"listener == 'internal'","then":"true"}},"else":"!is_empty(authenticated_as)"}`},
	{"MtaStageData", "dkimSignDomain", `{"match":{"0":{"if":"is_local_domain(sender_domain) && (!is_empty(authenticated_as) || listener == 'internal')","then":"sender_domain"}},"else":"false"}`},
	{"MtaStageData", "script", `{"match":{"0":{"if":"!is_empty(authenticated_as)","then":"'` + fromScript + `'"},"1":{"if":"listener != 'internal'","then":"'` + assistantInScript + `'"}},"else":"false"}`},
	{"MtaStageData", "enableSpamFilter", `{"match":{"0":{"if":"listener == 'internal'","then":"false"}},"else":"is_empty(authenticated_as)"}`},
	{"Security", "authBanPeriod", `3600000`},
	{"Security", "scanBanPeriod", `86400000`},
	{"Security", "abuseBanPeriod", `86400000`},
	{"Security", "loiterBanPeriod", `86400000`},
	{"DataRetention", "backupTarget", `{"@type":"FileSystem","path":"/var/lib/stalwart/backup"}`},
	// The spam filter's rules, pinned like an image (E-549); upstream's
	// default is the latest release.
	{"SpamSettings", "spamFilterRulesUrl", `"https://github.com/stalwartlabs/spam-filter/releases/download/v3.0.5/spam-filter-rules.json.gz"`},
}

// openLookups are the outside lists the spam filter may use (E-549): only
// those whose terms let a hosting provider use them without an account.
// The disposable-email-domains list is MIT-licensed; the DNS blocklists and
// the phishing feeds allow only non-commercial or registered use, or state
// no terms.
var openLookups = []string{"stwt_disposable_domains"}

// ensureOutside switches off what would reach services the cell may not use
// (guardrail 12, E-549): the server's web UI, which nobody is served and
// which it would fetch from GitHub with code under Stalwart's enterprise
// license, every DNS blocklist but the reputation lists an admin switched
// on (E-553), and every HTTP list but openLookups. A rules update keeps an
// object's switch, but a list it adds arrives on, so every pass checks them
// all.
func (c *Client) ensureOutside(ctx context.Context) (bool, error) {
	changed := false
	for _, t := range []struct {
		typ   string
		props []string
	}{{"Application", []string{"enable"}}, {"SpamDnsblServer", []string{"enable", "name", "zone", "tag"}}, {"HttpLookup", []string{"enable", "namespace"}}} {
		var objs []map[string]any
		if err := c.list(ctx, t.typ, map[string]any{"properties": t.props}, &objs); err != nil {
			return changed, err
		}
		if t.typ == "SpamDnsblServer" {
			more, err := c.ensureReputation(ctx, objs)
			changed = changed || more
			if err != nil {
				return changed, err
			}
		}
		off := map[string]any{}
		for _, o := range objs {
			ns, _ := o["namespace"].(string)
			name, _ := o["name"].(string)
			if o["enable"] == true && !slices.Contains(openLookups, ns) && !strings.HasPrefix(name, repPrefix) {
				off[o["id"].(string)] = map[string]any{"enable": false}
			}
		}
		if len(off) == 0 {
			continue
		}
		if _, err := c.set(ctx, t.typ, map[string]any{"update": off}); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// copySchedule is the rule for when the server writes its nightly copy: at,
// in UTC, the server's own clock (E-426).
func copySchedule(at time.Time) rule {
	return rule{"DataRetention", "backupSchedule", fmt.Sprintf(`{"@type":"Daily","hour":%d,"minute":%d}`, at.Hour(), at.Minute())}
}

// Setup brings the server to the cell's settings, creating or changing only
// what differs: the domain, its host name, DKIM with the installer's key,
// the internal and the apps' listener, the rules, the relay for apps'
// mail and the certificate, and reloads the
// settings until a reload after the last change worked. A new listener
// binds when the server starts next (the pod's liveness probe). It returns
// ErrNoCertificate, after all else is done, while the certificate is
// missing.
func (c *Client) Setup(ctx context.Context) error {
	c.setup.Lock()
	defer c.setup.Unlock()
	name := c.domain()
	ds, err := c.domains(ctx)
	if err != nil {
		return err
	}
	domain := ds.id(name)
	switch {
	case domain != "":
	case len(ds) == 1:
		// The cell moved to another domain (E-151), or the admin chose a
		// mail domain of the company's own (E-340): the one mail domain
		// takes the new name, and the mailboxes on it follow.
		domain = ds[0].ID
		if _, err := c.set(ctx, "Domain", map[string]any{"update": map[string]any{domain: map[string]any{"name": name}}}); err != nil {
			return err
		}
		c.settled = false
	default:
		manual := map[string]any{"@type": "Manual"}
		if domain, err = c.create(ctx, "Domain", map[string]any{"name": name,
			"certificateManagement": manual, "dkimManagement": manual, "dnsManagement": manual}); err != nil {
			return err
		}
		c.settled = false
	}

	var dkims []struct {
		DomainID, Selector string
	}
	if err := c.list(ctx, "DkimSignature", map[string]any{"properties": []string{"domainId", "selector"}}, &dkims); err != nil {
		return err
	}
	if !slices.ContainsFunc(dkims, func(d struct{ DomainID, Selector string }) bool {
		return d.DomainID == domain && d.Selector == selector
	}) {
		if _, err := c.create(ctx, "DkimSignature", map[string]any{"@type": "Dkim1RsaSha256", "domainId": domain, "selector": selector,
			"privateKey": map[string]any{"@type": "File", "filePath": dkimKey}}); err != nil {
			return err
		}
		c.settled = false
	}

	var listeners []struct{ Name string }
	if err := c.list(ctx, "NetworkListener", map[string]any{"properties": []string{"name"}}, &listeners); err != nil {
		return err
	}
	for _, l := range []struct{ name, bind string }{{Internal, "[::]:587"}, {Apps, fmt.Sprintf("[::]:%d", AppsPort)}} {
		if slices.ContainsFunc(listeners, func(x struct{ Name string }) bool { return x.Name == l.name }) {
			continue
		}
		if _, err := c.create(ctx, "NetworkListener", map[string]any{"name": l.name, "protocol": "smtp",
			"bind": map[string]bool{l.bind: true}, "useTls": false}); err != nil {
			return err
		}
		c.settled = false
	}

	// Before the rules: they name the scripts.
	changed, err := c.ensureMailScripts(ctx)
	if err != nil {
		return err
	}
	if changed {
		c.settled = false
	}
	c.mu.Lock()
	later := c.later
	c.mu.Unlock()
	for _, r := range slices.Concat(rules, []rule{rcptScript(later), copySchedule(c.copyAt(time.Now()))}) {
		var cur map[string]any
		if err := c.singleton(ctx, r.typ, []string{r.prop}, &cur); err != nil {
			return err
		}
		var want any
		if err := json.Unmarshal([]byte(r.value), &want); err != nil {
			return err
		}
		if !reflect.DeepEqual(cur[r.prop], want) {
			if err := c.update(ctx, r.typ, map[string]any{r.prop: want}); err != nil {
				return err
			}
			c.settled = false
		}
	}

	// After the rules: a ban made from here on has an end.
	if err := c.ensureBans(ctx); err != nil {
		return fmt.Errorf("the addresses the mail server always lets in: %w", err)
	}
	if err := c.ensureRelay(ctx); err != nil {
		return err
	}
	if err := c.ensureTracer(ctx); err != nil {
		return fmt.Errorf("the mail server's output: %w", err)
	}
	if err := c.ensureNews(ctx); err != nil {
		return fmt.Errorf("the mail server's word of new mail: %w", err)
	}
	if err := c.ensureScanner(ctx); err != nil {
		return fmt.Errorf("the malware scanner: %w", err)
	}
	if off, err := c.ensureOutside(ctx); err != nil {
		return fmt.Errorf("the spam filter's outside lists: %w", err)
	} else if off {
		c.settled = false
	}

	// The identity as directory comes last: mail and its certificate do
	// not wait for it (E-446).
	dirErr := c.ensureDirectory(ctx)
	cert, certErr := c.certificate(ctx)
	if certErr != nil && !errors.Is(certErr, ErrNoCertificate) {
		return certErr
	}
	var sys struct {
		DefaultHostname      string  `json:"defaultHostname"`
		DefaultDomainID      string  `json:"defaultDomainId"`
		DefaultCertificateID *string `json:"defaultCertificateId"`
	}
	if err := c.singleton(ctx, "SystemSettings", []string{"defaultHostname", "defaultDomainId", "defaultCertificateId"}, &sys); err != nil {
		return err
	}
	patch := map[string]any{}
	if host := c.host(); sys.DefaultHostname != host {
		patch["defaultHostname"] = host
	}
	if sys.DefaultDomainID != domain {
		patch["defaultDomainId"] = domain
	}
	if cert != "" && (sys.DefaultCertificateID == nil || *sys.DefaultCertificateID != cert) {
		patch["defaultCertificateId"] = cert
	}
	if len(patch) > 0 {
		if err := c.update(ctx, "SystemSettings", patch); err != nil {
			return err
		}
		c.settled = false
	}
	if !c.settled {
		done, err := c.reload(ctx)
		if err != nil {
			return err
		}
		c.settled = done
	}
	// cert-manager renews the files in place.
	if cert != "" {
		if err := c.action(ctx, "ReloadTlsCertificates"); err != nil {
			return err
		}
	}
	if dirErr != nil {
		return fmt.Errorf("the identity as the mail server's directory: %w", dirErr)
	}
	return certErr
}

// certificate is the id of the server's certificate from its Secret
// (deploy/base/mail.yaml), made once the Secret's files are there.
func (c *Client) certificate(ctx context.Context) (string, error) {
	var certs []struct {
		ID          string `json:"id"`
		Certificate struct {
			FilePath string `json:"filePath"`
		} `json:"certificate"`
	}
	if err := c.list(ctx, "Certificate", map[string]any{"properties": []string{"certificate"}}, &certs); err != nil {
		return "", err
	}
	for _, x := range certs {
		if x.Certificate.FilePath == tlsCert {
			return x.ID, nil
		}
	}
	id, err := c.create(ctx, "Certificate", map[string]any{
		"certificate": map[string]any{"@type": "File", "filePath": tlsCert},
		"privateKey":  map[string]any{"@type": "File", "filePath": tlsKey},
	})
	// The server checks the files when it takes the certificate.
	if err != nil && strings.Contains(err.Error(), "No such file") {
		return "", fmt.Errorf("%w: %v", ErrNoCertificate, err)
	}
	return id, err
}

// directoryName names the server's directory of the cell's identity.
const directoryName = "The cell's identity (E-446)"

// ensureDirectory makes the cell's identity the server's directory (E-446):
// mail apps log people in with the person's access token (OAUTHBEARER,
// XOAUTH2), checked offline against the identity's keys. A token counts
// only with the audience Audience and the mail scope, which the identity
// puts only into the tokens of people with a mailbox; its
// preferred_username on the mail domain names the mailbox. App passwords
// stay the server's own and work as before; an account password goes to
// the directory, and no account has one.
func (c *Client) ensureDirectory(ctx context.Context) error {
	if c.Issuer == "" {
		return nil
	}
	raw, err := json.Marshal(map[string]any{
		"@type": "Oidc", "description": directoryName, "issuerUrl": c.Issuer,
		"claimUsername": "preferred_username", "usernameDomain": c.domain(),
		"acceptedAudiences": map[string]bool{c.Audience: true},
	})
	if err != nil {
		return err
	}
	var want map[string]any
	if err := json.Unmarshal(raw, &want); err != nil {
		return err
	}
	var dirs []map[string]any
	if err := c.list(ctx, "Directory", nil, &dirs); err != nil {
		return err
	}
	id := ""
	for _, d := range dirs {
		if d["description"] != directoryName {
			continue
		}
		id, _ = d["id"].(string)
		patch := map[string]any{}
		for k, v := range want {
			if k != "@type" && !reflect.DeepEqual(d[k], v) {
				patch[k] = v
			}
		}
		if len(patch) > 0 {
			if _, err := c.set(ctx, "Directory", map[string]any{"update": map[string]any{id: patch}}); err != nil {
				return err
			}
			c.settled = false
		}
	}
	if id == "" {
		if id, err = c.create(ctx, "Directory", want); err != nil {
			return err
		}
		c.settled = false
	}
	var auth struct {
		DirectoryID *string `json:"directoryId"`
	}
	if err := c.singleton(ctx, "Authentication", []string{"directoryId"}, &auth); err != nil {
		return err
	}
	if auth.DirectoryID == nil || *auth.DirectoryID != id {
		if err := c.update(ctx, "Authentication", map[string]any{"directoryId": id}); err != nil {
			return err
		}
		c.settled = false
	}
	return nil
}

// ReloadIdentity reloads the settings while the server runs without the
// cell's identity. It reads the identity's metadata only when it loads its
// settings and gives up after 30 seconds, as when the cell restarts and the
// identity is the slower one: token logins stay off until the next load.
// For an address of a domain the server answers with the metadata of the
// directory that logs its people in, or with its own.
func (c *Client) ReloadIdentity(ctx context.Context) error {
	if c.Issuer == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/discover/postmaster@"+c.domain(), nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if errors.Is(err, ErrAsleep) {
		return nil
	} else if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mail server: the identity it uses: %s", resp.Status)
	}
	var d struct {
		Issuer string `json:"issuer"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil {
		return fmt.Errorf("mail server: the identity it uses: %w", err)
	}
	if d.Issuer == c.Issuer {
		return nil
	}
	return c.action(ctx, "ReloadSettings")
}

// reloadWait is how long whoever changed a setting waits for the reload.
var reloadWait = 5 * time.Second

// reload has the server read its settings again and says whether it did.
// While the identity does not answer, that takes the server 30 seconds
// (ReloadIdentity): nobody who changes a setting waits that long for it. The
// reload goes on by itself then, and the next pass makes sure of it (E-1060).
func (c *Client) reload(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	answer := make(chan error, 1)
	go func() {
		defer cancel()
		answer <- c.action(ctx, "ReloadSettings")
	}()
	select {
	case err := <-answer:
		return err == nil, err
	case <-time.After(reloadWait):
		return false, nil
	}
}

// CopyNext has the server write its copy at the given minute, not tonight. It
// reads that when it starts: whoever asks restarts it. The next Setup puts the
// night back.
func (c *Client) CopyNext(ctx context.Context, at time.Time) error {
	r := copySchedule(at.UTC())
	var v any
	if err := json.Unmarshal([]byte(r.value), &v); err != nil {
		return err
	}
	return c.update(ctx, r.typ, map[string]any{r.prop: v})
}
