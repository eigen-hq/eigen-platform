package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/room"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// AppMail gives apps logins of their own on the cell's mail server (E-341);
// *stalwart.Client, nil on a cell without its own server.
type AppMail interface {
	SetDomain(domain string)
	AppLogin(ctx context.Context, app, have string) (stalwart.Login, error)
	AssistantLogin(ctx context.Context, app string, person []string, have string) (stalwart.Login, error)
	RemoveApp(ctx context.Context, app string) error
	List(ctx context.Context) ([]stalwart.Mailbox, error)
}

// mailSends: an app that declares mail gets a login that sends, unless it
// is personal or a copy: those send nothing as the company (E-341). A
// person's assistant sends, to its person alone (E-505).
func mailSends(app *cellv1.App) bool {
	return app.Spec.Needs.Mail && (app.Spec.Owner == "" || app.Spec.IsAssistant()) && app.Spec.CopyOf == nil
}

// assistantData is what an assistant's templates see as .assistant
// (E-503): its client at the identity, the MCP gateway, its person (home
// address, name and the language they read), its quiet hours, the cron
// schedule of its morning brief (their end, on workdays), that of its looks
// through the day and the cell's time zone.
func (r *AppReconciler) assistantData(ctx context.Context, app *cellv1.App, cfg cell.Config) (map[string]any, error) {
	set, err := cell.LoadAssistants(ctx, r)
	if err != nil {
		return nil, err
	}
	loc, err := cell.Zone(ctx, r)
	if err != nil {
		return nil, err
	}
	domain, err := r.mailDomain(ctx)
	if err != nil {
		return nil, err
	}
	person, err := r.personOf(ctx, app, domain)
	if err != nil {
		return nil, err
	}
	company, err := cell.ReadCompanyLanguage(ctx, r)
	if err != nil {
		return nil, err
	}
	from, to := cmp.Or(app.Spec.Assistant.QuietFrom, set.QuietFrom), cmp.Or(app.Spec.Assistant.QuietTo, set.QuietTo)
	writes := ""
	if len(person.addrs) > 0 {
		writes = person.addrs[0]
	}
	return map[string]any{"name": cmp.Or(app.Spec.Title, app.Name), "client": keycloak.AssistantPrefix + app.Name, "mcpUrl": "https://" + cfg.Host("mcp") + "/mcp",
		"person": writes, "allowed": strings.Join(person.addrs, ","), "personName": person.name, "language": cmp.Or(person.language, company, cell.Languages[0]), "quietFrom": from, "quietTo": to,
		"briefCron": fmt.Sprintf("%d %d * * 1-5", atoi(to[3:]), atoi(to[:2])),
		"dayCron":   dayCron(from, to),
		"timeZone":  loc.String()}, nil
}

// dayCron is when an assistant looks at what came since its brief: four and
// seven hours after it on workdays, never in its quiet hours, "" when both
// would be (E-1624).
func dayCron(from, to string) string {
	minutes := func(s string) int { return atoi(s[:2])*60 + atoi(s[3:]) }
	const day = 24 * 60
	awake := (minutes(from) - minutes(to) + day) % day
	var at []string
	for _, after := range []int{4 * 60, 7 * 60} {
		// Past midnight it would be the next day of the week.
		if t := minutes(to) + after; (after < awake || awake == 0) && t < day {
			at = append(at, strconv.Itoa(t/60))
		}
	}
	if len(at) == 0 {
		return ""
	}
	return fmt.Sprintf("%d %s * * 1-5", atoi(to[3:]), strings.Join(at, ","))
}

// atoi is the number of s's digits; quiet hours are checked times.
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// person is whom an assistant works for. addrs are where they read mail:
// their mailbox on the cell and their address in the identity (E-505). The
// first is where it writes: the mailbox in the cell when they have one, so
// its mail stays in the cell, else their address in the identity. reads is
// false for a person with neither: mail to them reaches nobody (E-953).
// language is the one they chose, "" while they did not (E-1130).
type person struct {
	name     string
	language string
	addrs    []string
	reads    bool
	// id is their account, signedOut when it was last signed out everywhere,
	// and active whether it is open.
	id        string
	signedOut time.Time
	active    bool
}

