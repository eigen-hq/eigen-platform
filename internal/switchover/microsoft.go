package switchover

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	msLogin = "https://login.microsoftonline.com/"
	graph   = "https://graph.microsoft.com/v1.0"
	// graphApp is Microsoft Graph's own id, the same in every company.
	graphApp = "00000003-0000-0000-c000-000000000000"
	// msTool is Microsoft's own command line client, registered in every
	// company. An admin signs in with it once, so that the cell can make a
	// registration of its own there; a registration of ours at Microsoft
	// that every company trusts would need Microsoft's review first.
	msTool = "04b07795-8ddb-461a-bbee-02f9e1bf7b46"
	// msBack is where Microsoft sends the browser of someone who signs in
	// without a code. Nothing answers there; its address holds what counts.
	msBack     = "http://localhost"
	graphScope = "https://graph.microsoft.com/.default"
	// msKeepsFor is how long the registration's secret works at most.
	msKeepsFor = 90 * 24 * time.Hour
)

// msRights is what the registration may do: read, and remove itself.
var msRights = []string{"User.Read.All", "Domain.Read.All", "GroupMember.Read.All", "Mail.Read", "MailboxSettings.Read", "Calendars.Read",
	"Contacts.Read", "Files.Read.All", "Sites.Read.All", "Application.ReadWrite.OwnedBy"}

// Code is what an admin enters at Microsoft.
type Code struct {
	Code string `json:"code"`
	URL  string `json:"url"`
	// Device is the cell's side of it.
	Device  string        `json:"device"`
	Every   time.Duration `json:"every"`
	Expires time.Time     `json:"expires"`
}

