package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin ends the cell with what should stay, typed with its own domain;
// what kept the server from it comes back in words, and the cell a host runs
// ends at the host (E-1430).
func TestEndCell(t *testing.T) {
	ctx := context.Background()
	order := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.CellEnd}}
	server := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "server-1", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}}}
	h := newHarness(t, order, server, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}},
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "z-box"}})
	now := time.Now().UTC().Truncate(time.Second)
	h.server.Now = func() time.Time { return now }
	read := func() map[string]string {
		t.Helper()
		if err := h.kube.Get(ctx, client.ObjectKeyFromObject(order), order); err != nil {
			t.Fatal(err)
		}
		return order.Data
	}
	code, body := h.do("GET", "/v0/end", "admin", nil)
	domain, _ := field(body, "domain").(string)
	if code != 200 || domain == "" || nth(field(body, "machines"), 1) != "server-1" || field(body, "ordered") != nil || field(body, "failed") != nil {
		t.Fatalf("the plan: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/end", "viewer", map[string]any{"stays": "data", "domain": domain}); code != 403 {
		t.Errorf("a viewer ends the cell: %d", code)
	}
	for _, in := range []map[string]any{{"stays": "nothing", "domain": "other.example"}, {"stays": "nothing"}, {"stays": "all", "domain": domain}, {"domain": domain}} {
		if code, body := h.do("POST", "/v0/end", "admin", in); code != 400 || read()["mode"] != "" {
			t.Errorf("%v: %d %v %v", in, code, body, order.Data)
		}
	}
	// Their assistant hears first what it means.
	if code, body := h.do("POST", "/v0/operations/endCell", "assistant", map[string]any{"body": map[string]any{"stays": "nothing", "domain": domain}}); code != 409 || read()["mode"] != "" {
		t.Errorf("an assistant without the person's yes: %d %v", code, body)
	}
	// Without a place for backups none would stay: nobody is asked for a yes to it.
	for who, do := range map[string]func() (int, any){
		"admin": func() (int, any) {
			return h.do("POST", "/v0/end", "admin", map[string]any{"stays": "backups", "domain": domain})
		},
		"assistant": func() (int, any) {
			return h.do("POST", "/v0/operations/endCell", "assistant", map[string]any{"body": map[string]any{"stays": "backups", "domain": domain}})
		},
	} {
		if code, body := do(); code != 409 || field(body, "error") != "There are no backups that could stay" || read()["mode"] != "" {
			t.Errorf("backups that do not exist, %s: %d %v %v", who, code, body, order.Data)
		}
	}
	if err := h.kube.Create(ctx, config(cell.BackupTargetStatus, map[string]string{cell.BackupTargetStatusKey: `{"configured":true,"where":"s3.example"}`})); err != nil {
		t.Fatal(err)
	}
	// Nobody has the key to the backups yet, and it would go with the cell
	// (E-1860): their assistant is not asked for a yes to that either.
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, Data: map[string][]byte{"password": []byte("k"), "root": []byte("r")}}); err != nil {
		t.Fatal(err)
	}
	keep := map[string]any{"stays": "backups", "domain": domain}
	if code, body := h.do("POST", "/v0/end", "admin", keep); code != 409 || field(body, "code") != "no-emergency-sheet" || read()["mode"] != "" {
		t.Errorf("the only key to the backups goes unsaid: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/operations/endCell", "assistant", map[string]any{"body": keep}); code != 409 || field(body, "code") != "no-emergency-sheet" {
		t.Errorf("an assistant asks for a yes that does not help: %d %v", code, body)
	}
	keep["withoutSheet"] = true
	if code, body := h.do("POST", "/v0/operations/endCell", "assistant", map[string]any{"body": keep}); code != 409 || !strings.Contains(fmt.Sprint(body), "nobody can ever open them") {
		t.Errorf("the yes to giving up the key does not say so: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "backups", "domain": " " + domain, "withoutSheet": true}); code != 202 || field(field(body, "ordered"), "stays") != "backups" || read()["mode"] != cell.EndPurge {
		t.Fatalf("the order: %d %v %v", code, body, order.Data)
	}
	if code, _ = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "nothing", "domain": domain}); code != 409 || read()["mode"] != cell.EndPurge {
		t.Errorf("a second order beside the first: %d %v", code, order.Data)
	}
	// The server did not take it: the next order is free.
	now = now.Add(time.Hour)
	if _, body = h.do("GET", "/v0/end", "admin", nil); field(body, "ordered") != nil || field(field(body, "failed"), "what") == nil {
		t.Errorf("a late order still runs: %v", body)
	}
	delete(order.Data, "mode")
	order.Data["failed"], order.Data["raw"] = cell.EndStorage, "AccessDenied"
	if err := h.kube.Update(ctx, order); err != nil {
		t.Fatal(err)
	}
	if _, body = h.do("GET", "/v0/end", "admin", nil); field(field(body, "failed"), "raw") != "AccessDenied" || field(field(body, "failed"), "todo") == "" {
		t.Errorf("why it did not end: %v", body)
	}
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile},
		Data: map[string]string{"planName": "Eigen Hosting", "planURL": "https://host.example/plan"}}); err != nil {
		t.Fatal(err)
	}
	if code, body = h.do("POST", "/v0/end", "admin", map[string]any{"stays": "data", "domain": domain}); code != 409 || read()["mode"] != "" {
		t.Errorf("a cell a host runs ends here: %d %v", code, body)
	}
}

