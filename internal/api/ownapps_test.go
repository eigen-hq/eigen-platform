package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func ownDeploy(name, by, mode string) *cellv1.Deploy {
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "upload"}, Requester: cellv1.Requester{Kind: "Human", Name: by, ID: "uid-" + by}}}
	if mode != "" {
		d.Spec.Start = &cellv1.DeployStart{By: by, ByID: "uid-" + by, Name: name, Mode: mode}
		if mode == "personal" {
			d.Spec.Start.Owner = by
		}
	}
	return d
}

func cellConfigWith(apps string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "cell.example.org", "appsDomain": apps}}
}

// Once everyone may start own apps, a person who is no admin reaches their
// own deploys, which start as own apps, and nobody else's (E-500).
func TestMembersDeploy(t *testing.T) {
	everyone := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, Data: map[string]string{"who": "everyone"}}
	h := newHarness(t, cellConfigWith("example-apps.com"), everyone,
		ownDeploy("theirs", "viewer-user", "personal"), ownDeploy("company", "none-user", "company"), ownDeploy("mine", "none-user", ""), ownDeploy("admins", "admin-user", ""),
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "their-notes"}, Spec: cellv1.AppSpec{Owner: "viewer-user"}})
	// Sharing an app reads its whole manifest: its owner's act alone.
	if code, body := h.do("POST", "/v0/deploys", "none", map[string]any{"kind": "app", "app": "their-notes"}); code != http.StatusForbidden {
		t.Errorf("a member shares another's app: %d %v", code, body)
	}
	for key := range memberDeploys {
		method, path, _ := strings.Cut(key, " ")
		if !strings.Contains(path, "{name}") {
			continue
		}
		var payload any
		if method != "GET" {
			payload = map[string]any{}
		}
		for _, name := range []string{"theirs", "company"} {
			if code, body := h.do(method, strings.Replace(path, "{name}", name, 1), "none", payload); code != http.StatusForbidden {
				t.Errorf("a member %s %s of %s: %d %v", method, path, name, code, body)
			}
		}
	}
	// New files for another's upload take its place as its follow-up.
	if code, body := h.do("POST", "/v0/deploys/upload?again=admins", "none", nil); code != http.StatusForbidden {
		t.Errorf("a member uploads again for an admin's deploy: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/deploys/mine", "none", nil); code != 200 {
		t.Errorf("their own deploy: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/deploys", "none", nil); len(body.([]any)) != 1 {
		t.Errorf("a member lists %v, want their own deploy only", body)
	}
	if code, body := h.do("POST", "/v0/deploys/mine/start", "none", map[string]any{"name": "tool", "mode": "company"}); code != http.StatusForbidden {
		t.Errorf("a member starts a company app: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/deploys/mine/start", "none", map[string]any{"name": "tool", "mode": "personal"}); code == http.StatusForbidden {
		t.Errorf("a member may not start their own app: %v", body)
	}
	if code, _ := h.do("GET", "/v0/own-apps", "none", nil); code != http.StatusForbidden {
		t.Errorf("a member reads the overview: %d", code)
	}
	if code, body := h.do("GET", "/v0/own-apps", "admin", nil); code != 200 || body.(map[string]any)["policy"].(map[string]any)["who"] != "everyone" {
		t.Errorf("overview: %d %v", code, body)
	}

	// Admins only: a member reaches no deploy, also not their own.
	admins := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, Data: map[string]string{"who": "admins"}}
	h = newHarness(t, cellConfigWith("example-apps.com"), admins, ownDeploy("mine", "none-user", ""))
	if code, _ := h.do("GET", "/v0/deploys/mine", "none", nil); code != http.StatusForbidden {
		t.Errorf("admins only, a member reads their deploy: %d", code)
	}
}

// Everyone may start own apps only once they answer under a second domain.
func TestOwnAppsPolicy(t *testing.T) {
	for apps, want := range map[string]int{"": http.StatusConflict, "apps.cell.example.org": http.StatusConflict, "example-apps.com": 200} {
		h := newHarness(t, cellConfigWith(apps), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}})
		if code, body := h.do("PUT", "/v0/own-apps/policy", "admin", map[string]any{"who": "everyone"}); code != want {
			t.Errorf("%q: %d %v, want %d", apps, code, body, want)
		}
	}
}

// Nobody has to open own apps: with the second domain there, everyone starts
// them, until an admin says admins only (E-1670).
func TestOwnAppsFromTheStart(t *testing.T) {
	for apps, want := range map[string]bool{"": false, "example-apps.com": true} {
		h := newHarness(t, cellConfigWith(apps), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}})
		if _, body := h.do("GET", "/v0/me/own-apps", "none", nil); field(body, "may") != want {
			t.Errorf("%q: %v, want %t", apps, body, want)
		}
		if !want {
			continue
		}
		if code, body := h.do("PUT", "/v0/own-apps/policy", "admin", map[string]any{"who": "admins"}); code != 200 {
			t.Fatalf("admins only: %d %v", code, body)
		}
		if _, body := h.do("GET", "/v0/me/own-apps", "none", nil); field(body, "may") != false {
			t.Errorf("an admin's no does not hold: %v", body)
		}
	}
}

