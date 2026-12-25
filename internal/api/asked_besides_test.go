package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A call can open or end more than the names in it say: a word for that is
// asked for too, or a person says yes first.
func TestWhatACallGivesBesideItsNamesIsAskedFor(t *testing.T) {
	const grafana, tracker = "https://grafana.partner.example/login/oauth", "https://mcp.partner.example/mcp"
	with := func(path map[string]any, body map[string]any) map[string]any {
		in := map[string]any{"body": body}
		if path != nil {
			in["path"] = path
		}
		return in
	}
	for _, c := range []struct {
		op    string
		in    map[string]any
		other string // asks for the rest of it
		asked []string
	}{
		// No mail from outside comes in from then on (E-630).
		{"createExport", with(nil, map[string]any{"final": true}), "Please restart Notes.", []string{"Make the final export, please.", "Mach bitte den letzten Export."}},
		{"createExport", with(nil, map[string]any{"final": true}), "Please make an export.", nil},
		// Everyone who works here may sign in there (E-795).
		{"updateSSOClient", with(map[string]any{"name": "grafana"}, map[string]any{"redirectUris": []string{grafana}, "everyone": true}),
			"The address of grafana is now " + grafana, []string{"Let everyone use grafana, its address is " + grafana}},
		// Agents call those tools without asking (E-163).
		{"setMCPServer", with(map[string]any{"name": "tracker"}, map[string]any{"url": tracker, "agents": []string{"ops"}, "readOnly": []string{"delete_all"}}),
			"Connect the tracker at " + tracker, nil},
		{"setMCPServer", with(map[string]any{"name": "tracker"}, map[string]any{"url": tracker, "agents": []string{"ops"}}),
			"", []string{"Connect the tracker at " + tracker}},
		// Ben writes as the company (E-573).
		{"setSharedMailboxPerson", with(map[string]any{"name": "info", "username": "ben"}, map[string]any{"sends": true}),
			"Let Ben read the mailbox info.", []string{"Let Ben read and answer the mailbox info.", "Ben soll das Postfach info lesen und beantworten."}},
	} {
		waits := func(words string) bool {
			_, url := newFakeS3(t)
			h := yesHarness(t, ownMailConfig(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
				Data: map[string]string{cell.BackupTargetStatusKey: `{"configured":true,"kind":"s3","where":"bucket backups at s3.example.com"}`}},
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ExportsKeySecret},
					Data: map[string][]byte{"accessKeyId": []byte(cell.ExportsKeyID), "secretAccessKey": []byte("s")}})
			h.server.ExportsURL, h.server.ContextIndex, h.server.Mailboxes = url, &store.Memory{}, &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
			h.ask(words)
			code, out := h.do("POST", "/v0/operations/"+c.op, "agent", c.in)
			if code != 200 && code != 202 {
				t.Fatalf("%s on %q: %d %v", c.op, words, code, out)
			}
			if c.op == "createExport" {
				var mail corev1.ConfigMap
				if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &mail); err != nil {
					t.Fatal(err)
				}
				if stopped := mail.Data[cell.OwnMailPaused] != ""; stopped != (code == 200) {
					t.Errorf("%s on %q: %d %v, mail stopped: %v", c.op, words, code, out, stopped)
				}
			}
			return code == 202
		}
		if c.other != "" && !waits(c.other) {
			t.Errorf("%s %v runs on %q", c.op, c.in["body"], c.other)
		}
		for _, words := range c.asked {
			if waits(words) {
				t.Errorf("%s %v waits on %q", c.op, c.in["body"], words)
			}
		}
	}
}
