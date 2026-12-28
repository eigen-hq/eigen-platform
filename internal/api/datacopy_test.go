package api

import (
	"encoding/json"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The owner of an own app asks for a copy of a company database; the change
// waits for an admin and names whose app gets which data (E-493).
func TestAskDataCopy(t *testing.T) {
	online := true
	own := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tool"}, Spec: cellv1.AppSpec{Owner: "viewer-user", Needs: cellv1.Needs{Internet: &online, Models: []cellv1.AppModel{{Name: "default"}}}}}
	shop := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Spec: cellv1.AppSpec{Title: "Shop", Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	plain := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "files"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data"}}}}}
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "shop-b1"}, Spec: cellv1.BackupSpec{App: "shop"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, Database: &cellv1.DatabaseBackup{ServerName: "s1", BackupID: "x"}}}
	h := newHarness(t, own, shop, plain, b)
	code, body := h.do("GET", "/v0/apps/tool/data-copy", "viewer", nil)
	if list, _ := body.([]any); code != 200 || len(list) != 1 || field(list[0], "app") != "shop" || field(list[0], "backup") != "shop-b1" {
		t.Fatalf("sources: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/apps/tool/data-copy", "admin", map[string]any{"from": "shop"}); code != 403 {
		t.Errorf("someone else asked: %d", code)
	}
	if code, _ := h.do("POST", "/v0/apps/tool/data-copy", "viewer", map[string]any{"from": "files"}); code != 400 {
		t.Errorf("an app without a database: %d", code)
	}
	code, body = h.do("POST", "/v0/apps/tool/data-copy", "viewer", map[string]any{"from": "shop"})
	if code != 202 {
		t.Fatalf("ask: %d %v", code, body)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
		t.Fatal(err)
	}
	var patch cellv1.AppSpec
	if err := json.Unmarshal(cr.Spec.Patch.Raw, &patch); err != nil {
		t.Fatal(err)
	}
	if cr.Spec.Approval.Decision != "" || patch.Needs.Database.CopyOf == nil || patch.Needs.Database.CopyOf.Backup != "shop-b1" ||
		patch.Needs.Internet == nil || *patch.Needs.Internet || !strings.Contains(cr.Spec.Reason, "The internet closes for it") || !strings.Contains(cr.Spec.Reason, "It uses the AI models, which then read the copy too.") || !strings.Contains(cr.Spec.Reason, "the own app of viewer-user") || cr.Spec.ForAdmin(own) == "" {
		t.Errorf("change %+v %s %q", cr.Spec.Approval, cr.Spec.Patch.Raw, cr.Spec.Reason)
	}
}
