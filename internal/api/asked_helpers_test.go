package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// doRaw calls the API past the harness's own checks of the contract, as an
// attacker's client does.
func (h *harness) doRaw(method, path, token string, raw []byte) (int, any) {
	h.t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, method, h.srv.URL+path, bytes.NewReader(raw))
	if err != nil {
		h.t.Fatal(err)
	}
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if strings.HasPrefix(token, "agent") {
		req.Header.Set(TaskHeader, h.agentTask)
		req.Header.Set(AttemptHeader, h.attempt)
		if h.asked != "" {
			req.Header.Set(AskedForHeader, url.QueryEscape(h.asked))
		}
	}
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	var out any
	if json.Unmarshal(data, &out) != nil {
		out = string(data)
	}
	return resp.StatusCode, out
}

// ask makes words what the admin wrote and what the agent quotes.
func (h *harness) ask(words string) {
	h.t.Helper()
	var talk cellv1.Task
	if err := h.kube.Get(h.t.Context(), client.ObjectKey{Name: "talk"}, &talk); err != nil {
		h.t.Fatal(err)
	}
	talk.Spec.Input = words
	if err := h.kube.Update(h.t.Context(), &talk); err != nil {
		h.t.Fatal(err)
	}
	h.asked = words
}

// settings adds the empty settings every cell has from its first day.
func (h *harness) settings(names ...string) {
	h.t.Helper()
	for _, name := range names {
		if err := h.kube.Create(h.t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}}); err != nil {
			h.t.Fatal(err)
		}
	}
}
