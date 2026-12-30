package controller

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

type fakeAppMail struct {
	domain  string
	have    []string
	removed []string
	err     error
	// person is whom an assistant's login may write and hear (E-505).
	person []string
	// boxes are the people's mailboxes.
	boxes []stalwart.Mailbox
}

type fakePeople []keycloak.User

func (f fakePeople) ListUsers(context.Context) ([]keycloak.User, error) { return f, nil }

type fakeSignIns struct {
	in  bool
	err error
}

func (f *fakeSignIns) SignedInAssistant(context.Context, string, string, time.Time) (bool, error) {
	return f.in, f.err
}

func (f *fakeAppMail) SetDomain(d string) { f.domain = d }

func (f *fakeAppMail) AppLogin(_ context.Context, app, have string) (stalwart.Login, error) {
	f.have = append(f.have, have)
	if f.err != nil {
		return stalwart.Login{}, f.err
	}
	if have != "" {
		return stalwart.Login{Address: app + "@" + f.domain, PasswordID: have}, nil
	}
	return stalwart.Login{Address: app + "@" + f.domain, PasswordID: "p1", Secret: "s1"}, nil
}

func (f *fakeAppMail) AssistantLogin(ctx context.Context, app string, person []string, have string) (stalwart.Login, error) {
	f.person = person
	return f.AppLogin(ctx, app, have)
}

func (f *fakeAppMail) List(context.Context) ([]stalwart.Mailbox, error) { return f.boxes, f.err }

func (f *fakeAppMail) RemoveApp(_ context.Context, app string) error {
	f.removed = append(f.removed, app)
	return nil
}