// Before a yes each choice says what is lost, what stays and what brings it
// back: only stopping loses nothing, and what brings nothing back says so.
func TestEndingWays(t *testing.T) {
	says := func(ps []endPart) (out []string) {
		for _, p := range ps {
			out = append(out, p.About)
		}
		return out
	}
	full := endingWays(endFacts{apps: 22, people: 1, exports: 3, mail: "example.org", backups: "s3.example", places: []string{"Office NAS"}})
	for i, want := range []struct {
		stays         string
		final         bool
		goes, remains string
	}{
		{"data", false, "apps people mail", "data backups exports copies"},
		{"backups", true, "data since", "backups exports copies rent"},
		{"nothing", true, "apps people mail backups exports copies", "rent"},
	} {
		w := full[i]
		if w.Stays != want.stays || w.Final != want.final || strings.Join(says(w.Goes), " ") != want.goes || strings.Join(says(w.Remains), " ") != want.remains || w.Back == "" {
			t.Errorf("%s: %+v", want.stays, w)
		}
	}
	if got := full[2].Goes[0].Says + ". " + full[2].Goes[1].Says; got != "22 apps, with every file and entry in them. The accounts of 1 person" {
		t.Error(got)
	}
	// What nobody gets at afterwards is offered before: the key to what
	// stays, and a copy of what goes.
	now := time.Now()
	made := metav1.NewTime(now.Add(-48 * time.Hour))
	f := endFacts{backups: "s3.example", now: now, sheet: &cell.EmergencySheet{Current: true}, export: &cellv1.Export{Spec: cellv1.ExportSpec{Folder: "old"}, Status: cellv1.ExportStatus{CompletedAt: &made}}}
	ways := endingWays(f)
	if s := ways[0].Save; len(s) != 1 || s[0].Kind != "sheet" || s[0].Needed {
		t.Errorf("stopped: %+v", s)
	}
	if s := ways[1].Save; len(s) != 1 || s[0].Kind != "sheet" || !s[0].Needed || !s[0].Ready {
		t.Errorf("only the backups: %+v", s)
	}
	if s := ways[2].Save; len(s) != 1 || s[0].Kind != "export" || s[0].Ready || s[0].Folder != "old" {
		t.Errorf("nothing stays, and the export is two days old: %+v", s)
	}

	bare := endingWays(endFacts{})
	if len(bare) != 2 || bare[1].Stays != "nothing" || strings.Join(says(bare[1].Goes), " ") != "apps people" {
		t.Errorf("without backups: %+v", bare)
	}
}
