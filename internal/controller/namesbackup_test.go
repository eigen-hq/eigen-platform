package controller

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The zone is copied each day, an hour after a failed copy, and once the
// DNS server started after the last copy, so a lost zone comes back soon
// (E-443).
func TestNamesBackupDue(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret},
		Data: map[string][]byte{"rclone.conf": []byte("[target]\ntype = s3"), "password": []byte("pw"), "gatewayKey": []byte("gk")}}
	server := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.NamesDNS}}
	pod := func(started time.Duration) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "dns",
			Labels: map[string]string{"app.kubernetes.io/name": cell.NamesDNS}},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, StartTime: &metav1.Time{Time: now.Add(-started)}}}
	}
	job := func(age time.Duration, ok bool) *batchv1.Job {
		j := namesBackupJob("knot", "restic", now.Add(-age), 30, 7)
		j.CreationTimestamp = metav1.NewTime(now.Add(-age))
		end := batchv1.JobFailed
		if ok {
			j.Status.Succeeded, end = 1, batchv1.JobComplete
		} else {
			j.Status.Failed = 1
		}
		j.Status.Conditions = []batchv1.JobCondition{{Type: end, Status: corev1.ConditionTrue}}
		return j
	}
	started := func(objs ...client.Object) bool {
		c := fake.NewClientBuilder().WithObjects(objs...).Build()
		if err := (&NamesBackup{Client: c, KnotImage: "knot", ResticImage: "restic", Now: func() time.Time { return now }}).Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		var jobs batchv1.JobList
		if err := c.List(context.Background(), &jobs, client.MatchingLabels{"app.kubernetes.io/name": cell.NamesBackupJob}); err != nil {
			t.Fatal(err)
		}
		for _, j := range jobs.Items {
			if j.Name == namesBackupJobName(now) {
				return true
			}
		}
		return false
	}
	if started(server, pod(48*time.Hour)) {
		t.Error("a copy without a backup target")
	}
	if !started(target, server, pod(48*time.Hour)) {
		t.Error("no first copy")
	}
	if started(target, server, pod(48*time.Hour), job(2*time.Hour, true)) {
		t.Error("a second copy the same day")
	}
	if !started(target, server, pod(48*time.Hour), job(30*time.Hour, true)) {
		t.Error("no copy the next day")
	}
	if !started(target, server, pod(48*time.Hour), job(2*time.Hour, false)) {
		t.Error("no new try an hour after a failed copy")
	}
	if !started(target, server, pod(time.Hour), job(2*time.Hour, true)) {
		t.Error("no copy after the DNS server started anew")
	}
	// A first pod that failed leaves its retry running: no second copy
	// beside it, also once the DNS server it waited for is back.
	retry := job(2*time.Hour, false)
	retry.Status.Conditions, retry.Status.Active = nil, 1
	if started(target, server, pod(time.Hour), retry) {
		t.Error("a second copy beside a retry")
	}
	if started(target, pod(48*time.Hour)) {
		t.Error("a copy in a cell without the naming service")
	}
}

// The cells the zone lost come from the newest copy, also when others told
// their address before the load (E-449); else the zone is copied.
func TestNamesUploadScript(t *testing.T) {
	const soa = "cells.test. 3600 IN SOA ns1.cells.test. x. 1 2 3 4 5\nns1.cells.test. 300 IN A 192.0.2.1\n"
	a := "*.a-aaaaaa.cells.test. 300 IN A 192.0.2.7\nwiki.a-aaaaaa.cells.test. 300 IN AAAA 2001:db8::7\n"
	b := "b-bbbbbb.cells.test. 300 IN A 192.0.2.8\n"
	mark := "_cell.b-bbbbbb.cells.test. 300 IN TXT \"2026-12-09T04:00:00Z\"\n"
	for name, tc := range map[string]struct {
		zone, copy, age string
		load, result    string
		fails           bool
	}{
		"first copy":             {zone: soa + a, result: "copied"},
		"no cell yet":            {zone: soa, result: "nothing to copy"},
		"nothing lost":           {zone: soa + a + b, copy: soa + a, age: "1", result: "copied"},
		"all lost":               {zone: soa, copy: soa + a + b, age: "1", load: a + b},
		"one told its address":   {zone: soa + "a-aaaaaa.cells.test. 300 IN A 192.0.2.9\n", copy: soa + a + b, age: "1", load: b},
		"one is gone":            {zone: soa + a + mark, copy: soa + a + b, age: "1", result: "copied"},
		"lost, with its marker":  {zone: soa + a, copy: soa + a + b + mark, age: "1", load: b + mark},
		"all lost, an old copy":  {zone: soa, copy: soa + a, age: "8", fails: true},
		"some lost, an old copy": {zone: soa + a, copy: soa + a + b, age: "8", result: "copied"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, body := range map[string]string{"zone.txt": tc.zone, "stored": tc.copy,
				"restic": `#!/bin/sh
case $1 in
snapshots) if [ -s stored ]; then echo '[{"time":"2026-12-09T04:00:00.1Z","id":"x"}]'; else echo '[]'; fi ;;
dump) cat stored ;;
esac
`,
				// BSD's date knows no -d: the copy is AGE days old.
				"date": `#!/bin/sh
case $* in *-d*) echo 0 ;; *) echo $((AGE * 86400)) ;; esac
`} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("sh", "-c", strings.NewReplacer("/work", dir, "/dev/termination-log", dir+"/log").Replace(namesUploadScript))
			cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "ZONE=cells.test", "KEEP_DAYS=30", "KEEP_COPIES=7", "AGE=" + tc.age}
			if out, err := cmd.CombinedOutput(); (err != nil) != tc.fails {
				t.Fatalf("err %v, output %s", err, out)
			}
			if tc.fails {
				return
			}
			result, _ := os.ReadFile(filepath.Join(dir, "result"))
			if !strings.HasPrefix(string(result), tc.result) || tc.result == "" && len(result) > 0 {
				t.Errorf("result %q, want %q", result, tc.result)
			}
			load, _ := os.ReadFile(filepath.Join(dir, "add.txt"))
			if string(load) != tc.load {
				t.Errorf("loads %q, want %q", load, tc.load)
			}
		})
	}
}
