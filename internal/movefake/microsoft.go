package movefake

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// GraphApp is Microsoft Graph's own id, the same in every directory.
const GraphApp = "00000003-0000-0000-c000-000000000000"

// Tenant is the company's directory.
const Tenant = "7f3c1c1e-1111-4222-8333-444455556666"

var graphRoles = []string{"User.Read.All", "Domain.Read.All", "GroupMember.Read.All", "Mail.Read", "MailboxSettings.Read", "Calendars.Read",
	"Contacts.Read", "Files.Read.All", "Sites.Read.All", "Application.ReadWrite.OwnedBy", "Mail.Send"}

func oauthError(w http.ResponseWriter, code, text string) {
	answer(w, http.StatusBadRequest, map[string]any{"error": code, "error_description": text})
}

func (p *Provider) msLogin(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	switch {
	case strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/devicecode"):
		answer(w, http.StatusOK, map[string]any{"device_code": "dev-1", "user_code": "HJ4K9PQRT", "verification_uri": "https://login.microsoft.com/device",
			"expires_in": 900, "interval": 1, "message": "To sign in, open the page and enter the code HJ4K9PQRT"})
	case !strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token"):
		p.unknown(w, r)
	case r.Form.Get("grant_type") == "client_credentials":
		p.mu.Lock()
		defer p.mu.Unlock()
		a := p.apps[r.Form.Get("client_id")]
		if a == nil {
			oauthError(w, "unauthorized_client", "AADSTS700016: Application was not found in the directory")
			return
		}
		// A new registration takes a while to reach every server.
		if a.asked++; a.asked < 3 {
			oauthError(w, "invalid_client", "AADSTS7000215: Invalid client secret provided")
			return
		}
		if !slices.Contains(a.secrets, r.Form.Get("client_secret")) {
			oauthError(w, "invalid_client", "AADSTS7000215: Invalid client secret provided")
			return
		}
		answer(w, http.StatusOK, map[string]any{"token_type": "Bearer", "expires_in": 3599,
			"access_token": jwt(map[string]any{"tid": Tenant, "appid": a.appID, "roles": a.roles, "aud": "https://graph.microsoft.com"})})
	default:
		p.mu.Lock()
		approved := p.approved || r.Form.Get("grant_type") == "authorization_code" && r.Form.Get("code") == "code-1" && r.Form.Get("code_verifier") != ""
		p.mu.Unlock()
		if !approved {
			oauthError(w, "authorization_pending", "AADSTS70016: OAuth 2.0 device flow error. Authorization is pending.")
			return
		}
		answer(w, http.StatusOK, map[string]any{"token_type": "Bearer", "expires_in": 4000,
			"access_token": jwt(map[string]any{"tid": Tenant, "upn": p.admin().Address, "scp": "Application.ReadWrite.All AppRoleAssignment.ReadWrite.All Directory.AccessAsUser.All"})})
	}
}

func (p *Provider) admin() *Person {
	i := slices.IndexFunc(p.Company.People, func(x *Person) bool { return x.Admin })
	return p.Company.People[i]
}

func graphRefuses(w http.ResponseWriter, need string) {
	answer(w, http.StatusForbidden, map[string]any{"error": map[string]any{"code": "Authorization_RequestDenied", "message": "Insufficient privileges: " + need}})
}

