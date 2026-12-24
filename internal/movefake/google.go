package movefake

import (
	"crypto/md5" //nolint:gosec // what Google names a file's content by
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The service account a super admin makes for the move.
const (
	GoogleClientID = "104857600000000000001"
	googleAccount  = "umzug@umzug-123456.iam.gserviceaccount.com"
)

// ServiceAccount makes the key file Google hands out for the account.
func (p *Provider) ServiceAccount() []byte {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	p.mu.Lock()
	id := fmt.Sprintf("key%d", len(p.keys)+1)
	p.keys[id] = true
	p.mu.Unlock()
	raw, _ := json.Marshal(map[string]string{"type": "service_account", "project_id": "umzug-123456", "private_key_id": id,
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "client_email": googleAccount, "client_id": GoogleClientID,
		"auth_uri": "https://accounts.google.com/o/oauth2/auth", "token_uri": "https://oauth2.googleapis.com/token"})
	return raw
}

func (p *Provider) googleToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	parts := strings.Split(r.Form.Get("assertion"), ".")
	var head, c map[string]any
	if len(parts) == 3 {
		h, _ := base64.RawURLEncoding.DecodeString(parts[0])
		b, _ := base64.RawURLEncoding.DecodeString(parts[1])
		_, _ = json.Unmarshal(h, &head), json.Unmarshal(b, &c)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c["iss"] != googleAccount || head["kid"] != nil && !p.keys[fmt.Sprint(head["kid"])] {
		oauthError(w, "invalid_grant", "Invalid JWT Signature.")
		return
	}
	scopes := strings.Fields(fmt.Sprint(c["scope"]))
	if sub := c["sub"]; sub != nil && sub != "" {
		allowed := strings.FieldsFunc(p.delegate[GoogleClientID], func(r rune) bool { return r == ',' || r == ' ' })
		for _, s := range scopes {
			if !slices.Contains(allowed, s) {
				say(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized_client",
					"error_description": "Client is unauthorized to retrieve access tokens using this method, or client not authorized for any of the scopes requested."})
				return
			}
		}
		if p.Company.person(fmt.Sprint(sub)) == nil {
			oauthError(w, "invalid_grant", "Invalid email or User ID")
			return
		}
	}
	say(w, http.StatusOK, map[string]any{"token_type": "Bearer", "expires_in": 3599, "access_token": jwt(map[string]any{"sub": c["sub"], "scope": strings.Join(scopes, " ")})})
}

func googleRefuses(w http.ResponseWriter, status int, reason, text string) {
	say(w, status, map[string]any{"error": map[string]any{"code": status, "message": text, "errors": []any{map[string]any{"reason": reason, "message": text}}}})
}

