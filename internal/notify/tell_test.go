package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A way that is away keeps no other from a warning and gets it later, once:
// also with a new operator each time, as everything it knows is in the Secret
// (E-1054).
func TestTellAndLater(t *testing.T) {
	type got struct{ Title, Message string }
	var chat []got
	chatAway, tried := false, 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tried++; chatAway {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var m got
		_ = json.NewDecoder(r.Body).Decode(&m)
		chat = append(chat, m)
	}))
	defer srv.Close()
	defer func(c types.HTTPClient) { HTTPClient = c }(HTTPClient)
	HTTPClient = srv.Client()
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.com"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: Secret},
			Data: map[string][]byte{"ops": []byte("generic+" + srv.URL + "/in?skiptlsverify=yes&template=json")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}).Build()
	ctx, now := context.Background(), time.Date(2026, 12, 24, 10, 12, 0, 0, time.UTC)
	var mails []got
	var mailAway error
	send := Sender(func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		if mailAway != nil {
			return mailAway
		}
		if len(to) != 1 || to[0] != "ann@example.org" {
			t.Errorf("mailed %v", to)
		}
		mails = append(mails, got{subject, body})
		return nil
	})
	who := func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "ann@example.org"}}, nil }
	asleep := func(context.Context) ([]cell.Reader, error) { return nil, nil }
	kept := func() (n int) {
		t.Helper()
		state, err := recall(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		for k := range state {
			if strings.HasPrefix(k, cell.UndeliveredKey) {
				n++
			}
		}
		return n
	}
	tell := func(m Message) Told {
		t.Helper()
		if m.Unknown == nil && !m.Waits {
			m.To = []cell.Reader{{Address: "ann@example.org"}}
		}
		told, err := Tell(ctx, c, send, m, now)
		if err != nil {
			t.Fatal(err)
		}
		return told
	}

	// The sign-in and with it the names of the admins are away, or the mail
	// server is: the channel hears of it at once, the mail comes later.
	if told := tell(Message{Letter: cell.Letter{Subject: "Your cell has a problem", Say: []string{"The sign-in is down."}}, Unknown: errors.New("no identity")}); told.Channels != 1 || told.Admins != 0 || told.Missed == nil || len(chat) != 1 || kept() != 1 {
		t.Fatalf("nobody can name the admins: %+v %v", told, chat)
	}
	mailAway = errors.New("connection refused")
	retry := func(after time.Duration, wantErr bool) {
		t.Helper()
		now = now.Add(after)
		if err := Later(ctx, c, send, asleep, who, now); (err != nil) != wantErr {
			t.Fatalf("after %s: %v", after, err)
		}
	}
	retry(30*time.Second, false) // not due yet
	retry(30*time.Second, true)
	mailAway = nil
	retry(30*time.Second, false) // not due yet
	if len(mails) != 0 {
		t.Fatalf("tried too soon: %v", mails)
	}
	// Kubernetes takes no writes: nothing goes out that would again a minute later.
	stuck := interceptor.NewClient(c, interceptor.Funcs{Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
		return errors.New("no space left")
	}})
	if err := Later(ctx, stuck, send, asleep, who, now.Add(30*time.Second)); err == nil || len(mails) != 0 {
		t.Fatalf("sent without a note: %v %v", err, mails)
	}
	retry(30*time.Second, false)
	retry(time.Hour, false)
	if len(mails) != 1 || mails[0].Message != "The sign-in is down.\n" || len(chat) != 1 || kept() != 0 {
		t.Fatalf("each way once: %v %v", mails, chat)
	}

	// Nothing takes it: it is kept, and one that comes hours later says so.
	mails, chat, mailAway, chatAway = nil, nil, errors.New("connection refused"), true
	if told := tell(Message{Letter: cell.Letter{Subject: "Wiki has a problem", Say: []string{"It does not answer."}}}); told.Admins+told.Channels != 0 || told.Missed == nil {
		t.Fatalf("no way: %+v", told)
	}
	at := now.Format(cell.Stamp)
	retry(3*time.Hour, true)
	chatAway = false
	retry(time.Hour, false) // not due yet
	// A test reached the channel: what it missed comes at once.
	if err := errors.Join(Retry(ctx, c, cell.ToChannel+"other"), Retry(ctx, c, cell.ToChannel+"ops")); err != nil {
		t.Fatal(err)
	}
	retry(time.Minute, true)
	if len(chat) != 1 || chat[0].Title != "Wiki has a problem" || !strings.HasPrefix(chat[0].Message, "This comes late: it is from "+at) {
		t.Fatalf("late: %+v", chat)
	}
	// Several are one mail, and what can wait does not come at night.
	tell(Message{Letter: cell.Letter{Subject: "Blog has a problem", Say: []string{"It does not answer."}}})
	if told, err := Tell(ctx, c, send, Message{Letter: cell.Letter{Subject: "It can wait", Say: []string{"b"}}, To: []cell.Reader{{Address: "ann@example.org"}}, Waits: true}, now); err != nil || told.Missed == nil {
		t.Fatalf("%+v %v", told, err)
	}
	mailAway = nil
	retry(time.Hour, false)
	if len(mails) != 1 || mails[0].Title != "2 messages from your cell that you missed" || !strings.Contains(mails[0].Message, at+": Wiki has a problem\n- ") ||
		!strings.Contains(mails[0].Message, "https://console.cell.example.com/") || kept() != 1 || len(chat) != 3 {
		t.Fatalf("several: %+v, chat %+v", mails, chat)
	}
	// A week later the console tells it better.
	retry(keepFor+time.Hour, false)
	if len(mails) != 1 || kept() != 0 {
		t.Fatalf("a week old: %+v", mails)
	}
	if told := tell(Message{Letter: cell.Letter{Subject: "s", Say: []string{"b"}}, Waits: true}); told.Admins+told.Channels != 0 || told.Missed != nil || len(chat) != 3 {
		t.Fatalf("every admin asleep: %+v", told)
	}
	// Only the newest are kept, and a very long one without its end.
	chatAway, chat = true, nil
	for i := range keepMost + 5 {
		tell(Message{Letter: cell.Letter{Subject: fmt.Sprintf("n%d.", i), Say: []string{"b"}}})
	}
	if state, err := recall(ctx, c); err != nil || kept() != keepMost || strings.Contains(string(slices.Concat(slices.Collect(maps.Values(state))...)), `"n4."`) {
		t.Fatalf("kept %d: %v", kept(), err)
	}
	chatAway = false
	retry(time.Hour, false)
	chatAway = true
	tell(Message{Letter: cell.Letter{Subject: "long", Say: []string{strings.Repeat("ä", keepLong)}}})
	chatAway = false
	if retry(time.Minute, false); len(chat) != 2 || !strings.Contains(chat[0].Message, "n104.") || len(chat[1].Message) > keepLong+100 || !strings.HasSuffix(chat[1].Message, "The console has it.\n") {
		t.Fatalf("then %d: %+v", len(chat), chat)
	}
	// A channel that answers with an error may show the message all the same:
	// in a week it gets it a few times, not every hour.
	chatAway = true
	tell(Message{Letter: cell.Letter{Subject: "s", Say: []string{"b"}}})
	for tried = 0; kept() > 0; now = now.Add(time.Hour) {
		_ = Later(ctx, c, send, asleep, who, now)
	}
	if tried < 5 || tried > 15 {
		t.Fatalf("tried %d times in a week", tried)
	}
	for _, s := range []string{Secret, cell.MailSettings} {
		if err := c.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: s}}); err != nil {
			t.Fatal(err)
		}
	}
	if told := tell(Message{Letter: cell.Letter{Subject: "s", Say: []string{"b"}}}); !told.Nowhere || kept() != 0 {
		t.Fatalf("nowhere to tell: %+v", told)
	}
}

