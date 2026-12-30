package cell

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// MailSettings is the Secret in SystemNamespace with the SMTP server the
// cell sends through (E-79), the one truth (E-82): the API writes it, the
// operator sets the identity's mail stage from it and sends warnings with it.
const MailSettings = "cell-mail"

// OwnMail is the ConfigMap in SystemNamespace that describes the cell's own
// mail server (E-84): domain, address, DKIM selector and public key, for
// the DNS records the admin sets.
const OwnMail = "cell-mail-dns"

// OwnMailDomain is the key of ConfigMap OwnMail with the mail domain of
// the company's own (E-340); without it mail is on the cell domain. The
// API writes it, the installer only its own keys.
const OwnMailDomain = "mailDomain"

// OwnMailKey is the Secret in SystemNamespace with the DKIM key the own mail
// server signs with (key "key", PEM), OwnMailPublic the key of ConfigMap
// OwnMail with its public half.
const (
	OwnMailKey    = "cell-mail-dkim"
	OwnMailPublic = "dkim"
)

// OwnMailPaused is the key of ConfigMap OwnMail with the time (RFC 3339)
// from which the server answers other servers "try again later" (E-630):
// since the final export of a cell on the move. The API writes it.
const OwnMailPaused = "pausedSince"

// The own mail server runs only while something uses it (E-797). Keys of
// ConfigMap OwnMail: OwnMailAsleep, the operator's, is the memory in bytes
// the server takes once it starts, there while it is stopped;
// OwnMailWanted, the API's, is when somebody last asked for it (RFC 3339),
// which counts as use for OwnMailWish. OwnMailSetUp, the API's, is when it
// had set up a server that has to start once more to open its ports: the
// operator restarts it, and notes the time on its pods (E-1124).
const (
	OwnMailAsleep = "asleep"
	OwnMailWanted = "wantedAt"
	OwnMailWish   = 30 * time.Minute
	OwnMailSetUp  = "setUpAt"
	MailSetUp     = "cell.internal/set-up-at"
)

// MailAwake is the annotation of the own mail server's Deployment with when
// it last started after a stop: nothing of it was due before.
const MailAwake = "cell.internal/awake-since"

// MailboxOwners records whom each mailbox of the own mail server was made
// for (E-208); only the API writes it.
const MailboxOwners = "cell-mailboxes"

// SharedMailboxes records who uses each shared mailbox of the own mail
// server (E-573): per mailbox, the people's fixed ids and whether they
// read it or also send as it. Only the API writes it.
const SharedMailboxes = "cell-shared-mailboxes"

// AppMailSecret is the Secret in an app's namespace with its own login on
// the cell's mail server (E-341): username (its address), password and
// passwordId, the operator's.
const AppMailSecret = "cell-smtp"

// OwnMailHost is the cell's own mail server, reachable only inside the cell.
// It takes plain SMTP: traffic between the machines is WireGuard (E-42).
const OwnMailHost = "mail.cell-system.svc.cluster.local"

// OwnMailPort is the submission port of the cell's own mail server.
const OwnMailPort = 587

// OwnMailApp is the app.kubernetes.io/name label of the own mail server's
// pods.
const OwnMailApp = "mail"

// MailRevoke is the Secret in SystemNamespace with the people whose mail
// passwords the API is revoking or could not revoke yet (E-215); the API
// writes a name there before it changes the person. Key MailRevokeNames
// holds their usernames as a JSON array. The own mail server reads it at
// every start (internal/program/mailgate) and starts in recovery mode, closed to mail
// apps, unless MailClosed says otherwise. Key MailRevokeCheck is set by a
// restore of the mail server's store (E-276): the copy brings back mail
// passwords revoked since, so the API revokes them again before it lets go
// of the key, by the identity and by key MailRevokeRecord, which keeps
// which passwords were revoked.
const (
	MailRevoke       = "cell-mail-revoke"
	MailRevokeNames  = "names"
	MailRevokeCheck  = "check"
	MailRevokeRecord = "revoked"
)

