package api

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The list price of what the cell's providers have, by the names the cell
// gives them; a server the list does not know is left out.
func TestModelPrices(t *testing.T) {
	h := newHarness(t)
	if code, _ := h.do("GET", "/v0/models/prices", "viewer", nil); code != 403 {
		t.Errorf("a viewer reads the price list: %d", code)
	}
	if err := h.kube.Create(context.Background(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{
		cell.ModelsStatusKey: `{"providers":[{"name":"claude","provider":"anthropic"},{"name":"mine","provider":"openai","baseUrl":"https://models.example.com/v1"},{"name":"eu","provider":"openai","baseUrl":"https://eu.api.openai.com/v1"}]}`}}); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("GET", "/v0/models/prices", "admin", nil)
	if code != 200 || field(body, "commit") == nil || field(body, "prices", "claude", "claude-haiku-4-5", "input") == nil ||
		field(body, "prices", "eu", "text-embedding-3-small", "mode") != "embedding" || field(body, "prices", "mine") != nil {
		t.Errorf("list: %d %v", code, body)
	}
}