// Whom to warn is known also while the identity does not answer: the admins
// it named last.
func TestAdminsAreKept(t *testing.T) {
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).Build()
	users, away := []keycloak.User{
		{Email: "ann@example.org", Active: true, Groups: []string{cell.AdminGroup}, Preferences: cell.Preferences{Emergency: "channels"}},
		{Email: "locked@example.org", Groups: []string{cell.AdminGroup}},
		{Email: "bob@example.org", Active: true}}, errors.New("connection refused")
	list := func(context.Context) ([]keycloak.User, error) { return users, nil }
	none := func(context.Context) ([]keycloak.User, error) { return nil, away }
	if _, err := Admins(ctx, c, none); !errors.Is(err, away) {
		t.Fatalf("nobody known yet: %v", err)
	}
	for _, from := range []func(context.Context) ([]keycloak.User, error){list, none} {
		got, err := Admins(ctx, c, from)
		if err != nil || len(got) != 1 || got[0].Email != "ann@example.org" || got[0].Preferences.Emergency != "channels" {
			t.Fatalf("%+v %v", got, err)
		}
	}
	// Ann hears of emergencies in the channels alone, and none works: she
	// gets mail (To leaves her out).
	secret := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: map[string]map[string][]byte{
			Secret:            {"ops": []byte("generic+https://127.0.0.1:1/in?template=json")},
			cell.MailSettings: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}[name]}
	}
	if err := errors.Join(c.Create(ctx, secret(Secret)), c.Create(ctx, secret(cell.MailSettings))); err != nil {
		t.Fatal(err)
	}
	var mailed []string
	var mailAway error
	send := func(_ context.Context, _ cell.Mail, to []string, subject, _ string) error {
		if mailAway == nil {
			mailed = append(mailed, strings.Join(to, ",")+" "+subject)
		}
		return mailAway
	}
	now := time.Now()
	tell := func(subject string, admins int) {
		t.Helper()
		mailed = nil
		if told, err := Tell(ctx, c, send, Message{Letter: cell.Letter{Subject: subject, Say: []string{"b"}}}, now); err != nil || told.Admins != admins || told.Channels != 0 || told.Missed == nil {
			t.Fatalf("%s: %+v %v %v", subject, told, err, mailed)
		}
	}
	tell("first", 1)
	if !slices.Equal(mailed, []string{"ann@example.org first"}) {
		t.Fatalf("mailed %v", mailed)
	}
	// The mail server is away as well: she gets it once that is back, though
	// there still is a channel.
	mailAway = errors.New("connection refused")
	tell("second", 0)
	mailAway = nil
	later := func(want ...string) {
		t.Helper()
		mailed, now = nil, now.Add(time.Minute)
		noChannel := func(context.Context) ([]cell.Reader, error) { return nil, nil }
		if err := Later(ctx, c, send, noChannel, noChannel, now); err != nil && !strings.Contains(err.Error(), "channel ops") || !slices.Equal(mailed, want) {
			t.Fatalf("mailed %v, want %v: %v", mailed, want, err)
		}
	}
	later("ann@example.org second")
	// Nobody has the third, and its only way is removed: it waits for the next
	// one. What she has already misses nothing.
	if err := c.Delete(ctx, secret(cell.MailSettings)); err != nil {
		t.Fatal(err)
	}
	tell("third", 0)
	if err := c.Delete(ctx, secret(Secret)); err != nil {
		t.Fatal(err)
	}
	later()
	if err := c.Create(ctx, secret(cell.MailSettings)); err != nil {
		t.Fatal(err)
	}
	later("ann@example.org third")
	later()
	// One who is no admin any more is forgotten.
	users[0].Groups = nil
	if _, err := Admins(ctx, c, list); err != nil {
		t.Fatal(err)
	}
	if got, err := Admins(ctx, c, none); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Warnings}, &s); err != nil || s.Type != corev1.SecretTypeOpaque {
		t.Fatalf("%v %s", err, s.Type)
	}
}

