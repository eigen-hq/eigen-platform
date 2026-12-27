package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// Before a person says yes to a call of the platform, the card says in a line
// what it does, as the record tells it afterwards ("Limit what Nextcloud sends
// out"), and below it every value of the call that the line does not name, each
// with a word for what it is (E-1283). Nothing of the call is left out: a yes
// counts for what the person saw.

// callWords is a deed with the values its words leave out.
type callWords struct {
	deed
	With []callValue
}

// callValue is one of them.
type callValue struct {
	Name string `json:"name" said:"platform"`
	// Value is a text, a number, true or false, or null for nothing.
	Value any `json:"value"`
}

// whole is the callWords as one text, for a model.
func (t callWords) whole() string {
	if len(t.With) == 0 {
		return t.deed.whole()
	}
	var with []string
	for _, v := range t.With {
		with = append(with, fmt.Sprintf("%s: %v", v.Name, cmp.Or(v.Value, any("nothing"))))
	}
	return strings.TrimSuffix(t.deed.whole(), ".") + " (" + strings.Join(with, "; ") + ")"
}

// valueNames are what a person calls the fields of a call. One that is not
// here goes by its own name in the contract, its words apart.
var valueNames = map[string]string{
	"add": "Who comes in", "address": "Address", "addresses": "Addresses", "agent": "Agent", "agents": "For these agents", "aiDay": "AI calls a day",
	"allow": "May reach", "allowed": "Allowed", "answer": "Answer", "app": "App", "appSec": "Checks what visitors send", "apply": "New versions go in",
	"appTools": "Apps it works with", "apps": "Apps", "askFirst": "Asks first", "backup": "Backup", "backups": "With the backups", "bandwidth": "Bandwidth",
	"bans": "Locks attackers out", "body": "Text", "branch": "Branch", "bucket": "Bucket", "catalog": "App in the catalog", "code": "Code", "comment": "Comment",
	"communityBlocklist": "Uses the shared list of attackers", "day": "A day", "deleteData": "With all its data", "description": "What it is for", "domain": "Domain",
	"email": "Mail address", "enabled": "Switched on", "endpoint": "Address", "every": "How often", "everyone": "For everyone", "fanOut": "Connections a minute",
	"fast": "Fast model", "follow": "Follows", "for": "For whom", "from": "From", "groups": "Groups", "guest": "From outside the company", "host": "Server",
	"hosts": "Addresses it connects to", "hour": "An hour", "hours": "Hours", "id": "Number", "instructions": "Instructions", "invite": "Gets an invite by mail",
	"keepOut": "Keeps unsafe computers out", "kind": "Kind", "language": "Language", "level": "How much it may do", "limit": "At most", "limits": "Limits",
	"machine": "For a program", "mailDay": "Mails a day", "mailHold": "Holds mail that stands out", "mailHour": "Mails an hour", "mailbox": "Mailbox",
	"maxTasks": "Tasks at once", "mbit": "Megabits a second", "memory": "Memory", "minutes": "Minutes", "mode": "When", "model": "Model", "monthly": "A month",
	"name": "Name", "note": "Note", "office": "Addresses of the office", "off": "Switched off", "on": "Switched on", "order": "In this order", "outcome": "Answer",
	"parent": "Department", "passwordMinLength": "Letters of a password at least", "path": "Path", "paused": "Paused", "people": "People", "port": "Port",
	"product": "Product", "provider": "Provider", "quietFrom": "Quiet from", "quietTo": "Quiet until", "reach": "Opens from", "readOnly": "Only reads with",
	"readers": "Who reads it", "reason": "Reason", "ref": "Version", "refuse": "May not reach", "remove": "Who goes", "reputation": "Lists it asks",
	"rules": "Rules", "screen": "Minutes until the screen locks", "secondFactorRequired": "Everyone needs a second factor", "sends": "Writes from it too",
	"server": "Server", "setup": "Setup", "start": "Starts at", "text": "Text", "timeZone": "Time zone", "title": "Name", "to": "To", "tokensPerHour": "Tokens an hour",
	"until": "Until", "updates": "Updates by themselves", "url": "Address", "user": "Person", "username": "Username", "verdict": "Verdict", "version": "Version",
	"what": "What for", "who": "Who may", "why": "Why", "windows": "When", "withoutKinds": "Leaves out", "withoutTools": "Works without",
}