func (p *Provider) graph(w http.ResponseWriter, r *http.Request) {
	c := claimsOf(r)
	if c == nil {
		answer(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{"code": "InvalidAuthenticationToken", "message": "no token"}})
		return
	}
	var roles []string
	for _, x := range asList(c["roles"]) {
		roles = append(roles, fmt.Sprint(x))
	}
	delegated := c["scp"] != nil
	may := func(role string) bool {
		if delegated || slices.Contains(roles, role) {
			return true
		}
		graphRefuses(w, role)
		return false
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1.0")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch parts[0] {
	case "applications", "servicePrincipals":
		p.registrations(w, r, parts, delegated, c)
	case "organization":
		p.odata(w, r, []any{map[string]any{"id": Tenant, "displayName": p.Company.Name, "verifiedDomains": []any{
			map[string]any{"name": p.Company.Domain, "isDefault": true, "isInitial": false}, map[string]any{"name": "nordlicht.onmicrosoft.com", "isInitial": true}}}})
	case "domains":
		if may("Domain.Read.All") {
			p.odata(w, r, []any{map[string]any{"id": p.Company.Domain, "isVerified": true}, map[string]any{"id": "nordlicht.onmicrosoft.com", "isVerified": true, "isInitial": true}})
		}
	case "groups":
		if may("GroupMember.Read.All") {
			p.msGroups(w, r, parts)
		}
	case "places":
		p.odata(w, r, nil)
	case "sites":
		if may("Sites.Read.All") {
			p.sites(w, r, parts)
		}
	case "drives":
		if may("Files.Read.All") {
			p.msDrive(w, r, p.Company.drive(parts[1]), parts[2:])
		}
	case "users":
		if !may("User.Read.All") {
			return
		}
		if len(parts) == 1 {
			var all []any
			for _, x := range p.Company.People {
				all = append(all, msUser(x))
			}
			p.odata(w, r, all)
			return
		}
		x := p.Company.person(parts[1])
		if x == nil {
			answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "Request_ResourceNotFound", "message": "no such user"}})
			return
		}
		if len(parts) == 2 {
			answer(w, http.StatusOK, msUser(x))
			return
		}
		p.msPerson(w, r, x, parts[2:], may)
	default:
		p.unknown(w, r)
	}
}

func asList(v any) []any { l, _ := v.([]any); return l }

func msUser(x *Person) map[string]any {
	proxy := []string{"SMTP:" + x.Address}
	for _, a := range x.Aliases {
		proxy = append(proxy, "smtp:"+a)
	}
	first, last, _ := strings.Cut(x.Name, " ")
	return map[string]any{"id": x.ID, "userPrincipalName": x.Address, "mail": x.Address, "displayName": x.Name, "givenName": first, "surname": last,
		"proxyAddresses": proxy, "accountEnabled": !x.Locked && x.Purpose == "user", "userType": "Member"}
}

// odata answers a list a page at a time.
func (p *Provider) odata(w http.ResponseWriter, r *http.Request, all []any) {
	if mail, ok := strings.CutPrefix(r.URL.Query().Get("$filter"), "mail eq '"); ok {
		all = slices.DeleteFunc(all, func(v any) bool {
			m, _ := v.(map[string]any)
			return fmt.Sprint(m["mail"]) != strings.TrimSuffix(mail, "'")
		})
	}
	if all == nil {
		all = []any{}
	}
	page, next := slice(all, r.URL.Query().Get("$skiptoken"), p.Page)
	v := map[string]any{"value": page}
	if next != "" {
		q := r.URL.Query()
		q.Set("$skiptoken", next)
		v["@odata.nextLink"] = "https://graph.microsoft.com" + r.URL.Path + "?" + q.Encode()
	}
	answer(w, http.StatusOK, v)
}

