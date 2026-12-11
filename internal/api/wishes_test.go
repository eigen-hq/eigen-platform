package api

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Only the owner says what their app may reach, once per ask, and an agent
// never does (E-491).
func TestAllowDeploy(t *testing.T) {
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "d1"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "image", URL: "ghcr.io/o/feeds:1"}, Requester: cellv1.Requester{Kind: "Human", Name: "admin-user"}, Start: &cellv1.DeployStart{At: metav1.Now(), By: "admin-user", Name: "feeds", Mode: "personal", Owner: "admin-user"}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployWaitingForYou, Asks: []cellv1.Wish{{Key: "internet", Text: "the internet"}, {Key: "outbound:993/TCP", Text: "the mailbox"}}}}
	other := d.DeepCopy()
	other.Name, other.Spec.Start.Owner = "d2", "ada"
	h := newHarness(t, d, other)
	for _, c := range []struct {
		deploy, who string
		body        map[string]any
		want        int
	}{
		{"d2", "admin", map[string]any{"allow": []string{"internet", "outbound:993/TCP"}}, 403},
		{"d1", "viewer", map[string]any{"allow": []string{"internet", "outbound:993/TCP"}}, 403},
		{"d1", "admin", map[string]any{"allow": []string{"internet"}}, 400},
		{"d1", "admin", map[string]any{"allow": []string{"internet", "outbound:25/TCP"}}, 400},
		{"d1", "admin", map[string]any{"allow": []string{"internet"}, "refuse": []string{"outbound:993/TCP"}}, 200},
	} {
		if code, body := h.do("POST", "/v0/deploys/"+c.deploy+"/allow", c.who, c.body); code != c.want {
			t.Errorf("%s as %s %v: %d %v", c.deploy, c.who, c.body, code, body)
		}
	}
	var got cellv1.Deploy
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: "d1"}, &got); err != nil {
		t.Fatal(err)
	}
	if st := got.Spec.Answers; len(st.Allowed) != 1 || st.Allowed[0] != "internet" || len(st.Refused) != 1 {
		t.Errorf("recorded %v, refused %v", st.Allowed, st.Refused)
	}
}
