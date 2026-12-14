package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An agent offers to restart alone after five yeses in a row, and to ask
// first before updates after two of its own were undone (E-557); an admin
// decides, and only what comes after counts again.
func TestLearning(t *testing.T) {
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	var objs []client.Object
	change := func(name, action string, i int, ap cellv1.Approval, reason string, req cellv1.Requester) {
		at := metav1.NewTime(base.Add(time.Duration(i) * time.Hour))
		if ap.Decision != "" {
			ap.At = &at
		}
		objs = append(objs, &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: action, Reason: reason, Requester: req, Approval: ap,
				Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1"}`)}}})
	}
	agent := cellv1.Requester{Kind: "Agent", Name: "ops"}
	admin := cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}
	yes := cellv1.Approval{Required: true, Decision: "Approved", By: "admin-user"}
	change("r0", "restart", 0, cellv1.Approval{Required: true, Decision: "Rejected", By: "admin-user"}, "", agent)
	for i := 1; i <= 5; i++ {
		change(fmt.Sprintf("r%d", i), "restart", i, yes, "", agent)
	}
	alone := cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyAutonomy}
	change("u1", "update", 10, alone, "", agent)
	change("u2", "update", 11, alone, "", agent)
	change("undo1", "update", 12, cellv1.Approval{Required: true}, "Undo of u1", admin)
	h := newHarness(t, objs...)
	var cur cellv1.Agent
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "ops"}, &cur); err != nil {
		t.Fatal(err)
	}
	cur.Spec.AskFirst = []string{"restart"}
	if err := h.kube.Update(context.Background(), &cur); err != nil {
		t.Fatal(err)
	}
	code, body := h.do("GET", "/v0/learning", "admin", nil)
	offers, _ := body.([]any)
	if code != 200 || len(offers) != 1 || field(offers[0], "offer") != "alone" || field(offers[0], "kind") != "restart" ||
		field(offers[0], "count") != 5.0 || field(offers[0], "changes").([]any)[0] != "r5" {
		t.Fatalf("five yeses: %d %v", code, body)
	}
	// A second undo of its own update.
	if err := h.kube.Create(context.Background(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "undo2", CreationTimestamp: metav1.NewTime(base.Add(13 * time.Hour))},
		Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update", Reason: "Undo of u2", Requester: admin, Approval: cellv1.Approval{Required: true},
			Patch: &apiextensionsv1.JSON{Raw: []byte(`{}`)}}}); err != nil {
		t.Fatal(err)
	}
	if _, body := h.do("GET", "/v0/learning", "admin", nil); len(body.([]any)) != 2 || field(body.([]any)[0], "offer") != "askFirst" || field(body.([]any)[0], "count") != 2.0 ||
		field(body.([]any)[0], "text") != "An admin undid 2 of the updates ops made alone. It could ask first." {
		t.Fatalf("two undos: %v", body)
	}
	// Taking the offer to restart alone; the update offer stays.
	code, body = h.do("POST", "/v0/learning", "admin", map[string]any{"agent": "ops", "kind": "restart", "askFirst": false})
	if code != 200 || len(body.([]any)) != 1 || field(body.([]any)[0], "kind") != "update" {
		t.Fatalf("taken: %d %v", code, body)
	}
	var a cellv1.Agent
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "ops"}, &a); err != nil || len(a.Spec.AskFirst) != 0 || a.Annotations[learnedAnnotation+"restart"] == "" {
		t.Errorf("the agent: %v %+v %v", err, a.Spec.AskFirst, a.Annotations)
	}
	// Keeping updates as they are: the offer waits for new undos.
	if code, body := h.do("POST", "/v0/learning", "admin", map[string]any{"agent": "ops", "kind": "update", "askFirst": false}); code != 200 || len(body.([]any)) != 0 {
		t.Errorf("kept: %d %v", code, body)
	}
	for _, c := range []struct {
		token string
		body  map[string]any
		code  int
	}{
		{"agent", map[string]any{"agent": "ops", "kind": "update", "askFirst": false}, 403},
		{"admin", map[string]any{"agent": "nobody", "kind": "update", "askFirst": true}, 404},
	} {
		if code, _ := h.do("POST", "/v0/learning", c.token, c.body); code != c.code {
			t.Errorf("%s %v: %d", c.token, c.body, code)
		}
	}
}