// personOf is the person of the assistant app.
func (r *AppReconciler) personOf(ctx context.Context, app *cellv1.App, domain string) (person, error) {
	owner := app.Spec.Owner
	p, err := r.lookUpPerson(ctx, owner, domain)
	if err == nil {
		// Their name and address change in the identity, their mailbox in
		// the mail server.
		r.calm.tell(app.Name, "its person", fmt.Sprint(p), func(ctx context.Context) (string, error) {
			now, err := r.lookUpPerson(ctx, owner, domain)
			return fmt.Sprint(now), err
		})
	}
	return p, err
}

func (r *AppReconciler) lookUpPerson(ctx context.Context, owner, domain string) (_ person, err error) {
	p := person{name: owner}
	box := strings.ToLower(owner + "@" + domain)
	var boxes []stalwart.Mailbox
	// A cell without a mail server has no mailbox for anybody.
	if domain == "" {
		box = ""
	} else if boxes, err = r.Mail.List(ctx); err != nil {
		return person{}, err
	}
	has := slices.ContainsFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == owner })
	email := ""
	if r.People != nil {
		users, err := r.people.or(r.People.ListUsers(ctx))
		if err != nil {
			return person{}, err
		}
		for _, u := range users {
			if u.Username != owner {
				continue
			}
			p.name, p.language = cmp.Or(u.Name, p.name), u.Preferences.Language
			p.id, p.signedOut, p.active = u.UID, u.SignedOut, u.Active
			if !strings.EqualFold(u.Email, box) {
				email = strings.ToLower(u.Email)
			}
		}
	}
	p.addrs = []string{box, email}
	if !has {
		p.addrs = []string{email, box}
	}
	p.addrs = slices.DeleteFunc(p.addrs, func(a string) bool { return a == "" })
	// The addresses go into the mail server's rules (E-505).
	for _, a := range p.addrs {
		if err := stalwart.CheckAddress(a); err != nil {
			return person{}, err
		}
	}
	if p.reads = has; has || email == "" {
		return p, nil
	}
	// An address of the cell's own that is no mailbox of theirs is nobody's.
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return person{}, err
	}
	_, at, _ := strings.Cut(email, "@")
	p.reads = !strings.EqualFold(at, domain) && !strings.EqualFold(at, cfg.Domain)
	return p, nil
}