func (p *Provider) registrations(w http.ResponseWriter, r *http.Request, parts []string, delegated bool, c map[string]any) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	p.mu.Lock()
	defer p.mu.Unlock()
	byID := func(id string) *app {
		for _, a := range p.apps {
			if a.id == id || a.spID == id || strings.Contains(id, "appId='"+a.appID+"'") {
				return a
			}
		}
		return nil
	}
	switch {
	case r.Method == http.MethodDelete && len(parts) == 2:
		a := byID(parts[1])
		if a == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if !delegated && (c["appid"] != a.appID || !slices.Contains(a.roles, "Application.ReadWrite.OwnedBy")) {
			graphRefuses(w, "Application.ReadWrite.OwnedBy")
			return
		}
		delete(p.apps, a.appID)
		w.WriteHeader(http.StatusNoContent)
	case !delegated && r.Method != http.MethodGet:
		graphRefuses(w, "Application.ReadWrite.All")
	case r.Method == http.MethodPost && len(parts) == 1 && parts[0] == "applications":
		n := fmt.Sprint(len(p.apps) + 1)
		a := &app{id: "obj-" + n, appID: "aaaa0000-0000-4000-8000-00000000000" + n, name: fmt.Sprint(body["displayName"])}
		p.apps[a.appID] = a
		answer(w, http.StatusCreated, map[string]any{"id": a.id, "appId": a.appID, "displayName": a.name})
	case r.Method == http.MethodPost && len(parts) == 1:
		a := p.apps[fmt.Sprint(body["appId"])]
		if a == nil {
			answer(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "Request_BadRequest", "message": "no such appId"}})
			return
		}
		a.spID = "sp-" + a.id
		answer(w, http.StatusCreated, map[string]any{"id": a.spID, "appId": a.appID})
	case r.Method == http.MethodPost && len(parts) == 3 && parts[2] == "addPassword":
		a := byID(parts[1])
		a.secrets = append(a.secrets, "secret-of-"+a.id)
		answer(w, http.StatusOK, map[string]any{"secretText": "secret-of-" + a.id, "keyId": "k1"})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/owners/$ref"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && len(parts) == 3 && parts[2] == "appRoleAssignments":
		a := byID(parts[1])
		i := slices.IndexFunc(graphRoles, func(x string) bool { return "role-"+x == fmt.Sprint(body["appRoleId"]) })
		if a == nil || i < 0 || body["resourceId"] != "sp-graph" {
			answer(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "Request_BadRequest", "message": "no such role"}})
			return
		}
		a.roles = append(a.roles, graphRoles[i])
		answer(w, http.StatusCreated, map[string]any{"id": "as-" + graphRoles[i]})
	case r.Method == http.MethodGet && parts[0] == "servicePrincipals":
		var rs []any
		for _, x := range graphRoles {
			rs = append(rs, map[string]any{"id": "role-" + x, "value": x, "allowedMemberTypes": []string{"Application"}})
		}
		answer(w, http.StatusOK, map[string]any{"value": []any{map[string]any{"id": "sp-graph", "appId": GraphApp, "appRoles": rs}}})
	default:
		p.missing = append(p.missing, r.Method+" "+r.URL.RequestURI())
		w.WriteHeader(http.StatusNotFound)
	}
}

func (p *Provider) msGroups(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 1 {
		var all []any
		for _, g := range p.Company.Groups {
			all = append(all, map[string]any{"id": g.ID, "displayName": g.Name, "mail": g.Address, "mailEnabled": true, "securityEnabled": false,
				"groupTypes": []string{}, "proxyAddresses": []string{"SMTP:" + g.Address}})
		}
		p.odata(w, r, all)
		return
	}
	for _, g := range p.Company.Groups {
		if g.ID == parts[1] {
			var all []any
			for _, m := range g.Members {
				all = append(all, map[string]any{"@odata.type": "#microsoft.graph.user", "id": p.Company.person(m).ID, "mail": m})
			}
			for i, m := range g.Outside {
				all = append(all, map[string]any{"@odata.type": "#microsoft.graph.orgContact", "id": fmt.Sprint("out-", i), "mail": m})
			}
			p.odata(w, r, all)
			return
		}
	}
	p.unknown(w, r)
}

