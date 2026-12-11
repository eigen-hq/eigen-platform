package controller

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Each provider is asked for its models when it is set or moved and then
// once a day; one that fails is asked again soon, and one that is gone
// leaves nothing (E-483).
func TestOffered(t *testing.T) {
	ctx := context.Background()
	settings := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, Data: map[string][]byte{
		"order": []byte("claude mistral open"), "claude.provider": []byte("anthropic"), "claude.apiKey": []byte("k"),
		"mistral.provider": []byte("openai"), "mistral.baseUrl": []byte("https://one.example/v1"), "mistral.model": []byte("large"), "open.provider": []byte("cell")}}
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(settings).Build()
	var asked []string
	down := true
	r := &OfferedReconciler{Client: c, List: func(_ context.Context, p cell.ModelProvider) ([]cell.OfferedModel, error) {
		asked = append(asked, p.Name+" "+p.Address())
		if p.Name == "mistral" && down {
			return nil, errors.New("one.example answered 500")
		}
		return []cell.OfferedModel{{Name: p.Name + "-model"}}, nil
	}}
	run := func(want string, again time.Duration) map[string]cell.Offered {
		t.Helper()
		asked = nil
		res, err := r.Reconcile(ctx, ctrl.Request{})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(asked, ", "); got != want || res.RequeueAfter > again || res.RequeueAfter < again-time.Minute {
			t.Errorf("asked %q, again in %s; want %q, %s", got, res.RequeueAfter, want, again)
		}
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.ModelsOffered), &cm); err != nil {
			t.Fatal(err)
		}
		out := map[string]cell.Offered{}
		for name, raw := range cm.Data {
			var o cell.Offered
			if err := json.Unmarshal([]byte(raw), &o); err != nil {
				t.Fatal(err)
			}
			out[name] = o
		}
		return out
	}
	told := run("claude https://api.anthropic.com, mistral https://one.example/v1", offeredAgain)
	if len(told) != 2 || told["claude"].Models[0].Name != "claude-model" || told["mistral"].Problem != "one.example answered 500" {
		t.Errorf("told: %+v", told)
	}
	down = false
	if told = run("mistral https://one.example/v1", offeredFor); told["mistral"].Problem != "" || len(told["mistral"].Models) != 1 {
		t.Errorf("told once it answers: %+v", told)
	}
	run("", offeredFor)
	settings.Data["order"], settings.Data["mistral.baseUrl"] = []byte("mistral"), []byte("https://two.example/v1")
	if err := c.Update(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if told = run("mistral https://two.example/v1", offeredFor); len(told) != 1 {
		t.Errorf("told of one that is gone: %+v", told)
	}
}