// MailRevokeHeld is the usernames Secret MailRevoke holds. A key
// MailRevokeNames that is not a JSON array of names is an error: null, an
// empty value, and a null or empty name in the array included.
func MailRevokeHeld(sec *corev1.Secret) ([]string, error) {
	b, ok := sec.Data[MailRevokeNames]
	if !ok {
		return nil, nil
	}
	var names []string
	err := json.Unmarshal(b, &names)
	switch {
	case err != nil:
	case names == nil:
		err = errors.New("null, not an array")
	case slices.Contains(names, ""):
		// A null in the array decodes as "", which no mailbox has.
		err = errors.New("a null or empty name")
	}
	if err != nil {
		return nil, fmt.Errorf("secret %s/%s, key %s, needs a JSON array of names: %w", SystemNamespace, MailRevoke, MailRevokeNames, err)
	}
	return names, nil
}

// MailClosed decides from a read of Secret MailRevoke (its result and
// error) whether the own mail server starts closed to mail apps. Only a
// Secret that is gone or holds nobody and no restore's check opens it; an
// error closes it.
func MailClosed(sec *corev1.Secret, err error) (bool, error) {
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	names, err := MailRevokeHeld(sec)
	_, check := sec.Data[MailRevokeCheck]
	return err != nil || len(names) > 0 || check, err
}

// MailBackupStatus is the ConfigMap in SystemNamespace where the operator
// keeps how the upload of the mail server's copies goes (E-276).
const MailBackupStatus = "cell-mail-backup"

// MailBackupKey is the mail server's name at the backup gateway and in the
// change log, where a restore of it is a change of this "app" (E-276): no
// app can take a cell- name.
const MailBackupKey = "cell-mail"

// MailCopyName is how the mail server names a copy of its store, as a time
// layout: backup-20261205T023000Z.
const MailCopyName = "backup-20060102T150405Z"

// NewestMailCopy stands for the newest copy the backup target holds, whatever
// its name: a new cell takes the lost one's from it (E-1861).
const NewestMailCopy = "newest"

// MailCopyTime is when the copy of that name was written; false for a name
// that is no copy's.
func MailCopyTime(name string) (time.Time, bool) {
	t, err := time.Parse(MailCopyName, name)
	return t, err == nil && t.Format(MailCopyName) == name
}

// MailBackup is how the upload of the mail server's copies goes: when
// the last one that worked started (At) and which copy it took, when the
// last one started and ended, and its error. Copies are the copies the
// backup target held after the last upload that worked, newest first. Read
// is when a part of them was read back last, Part how many parts have passed
// in this round, and Damage what was not as written (E-1051).
type MailBackup struct {
	At, Tried, Done time.Time
	Copy, Error     string
	Copies          []string
	Read            time.Time
	Part            int
	Damage          string
	// Back is how the mailboxes of a lost cell came back to this one
	// (E-1861): the change that brought them, MailBackNone without any,
	// empty while that is open.
	Back string
}

// MailBackNone is MailBackup.Back of a cell that had no mailboxes to take.
const MailBackNone = "none"

// MailBackFailed is it once every try failed: the copies are still there.
const MailBackFailed = "failed"

// ReadMailBackup reads MailBackupStatus's data; a missing or garbled
// time reads as none.
func ReadMailBackup(data map[string]string) MailBackup {
	at := func(k string) time.Time {
		t, _ := time.Parse(time.RFC3339, data[k])
		return t
	}
	part, _ := strconv.Atoi(data["part"])
	return MailBackup{At: at("at"), Tried: at("tried"), Done: at("done"), Copy: data["copy"], Error: data["error"],
		Copies: strings.Fields(data["copies"]), Read: at("read"), Part: part, Damage: data["damage"], Back: data["back"]}
}

// Data is the MailBackup as MailBackupStatus's data.
func (b MailBackup) Data() map[string]string {
	out := map[string]string{"copy": b.Copy, "error": b.Error, "copies": strings.Join(b.Copies, "\n"), "part": strconv.Itoa(b.Part), "damage": b.Damage, "back": b.Back}
	for k, t := range map[string]time.Time{"at": b.At, "tried": b.Tried, "done": b.Done, "read": b.Read} {
		if !t.IsZero() {
			out[k] = t.UTC().Format(time.RFC3339)
		}
	}
	return out
}

// Mail is the SMTP server the cell sends through. TLS means implicit TLS
// (usually port 465); otherwise the connection must offer STARTTLS.
type Mail struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	TLS      bool
	// Language is the one of the mail it sends (Letter.Post); "" is English.
	Language string
	// Page is that mail drawn; without one Send draws its text.
	Page Page
}

// Own reports whether m is the cell's own mail server.
func (m Mail) Own() bool { return m.Host == OwnMailHost && m.Port == OwnMailPort && !m.TLS }

