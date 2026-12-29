package api

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A figure comes alive with the cell's own AI for pictures and films, a few at
// a time, and its assistant pays (E-1720, E-1731).
func TestAFigureByTheCellsAI(t *testing.T) {
	h, _, db := mediaHarness(t)
	h.server.Figures = db
	if err := h.kube.Create(t.Context(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user"}, Spec: cellv1.AppSpec{Owner: "none-user", Assistant: &cellv1.AssistantSettings{}}}); err != nil {
		t.Fatal(err)
	}
	const at = "/v0/me/assistant/figures"
	if code, body := h.do("GET", at, "none", nil); code != 200 || field(body, "canMake") != true {
		t.Fatalf("with an AI: %d %v", code, body)
	}
	if code, body := h.do("POST", at+"?about=a+small+dragon", "none", nil); code != 201 {
		t.Fatalf("from words: %d %v", code, body)
	}
	for range 6 {
		fs, err := db.FiguresInMaking(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range fs {
			if err := h.server.goOnMaking(t.Context(), f); err != nil {
				t.Fatal(err)
			}
		}
		h.server.mediaWork.Wait()
		if err := h.server.keepMade(t.Context()); err != nil {
			t.Fatal(err)
		}
		h.server.mediaWork.Wait()
	}
	_, all := h.do("GET", at, "none", nil)
	fig := nth(field(all, "figures"), 0)
	if field(fig, "state") != "ready" || field(all, "own") != field(fig, "id") {
		t.Fatalf("made: %v", all)
	}
	for _, x := range field(fig, "scenes").([]any) {
		if field(x, "state") != "ready" && field(x, "season") == nil {
			t.Errorf("not made: %v", x)
		}
	}
	b, err := h.server.budget(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m, err := h.server.assistantSpend(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.spent["none-user"]; got < 5*0.6 || got > 5*0.6+3*0.2 {
		t.Errorf("five films and three pictures cost its person %v", got)
	}
}
