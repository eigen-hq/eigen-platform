//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The app marks its volume while a backup runs (its "maintenance mode"):
// a before hook writes the mark, an after hook removes it, and a hook that
// fails but may continue only leaves its result.
const hooksApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-s5-hooks
spec:
  title: Backup hooks test
  version: "1.37"
  source:
    image:
      repository: busybox
      command: ["sh", "-c", "echo ok > /data/index.html && httpd -f -p 8080 -h /data"]
  needs:
    volumes:
      - {name: data, size: 64Mi, mountPath: /data}
  access:
    subdomain: t-s5-hooks
    port: 8080
    auth: {mode: proxy}
  health:
    path: /
    timeoutSeconds: 300
  backup:
    schedule: none
    hooks:
      - {name: quiet, when: before, container: app, command: ["sh", "-c", "echo on > /data/maintenance"]}
      - {name: flaky, when: before, container: app, command: ["sh", "-c", "exit 3"], onError: continue}
      - {name: wake, when: after, container: app, command: ["rm", "-f", "/data/maintenance"]}
`

// One request backs up the apps named, skipping one without data; the
// app's hooks run around its backup and again after a restore, which
// brings the data back as the before hook left it (E-401, E-402).
func TestBackupBatchAndHooks(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app = "t-s5-hooks"
	admin.testApp(t, app, hooksApp, 10*time.Minute)
	inApp := func(script string) string {
		t.Helper()
		return kubectl(t, "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "sh", "-c", script)
	}
	marked := func() string { return inApp("cat /data/maintenance 2>/dev/null || echo none") }

	started := admin.do(t, http.MethodPost, "/v0/backups", map[string]any{"apps": []string{app, "whoami"}}, http.StatusCreated)
	batch := field(started, "batch").(string)
	backups, skipped := field(started, "backups").([]any), field(started, "skipped").([]any)
	if len(backups) != 1 || field(backups[0], "app") != app || len(skipped) != 1 || field(skipped[0], "app") != "whoami" {
		t.Fatalf("batch: %v", started)
	}
	name := field(backups[0], "name").(string)
	waitFor(t, 10*time.Minute, func() error {
		list := admin.do(t, http.MethodGet, "/v0/backups?batch="+batch, nil, http.StatusOK).([]any)
		if len(list) != 1 {
			return fmt.Errorf("batch lists %v", list)
		}
		if p := field(list[0], "phase"); p != "Completed" {
			if p == "Failed" {
				t.Fatalf("backup failed: %v", field(list[0], "message"))
			}
			return fmt.Errorf("backup is %v", p)
		}
		return nil
	})
	var hooks []string
	for _, h := range tc.backupStatus(t, name).Hooks {
		hooks = append(hooks, h.When+" "+h.Name+" "+h.Phase)
	}
	if got := strings.Join(hooks, ", "); got != "before quiet Succeeded, before flaky Failed, after wake Succeeded" {
		t.Errorf("hooks: %s", got)
	}
	if m := marked(); m != "none" {
		t.Errorf("the after hook left the mark: %q", m)
	}

	// The snapshot holds the mark; the restore runs the after hook again.
	admin.restore(t, app, name)
	waitFor(t, 5*time.Minute, func() error {
		var restores cellv1.RestoreList
		if err := tc.kube.List(context.Background(), &restores, client.MatchingLabels{cellv1.LabelApp: app}); err != nil {
			return err
		}
		for _, rs := range restores.Items {
			if rs.Spec.Backup == name && rs.Status.Phase == cellv1.RunCompleted {
				if len(rs.Status.Hooks) != 1 || rs.Status.Hooks[0].Phase != "Succeeded" {
					t.Fatalf("restore hooks: %+v", rs.Status.Hooks)
				}
				return nil
			}
		}
		return fmt.Errorf("no completed restore of %s", name)
	})
	if m := marked(); m != "none" {
		t.Errorf("after the restore the mark stays: %q", m)
	}
}
