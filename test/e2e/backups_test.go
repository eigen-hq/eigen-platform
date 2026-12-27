//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
	const app, dataless = "t-s5-hooks", "t-s5-dataless"
	admin.testApp(t, app, hooksApp, 10*time.Minute)
	admin.removed(t, dataless)
	t.Cleanup(func() { admin.removed(t, dataless) })
	admin.installedAs(t, dataless, refApp(t, "whoami", map[string]any{"name": dataless, "subdomain": dataless}), 10*time.Minute)
	inApp := func(script string) string {
		t.Helper()
		return kubectl(t, "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "sh", "-c", script)
	}
	marked := func() string { return inApp("cat /data/maintenance 2>/dev/null || echo none") }

	started := admin.do(t, http.MethodPost, "/v0/backups", map[string]any{"apps": []string{app, dataless}}, http.StatusCreated)
	batch := field(started, "batch").(string)
	backups, skipped := field(started, "backups").([]any), field(started, "skipped").([]any)
	if len(backups) != 1 || field(backups[0], "app") != app || len(skipped) != 1 || field(skipped[0], "app") != dataless {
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
	// wake runs with the backup, or right after it had the app just been away (E-1444).
	waitFor(t, 2*time.Minute, func() error {
		var hooks []string
		for _, h := range tc.backupStatus(t, name).Hooks {
			hooks = append(hooks, h.When+" "+h.Name+" "+h.Phase)
		}
		if got := strings.Join(hooks, ", "); got != "before quiet Succeeded, before flaky Failed, after wake Succeeded" {
			return fmt.Errorf("hooks: %s", got)
		}
		return nil
	})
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

// An app with a volume and a PostgreSQL database, for keeping backups.
const keepApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-s5-kept
spec:
  title: Kept backups test
  version: "1.37"
  source:
    image:
      repository: busybox
      command: ["sh", "-c", "echo ok > /data/index.html && httpd -f -p 8080 -h /data"]
  needs:
    volumes:
      - {name: data, size: 64Mi, mountPath: /data}
    database: {engine: postgres}
  access:
    subdomain: t-s5-kept
    port: 8080
    auth: {mode: proxy}
  health:
    path: /
    timeoutSeconds: 300
  backup:
    schedule: none
`

// barmanKeep asks barman, as the operator reaches the archive, how base
// backup d of the app is kept: "standalone" or "nokeep".
func barmanKeep(t *testing.T, tc *testCell, app string, d *cellv1.DatabaseBackup) string {
	t.Helper()
	ctx := context.Background()
	image := kubectl(t, "-n", "cell-system", "get", "deploy", "cell-operator", "-o",
		`jsonpath={.spec.template.spec.containers[*].env[?(@.name=="BARMAN_IMAGE")].value}`)
	secret := func(env, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: "backup-s3"}, Key: key}}}
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("t-s5-status-%d", time.Now().UnixNano()), Namespace: "app-" + app},
		Spec: batchv1.JobSpec{BackoffLimit: new(int32), Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{cellv1.LabelApp: app, "app.kubernetes.io/name": app,
				"app.kubernetes.io/managed-by": "cell-operator", "app.kubernetes.io/component": "cell-backup"}},
			Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{
				Name: "barman", Image: image, Command: []string{"/venv/bin/barman-cloud-backup-keep"},
				Args: []string{"--status", "--cloud-provider", "aws-s3", "--endpoint-url", "http://backup-gateway.cell-system.svc:8080",
					"s3://postgres", d.ServerName, d.BackupID},
				Env: []corev1.EnvVar{secret("AWS_ACCESS_KEY_ID", "CRYPT_ACCESS_KEY_ID"), secret("AWS_SECRET_ACCESS_KEY", "CRYPT_ACCESS_SECRET_KEY"),
					secret("AWS_DEFAULT_REGION", "REGION")},
			}}}}}}
	if err := tc.kube.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = tc.kube.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground))
	}()
	waitFor(t, 5*time.Minute, func() error {
		if err := tc.kube.Get(ctx, client.ObjectKeyFromObject(job), job); err != nil {
			return err
		}
		if job.Status.Succeeded == 0 && job.Status.Failed == 0 {
			return fmt.Errorf("barman's status job runs")
		}
		return nil
	})
	return kubectl(t, "-n", job.Namespace, "logs", "job/"+job.Name)
}

// A kept backup is marked in the target: on the app's list, which the
// next backup reads, and by barman. A cell that lost the record finds it
// again with its next backup, as kept, with its own time. A release takes
// the marks back (E-403).
func TestKeepBackup(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app = "t-s5-kept"
	admin.testApp(t, app, keepApp, 15*time.Minute)
	ctx := context.Background()
	backUp := func() string {
		t.Helper()
		name := field(admin.do(t, http.MethodPost, "/v0/apps/"+app+"/backups", map[string]any{}, http.StatusCreated), "name").(string)
		waitFor(t, 10*time.Minute, func() error {
			switch st := tc.backupStatus(t, name); st.Phase {
			case cellv1.RunCompleted:
				return nil
			case cellv1.RunFailed:
				t.Fatalf("backup %s failed: %s", name, st.Message)
			}
			return fmt.Errorf("backup %s runs", name)
		})
		return name
	}
	view := func(name string) any {
		t.Helper()
		for _, b := range admin.do(t, http.MethodGet, "/v0/apps/"+app+"/backups", nil, http.StatusOK).([]any) {
			if field(b, "name") == name {
				return b
			}
		}
		return nil
	}

	kept := backUp()
	admin.do(t, http.MethodPut, "/v0/backups/"+kept+"/keep", nil, http.StatusOK)
	waitFor(t, 10*time.Minute, func() error {
		if v := view(kept); field(v, "kept") != true {
			return fmt.Errorf("not kept in the target yet: %v", v)
		}
		return nil
	})
	started, done, db := tc.backupStatus(t, kept).StartedAt, tc.backupStatus(t, kept).CompletedAt, tc.backupStatus(t, kept).Database
	if db == nil {
		t.Fatal("the backup has no database part")
	}
	if s := barmanKeep(t, tc, app, db); !strings.Contains(s, "standalone") {
		t.Errorf("barman: %q", s)
	}
	backUp() // reads the list

	// The record goes, as with a cell that lost it; the next backup
	// finds the backup on the list in the target.
	kubectl(t, "delete", "backups.cell.internal", kept, "--wait=true")
	backUp()
	waitFor(t, 10*time.Minute, func() error {
		var b cellv1.Backup
		if err := tc.kube.Get(ctx, client.ObjectKey{Name: kept}, &b); err != nil {
			return err
		}
		// Its time is its snapshot's, taken while the backup ran.
		at := b.Status.CompletedAt
		if !b.Spec.Keep || at == nil || at.Before(started) || done.Before(at) || !b.Kept() {
			return fmt.Errorf("adopted: %+v %+v", b.Spec, b.Status)
		}
		return nil
	})

	admin.do(t, http.MethodDelete, "/v0/backups/"+kept+"/keep", nil, http.StatusOK)
	waitFor(t, 10*time.Minute, func() error {
		if st := tc.backupStatus(t, kept); st.KeptVolumes || st.KeptDatabase {
			return fmt.Errorf("still marked: %+v", st)
		}
		return nil
	})
	if s := barmanKeep(t, tc, app, db); !strings.Contains(s, "nokeep") {
		t.Errorf("barman after the release: %q", s)
	}
}
