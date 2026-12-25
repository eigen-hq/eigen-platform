package notify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A cell that is gone tells nobody (E-1054). A service outside it does, such as
// healthchecks.io, Better Stack or an Uptime Kuma on another machine: it expects
// a call every few minutes and warns once none comes. All of them take a plain
// GET of an address of their own.

const (
	// PingSecret holds that address under PingKey: whoever knows it can make
	// a dead cell look alive.
	PingSecret = "cell-ping"
	PingKey    = "url"
	// PingState is the key in health.ConfigMap with how the last call went.
	PingState = "ping.json"
)

// Pinged is how the last call went.
type Pinged struct {
	Host string    `json:"host,omitempty"`
	At   time.Time `json:"at,omitzero"`
	// Error is why the service did not take it, "" when it did.
	Error string `json:"error,omitempty"`
}

// PingAddress is the address an admin set, "" for none.
func PingAddress(ctx context.Context, rd client.Reader) (string, error) {
	var s corev1.Secret
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: PingSecret}, &s)
	return string(s.Data[PingKey]), client.IgnoreNotFound(err)
}

// Ping calls address once, through HTTPClient, and sends nothing with it.
func Ping(ctx context.Context, address string, now time.Time) (Pinged, error) {
	out := Pinged{At: now.UTC()}
	err := func() error {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
			return errors.New("it is no web address")
		}
		out.Host = u.Hostname()
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return errors.New("it is no web address")
		}
		req.Header.Set("User-Agent", "cell")
		res, err := HTTPClient.Do(req)
		if e := (*url.Error)(nil); errors.As(err, &e) {
			return e.Err // never the address
		}
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		_ = res.Body.Close()
		if res.StatusCode >= 300 {
			return fmt.Errorf("it answered %s", strings.TrimSpace(res.Status))
		}
		return nil
	}()
	if err != nil {
		out.Error = err.Error()
	}
	return out, err
}
