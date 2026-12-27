package switchover

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	googleToken = "https://oauth2.googleapis.com/token"
	directory   = "https://admin.googleapis.com/admin/directory/v1"
	gmail       = "https://gmail.googleapis.com/gmail/v1"
	gdrive      = "https://www.googleapis.com/drive/v3"
	scopeBase   = "https://www.googleapis.com/auth/"
)

// GoogleScopes is what a super admin allows the service account: reading.
var GoogleScopes = []string{scopeBase + "admin.directory.user.readonly", scopeBase + "admin.directory.group.readonly",
	scopeBase + "admin.directory.domain.readonly", scopeBase + "admin.directory.resource.calendar.readonly", scopeBase + "gmail.readonly",
	scopeBase + "calendar.readonly", scopeBase + "contacts.readonly", scopeBase + "drive.readonly"}

//go:embed google.sh
var googleScript string

// GoogleScript is what a super admin pastes into Google's own shell in the
// browser: it makes the service account and puts its key to address with code.
func GoogleScript(name, address, code string) string {
	return strings.NewReplacer("{{NAME}}", shellText(name), "{{URL}}", shellText(address), "{{CODE}}", shellText(code)).Replace(googleScript)
}

// shellText drops what would end a quoted text of the script.
func shellText(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("'\"`$\\\n\r", r) {
			return -1
		}
		return r
	}, s)
}

// GoogleShell opens Google's shell in the browser.
const GoogleShell = "https://shell.cloud.google.com/?show=terminal"

type googleKey struct {
	Type    string `json:"type"`
	KeyID   string `json:"private_key_id"`
	Private string `json:"private_key"`
	Email   string `json:"client_email"`
	Client  string `json:"client_id"`

	rsa *rsa.PrivateKey
}

func readKey(raw string) (*googleKey, error) {
	var k googleKey
	if err := json.Unmarshal([]byte(raw), &k); err != nil || k.Type != "service_account" || k.Email == "" || k.Client == "" {
		return nil, &Problem{Kind: WrongKey, Raw: "not the key file of a service account"}
	}
	block, _ := pem.Decode([]byte(k.Private))
	if block == nil {
		return nil, &Problem{Kind: WrongKey, Raw: "the file holds no private key"}
	}
	p, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, &Problem{Kind: WrongKey, Raw: err.Error()}
	}
	k.rsa, _ = p.(*rsa.PrivateKey)
	if k.rsa == nil {
		return nil, &Problem{Kind: WrongKey, Raw: "the private key is no RSA key"}
	}
	return &k, nil
}

// GoogleAccess is the access a key file gives, read as the super admin.
func GoogleAccess(key, admin string) (*Access, error) {
	if _, err := readKey(key); err != nil {
		return nil, err
	}
	return &Access{Provider: Google, Key: key, Admin: strings.ToLower(strings.TrimSpace(admin))}, nil
}

// GoogleAllow is the page on which a super admin allows the account to read,
// filled in.
func GoogleAllow(a *Access) (string, error) {
	k, err := readKey(a.Key)
	if err != nil {
		return "", err
	}
	return "https://admin.google.com/ac/owl/domainwidedelegation?overwriteClientId=true&clientIdToAdd=" + url.QueryEscape(k.Client) +
		"&clientScopeToAdd=" + url.QueryEscape(strings.Join(GoogleScopes, ",")), nil
}

// googleToken is a token of the service account as the person as, "" for
// itself.
func (c *Client) googleToken(ctx context.Context, a *Access, as string, scopes ...string) (string, error) {
	k, err := readKey(a.Key)
	if err != nil {
		return "", err
	}
	return c.cached("google "+k.KeyID+" "+as+" "+strings.Join(scopes, " "), func() (string, time.Duration, error) {
		now := time.Now()
		claims := map[string]any{"iss": k.Email, "scope": strings.Join(scopes, " "), "aud": googleToken, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}
		if as != "" {
			claims["sub"] = as
		}
		head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": k.KeyID})
		body, _ := json.Marshal(claims)
		text := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
		sum := sha256.Sum256([]byte(text))
		sig, err := rsa.SignPKCS1v15(nil, k.rsa, crypto.SHA256, sum[:])
		if err != nil {
			return "", 0, err
		}
		var v struct {
			Token string `json:"access_token"`
		}
		err = c.form(ctx, googleToken, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
			"assertion": {text + "." + base64.RawURLEncoding.EncodeToString(sig)}}, &v)
		return v.Token, time.Hour, err
	})
}