// Data is the Mail as Secret data.
func (m Mail) Data() map[string][]byte {
	return map[string][]byte{"host": []byte(m.Host), "port": []byte(strconv.Itoa(m.Port)), "username": []byte(m.Username),
		"password": []byte(m.Password), "from": []byte(m.From), "tls": []byte(strconv.FormatBool(m.TLS))}
}

// ReadMail reads MailSettings' data.
func ReadMail(data map[string][]byte) (Mail, error) {
	port, err := strconv.Atoi(string(data["port"]))
	if err != nil || string(data["host"]) == "" || string(data["from"]) == "" {
		return Mail{}, fmt.Errorf("secret %s: host, port and from are needed", MailSettings)
	}
	return Mail{Host: string(data["host"]), Port: port, Username: string(data["username"]), Password: string(data["password"]),
		From: string(data["from"]), TLS: string(data["tls"]) == "true"}, nil
}

// LoadMail reads the cell's mail server; nil when none is set.
func LoadMail(ctx context.Context, rd client.Reader) (*Mail, error) {
	var s corev1.Secret
	err := rd.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: MailSettings}, &s)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m, err := ReadMail(s.Data)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ErrMailLogin is a mail server that answers and does not take the login.
var ErrMailLogin = errors.New("login")

// Dial connects with TLS (plain to the cell's own server) and logs in. The caller quits the client; the
// connection ends with ctx's deadline at the latest.
func (m Mail) Dial(ctx context.Context) (*smtp.Client, error) {
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	tlsConfig := &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if m.TLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	fail := func(err error) (*smtp.Client, error) {
		_ = c.Close()
		return nil, err
	}
	// The greeting names the sender's domain: servers distrust "localhost",
	// the default.
	if _, domain, _ := strings.Cut(m.From, "@"); domain != "" {
		if err := c.Hello(domain); err != nil {
			return fail(err)
		}
	}
	if !m.TLS && !m.Own() {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fail(errors.New("the server offers no STARTTLS; turn on TLS if it speaks TLS from the start (port 465)"))
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return fail(fmt.Errorf("STARTTLS: %w", err))
		}
	}
	if m.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return fail(fmt.Errorf("%w: %w", ErrMailLogin, err))
		}
	}
	return c, nil
}

// Refused is what a mail server answered for the recipients it did not take,
// by address. The others have the mail, unless Nobody has it.
type Refused struct {
	By     map[string]error
	Nobody bool
}

func (r *Refused) Error() string {
	var said []string
	for _, a := range slices.Sorted(maps.Keys(r.By)) {
		said = append(said, fmt.Sprintf("recipient %s: %v", a, r.By[a]))
	}
	return strings.Join(said, "; ")
}

// Warnings is the Secret in SystemNamespace with what the cell remembers of
// its warnings (E-1054; notify). The operator and the API both write it, each
// thing under a key of its own.
const Warnings = "cell-warnings"

// RefusedAddress is an admin's address the mail server takes no mail for, and
// what it answered; one key each in Secret Warnings.
type RefusedAddress struct {
	Address string `json:"address"`
	Answer  string `json:"answer"`
}

const refusedKey = "refused-"

// RefusedKey is the key of the address.
func RefusedKey(address string) string {
	sum := sha256.Sum256([]byte(address))
	return refusedKey + hex.EncodeToString(sum[:8])
}

// ReadRefused reads one key of the Secret; false for another thing's.
func ReadRefused(key string, value []byte) (r RefusedAddress, ok bool) {
	ok = strings.HasPrefix(key, refusedKey) && json.Unmarshal(value, &r) == nil
	return r, ok
}

// Undelivered is a warning some way has not taken yet (notify.Later), one key
// each in Secret Warnings.
type Undelivered struct {
	// Letter is kept in the platform's own words: who gets it later may read
	// another language than who got it at once.
	Letter Letter    `json:"letter"`
	At     time.Time `json:"at"`
	Tried  time.Time `json:"tried"`
	Waits  bool      `json:"waits,omitempty"`
	// Alone are the only people it is for, when it is not for the admins.
	Alone []Reader `json:"alone,omitempty"`
	// Nobody: no way has taken it yet.
	Nobody bool `json:"nobody,omitempty"`
	// Left are the ways that have not: ByMail, ByMail and one address the
	// server put off ("mail ann@example.org"), ToChannel and a channel's name.
	Left []string `json:"left"`
	// Said is why each did not, "" where the server only took no address.
	Said map[string]string `json:"said,omitempty"`
}

