package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The API finds the key of an assistant's program in the one secret it may
// read there, and finds the new one after a restore brought another (E-1603).
func TestAssistantKey(t *testing.T) {
	ctx := context.Background()
	r := &AppReconciler{Client: fakeClient()}
	p := &installPass{AppReconciler: r, app: &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada"}}, ns: "app-assistant-ada"}
	if err := p.assistantKey(ctx); err != nil {
		t.Fatalf("without a key: %v", err)
	}
	made := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: p.ns, Name: "secret-api"}, Data: map[string][]byte{"password": []byte("one")}}
	if err := r.Create(ctx, made); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"one", "one", "two"} {
		made.Data["password"] = []byte(key)
		if err := r.Update(ctx, made); err != nil {
			t.Fatal(err)
		}
		if err := p.assistantKey(ctx); err != nil {
			t.Fatal(err)
		}
		var kept corev1.Secret
		if err := r.Get(ctx, client.ObjectKey{Namespace: p.ns, Name: cell.AssistantKeySecret}, &kept); err != nil || string(kept.Data[cell.AssistantKey]) != key {
			t.Errorf("kept %q, want %q (%v)", kept.Data[cell.AssistantKey], key, err)
		}
	}
}