func (p *Provider) google(w http.ResponseWriter, r *http.Request, host string) {
	c := claimsOf(r)
	if c == nil {
		googleRefuses(w, http.StatusUnauthorized, "authError", "Invalid Credentials")
		return
	}
	who := p.Company.person(fmt.Sprint(c["sub"]))
	may := func(any ...string) bool {
		have := strings.Fields(fmt.Sprint(c["scope"]))
		if slices.ContainsFunc(any, func(s string) bool { return slices.Contains(have, "https://www.googleapis.com/auth/"+s) }) {
			return true
		}
		googleRefuses(w, http.StatusForbidden, "insufficientPermissions", "Request had insufficient authentication scopes.")
		return false
	}
	path := r.URL.Path
	switch {
	case host == "iam.googleapis.com" && r.Method == http.MethodDelete:
		if may("cloud-platform") {
			p.mu.Lock()
			delete(p.keys, path[strings.LastIndex(path, "/")+1:])
			p.mu.Unlock()
			say(w, http.StatusOK, map[string]any{})
		}
	case who == nil:
		googleRefuses(w, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
	case strings.HasPrefix(path, "/admin/directory/v1/"):
		if !who.Admin {
			googleRefuses(w, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
			return
		}
		p.directory(w, r, strings.Split(strings.TrimPrefix(path, "/admin/directory/v1/"), "/"), may)
	case strings.HasPrefix(path, "/groups/v1/groups/"):
		say(w, http.StatusOK, map[string]any{"enableCollaborativeInbox": "false", "whoCanPostMessage": "ANYONE_CAN_POST", "isArchived": "false"})
	case strings.HasPrefix(path, "/gmail/v1/users/"):
		if may("gmail.readonly") {
			p.gmail(w, r, who, strings.Split(strings.TrimPrefix(path, "/gmail/v1/users/"), "/")[1:])
		}
	case strings.HasPrefix(path, "/calendar/v3/"):
		if may("calendar.readonly") {
			p.gcal(w, r, who, strings.TrimPrefix(path, "/calendar/v3/"))
		}
	case host == "people.googleapis.com":
		if may("contacts.readonly", "contacts.other.readonly") {
			p.people(w, r, who, path)
		}
	case strings.HasPrefix(path, "/drive/v3/"):
		if may("drive.readonly", "drive") {
			p.gdrive(w, r, who, strings.Split(strings.TrimPrefix(path, "/drive/v3/"), "/"))
		}
	default:
		p.unknown(w, r)
	}
}

func (p *Provider) list(w http.ResponseWriter, r *http.Request, name string, all []any) {
	if all == nil {
		all = []any{}
	}
	page, next := slice(all, r.URL.Query().Get("pageToken"), p.Page)
	v := map[string]any{name: page}
	if next != "" {
		v["nextPageToken"] = next
	}
	say(w, http.StatusOK, v)
}

func (p *Provider) directory(w http.ResponseWriter, r *http.Request, parts []string, may func(...string) bool) {
	user := func(x *Person) map[string]any {
		first, last, _ := strings.Cut(x.Name, " ")
		return map[string]any{"id": x.ID, "primaryEmail": x.Address, "name": map[string]any{"fullName": x.Name, "givenName": first, "familyName": last},
			"aliases": x.Aliases, "suspended": x.Locked, "archived": false, "isMailboxSetup": true, "isAdmin": x.Admin}
	}
	switch {
	case parts[0] == "users" && may("admin.directory.user.readonly"):
		if len(parts) == 2 {
			if x := p.Company.person(parts[1]); x != nil {
				say(w, http.StatusOK, user(x))
				return
			}
			googleRefuses(w, http.StatusNotFound, "notFound", "Resource Not Found: userKey")
			return
		}
		var all []any
		for _, x := range p.Company.People {
			// Google has no shared mailboxes and no rooms among its users.
			if x.Purpose == "user" {
				all = append(all, user(x))
			}
		}
		p.list(w, r, "users", all)
	case parts[0] == "users":
	case parts[0] == "groups" && may("admin.directory.group.readonly"):
		if len(parts) == 1 {
			var all []any
			for _, g := range p.Company.Groups {
				all = append(all, map[string]any{"id": g.ID, "email": g.Address, "name": g.Name})
			}
			p.list(w, r, "groups", all)
			return
		}
		for _, g := range p.Company.Groups {
			if g.ID == parts[1] || g.Address == parts[1] {
				var all []any
				for _, m := range append(slices.Clone(g.Members), g.Outside...) {
					all = append(all, map[string]any{"id": "m-" + m, "email": m, "type": "USER", "role": "MEMBER", "status": "ACTIVE", "delivery_settings": "ALL_MAIL"})
				}
				p.list(w, r, "members", all)
				return
			}
		}
		p.unknown(w, r)
	case parts[0] == "groups":
	case parts[0] == "customer" && len(parts) > 2 && parts[2] == "domains":
		p.list(w, r, "domains", []any{map[string]any{"domainName": p.Company.Domain, "verified": true, "isPrimary": true}})
	case parts[0] == "customer" && len(parts) > 2 && parts[2] == "domainaliases":
		p.list(w, r, "domainAliases", nil)
	case parts[0] == "customer" && len(parts) > 2 && parts[2] == "resources":
		var all []any
		for _, x := range p.Company.People {
			if x.Purpose == "room" {
				all = append(all, map[string]any{"resourceId": x.ID, "resourceEmail": "c_188@resource.calendar.google.com", "resourceName": x.Name, "resourceCategory": "CONFERENCE_ROOM", "capacity": 8})
			}
		}
		p.list(w, r, "items", all)
	case parts[0] == "customers":
		say(w, http.StatusOK, map[string]any{"id": "C01", "customerDomain": p.Company.Domain, "postalAddress": map[string]any{"organizationName": p.Company.Name}})
	default:
		p.unknown(w, r)
	}
}

func (p *Provider) gmail(w http.ResponseWriter, r *http.Request, x *Person, rest []string) {
	label := func(folder string) string {
		return map[string]string{"Inbox": "INBOX", "Sent": "SENT"}[folder]
	}
	switch {
	case rest[0] == "profile":
		say(w, http.StatusOK, map[string]any{"emailAddress": x.Address, "messagesTotal": len(x.Mail), "threadsTotal": len(x.Mail), "historyId": "1"})
	case rest[0] == "labels":
		all := []any{}
		for _, id := range []string{"INBOX", "SENT", "DRAFT", "SPAM", "TRASH", "UNREAD", "STARRED", "IMPORTANT"} {
			all = append(all, map[string]any{"id": id, "name": id, "type": "system"})
		}
		seen := map[string]bool{}
		for _, m := range x.Mail {
			// An archived mail at Gmail is one without a label.
			if label(m.Folder) == "" && m.Folder != "Archive" && !seen[m.Folder] {
				seen[m.Folder] = true
				all = append(all, map[string]any{"id": fmt.Sprintf("Label_%x", m.Folder), "name": m.Folder, "type": "user"})
			}
		}
		say(w, http.StatusOK, map[string]any{"labels": all})
	case rest[0] == "messages" && len(rest) == 1:
		var all []any
		want := r.URL.Query()["labelIds"]
		for _, m := range x.Mail {
			if have := gmailLabels(m); !slices.ContainsFunc(want, func(l string) bool { return !slices.Contains(have, l) }) {
				all = append(all, map[string]any{"id": m.ID, "threadId": m.ID})
			}
		}
		page, next := slice(all, r.URL.Query().Get("pageToken"), p.Page)
		v := map[string]any{"messages": page, "resultSizeEstimate": len(all)}
		if len(all) == 0 {
			delete(v, "messages")
		}
		if next != "" {
			v["nextPageToken"] = next
		}
		say(w, http.StatusOK, v)
	case rest[0] == "messages" && len(rest) == 2:
		for _, m := range x.Mail {
			if m.ID == rest[1] {
				say(w, http.StatusOK, map[string]any{"id": m.ID, "threadId": m.ID, "labelIds": gmailLabels(m), "internalDate": fmt.Sprint(m.At.UnixMilli()),
					"sizeEstimate": len(m.Raw), "raw": base64.URLEncoding.EncodeToString(m.Raw)})
				return
			}
		}
		googleRefuses(w, http.StatusNotFound, "notFound", "Requested entity was not found.")
	case rest[0] == "settings" && rest[1] == "filters":
		say(w, http.StatusOK, map[string]any{})
	case rest[0] == "settings" && rest[1] == "autoForwarding":
		say(w, http.StatusOK, map[string]any{"enabled": false})
	case rest[0] == "settings" && rest[1] == "vacation":
		say(w, http.StatusOK, map[string]any{"enableAutoReply": x.Away != "", "responseSubject": "Abwesend", "responseBodyPlainText": x.Away, "restrictToContacts": false, "restrictToDomain": false})
	case rest[0] == "settings" && rest[1] == "sendAs":
		say(w, http.StatusOK, map[string]any{"sendAs": []any{map[string]any{"sendAsEmail": x.Address, "displayName": x.Name, "isPrimary": true, "isDefault": true, "signature": "Viele Gruesse"}}})
	case rest[0] == "settings" && rest[1] == "delegates", rest[0] == "settings" && rest[1] == "forwardingAddresses":
		say(w, http.StatusOK, map[string]any{})
	default:
		p.unknown(w, r)
	}
}

func gmailLabels(m *Message) []string {
	var l []string
	switch m.Folder {
	case "Inbox":
		l = append(l, "INBOX")
	case "Sent":
		l = append(l, "SENT")
	case "Archive":
	default:
		l = append(l, fmt.Sprintf("Label_%x", m.Folder))
	}
	if !m.Read {
		l = append(l, "UNREAD")
	}
	if m.Marked {
		l = append(l, "STARRED")
	}
	return l
}

func (p *Provider) gcal(w http.ResponseWriter, r *http.Request, x *Person, path string) {
	if strings.HasPrefix(path, "users/me/calendarList") {
		p.list(w, r, "items", []any{
			map[string]any{"id": x.Address, "summary": x.Address, "primary": true, "accessRole": "owner", "timeZone": "Europe/Berlin", "selected": true, "backgroundColor": "#9fe1e7", "dataOwner": x.Address},
			map[string]any{"id": "de.german#holiday@group.v.calendar.google.com", "summary": "Feiertage", "accessRole": "reader", "timeZone": "Europe/Berlin"}})
		return
	}
	if !strings.HasSuffix(path, "/events") {
		p.unknown(w, r)
		return
	}
	var all []any
	for _, e := range x.Events {
		when := func(h int, at bool) map[string]any {
			t := e.Start
			if at {
				t = e.End
			}
			if e.AllDay {
				return map[string]any{"date": t.Format("2006-01-02")}
			}
			return map[string]any{"dateTime": t.AddDate(0, 0, 7*(h/100)).Add(hours(h % 100)).Format("2006-01-02T15:04:05Z07:00"), "timeZone": "Europe/Berlin"}
		}
		var who []any
		for _, a := range e.Attendees {
			who = append(who, map[string]any{"email": a, "responseStatus": "accepted"})
		}
		v := map[string]any{"kind": "calendar#event", "id": e.ID, "status": "confirmed", "iCalUID": e.UID, "sequence": 0, "summary": e.Title, "location": e.Place,
			"start": when(0, false), "end": when(0, true), "organizer": map[string]any{"email": e.Organizer, "self": e.Organizer == x.Address}, "creator": map[string]any{"email": e.Organizer},
			"attendees": who, "reminders": map[string]any{"useDefault": true}, "created": stamp(base), "updated": stamp(base), "eventType": "default"}
		if e.Weekly > 0 {
			v["recurrence"] = []string{fmt.Sprintf("RRULE:FREQ=WEEKLY;COUNT=%d", e.Weekly)}
			if e.Moved > 0 {
				all = append(all, map[string]any{"kind": "calendar#event", "id": e.ID + "_o", "status": "confirmed", "iCalUID": e.UID, "summary": e.Title, "recurringEventId": e.ID,
					"originalStartTime": when(100*e.Moved, false), "start": when(100*e.Moved+1, false), "end": when(100*e.Moved+1, true), "organizer": v["organizer"], "attendees": who,
					"created": stamp(base), "updated": stamp(base), "eventType": "default"})
			}
		}
		all = append(all, v)
	}
	p.list(w, r, "items", all)
}

func (p *Provider) people(w http.ResponseWriter, r *http.Request, x *Person, path string) {
	switch {
	case strings.HasPrefix(path, "/v1/contactGroups"):
		p.list(w, r, "contactGroups", []any{map[string]any{"resourceName": "contactGroups/myContacts", "groupType": "SYSTEM_CONTACT_GROUP", "name": "myContacts"}})
	case strings.HasPrefix(path, "/v1/otherContacts"):
		p.list(w, r, "otherContacts", nil)
	case strings.HasPrefix(path, "/v1/people/me/connections"):
		var all []any
		for _, c := range x.Contacts {
			all = append(all, map[string]any{"resourceName": "people/" + c.ID, "names": []any{map[string]any{"displayName": c.First + " " + c.Last, "givenName": c.First, "familyName": c.Last}},
				"emailAddresses": []any{map[string]any{"value": c.Mail, "type": "work"}}, "phoneNumbers": []any{map[string]any{"value": c.Phone, "type": "work"}},
				"organizations": []any{map[string]any{"name": c.Firm}}, "memberships": []any{map[string]any{"contactGroupMembership": map[string]any{"contactGroupResourceName": "contactGroups/myContacts"}}}})
		}
		p.list(w, r, "connections", all)
	default:
		p.unknown(w, r)
	}
}

var inParents = regexp.MustCompile(`'([^']+)' in parents`)

func (p *Provider) gdrive(w http.ResponseWriter, r *http.Request, x *Person, parts []string) {
	q := r.URL.Query()
	view := func(d *Drive, n *node, shared bool) map[string]any {
		v := map[string]any{"kind": "drive#file", "id": n.id, "name": n.name, "parents": []string{n.parent}, "modifiedTime": "2026-11-02T09:00:00.000Z", "createdTime": "2026-11-02T09:00:00.000Z", "trashed": false,
			"mimeType": "application/vnd.google-apps.folder", "ownedByMe": true, "capabilities": map[string]any{"canDownload": true}}
		if shared {
			v["driveId"] = d.ID
		}
		if n.file == nil {
			return v
		}
		v["modifiedTime"] = n.file.Changed.Format("2006-01-02T15:04:05.000Z")
		v["shared"] = len(n.file.SharedWith) > 0
		if n.file.Native != "" {
			v["mimeType"] = "application/vnd.google-apps." + n.file.Native
			if n.file.Native == "spreadsheet" {
				v["exportLinks"] = map[string]any{"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "https://www.googleapis.com/drive/v3/files/" + n.id + "/export?mimeType=" + url.QueryEscape("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")}
			}
			return v
		}
		v["mimeType"], v["size"] = "application/octet-stream", fmt.Sprint(len(n.file.Data))
		v["md5Checksum"] = fmt.Sprintf("%x", md5.Sum(n.file.Data))
		var perms []any
		for i, a := range n.file.SharedWith {
			perms = append(perms, map[string]any{"id": fmt.Sprint(i), "type": "user", "role": "writer", "emailAddress": a})
		}
		v["permissions"] = perms
		return v
	}
	drives := map[*Drive]bool{}
	if x.Drive != nil {
		drives[x.Drive] = false
	}
	for _, d := range p.Company.Shared {
		if x.Admin || slices.Contains(d.Members, x.Address) {
			drives[d] = true
		}
	}
	switch {
	case parts[0] == "about":
		say(w, http.StatusOK, map[string]any{"user": map[string]any{"emailAddress": x.Address}, "storageQuota": map[string]any{"limit": "32212254720",
			"usage": fmt.Sprint(x.Drive.size() + mailSize(x)), "usageInDrive": fmt.Sprint(x.Drive.size()), "usageInDriveTrash": "0"},
			"exportFormats": map[string]any{"application/vnd.google-apps.spreadsheet": []string{"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
				"application/vnd.google-apps.document": []string{"application/vnd.openxmlformats-officedocument.wordprocessingml.document"}}, "importFormats": map[string]any{}})
	case parts[0] == "drives" && len(parts) == 1:
		var all []any
		for _, d := range p.Company.Shared {
			all = append(all, map[string]any{"kind": "drive#drive", "id": d.ID, "name": d.Name})
		}
		p.list(w, r, "drives", all)
	case parts[0] == "drives":
		d := p.Company.drive(parts[1])
		if d == nil {
			p.unknown(w, r)
			return
		}
		say(w, http.StatusOK, map[string]any{"kind": "drive#drive", "id": d.ID, "name": d.Name})
	case parts[0] == "files" && len(parts) == 1:
		var all []any
		in := inParents.FindAllStringSubmatch(q.Get("q"), -1)
		for d, shared := range drives {
			if id := q.Get("driveId"); id != "" && id != d.ID || id == "" && shared {
				continue
			}
			for _, n := range d.tree() {
				if len(in) == 0 || slices.ContainsFunc(in, func(m []string) bool {
					return m[1] == n.parent || m[1] == "root" && n.parent == "root-"+d.ID || m[1] == d.ID && n.parent == "root-"+d.ID
				}) {
					all = append(all, view(d, n, shared))
				}
			}
		}
		p.list(w, r, "files", all)
	case parts[0] == "files":
		if d := p.Company.drive(parts[1]); d != nil && len(parts) == 3 && parts[2] == "permissions" && len(d.Members) > 0 {
			var all []any
			for i, m := range d.Members {
				all = append(all, map[string]any{"id": fmt.Sprint(i), "type": "user", "emailAddress": m, "role": []string{"organizer", "writer"}[min(i, 1)]})
			}
			p.list(w, r, "permissions", all)
			return
		}
		for d, shared := range drives {
			if parts[1] == "root" && !shared || parts[1] == "root-"+d.ID || parts[1] == d.ID {
				say(w, http.StatusOK, map[string]any{"kind": "drive#file", "id": "root-" + d.ID, "name": "My Drive", "mimeType": "application/vnd.google-apps.folder"})
				return
			}
			for _, n := range d.tree() {
				if n.id != parts[1] {
					continue
				}
				switch {
				case len(parts) > 2 && parts[2] == "permissions":
					p.list(w, r, "permissions", asList(view(d, n, shared)["permissions"]))
				case len(parts) > 2 && parts[2] == "export":
					_, _ = w.Write(n.file.Data)
				case q.Get("alt") == "media":
					http.ServeContent(w, r, "", n.file.Changed, strings.NewReader(string(n.file.Data)))
				default:
					say(w, http.StatusOK, view(d, n, shared))
				}
				return
			}
		}
		googleRefuses(w, http.StatusNotFound, "notFound", "File not found: "+parts[1])
	case parts[0] == "changes":
		say(w, http.StatusOK, map[string]any{"startPageToken": "1", "changes": []any{}, "newStartPageToken": "1"})
	default:
		p.unknown(w, r)
	}
}

func mailSize(x *Person) (n int64) {
	for _, m := range x.Mail {
		n += int64(len(m.Raw))
	}
	return n
}

func hours(n int) time.Duration { return time.Duration(n) * time.Hour }

// say answers as Google does, which leaves out what is empty.
func say(w http.ResponseWriter, status int, v any) {
	raw, _ := json.Marshal(v)
	var x any
	_ = json.Unmarshal(raw, &x)
	answer(w, status, prune(x))
}

func prune(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if x == nil {
				delete(v, k)
				continue
			}
			v[k] = prune(x)
		}
	case []any:
		for i := range v {
			v[i] = prune(v[i])
		}
	}
	return v
}