// An app that declares mail gets a login of its own on the mail domain,
// kept in its Secret; a personal app gets one that does not work; the
// login goes when the app stops declaring mail (E-341).
func TestAppMail(t *testing.T) {
	ctx := context.Background()
	dns := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "cell.example", cell.OwnMailDomain: "example.com"}}
	settings := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: map[string][]byte{"host": []byte(cell.OwnMailHost)}}
	c := fakeClient(dns, settings)
	wiki := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true}}}
	secret := func(app string) map[string]string {
		t.Helper()
		var s corev1.Secret
		err := c.Get(ctx, client.ObjectKey{Namespace: Namespace(app), Name: cell.AppMailSecret}, &s)
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for k, v := range s.Data {
			out[k] = string(v)
		}
		return out
	}

	// Without a mail server of its own the app waits.
	r := &AppReconciler{Client: c}
	if _, wait, err := r.ensureMail(ctx, wiki); err != nil || !strings.Contains(wait, "no mail server") {
		t.Fatalf("no server: %q %v", wait, err)
	}

	// Nor once the server is removed and its ConfigMap went with it
	// (E-122): the app waits, and its removal does not.
	gone := &fakeAppMail{}
	without := &AppReconciler{Client: fakeClient(), Mail: gone}
	if _, wait, err := without.ensureMail(ctx, wiki); err != nil || !strings.Contains(wait, "no mail server") {
		t.Fatalf("server removed: %q %v", wait, err)
	}
	if err := without.removeMail(ctx, wiki); err != nil || len(gone.removed) != 0 {
		t.Fatalf("removal without a server: %v %v", err, gone.removed)
	}

	mail := &fakeAppMail{}
	r.Mail = mail
	data, wait, err := r.ensureMail(ctx, wiki)
	if err != nil || wait != "" {
		t.Fatalf("login: %q %v", wait, err)
	}
	if mail.domain != "example.com" || data["username"] != "wiki@example.com" || data["port"] != "2525" || data["secretName"] != cell.AppMailSecret {
		t.Fatalf("data: %v, domain %q", data, mail.domain)
	}
	if s := secret("wiki"); s["username"] != "wiki@example.com" || s["password"] != "s1" || s["passwordId"] != "p1" {
		t.Fatalf("secret: %v", s)
	}
	if m := wiki.Status.Mail; m == nil || m.Address != "wiki@example.com" || !m.Sends || m.Relay != "" {
		t.Fatalf("status: %+v", m)
	}

	// The next pass keeps the password; with the admin's provider the
	// app's mail is relayed there.
	settings.Data["host"] = []byte("smtp.provider.example")
	if err := c.Update(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.ensureMail(ctx, wiki); err != nil || mail.have[1] != "p1" {
		t.Fatalf("again: %v %v", err, mail.have)
	}
	if s := secret("wiki"); s["password"] != "s1" {
		t.Fatalf("password changed: %v", s)
	}
	if m := wiki.Status.Mail; m.Relay != "smtp.provider.example" {
		t.Fatalf("relay: %+v", m)
	}

	// An address a person has in the identity waits for another name,
	// also when that person's mailbox is named otherwise.
	r.People = fakePeople{{Username: "anna.smith", Email: "Board@example.com", Address: "Board@example.com"}}
	board := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "board"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true}}}
	calls := len(mail.have)
	if _, wait, err := r.ensureMail(ctx, board); err != nil || !strings.Contains(wait, "anna.smith's address") || len(mail.have) != calls {
		t.Fatalf("a person's address: %q %v, %d logins", wait, err, len(mail.have)-calls)
	}

	// A name a person has waits for another.
	taken := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "anna"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true}}}
	mail.err = stalwart.ErrTaken
	if _, wait, err := r.ensureMail(ctx, taken); err != nil || !strings.Contains(wait, "anna@example.com") {
		t.Fatalf("taken: %q %v", wait, err)
	}
	// A refusal of the server names the step, keeps the server's answer
	// and says what happens next.
	mail.err = errors.New("mail server: Account: invalidPatch")
	if _, _, err := r.ensureMail(ctx, taken); err == nil || !errors.Is(err, mail.err) || !strings.Contains(err.Error(), "mail login anna@example.com") ||
		!strings.Contains(err.Error(), "tries again") {
		t.Fatalf("refused: %v", err)
	}
	// An app that can do without mail waits for a server that starts, but not
	// for one that finds no room, which the app itself may hold: each would
	// wait for the other (E-1243). Its removal does not wait for it either.
	mail.err = stalwart.ErrDown
	quiet := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "quiet", Finalizers: []string{finalizer}},
		Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true, Optional: []string{"mail"}}}}
	if _, wait, err := r.ensureMail(ctx, quiet); err != nil || wait == "" {
		t.Fatalf("the server starts: %q %v", wait, err)
	}
	small := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "a", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}},
		Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	dns.Data[cell.OwnMailAsleep] = "536870912"
	if err := errors.Join(c.Create(ctx, small), c.Update(ctx, dns)); err != nil {
		t.Fatal(err)
	}
	data, wait, err = r.ensureMail(ctx, quiet)
	if err != nil || wait != "" || data["host"] != "" || len(quiet.Status.Without) != 1 || !strings.Contains(quiet.Status.Without[0].Message, "once there is room") {
		t.Fatalf("no room for the server: %v %q %v %+v", data, wait, err, quiet.Status.Without)
	}
	if _, wait, err := r.ensureMail(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "must"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true}}}); err != nil || wait == "" {
		t.Fatalf("one that needs mail: %q %v", wait, err)
	}
	delete(dns.Data, cell.OwnMailAsleep)
	if err := c.Update(ctx, dns); err != nil {
		t.Fatal(err)
	}
	mail.err = nil

	// A personal app gets a login the server does not know.
	notes := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Owner: "anna", Needs: cellv1.Needs{Mail: true}}}
	calls = len(mail.have)
	if _, _, err := r.ensureMail(ctx, notes); err != nil || len(mail.have) != calls {
		t.Fatalf("personal: %v, %d logins", err, len(mail.have)-calls)
	}
	if s := secret("notes"); s["username"] != "notes@example.com" || s["password"] == "" || s["passwordId"] != "" {
		t.Fatalf("personal secret: %v", s)
	}
	if m := notes.Status.Mail; m == nil || m.Sends {
		t.Fatalf("personal status: %+v", m)
	}

	// Dropped: the account and the Secret go; a personal app's has no
	// account on the server.
	if err := r.dropMail(ctx, wiki); err != nil || secret("wiki") != nil || wiki.Status.Mail != nil {
		t.Fatalf("drop: %v %v %+v", err, secret("wiki"), wiki.Status.Mail)
	}
	if err := r.dropMail(ctx, notes); err != nil || secret("notes") != nil {
		t.Fatalf("drop personal: %v", err)
	}
	if len(mail.removed) != 1 || mail.removed[0] != "wiki" {
		t.Fatalf("removed: %v", mail.removed)
	}
}