func (p *Provider) sites(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) == 1 || parts[1] == "getAllSites" {
		var all []any
		for _, d := range p.Company.Shared {
			all = append(all, map[string]any{"id": "site-" + d.ID, "displayName": d.Name, "webUrl": "https://nordlicht.sharepoint.com/sites/" + d.Name, "isPersonalSite": false})
		}
		p.odata(w, r, all)
		return
	}
	d := p.Company.drive(strings.TrimPrefix(parts[1], "site-"))
	if d == nil || len(parts) < 3 || parts[2] != "drives" {
		p.unknown(w, r)
		return
	}
	v := msDriveOf(d)
	for _, g := range p.Company.Groups {
		if g.Name == d.Name {
			v["owner"] = map[string]any{"group": map[string]any{"id": g.ID, "displayName": g.Name}}
		}
	}
	p.odata(w, r, []any{v})
}

func msDriveOf(d *Drive) map[string]any {
	return map[string]any{"id": d.ID, "name": "Dokumente", "driveType": "business", "quota": map[string]any{"used": d.size(), "state": "normal"}}
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func msItem(d *Drive, n *node) map[string]any {
	v := map[string]any{"id": n.id, "name": n.name, "createdDateTime": stamp(base), "lastModifiedDateTime": stamp(base),
		"fileSystemInfo":  map[string]any{"createdDateTime": stamp(base), "lastModifiedDateTime": stamp(base)},
		"parentReference": map[string]any{"driveId": d.ID, "id": n.parent, "driveType": "business"}}
	if n.file == nil {
		v["folder"] = map[string]any{"childCount": n.children}
		return v
	}
	v["size"] = len(n.file.Data)
	v["file"] = map[string]any{"mimeType": "application/octet-stream"}
	v["@microsoft.graph.downloadUrl"] = "https://download.microsoft.example/" + d.ID + "/" + n.id
	if len(n.file.SharedWith) > 0 {
		v["shared"] = map[string]any{"scope": "users"}
	}
	return v
}

// msDrive serves a drive below /drives/<id> and /users/<id>/drive.
func (p *Provider) msDrive(w http.ResponseWriter, r *http.Request, d *Drive, rest []string) {
	if d == nil {
		answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "itemNotFound", "message": "no drive"}})
		return
	}
	root := map[string]any{"id": "root-" + d.ID, "name": "root", "root": map[string]any{}, "folder": map[string]any{"childCount": 1},
		"parentReference": map[string]any{"driveId": d.ID, "driveType": "business"}, "lastModifiedDateTime": stamp(base)}
	if len(rest) == 0 {
		answer(w, http.StatusOK, msDriveOf(d))
		return
	}
	kids := func(id string) {
		if id == "root" {
			id = "root-" + d.ID
		}
		var all []any
		for _, n := range d.tree() {
			// A document of Google's own exists only there.
			if n.parent == id && (n.file == nil || n.file.Native == "") {
				all = append(all, msItem(d, n))
			}
		}
		p.odata(w, r, all)
	}
	switch {
	case rest[0] == "root" && len(rest) == 1:
		answer(w, http.StatusOK, root)
	case rest[0] == "root" && rest[1] == "children":
		kids("root")
	case rest[0] == "items" && len(rest) == 2:
		if rest[1] == "root" || rest[1] == "root-"+d.ID {
			answer(w, http.StatusOK, root)
			return
		}
		for _, n := range d.tree() {
			if n.id == rest[1] {
				answer(w, http.StatusOK, msItem(d, n))
				return
			}
		}
		p.unknown(w, r)
	case rest[0] == "items" && rest[2] == "children":
		kids(rest[1])
	case rest[0] == "items" && rest[2] == "content":
		http.Redirect(w, r, "https://download.microsoft.example/"+d.ID+"/"+rest[1], http.StatusFound)
	case rest[0] == "items" && rest[2] == "permissions":
		for _, n := range d.tree() {
			if n.id == rest[1] && n.file != nil {
				var all []any
				for i, a := range n.file.SharedWith {
					all = append(all, map[string]any{"id": fmt.Sprint("p", i), "roles": []string{"write"}, "grantedToV2": map[string]any{"user": map[string]any{"email": a, "displayName": a}}})
				}
				p.odata(w, r, all)
				return
			}
		}
		p.odata(w, r, nil)
	default:
		p.unknown(w, r)
	}
}

