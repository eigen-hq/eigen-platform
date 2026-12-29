package v1alpha1

import (
	"cmp"
	"encoding/json"
	"strings"
	"text/template/parse"
)

// Values are the placeholders the operator has a value for when it runs a:
// what the app needs, how people sign in and what it may do decide that. So
// whoever is about to change an app knows whether it can run afterwards
// without trying it on the running app (E-1171). The operator's tests hold
// what it gathers (installPass) against this at each pass.
func (a *App) Values() map[string]any {
	of := func(keys string) map[string]any {
		m := map[string]any{}
		for _, k := range strings.Fields(keys) {
			m[k] = ""
		}
		return m
	}
	s, n := a.Spec, a.Spec.Needs
	hosts, secrets, volumes := map[string]any{}, map[string]any{}, map[string]any{}
	for _, h := range s.Access.Hosts {
		hosts[h.Name] = ""
	}
	for _, name := range n.Secrets {
		secrets[name] = ""
	}
	for _, v := range n.Volumes {
		volumes[v.Name] = of("claim")
	}
	access := of("host url cellHost")
	access["hosts"] = hosts
	out := map[string]any{
		"app": of("name version digest namespace"), "cell": of("domain caConfigMap address company language timeZone"), "access": access,
		"secrets": secrets, "volumes": volumes, "firstSignIn": of("login email"),
	}
	if s.Access.Auth.Mode == "oidc" {
		auth, clients := of("issuer discoveryUrl authorizeUrl tokenUrl userinfoUrl clientId secretName gatewayClientId"), map[string]any{}
		auth["appTools"] = of("url scope")
		if len(s.Access.PlatformAPI) > 0 {
			auth["platformApi"] = of("url audience scope")
		}
		if s.Access.PlatformEvents != nil {
			auth["platformEvents"] = of("secretName")
		}
		for _, c := range s.Access.Clients {
			clients[c.Name] = of("clientId")
		}
		out["auth"], out["clients"] = auth, clients
	}
	mail := "host port from username secretName"
	if s.IsAssistant() {
		mail += " imapPort"
	}
	if n.SharedMailboxes {
		mail += " imapHost imapPort"
	}
	bucket := "url host port name region secretName"
	if n.BucketPublic {
		bucket += " publicUrl"
	}
	for _, b := range []struct {
		name string
		has  bool
		keys string
	}{
		{"adminKey", s.Access.Auth.AdminKey != nil, "secretName"},
		{"traces", n.Traces != nil, "secretName"},
		{"credentials", len(n.Credentials) > 0, "secretName version"},
		{"models", len(n.Models) > 0, "url openaiUrl mediaUrl secretName"},
		{"speech", n.Speech, "url secretName transcriptionModel speechModel"},
		{"context", n.Context, "url secretName"},
		{"malwareScan", n.MalwareScan, "host icapPort icapUrl clamdPort"},
		{"turn", n.Turn, "host port tlsHost iceServers secretName"},
		{"sfu", n.SFU != nil, "url apiUrl secretName tcpPort udpPort"},
		{"certificate", n.Certificate, "certFile keyFile secretName version"},
		{"mail", n.Mail, mail},
		{"mailboxes", n.Mailboxes, "imapHost imapPort smtpHost smtpPort domain scope"},
		{"assistant", s.IsAssistant(), "name client mcpUrl person allowed personName language quietFrom quietTo briefCron dayCron timeZone"},
		{"database", n.Database != nil || n.SharedDatabase != "", "host port name user secretName scheme"},
		{"cache", n.Cache != nil, "host port secretName"},
		{"computer", n.Computer != nil && s.Source.Image != nil, "host port user home secretName"},
		{"bucket", n.Bucket, bucket},
	} {
		if b.has {
			out[b.name] = of(b.keys)
		}
	}
	if m, ok := out["models"].(map[string]any); ok {
		names := map[string]any{}
		for _, x := range n.Models {
			names[x.Name] = ""
		}
		m["names"] = names
	}
	return out
}

// Unfilled is the first placeholder in a's manifest the operator has no value
// for, such as .auth.issuer of an app without the cell's sign-in, "" when it
// fills them all. The app would stop where it stands: whoever changes it asks
// first. A copy says nothing: it has empty values for what its original has.
func (a *App) Unfilled() string {
	if a.Spec.CopyOf != nil {
		return ""
	}
	texts := []any{a.Spec.Source, a.Spec.Access.Service, a.Spec.Needs.Computer}
	for _, p := range a.Spec.Access.Ports {
		texts = append(texts, p.Service)
	}
	for _, h := range a.Spec.Access.Hosts {
		texts = append(texts, h.Service)
	}
	if f := a.Spec.FirstSignIn; f != nil {
		texts = append(texts, f.Login)
	}
	raw, err := json.Marshal(texts)
	if err != nil {
		return err.Error()
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return err.Error()
	}
	return unfilled(tree, a.Values())
}

func unfilled(v any, values map[string]any) string {
	switch v := v.(type) {
	case string:
		if !strings.Contains(v, "{{") {
			return ""
		}
		t, err := Placeholder(v)
		if err != nil {
			return v
		}
		if t.Tree == nil {
			return ""
		}
		for _, n := range t.Root.Nodes {
			// Placeholder lets nothing but plain fields through.
			if a, ok := n.(*parse.ActionNode); ok {
				if f := a.Pipe.Cmds[0].Args[0].(*parse.FieldNode); !hasValue(values, f.Ident) {
					return f.String()
				}
			}
		}
	case map[string]any:
		for _, x := range v {
			if p := unfilled(x, values); p != "" {
				return p
			}
		}
	case []any:
		for _, x := range v {
			if p := unfilled(x, values); p != "" {
				return p
			}
		}
	}
	return ""
}

func hasValue(values map[string]any, at []string) bool {
	v, ok := values[at[0]]
	if !ok || len(at) == 1 {
		return ok
	}
	sub, ok := v.(map[string]any)
	return ok && hasValue(sub, at[1:])
}

// lacks says what an app without a value for a placeholder goes without, by
// the first part of its name.
var lacks = map[string]string{
	"auth": "the cell's sign-in", "clients": "an app on people's devices", "adminKey": "a key for its admin",
	"database": "a database", "cache": "a cache", "bucket": "file storage", "volumes": "this storage", "secrets": "this password",
	"mail": "mail", "mailboxes": "people's mailboxes", "models": "this AI model", "speech": "speech", "context": "the company's knowledge",
	"turn": "a relay for calls", "sfu": "a call server", "certificate": "a certificate of its own", "malwareScan": "the malware scan",
	"traces": "what the agents do", "credentials": "a key people enter",
}

// Lacks says in words what a placeholder Unfilled named stands for.
func Lacks(placeholder string) string {
	head, _, _ := strings.Cut(strings.TrimPrefix(placeholder, "."), ".")
	return cmp.Or(lacks[head], "something the cell does not know")
}
