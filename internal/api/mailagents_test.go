package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An agent sets up mail (E-343): it reads the cell's mail and a domain's
// records, shows them with the MailServer block, and its switch to the
// domain waits for an admin.
func TestMailAgents(t *testing.T) {
	ctx := context.Background()
	task := pendingTask("notes-diagnose-1")
	task.UID = "u-notes"
	task.Status.Said = []string{"Can our mail move to example.com?"} // it looks at no other domain (E-862)
	h := newHarness(t, installed("notes", "oidc"), task)
	mem := &store.Memory{}
	h.server.Transcripts, h.server.Actions = mem, mem
	brief := []json.RawMessage{json.RawMessage(`{"type":"message","role":"user","parts":[{"mediaType":"text/plain","text":"brief"}]}`)}
	if err := mem.Append(ctx, "u-notes", 0, brief); err != nil {
		t.Fatal(err)
	}
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}}); err != nil {
		t.Fatal(err)
	}
	own := keycloak.Mail{Host: cell.OwnMailHost, Port: cell.OwnMailPort, From: "cell@example.org"}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: own.Data()}); err != nil {
		t.Fatal(err)
	}
	dns := fakeDNS{}
	h.server.DNS = dns
	h.agentTask = "notes-diagnose-1"
	if code, body := h.do("POST", "/v0/tasks/notes-diagnose-1/claim", "agent", nil); code != 200 {
		t.Fatalf("claim: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/mail", "agent", nil); code != 200 || field(body, "ownServer", "domain") != "example.org" { // step 1
		t.Fatalf("getMail: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/mail/domain?name=example.com", "agent", nil); code != 200 || field(body, "proven") != false { // step 2
		t.Fatalf("getMailDomain: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/mail/domain", "agent", map[string]any{"domain": "not a domain"}); code != 400 {
		t.Errorf("a bad domain proposed: %d %v", code, body)
	}
	code, body := h.do("PUT", "/v0/mail/domain", "agent", map[string]any{"domain": "Example.COM"})
	if code != 202 || field(body, "operation") != "setMailDomain" || field(body, "values", "domain") != "example.com" {
		t.Fatalf("proposal: %d %v", code, body)
	}
	step := field(body, "step")
	mailDomain := func() string {
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &cm); err != nil {
			t.Fatal(err)
		}
		return cm.Data[cell.OwnMailDomain]
	}
	if d := mailDomain(); d != "" {
		t.Fatalf("a proposal switched to %s", d)
	}

	// The cell's mail is no app's: its block stands in an app's task.
	answer := `{"summary":"x","blocks":[{"id":"domain","component":"MailServer","step":2},{"id":"now","component":"MailServer","step":1}]}`
	code, body = h.do("POST", "/v0/tasks/notes-diagnose-1/finish", "agent", map[string]any{"answer": json.RawMessage(answer)})
	if code != 200 {
		t.Fatalf("finish: %d %v", code, body)
	}
	blocks, _ := field(body, "answer", "blocks").([]any)
	if len(blocks) != 2 || fmt.Sprint(blocks[0].(map[string]any)["read"].(map[string]any)["params"]) != "map[name:example.com]" ||
		blocks[1].(map[string]any)["read"].(map[string]any)["operation"] != "getMail" {
		t.Fatalf("blocks: %v", blocks)
	}

	// The approval checks the proof again.
	approve := func() (int, any) {
		return h.do("POST", "/v0/tasks/notes-diagnose-1/proposal/approve", "admin", map[string]any{"step": step})
	}
	if code, body := approve(); code != 409 || !strings.Contains(fmt.Sprint(body), "_domainkey.example.com") || mailDomain() != "" {
		t.Errorf("approved before DNS proves it: %d %v", code, body)
	}
	dns["mail._domainkey.example.com"] = []string{"v=DKIM1; k=rsa; p=KEY"}
	if code, body := approve(); code != 200 || mailDomain() != "example.com" {
		t.Fatalf("approved: %d %v, domain %q", code, body, mailDomain())
	}
}

// A person's address is never an app's sender (E-341, E-343).
func TestNotAppMail(t *testing.T) {
	wiki := installed("wiki", "oidc")
	wiki.Status.Mail = &cellv1.MailStatus{Address: "wiki@example.com", Sends: true}
	h := newHarness(t, wiki)
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "wendy", "name": "Wendy", "email": "Wiki@Example.com"}); code != 409 || !strings.Contains(fmt.Sprint(body), "app wiki") {
		t.Errorf("new person with the app's address: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/users", "admin", map[string]any{"username": "wendy", "name": "Wendy", "email": "wendy@example.com"}); code != 201 {
		t.Fatalf("new person: %d %v", code, body)
	}
	if code, body := h.do("PATCH", "/v0/users/wendy", "admin", map[string]any{"email": "wiki@example.com"}); code != 409 {
		t.Errorf("the app's address for a person: %d %v", code, body)
	}
}