// GoogleReady tells whether the super admin has allowed every scope, or why
// not: a Problem of kind NotAllowed, WrongAdmin, NotAdmin or SwitchedOff.
func (c *Client) GoogleReady(ctx context.Context, a *Access) error {
	if _, err := c.googleToken(ctx, a, a.Admin, GoogleScopes...); err != nil {
		return err
	}
	var me struct {
		Admin bool `json:"isAdmin"`
	}
	if err := c.googleOne(ctx, a, a.Admin, directory+"/users/"+url.PathEscape(a.Admin)+"?fields=isAdmin", &me); err != nil {
		return err
	}
	if !me.Admin {
		return &Problem{Kind: NotAdmin, Raw: a.Admin + " is not a super admin"}
	}
	return nil
}

func (c *Client) googleOne(ctx context.Context, a *Access, as, u string, out any) error {
	t, err := c.googleToken(ctx, a, as, GoogleScopes...)
	if err != nil {
		return err
	}
	return c.call(ctx, http.MethodGet, u, t, nil, out)
}

// googleAll reads every page of the list named list.
func googleAll[T any](ctx context.Context, c *Client, a *Access, as, u, list string) ([]T, error) {
	var all []T
	for next := ""; ; {
		var page map[string]json.RawMessage
		at := u
		if next != "" {
			at += "&pageToken=" + url.QueryEscape(next)
		}
		if err := c.googleOne(ctx, a, as, at, &page); err != nil {
			return nil, err
		}
		var some []T
		if raw := page[list]; raw != nil {
			if err := json.Unmarshal(raw, &some); err != nil {
				return nil, err
			}
		}
		all = append(all, some...)
		next = ""
		if raw := page["nextPageToken"]; raw != nil {
			_ = json.Unmarshal(raw, &next)
		}
		if next == "" {
			return all, nil
		}
	}
}

func (c *Client) google(ctx context.Context, a *Access) (*Directory, error) {
	d := &Directory{}
	domains, err := googleAll[struct {
		Name     string `json:"domainName"`
		Verified bool   `json:"verified"`
		Primary  bool   `json:"isPrimary"`
	}](ctx, c, a, a.Admin, directory+"/customer/my_customer/domains?x=", "domains")
	if err != nil {
		return nil, err
	}
	for _, x := range domains {
		if x.Verified {
			d.Domains = append(d.Domains, x.Name)
		}
		if x.Primary {
			d.Company = x.Name
		}
	}
	users, err := googleAll[struct {
		Mail string `json:"primaryEmail"`
		Name struct {
			Full string `json:"fullName"`
		} `json:"name"`
		Aliases   []string `json:"aliases"`
		Admin     bool     `json:"isAdmin"`
		Suspended bool     `json:"suspended"`
		Archived  bool     `json:"archived"`
		Mailbox   bool     `json:"isMailboxSetup"`
	}](ctx, c, a, a.Admin, directory+"/users?customer=my_customer&maxResults=500&projection=basic", "users")
	if err != nil {
		return nil, err
	}
	d.Accounts = make([]Account, len(users))
	if err := each(ctx, len(users), func(ctx context.Context, i int) error {
		u := users[i]
		x := Account{Address: strings.ToLower(u.Mail), Name: u.Name.Full, Kind: Person, Aliases: u.Aliases, Admin: u.Admin, Locked: u.Suspended || u.Archived, NoMail: !u.Mailbox}
		if !x.Locked { // Google opens no locked account to anyone
			if err := c.googleSizes(ctx, a, &x); err != nil {
				return err
			}
		}
		d.Accounts[i] = x
		return nil
	}); err != nil {
		return nil, err
	}
	groups, err := googleAll[struct {
		ID      string   `json:"id"`
		Mail    string   `json:"email"`
		Name    string   `json:"name"`
		Aliases []string `json:"aliases"`
	}](ctx, c, a, a.Admin, directory+"/groups?customer=my_customer&maxResults=200", "groups")
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		members, err := googleAll[struct {
			Mail string `json:"email"`
		}](ctx, c, a, a.Admin, directory+"/groups/"+url.PathEscape(g.ID)+"/members?maxResults=200", "members")
		if err != nil {
			return nil, err
		}
		x := Account{Address: strings.ToLower(g.Mail), Name: g.Name, Kind: Group, Aliases: g.Aliases}
		for _, m := range members {
			x.member(m.Mail, d)
		}
		d.Accounts = append(d.Accounts, x)
	}
	rooms, err := googleAll[struct {
		Name string `json:"resourceName"`
	}](ctx, c, a, a.Admin, directory+"/customer/my_customer/resources/calendars?maxResults=500", "items")
	if err != nil && KindOf(err) != noneThere && KindOf(err) != NotAdmin {
		return nil, err
	}
	for _, r := range rooms {
		d.Rooms = append(d.Rooms, r.Name)
	}
	return d, c.googleDrives(ctx, a, d)
}