func (p *Provider) msDownload(w http.ResponseWriter, r *http.Request) {
	id, file, _ := strings.Cut(strings.Trim(r.URL.Path, "/"), "/")
	if d := p.Company.drive(id); d != nil {
		for _, f := range d.Files {
			if f.ID == file {
				http.ServeContent(w, r, "", f.Changed, strings.NewReader(string(f.Data)))
				return
			}
		}
	}
	p.unknown(w, r)
}

func (p *Provider) msPerson(w http.ResponseWriter, r *http.Request, x *Person, rest []string, may func(string) bool) {
	segment := func(i int) string {
		if i >= len(rest) {
			return ""
		}
		s, err := url.PathUnescape(rest[i])
		if err != nil {
			return rest[i]
		}
		return s
	}
	switch rest[0] {
	case "mailboxSettings":
		if !may("MailboxSettings.Read") {
			return
		}
		status := "disabled"
		if x.Away != "" {
			status = "alwaysEnabled"
		}
		answer(w, http.StatusOK, map[string]any{"userPurpose": x.Purpose, "timeZone": "W. Europe Standard Time",
			"automaticRepliesSetting": map[string]any{"status": status, "externalAudience": "all", "internalReplyMessage": x.Away, "externalReplyMessage": x.Away,
				"scheduledStartDateTime": map[string]any{"dateTime": "2026-12-20T00:00:00.0000000", "timeZone": "UTC"}, "scheduledEndDateTime": map[string]any{"dateTime": "2026-12-27T00:00:00.0000000", "timeZone": "UTC"}}})
	case "mailFolders":
		if may("Mail.Read") {
			p.msFolders(w, r, x, segment(1), segment(2))
		}
	case "messages":
		if !may("Mail.Read") {
			return
		}
		for _, m := range x.Mail {
			if m.ID == segment(1) && segment(2) == "$value" {
				_, _ = w.Write(m.Raw)
				return
			}
		}
		p.unknown(w, r)
	case "calendars", "events", "calendarGroups":
		if may("Calendars.Read") {
			p.msCalendar(w, r, x, rest)
		}
	case "contactFolders", "contacts":
		if may("Contacts.Read") {
			p.msContacts(w, r, x, rest)
		}
	case "drive":
		if may("Files.Read.All") {
			p.msDrive(w, r, x.Drive, rest[1:])
		}
	default:
		p.unknown(w, r)
	}
}