// An app that needs people's mailboxes waits on a cell without a mail
// server of its own, else its templates get the server at its own name
// and reach it there on 993 and 465 only (E-446).
func TestAppMailboxes(t *testing.T) {
	ctx := context.Background()
	cfg := cell.Config{Domain: "cell.example"}
	office := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office"}, Spec: cellv1.AppSpec{Title: "Office",
		Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}, Needs: cellv1.Needs{Mailboxes: true}}}
	r := &AppReconciler{Client: fakeClient(), Mail: &fakeAppMail{}}
	if _, wait, err := r.ensureMailboxes(ctx, office, cfg); err != nil || !strings.Contains(wait, "no mail server of its own") || !strings.Contains(wait, "Office") || office.Status.Mailboxes != nil {
		t.Fatalf("no server: %q %v %+v", wait, err, office.Status.Mailboxes)
	}
	dns := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
		Data: map[string]string{"domain": "cell.example", cell.OwnMailDomain: "example.com"}}
	r.Client = fakeClient(dns)
	data, wait, err := r.ensureMailboxes(ctx, office, cfg)
	if err != nil || wait != "" {
		t.Fatalf("%q %v", wait, err)
	}
	want := map[string]any{"imapHost": "mail.cell.example", "imapPort": "993", "smtpHost": "mail.cell.example", "smtpPort": "465",
		"domain": "example.com", "scope": keycloak.MailScope}
	if !reflect.DeepEqual(data, want) || office.Status.Mailboxes == nil || office.Status.Mailboxes.Host != "mail.cell.example" {
		t.Fatalf("data %v, status %+v", data, office.Status.Mailboxes)
	}

	mailPorts := func(app *cellv1.App) [][]int32 {
		var out [][]int32
		for _, o := range network(app, cellv1.Network{}, nil) {
			p, ok := o.(*networkingv1.NetworkPolicy)
			if !ok || p.Name != appEgress {
				continue
			}
			for _, e := range p.Spec.Egress {
				if len(e.To) == 1 && e.To[0].PodSelector != nil && e.To[0].PodSelector.MatchLabels["app.kubernetes.io/name"] == "mail" {
					ports := []int32{}
					for _, port := range e.Ports {
						ports = append(ports, port.Port.IntVal)
					}
					out = append(out, ports)
				}
			}
		}
		return out
	}
	if got := mailPorts(office); !reflect.DeepEqual(got, [][]int32{{993, 465}}) {
		t.Errorf("egress to the mail server %v, want 993 and 465 only", got)
	}
	// An app that sends mail too reaches the server already.
	office.Spec.Needs.Mail = true
	if got := mailPorts(office); !reflect.DeepEqual(got, [][]int32{{}}) {
		t.Errorf("egress with mail too %v, want the one rule of needs.mail", got)
	}
}

// An app that answers shared mailboxes by itself learns where to read them
// (E-985); a copy learns nothing, or it would answer twice.
func TestSharedMailboxesOfAnApp(t *testing.T) {
	ctx := context.Background()
	c := fakeClient(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "cell.example"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example"}})
	r := &AppReconciler{Client: c, Mail: &fakeAppMail{}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "desk"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Mail: true, SharedMailboxes: true}}}
	m, wait, err := r.ensureMail(ctx, app)
	if err != nil || wait != "" || m["imapHost"] != "mail.cell.example" || m["imapPort"] != "993" || m["port"] != "2525" {
		t.Fatalf("%v %q %v", m, wait, err)
	}
	app.Name, app.Spec.CopyOf = "desk-copy", &cellv1.CopyOf{App: "desk"}
	if m, _, err = r.ensureMail(ctx, app); err != nil || m["imapHost"] != "" || m["username"] == "" {
		t.Errorf("a copy: %v %v", m, err)
	}
}