// The mail server refuses one admin and puts another off: the rest have the
// warning at once, the one put off gets it later, and the refused address is
// noted until the server takes it or it is corrected (E-1054).
func TestRefusedAdmin(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}).Build()
	answers := map[string]error{"old@example.org": &textproto.Error{Code: 550, Msg: "unknown user"}, "eve@example.org": &textproto.Error{Code: 451, Msg: "try later"}}
	got := map[string]int{}
	send := Sender(func(_ context.Context, _ cell.Mail, to []string, _, _ string) error {
		refused := &cell.Refused{By: map[string]error{}}
		for _, a := range to {
			if answers[a] != nil {
				refused.By[a] = answers[a]
			}
		}
		if refused.Nobody = len(refused.By) == len(to); refused.Nobody {
			return refused
		}
		for _, a := range to {
			if answers[a] == nil {
				got[a]++
			}
		}
		if len(refused.By) > 0 {
			return refused
		}
		return nil
	})
	noted := func() (out []string) {
		t.Helper()
		state, err := recall(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		for key, raw := range state {
			if r, ok := cell.ReadRefused(key, raw); ok {
				out = append(out, r.Address)
			}
		}
		return out
	}
	all := []cell.Reader{{Address: "ann@example.org"}, {Address: "eve@example.org"}, {Address: "old@example.org"}}
	who := func(context.Context) ([]cell.Reader, error) { return slices.Clone(all), nil }
	told, err := Tell(ctx, c, send, Message{Letter: cell.Letter{Subject: "s", Say: []string{"b"}}, To: all}, now)
	if err != nil || told.Admins != 1 || told.Missed == nil || got["ann@example.org"] != 1 || !slices.Equal(noted(), []string{"old@example.org"}) {
		t.Fatalf("%+v %v %v, noted %v", told, err, got, noted())
	}
	if err := Later(ctx, c, send, who, who, now.Add(time.Minute)); err == nil {
		t.Fatal("eve is still put off")
	}
	// A day of that is a wrong address too, until the server takes it after all.
	if err := Later(ctx, c, send, who, who, now.Add(25*time.Hour)); err == nil || len(noted()) != 2 {
		t.Fatalf("%v, noted %v", err, noted())
	}
	delete(answers, "eve@example.org")
	for range 2 {
		if err := Later(ctx, c, send, who, who, now.Add(50*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if got["ann@example.org"] != 1 || got["eve@example.org"] != 1 || !slices.Equal(noted(), []string{"old@example.org"}) {
		t.Fatalf("each once: %v, noted %v", got, noted())
	}
	// Also a letter notes it, and takes it back once the server takes the mail.
	delete(answers, "old@example.org")
	if err := send.Mail(ctx, c, cell.Mail{}, all, cell.Letter{Subject: "s", Say: []string{"b"}}); err != nil || len(noted()) != 0 {
		t.Fatalf("%v, noted %v", err, noted())
	}
	// Corrected: the old address is nobody's any more.
	answers["old@example.org"] = &textproto.Error{Code: 550, Msg: "unknown user"}
	if err := send.Mail(ctx, c, cell.Mail{}, all, cell.Letter{Subject: "s", Say: []string{"b"}}); err != nil || len(noted()) != 1 {
		t.Fatalf("%v, noted %v", err, noted())
	}
	if _, err := Admins(ctx, c, func(context.Context) ([]keycloak.User, error) {
		return []keycloak.User{{Email: "new@example.org", Active: true, Groups: []string{cell.AdminGroup}}}, nil
	}); err != nil || len(noted()) != 0 {
		t.Fatalf("%v, noted %v", err, noted())
	}
}

// Every admin reads a warning in their own language, one without a choice in
// the company's, also when it comes later and several come as one (E-1134).
func TestEachInTheirLanguage(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	c := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ConfigName}, Data: map[string]string{"domain": "cell.example.com", "language": "de"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
			Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}).Build()
	got, away := map[string]string{}, map[string]bool{}
	send := Sender(func(_ context.Context, m cell.Mail, to []string, subject, _ string) error {
		if away[m.Language] {
			return errors.New("connection refused")
		}
		for _, a := range to {
			got[a] += subject + "; "
		}
		return nil
	})
	all := []cell.Reader{{Address: "ann@example.org", Language: "en"}, {Address: "ben@example.org"}, {Address: "eva@example.org", Language: "de"}}
	who := func(context.Context) ([]cell.Reader, error) { return slices.Clone(all), nil }
	missed := func(n int) Message {
		return Message{Letter: cell.Letter{Subject: fmt.Sprintf("%d messages from your cell that you missed", n), Say: []string{"b"}}, To: all}
	}
	want := func(ann, others string) {
		t.Helper()
		if got["ann@example.org"] != ann || got["ben@example.org"] != others || got["eva@example.org"] != others {
			t.Fatalf("got %v", got)
		}
		clear(got)
	}
	if told, err := Tell(ctx, c, send, missed(3), now); err != nil || told.Admins != 3 || told.Missed != nil {
		t.Fatalf("%+v %v", told, err)
	}
	want("3 messages from your cell that you missed; ", "3 Nachrichten deiner Plattform, die du verpasst hast; ")
	// The server goes away between the two: who has it does not get it again.
	away["en"] = true
	for n := range 2 {
		if told, err := Tell(ctx, c, send, missed(n+4), now); err != nil || told.Admins != 2 || told.Missed == nil {
			t.Fatalf("%+v %v", told, err)
		}
	}
	clear(got)
	away["en"] = false
	if err := Later(ctx, c, send, who, who, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	want("2 messages from your cell that you missed; ", "")
	// Away for all of them, each has the list in their language later.
	away["en"], away["de"] = true, true
	for n := range 2 {
		if told, err := Tell(ctx, c, send, missed(n+6), now); err != nil || told.Admins != 0 {
			t.Fatalf("%+v %v", told, err)
		}
	}
	clear(away)
	if err := Later(ctx, c, send, who, who, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	want("2 messages from your cell that you missed; ", "2 Nachrichten deiner Plattform, die du verpasst hast; ")
}