// ensureMail keeps the app's login in its Secret cell.AppMailSecret and
// returns what templates see as .mail. A personal app or a copy gets the
// same settings with a password the server does not know.
func (r *AppReconciler) ensureMail(ctx context.Context, app *cellv1.App) (map[string]any, string, error) {
	domain, err := r.mailDomain(ctx)
	if err != nil {
		return nil, "", err
	}
	ns := Namespace(app.Name)
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: cell.AppMailSecret, Labels: map[string]string{cellv1.LabelApp: app.Name}}}
	err = r.Get(ctx, client.ObjectKeyFromObject(sec), sec)
	if client.IgnoreNotFound(err) != nil {
		return nil, "", err
	}
	exists := err == nil
	want := map[string]string{}
	for k, v := range sec.Data {
		want[k] = string(v)
	}
	// An app whose mail is optional runs without it while the cell cannot
	// give it a login (E-444): empty values, and the Secret with empty keys.
	// A login it has stays while the server is there.
	without := func(why string) (map[string]any, string, error) {
		if !app.Spec.Needs.IsOptional("mail") || domain != "" && want["passwordId"] != "" {
			return nil, why, nil
		}
		if want["username"] != "" || want["password"] != "" || len(want) != 2 {
			sec.Type, sec.Data = corev1.SecretTypeOpaque, map[string][]byte{"username": {}, "password": {}}
			if exists {
				err = r.Update(ctx, sec)
			} else {
				err = r.Create(ctx, sec)
			}
			if err != nil {
				return nil, "", err
			}
		}
		app.Status.Mail = nil
		app.Status.Without = append(app.Status.Without, cellv1.Without{Need: "mail", Message: "Sends no mail: " + why})
		out := map[string]any{"host": "", "port": "", "from": "", "username": "", "secretName": cell.AppMailSecret}
		if app.Spec.Needs.SharedMailboxes {
			out["imapHost"], out["imapPort"] = "", ""
		}
		return out, "", nil
	}
	if domain == "" {
		return without("this cell has no mail server of its own")
	}
	if !mailSends(app) {
		want["username"] = app.Name + "@" + domain
		if want["password"] == "" || want["passwordId"] != "" {
			want = map[string]string{"username": want["username"], "password": token()}
		}
	} else {
		// A new or moved address: a person's in the identity would hand
		// their mail, password links included, to the app.
		if addr := app.Name + "@" + domain; r.People != nil && !strings.EqualFold(want["username"], addr) {
			users, err := r.People.ListUsers(ctx)
			if err != nil {
				return nil, "", err
			}
			for _, u := range users {
				if strings.EqualFold(u.Address, addr) {
					r.calm.by(app.Name, r.now()) // the address comes free in the identity
					return without(fmt.Sprintf("%s is %s's address: the app needs another name to send mail", addr, u.Username))
				}
			}
		}
		r.Mail.SetDomain(domain)
		var login stalwart.Login
		if app.Spec.IsAssistant() {
			var p person
			if p, err = r.personOf(ctx, app, domain); err == nil {
				login, err = r.Mail.AssistantLogin(ctx, app.Name, p.addrs, want["passwordId"])
			}
		} else {
			login, err = r.Mail.AppLogin(ctx, app.Name, want["passwordId"])
		}
		switch {
		case errors.Is(err, stalwart.ErrTaken):
			r.calm.by(app.Name, r.now()) // it comes free in the mail server
			return without(fmt.Sprintf("%s@%s is a person's mailbox or kept for the mail server: the app needs another name to send mail", app.Name, domain))
		case errors.Is(err, stalwart.ErrDown):
			// The server sleeps and starts for this app only where it has room
			// (E-801), which the app itself may have taken: each would wait for
			// the other (E-1243).
			if no, nerr := r.mailWithoutRoom(ctx, app); nerr != nil {
				return nil, "", nerr
			} else if no {
				r.calm.by(app.Name, r.now()) // nothing tells the app of room
				return without("the cell's mail server starts once there is room for it")
			}
			return nil, err.Error(), nil
		case errors.Is(err, stalwart.ErrNotReady):
			return nil, err.Error(), nil
		case err != nil:
			return nil, "", fmt.Errorf("the cell's mail server did not make the app's mail login %s@%s (%w); "+
				"the app starts once it has one, the platform tries again on its own, and the app's manifest is not at fault", app.Name, domain, err)
		}
		want["username"], want["passwordId"] = login.Address, login.PasswordID
		if login.Secret != "" {
			want["password"] = login.Secret
		}
	}
	old := map[string]string{}
	for k, v := range sec.Data {
		old[k] = string(v)
	}
	if !maps.Equal(old, want) {
		sec.Type, sec.Data = corev1.SecretTypeOpaque, map[string][]byte{}
		for k, v := range want {
			sec.Data[k] = []byte(v)
		}
		if exists {
			err = r.Update(ctx, sec)
		} else {
			err = r.Create(ctx, sec)
		}
		if err != nil {
			return nil, "", err
		}
	}
	app.Status.Mail = &cellv1.MailStatus{Address: want["username"], Sends: mailSends(app), Relay: r.mailRelay(ctx)}
	out := map[string]any{"host": cell.OwnMailHost, "port": fmt.Sprint(stalwart.AppsPort), "from": want["username"],
		"username": want["username"], "secretName": cell.AppMailSecret}
	if app.Spec.IsAssistant() {
		// It reads its mailbox too: IMAP and submission at the server's own
		// name, both implicit TLS, as people's mail apps (E-505).
		cfg, err := cell.LoadConfig(ctx, r)
		if err != nil {
			return nil, "", err
		}
		out["host"], out["port"], out["imapPort"] = cfg.Host("mail"), fmt.Sprint(submissionsPort), fmt.Sprint(imapsPort)
	}
	if app.Spec.Needs.SharedMailboxes && !mailSends(app) {
		out["imapHost"], out["imapPort"] = "", "" // a copy reads nobody's mail
	} else if app.Spec.Needs.SharedMailboxes {
		// It reads the shared mailboxes it is given (E-985) at the server's
		// own name, which the cell's DNS answers inside app namespaces.
		cfg, err := cell.LoadConfig(ctx, r)
		if err != nil {
			return nil, "", err
		}
		out["imapHost"], out["imapPort"] = cfg.Host("mail"), fmt.Sprint(imapsPort)
	}
	return out, "", nil
}

// mailRelay is the admin's mail server apps' mail goes out through, empty
// while the cell's own server delivers it or the settings are unreadable.
func (r *AppReconciler) mailRelay(ctx context.Context) string {
	var sec corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, &sec); err != nil {
		return ""
	}
	if h := string(sec.Data["host"]); h != cell.OwnMailHost {
		return h
	}
	return ""
}