// A setup change of an own app holding a copy of company data keeps the
// copy, its room and memory (E-493, E-500): the CRD refuses to drop it.
func TestSetupKeepsCopy(t *testing.T) {
	mem := resource.MustParse("4Gi")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tool"}, Spec: cellv1.AppSpec{Owner: "admin-user", Access: cellv1.Access{Subdomain: "tool"},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres", Size: resource.MustParse("50Gi"), Memory: &mem, CopyOf: &cellv1.DataCopy{App: "shop", Backup: "b1"}}}}}
	h := newHarness(t, app)
	code, body := h.do("PUT", "/v0/apps/tool/setup", "admin", map[string]any{"setup": map[string]any{"internet": map[string]any{"use": true}}})
	if code != http.StatusAccepted {
		t.Fatalf("%d %v", code, body)
	}
	if patch := fmt.Sprint(body.(map[string]any)["patch"]); strings.Contains(patch, "database") {
		t.Errorf("the setup touches the copy: %s", patch)
	}
}

// A person removes an own app of theirs whatever their role and whoever
// may start own apps, with its data and at once; nobody else's (E-500).
func TestOwnerRemoves(t *testing.T) {
	h := newHarness(t,
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "my-tool"}, Spec: cellv1.AppSpec{Owner: "none-user"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "their-tool"}, Spec: cellv1.AppSpec{Owner: "viewer-user"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "company"}})
	if code, body := h.do("GET", "/v0/apps/my-tool/removal", "none", nil); code != http.StatusOK {
		t.Errorf("the owner asks what goes: %d %v", code, body)
	}
	for _, name := range []string{"their-tool", "company"} {
		if code, body := h.do("GET", "/v0/apps/"+name+"/removal", "none", nil); code != http.StatusForbidden {
			t.Errorf("a member asks about %s: %d %v", name, code, body)
		}
		if code, body := h.do("DELETE", "/v0/apps/"+name, "none", nil); code != http.StatusForbidden {
			t.Errorf("a member removes %s: %d %v", name, code, body)
		}
	}
	if code, body := h.do("DELETE", "/v0/apps/my-tool?deleteData=false", "none", nil); code != http.StatusAccepted {
		t.Fatalf("the owner removes their app: %d %v", code, body)
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &crs); err != nil {
		t.Fatal(err)
	}
	if len(crs.Items) != 1 {
		t.Fatalf("changes: %+v", crs.Items)
	}
	if cr := crs.Items[0].Spec; cr.App != "my-tool" || cr.Action != "remove" || !cr.DeleteData || cr.Approval.By != cellv1.PolicyPersonal || cr.Requester.Name != "none-user" {
		t.Errorf("removal: %+v", cr)
	}
}

