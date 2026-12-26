package api

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// playedPhones is the service that carries messages to the phones of people,
// and the phones: what reached them, read as only they can.
type playedPhones struct {
	srv *httptest.Server
	mu  sync.Mutex
	// keys are those of each phone, gone the phones that took their yes back.
	keys map[string]*ecdh.PrivateKey
	gone map[string]bool
	down bool
	// told is each message, as "phone! Title | Body", with the ! when it is
	// urgent; last is the last one whole.
	told []string
	last notice
}

func playPhones(t *testing.T) *playedPhones {
	t.Helper()
	p := &playedPhones{keys: map[string]*ecdh.PrivateKey{}, gone: map[string]bool{}}
	p.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sealed, _ := io.ReadAll(r.Body)
		name := strings.TrimPrefix(r.URL.Path, "/")
		p.mu.Lock()
		defer p.mu.Unlock()
		switch {
		case p.down:
			w.WriteHeader(http.StatusInternalServerError)
			return
		case p.gone[name]:
			w.WriteHeader(http.StatusGone)
			return
		}
		var got struct {
			WebPush      int    `json:"web_push"`
			Notification notice `json:"notification"`
		}
		if err := json.Unmarshal(p.open(t, name, sealed), &got); err != nil || got.WebPush != 8030 {
			t.Errorf("%s cannot read its message: %v %+v", name, err, got)
		}
		if r.Header.Get("Urgency") == "high" {
			name += "!"
		}
		p.told, p.last = append(p.told, name+" "+got.Notification.Title+" | "+got.Notification.Body), got.Notification
		w.WriteHeader(http.StatusCreated)
	}))
	// It has a name on the internet, as every such service.
	by := p.srv.Client()
	by.Transport.(*http.Transport).DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", p.srv.Listener.Addr().String())
	}
	saved := pushClient
	pushClient = by
	t.Cleanup(func() { pushClient = saved; p.srv.Close() })
	return p
}

func secretOf(phone string) []byte {
	sum := sha256.Sum256([]byte(phone))
	return sum[:16]
}

// phone is what the browser on a phone of this name says when it is connected.
func (p *playedPhones) phone(t *testing.T, name string) map[string]any {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	k := p.keys[name]
	if k == nil {
		var err error
		if k, err = ecdh.P256().GenerateKey(rand.Reader); err != nil {
			t.Fatal(err)
		}
		p.keys[name] = k
	}
	b64 := base64.RawURLEncoding.EncodeToString
	return map[string]any{"name": name, "endpoint": "https://push.example.com/" + url.PathEscape(name), "expirationTime": nil,
		"keys": map[string]any{"p256dh": b64(k.PublicKey().Bytes()), "auth": b64(secretOf(name))}}
}

// open reads a message as the browser does (RFC 8291).
func (p *playedPhones) open(t *testing.T, name string, sealed []byte) []byte {
	mine := p.keys[name]
	if mine == nil || len(sealed) < 86 {
		t.Errorf("a message for nobody: %q, %d bytes", name, len(sealed))
		return nil
	}
	salt, from, text := sealed[:16], sealed[21:86], sealed[86:]
	theirs, err := ecdh.P256().NewPublicKey(from)
	if err != nil {
		t.Error(err)
		return nil
	}
	secret, _ := mine.ECDH(theirs)
	both, _ := hkdf.Key(sha256.New, secret, secretOf(name), "WebPush: info\x00"+string(mine.PublicKey().Bytes())+string(from), 32)
	key, _ := hkdf.Key(sha256.New, both, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, both, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	out, err := gcm.Open(nil, nonce, text, nil)
	if err != nil || len(out) == 0 {
		t.Errorf("%s cannot open its message: %v", name, err)
		return nil
	}
	return out[:len(out)-1]
}

// heard is what reached the phones since the last call.
func (p *playedPhones) heard() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.told
	p.told = nil
	slices.Sort(out)
	return out
}

