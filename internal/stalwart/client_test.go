package stalwart

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The server's answers become the adapter's errors: a taken name, an
// unknown object, a certificate whose files are not there yet.
func TestErrors(t *testing.T) {
	answers := map[string]string{
		"x:Domain/get":      `{"list":[{"id":"b","name":"example.org"}]}`,
		"x:Account/get":     `{"list":[{"id":"a1","@type":"User","name":"jane","domainId":"b","credentials":{"0":{"credentialId":"c1","@type":"AppPassword"}}}]}`,
		"x:Account/set":     `{"notCreated":{"n":{"type":"primaryKeyViolation"}}}`,
		"x:Certificate/get": `{"list":[]}`,
		"x:Certificate/set": `{"notCreated":{"n":{"type":"invalidProperties","description":"Failed to read secret from file '/etc/stalwart-tls/tls.crt': No such file or directory (os error 2)"}}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct{ MethodCalls [][3]json.RawMessage }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var method string
		_ = json.Unmarshal(req.MethodCalls[0][0], &method)
		answer, ok := answers[method]
		if !ok {
			method, answer = "error", `{"type":"unknownMethod"}`
		}
		_, _ = w.Write([]byte(`{"methodResponses":[["` + method + `",` + answer + `,"0"]]}`))
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	ctx := context.Background()

	if _, err := c.Create(ctx, "jane", "Jane"); !errors.Is(err, ErrExists) {
		t.Errorf("create taken: %v", err)
	}
	if l, err := c.List(ctx); err != nil || len(l) != 1 || l[0].Name != "jane" {
		t.Errorf("list: %v %v", l, err)
	}
	if err := c.RemovePassword(ctx, "jane", "other"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown password: %v", err)
	}
	if err := c.RevokePasswords(ctx, "nobody")["nobody"]; err != nil {
		t.Errorf("revoke without mailbox: %v", err)
	}
	if err := c.RevokePasswords(ctx, "jane")["jane"]; err == nil {
		t.Error("unknown method: no error")
	}
	if _, err := c.certificate(ctx); !errors.Is(err, ErrNoCertificate) {
		t.Errorf("certificate files missing: %v", err)
	}
	c.Password = "wrong"
	if _, err := c.List(ctx); err == nil {
		t.Error("wrong password: no error")
	}
}

// settled are the server's objects once setup for example.org is done.
func settled(t *testing.T) map[string][]map[string]any {
	objects := map[string][]map[string]any{
		"Domain":              {{"id": "b", "name": "example.org"}},
		"DkimSignature":       {{"domainId": "b", "selector": selector}},
		"NetworkListener":     {{"name": Internal}, {"name": Apps}},
		"MtaRoute":            {{"id": "m", "name": "mx", "@type": "Mx", "ipLookupStrategy": "v4Only"}},
		"MtaOutboundStrategy": {{"route": strategy(false)}},
		"SieveSystemScript":   {{"id": "s", "name": fromScript, "contents": fromSieve(nil), "isActive": true}, {"id": "r", "name": noReplyScript, "contents": noReplySieve(nil, nil), "isActive": true}, {"id": "l", "name": laterScript, "contents": laterSieve, "isActive": true}},
		"Certificate":         {{"id": "c", "certificate": map[string]any{"filePath": tlsCert}}},
		"AllowedIp":           allowedCell(),
		"SystemSettings":      {{"defaultHostname": "mail.example.org", "defaultDomainId": "b", "defaultCertificateId": "c"}},
	}
	// A cell with no zone: the copy at 02:30 UTC.
	for _, r := range slices.Concat(rules, []rule{rcptScript(LaterNone), copySchedule(time.Date(2026, 12, 8, 2, 30, 0, 0, time.UTC))}) {
		var v any
		if err := json.Unmarshal([]byte(r.value), &v); err != nil {
			t.Fatal(err)
		}
		if objects[r.typ] == nil {
			objects[r.typ] = []map[string]any{{}}
		}
		objects[r.typ][0][r.prop] = v
	}
	return objects
}

// allowedCell are the cell's own addresses as the server lists them.
func allowedCell() (out []map[string]any) {
	for i, n := range cellv1.CellRanges {
		out = append(out, map[string]any{"id": fmt.Sprintf("n%d", i), "address": n.String(), "reason": allowedReason})
	}
	return out
}

// The cell's own addresses and the office's are never kept out, a ban on one
// goes, and so does any without an end, which later ones have (E-952).
func TestSetupNeverBansTheCell(t *testing.T) {
	objects := settled(t)
	objects["AllowedIp"] = []map[string]any{{"id": "admin", "address": "198.51.100.7", "reason": "by hand"}, {"id": "moved", "address": "192.0.2.1", "reason": allowedReason}}
	objects["Security"][0]["scanBanPeriod"] = nil
	objects["BlockedIp"] = []map[string]any{
		{"id": "pod", "address": "10.42.1.14", "reason": "portScanning", "createdAt": "2026-12-21T10:00:00Z", "expiresAt": "2026-12-25T10:00:00Z"},
		{"id": "pod6", "address": "fd42:0:0:1::/64", "reason": "portScanning", "expiresAt": nil},
		{"id": "office", "address": "203.0.113.9", "reason": "authFailure", "expiresAt": "2026-12-25T10:00:00Z"},
		{"id": "forever", "address": "198.51.100.200", "reason": "portScanning", "expiresAt": nil},
		{"id": "scanner", "address": "198.51.100.201", "reason": "portScanning", "expiresAt": "2026-12-25T10:00:00Z"},
	}
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return true })
	defer srv.Close()
	var said bytes.Buffer
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true, Log: slog.New(slog.NewTextHandler(&said, nil))}
	c.SetOffice([]netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")})
	for range 2 {
		if err := c.Setup(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if reloads != 1 {
		t.Errorf("%d reloads, want one for the change", reloads)
	}
	if b := objects["BlockedIp"]; len(b) != 1 || b[0]["id"] != "scanner" {
		t.Errorf("kept out: %v", b)
	}
	if got := said.String(); strings.Count(got, "let in again") != 3 || !strings.Contains(got, "address=10.42.1.14 reason=portScanning since=2026-12-21T10:00:00Z") {
		t.Errorf("said %s", got)
	}
	var in []string
	for _, a := range objects["AllowedIp"] {
		in = append(in, a["address"].(string))
	}
	if !slices.Contains(in, "198.51.100.7") || slices.Contains(in, "192.0.2.1") || !slices.Contains(in, "10.42.0.0/16") || !slices.Contains(in, "203.0.113.0/24") {
		t.Errorf("let in: %v", in)
	}
	if objects["Security"][0]["scanBanPeriod"] != 86400000.0 {
		t.Errorf("a ban without an end: %v", objects["Security"][0])
	}
}

// fakeServer answers get and update on objects (by id, or the first for a
// singleton); reload says whether a settings reload works.
func fakeServer(objects map[string][]map[string]any, reload func() bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ MethodCalls [][3]json.RawMessage }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var method string
		var args struct {
			Create, Update map[string]map[string]any
			Destroy        []string
		}
		_ = json.Unmarshal(req.MethodCalls[0][0], &method)
		_ = json.Unmarshal(req.MethodCalls[0][1], &args)
		typ, op, _ := strings.Cut(strings.TrimPrefix(method, "x:"), "/")
		answer := map[string]any{}
		switch {
		case op == "get":
			answer["list"] = objects[typ]
		case typ == "Action" && args.Create["a"]["@type"] == "ReloadSettings":
			if !reload() {
				answer["notCreated"] = map[string]any{"a": map[string]any{"type": "serverFail"}}
			}
		case args.Create != nil:
			created, refused := map[string]any{}, map[string]any{}
			for k, o := range args.Create {
				// Our build lacks the enterprise field externalId (E-208)
				// and answers just so.
				if _, ok := o["externalId"]; ok && typ == "Account" {
					refused[k] = map[string]any{"type": "invalidPatch", "description": "Invalid key for object", "properties": []string{""}}
					continue
				}
				o["id"] = fmt.Sprintf("%s%d", typ, len(objects[typ]))
				objects[typ] = append(objects[typ], o)
				created[k] = map[string]any{"id": o["id"], "secret": "s" + o["id"].(string)}
			}
			answer["created"], answer["notCreated"] = created, refused
		case args.Destroy != nil:
			objects[typ] = slices.DeleteFunc(objects[typ], func(o map[string]any) bool { id, _ := o["id"].(string); return slices.Contains(args.Destroy, id) })
		case args.Update != nil:
			for id, patch := range args.Update {
				for _, o := range objects[typ] {
					if id == "singleton" || o["id"] == id {
						maps.Copy(o, patch)
						break
					}
				}
			}
		}
		out, _ := json.Marshal(map[string]any{"methodResponses": []any{[]any{method, answer, "0"}}})
		_, _ = w.Write(out)
	}))
}

// A cell that moved to another domain renames its one mail domain, so the
// mailboxes on it follow instead of staying behind on a second domain.
func TestSetupRenamesMovedDomain(t *testing.T) {
	objects := settled(t)
	objects["Domain"][0]["name"] = "old.example.org"
	srv := fakeServer(objects, func() bool { return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	if err := c.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := objects["Domain"]; len(d) != 1 || d[0]["id"] != "b" || d[0]["name"] != "example.org" {
		t.Errorf("domains %v, want b renamed to example.org", d)
	}
}

// A mail domain of the company's own takes over the one mail domain, and
// the server keeps its name on the cell domain (E-340).
func TestSetupTakesOwnMailDomain(t *testing.T) {
	objects := settled(t)
	srv := fakeServer(objects, func() bool { return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", Host: "mail.example.org", HTTP: srv.Client()}
	c.SetDomain("example.com")
	if err := c.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if d := objects["Domain"]; len(d) != 1 || d[0]["id"] != "b" || d[0]["name"] != "example.com" {
		t.Errorf("domains %v, want b renamed to example.com", d)
	}
	if h := objects["SystemSettings"][0]["defaultHostname"]; h != "mail.example.org" {
		t.Errorf("host name %v, want it on the cell domain", h)
	}
}

// The web UI, the DNS blocklists and the HTTP lists whose terms the cell
// may not use go off, also one a later rules update brings, and stay off
// without another reload (E-549).
func TestSetupSwitchesOffOutsideLists(t *testing.T) {
	objects := settled(t)
	objects["Application"] = []map[string]any{{"id": "w", "enable": true}}
	objects["SpamDnsblServer"] = []map[string]any{{"id": "z", "enable": true}, {"id": "y", "enable": false}}
	objects["HttpLookup"] = []map[string]any{{"id": "p", "namespace": "stwt_phishtank", "enable": true}, {"id": "d", "namespace": "stwt_disposable_domains", "enable": true}}
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	ctx := context.Background()
	if err := c.Setup(ctx); err != nil || reloads != 1 {
		t.Fatalf("setup: %v, %d reloads", err, reloads)
	}
	on := func() (ids []string) {
		for _, typ := range []string{"Application", "SpamDnsblServer", "HttpLookup"} {
			for _, o := range objects[typ] {
				if o["enable"] == true {
					ids = append(ids, o["id"].(string))
				}
			}
		}
		return ids
	}
	if got := on(); !slices.Equal(got, []string{"d"}) {
		t.Errorf("on: %v, want only the disposable domains list", got)
	}
	objects["SpamDnsblServer"] = append(objects["SpamDnsblServer"], map[string]any{"id": "x", "enable": true})
	if err := c.Setup(ctx); err != nil || reloads != 2 || !slices.Equal(on(), []string{"d"}) {
		t.Errorf("new list: %v, %d reloads, on %v", err, reloads, on())
	}
	if err := c.Setup(ctx); err != nil || reloads != 2 {
		t.Errorf("unchanged: %v, %d reloads", err, reloads)
	}
	// The lists an admin switched on are the server's own, asked with the
	// key, and go when switched off (E-553).
	c.SetReputation([]cell.ReputationList{{Zone: "zen.spamhaus.org"}, {Zone: "dbl.dq.spamhaus.net", Domains: true, Keyed: true}}, "k3y")
	if err := c.Setup(ctx); err != nil || reloads != 3 {
		t.Fatalf("lists on: %v, %d reloads", err, reloads)
	}
	zones := map[string]string{}
	for _, o := range objects["SpamDnsblServer"] {
		if o["enable"] == true {
			zones[o["name"].(string)] = fmt.Sprint(o["zone"])
		}
	}
	if len(zones) != 2 || !strings.Contains(zones["CELL_REP_IP_ZEN_SPAMHAUS_ORG"], "ip_reverse + '.zen.spamhaus.org'") ||
		!strings.Contains(zones["CELL_REP_DOMAIN_DBL_DQ_SPAMHAUS_NET"], "value + '.k3y.dbl.dq.spamhaus.net'") || len(objects["SpamTag"]) != 2 {
		t.Errorf("lists on: %v, tags %v", zones, objects["SpamTag"])
	}
	if err := c.Setup(ctx); err != nil || reloads != 3 || !slices.Equal(on(), []string{"SpamDnsblServer3", "SpamDnsblServer4", "d"}) {
		t.Errorf("kept on: %v, %d reloads, on %v", err, reloads, on())
	}
	c.SetReputation(nil, "")
	if err := c.Setup(ctx); err != nil || reloads != 4 || !slices.Equal(on(), []string{"d"}) {
		t.Errorf("lists off: %v, %d reloads, on %v", err, reloads, on())
	}
}

// Apps' mail goes to the admin's relay while there is one, a new password
// changes the route although the server shows it masked, and once the
// relay is gone the receivers get it again (E-341).
func TestSetupRelay(t *testing.T) {
	objects := settled(t)
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	ctx := context.Background()
	route := func() map[string]any {
		for _, r := range objects["MtaRoute"] {
			if r["name"] == relayRoute {
				return r
			}
		}
		return nil
	}
	// A new server's MX route sends over IPv4 only (E-432).
	delete(objects["MtaRoute"][0], "ipLookupStrategy")
	c.SetRelay(&Relay{Host: "smtp.example.net", Port: 465, Username: "cell", Password: "a", TLS: true})
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if objects["MtaRoute"][0]["ipLookupStrategy"] != "v4Only" {
		t.Errorf("MX route: %v", objects["MtaRoute"][0])
	}
	r := route()
	if r == nil || r["host"] != "smtp.example.net" || !sameJSON(r["auth"], map[string]any{"@type": "Basic", "username": "cell", "secret": map[string]any{"@type": "Value", "secret": "a"}}) ||
		!sameJSON(objects["MtaOutboundStrategy"][0]["route"], strategy(true)) || reloads != 1 {
		t.Fatalf("relay: %v %v, %d reloads", r, objects["MtaOutboundStrategy"], reloads)
	}
	if err := c.Setup(ctx); err != nil || reloads != 1 {
		t.Errorf("unchanged: %v, %d reloads", err, reloads)
	}
	desc := route()["description"]
	c.SetRelay(&Relay{Host: "smtp.example.net", Port: 465, Username: "cell", Password: "b", TLS: true})
	if err := c.Setup(ctx); err != nil || reloads != 2 || route()["description"] == desc {
		t.Errorf("new password: %v, %d reloads, %v", err, reloads, route())
	}
	c.SetRelay(nil)
	if err := c.Setup(ctx); err != nil || route() != nil || !sameJSON(objects["MtaOutboundStrategy"][0]["route"], strategy(false)) || len(objects["MtaRoute"]) != 1 {
		t.Errorf("no relay: %v %v %v", err, objects["MtaRoute"], objects["MtaOutboundStrategy"])
	}
}

// A settings reload that failed stays owed: the next pass makes it although
// the stored settings match by then, and a pass after it makes none.
// Mail to an app's address is refused at RCPT TO (E-341): the script lists
// the apps' accounts, not the people's.
func TestSetupNoReply(t *testing.T) {
	objects := settled(t)
	objects["Account"] = []map[string]any{{"id": "w", "name": "wiki", "emailAddress": "Wiki@example.org", "description": appMarker + "wiki"},
		{"id": "j", "name": "jane", "emailAddress": "jane@example.org"}}
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	if err := c.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := noReplySieve([]string{"wiki@example.org"}, nil)
	if got := objects["SieveSystemScript"][1]["contents"]; got != want || reloads != 1 || !strings.Contains(want, `"wiki@example.org"`) {
		t.Errorf("script %q after %d reloads, want %q", got, reloads, want)
	}
}

// A person's assistant hears and writes its person alone (E-505): at RCPT
// its login may send only to them and mail to it only comes from them; at
// DATA mail from other servers must pass DMARC with their From. Its
// account is no app's no-reply address, and a new address of its person
// changes the rules at once.
func TestAssistantMail(t *testing.T) {
	objects := settled(t)
	objects["Account"] = []map[string]any{{"id": "a", "@type": "User", "domainId": "b", "name": "assistant-jane", "emailAddress": "assistant-jane@example.org",
		"description": assistantMarker + "assistant-jane jane@example.com jane@example.org"}}
	srv := fakeServer(objects, func() bool { return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	ctx := context.Background()
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	script := func(name string) string {
		for _, o := range objects["SieveSystemScript"] {
			if o["name"] == name {
				return o["contents"].(string)
			}
		}
		return ""
	}
	as := []assistantMail{{login: "assistant-jane", address: "assistant-jane@example.org", person: []string{"jane@example.com", "jane@example.org"}}}
	if got := script(noReplyScript); got != noReplySieve(nil, as) || !strings.Contains(got, `writes only to its person`) || strings.Contains(got, "only sends an app's notifications") {
		t.Errorf("RCPT rules: %q", got)
	}
	if got := script(assistantInScript); got != assistantInSieve(as) || !strings.Contains(got, `"pass"`) || !strings.Contains(got, `["jane@example.com", "jane@example.org"]`) {
		t.Errorf("DATA rules: %q", got)
	}
	if _, err := c.AssistantLogin(ctx, "assistant-jane", []string{"Jane@New.example"}, ""); err != nil {
		t.Fatal(err)
	}
	if got := script(noReplyScript); !strings.Contains(got, `["jane@new.example"]`) || strings.Contains(got, "jane@example.com") {
		t.Errorf("after a new address: %q", got)
	}
	if _, err := c.AssistantLogin(ctx, "assistant-joe", nil, ""); err == nil {
		t.Error("an assistant without its person: no error")
	}
	// An address never leaves its string in the rules.
	for _, bad := range []string{`jo"e@example.com`, `jo\e@example.com`, "jo e@example.com", "jo\ne@example.com", "${env.x}@example.com"} {
		if _, err := c.AssistantLogin(ctx, "assistant-joe", []string{bad}, ""); err == nil {
			t.Errorf("address %q: no error", bad)
		}
	}
	if got := sieveList([]string{`a"b\c`}); got != `["a\"b\\c"]` {
		t.Errorf("quoted: %s", got)
	}
}