// MicrosoftCode starts the sign-in of an admin with a code.
func (c *Client) MicrosoftCode(ctx context.Context) (Code, error) {
	var v struct {
		Device   string `json:"device_code"`
		Code     string `json:"user_code"`
		URL      string `json:"verification_uri"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	if err := c.form(ctx, msLogin+"organizations/oauth2/v2.0/devicecode", url.Values{"client_id": {msTool}, "scope": {graphScope}}, &v); err != nil {
		return Code{}, err
	}
	return Code{Code: v.Code, URL: v.URL, Device: v.Device, Every: time.Duration(max(v.Interval, 1)) * time.Second,
		Expires: time.Now().Add(time.Duration(v.Expires) * time.Second).UTC()}, nil
}

// MicrosoftSignedIn is the admin's token once they entered the code, or a
// Problem of kind Pending.
func (c *Client) MicrosoftSignedIn(ctx context.Context, device string) (string, error) {
	return c.msToken(ctx, "organizations", url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "client_id": {msTool}, "device_code": {device}})
}

// MicrosoftLink is the other way to sign in, for a company that lets nobody
// sign in with a code: the address to open, and the verifier MicrosoftCameBack
// needs.
func MicrosoftLink() (link, verifier string) {
	verifier = rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	return msLogin + "organizations/oauth2/v2.0/authorize?" + url.Values{"client_id": {msTool}, "response_type": {"code"}, "redirect_uri": {msBack},
		"scope": {graphScope}, "prompt": {"select_account"}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}.Encode(), verifier
}

// MicrosoftCameBack is the admin's token from the address their browser
// ended at.
func (c *Client) MicrosoftCameBack(ctx context.Context, address, verifier string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Query().Get("code") == "" {
		if err == nil && u.Query().Get("error") != "" {
			return "", &Problem{Kind: Declined, Raw: u.Query().Get("error") + ": " + u.Query().Get("error_description")}
		}
		return "", &Problem{Kind: Expired, Raw: "the address holds no code"}
	}
	return c.msToken(ctx, "organizations", url.Values{"grant_type": {"authorization_code"}, "client_id": {msTool}, "code": {u.Query().Get("code")},
		"redirect_uri": {msBack}, "code_verifier": {verifier}, "scope": {graphScope}})
}

func (c *Client) msToken(ctx context.Context, tenant string, form url.Values) (string, error) {
	var v struct {
		Token string `json:"access_token"`
	}
	err := c.form(ctx, msLogin+url.PathEscape(tenant)+"/oauth2/v2.0/token", form, &v)
	return v.Token, err
}

// MicrosoftRegister makes the cell's own registration in the company of the
// admin whose token this is, with the right to read and to remove itself.
func (c *Client) MicrosoftRegister(ctx context.Context, admin, name string) (*Access, error) {
	var org struct {
		Value []struct {
			ID string `json:"id"`
		} `json:"value"`
	}
	if err := c.call(ctx, http.MethodGet, graph+"/organization?$select=id", admin, nil, &org); err != nil {
		return nil, err
	}
	if len(org.Value) == 0 {
		return nil, &Problem{Kind: NotAdmin, Raw: "the account belongs to no company"}
	}
	var app struct {
		ID    string `json:"id"`
		AppID string `json:"appId"`
	}
	if err := c.call(ctx, http.MethodPost, graph+"/applications", admin, map[string]any{"displayName": name, "signInAudience": "AzureADMyOrg",
		"notes": "Reads this company's mail, calendars, contacts and files to move them. It removes itself when the move is done."}, &app); err != nil {
		return nil, err
	}
	a := &Access{Provider: Microsoft, Tenant: org.Value[0].ID, ClientID: app.AppID, ObjectID: app.ID}
	undo := func(err error) (*Access, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_ = c.call(ctx, http.MethodDelete, graph+"/applications/"+app.ID, admin, nil, nil)
		return nil, err
	}
	// What was made a moment ago is not known everywhere at Microsoft yet.
	soon := func(do func() error) (err error) {
		for try := range 8 {
			if err = do(); err == nil || try > 0 && KindOf(err) != noneThere && KindOf(err) != Refused {
				return err
			}
			if KindOf(err) == NotAdmin {
				return err
			}
			if err := c.pause(ctx, time.Duration(try+1)*time.Second); err != nil {
				return err
			}
		}
		return err
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := soon(func() error {
		return c.call(ctx, http.MethodPost, graph+"/servicePrincipals", admin, map[string]any{"appId": app.AppID}, &me)
	}); err != nil {
		return undo(err)
	}
	var found struct {
		Value []struct {
			ID    string `json:"id"`
			Roles []struct {
				ID    string `json:"id"`
				Value string `json:"value"`
			} `json:"appRoles"`
		} `json:"value"`
	}
	if err := c.call(ctx, http.MethodGet, graph+"/servicePrincipals?$filter="+url.QueryEscape("appId eq '"+graphApp+"'")+"&$select=id,appRoles", admin, nil, &found); err != nil {
		return undo(err)
	}
	if len(found.Value) == 0 {
		return undo(&Problem{Kind: Refused, Raw: "the company has no Microsoft Graph"})
	}
	for _, r := range found.Value[0].Roles {
		if !slices.Contains(msRights, r.Value) {
			continue
		}
		if err := soon(func() error {
			return c.call(ctx, http.MethodPost, graph+"/servicePrincipals/"+me.ID+"/appRoleAssignments", admin,
				map[string]any{"principalId": me.ID, "resourceId": found.Value[0].ID, "appRoleId": r.ID}, nil)
		}); err != nil {
			return undo(err)
		}
	}
	// It may change only what it owns: itself.
	if err := soon(func() error {
		return c.call(ctx, http.MethodPost, graph+"/applications/"+app.ID+"/owners/$ref", admin, map[string]any{"@odata.id": graph + "/directoryObjects/" + me.ID}, nil)
	}); err != nil {
		return undo(err)
	}
	var secret struct {
		Text string `json:"secretText"`
	}
	if err := soon(func() error {
		return c.call(ctx, http.MethodPost, graph+"/applications/"+app.ID+"/addPassword", admin,
			map[string]any{"passwordCredential": map[string]any{"displayName": "move", "endDateTime": time.Now().Add(msKeepsFor).UTC().Format(time.RFC3339)}}, &secret)
	}); err != nil {
		return undo(err)
	}
	a.ClientSecret = secret.Text
	return a, nil
}

// graphToken is a token of the registration. A fresh one takes a minute or
// two until every server at Microsoft knows it.
func (c *Client) graphToken(ctx context.Context, a *Access) (string, error) {
	return c.cached("graph "+a.ClientID, func() (string, time.Duration, error) {
		for try := 0; ; try++ {
			t, err := c.msToken(ctx, a.Tenant, url.Values{"grant_type": {"client_credentials"}, "client_id": {a.ClientID}, "client_secret": {a.ClientSecret}, "scope": {graphScope}})
			if KindOf(err) != notYetThere {
				return t, time.Hour, err
			}
			if a.ObjectID == "" || try == 12 {
				return "", 0, &Problem{Kind: WrongKey, Raw: err.Error()}
			}
			if err := c.pause(ctx, 10*time.Second); err != nil {
				return "", 0, err
			}
		}
	})
}

// graphAll reads every page of a list.
func graphAll[T any](ctx context.Context, c *Client, a *Access, path string) ([]T, error) {
	var all []T
	for u := graph + path; u != ""; {
		t, err := c.graphToken(ctx, a)
		if err != nil {
			return nil, err
		}
		var page struct {
			Value []T    `json:"value"`
			Next  string `json:"@odata.nextLink"`
		}
		if err := c.call(ctx, http.MethodGet, u, t, nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Value...)
		if u = page.Next; u != "" && !strings.HasPrefix(u, "https://graph.microsoft.com/") {
			return nil, fmt.Errorf("the next page is elsewhere: %s", u)
		}
	}
	return all, nil
}

func (c *Client) graphOne(ctx context.Context, a *Access, path string, out any) error {
	t, err := c.graphToken(ctx, a)
	if err != nil {
		return err
	}
	return c.call(ctx, http.MethodGet, graph+path, t, nil, out)
}

type msUser struct {
	ID      string   `json:"id"`
	Login   string   `json:"userPrincipalName"`
	Mail    string   `json:"mail"`
	Name    string   `json:"displayName"`
	Proxies []string `json:"proxyAddresses"`
	Enabled *bool    `json:"accountEnabled"`
	Type    string   `json:"userType"`
}

// msFolder is a mail folder with its size, which Graph gives only as the
// property Exchange itself keeps it in.
type msFolder struct {
	ID       string `json:"id"`
	Children int    `json:"childFolderCount"`
	Items    int64  `json:"totalItemCount"`
	Extended []struct {
		Value string `json:"value"`
	} `json:"singleValueExtendedProperties"`
}

const msFolderQuery = "?$top=100&$select=id,childFolderCount,totalItemCount&$expand=singleValueExtendedProperties($filter=id%20eq%20'Long%200x0E08')"

func (c *Client) microsoft(ctx context.Context, a *Access) (*Directory, error) {
	var org struct {
		Value []struct {
			Name string `json:"displayName"`
		} `json:"value"`
	}
	d := &Directory{}
	if err := c.graphOne(ctx, a, "/organization?$select=displayName", &org); err != nil {
		return nil, err
	}
	if len(org.Value) > 0 {
		d.Company = org.Value[0].Name
	}
	domains, err := graphAll[struct {
		ID       string `json:"id"`
		Verified bool   `json:"isVerified"`
	}](ctx, c, a, "/domains?$select=id,isVerified")
	if err != nil {
		return nil, err
	}
	for _, x := range domains {
		if x.Verified {
			d.Domains = append(d.Domains, strings.ToLower(x.ID))
		}
	}
	users, err := graphAll[msUser](ctx, c, a, "/users?$select=id,userPrincipalName,mail,displayName,proxyAddresses,accountEnabled,userType&$top=999")
	if err != nil {
		return nil, err
	}
	users = slices.DeleteFunc(users, func(u msUser) bool { return u.Type == "Guest" || u.Mail == "" })
	accounts := make([]Account, len(users))
	rooms := make([]string, len(users))
	if err := each(ctx, len(users), func(ctx context.Context, i int) error {
		u := users[i]
		x := Account{Address: strings.ToLower(u.Mail), Name: u.Name, Kind: Person, Aliases: aliases(u.Mail, u.Proxies), Locked: u.Enabled != nil && !*u.Enabled}
		var box struct {
			Purpose string `json:"userPurpose"`
		}
		switch err := c.graphOne(ctx, a, "/users/"+u.ID+"/mailboxSettings?$select=userPurpose", &box); {
		case KindOf(err) == noneThere || KindOf(err) == NotAdmin:
			x.NoMail = true
		case err != nil:
			return err
		}
		switch box.Purpose {
		case "room", "equipment":
			rooms[i] = u.Name
			return nil
		case "shared":
			x.Kind, x.Locked = Shared, false
		}
		if !x.NoMail {
			if err := c.msMail(ctx, a, "/users/"+u.ID+"/mailFolders", &x); err != nil {
				return err
			}
		}
		if x.Kind == Person {
			var drive struct {
				ID    string `json:"id"`
				Quota struct {
					Used int64 `json:"used"`
				} `json:"quota"`
			}
			switch err := c.graphOne(ctx, a, "/users/"+u.ID+"/drive?$select=id,quota", &drive); {
			case KindOf(err) == noneThere || KindOf(err) == NotAdmin:
			case err != nil:
				return err
			default:
				x.Drive, x.FileBytes = drive.ID, drive.Quota.Used
			}
		}
		accounts[i] = x
		return nil
	}); err != nil {
		return nil, err
	}
	for i, x := range accounts {
		switch {
		case rooms[i] != "":
			d.Rooms = append(d.Rooms, rooms[i])
		case !x.NoMail || x.Drive != "":
			d.Accounts = append(d.Accounts, x)
		}
	}
	if err := c.msGroups(ctx, a, d); err != nil {
		return nil, err
	}
	return d, c.msSites(ctx, a, d)
}

// msMail counts the mail in the folders at path and below them.
func (c *Client) msMail(ctx context.Context, a *Access, path string, x *Account) error {
	folders, err := graphAll[msFolder](ctx, c, a, path+msFolderQuery)
	if KindOf(err) == noneThere {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range folders {
		x.Mails += f.Items
		for _, e := range f.Extended {
			var n int64
			_, _ = fmt.Sscan(e.Value, &n)
			x.MailBytes += n
		}
		if f.Children > 0 {
			root, _, _ := strings.Cut(path, "/mailFolders")
			if err := c.msMail(ctx, a, root+"/mailFolders/"+f.ID+"/childFolders", x); err != nil {
				return err
			}
		}
	}
	return nil
}

// msGroups adds the addresses whose mail goes to several people.
func (c *Client) msGroups(ctx context.Context, a *Access, d *Directory) error {
	groups, err := graphAll[struct {
		ID      string   `json:"id"`
		Name    string   `json:"displayName"`
		Mail    string   `json:"mail"`
		Enabled bool     `json:"mailEnabled"`
		Proxies []string `json:"proxyAddresses"`
	}](ctx, c, a, "/groups?$select=id,displayName,mail,mailEnabled,proxyAddresses&$top=999")
	if err != nil {
		return err
	}
	for _, g := range groups {
		if !g.Enabled || g.Mail == "" {
			continue
		}
		members, err := graphAll[struct {
			Mail string `json:"mail"`
		}](ctx, c, a, "/groups/"+g.ID+"/members?$select=id,mail&$top=999")
		if err != nil {
			return err
		}
		x := Account{Address: strings.ToLower(g.Mail), Name: g.Name, Kind: Group, Aliases: aliases(g.Mail, g.Proxies)}
		for _, m := range members {
			x.member(m.Mail, d)
		}
		d.Accounts = append(d.Accounts, x)
	}
	return nil
}

// msSites adds the files of teams: the document library of each site.
func (c *Client) msSites(ctx context.Context, a *Access, d *Directory) error {
	sites, err := graphAll[struct {
		ID       string `json:"id"`
		Name     string `json:"displayName"`
		URL      string `json:"webUrl"`
		Personal bool   `json:"isPersonalSite"`
	}](ctx, c, a, "/sites?search=*&$top=200")
	if KindOf(err) == NotAdmin || KindOf(err) == noneThere {
		return nil // a company without SharePoint
	}
	if err != nil {
		return err
	}
	drives := make([][]Drive, len(sites))
	if err := each(ctx, len(sites), func(ctx context.Context, i int) error {
		s := sites[i]
		if s.Personal || strings.Contains(s.URL, "-my.sharepoint.") {
			return nil
		}
		found, err := graphAll[struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Quota struct {
				Used int64 `json:"used"`
			} `json:"quota"`
			Owner struct {
				Group struct {
					ID string `json:"id"`
				} `json:"group"`
			} `json:"owner"`
		}](ctx, c, a, "/sites/"+s.ID+"/drives?$select=id,name,quota,owner")
		if KindOf(err) == noneThere || KindOf(err) == NotAdmin {
			return nil
		}
		if err != nil {
			return err
		}
		for _, x := range found {
			if x.Quota.Used == 0 {
				continue // every site has an empty library or two
			}
			one := Drive{ID: x.ID, Name: s.Name, Bytes: x.Quota.Used}
			if len(found) > 1 && x.Name != "Documents" && x.Name != "Dokumente" {
				one.Name += " " + x.Name
			}
			if g := x.Owner.Group.ID; g != "" {
				members, err := graphAll[struct {
					Mail string `json:"mail"`
				}](ctx, c, a, "/groups/"+g+"/members?$select=id,mail&$top=999")
				if err != nil && KindOf(err) != noneThere {
					return err
				}
				for _, m := range members {
					if m.Mail != "" {
						one.Members = append(one.Members, strings.ToLower(m.Mail))
					}
				}
			}
			drives[i] = append(drives[i], one)
		}
		return nil
	}); err != nil {
		return err
	}
	for _, x := range drives {
		d.Drives = append(d.Drives, x...)
	}
	return nil
}

// member adds who gets the group's mail.
func (x *Account) member(address string, d *Directory) {
	address = strings.ToLower(address)
	_, domain, ok := strings.Cut(address, "@")
	switch {
	case !ok:
	case slices.Contains(d.Domains, domain):
		x.Members = append(x.Members, address)
	default:
		x.Outside = append(x.Outside, address)
	}
}

// aliases are the other addresses among proxies, which Exchange writes as
// "smtp:anna@company.de" beside those of other kinds.
func aliases(primary string, proxies []string) []string {
	set := map[string]bool{}
	for _, p := range proxies {
		if kind, a, ok := strings.Cut(p, ":"); ok && strings.EqualFold(kind, "smtp") && !strings.EqualFold(a, primary) {
			set[strings.ToLower(a)] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// microsoftLeave removes the registration the cell made. A fresh one it waits
// for; one that has worked and is not known any more, somebody removed there.
func (c *Client) microsoftLeave(ctx context.Context, a *Access, worked bool) error {
	if a.ObjectID == "" {
		return nil
	}
	as := *a
	if worked {
		as.ObjectID = ""
	}
	t, err := c.graphToken(ctx, &as)
	if err == nil {
		err = c.call(ctx, http.MethodDelete, graph+"/applications/"+a.ObjectID, t, nil, nil)
	}
	if k := KindOf(err); k == noneThere || k == WrongKey {
		return nil // an admin removed it already
	}
	return err
}
