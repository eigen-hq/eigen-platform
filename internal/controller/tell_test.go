package controller

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// A warning goes out on a channel without a mail server, neither a failed
// channel nor a failed mail keeps it from the other (E-1054), and with nowhere
// to go nothing is marked (E-267).
func TestTell(t *testing.T) {
	hits, failing := 0, false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		if failing {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	// The cell's client reaches no server on this machine.
	defer func(c types.HTTPClient) { notify.HTTPClient = c }(notify.HTTPClient)
	notify.HTTPClient = srv.Client()
	channels := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: notify.Secret},
		Data: map[string][]byte{"hook": []byte("generic+" + srv.URL + "/in?skiptlsverify=yes&template=json")}}
	mail := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings},
		Data: cell.Mail{Host: "smtp.example.org", Port: 587, From: "cell@example.org"}.Data()}
	ctx, now := context.Background(), time.Now()
	news := cell.Letter{Subject: "s", Say: []string{"b"}}
	admins := func(context.Context) ([]cell.Reader, error) { return []cell.Reader{{Address: "ann@example.org"}}, nil }
	mails := 0
	send := func(context.Context, cell.Mail, []string, string, string) error { mails++; return nil }

	rd := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).Build()
	if warned, err := tell(ctx, rd, send, admins, news, now); warned != "" || err != nil {
		t.Errorf("nowhere: %q %v", warned, err)
	}
	rd = fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(channels).Build()
	if warned, err := tell(ctx, rd, send, admins, news, now); warned == "" || warned == nobody || err != nil || hits != 1 || mails != 0 {
		t.Errorf("channel only: %q %v %d", warned, err, hits)
	}
	failing = true
	if warned, err := tell(ctx, rd, send, admins, news, now); warned != notYet || err != nil {
		t.Errorf("channel failed, nothing went out yet: %q %v", warned, err)
	}
	rd = fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(channels, mail).Build()
	if warned, err := tell(ctx, rd, send, admins, news, now); warned == "" || err != nil || mails != 1 {
		t.Errorf("mailed, channel failed: %q %v", warned, err)
	}
	failMail := func(context.Context, cell.Mail, []string, string, string) error { return errors.New("refused") }
	before := hits
	failing = false
	if warned, err := tell(ctx, rd, failMail, admins, news, now); warned == "" || warned == notYet || err != nil || hits != before+1 {
		t.Errorf("a failed mail kept the channel from it: %q %v", warned, err)
	}
	// What failed comes later: the channel's as the first, the mail's as the
	// second, and then nothing is left.
	l := &Later{Client: rd, Send: send, Recipients: admins, Everyone: admins}
	mails = 0
	for i := range 2 {
		if err := l.Pass(ctx, now.Add(time.Duration(i+1)*time.Minute)); err != nil || hits != before+2 || mails != 1 {
			t.Fatalf("later: %v, %d in the channel, %d mails", err, hits-before-1, mails)
		}
	}
}