// keepsNotices gives the cell what telling people needs: the Secret of its
// key as it ships, and the platform's database.
func (h *harness) keepsNotices() {
	h.t.Helper()
	h.server.Notices = &store.Memory{}
	h.server.Console = &Console{Host: "console.cell.example", Start: &StartPage{Host: "start.cell.example"}}
	if err := h.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: noticesKey}}); err != nil {
		h.t.Fatal(err)
	}
}

// A person connects their phone, sees it in their list, has it show how a
// message looks and takes it away again (E-1140).
func TestConnectAPhone(t *testing.T) {
	h := newHarness(t)
	h.keepsNotices()
	phones := playPhones(t)
	code, body := h.do("GET", "/v0/me/notices", "admin", nil)
	if code != 200 || len(field(body, "key").(string)) != 87 || field(body, "morning") != "nothing" || field(body, "hour") != 7.0 || field(body, "connectAt") != "https://start.cell.example/phone" || len(field(body, "browsers").([]any)) != 0 {
		t.Fatalf("before: %d %v", code, body)
	}
	key := field(body, "key")
	code, made := h.do("POST", "/v0/me/notices", "admin", phones.phone(t, "iPhone"))
	if code != 201 || field(made, "name") != "iPhone" {
		t.Fatalf("connecting it: %d %v", code, made)
	}
	at := "/v0/me/notices/" + field(made, "id").(string)
	if code, again := h.do("POST", "/v0/me/notices", "admin", phones.phone(t, "iPhone")); code != 201 || field(again, "id") != field(made, "id") {
		t.Errorf("connecting it once more: %d %v", code, again)
	}
	if code, body := h.do("GET", "/v0/me/notices", "assistant", nil); code != 200 || field(body, "key") != key || field(body, "morning") != "browsers" || len(field(body, "browsers").([]any)) != 1 {
		t.Errorf("their assistant reads: %d %v", code, body)
	}

	// How it looks, in the language they read.
	ident := h.server.Identity.(*fakeIdentity)
	u := ident.users["admin-user"]
	u.Preferences = cell.DefaultPreferences
	u.Preferences.Language = "de"
	ident.users["admin-user"] = u
	if code, body := h.do("POST", at+"/try", "assistant", nil); code != 204 {
		t.Errorf("trying it: %d %v", code, body)
	}
	if told := phones.heard(); len(told) != 1 || !strings.HasPrefix(told[0], "iPhone! So gebe ich dir Bescheid | ") || phones.last.Navigate != "https://start.cell.example/waiting" || phones.last.Lang != "de" {
		t.Errorf("it shows %v, whole %+v", told, phones.last)
	}
	if _, body := h.do("GET", "/v0/me/notices", "admin", nil); field(nth(field(body, "browsers"), 0), "lastAt") == nil {
		t.Errorf("when it last heard something: %v", body)
	}
	phones.down = true
	if code, body := h.do("POST", at+"/try", "admin", nil); code != 502 || !strings.Contains(fmt.Sprint(field(body, "error")), "iPhone") {
		t.Errorf("a service that is down: %d %v", code, body)
	}
	phones.down = false
	// Another person's stays theirs.
	ident.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true}
	for _, call := range [][2]string{{"DELETE", at}, {"POST", at + "/try"}} {
		if code, body := h.do(call[0], call[1], "viewer", nil); code != 404 {
			t.Errorf("%s of another's phone: %d %v", call[0], code, body)
		}
	}
	if code, body := h.do("DELETE", at, "admin", nil); code != 204 {
		t.Errorf("taking it away: %d %v", code, body)
	}
	if code, body := h.do("DELETE", at, "admin", nil); code != 404 {
		t.Errorf("taking it away twice: %d %v", code, body)
	}

	// One that took its yes back says so, and leaves the list.
	_, made = h.do("POST", "/v0/me/notices", "admin", phones.phone(t, "Old phone"))
	phones.gone["Old phone"] = true
	if code, body := h.do("POST", "/v0/me/notices/"+field(made, "id").(string)+"/try", "admin", nil); code != 409 || field(body, "error") != "Old phone takes no messages from me any more" {
		t.Errorf("one that is gone: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/me/notices", "admin", nil); len(field(body, "browsers").([]any)) != 0 {
		t.Errorf("it is still in the list: %v", body)
	}

	for name, change := range map[string]func(map[string]any){
		"an address in the cell's own network": func(b map[string]any) { b["endpoint"] = "https://10.43.0.1/push" },
		"no address of the web":                func(b map[string]any) { b["endpoint"] = "http://push.example.com/1" },
		"a key that is none":                   func(b map[string]any) { b["keys"] = map[string]any{"p256dh": "AAAA", "auth": "AAAA"} },
	} {
		b := phones.phone(t, "iPhone")
		change(b)
		if code, body := h.do("POST", "/v0/me/notices", "admin", b); code != 400 || field(body, "error") != "I cannot reach this browser" {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	for i := range store.MaxNoticeBrowsers {
		if code, body := h.do("POST", "/v0/me/notices", "admin", phones.phone(t, fmt.Sprint("Phone ", i))); code != 201 {
			t.Fatalf("phone %d: %d %v", i, code, body)
		}
	}
	if code, body := h.do("POST", "/v0/me/notices", "admin", phones.phone(t, "One more")); code != 409 {
		t.Errorf("one too many: %d %v", code, body)
	}
	for _, who := range []string{"agent", "app:notes"} {
		if code, body := h.do("GET", "/v0/me/notices", who, nil); code != 403 {
			t.Errorf("%s: %d %v", who, code, body)
		}
	}
	h.server.Notices = nil
	if code, body := h.do("GET", "/v0/me/notices", "admin", nil); code != 503 {
		t.Errorf("without the database: %d %v", code, body)
	}
}

// Two working weeks of two people (E-1140): Anna has her phone connected, Lea
// gets a mail. One word in the morning when there is something new, what
// cannot wait at once on the phone, and nothing else.
func TestTheWordInTheMorning(t *testing.T) {
	h, played := inApps(t, "crm")
	h.asksWaits("crm")
	h.keepsNotices()
	phones := playPhones(t)
	ctx := context.Background()
	for _, o := range []client.Object{
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}, Data: map[string]string{"timeZone": "Europe/Berlin"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: map[string][]byte{"host": []byte("smtp.x"), "port": []byte("587"), "from": []byte("cell@x")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: inboxLater}},
	} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var mails []string
	letter := ""
	h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		mu.Lock()
		defer mu.Unlock()
		mails, letter = append(mails, strings.Join(to, ",")+" "+subject), body
		return nil
	}
	ident := h.server.Identity.(*fakeIdentity)
	seen := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	anna, lea := "admin-user", "none-user"
	ident.users[anna] = keycloak.User{UID: "uid-" + anna, Username: anna, Active: true, LastLogin: &seen, Email: "anna@example.com"}
	german := cell.DefaultPreferences
	german.Language = "de"
	ident.users[lea] = keycloak.User{UID: "uid-" + lea, Username: lea, Active: true, LastLogin: &seen, Email: "lea@example.com", Preferences: german}
	if err := h.server.Notices.SetHeard(ctx, "uid-"+anna, store.Heard{}); err != nil {
		t.Fatal(err)
	}
	k := phones.phone(t, "Pixel")
	if code, body := h.do("POST", "/v0/me/notices", "none", phones.phone(t, "Lent phone")); code != 201 {
		t.Fatalf("connecting: %d %v", code, body)
	}
	// Whoever connects a phone last gets its messages: the one lent to Lea
	// for a moment is Anna's again.
	for _, b := range []map[string]any{k, phones.phone(t, "Lent phone")} {
		if code, body := h.do("POST", "/v0/me/notices", "admin", b); code != 201 {
			t.Fatalf("connecting: %d %v", code, body)
		}
	}
	_, body := h.do("GET", "/v0/me/notices", "admin", nil)
	if code, body := h.do("DELETE", "/v0/me/notices/"+field(nth(field(body, "browsers"), 0), "id").(string), "admin", nil); code != 204 {
		t.Fatalf("taking one away: %d %v", code, body)
	}

	task := func(uid, title, more string) string { return fmt.Sprintf(`{"uid":%q,"title":%q%s}`, uid, title, more) }
	waits := func(who string, tasks ...string) {
		played.mu.Lock()
		defer played.mu.Unlock()
		if played.waits == nil {
			played.waits = map[string]map[string]string{"crm": {}}
		}
		played.waits["crm"][who] = `{"tasks":[` + strings.Join(tasks, ",") + `]}`
	}
	waits(anna)
	waits(lea)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// at is what goes out when the platform looks at this hour of a day in
	// December or January, in Berlin.
	at := func(day, hour, minute int) []string {
		t.Helper()
		now := time.Date(2026, 12, day, hour, minute, 0, 0, berlin)
		h.server.Now = func() time.Time { return now }
		h.server.waits = waitsCache{}
		if err := h.server.tellWaiting(ctx); err != nil {
			t.Fatalf("on %s: %v", now, err)
		}
		mu.Lock()
		defer mu.Unlock()
		out := append(phones.heard(), mails...)
		mails = nil
		return out
	}
	expect := func(what string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}

	offer, call, letterDue := task("1", "Send the offer to Berger", ""), task("2", "Call Weber back", `,"due":"2026-12-29T15:00:00","timeZone":"Europe/Berlin"`), task("3", "Sign the contract", "")
	waits(anna, offer, call)
	waits(lea, letterDue)
	expect("before seven on Tuesday", at(29, 6, 55))
	expect("at seven", at(29, 7, 0), "Pixel 2 things wait for you | Call Weber back", "lea@example.com Wartet in Eigen CRM auf dich: Sign the contract")
	if phones.last.Badge != "2" || phones.last.Navigate != "https://start.cell.example/waiting" {
		t.Errorf("the number on the icon and the page: %+v", phones.last)
	}
	if !strings.Contains(letter, "- Eigen CRM: Sign the contract") || !strings.Contains(letter, "https://start.cell.example/waiting") || !strings.Contains(letter, "Zu dieser Mail: Sie kommt einmal am Morgen, und nur, wenn es etwas Neues gibt. Lieber aufs Handy? Öffne dort https://start.cell.example/phone.") {
		t.Errorf("the mail says\n%s", letter)
	}
	expect("five minutes later", at(29, 7, 5))
	// A push service that is down costs nobody ten mails.
	if err := h.server.Notices.SetHeard(ctx, "uid-"+anna, store.Heard{Morning: "2026-12-28"}); err != nil {
		t.Fatal(err)
	}
	phones.down = true
	expect("no phone takes it", at(29, 7, 10), "anna@example.com 2 things wait for you")
	expect("and the mail said it once", at(29, 7, 15))
	phones.down = false

	angry := task("4", "Berger is waiting on the phone", `,"priority":1`)
	waits(anna, offer, call, angry)
	waits(lea, letterDue, angry)
	expect("something that cannot wait", at(29, 14, 0), "Pixel! Berger is waiting on the phone | Waits for you in Eigen CRM")
	expect("a moment later", at(29, 14, 5))
	waits(anna, offer, call)
	expect("on Wednesday nothing is new to Anna", at(30, 7, 0), "lea@example.com 2 Dinge warten auf dich")
	if !strings.Contains(letter, "- Eigen CRM: Berger is waiting on the phone\n- Eigen CRM: Sign the contract") {
		t.Errorf("the most pressing comes first:\n%s", letter)
	}

	// What somebody saw on their page is no news to them.
	invoice := task("5", "Look at the invoice", "")
	waits(anna, offer, invoice)
	h.server.Now = func() time.Time { return time.Date(2026, 12, 30, 16, 0, 0, 0, berlin) }
	h.server.waits = waitsCache{}
	before, _ := h.server.Notices.Heard(ctx) // two as well, but not these
	if titles := h.titles("admin"); len(titles) != 2 {
		t.Fatalf("on her page: %v", titles)
	}
	for range 200 {
		if heard, _ := h.server.Notices.Heard(ctx); len(heard["uid-"+anna].Items) == 2 && !slices.Equal(heard["uid-"+anna].Items, before["uid-"+anna].Items) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	expect("what she saw yesterday", at(31, 7, 0))

	// The first day of the year is a Friday, then comes a weekend.
	more, due := task("6", "Plan the fair", ""), task("7", "Hand in the tax return", `,"due":"2027-01-03T00:00:00","timeZone":"Europe/Berlin"`)
	waits(anna, offer, invoice, more, due)
	waits(lea)
	expect("a new thing on Saturday", at(33, 7, 0))
	expect("one that is due on Sunday", at(34, 8, 0), "Pixel Hand in the tax return | Waits for you in Eigen CRM until this evening")
	expect("on Monday all that is still there", at(35, 7, 0), "Pixel 4 things wait for you | Hand in the tax return")
	waits(anna, offer)
	expect("on Tuesday nothing is new", at(36, 7, 0))

	// Later is later: it comes back as news.
	if code, body := h.do("POST", "/v0/inbox/snooze", "admin", map[string]any{"item": h.first("admin"), "until": time.Date(2027, 1, 7, 6, 0, 0, 0, berlin)}); code != 200 {
		t.Fatalf("putting it off: %d %v", code, body)
	}
	time.Sleep(20 * time.Millisecond)
	expect("while it is put off", at(37, 7, 0))
	expect("the day it comes back", at(38, 7, 0), "Pixel Send the offer to Berger | Waits for you in Eigen CRM")

	// Quiet hours hold back what cannot wait too, and move the morning.
	night := cell.DefaultPreferences
	night.QuietFrom, night.QuietUntil = 18, 9
	u := ident.users[anna]
	u.Preferences = night
	ident.users[anna] = u
	waits(anna, angry)
	expect("in her quiet hours", at(38, 22, 0))
	expect("at seven she is not up yet", at(39, 7, 0))
	if _, body := h.do("GET", "/v0/me/notices", "admin", nil); field(body, "hour") != 9.0 {
		t.Errorf("when it comes: %v", body)
	}
	expect("at nine", at(39, 9, 0), "Pixel Berger is waiting on the phone | Waits for you in Eigen CRM")

	// Without the word in the morning, what cannot wait still comes.
	night.QuietFrom, night.QuietUntil, night.Morning = 0, 0, cell.MorningOff
	u.Preferences = night
	ident.users[anna] = u
	waits(anna, angry, task("8", "The shop is down", `,"priority":1`), more)
	expect("on Monday at seven, with the morning off", at(42, 7, 0), "Pixel! The shop is down | Waits for you in Eigen CRM")

	// A phone that is gone leaves the list, and the word comes by mail.
	u.Preferences = cell.DefaultPreferences
	ident.users[anna] = u
	phones.gone["Pixel"] = true
	waits(anna, task("9", "Order paper", ""))
	expect("her phone is gone", at(43, 7, 0), "anna@example.com Waits for you in Eigen CRM: Order paper")
	if _, body := h.do("GET", "/v0/me/notices", "admin", nil); field(body, "morning") != "mail" || len(field(body, "browsers").([]any)) != 0 {
		t.Errorf("her list: %v", body)
	}

	// An app that is slow on the first look of a day is waited for a while.
	waits(anna, task("10", "Pay the rent", ""))
	played.down["crm"] = true
	expect("the app does not answer", at(44, 7, 5))
	played.down["crm"] = false
	expect("it does at the next look", at(44, 7, 10), "anna@example.com Waits for you in Eigen CRM: Pay the rent")
	expect("and once a day it stays", at(44, 7, 15))

	// Nothing leaves for whoever is locked, gone, a program or never came by,
	// and an API that starts at noon does not say good morning.
	waits(anna, task("11", "Water the plants", ""))
	was := ident.users[anna]
	for name, change := range map[string]func(*keycloak.User){
		"locked":     func(u *keycloak.User) { u.Active = false },
		"removed":    func(u *keycloak.User) { u.Removed = &seen },
		"a machine":  func(u *keycloak.User) { u.Machine = true },
		"never here": func(u *keycloak.User) { u.LastLogin, u.Preferences = nil, cell.Preferences{} },
		"no address": func(u *keycloak.User) { u.Email = "" },
	} {
		u := was
		change(&u)
		ident.users[anna] = u
		expect(name, at(45, 7, 0))
	}
	ident.users[anna] = was
	expect("at noon", at(45, 12, 0))
	expect("the next morning", at(46, 7, 0), "anna@example.com Waits for you in Eigen CRM: Water the plants")

	// Whose own assistant writes on working days what waits gets no second
	// mail then. At the weekend, and while the assistant sleeps, ours comes.
	own := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-" + lea}, Spec: cellv1.AppSpec{Owner: lea, Assistant: &cellv1.AssistantSettings{}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
	if err := h.kube.Create(ctx, own); err != nil {
		t.Fatal(err)
	}
	ident.own = map[string]string{keycloak.AssistantPrefix + own.Name: lea}
	waits(anna)
	waits(lea, task("12", "Sign the lease", ""))
	expect("on Monday her assistant writes", at(49, 7, 0))
	if _, body := h.do("GET", "/v0/me/notices", "none", nil); field(body, "morning") != "assistant" {
		t.Errorf("how it comes to her: %v", body)
	}
	waits(lea, task("12", "Sign the lease", ""), task("13", "Order the cake", `,"due":"2027-01-23T12:00:00","timeZone":"Europe/Berlin"`))
	expect("what is due on Saturday", at(54, 7, 0), "lea@example.com Wartet in Eigen CRM auf dich: Order the cake")
	own.Spec.Assistant.Paused = true
	if err := h.kube.Update(ctx, own); err != nil {
		t.Fatal(err)
	}
	expect("on Monday it sleeps", at(56, 7, 0), "lea@example.com 2 Dinge warten auf dich")
}

// What is worth a word, and how it reads.
func TestHowTheWordReads(t *testing.T) {
	now := time.Date(2026, 12, 29, 7, 0, 0, 0, time.UTC)
	due := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	for _, c := range []struct {
		it         inboxItem
		en, de, ln string
	}{
		{inboxItem{Title: "Settings", AppTitle: "Home", App: "home"}, "Waits for you in Home", "Wartet in Home auf dich", "Home: Settings"},
		{inboxItem{Title: "Settings", AppTitle: "Home", Due: due(-time.Hour)}, "Waits for you in Home and is overdue", "Wartet in Home auf dich und ist überfällig", "Home, overdue: Settings"},
		{inboxItem{Title: "Settings", AppTitle: "Home", Due: due(8 * time.Hour)}, "Waits for you in Home until 15:00 today", "Wartet in Home auf dich, heute bis 15:00 Uhr", "Home, until 15:00 today: Settings"},
		{inboxItem{Title: "Settings", AppTitle: "Home", Due: due(17*time.Hour - time.Minute)}, "Waits for you in Home until this evening", "Wartet in Home auf dich, bis heute Abend", "Home, until this evening: Settings"},
		{inboxItem{Title: "Settings", AppTitle: "Home", Due: due(30 * time.Hour)}, "Waits for you in Home until tomorrow", "Wartet in Home auf dich, bis morgen", "Home, until tomorrow: Settings"},
		{inboxItem{Title: "Settings", AppTitle: "Home", Due: due(100 * time.Hour)}, "Waits for you in Home", "Wartet in Home auf dich", "Home: Settings"},
	} {
		if en, de := noticeOf([]inboxItem{c.it}, now, "en"), noticeOf([]inboxItem{c.it}, now, "de"); en.Body != c.en || de.Body != c.de || de.Title != "Settings" {
			t.Errorf("%v: %q and %q (%q), want %q and %q", c.it.Due, en.Body, de.Body, de.Title, c.en, c.de)
		}
		if ln := waitsLine(c.it, now); ln != c.ln {
			t.Errorf("in a mail: %q, want %q", ln, c.ln)
		}
	}
}
