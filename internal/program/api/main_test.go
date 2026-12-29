package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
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

// The passes and the API start before the database and the identity: an
// identity that does not answer holds up no revocation (E-215), and people
// hear that the sign-in is away. The API is ready once it knows how the
// identity is: one that is away does not keep the console from people (E-1056).
func TestServeBeforeIdentity(t *testing.T) {
	release := make(chan struct{})
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer identity.Close()
	away := sync.OnceFunc(func() { close(release) })
	defer away()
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
	go func() { done <- serve(ctx, slog.New(slog.DiscardHandler), &rest.Config{}, kube, nil, ln, &door{}) }()
	select {
	case <-read:
	case err := <-done:
		t.Fatalf("the API ended: %v", err)
	case <-time.After(5 * time.Second):
		t.Error("no pass while the identity does not answer")
	}
	hc := &http.Client{Timeout: 5 * time.Second}
	get := func(path string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer somebody")
		resp, err := hc.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	answers := func(path string, want int, says string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			code, body := get(path)
			if code == want && strings.Contains(body, says) {
				return
			} else if time.Now().After(end) {
				t.Fatalf("%s: %d %s, want %d %s", path, code, body, want, says)
			}
		}
	}
	answers("/openapi.yaml", 200, "")
	answers("/healthz", 200, "")
	answers("/readyz", 503, "")
	away()
	answers("/readyz", 200, "")
	answers("/v0/apps", 503, `"sign-in-away"`)
	cancel()
	if err := <-done; err != nil {
		t.Errorf("the API ended with %v, want it stopped", err)
	}
}

// What runs when the API is to stop gets its answer, and nothing new is taken
// (E-1242).
func TestWhatRunsFinishes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	began, finish := make(chan struct{}), make(chan struct{})
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(began)
		<-finish
		_, _ = io.WriteString(w, "all of it")
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ended := endsWith(ctx, srv)
	go func() { _ = srv.Serve(ln) }()
	got := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			got <- err.Error()
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		got <- string(body)
	}()
	<-began
	cancel()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			break
		}
		_ = c.Close()
		if time.Now().After(end) {
			t.Fatal("it still takes new requests")
		}
	}
	select {
	case <-ended:
		t.Fatal("over while a request runs")
	default:
	}
	close(finish)
	if s := <-got; s != "all of it" {
		t.Errorf("the request that ran got %q", s)
	}
	<-ended
}

// A setup the identity fails while it still tells its metadata is this
// release's fault, not an outage: this API stays unready and replaces none
// that works (E-1056).
func TestIdentityAway(t *testing.T) {
	status := http.StatusOK
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "{}")
	}))
	defer identity.Close()
	s := &setup{identity: &keycloak.Client{BaseURL: identity.URL, HTTP: identity.Client()}}
	failed := &keycloak.Error{Status: http.StatusInternalServerError}
	if s.away(t.Context(), failed) {
		t.Error("away, though the identity tells its metadata")
	}
	if status = http.StatusServiceUnavailable; !s.away(t.Context(), failed) || s.away(t.Context(), errors.New("refused")) {
		t.Error("an identity that is away is not known from one that refuses")
	}
}