// A person's assistant gets a mailbox that hears and writes its person
// alone, by their address in the identity and their mailbox in the cell
// (E-505), and the catalog's assistant renders with what the operator
// gives it (E-503, E-506): its client, the MCP address, its person and the
// morning brief at the end of their quiet hours.
func TestAssistantMail(t *testing.T) {
	ctx := context.Background()
	c := fakeClient(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{"domain": "cell.example", cell.OwnMailDomain: "example.com"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: map[string][]byte{"host": []byte(cell.OwnMailHost), "port": []byte("465"), "from": []byte("cell@example.com")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example"}})
	mail := &fakeAppMail{}
	r := &AppReconciler{Client: c, Mail: mail, People: fakePeople{{Username: "ada", Name: "Ada Lovelace", Email: "Ada@Home.example", Preferences: cell.Preferences{Language: "de"}}}}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada"},
		Spec: cellv1.AppSpec{Owner: "ada", Assistant: &cellv1.AssistantSettings{QuietTo: "06:30"}, Needs: cellv1.Needs{Mail: true}}}
	m, wait, err := r.ensureMail(ctx, app)
	if err != nil || wait != "" {
		t.Fatalf("login: %q %v", wait, err)
	}
	if !reflect.DeepEqual(mail.person, []string{"ada@home.example", "ada@example.com"}) || m["host"] != "mail.cell.example" || m["port"] != "465" || m["imapPort"] != "993" {
		t.Fatalf("mail %v for %v", m, mail.person)
	}
	if s := app.Status.Mail; s == nil || !s.Sends {
		t.Fatalf("status: %+v", s)
	}
	// With a mailbox in the cell it writes there, so its mail stays inside.
	mail.boxes = []stalwart.Mailbox{{Name: "ada"}}
	if _, _, err := r.ensureMail(ctx, app); err != nil || !reflect.DeepEqual(mail.person, []string{"ada@example.com", "ada@home.example"}) {
		t.Fatalf("with a mailbox: %v %v", mail.person, err)
	}
	mail.boxes = nil
	// It runs only while mail reaches its person (E-953): at an address
	// outside the cell or in a mailbox on it. With neither it would write
	// to nobody, over and over.
	people := r.People
	for _, x := range []struct {
		email string
		box   string
		stops bool
	}{{"ada@home.example", "", false}, {"", "ada", false}, {"ada@example.com", "ada", false}, {"", "", true}, {"", "bea", true}, {"Lovelace@Example.com", "", true}, {"ada@cell.example", "", true}} {
		r.People, mail.boxes = fakePeople{{Username: "ada", Email: x.email}}, []stalwart.Mailbox{{Name: x.box}}
		if stop, err := r.stopped(ctx, app); err != nil || stop != x.stops {
			t.Errorf("address %q, mailbox %q: stopped %v %v", x.email, x.box, stop, err)
		}
		if !x.stops {
			continue
		}
		// Its address says that it rests, not that it is down (E-1061).
		p := &installPass{AppReconciler: r, app: app.DeepCopy()}
		if wait, err := p.answers(ctx); err != nil || wait != "" || !p.rests {
			t.Errorf("address %q: rests %v, waits for %q %v", x.email, p.rests, wait, err)
		}
		r.setPhase(p.app, true, resting, activity{})
		if c := apimeta.FindStatusCondition(p.app.Status.Conditions, condReady); c.Reason != cell.AssistantRests || p.app.Status.Phase != cellv1.PhaseReady {
			t.Errorf("%s: %+v", p.app.Status.Phase, c)
		}
	}
	r.People, mail.boxes = people, nil
	// Signed out of its person's account it rests too, and tells them once
	// where they sign it in again (E-1600), not every morning what failed.
	in, told := &fakeSignIns{}, []string{}
	r.SignIns, r.People = in, fakePeople{{Username: "ada", UID: "u1", Email: "ada@home.example", Active: true, Preferences: cell.Preferences{Language: "de"}}}
	r.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		told = append(told, to[0]+" | "+subject+" | "+body)
		return nil
	}
	rests := func() bool {
		t.Helper()
		p := &installPass{AppReconciler: r, app: app}
		if !in.in {
			if wait, err := p.answers(ctx); err != nil || wait != "" {
				t.Fatalf("waits for %q %v", wait, err)
			}
		}
		stop, err := r.stopped(ctx, app)
		if err != nil {
			t.Fatal(err)
		}
		return stop
	}
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	send := r.Send
	r.Send = func(context.Context, cell.Mail, []string, string, string) error { return errors.New("away") }
	if !rests() || app.Status.SignedOutTold != nil {
		t.Errorf("told by a mail server that is away: %v", app.Status.SignedOutTold)
	}
	r.Send = send
	for range 2 {
		if !rests() {
			t.Error("it runs signed out")
		}
	}
	// Somebody changed the app while the mail went, so what this pass knows
	// is not saved: the next one starts from what is stored and tells nothing.
	var stored cellv1.App
	if err := c.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	mine := app
	if app = &stored; !rests() || len(told) != 1 {
		t.Errorf("told again after a pass that was not saved: %q", told)
	}
	// Nor does one that still reads the app as it was before the mail.
	app = stored.DeepCopy()
	app.Status.SignedOutTold = nil
	if !rests() || len(told) != 1 {
		t.Errorf("told again from an old copy: %q", told)
	}
	app = mine
	r.condition(app, condReady, true, cell.AssistantRests, resting)
	if len(told) != 1 || !strings.HasPrefix(told[0], "ada@home.example | assistant-ada ist abgemeldet | ") || !strings.Contains(told[0], "https://console.cell.example/assistant") {
		t.Errorf("signed out: told %q", told)
	}
	in.err = keycloak.ErrAway
	if !rests() || len(told) != 1 {
		t.Errorf("signed out, the identity away: told %q", told)
	}
	in.in, in.err = true, nil
	if rests() || app.Status.SignedOutTold != nil {
		t.Errorf("signed in again, told at %v", app.Status.SignedOutTold)
	}
	r.condition(app, condReady, true, "Healthy", "")
	in.err = keycloak.ErrAway
	if rests() {
		t.Error("it rests while the identity is away")
	}
	// Whoever is locked reads of nothing.
	in.in, in.err, r.People = false, nil, fakePeople{{Username: "ada", UID: "u1", Email: "ada@home.example"}}
	if !rests() || len(told) != 1 {
		t.Errorf("locked: told %q", told)
	}
	r.SignIns, r.People = nil, people
	cfg, err := cell.LoadConfig(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.assistantData(ctx, app, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a["client"] != keycloak.AssistantPrefix+"assistant-ada" || a["mcpUrl"] != "https://mcp.cell.example/mcp" || a["person"] != "ada@home.example" ||
		a["allowed"] != "ada@home.example,ada@example.com" || a["personName"] != "Ada Lovelace" || a["name"] == "" || a["briefCron"] != "30 6 * * 1-5" || a["dayCron"] != "30 10,13 * * 1-5" || a["quietFrom"] != "20:00" || a["language"] != "de" {
		t.Fatalf("assistant data: %v", a)
	}
	raw, err := os.ReadFile("../../catalog/hermes/manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var hermes cellv1.App
	if err := yaml.UnmarshalStrict(raw, &hermes); err != nil {
		t.Fatal(err)
	}
	img, err := cell.Render(*hermes.Spec.Source.Image, map[string]any{"assistant": a, "mail": m, "app": map[string]any{"version": hermes.Spec.Version}, "cell": map[string]any{"domain": cfg.Domain},
		"models": map[string]any{"names": map[string]any{"assistant": "m1"}, "openaiUrl": "http://cell-models/v1", "secretName": "models"}, "secrets": map[string]any{"api": "api-secret"},
		"computer": map[string]any{"host": "computer", "port": "2222", "user": "10000", "home": "/opt/data", "secretName": "computer"}})
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, e := range img.Env {
		env[e.Name] = e.Value
	}
	if env["EMAIL_ALLOWED_USERS"] != "ada@home.example,ada@example.com" || env["EMAIL_HOME_ADDRESS"] != "ada@home.example" || env["CELL_BRIEF_CRON"] != "30 6 * * 1-5" || env["EMAIL_IMAP_PORT"] != "993" ||
		env["EMAIL_HOME_ADDRESS_NAME"] != "Ada Lovelace" || env["CELL_ASSISTANT_NAME"] != a["name"] || env["CELL_ASSISTANT_PAGE"] != "https://console.cell.example/assistant" {
		t.Errorf("env: %v", env)
	}
	// The start script takes the cell's values from its settings, so a
	// name like Ada "$(id)" never runs as a command.
	for _, f := range img.Files {
		if f.Path == "/etc/cell/start.sh" && strings.Contains(f.Content, "Ada") {
			t.Errorf("start script holds the cell's values:\n%s", f.Content)
		}
		// Its mails are Python: a name goes in as a setting there too.
		if f.Path == "/etc/cell/cell-mail.py" && strings.Contains(f.Content, "Ada") {
			t.Errorf("mail plugin holds the cell's values:\n%s", f.Content)
		}
		// A name said by mail is changed in the cell, not only promised (E-946).
		if f.Path == "/etc/cell/SOUL.md" && !strings.Contains(f.Content, "callOperation, operation updateMyAssistant") {
			t.Errorf("it does not know how it gets a new name:\n%s", f.Content)
		}
	}
	// An address that would leave its string in the mail server's rules
	// stops the login with what to change.
	r.People = fakePeople{{Username: "ada", Email: `ada"@home.example`}}
	if _, _, err := r.ensureMail(ctx, app); err == nil || !strings.Contains(err.Error(), "person's account") {
		t.Errorf("quote in the address: %v", err)
	}
}

// It looks through the day between its quiet hours, and on the day it began (E-1624).
func TestDayCron(t *testing.T) {
	for _, c := range [][3]string{
		{"20:00", "07:00", "0 11,14 * * 1-5"},
		{"14:00", "08:30", "30 12 * * 1-5"},
		{"10:00", "09:00", ""},
		{"06:00", "18:00", "0 22 * * 1-5"},
		{"00:00", "00:00", "0 4,7 * * 1-5"},
	} {
		if got := dayCron(c[0], c[1]); got != c[2] {
			t.Errorf("quiet from %s to %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// A cell without a mail server has assistants too, which mail their person at
// the address of their account, and nobody where there is none (E-1669).
func TestPersonWithoutMailServer(t *testing.T) {
	c := fakeClient(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ConfigName}, Data: map[string]string{"domain": "cell.example.com"}})
	r := &AppReconciler{Client: c, calm: &calm{}, People: fakePeople{{Username: "ada", Email: "ada@example.org"}, {Username: "bob"}}}
	for who, want := range map[string]string{"ada": "ada@example.org", "bob": ""} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-" + who}, Spec: cellv1.AppSpec{Owner: who, Assistant: &cellv1.AssistantSettings{}}}
		if a, err := r.assistantData(t.Context(), app, cell.Config{Domain: "cell.example.com"}); err != nil || a["person"] != want {
			t.Errorf("%s: %v %v", who, a, err)
		}
		if p, err := r.personOf(t.Context(), app, ""); err != nil || p.reads != (want != "") {
			t.Errorf("%s reads mail: %+v %v", who, p, err)
		}
	}
}
