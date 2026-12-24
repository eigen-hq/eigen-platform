package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What stands out by rule (E-936): memory that climbs to its limit, not one
// that jumped once or has room for months; an open account nobody uses; and
// what has waited for an admin for more than a week.
func TestNoticed(t *testing.T) {
	now := time.Date(2026, 12, 21, 6, 0, 0, 0, time.UTC)
	const mib = 1 << 20
	// Six days ago, three days ago and now.
	memory := map[string][3]float64{"climbs": {200, 400, 600}, "jumped": {200, 210, 600}, "roomy": {100, 140, 180}, "own": {200, 400, 600}}
	h := newHarness(t)
	h.server.Now = func() time.Time { return now }
	for name := range memory {
		a := installed(name, "oidc")
		if name == "own" {
			a.Spec.Owner = "lea"
		}
		limit := "1Gi"
		if name == "roomy" {
			limit = "8Gi"
		}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + name, Name: name + "-0"}, Status: corev1.PodStatus{Phase: corev1.PodRunning},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: name, Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)}}}}}}
		if err := h.kube.Create(t.Context(), a); err != nil {
			t.Fatal(err)
		}
		if err := h.kube.Create(t.Context(), pod); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at, _ := strconv.ParseInt(r.URL.Query().Get("time"), 10, 64)
		i := 2 - int(now.Unix()-at)/(3*24*3600)
		var out []string
		for name, m := range memory {
			out = append(out, fmt.Sprintf(`{"metric":{"namespace":"app-%s"},"value":[%d,"%.0f"]}`, name, at, m[i]*mib))
		}
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"result":[%s]}}`, strings.Join(out, ","))
	}))
	t.Cleanup(srv.Close)
	h.server.Metrics = srv.URL

	ago := func(days int) *time.Time { v := now.AddDate(0, 0, -days); return &v }
	h.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"here":   {Username: "here", Name: "Hannah Here", Active: true, Joined: *ago(400), LastLogin: ago(3)},
		"gone":   {Username: "gone", Name: "Gero Gone", Active: true, Joined: *ago(400), LastLogin: ago(120)},
		"never":  {Username: "never", Active: true, Joined: *ago(100)},
		"new":    {Username: "new", Active: true, Joined: *ago(5)},
		"locked": {Username: "locked", Joined: *ago(400)},
		"script": {Username: "script", Machine: true, Active: true, Joined: *ago(400)},
	}

	for name, days := range map[string]int{"old": 9, "fresh": 2} {
		if err := h.kube.Create(t.Context(), &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: metav1.NewTime(*ago(days))},
			Spec:   cellv1.ChangeRequestSpec{App: "roomy", Action: "restart", Reason: "It hangs.", Requester: cellv1.Requester{Kind: "Agent", Name: "ops"}, Approval: cellv1.Approval{Required: true}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}}); err != nil {
			t.Fatal(err)
		}
	}

	if code, _ := h.do("GET", "/v0/rounds/noticed", "viewer", nil); code != 403 {
		t.Errorf("a viewer: %d", code)
	}
	code, body := h.do("GET", "/v0/rounds/noticed", "admin", nil)
	var got []noticed
	decode(t, body, &got)
	says := []string{}
	for _, n := range got {
		says = append(says, n.Kind+" "+n.App+n.Person)
	}
	if code != 200 || strings.Join(says, ", ") != "memory climbs, account gone, account never, waiting roomy" {
		t.Fatalf("%d %v", code, says)
	}
	if want := "Notes needs more memory every day: 200 MB six days ago, 600 MB now. At this pace it reaches its limit of 1 GB around 27 December, and then it is stopped and starts anew."; got[0].Says != want || !got[0].By.After(now) {
		t.Errorf("memory: %+v", got[0])
	}
	if want := "Gero Gone has not signed in since 23 August 2026, and the account is open. If they left, lock it."; got[1].Says != want {
		t.Errorf("account: %s", got[1].Says)
	}
	if want := "never never signed in since the account was made on 12 September 2026, and the account is open. If they left, lock it."; got[2].Says != want {
		t.Errorf("an account never used: %s", got[2].Says)
	}
	if !strings.HasSuffix(got[3].Says, "has waited for an admin for 9 days.") || got[3].Open == nil {
		t.Errorf("what waits: %+v", got[3])
	}
	// Without the measurements the rest is still told.
	srv.Close()
	if code, body = h.do("GET", "/v0/rounds/noticed", "admin", nil); code != 200 || field(nth(body, 0), "kind") != "unread" || len(body.([]any)) != 4 {
		t.Errorf("without measurements: %d %v", code, body)
	}
}
