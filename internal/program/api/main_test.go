package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	cellapi "github.com/eigen-hq/eigen-platform/internal/api"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// A mail server setup that does not answer holds up no revocation (E-215).
func TestKeepMailDrainsDuringSetup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var drains atomic.Int32
	setup := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	drain := func(context.Context) error {
		drains.Add(1)
		return nil
	}
	go keepMail(ctx, slog.New(slog.DiscardHandler), setup, drain, nil, 10*time.Millisecond)
	for end := time.Now().Add(5 * time.Second); drains.Load() < 3; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("passes during a setup that does not answer: %d", drains.Load())
		}
	}
}

// A mail server the operator starts is set up at once, not with the next look
// (E-1122), and looked at often while it starts.
func TestKeepMailWakes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	own := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail}, Data: map[string]string{cell.OwnMailAsleep: "1"}}
	kube := fake.NewClientBuilder().WithObjects(own).Build()
	s := &setup{log: slog.New(slog.DiscardHandler), platform: &cellapi.Server{Kube: kube}}
	looks := make(chan int, 10)
	var n int
	look := func(ctx context.Context) error {
		n++
		looks <- n
		switch n {
		case 1:
			return stalwart.ErrAsleep
		case 2:
			return fmt.Errorf("%w: connection refused", stalwart.ErrDown)
		}
		return nil
	}
	woke := s.mailWakes(ctx)
	go keepMail(ctx, s.log, look, func(context.Context) error { return nil }, woke, 15*time.Second)
	if got := <-looks; got != 1 {
		t.Fatalf("look %d", got)
	}
	// Other changes of the note, and a second one asleep, are no wake.
	for _, data := range []string{`{"data":{"wantedAt":"now"}}`, `{"data":{"asleep":null}}`} {
		time.Sleep(50 * time.Millisecond)
		select {
		case <-looks:
			t.Fatal("looked at a server that sleeps")
		default:
		}
		if err := kube.Patch(ctx, own.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(data))); err != nil {
			t.Fatal(err)
		}
	}
	for want := 2; want <= 3; want++ {
		select {
		case got := <-looks:
			if got != want {
				t.Fatalf("look %d, want %d", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no look %d after the server woke", want)
		}
	}
}

// The passes and the liveness start before the database and the identity: an
// identity that does not answer holds up no revocation (E-215), and the
// kubelet sees the API alive but not ready.
func TestServeBeforeIdentity(t *testing.T) {
	release := make(chan struct{})
	identity := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer identity.Close()
	defer close(release)
	mail := httptest.NewServer(http.NotFoundHandler())
	defer mail.Close()
	for k, v := range map[string]string{"CELL_PLATFORM_SECRET": "t", "KEYCLOAK_URL": identity.URL, "CELL_DOMAIN": "example.test",
		"CELL_DB_URI": "postgres://cell@127.0.0.1:1/cell", "MAIL_ADMIN_PASSWORD": "pw", "MAIL_URL": mail.URL,
		"CONSOLE_DIR": "", "CELL_JOIN_SERVER": "", "MESH_CLIENT_SECRET": ""} {
		t.Setenv(k, v)
	}
	read := make(chan struct{}, 1)
	kube := interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if key.Name == cell.MailRevoke {
				select {
				case read <- struct{}{}:
				default:
				}
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, slog.New(slog.DiscardHandler), &rest.Config{}, kube, nil, ln) }()
	select {
	case <-read:
	case err := <-done:
		t.Fatalf("the API ended: %v", err)
	case <-time.After(5 * time.Second):
		t.Error("no pass while the identity does not answer")
	}
	hc := &http.Client{Timeout: 5 * time.Second}
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 503, "/v0/apps": 503} {
		resp, err := hc.Get("http://" + ln.Addr().String() + path)
		if err != nil {
			t.Errorf("%s while the identity does not answer: %v", path, err)
			continue
		}
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
		if resp.StatusCode != want {
			t.Errorf("%s while the identity does not answer: %d, want %d", path, resp.StatusCode, want)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("the API ended with %v, want it stopped", err)
	}
}