// valueName is what a person calls a field.
func valueName(field string) string {
	if n := valueNames[field]; n != "" {
		return n
	}
	var b strings.Builder
	for i, r := range field {
		switch {
		case i == 0:
			r = unicode.ToUpper(r)
		case unicode.IsUpper(r) || r == '_' || r == '-':
			b.WriteByte(' ')
			if r = unicode.ToLower(r); r == '_' || r == '-' {
				continue
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

// numbered are kinds of things that only have a number, or a name nobody
// knows them by.
var numbered = map[string]bool{"action": true, "alert": true, "assistant": true, "attachment": true, "backup": true, "change": true, "context": true, "device": true,
	"handoff": true, "key": true, "model-key": true, "note": true, "password": true, "promise": true, "quarantine": true, "request": true, "right": true,
	"session": true, "task": true, "todo": true}

// wordsFor says what op does with p, which needs no yes of its own, to the
// person who decides on it.
func (s *Server) wordsFor(ctx context.Context, c *Caller, op *callable, p planOperation) callWords {
	t := &wording{s: s, ctx: ctx, c: c, op: op, p: p, told: map[string]bool{}}
	says := t.known()
	if says == "" {
		says = cmp.Or(say.Deed(op.ID, t.names()), op.inWords())
	}
	return callWords{deed{Says: says}, t.rest()}
}

// wording puts one call into words. told are the values its line names, as
// "path/name" or "body/title".
type wording struct {
	s    *Server
	ctx  context.Context
	c    *Caller
	op   *callable
	p    planOperation
	told map[string]bool
	now  *peopleNow
}

func (t *wording) people() peopleNow {
	if t.now == nil {
		now, _ := t.s.peopleNow(t.ctx) // what is not known keeps the name the call has
		t.now = &now
	}
	return *t.now
}

// body reads a field of the body and counts it as told.
func (t *wording) body(field string, into any) bool {
	raw, ok := t.p.Body[field]
	if !ok || json.Unmarshal(raw, into) != nil {
		return false
	}
	t.told["body/"+field] = true
	return true
}

func (t *wording) app(name string) string {
	a, err := t.s.app(t.ctx, name)
	if err != nil {
		return name
	}
	return t.s.calledApart(t.ctx, t.c, a)
}

// known is a call that a plan has a step of its own for, or that people make
// often, in words that fit it; "" for every other.
func (t *wording) known() string {
	k := func() *planKnows { return &planKnows{groups: t.people().groups, users: t.people().users} }
	switch t.op.ID {
	case "changeGroupMembers":
		m := planMembers{Group: t.p.Path["name"]}
		t.body("add", &m.Add)
		t.body("remove", &m.Remove)
		if len(m.Add)+len(m.Remove) == 0 {
			return ""
		}
		t.told["path/name"] = true
		return membersSays(&m, k())
	case "setAccess":
		app, err := t.s.app(t.ctx, t.p.Path["name"])
		if err != nil || calledTo(t.c.Username, app) != titleOf(app) {
			return ""
		}
		a := planAccess{App: app.Name}
		if groups, people := t.body("groups", &a.Groups), t.body("people", &a.People); !groups && !people {
			return ""
		}
		t.told["path/name"] = true
		return accessSays(&a, app, k())
	case "createUser":
		var u planPerson
		if machine := false; json.Unmarshal(t.p.Body["machine"], &machine) == nil && machine || !t.body("name", &u.Name) || !t.body("username", &u.Username) {
			return ""
		}
		t.body("email", &u.Email)
		t.body("invite", &u.Invite)
		t.body("guest", &u.Guest)
		t.body("apps", &u.Apps)
		t.body("until", &u.Until)
		var apps []*cellv1.App
		for _, name := range u.Apps {
			if a, err := t.s.app(t.ctx, name); err == nil {
				apps = append(apps, a)
			}
		}
		return personSays(&u, nil, apps)
	case "createMyRequest":
		return t.request()
	case "setWebAccess":
		if on := false; t.body("enabled", &on) {
			if on {
				return "Let the agents search the web and read pages there"
			}
			return "Keep the agents off the web"
		}
	case "switchDevices":
		if on := false; t.body("enabled", &on) {
			if on {
				return "Let computers join"
			}
			return "Let no more computers join"
		}
	}
	return ""
}

// request is what somebody asks the admins for.
func (t *wording) request() string {
	var kind, app, entry, product, who string
	t.body("kind", &kind)
	t.body("app", &app)
	t.body("catalog", &entry)
	if t.body("for", &who); who != "me" {
		delete(t.told, "body/for")
	}
	switch kind {
	case cellv1.RequestAccess:
		return "Ask the admins to let you open " + t.app(app)
	case cellv1.RequestShare:
		return "Ask the admins to open " + t.app(app) + " to more people"
	}
	if entry != "" {
		if e, err := t.s.catalogEntry(entry); err == nil {
			return "Ask the admins for " + titleOf(e)
		}
		return "Ask the admins for " + entry
	}
	if t.body("product", &product); product != "" {
		return "Ask the admins for " + begin(product, 120)
	}
	return "Ask the admins for a new app"
}

// names are what the call is on, as say.Deed takes them.
func (t *wording) names() map[string]string {
	out := map[string]string{}
	var on, others []string
	parts := strings.Split(t.op.Path, "/")
	for i, part := range parts {
		in, ok := strings.CutPrefix(part, "{")
		in = strings.TrimSuffix(in, "}")
		v := t.p.Path[in]
		if !ok || v == "" {
			continue
		}
		kind := strings.TrimSuffix(parts[i-1], "s")
		switch kind {
		case "people":
			kind = "user"
		case "shared-mailboxe", "shared":
			kind = "mailbox"
		case "app-key", "leftover", "update":
			kind = "app"
		}
		if numbered[kind] {
			continue
		}
		called := v
		switch kind {
		case "app":
			called = t.app(v)
		case "user", "group":
			called = t.people().called(kind + "/" + v)
		}
		t.told["path/"+in] = true
		on = append(on, called)
		if out[kind] == "" {
			out[kind] = called
		}
		if kind != "group" {
			others = append(others, called)
		}
	}
	if len(on) == 0 {
		for _, f := range []string{"app", "title", "name"} {
			var v string
			if !t.body(f, &v) || v == "" {
				continue
			}
			if on = []string{begin(v, 120)}; f == "app" {
				on = []string{t.app(v)}
			}
			break
		}
	}
	out["on"], out["others"] = cell.AndList(on), cell.AndList(others)
	if said := say.Deed(t.op.ID, out); !slices.ContainsFunc(on, func(n string) bool { return strings.Contains(said, n) }) {
		clear(t.told) // no word for it in the line, so it stands below
	}
	return out
}

// rest are the values of the call that its line does not say.
func (t *wording) rest() []callValue {
	var out []callValue
	for _, in := range []struct {
		at   string
		vals map[string]string
	}{{"path/", t.p.Path}, {"query/", t.p.Query}} {
		for _, k := range slices.Sorted(maps.Keys(in.vals)) {
			if !t.told[in.at+k] {
				out = append(out, callValue{valueName(k), t.value(k, in.vals[k])})
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(t.p.Body)) {
		var v any
		if t.told["body/"+k] || json.Unmarshal(t.p.Body[k], &v) != nil {
			continue
		}
		out = append(out, callValue{valueName(k), t.value(k, v)})
	}
	if t.p.File != nil {
		out = append(out, callValue{"File", t.p.File.says()})
	}
	return out
}

// value is a value as a person reads it: names for what has one and a list
// with commas, in full, and a long text with how much more of it there is.
func (t *wording) value(field string, v any) any {
	switch v := v.(type) {
	case string:
		if at, err := time.Parse(time.RFC3339, v); err == nil {
			return at.UTC().Format(cell.Stamp)
		}
		return clipped(t.called(field, v))
	case []any:
		if len(v) == 0 {
			return nil
		}
		var all []string
		for _, x := range v {
			text, ok := x.(string)
			if !ok {
				return inJSON(v)
			}
			all = append(all, t.called(field, text))
		}
		return strings.Join(all, ", ")
	case map[string]any:
		if len(v) == 0 {
			return nil
		}
		return inJSON(v)
	}
	return v
}

// called is what people call the thing a field names.
func (t *wording) called(field, name string) string {
	switch field {
	case "groups", "parent":
		return t.people().called("group/" + name)
	case "people", "readers", "add", "remove", "user", "username", "person":
		return t.people().called("user/" + name)
	case "app", "apps", "appTools":
		return t.app(name)
	}
	return name
}

func inJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

// clipped is a text of at most 300 letters, with how many more there are.
func clipped(text string) string {
	text = strings.TrimSpace(text)
	out := begin(text, 300)
	if n := utf8.RuneCountInString(text) - utf8.RuneCountInString(out) + 1; n > 1 {
		out += fmt.Sprintf(" (+%d)", n)
	}
	return out
}