// An app gets an account of its own, marked in a field our build of the
// server takes, with a password; a person's mailbox of that name stays
// theirs, and the app's account is no person's mailbox (E-341).
func TestAppLogin(t *testing.T) {
	objects := settled(t)
	objects["Account"] = []map[string]any{{"id": "j", "@type": "User", "name": "jane", "domainId": "b", "description": "Jane"}}
	srv := fakeServer(objects, func() bool { return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	ctx := context.Background()
	login, err := c.AppLogin(ctx, "wiki", "")
	if err != nil || login.PasswordID == "" || login.Secret == "" {
		t.Fatalf("login %+v: %v", login, err)
	}
	if _, err := c.AppLogin(ctx, "jane", ""); !errors.Is(err, ErrTaken) {
		t.Errorf("a person's mailbox as an app's: %v", err)
	}
	if boxes, err := c.List(ctx); err != nil || len(boxes) != 1 || boxes[0].Name != "jane" {
		t.Errorf("mailboxes %+v (%v), want jane's alone", boxes, err)
	}
	if _, err := c.Create(ctx, "mallory", appMarker+"mallory"); err == nil {
		t.Error("a person named like an app's marker: no error")
	}
}

func TestSetupReloadsUntilDone(t *testing.T) {
	objects := settled(t)
	objects["MtaStageAuth"][0]["require"] = "false" // until the first pass
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return reloads != 1 })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	ctx := context.Background()

	if err := c.Setup(ctx); err == nil {
		t.Fatal("failed reload: no error")
	}
	for range 2 {
		if err := c.Setup(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if reloads != 2 {
		t.Errorf("%d settings reloads, want the failed one and its retry", reloads)
	}
}

// A mailbox the lookup after its creation cannot find goes again, so no
// mailbox stays that the API never noted.
func TestCreateUndoesUnseenMailbox(t *testing.T) {
	var destroyed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ MethodCalls [][3]json.RawMessage }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var method string
		var args struct {
			Destroy []string
		}
		_ = json.Unmarshal(req.MethodCalls[0][0], &method)
		_ = json.Unmarshal(req.MethodCalls[0][1], &args)
		answer := map[string]any{}
		switch method {
		case "x:Domain/get":
			answer["list"] = []any{map[string]any{"id": "b", "name": "example.org"}}
		case "x:Account/get":
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		case "x:Account/set":
			destroyed = append(destroyed, args.Destroy...)
			answer["created"] = map[string]any{"n": map[string]any{"id": "a9"}}
		}
		out, _ := json.Marshal(map[string]any{"methodResponses": []any{[]any{method, answer, "0"}}})
		_, _ = w.Write(out)
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	if _, err := c.Create(context.Background(), "jane", "Jane"); err == nil {
		t.Fatal("create without a lookup: no error")
	}
	if !slices.Equal(destroyed, []string{"a9"}) {
		t.Errorf("destroyed %v, want the new a9", destroyed)
	}
}

// RevokePasswords reads the accounts once for all names and revokes at
// most revokeAtOnce mailboxes at a time; one that does not answer holds up
// neither the others nor the call past its time, and as many that do not
// answer as it has slots keep no other mailbox waiting call after call.
func TestRevokeMany(t *testing.T) {
	names := []string{"bob", "carol", "dave", "erin", "frank", "gina"}
	var list []string
	for i, n := range names {
		list = append(list, fmt.Sprintf(`{"id":"a%d","@type":"User","name":%q,"domainId":"b","credentials":{"0":{"credentialId":"c%d","@type":"AppPassword"}}}`, i, n, i))
	}
	var gets, now, most atomic.Int32
	var mu sync.Mutex
	revoked := map[string]bool{}
	// bob's mailbox does not answer.
	silent := map[string]bool{"a0": true}
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ MethodCalls [][3]json.RawMessage }
		_ = json.NewDecoder(r.Body).Decode(&req)
		var method string
		_ = json.Unmarshal(req.MethodCalls[0][0], &method)
		answer := `{}`
		switch method {
		case "x:Domain/get":
			answer = `{"list":[{"id":"b","name":"example.org"}]}`
		case "x:Account/get":
			gets.Add(1)
			answer = `{"list":[` + strings.Join(list, ",") + `]}`
		case "x:AppPassword/set":
			var args struct {
				AccountID string `json:"accountId"`
			}
			_ = json.Unmarshal(req.MethodCalls[0][1], &args)
			n := now.Add(1)
			defer now.Add(-1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			mu.Lock()
			quiet := silent[args.AccountID]
			mu.Unlock()
			if quiet {
				select {
				case <-r.Context().Done():
				case <-release:
				}
				return
			}
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			revoked[args.AccountID] = true
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"methodResponses":[["` + method + `",` + answer + `,"0"]]}`))
	}))
	defer srv.Close()
	defer close(release)
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	failed := c.RevokePasswords(ctx, append(names, "nobody")...)
	if len(failed) != 1 || failed["bob"] == nil {
		t.Errorf("not revoked: %v", failed)
	}
	mu.Lock()
	if len(revoked) != len(names)-1 {
		t.Errorf("revoked %d of the %d that answer", len(revoked), len(names)-1)
	}
	mu.Unlock()
	if n := gets.Load(); n != 1 {
		t.Errorf("the accounts read %d times", n)
	}
	if n := most.Load(); n > revokeAtOnce {
		t.Errorf("%d revocations at once", n)
	}

	// The first revokeAtOnce mailboxes do not answer: frank and gina still
	// get revoked within a few calls.
	mu.Lock()
	clear(revoked)
	for i := range revokeAtOnce {
		silent[fmt.Sprintf("a%d", i)] = true
	}
	mu.Unlock()
	for range 20 {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		c.RevokePasswords(ctx, names...)
		cancel()
		mu.Lock()
		done := revoked["a4"] && revoked["a5"]
		mu.Unlock()
		if done {
			return
		}
	}
	mu.Lock()
	defer mu.Unlock()
	t.Errorf("behind %d mailboxes that do not answer, revoked only %v", revokeAtOnce, revoked)
}

// The nightly copy is at 02:30 where the company is, given to the server
// in UTC, through daylight saving (E-426).
func TestCopyAt(t *testing.T) {
	c := &Client{}
	at := func(zone, now string) string {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		c.SetZone(loc)
		n, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		return c.copyAt(n).Format("15:04")
	}
	for _, x := range [][3]string{
		{"UTC", "2026-12-08T12:00:00Z", "02:30"},
		{"America/New_York", "2026-12-08T12:00:00Z", "07:30"},
		{"America/New_York", "2026-07-08T12:00:00Z", "06:30"},
		{"Asia/Kolkata", "2026-12-08T12:00:00Z", "21:00"},
		{"Australia/Sydney", "2026-12-08T12:00:00Z", "15:30"},
	} {
		if got := at(x[0], x[1]); got != x[2] {
			t.Errorf("%s on %s: %s UTC, want %s", x[0], x[1], got, x[2])
		}
	}
}

// The cell's identity becomes the server's directory, once, follows the
// mail domain, and a pass reloads the settings again after reloadEvery, so
// token logins come back after the identity was late (E-446).
func TestSetupDirectory(t *testing.T) {
	objects := settled(t)
	objects["Authentication"] = []map[string]any{{}}
	reloads := 0
	srv := fakeServer(objects, func() bool { reloads++; return true })
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(),
		Issuer: "https://auth.example.org/realms/cell", Audience: "cell-mail"}
	ctx := context.Background()
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	d := objects["Directory"]
	if len(d) != 1 || d[0]["@type"] != "Oidc" || d[0]["issuerUrl"] != c.Issuer || d[0]["claimUsername"] != "preferred_username" ||
		d[0]["usernameDomain"] != "example.org" || !reflect.DeepEqual(d[0]["acceptedAudiences"], map[string]any{"cell-mail": true}) {
		t.Fatalf("directories %v", d)
	}
	if got := objects["Authentication"][0]["directoryId"]; got != d[0]["id"] {
		t.Errorf("default directory %v, want %v", got, d[0]["id"])
	}
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if len(objects["Directory"]) != 1 || reloads != 1 {
		t.Errorf("a pass without changes: %d directories, %d reloads", len(objects["Directory"]), reloads)
	}
	c.SetDomain("example.com")
	if err := c.Setup(ctx); err != nil {
		t.Fatal(err)
	}
	if got := objects["Directory"][0]["usernameDomain"]; got != "example.com" || reloads != 2 {
		t.Errorf("after the mail domain moved: usernameDomain %v, %d reloads", got, reloads)
	}
}

// A server that loaded its settings before the identity answered reloads
// them until it knows the identity, and not once it does.
func TestReloadIdentity(t *testing.T) {
	const own, identity = "https://mail.example.org", "https://auth.example.org/realms/cell"
	issuer, reloads := own, 0
	jmap := fakeServer(map[string][]map[string]any{}, func() bool {
		if reloads++; reloads == 2 { // the identity answers from here on
			issuer = identity
		}
		return true
	})
	defer jmap.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/discover/postmaster@example.org" {
			_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer})
			return
		}
		jmap.Config.Handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), Issuer: identity}
	for range 4 {
		if err := c.ReloadIdentity(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if reloads != 2 {
		t.Errorf("%d reloads, want 2: until the server knows the identity", reloads)
	}
}

// While the identity does not answer, the server takes 30 seconds to read
// its settings: whoever changes one does not wait for it, and the next pass
// makes sure the server has it (E-1060).
func TestSlowReload(t *testing.T) {
	defer func(d time.Duration) { reloadWait = d }(reloadWait)
	reloadWait = 20 * time.Millisecond
	answer, reloads := make(chan struct{}), make(chan struct{}, 5)
	srv := fakeServer(map[string][]map[string]any{}, func() bool {
		reloads <- struct{}{}
		<-answer
		return true
	})
	defer srv.Close()
	c := &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	if err := c.SetLimits(context.Background(), Limits{Hour: 100}); err != nil || c.settled {
		t.Fatalf("a slow reload: %v, settled %v", err, c.settled)
	}
	close(answer)
	reloadWait = 10 * time.Second
	if err := c.SetLimits(context.Background(), Limits{Hour: 100}); err != nil || !c.settled || len(reloads) != 2 {
		t.Errorf("the next pass: %v, settled %v, %d reloads", err, c.settled, len(reloads))
	}
}

// A server nobody listens at is asleep only if the platform says so (E-797):
// then it holds nothing, but what has to be set is due once it runs.
func TestAsleep(t *testing.T) {
	// The cell drops what is sent to a server without a pod: a connection
	// opens only until its own limit, or else until the call is over.
	asleep, dials := true, 0
	drops := &http.Client{Timeout: time.Minute, Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		if dials++; asleep {
			<-ctx.Done()
		}
		return nil, &net.OpError{Op: "dial", Net: network, Err: os.ErrDeadlineExceeded}
	}}}
	c := &Client{URL: "http://mail.invalid", Password: "pw", Domain: "example.org", Issuer: "https://auth.example.org", HTTP: drops, Asleep: func(context.Context) bool { return asleep }}
	ctx := context.Background()
	if l, err := c.List(ctx); err != nil || len(l) != 0 {
		t.Errorf("list: %v %v", l, err)
	}
	if failed := c.RevokePasswords(ctx, "jane"); len(failed) != 0 {
		t.Errorf("revoke: %v", failed)
	}
	if err := c.SetLimits(ctx, Limits{Hour: 100}); !errors.Is(err, ErrAsleep) {
		t.Errorf("limits it did not take: %v", err)
	}
	if _, err := c.Create(ctx, "jane", "Jane"); !errors.Is(err, ErrAsleep) {
		t.Errorf("create: %v", err)
	}
	if err := c.Remove(ctx, "jane"); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove: %v", err)
	}
	if err := c.ReloadIdentity(ctx); err != nil || dials != 0 {
		t.Errorf("reload: %v, %d connections tried to a server that is stopped", err, dials)
	}
	asleep = false
	if _, err := c.List(ctx); !errors.Is(err, ErrDown) {
		t.Errorf("list while it starts: %v", err)
	}
	if failed := c.RevokePasswords(ctx, "jane"); !errors.Is(failed["jane"], ErrDown) {
		t.Errorf("revoke while it starts: %v", failed)
	}
	c.Starting = func(context.Context) bool { return false }
	if _, err := c.List(ctx); !errors.Is(err, ErrSilent) || errors.Is(err, ErrDown) {
		t.Errorf("list long after it started: %v", err)
	}
}

// The restart that ends the first setup cuts what is asked just then.
func TestCutWhileItStarts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		if r.Header.Get("reset") != "" {
			_ = conn.(*net.TCPConn).SetLinger(0)
		}
		_ = conn.Close()
	}))
	defer srv.Close()
	starts := true
	c := &Client{HTTP: srv.Client(), Starting: func(context.Context) bool { return starts }}
	for _, starts = range []bool{true, false} {
		for _, reset := range []string{"", "yes"} {
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("reset", reset)
			resp, err := c.do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
			if err == nil || errors.Is(err, ErrDown) != starts || errors.Is(err, ErrSilent) {
				t.Errorf("starting %v, reset %q: %v", starts, reset, err)
			}
		}
	}
}

func TestAppsPortOpen(t *testing.T) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", AppsPort))
	if err != nil {
		t.Skip(err)
	}
	c := &Client{URL: "http://127.0.0.1:8080"}
	for _, tt := range []struct {
		what string
		meet func(net.Conn)
		want bool
	}{
		{"it greets", func(c net.Conn) { _, _ = c.Write([]byte("220 mail")) }, true},
		{"it thinks first", func(net.Conn) {}, true},
		{"a proxy with nobody behind it", func(c net.Conn) { _ = c.Close() }, false},
	} {
		go func() {
			if conn, err := ln.Accept(); err == nil {
				tt.meet(conn)
			}
		}()
		if got := c.AppsPortOpen(context.Background()); got != tt.want {
			t.Errorf("%s: open %v", tt.what, got)
		}
	}
	_ = ln.Close()
	if c.AppsPortOpen(context.Background()) {
		t.Error("open with nobody there")
	}
}
