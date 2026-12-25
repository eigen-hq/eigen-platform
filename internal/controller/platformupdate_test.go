package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The platform's own releases reach a cell by themselves: own production in
// the next window, everyone else at their turn, never twice when one went
// back, never one that was taken back, and never against an admin (E-750).
func TestPlatformUpdater(t *testing.T) {
	ctx := context.Background()
	latest, all, urgent := "v0.5.0", []string{"v0.5.0"}, map[string]string{}
	steps := map[string]string{}
	hiccup := false // the next question whether a release is urgent fails
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/releases/latest":
			http.Redirect(w, r, "/releases/tag/"+latest, http.StatusFound)
		case strings.HasPrefix(p, "/releases/tag/"):
		case p == "/releases.atom":
			_, _ = w.Write([]byte("<feed>"))
			for _, v := range append([]string{"v0.9.9", "nightly"}, all...) {
				_, _ = w.Write([]byte(`<entry><link href="https://example.test/releases/tag/` + v + `"/></entry>`))
			}
			_, _ = w.Write([]byte("</feed>"))
		case strings.HasSuffix(p, ".urgent") && hiccup:
			hiccup = false
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasSuffix(p, ".urgent") && urgent[strings.Split(p, "/")[3]] != "":
			_, _ = w.Write([]byte(urgent[strings.Split(p, "/")[3]]))
		case strings.HasSuffix(p, ".from") && steps[strings.Split(p, "/")[3]] != "":
			_, _ = w.Write([]byte(steps[strings.Split(p, "/")[3]] + "\n"))
		// v0.9.9 is a tag whose release is not signed yet.
		case strings.HasSuffix(p, "/SHA256SUMS.sig") && !strings.Contains(p, "v0.9.9"):
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": "cell.test", "release": "v0.5.0", "releases": srv.URL + "/releases"}}
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.SystemNamespace, UID: "3f0c"}}
	c := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(config, ns).WithStatusSubresource(&cellv1.Backup{}).Build()
	p := &PlatformUpdater{Client: c, Reader: c, HTTP: srv.Client()}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	read := func() cell.PlatformUpdate {
		t.Helper()
		u, err := cell.ReadPlatformUpdate(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	set := func(name, key, value string) {
		t.Helper()
		cm := &corev1.ConfigMap{}
		if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, cm); err != nil {
			t.Fatal(err)
		}
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data[key] = value
		if err := c.Update(ctx, cm); err != nil {
			t.Fatal(err)
		}
	}
	js := func(v any) string { raw, _ := json.Marshal(v); return string(raw) }
	// until runs the passes of the hours up to at most d from now and stops
	// at the first that starts an update.
	until := func(d time.Duration) *cell.PlatformUpdateRun {
		t.Helper()
		for end := now.Add(d); now.Before(end); now = now.Add(10 * time.Minute) {
			if err := p.Run(ctx, now); err != nil {
				t.Fatal(err)
			}
			if u := read(); u.Run != nil {
				return u.Run
			}
		}
		return nil
	}
	ends := func(state, why string) {
		t.Helper()
		r := read().Run
		now = now.Add(12 * time.Minute)
		set(cell.PlatformUpdates, "result", js(cell.PlatformUpdateResult{Version: r.Version, From: "v0.5.0", State: state, Error: why, At: now}))
		if state == cell.PlatformUpdated {
			set("cell-config", "release", r.Version)
		}
	}
	well := func() {
		t.Helper()
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-health"}}
		_ = c.Delete(ctx, cm)
		cm.ResourceVersion = ""
		cm.Data = map[string]string{"status.json": `{"state":"ok","checked":"2036-01-01T00:00:00Z"}`}
		if err := c.Create(ctx, cm); err != nil {
			t.Fatal(err)
		}
	}
	well()

	if r := until(24 * time.Hour); r != nil {
		t.Fatalf("a cell on the newest release starts %+v", r)
	}
	// Out for own production alone: this cell does not see it.
	all = append(all, "v0.6.0")
	if r := until(24 * time.Hour); r != nil {
		t.Fatalf("a release that is not for everyone yet: %+v", r)
	}
	// Now for everyone, within three windows and inside one.
	latest = "v0.6.0"
	r := until(4 * 24 * time.Hour)
	if r == nil || r.Version != "v0.6.0" || !cell.DefaultUpdateWindow.Open(now) {
		t.Fatalf("the turn: %+v at %s", r, now)
	}
	if u := read(); !u.Active(now) || u.Active(now.Add(2*time.Hour)) {
		t.Error("a run holds for an hour")
	}
	ends(cell.PlatformWentBack, "Sign-in did not start")
	if r := until(6 * 24 * time.Hour); r != nil {
		t.Fatalf("it takes a release again that went back: %+v", r)
	}
	if u := read(); u.State.WentBack["v0.6.0"] != "Sign-in did not start" || len(u.State.History) != 1 {
		t.Errorf("what it remembers: %+v", u.State)
	}
	// The next one, urgent: the next window, whatever the cell's turn. A
	// backup that runs holds it until it is done.
	latest, urgent["v0.6.1"] = "v0.6.1", "closes a hole in sign-in\n"
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: cell.SystemNamespace}, Spec: cellv1.BackupSpec{App: "files"}}
	if err := c.Create(ctx, b); err != nil {
		t.Fatal(err)
	}
	b.Status.Phase = cellv1.RunRunning
	if err := c.Status().Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 12, 24, 22, 0, 0, 0, time.UTC)
	hiccup = true
	if err := p.Run(ctx, now); err == nil || read().State.Error == "" {
		t.Fatalf("whether it is urgent stays open: %v, %+v", err, read().State)
	}
	now = time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	if r := until(time.Hour); r != nil || read().State.Waits != "a backup of files is running" {
		t.Fatalf("beside a backup: %+v, %q", r, read().State.Waits)
	}
	b.Status.Phase = cellv1.RunCompleted
	if err := c.Status().Update(ctx, b); err != nil {
		t.Fatal(err)
	}
	// It waits for an app that is built, not for those that wait themselves:
	// for room, for memory, for a certificate, for as long as it takes (E-1243).
	building := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "shop"}, Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild}}
	for name, st := range map[string]cellv1.DeployStatus{"room": {Stage: cellv1.DeployStartStage}, "cert": {Stage: cellv1.DeployCheck}, "memory": {Stage: cellv1.DeployBuild, NeedsMemory: 1 << 29}} {
		if err := c.Create(ctx, &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: st}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Create(ctx, building); err != nil {
		t.Fatal(err)
	}
	if r := until(time.Hour); r != nil || read().State.Waits != "an app is being set up" {
		t.Fatalf("beside a build: %+v, %q", r, read().State.Waits)
	}
	if err := c.Delete(ctx, building); err != nil {
		t.Fatal(err)
	}
	if r := until(time.Hour); r == nil || r.Version != "v0.6.1" || read().State.Urgent != "closes a hole in sign-in" {
		t.Fatalf("an urgent release: %+v, %+v", r, read().State)
	}
	ends(cell.PlatformUpdated, "")

	// An admin holds the release: nothing comes, until they ask for it.
	latest, urgent["v0.6.2"] = "v0.6.2", "x"
	if err := p.Run(ctx, now); err != nil {
		t.Fatal(err)
	}
	set(cell.PlatformUpdates, "wish", js(cell.PlatformUpdateWish{Hold: true, By: "anna", At: now}))
	if r := until(10 * 24 * time.Hour); r != nil {
		t.Fatalf("against an admin: %+v", r)
	}
	now = time.Date(2027, 1, 10, 15, 0, 0, 0, time.UTC)
	set(cell.PlatformUpdates, "wish", js(cell.PlatformUpdateWish{Hold: true, By: "anna", At: now, Now: "v0.6.2"}))
	// Taken back a moment before: it asks again and starts nothing.
	latest = "v0.6.1"
	if r := until(10 * time.Minute); r != nil {
		t.Fatalf("a release taken back: %+v", r)
	}
	latest = "v0.6.2"
	now = now.Add(2 * time.Hour)
	if r := until(10 * time.Minute); r == nil {
		t.Fatal("an admin asks for it now, in the afternoon")
	}
	// The machine never takes it up: said, and tried another night.
	now = now.Add(2 * time.Hour)
	if r := until(30 * time.Minute); r != nil {
		t.Fatalf("again within the hour: %+v", r)
	}
	if u := read(); u.State.History[0].State != cell.PlatformNotLoaded || !strings.Contains(u.State.History[0].Error, cell.PlatformNoTimer) || u.Wish.Now != "" || !u.Wish.Hold {
		t.Errorf("a machine that does not answer: %+v, %+v", u.State.History[0], u.Wish)
	}

	// A part of it could not be downloaded: that is no word on the release, so
	// it comes again another night, and not every night (E-1052).
	set(cell.PlatformUpdates, "wish", "")
	for i := range platformTries {
		if r := until(2 * 24 * time.Hour); r == nil || r.Version != "v0.6.2" {
			t.Fatalf("try %d after a download that failed: %+v", i+1, r)
		}
		ends(cell.PlatformWentBack, "Certificates and databases: CloudNativePG did not start: 0 of 1 services are ready. Why: cnpg-0 is not ready (ImagePullBackOff, 0 restarts)")
		if r := until(6 * time.Hour); r != nil {
			t.Fatalf("again in the same night: %+v", r)
		}
	}
	if r := until(4 * 24 * time.Hour); r != nil || read().State.WentBack["v0.6.2"] == "" {
		t.Fatalf("it never gives up: %+v, %+v", r, read().State.WentBack)
	}
	// Going back failed too: the next release may be the cure, though the cell
	// is not well. The machine that could not have it says that it is stuck
	// still, and gets it another night.
	ill := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-health"},
		Data: map[string]string{"status.json": `{"state":"degraded","checked":"2036-01-01T00:00:00Z"}`}}
	if err := c.Update(ctx, ill); err != nil {
		t.Fatal(err)
	}
	set(cell.PlatformUpdates, "result", js(cell.PlatformUpdateResult{Version: "v0.6.2", From: "v0.6.1", State: cell.PlatformStuck, Error: "no space", At: now}))
	latest = "v0.6.3"
	if r := until(4 * 24 * time.Hour); r == nil || r.Version != "v0.6.3" {
		t.Fatalf("the cure: %+v, %+v", r, read().State)
	}
	now = now.Add(5 * time.Minute)
	set(cell.PlatformUpdates, "result", js(cell.PlatformUpdateResult{Version: "v0.6.2", From: "v0.6.1", State: cell.PlatformStuck, Error: "no space", At: now}))
	if r := until(6 * time.Hour); r != nil {
		t.Fatalf("again in the same night: %+v", r)
	}
	if r := until(24 * time.Hour); r == nil || r.Version != "v0.6.3" {
		t.Fatalf("another night: %+v", r)
	}
	ends(cell.PlatformUpdated, "")
	well()

	// Own production takes what the others do not see yet.
	set(cell.PlatformUpdates, "wish", "")
	set("cell-config", "updates", "early")
	all = append(all, "v0.7.0")
	if r := until(24 * time.Hour); r == nil || r.Version != "v0.7.0" {
		t.Fatalf("an early cell: %+v, %+v", r, read().State)
	}
	// It began and hangs: that is said, not that nobody took it up (E-1244).
	set(cell.PlatformUpdates, "result", js(cell.PlatformUpdateResult{Version: "v0.7.0", From: "v0.6.3", State: cell.PlatformUpdating, At: now}))
	now = now.Add(4 * time.Hour)
	if r := until(10 * time.Minute); r != nil || read().State.History[0].Error != cell.PlatformHangs {
		t.Errorf("an update that hangs: %+v, %+v", r, read().State.History[0])
	}
	if r := until(24 * time.Hour); r == nil || r.Version != "v0.7.0" {
		t.Fatalf("another night: %+v", r)
	}
	ends(cell.PlatformUpdated, "")

	// It was held for long: the newest release is more than one version of the
	// storage ahead, so it goes there in steps, and as soon as the last one
	// would (E-1067).
	set("cell-config", "updates", "")
	latest, urgent["v0.9.2"] = "v0.9.2", "closes a hole"
	steps["v0.9.2"], steps["v0.8.4"] = "v0.8.0 v0.8.4", "v0.7.1 v0.7.6"
	for _, want := range []string{"v0.7.6", "v0.8.4", "v0.9.2"} {
		if r := until(26 * time.Hour); r == nil || r.Version != want {
			t.Fatalf("on the way to v0.9.2: %+v instead of %s, %+v", r, want, read().State)
		}
		ends(cell.PlatformUpdated, "")
	}
}

// Cells spread over the windows, each always to the same place, and frequent
// releases never keep one waiting forever.
func TestPlatformUpdateAt(t *testing.T) {
	w := cell.DefaultUpdateWindow
	seen := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	nights := map[int]int{}
	for i := range 300 {
		id := string(rune('a'+i%26)) + string(rune('0'+i/26))
		at := cell.PlatformUpdateAt(w, id, "v0.6.0", seen, seen, false)
		if at != cell.PlatformUpdateAt(w, id, "v0.6.0", seen, seen, false) || !w.Open(at) {
			t.Fatalf("%s: %s", id, at)
		}
		nights[at.Day()]++
		if at := cell.PlatformUpdateAt(w, id, "v0.6.0", seen, seen.AddDate(0, 0, -9), false); at.Sub(seen) > 14*time.Hour {
			t.Fatalf("%s is behind for nine days and waits until %s", id, at)
		}
	}
	if len(nights) != 3 || nights[11] < 60 || nights[12] < 60 || nights[13] < 60 {
		t.Errorf("cells a night: %v", nights)
	}
	if at := cell.PlatformUpdateAt(w, "a", "v0.6.0", seen, seen, true); at != time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC) {
		t.Errorf("at once is the next window, not %s", at)
	}
}
