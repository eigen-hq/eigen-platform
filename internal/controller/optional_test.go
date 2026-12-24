package controller

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An optional need the cell cannot give, or an optional key nobody entered,
// never holds the app up: its templates see empty strings, a Secret of the
// name holds empty keys, and status.without says what it goes without; once
// the cell gives it, the app gets it (E-444). A required one still waits.
func TestOptionalNeeds(t *testing.T) {
	ctx := context.Background()
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("slides", "")},
		Data: map[string][]byte{"PEXELS_API_KEY": []byte("p")}}
	c := fakeClient(k8s.Scheme(), store)
	r := &AppReconciler{Client: c}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "slides"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{
		Mail: true, Turn: true, Mailboxes: true, Optional: []string{"mail", "turn", "mailboxes"},
		Credentials: []cellv1.Credential{
			{Name: "UNSPLASH_ACCESS_KEY", Optional: true, Without: "No stock photos"},
			{Name: "PEXELS_API_KEY", Optional: true},
		},
	}}}
	secret := func(name string) map[string]string {
		t.Helper()
		var s corev1.Secret
		if err := c.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: name}, &s); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := map[string]string{}
		for k, v := range s.Data {
			out[k] = string(v)
		}
		return out
	}

	// Credentials: the unset optional key is there, empty.
	if _, missing, err := r.ensureCredentials(ctx, app); err != nil || missing != "" {
		t.Fatalf("credentials: %q %v", missing, err)
	}
	if got := secret(cell.AppCredentialsSecret); len(got) != 2 || got["UNSPLASH_ACCESS_KEY"] != "" || got["PEXELS_API_KEY"] != "p" {
		t.Fatalf("credentials copy: %v", got)
	}

	// TURN on a cell without an address of its own.
	turn, wait, err := r.ensureTurn(ctx, app, cell.Config{})
	if err != nil || wait != "" || turn["iceServers"] != "" || turn["host"] != "" || turn["secretName"] != cell.TurnSecret {
		t.Fatalf("turn: %v %q %v", turn, wait, err)
	}
	if got := secret(cell.TurnSecret); len(got) != 1 || got[cell.TurnKey] != "" {
		t.Fatalf("turn secret: %v", got)
	}

	// Mail on a cell without a mail server of its own.
	mail, wait, err := r.ensureMail(ctx, app)
	if err != nil || wait != "" || mail["host"] != "" || mail["from"] != "" || mail["secretName"] != cell.AppMailSecret {
		t.Fatalf("mail: %v %q %v", mail, wait, err)
	}
	if got := secret(cell.AppMailSecret); len(got) != 2 || got["username"] != "" || got["password"] != "" {
		t.Fatalf("mail secret: %v", got)
	}

	// People's mailboxes there.
	boxes, wait, err := r.ensureMailboxes(ctx, app, cell.Config{Domain: "cell.example"})
	if host, there := boxes["imapHost"]; err != nil || wait != "" || !there || host != "" || app.Status.Mailboxes != nil {
		t.Fatalf("mailboxes: %v %q %v", boxes, wait, err)
	}

	want := []cellv1.Without{
		{Need: "credential", Name: "UNSPLASH_ACCESS_KEY", Message: "No stock photos: UNSPLASH_ACCESS_KEY is not set"},
		{Need: "turn"},
		{Need: "mail", Message: "Sends no mail: this cell has no mail server of its own"},
		{Need: "mailboxes"},
	}
	if len(app.Status.Without) != len(want) {
		t.Fatalf("without: %+v", app.Status.Without)
	}
	for i, w := range want {
		got := app.Status.Without[i]
		if got.Need != w.Need || got.Name != w.Name || w.Message != "" && got.Message != w.Message || got.Message == "" {
			t.Fatalf("without %d: %+v, want %+v", i, got, w)
		}
	}

	// The mail server arrives: the app gets its login.
	dns := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{cell.OwnMailDomain: "example.com"}}
	if err := c.Create(ctx, dns); err != nil {
		t.Fatal(err)
	}
	r.Mail = &fakeAppMail{}
	app.Status.Without = nil
	mail, wait, err = r.ensureMail(ctx, app)
	if err != nil || wait != "" || mail["from"] != "slides@example.com" || len(app.Status.Without) != 0 || app.Status.Mail == nil {
		t.Fatalf("mail arrived: %v %q %v %+v", mail, wait, err, app.Status.Without)
	}
	if got := secret(cell.AppMailSecret); got["password"] != "s1" {
		t.Fatalf("mail login: %v", got)
	}

	boxes, wait, err = r.ensureMailboxes(ctx, app, cell.Config{Domain: "cell.example"})
	if err != nil || wait != "" || boxes["imapHost"] != "mail.cell.example" || boxes["domain"] != "example.com" || len(app.Status.Without) != 0 {
		t.Fatalf("mailboxes arrived: %v %q %v %+v", boxes, wait, err, app.Status.Without)
	}

	// Required ones still wait.
	app.Spec.Needs.Optional = nil
	app.Spec.Needs.Credentials[0].Optional = false
	if _, missing, err := r.ensureCredentials(ctx, app); err != nil || !strings.Contains(missing, "UNSPLASH_ACCESS_KEY") {
		t.Fatalf("required credential: %q %v", missing, err)
	}
	if _, wait, err := r.ensureTurn(ctx, app, cell.Config{}); err != nil || !strings.Contains(wait, "no TURN server") {
		t.Fatalf("required turn: %q %v", wait, err)
	}
	if _, wait, err := (&AppReconciler{Client: c}).ensureMail(ctx, app); err != nil || !strings.Contains(wait, "no mail server") {
		t.Fatalf("required mail: %q %v", wait, err)
	}
	if _, wait, err := (&AppReconciler{Client: c}).ensureMailboxes(ctx, app, cell.Config{}); err != nil || !strings.Contains(wait, "no mail server") {
		t.Fatalf("required mailboxes: %q %v", wait, err)
	}

	// Only what the app cannot do without starts the mail server.
	for _, tc := range []struct {
		needs      cellv1.Needs
		uses, must bool
	}{
		{cellv1.Needs{Mailboxes: true}, true, true},
		{cellv1.Needs{Mailboxes: true, Optional: []string{"mailboxes"}}, false, false},
		{cellv1.Needs{Mail: true, Mailboxes: true, Optional: []string{"mailboxes"}}, true, true},
		{cellv1.Needs{Mail: true, Mailboxes: true, Optional: []string{"mail"}}, true, true},
		{cellv1.Needs{Mail: true, Mailboxes: true, Optional: []string{"mail", "mailboxes"}}, true, false},
	} {
		s := cellv1.AppSpec{Needs: tc.needs}
		if s.UsesMail() != tc.uses || s.MustHaveMail() != tc.must {
			t.Errorf("%+v: uses %v, must have %v", tc.needs, s.UsesMail(), s.MustHaveMail())
		}
	}
}
