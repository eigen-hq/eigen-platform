package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Mesh is the people's network (E-56), which sleeps until a device comes
// (E-1468).
type Mesh struct {
	// Host is where devices ask it, URL where the API does.
	Host, URL string
	HTTP      *http.Client
	waiting   atomic.Int32
	noted     atomic.Int64
}

const (
	// meshPatience is how long a device's first question waits for a network
	// that starts. The device asks again by itself.
	meshPatience = 45 * time.Second
	// meshCrowd is how many wait at once: anybody can ask.
	meshCrowd = 20
)

// onMesh reports whether a request is the first question of a device on its
// way into the network, the one path of that host the ingress sends here.
func (s *Server) onMesh(r *http.Request) bool {
	return s.Mesh != nil && onHost(r) == s.Mesh.Host && r.URL.Path == "/key"
}

// serveMesh hands a device the network's key. A network that sleeps wakes for
// it, and the device waits for the answer.
func (s *Server) serveMesh(w http.ResponseWriter, r *http.Request) {
	m := s.Mesh
	away := errorf(http.StatusServiceUnavailable, "The network for your devices is starting | It rests while no device uses it. | Try again in a minute.")
	away.Retry = 10 * time.Second
	if r.Method != http.MethodGet {
		writeError(w, errorf(http.StatusMethodNotAllowed, "This address is for devices | It only answers one that joins the network. | Open the Tailscale app on the device and sign in there."))
		return
	}
	if m.waiting.Add(1) > meshCrowd {
		m.waiting.Add(-1)
		writeError(w, away)
		return
	}
	defer m.waiting.Add(-1)
	ctx, stop := context.WithTimeout(r.Context(), meshPatience)
	defer stop()
	for {
		if res, err := m.key(ctx, r.URL.Query().Get("v")); err == nil {
			defer func() { _ = res.Body.Close() }()
			// Its person signs in next: the network stays for that long.
			if res.StatusCode == http.StatusOK {
				s.keepMesh(ctx)
			}
			w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
			w.WriteHeader(res.StatusCode)
			_, _ = io.Copy(w, io.LimitReader(res.Body, 64<<10))
			return
		}
		s.keepMesh(ctx)
		select {
		case <-ctx.Done():
			writeError(w, away)
			return
		case <-time.After(time.Second):
		}
	}
}

// key asks the network for its key, as the device with capability v does. One
// that does not answer, or whose door says that nobody is in, is an error.
func (m *Mesh) key(ctx context.Context, v string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL+"/key?"+url.Values{"v": {v}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := m.HTTP.Do(req)
	if err == nil && res.StatusCode >= 500 {
		_ = res.Body.Close()
		return nil, errors.New(res.Status)
	}
	return res, err
}

// keepMesh says that a device wants into the network, once a minute at most.
func (s *Server) keepMesh(ctx context.Context) {
	now, last := s.now(), s.Mesh.noted.Load()
	if now.Unix()-last < 60 || !s.Mesh.noted.CompareAndSwap(last, now.Unix()) {
		return
	}
	if err := s.patchConfig(ctx, cell.MeshUse, map[string]string{cell.MeshWanted: now.UTC().Format(time.RFC3339)}); err != nil {
		slog.Warn("nobody hears that a device wants into the network", "error", err.Error())
	}
}
