package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The scanner runs while an app or a mailbox uses it and a machine has the
// room (E-470). Files pass unchecked until it answered once; from then on
// it is armed, also while it is away, until an admin switches it off.
func TestScanner(t *testing.T) {
	ctx := context.Background()
	node := func(name, alloc string) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(alloc)},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	}
	setting := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Scan}}
	boxes := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailboxOwners}}
	full := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-big", Name: "big"}, Spec: corev1.PodSpec{NodeName: "a", Containers: []corev1.Container{{Name: "c",
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("7Gi")}}}}}}
	c := fakeClient(k8s.Scheme(), setting, boxes, node("a", "8Gi"), full)
	answer := cell.ScanStatus{Down: "dial tcp: no such host"}
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(answer) }))
	defer front.Close()
	log := "ClamAV update process started at Thu\nERROR: Can't download daily.cvd from database.clamav.net\n"
	s := &Scanner{Client: c, Reader: c, Image: "clamav:1", Front: "platform:1", HTTP: front.Client(), Status: front.URL,
		Logs: func(context.Context, string, string, string, bool, int64) ([]byte, error) { return []byte(log), nil }}
	sync := func() cell.ScanState {
		t.Helper()
		if err := s.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		st, err := cell.ReadScanState(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	runs := func(name string) bool {
		var d appsv1.Deployment
		return c.Get(ctx, system(name), &d) == nil && *d.Spec.Replicas == 1
	}
	if st := sync(); st.Phase != cell.ScanPhaseIdle || st.Armed || runs(cell.Scan) || runs(scanEngine) {
		t.Fatalf("nothing uses it: %+v", st)
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "cloud"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{MalwareScan: true}}}
	if err := c.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	// The app's address answers although the engine has no room.
	st := sync()
	if st.Phase != cell.ScanPhaseNoRoom || st.Armed || st.Need != 1232<<20 || st.Free != 1<<30 || st.Machine != "a" || len(st.Apps) != 1 || !runs(cell.Scan) || runs(scanEngine) {
		t.Fatalf("no room: %+v", st)
	}
	var key corev1.Secret
	if err := c.Get(ctx, system(cell.Scan), &key); err != nil || len(key.StringData["key"])+len(key.Data["key"]) < 32 {
		t.Errorf("the front's key: %v %v", key, err)
	}
	// Room on one machine, but the cell would be too full (E-357).
	if err := c.Create(ctx, node("b", "1300Mi")); err != nil {
		t.Fatal(err)
	}
	if st = sync(); st.Phase != cell.ScanPhaseNoRoom || !strings.Contains(st.Why, "a fifth") {
		t.Fatalf("too full: %+v", st)
	}
	// An admin starts it anyway.
	mode := func(m string) {
		t.Helper()
		if err := c.Patch(ctx, setting, client.RawPatch("application/merge-patch+json", []byte(`{"data":{"mode":"`+m+`"}}`))); err != nil {
			t.Fatal(err)
		}
	}
	mode(cell.ScanOn)
	if st = sync(); st.Phase != cell.ScanPhaseStarting || st.Armed || !runs(scanEngine) || st.Down != "" {
		t.Fatalf("started anyway: %+v", st)
	}
	engine := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "engine", Labels: map[string]string{"app.kubernetes.io/name": scanEngine}}}
	if err := c.Create(ctx, engine); err != nil {
		t.Fatal(err)
	}
	if st = sync(); !strings.Contains(st.Why, "cannot download its signatures: Can't download daily.cvd") {
		t.Errorf("without signatures: %+v", st)
	}
	answer = cell.ScanStatus{Engine: "ClamAV 1.5.5", Signatures: "28208", SignaturesAt: time.Now().Add(-time.Hour).UTC().Truncate(time.Second)}
	if st = sync(); st.Phase != cell.ScanPhaseOn || !st.Armed || st.Why != "" || st.Error != "" {
		t.Fatalf("on: %+v", st)
	}
	since := st.Since
	// It stays armed while it is away, and keeps running with auto although
	// the cell is full: it is part of what fills it.
	mode(cell.ScanAuto)
	answer = cell.ScanStatus{Down: "dial tcp: connection refused"}
	if st = sync(); st.Phase != cell.ScanPhaseDown || !st.Armed || st.Why == "" || !runs(scanEngine) {
		t.Fatalf("down: %+v", st)
	}
	answer = cell.ScanStatus{Signatures: "28000", SignaturesAt: time.Now().Add(-200 * time.Hour).UTC()}
	if st = sync(); st.Phase != cell.ScanPhaseOn || !st.Old(time.Now()) || !strings.HasPrefix(st.Error, "Can't download daily.cvd") || st.Since.Before(since) {
		t.Errorf("old signatures: %+v", st)
	}
	mode(cell.ScanOff)
	if st = sync(); st.Phase != cell.ScanPhaseOff || st.Armed || runs(scanEngine) || !runs(cell.Scan) {
		t.Errorf("off: %+v", st)
	}
	// A mailbox uses it; once the mail server asks it, it goes on asking.
	if err := c.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{"data":{"anna":"{}"}}`, `{"data":{"anna":null}}`} {
		if err := c.Patch(ctx, boxes, client.RawPatch("application/merge-patch+json", []byte(data))); err != nil {
			t.Fatal(err)
		}
		if st = sync(); !st.Mail || len(st.Apps) != 0 || !runs(cell.Scan) {
			t.Errorf("mail %s: %+v", data, st)
		}
	}
}

// The engine is started again once it says nothing for long, not while it
// waits for its first signatures (E-1244). A stand-in says what clamd does.
func TestScanEngineIsAsked(t *testing.T) {
	dir := t.TempDir()
	probe := scanEngineDeployment("clamav:1").Spec.Template.Spec.Containers[0].LivenessProbe
	if long := time.Duration(probe.PeriodSeconds*probe.FailureThreshold) * time.Second; long < 5*time.Minute {
		t.Errorf("it is started again after %s, in which it may be loading signatures", long)
	}
	for _, c := range []struct {
		runs, says string
		well       bool
	}{{"sh", "", true}, {"clamd", "PONG", true}, {"clamd", "", false}} {
		for name, text := range map[string]string{"comm": c.runs + "\n", "nc": "#!/bin/sh\nread -r asked && [ \"$asked\" = PING ] && echo " + c.says + "\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o700); err != nil { //nolint:gosec // the stand-in runs
				t.Fatal(err)
			}
		}
		ask := exec.Command(probe.Exec.Command[0], probe.Exec.Command[1], strings.ReplaceAll(probe.Exec.Command[2], "/proc/1/comm", filepath.Join(dir, "comm"))) //nolint:gosec // our own script
		ask.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH")}
		if err := ask.Run(); (err == nil) != c.well {
			t.Errorf("%s runs and says %q: %v", c.runs, c.says, err)
		}
	}
}
