package api

import (
	"encoding/json"
	"net/http"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// getPingAddress says which outside service hears from the cell (E-1054), and
// how the last call went. The address itself is never given out.
func (s *Server) getPingAddress(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	address, err := notify.PingAddress(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	out := notify.Pinged{Host: hostOf(address)}
	if out.Host != "" {
		var cm corev1.ConfigMap
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: health.ConfigMap}, &cm); client.IgnoreNotFound(err) != nil {
			return err
		}
		// The operator notes it with its next check: until then it may speak
		// of the address before.
		var last notify.Pinged
		if json.Unmarshal([]byte(cm.Data[notify.PingState]), &last) == nil && last.Host == out.Host {
			out = last
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// setPingAddress saves it once a first call went through.
func (s *Server) setPingAddress(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	address := strings.TrimSpace(req.URL)
	went, err := notify.Ping(r.Context(), address, s.now())
	if went.Host == "" {
		return errorf(http.StatusBadRequest, "This is no address the cell can call | It starts with https:// and leads to a service on the internet. | Copy the whole ping address from the service again.")
	}
	if err != nil {
		return errorf(http.StatusBadRequest, "The service at %s did not take the call | The cell called the address once before saving it, and nothing good came back. Nothing changed. | Check that you copied the whole address, and that the service is on the internet: the cell calls none in its own network. | raw: %v", went.Host, err)
	}
	if err := s.setSecretKey(r.Context(), notify.PingSecret, notify.PingKey, []byte(address)); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, went)
	return nil
}

func (s *Server) removePingAddress(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.setSecretKey(r.Context(), notify.PingSecret, notify.PingKey, nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