// A person reads their own apps, whether they may start one and why not,
// and what waits for their answer; the office starts one for them, and
// what it reaches waits for them on the console's page (E-500).
func TestMyOwnApps(t *testing.T) {
	office := installed("office", "oidc")
	office.Spec.Access.PlatformAPI = []string{"getMyOwnApps", "createDeploy", "getDeploy", "startDeploy", "cancelDeploy", "allowDeploy"}
	waits := ownDeploy("waits", "none-user", "personal")
	waits.Status.Stage, waits.Status.Question = cellv1.DeployWaitingForYou, "It wants to reach the internet. Allow it?"
	waits.Status.Asks = []cellv1.Wish{{Key: "internet", Text: "the internet"}}
	waits.Spec.Start.At = metav1.Now()
	policy := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, Data: map[string]string{"who": "admins"}}
	h := newHarness(t, cellConfigWith("example-apps.com"), policy, office, waits,
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "my-tool"}, Spec: cellv1.AppSpec{Owner: "none-user", Title: "Tool"}},
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "their-tool"}, Spec: cellv1.AppSpec{Owner: "viewer-user"}})
	code, body := h.do("GET", "/v0/me/own-apps", "member-app:office", nil)
	if code != 200 || field(body, "may") != false || !strings.Contains(fmt.Sprint(field(body, "why")), onlyAdminsStart) || field(body, "decideAt") != "https://console.cell.example.org/own" {
		t.Fatalf("own apps: %d %v", code, body)
	}
	if apps, waiting := field(body, "apps").([]any), field(body, "waiting").([]any); len(apps) != 1 || field(apps[0], "title") != "Tool" || len(waiting) != 1 || field(waiting[0], "deploy") != "waits" {
		t.Errorf("own apps: %v", body)
	}
	if code, body := h.do("POST", "/v0/deploys", "member-app:office", map[string]any{"kind": "image", "url": "ghcr.io/o/x:1"}); code != http.StatusForbidden || !strings.Contains(fmt.Sprint(body), "Only admins start own apps") {
		t.Errorf("a start while only admins may: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/own-apps/policy", "admin", map[string]any{"who": "everyone"}); code != 200 {
		t.Fatalf("for everyone: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/me/own-apps", "none", nil); field(body, "may") != true {
		t.Errorf("everyone may: %v", body)
	}
	if code, body := h.do("POST", "/v0/deploys", "member-app:office", map[string]any{"kind": "image", "url": "ghcr.io/o/x:1"}); code != http.StatusCreated {
		t.Errorf("the office starts a deploy for a member: %d %v", code, body)
	}
	// What an own app reaches is the person's to say, signed in themselves.
	if code, body := h.do("POST", "/v0/deploys/waits/allow", "member-app:office", map[string]any{"allow": []string{"internet"}}); code != http.StatusForbidden {
		t.Errorf("the office allows the internet: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/deploys/waits/allow", "none", map[string]any{"allow": []string{"internet"}}); code != 200 {
		t.Errorf("the owner allows the internet: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/deploys/someone-elses", "none", nil); code != http.StatusForbidden || !strings.Contains(fmt.Sprint(body), "belongs to somebody else") {
		t.Errorf("another's deploy: %d %v", code, body)
	}
	// A new commit's run of their app is theirs to answer.
	follow := ownDeploy("follow", "none-user", "personal")
	follow.Spec.Requester = cellv1.Requester{Kind: "Operator", Name: "commit watch"}
	if !memberOwns(follow, &Caller{Username: "none-user", ID: "uid-none-user"}) || memberOwns(follow, &Caller{Username: "none-user", ID: "uid-later-none-user"}) {
		t.Error("a new commit's run is its starter's account's, not a later account's of the same name")
	}
	follow.Spec.Start.At = metav1.Now()
	if err := h.kube.Create(t.Context(), follow); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/deploys/follow", "none", nil); code != 200 {
		t.Errorf("a new commit's run of their app: %d %v", code, body)
	}
	// Starts on their way count against the five: with the tool, waits,
	// follow and two more, a sixth is refused.
	for _, n := range []string{"one", "two"} {
		d := ownDeploy(n, "none-user", "personal")
		d.Spec.Start.At = metav1.Now()
		if err := h.kube.Create(t.Context(), d); err != nil {
			t.Fatal(err)
		}
	}
	if _, body := h.do("GET", "/v0/me/own-apps", "none", nil); field(body, "may") != false || !strings.Contains(fmt.Sprint(field(body, "why")), "the most one person can have") || len(field(body, "starting").([]any)) != 3 {
		t.Errorf("five on their way: %v", body)
	}
}

// A person sees their failed starts for a week, until they try again, and
// what a waiting start needs from them (E-500).
func TestFailedStarts(t *testing.T) {
	now := time.Now()
	failed := func(name, app string, at time.Duration) cellv1.Deploy {
		d := ownDeploy(name, "lea", "personal")
		d.Spec.Start.Name = app
		d.CreationTimestamp = metav1.NewTime(now.Add(-at - time.Minute))
		d.Status.Stage, d.Status.Summary = cellv1.DeployFailed, "The build failed."
		d.Status.History = []cellv1.DeployEvent{{Stage: cellv1.DeployFailed, At: metav1.NewTime(now.Add(-at))}}
		return *d
	}
	retried := failed("tally-1", "tally", 3*time.Hour)
	again := failed("tally-2", "tally", time.Hour)
	again.Status.Stage = cellv1.DeployBuild
	other := failed("theirs", "theirs", time.Hour)
	other.Spec.Start.ByID = "uid-someone"
	deploys := []cellv1.Deploy{failed("old", "old", 8*24*time.Hour), failed("board", "board", 2*time.Hour), failed("note", "note", time.Hour), retried, again, other}
	got := failedStarts(deploys, &Caller{Username: "lea", ID: "uid-lea"}, now)
	if len(got) != 2 || got[0].App != "note" || got[1].App != "board" || got[0].Again {
		t.Fatalf("failed starts: %+v", got)
	}

	w := ownDeploy("mood", "lea", "personal")
	w.Spec.Input.Kind = "git"
	w.Status.Stage, w.Status.Question = cellv1.DeployWaitingForYou, "Enter the credentials app mood needs: KEY."
	w.Status.Credentials = []cellv1.DeployCredential{{Name: "KEY"}, {Name: "EXTRA", Optional: true}, {Name: "DONE", Set: true}}
	if st := startOf(w); !st.Again || st.Question == "" || len(st.Credentials) != 1 || st.Credentials[0].Name != "KEY" {
		t.Fatalf("waiting start: %+v", st)
	}
}