// msFolders are the mail folders: a path "A/B" is folder B in A.
func (p *Provider) msFolders(w http.ResponseWriter, r *http.Request, x *Person, id, what string) {
	type folder struct{ id, name, parent string }
	known := map[string]string{"Inbox": "inbox", "Sent": "sentitems", "Archive": "archive"}
	var all []folder
	for _, m := range x.Mail {
		path, parent := "", "root"
		for part := range strings.SplitSeq(m.Folder, "/") {
			path += "/" + part
			fid := "fld-" + fmt.Sprintf("%x", path)
			if !slices.ContainsFunc(all, func(f folder) bool { return f.id == fid }) {
				all = append(all, folder{fid, part, parent})
			}
			parent = fid
		}
	}
	view := func(f folder) map[string]any {
		var total, size, kids int
		for _, m := range x.Mail {
			if "fld-"+fmt.Sprintf("%x", "/"+m.Folder) == f.id {
				total++
				size += len(m.Raw)
			}
		}
		for _, k := range all {
			if k.parent == f.id {
				kids++
			}
		}
		name := map[string]string{"Inbox": "Posteingang", "Sent": "Gesendete Elemente", "Archive": "Archiv"}[f.name]
		if name == "" {
			name = f.name
		}
		return map[string]any{"id": f.id, "displayName": name, "parentFolderId": f.parent, "childFolderCount": kids, "totalItemCount": total, "unreadItemCount": 0, "isHidden": false,
			"singleValueExtendedProperties": []any{map[string]any{"id": "Long 0xe08", "value": fmt.Sprint(size)}}}
	}
	i := slices.IndexFunc(all, func(f folder) bool { return f.id == id || id != "" && known[f.name] == strings.ToLower(id) })
	list := func(parent string) {
		var out []any
		for _, f := range all {
			if f.parent == parent {
				out = append(out, view(f))
			}
		}
		p.odata(w, r, out)
	}
	switch {
	case id == "":
		list("root")
	case i < 0:
		answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "ErrorItemNotFound", "message": "no such folder"}})
	case what == "":
		answer(w, http.StatusOK, view(all[i]))
	case what == "childFolders":
		list(all[i].id)
	case what == "messageRules":
		p.odata(w, r, nil)
	case what == "messages":
		var out []any
		for _, m := range x.Mail {
			if "fld-"+fmt.Sprintf("%x", "/"+m.Folder) == all[i].id {
				flag := "notFlagged"
				if m.Marked {
					flag = "flagged"
				}
				out = append(out, map[string]any{"id": m.ID, "isRead": m.Read, "isDraft": false, "flag": map[string]any{"flagStatus": flag}, "categories": []string{},
					"receivedDateTime": stamp(m.At), "subject": m.Subject, "internetMessageId": "<" + m.ID + "@old.example>"})
			}
		}
		p.odata(w, r, out)
	default:
		p.unknown(w, r)
	}
}

func msTime(t time.Time) map[string]any {
	return map[string]any{"dateTime": t.UTC().Format("2006-01-02T15:04:05.0000000"), "timeZone": "UTC"}
}

func (p *Provider) msEvent(x *Person, e *Event) map[string]any {
	var who []any
	for _, a := range e.Attendees {
		who = append(who, map[string]any{"type": "required", "status": map[string]any{"response": "accepted", "time": stamp(base)}, "emailAddress": map[string]any{"name": a, "address": a}})
	}
	v := map[string]any{"id": e.ID, "type": "singleInstance", "iCalUId": e.UID, "subject": e.Title, "body": map[string]any{"contentType": "text", "content": ""},
		"start": msTime(e.Start), "end": msTime(e.End), "isAllDay": e.AllDay, "isCancelled": false, "isDraft": false, "sensitivity": "normal", "importance": "normal",
		"showAs": "busy", "categories": []string{}, "location": map[string]any{"displayName": e.Place}, "locations": []any{map[string]any{"displayName": e.Place}},
		"organizer": map[string]any{"emailAddress": map[string]any{"name": e.Organizer, "address": e.Organizer}}, "attendees": who, "isOrganizer": e.Organizer == x.Address,
		"createdDateTime": stamp(base), "lastModifiedDateTime": stamp(base), "isReminderOn": true, "reminderMinutesBeforeStart": 15, "originalStartTimeZone": "UTC",
		"originalEndTimeZone": "UTC", "hasAttachments": false, "seriesMasterId": nil, "recurrence": nil, "responseStatus": map[string]any{"response": "organizer"}}
	if e.Weekly > 0 {
		v["type"] = "seriesMaster"
		v["recurrence"] = map[string]any{"pattern": map[string]any{"type": "weekly", "interval": 1, "daysOfWeek": []string{strings.ToLower(e.Start.Weekday().String())}, "firstDayOfWeek": "monday"},
			"range": map[string]any{"type": "numbered", "startDate": e.Start.Format("2006-01-02"), "numberOfOccurrences": e.Weekly, "endDate": "0001-01-01", "recurrenceTimeZone": "UTC"}}
	}
	return v
}