// googleSizes counts what a person has. Google counts mail in number and
// everything in bytes, so mail is what files are not.
func (c *Client) googleSizes(ctx context.Context, a *Access, x *Account) error {
	if !x.NoMail {
		var box struct {
			Mails int64 `json:"messagesTotal"`
		}
		err := c.googleOne(ctx, a, x.Address, gmail+"/users/me/profile", &box)
		if err != nil && KindOf(err) != noneThere && KindOf(err) != Refused {
			return err
		}
		x.Mails, x.NoMail = box.Mails, err != nil
	}
	var about struct {
		Quota struct {
			All   string `json:"usage"`
			Drive string `json:"usageInDrive"`
		} `json:"storageQuota"`
	}
	err := c.googleOne(ctx, a, x.Address, gdrive+"/about?fields=storageQuota", &about)
	if KindOf(err) == NotAdmin || KindOf(err) == Refused {
		return nil // Drive is off for them
	}
	if err != nil {
		return err
	}
	all, _ := strconv.ParseInt(about.Quota.All, 10, 64)
	x.FileBytes, _ = strconv.ParseInt(about.Quota.Drive, 10, 64)
	x.Drive = x.Address
	if !x.NoMail {
		x.MailBytes = max(all-x.FileBytes, 0)
	}
	return nil
}

// googleDrives adds the shared drives and who uses them.
func (c *Client) googleDrives(ctx context.Context, a *Access, d *Directory) error {
	drives, err := googleAll[struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}](ctx, c, a, a.Admin, gdrive+"/drives?useDomainAdminAccess=true&pageSize=100", "drives")
	if KindOf(err) == NotAdmin || KindOf(err) == Refused {
		return nil // the edition has none
	}
	if err != nil {
		return err
	}
	for _, x := range drives {
		perms, err := googleAll[struct {
			Mail string `json:"emailAddress"`
			Role string `json:"role"`
		}](ctx, c, a, a.Admin, gdrive+"/files/"+url.PathEscape(x.ID)+"/permissions?supportsAllDrives=true&useDomainAdminAccess=true&pageSize=100&fields="+
			url.QueryEscape("nextPageToken,permissions(emailAddress,role)"), "permissions")
		if err != nil {
			return err
		}
		one := Drive{ID: x.ID, Name: x.Name}
		// The first is who runs it: the copy reads the drive as them.
		slices.SortStableFunc(perms, func(x, y struct {
			Mail string `json:"emailAddress"`
			Role string `json:"role"`
		}) int {
			return cmp.Compare(rank(x.Role), rank(y.Role))
		})
		for _, m := range perms {
			if m.Mail != "" {
				one.Members = append(one.Members, strings.ToLower(m.Mail))
			}
		}
		d.Drives = append(d.Drives, one)
	}
	return nil
}

func rank(role string) int { return slices.Index([]string{"organizer", "fileOrganizer"}, role) & 3 }

// googleLeave deletes the key of the service account, and with it the
// access: the account has no other.
func (c *Client) googleLeave(ctx context.Context, a *Access) error {
	k, err := readKey(a.Key)
	if err != nil {
		return nil
	}
	t, err := c.googleToken(ctx, a, "", scopeBase+"cloud-platform")
	if err == nil {
		err = c.call(ctx, http.MethodDelete, "https://iam.googleapis.com/v1/projects/-/serviceAccounts/"+url.PathEscape(k.Email)+"/keys/"+url.PathEscape(k.KeyID), t, nil, nil)
	}
	if kind := KindOf(err); kind == noneThere || kind == WrongKey {
		return nil // an admin deleted it already
	}
	return err
}

// Look reads who and what the company has at the old provider.
func (c *Client) Look(ctx context.Context, a *Access) (*Directory, error) {
	look := c.google
	if a.Provider == Microsoft {
		look = c.microsoft
	}
	d, err := look(ctx, a)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(d.Accounts, func(x, y Account) int { return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return d, nil
}

// Leave takes the cell's own access at the old provider away; worked tells
// that the access was good before.
func (c *Client) Leave(ctx context.Context, a *Access, worked bool) error {
	defer c.Forget()
	if a.Provider == Microsoft {
		return c.microsoftLeave(ctx, a, worked)
	}
	return c.googleLeave(ctx, a)
}
