package health

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Only an app whose serious holes an update waiting for a person would fix
// is a finding; an old database is one too, a new cell's missing one only
// after its grace.
func TestCheckVulns(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = cellv1.AddToScheme(scheme)
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	urgent := &cellv1.VulnCheck{Counts: cellv1.VulnCounts{High: 5}, Fixable: cellv1.VulnCounts{High: 2}, Update: "1.36.1"}
	app := func(name string, auto bool, v *cellv1.VulnCheck) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{AutoUpdate: auto}, Status: cellv1.AppStatus{Vulnerabilities: v}}
	}
	noUpdate := urgent.DeepCopy()
	noUpdate.Update = ""
	apps := []*cellv1.App{app("vault", false, urgent), app("cloud", true, urgent), app("memos", false, noUpdate), app("new", false, nil)}
	for name, c := range map[string]struct {
		st     cell.VulnState
		db     bool
		grace  bool
		detail string
	}{
		"fresh":      {cell.VulnState{Database: now.Add(-20 * time.Hour), Tried: now.Add(-6 * time.Hour)}, false, false, ""},
		"stale":      {cell.VulnState{Database: now.Add(-100 * time.Hour), Tried: now.Add(-time.Hour), Error: "no route"}, true, false, "no route"},
		"never made": {cell.VulnState{Tried: now.Add(-time.Hour), Error: "no route"}, true, true, "no copy"},
		"new cell":   {cell.VulnState{}, false, false, ""},
	} {
		raw, _ := json.Marshal(c.st)
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.VulnStatus}, Data: map[string]string{cell.VulnStatusKey: string(raw)}}
		b := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cm)
		for _, a := range apps {
			b = b.WithObjects(a.DeepCopy())
		}
		rs := checkVulns(context.Background(), b.Build(), now)
		db := byID(rs, "vuln-db")
		if (db.Severity != "missing") != c.db || (db.Grace > 0) != c.grace || !strings.Contains(db.Detail, c.detail) {
			t.Errorf("%s: database %+v", name, db)
		}
		var ids []string
		for _, r := range rs {
			if strings.HasPrefix(r.ID, "vulns/") {
				ids = append(ids, r.ID)
			}
		}
		if len(ids) != 1 || ids[0] != "vulns/vault" || !strings.Contains(byID(rs, "vulns/vault").Detail, "2 known vulnerabilities, critical or high, have a fix") {
			t.Errorf("%s: apps %v %+v", name, ids, byID(rs, "vulns/vault"))
		}
	}
}