func (p *Provider) msCalendar(w http.ResponseWriter, r *http.Request, x *Person, rest []string) {
	const cal = "cal-1"
	switch {
	case rest[0] == "calendars" && len(rest) == 1:
		if x.Purpose != "user" {
			p.odata(w, r, nil)
			return
		}
		p.odata(w, r, []any{map[string]any{"id": cal, "name": "Kalender", "isDefaultCalendar": true, "color": "auto", "hexColor": "", "canEdit": true, "canShare": true,
			"owner": map[string]any{"name": x.Name, "address": x.Address}}})
	case rest[0] == "calendars" && len(rest) == 3 && rest[2] == "events":
		var all []any
		for _, e := range x.Events {
			all = append(all, p.msEvent(x, e))
		}
		p.odata(w, r, all)
	case rest[0] == "calendars" && len(rest) == 3 && rest[2] == "calendarView":
		var all []any
		from, _ := time.Parse(time.RFC3339, r.URL.Query().Get("startDateTime"))
		to, _ := time.Parse(time.RFC3339, r.URL.Query().Get("endDateTime"))
		exceptions := strings.Contains(r.URL.Query().Get("$filter"), "exception")
		for _, e := range x.Events {
			for i := range e.Weekly {
				start := e.Start.AddDate(0, 0, 7*i)
				if moved := e.Moved > 0 && i == e.Moved; moved != exceptions || start.Before(from) || start.After(to) {
					continue
				}
				v := p.msEvent(x, e)
				v["id"], v["seriesMasterId"], v["recurrence"] = fmt.Sprintf("%s-o%d", e.ID, i), e.ID, nil
				v["type"], v["originalStart"] = "occurrence", stamp(start)
				v["start"], v["end"] = msTime(start), msTime(start.Add(e.End.Sub(e.Start)))
				if exceptions {
					v["type"] = "exception"
					v["start"], v["end"] = msTime(start.Add(time.Hour)), msTime(start.Add(time.Hour).Add(e.End.Sub(e.Start)))
				}
				all = append(all, v)
			}
		}
		p.odata(w, r, all)
	case rest[0] == "events" && len(rest) >= 2:
		i := slices.IndexFunc(x.Events, func(e *Event) bool { return e.ID == rest[1] })
		if i < 0 {
			p.unknown(w, r)
			return
		}
		if len(rest) == 2 {
			answer(w, http.StatusOK, p.msEvent(x, x.Events[i]))
			return
		}
		p.odata(w, r, nil)
	default:
		p.unknown(w, r)
	}
}

func (p *Provider) msContacts(w http.ResponseWriter, r *http.Request, x *Person, rest []string) {
	view := func() (all []any) {
		for _, c := range x.Contacts {
			all = append(all, map[string]any{"id": c.ID, "displayName": c.First + " " + c.Last, "givenName": c.First, "surname": c.Last, "companyName": c.Firm,
				"emailAddresses": []any{map[string]any{"name": c.First, "address": c.Mail}}, "businessPhones": []string{c.Phone}, "homePhones": []string{}, "mobilePhone": nil,
				"createdDateTime": stamp(base), "lastModifiedDateTime": stamp(base), "categories": []string{}})
		}
		return all
	}
	switch {
	case rest[0] == "contactFolders" && len(rest) == 1:
		p.odata(w, r, nil)
	case rest[0] == "contactFolders" && len(rest) == 2 && rest[1] == "contacts":
		answer(w, http.StatusOK, map[string]any{"id": "cf-default", "displayName": "Kontakte", "parentFolderId": "root"})
	case rest[0] == "contactFolders" && rest[len(rest)-1] == "childFolders":
		p.odata(w, r, nil)
	case rest[len(rest)-1] == "contacts":
		p.odata(w, r, view())
	case rest[len(rest)-1] == "$value":
		answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "ImageNotFound", "message": "no photo"}})
	default:
		for _, v := range view() {
			if v.(map[string]any)["id"] == rest[len(rest)-1] {
				answer(w, http.StatusOK, v)
				return
			}
		}
		p.unknown(w, r)
	}
}