// mailDomain is the domain of the cell's own mail server, empty without
// one: no client, or its ConfigMap gone with the server (E-122).
func (r *AppReconciler) mailDomain(ctx context.Context) (string, error) {
	if r.Mail == nil {
		return "", nil
	}
	var dns corev1.ConfigMap
	err := r.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &dns)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return cmp.Or(dns.Data[cell.OwnMailDomain], dns.Data["domain"]), nil
}

// mailWithoutRoom tells whether the mail server sleeps and finds no room to
// start for app, which can do without it.
func (r *AppReconciler) mailWithoutRoom(ctx context.Context, app *cellv1.App) (bool, error) {
	if !app.Spec.Needs.IsOptional("mail") {
		return false, nil
	}
	if asleep, err := r.mailSleeps(ctx); err != nil || !asleep {
		return false, err
	}
	m, err := roomNow(ctx, apiReader(r.Reader, r))
	if err != nil {
		return false, err
	}
	return m.Judge(room.Wish{Mail: true})[0].Fits == room.No, nil
}

// mailSleeps tells whether the operator stopped the mail server because
// nothing uses it (IdleReconciler).
func (r *AppReconciler) mailSleeps(ctx context.Context) (bool, error) {
	var own corev1.ConfigMap
	err := r.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, &own)
	return own.Data[cell.OwnMailAsleep] != "", client.IgnoreNotFound(err)
}

// removeMail takes the app's account off the mail server, if there is one.
func (r *AppReconciler) removeMail(ctx context.Context, app *cellv1.App) error {
	domain, err := r.mailDomain(ctx)
	if err != nil || domain == "" {
		return err
	}
	r.Mail.SetDomain(domain)
	return r.Mail.RemoveApp(ctx, app.Name)
}

// dropMail revokes the login of an app that no longer declares mail: its
// account goes with the mail it got, and so does its Secret.
func (r *AppReconciler) dropMail(ctx context.Context, app *cellv1.App) error {
	app.Status.Mail = nil
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(app.Name), Name: cell.AppMailSecret}}
	err := r.Get(ctx, client.ObjectKeyFromObject(sec), sec)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(sec.Data["passwordId"]) > 0 {
		if err := r.removeMail(ctx, app); err != nil {
			return err
		}
	}
	return client.IgnoreNotFound(r.Delete(ctx, sec))
}

// ensureMailboxes returns what templates see as .mailboxes (E-446): the
// cell's mail server at its own name, whose certificate holds it and which
// the cell's DNS answers inside app namespaces with the server. The app
// logs people in with their tokens of its login client, whose scope the
// login sets up (keycloak.OIDC.Mailboxes).
func (r *AppReconciler) ensureMailboxes(ctx context.Context, app *cellv1.App, cfg cell.Config) (map[string]any, string, error) {
	domain, err := r.mailDomain(ctx)
	if err != nil {
		return nil, "", err
	}
	if domain == "" {
		app.Status.Mailboxes = nil
		if app.Spec.Needs.IsOptional("mailboxes") {
			app.Status.Without = append(app.Status.Without, cellv1.Without{Need: "mailboxes",
				Message: "Reaches no mailbox of the cell: this cell has no mail server of its own. A mail account from elsewhere works, if the app takes one."})
			return noMailboxes(), "", nil
		}
		return nil, fmt.Sprintf("This cell has no mail server of its own (a cell its installer set up without one, such as behind NAT), so %s reaches no one's mailbox on the cell. People add their mail account in %s by hand, with the server and password their mail provider gives them.",
			cmp.Or(app.Spec.Title, app.Name), cmp.Or(app.Spec.Title, app.Name)), nil
	}
	host := cfg.Host("mail")
	app.Status.Mailboxes = &cellv1.MailboxesStatus{Host: host}
	return map[string]any{"imapHost": host, "imapPort": fmt.Sprint(imapsPort), "smtpHost": host, "smtpPort": fmt.Sprint(submissionsPort),
		"domain": domain, "scope": keycloak.MailScope}, "", nil
}

// noMailboxes is what templates see while the app reaches no mailbox.
func noMailboxes() map[string]any {
	return map[string]any{"imapHost": "", "imapPort": "", "smtpHost": "", "smtpPort": "", "domain": "", "scope": ""}
}

// The mail server's ports for people's mail apps: IMAP and SMTP
// submission, both implicit TLS (E-120).
const (
	imapsPort       = 993
	submissionsPort = 465
)
