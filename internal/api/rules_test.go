package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Places are set and kept while rules name them; rules are checked before
// they are kept, narrowing ones go in at low risk, and the check names the
// rule that decides (E-545).
func TestReachRules(t *testing.T) {
	offices := []cellv1.Rule{{Name: "offices", Effect: cellv1.RuleAllow, When: []cellv1.Match{{Places: []string{"Office Berlin"}}}}}
	payroll := installed("payroll", "oidc")
	payroll.Spec.Rules = offices
	// A group named once and gone since holds up no other change.
	gone := []cellv1.Rule{{Name: "old team", Effect: cellv1.RuleSignIn, Path: "/team", When: []cellv1.Match{{Groups: []string{"Gone"}}}}}
	books := installed("books", "oidc")
	books.Spec.Rules = gone
	places := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.PlacesConfig}}
	cfg := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.localhost", "address": "203.0.113.200"}}
	h := newHarness(t, installed("wiki", "oidc"), payroll, books, places, cfg)

	if code, body := h.do("PUT", "/v0/places/Office%20Berlin", "admin", map[string]any{"addresses": []string{"203.0.113.0/28"}, "why": "the office's line"}); code != 200 {
		t.Fatalf("place: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/places/Lab", "admin", map[string]any{"addresses": []string{"10.42.1.0/24"}}); code != 400 || field(body, "code") != "place-addresses" {
		t.Errorf("a place in the cell's network: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/places/Lab", "viewer", map[string]any{"addresses": []string{"198.51.100.0/24"}}); code != 403 {
		t.Errorf("a viewer sets a place: %d %v", code, body)
	}
	code, body := h.do("GET", "/v0/places", "agent", nil)
	if code != 200 || !strings.Contains(fmt.Sprint(body), "usedBy:[payroll]") {
		t.Errorf("places: %d %v", code, body)
	}
	if code, body := h.do("DELETE", "/v0/places/Office%20Berlin", "admin", nil); code != 409 || field(body, "code") != "place-in-use" {
		t.Errorf("a place rules name goes: %d %v", code, body)
	}

	code, body = h.do("GET", "/v0/apps/payroll/rules", "auditor", nil)
	if code != 200 || len(anyList(field(body, "lines"))) == 0 || len(anyList(field(body, "places"))) != 1 || field(body, "order") == "" {
		t.Errorf("rules in words: %d %v", code, body)
	}

	// Closing an open app to an office narrows it.
	code, body = h.do("PUT", "/v0/apps/wiki/rules", "admin", map[string]any{"rules": offices})
	if code != 202 || field(body, "risk") != "low" {
		t.Errorf("narrowing rules: %d %v", code, body)
	}
	unknown := []cellv1.Rule{{Name: "lab", Effect: cellv1.RuleAllow, When: []cellv1.Match{{Places: []string{"Lab"}}}}}
	if code, body := h.do("PUT", "/v0/apps/wiki/rules", "admin", map[string]any{"rules": unknown}); code != 409 || field(body, "code") != "rule-place" || field(body, "evidence") != "/v0/apps/wiki/rules" {
		t.Errorf("a place the cell lacks: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/books/rules", "admin", map[string]any{"rules": append(slices.Clone(gone), cellv1.Rule{Name: "limit", Effect: cellv1.RuleLimit, Limit: &cellv1.VisitorLimit{PerMinute: 60}})}); code != 202 {
		t.Errorf("a rule beside one whose group is gone: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/payroll/rules", "admin", map[string]any{"rules": offices}); code != 409 || field(body, "code") != "rule-same" {
		t.Errorf("the same rules: %d %v", code, body)
	}

	// The check names the rule that decides, for rules not yet set too.
	check := func(app string, q map[string]any) any {
		t.Helper()
		code, body := h.do("POST", "/v0/apps/"+app+"/rules/check", "auditor", q)
		if code != 200 {
			t.Fatalf("check %v: %d %v", q, code, body)
		}
		return body
	}
	if b := check("payroll", map[string]any{"from": map[string]any{"address": "8.8.8.8"}, "path": "/salaries"}); field(b, "allow") != false || !strings.Contains(fmt.Sprint(field(b, "why")), `"offices"`) {
		t.Errorf("a stranger: %v", b)
	}
	if b := check("payroll", map[string]any{"from": map[string]any{"address": "203.0.113.5"}}); field(b, "allow") != true || field(b, "tried") != "the app's rules" {
		t.Errorf("the office: %v", b)
	}
	if b := check("wiki", map[string]any{"rules": offices, "from": map[string]any{"address": "8.8.8.8"}}); field(b, "allow") != false || field(b, "tried") != "the rules sent, not set" {
		t.Errorf("rules to try: %v", b)
	}
	if b := check("wiki", map[string]any{"to": map[string]any{"address": "1.1.1.1", "port": 443}}); field(b, "allow") != true {
		t.Errorf("out without rules: %v", b)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/rules/check", "auditor", map[string]any{"from": map[string]any{"country": "FR"}}); code != 200 || field(body, "allow") == nil {
		t.Errorf("a country alone: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/wiki/rules/check", "auditor", map[string]any{"path": "/"}); code != 400 || field(body, "code") != "check-what" {
		t.Errorf("a check of nothing: %d %v", code, body)
	}
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}