// AwayAfter is how long a way takes nothing, or the mail server puts an
// address off, until that is a finding of its own.
const AwayAfter = 24 * time.Hour

const (
	UndeliveredKey = "later-"
	ByMail         = "mail"
	ToChannel      = "channel "
)

// Reached is the error of a Send as far as nobody has the mail: one that
// reached somebody must not go out again for the address it did not reach.
func Reached(err error) error {
	if r := (*Refused)(nil); errors.As(err, &r) && !r.Nobody {
		return nil
	}
	return err
}

// Send mails body to the given addresses, all in To: as plain text, and
// drawn as a page for programs that show one (Letter.page). An address the
// server refuses keeps no other from the mail: the error is a Refused then.
func (m Mail) Send(ctx context.Context, to []string, subject, body string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	msg, err := message(m, to, subject, body)
	if err != nil {
		return err
	}
	c, err := m.Dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	return handOver(c, m.From, to, msg)
}

// handOver gives the server msg for everyone in to it takes mail for.
func handOver(c *smtp.Client, from string, to []string, msg string) error {
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("sender %s: %w", from, err)
	}
	refused := &Refused{By: map[string]error{}}
	for _, a := range to {
		if err := c.Rcpt(a); err != nil {
			// 421 ends the whole connection, and so does anything but an answer.
			if said := (*textproto.Error)(nil); !errors.As(err, &said) || said.Code == 421 {
				return fmt.Errorf("recipient %s: %w", a, err)
			}
			refused.By[a] = err
		}
	}
	if refused.Nobody = len(to) > 0 && len(refused.By) == len(to); refused.Nobody {
		return refused
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// The server has the mail: whatever goes wrong now sends it no second time.
	_ = c.Quit()
	if len(refused.By) > 0 {
		return refused
	}
	return nil
}

// message is the whole mail, headers and both its forms, the drawn one with
// its picture.
func message(m Mail, to []string, subject, body string) (string, error) {
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	page := m.Page
	if page.HTML == "" {
		page = Letter{Subject: subject, Say: blank.Split(body, -1)}.page("", time.UTC)
	}
	_, domain, _ := strings.Cut(m.From, "@")
	var forms, drawn strings.Builder
	w, inner := multipart.NewWriter(&forms), multipart.NewWriter(&drawn)
	err := errors.Join(
		words(w, "text/plain", body),
		words(inner, "text/html", page.HTML),
		picture(inner, page.Face),
		inner.Close())
	if err != nil {
		return "", err
	}
	p, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/related; type=\"text/html\"; boundary=" + inner.Boundary()}})
	if err != nil {
		return "", err
	}
	if _, err := p.Write([]byte(drawn.String())); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	var msg strings.Builder
	for _, h := range [][2]string{
		{"From", m.From}, {"To", strings.Join(to, ", ")}, {"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", time.Now().UTC().Format(time.RFC1123Z)}, {"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"MIME-Version", "1.0"}, {"Content-Type", "multipart/alternative; boundary=" + w.Boundary()},
		{"Auto-Submitted", "auto-generated"},
	} {
		if strings.ContainsAny(h[1], "\r\n") {
			return "", fmt.Errorf("mail header %s has a line break", h[0])
		}
		fmt.Fprintf(&msg, "%s: %s\r\n", h[0], h[1])
	}
	return msg.String() + "\r\n" + forms.String(), nil
}

// words adds a text to a mail.
func words(w *multipart.Writer, kind, s string) error {
	p, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
	if err != nil {
		return err
	}
	q := quotedprintable.NewWriter(p)
	if _, err := q.Write([]byte(s)); err != nil {
		return err
	}
	return q.Close()
}

// picture adds the face a page shows, which no program lists as a file.
func picture(w *multipart.Writer, png string) error {
	p, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"},
		"Content-Id": {"<" + faceID + ">"}, "Content-Disposition": {"inline"}})
	if err != nil {
		return err
	}
	for s := base64.StdEncoding.EncodeToString([]byte(png)); s != ""; {
		line := s[:min(76, len(s))]
		if _, err := p.Write([]byte(line + "\r\n")); err != nil {
			return err
		}
		s = s[len(line):]
	}
	return nil
}
