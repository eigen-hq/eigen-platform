//go:build e2e && dr

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A company moves its cell (E-508, E-501). Cell A holds apps with data, a
// person and their account in an app; it is exported to the backup target
// next to it, and torn down. Cell B, set up with the same target, finds
// A's export by itself and brings it all in with one press. Then every app
// opens its data: the sealed app its note, which needs the keys A made for
// it, Forgejo its rows and files, and the person signs in to the Forgejo
// account they had. The same holds when A is lost: the export in the
// target is all B needs, and B lists A's app backups by itself too: an app
// lost again comes back from its newest backup with one move (E-522).
// Destroys and recreates the local cell; the backup target survives, like a
// bucket at a provider. Run: make move-test.
func TestMoveBetweenCells(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)

	t.Log("cell A: apps with data and a person")
	admin.installedAs(t, "t-sealed", map[string]any{"manifestYaml": sealedApp}, 15*time.Minute)
	admin.do(t, http.MethodPut, "/v0/apps/t-sealed/credentials", map[string]any{"values": map[string]string{"OUTSIDE_KEY": "entered-by-a-person"}}, http.StatusNoContent)
	var key corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: "app-t-sealed", Name: "cell-bucket"}, &key); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPut, presign(http.MethodPut, forward(t, "cell-s3", 3900)+"/"+string(key.Data["bucket"])+"/letter",
		string(key.Data["accessKeyId"]), string(key.Data["secretAccessKey"]), time.Now()), strings.NewReader("in the bucket"))
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("write into the bucket: %v %v", resp, err)
	}
	waitFor(t, 3*time.Minute, func() error {
		out, err := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", "app-t-sealed", "exec", "deploy/t-sealed", "-c", "app", "--", "sh", "-c", `cat /tmp/note >/dev/null && printf %s "$OUTSIDE_KEY"`).Output()
		return check(err == nil && string(out) == "entered-by-a-person", "the app does not run with the key a person entered yet: %v", err)
	})
	note, entered, bucket, object := tc.sealed(t, "t-sealed")

	admin.installed(t, "forgejo", 15*time.Minute)
	m := marker{t: t, app: "forgejo"}
	m.write("moved-with-the-cell")
	// A person of A, who signs in to Forgejo there: Forgejo keeps them by
	// the account id the identity gives them.
	const mover = "e2e-mover"
	// Without passwordOnly: its cleanup would reach for A after it is gone.
	policy, err := tc.ident.LoginPolicy(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	policy.SecondFactorRequired = false
	if _, err := tc.ident.SetLoginPolicy(context.Background(), policy); err != nil {
		t.Fatal(err)
	}
	if code, body := admin.call(t, http.MethodPost, "/v0/users", map[string]any{"username": mover, "name": "E2E Mover", "email": mover + "@example.org", "password": e2ePassword}); code != http.StatusCreated {
		t.Fatalf("create %s: %d %v", mover, code, body)
	}
	git := func() string { return "https://" + tc.cfg.Host("git") }
	var forgejo referenceApp
	for _, ra := range referenceApps {
		if ra.name == "forgejo" {
			forgejo = ra
		}
	}
	br := tc.browser(t)
	readBody(t, tc.login(t, br, git()+forgejo.loginPath, mover, e2ePassword))
	if got := forgejo.whoAmI(t, br, git()); got != mover {
		t.Fatalf("cell A: Forgejo sees %q", got)
	}

	t.Log("cell A: a backup of each app")
	backups := map[string]string{"t-sealed": admin.backup(t, "t-sealed"), "forgejo": admin.backup(t, "forgejo")}

	t.Log("cell A: export everything")
	folder := field(admin.do(t, http.MethodPost, "/v0/exports", nil, http.StatusCreated), "folder").(string)
	var ex any
	waitFor(t, 45*time.Minute, func() error {
		ex = admin.do(t, http.MethodGet, "/v0/exports/"+folder, nil, http.StatusOK)
		switch field(ex, "phase") {
		case "Completed":
			return nil
		case "Failed":
			t.Fatalf("export failed: %v", ex)
		}
		return fmt.Errorf("export %s: %v", folder, field(ex, "message"))
	})
	for _, a := range field(ex, "apps").([]any) {
		if field(a, "phase") != "Completed" {
			t.Errorf("cell A: part %v", a)
		}
	}

	t.Log("cell A is gone")
	run(t, "make", "cell-down")
	// A busy machine times out a step of the setup; a second run resumes.
	if err := exec.Command("make", "-C", repoRoot(), "cell-up").Run(); err != nil {
		run(t, "make", "cell-up")
	}

	tc = newTestCell(t)
	admin = tc.adminAPI(t)
	t.Log("cell B: finds A's export by itself")
	found := false
	for _, f := range field(admin.do(t, http.MethodGet, "/v0/exports", nil, http.StatusOK), "found").([]any) {
		if field(f, "folder") == folder {
			found = true
			if b, _ := field(f, "bytes").(float64); b == 0 {
				t.Errorf("A's export is listed without its size: %v", f)
			}
		}
	}
	if !found {
		t.Fatalf("cell B does not list A's export %s", folder)
	}
	t.Log("cell B: lists A's app backups by itself")
	admin.do(t, http.MethodPost, "/v0/move-in/backups", nil, http.StatusAccepted)
	waitFor(t, 10*time.Minute, func() error {
		f := admin.do(t, http.MethodGet, "/v0/move-in/backups", nil, http.StatusOK)
		if field(f, "looking") == true {
			return fmt.Errorf("still looking")
		}
		if e := field(f, "error"); e != nil {
			t.Fatalf("looking for A's backups: %v", e)
		}
		listed := map[string]bool{}
		for _, a := range field(f, "apps").([]any) {
			for _, b := range field(a, "backups").([]any) {
				if field(b, "name") == backups[field(a, "name").(string)] && field(b, "keys") == true {
					listed[field(a, "name").(string)] = true
				}
			}
		}
		return check(len(listed) == len(backups), "A's backups with their keys listed: %v of %v", listed, backups)
	})
	lost := admin.do(t, http.MethodPost, "/v0/move-in/check", map[string]any{"backups": true}, http.StatusOK)
	// The target may hold other earlier local cells' apps too; A's count.
	for _, a := range field(lost, "apps").([]any) {
		if _, ok := backups[field(a, "name").(string)]; ok && field(a, "what") != "bring" {
			t.Errorf("A's backups would not bring %v", a)
		}
	}

	preview := admin.do(t, http.MethodPost, "/v0/move-in/check", map[string]any{"folder": folder}, http.StatusOK)
	for _, a := range field(preview, "apps").([]any) {
		if field(a, "what") != "bring" {
			t.Errorf("the move would not bring %v", a)
		}
	}
	raw, _ := json.Marshal(field(preview, "left"))
	t.Logf("left behind: %s", raw)

	t.Log("cell B: bring it all in")
	admin.do(t, http.MethodPost, "/v0/move-in", map[string]any{"folder": folder}, http.StatusAccepted)
	var moved any
	waitFor(t, 60*time.Minute, func() error {
		moved = admin.do(t, http.MethodGet, "/v0/move-in", nil, http.StatusOK)
		apps, _ := field(moved, "apps").([]any)
		var waiting []string
		for _, a := range apps {
			switch field(a, "phase") {
			case "Succeeded", "Completed":
			case "Failed":
				t.Fatalf("app %v failed: %v", field(a, "name"), field(a, "message"))
			default:
				waiting = append(waiting, fmt.Sprintf("%v: %v %v", field(a, "name"), field(a, "phase"), field(a, "message")))
			}
		}
		if p := field(moved, "run", "phase"); p == "Running" || len(apps) < 2 || len(waiting) > 0 {
			return fmt.Errorf("move %v: %d apps; %s", p, len(apps), strings.Join(waiting, "; "))
		}
		return nil
	})
	raw, _ = json.Marshal(moved)
	t.Logf("the move: %s", raw)
	for _, s := range field(moved, "run", "steps").([]any) {
		if field(s, "phase") == "Failed" && field(s, "name") != "mail" {
			t.Errorf("step %v failed: %v", field(s, "name"), field(s, "message"))
		}
	}

	t.Log("cell B: every app opens its data")
	admin.installedAs(t, "t-sealed", nil, 10*time.Minute)
	n, e, b, o := tc.sealed(t, "t-sealed")
	if n != note || e != entered {
		t.Errorf("t-sealed: note %q, a person's key %q; want %q, %q", n, e, note, entered)
	}
	if b != bucket || o != object || o != "in the bucket" {
		t.Errorf("t-sealed: bucket %s holds %q, want %s with %q", b, o, bucket, object)
	}
	admin.installedAs(t, "forgejo", nil, 10*time.Minute)
	m = marker{t: t, app: "forgejo"}
	m.expect("moved-with-the-cell")

	// The person came with the account id Forgejo knows them by: they set a
	// password, as the invite has them do, and are themselves in Forgejo.
	tc.passwordOnly(t)
	personPassword(t, tc, mover, e2ePassword)
	br = tc.browser(t)
	readBody(t, tc.login(t, br, git()+forgejo.loginPath, mover, e2ePassword))
	if got := forgejo.whoAmI(t, br, git()); got != mover {
		t.Errorf("cell B: Forgejo sees %q, want the account %s had in A", got, mover)
	}

	t.Log("cell B: an app lost again comes back from its backup")
	admin.removed(t, "t-sealed")
	waitFor(t, 10*time.Minute, func() error {
		var ns corev1.Namespace
		err := tc.kube.Get(context.Background(), client.ObjectKey{Name: "app-t-sealed"}, &ns)
		return check(apierrors.IsNotFound(err), "namespace app-t-sealed is still there: %v", err)
	})
	admin.do(t, http.MethodPost, "/v0/move-in/backups", nil, http.StatusAccepted)
	waitFor(t, 10*time.Minute, func() error {
		f := admin.do(t, http.MethodGet, "/v0/move-in/backups", nil, http.StatusOK)
		for _, a := range field(f, "apps").([]any) {
			if field(a, "name") == "forgejo" {
				t.Fatalf("forgejo runs here and is listed as lost: %v", a)
			}
			if bs, _ := field(a, "backups").([]any); field(a, "name") == "t-sealed" && field(f, "looking") == false && len(bs) > 0 && field(bs[0], "keys") == true {
				return nil
			}
		}
		return fmt.Errorf("t-sealed's backups are not listed yet: %v", f)
	})
	lost = admin.do(t, http.MethodPost, "/v0/move-in/check", map[string]any{"backups": true}, http.StatusOK)
	if a := field(lost, "apps").([]any); len(a) != 1 || field(a[0], "what") != "bring" {
		t.Fatalf("the backups would bring %v", a)
	}
	admin.do(t, http.MethodPost, "/v0/move-in", map[string]any{"backups": true}, http.StatusAccepted)
	waitFor(t, 30*time.Minute, func() error {
		moved = admin.do(t, http.MethodGet, "/v0/move-in", nil, http.StatusOK)
		for _, a := range field(moved, "apps").([]any) {
			switch field(a, "phase") {
			case "Succeeded":
				return check(field(moved, "run", "folder") == "backups" && field(a, "step") == "open", "t-sealed: %v", a)
			case "Failed":
				t.Fatalf("t-sealed did not come back: %v", a)
			}
			return fmt.Errorf("t-sealed: %v %v %v", field(a, "phase"), field(a, "step"), field(a, "message"))
		}
		return fmt.Errorf("the move from backups lists no app yet: %v", moved)
	})
	admin.installedAs(t, "t-sealed", nil, 10*time.Minute)
	n, e, b, o = tc.sealed(t, "t-sealed")
	if n != note || e != entered || b != bucket || o != object {
		t.Errorf("t-sealed from its backup: note %q, key %q, bucket %s with %q; want %q, %q, %s with %q", n, e, b, o, note, entered, bucket, object)
	}
}

// personPassword sets a person's password at the identity, as the person
// would with their invite.
func personPassword(t *testing.T, tc *testCell, username, password string) {
	t.Helper()
	var s corev1.Secret
	if err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: "cell-system", Name: "identity-platform"}, &s); err != nil {
		t.Fatal(err)
	}
	base := forward(t, "keycloak", 8080)
	resp, err := http.PostForm(base+"/realms/"+keycloak.Realm+"/protocol/openid-connect/token", url.Values{
		"grant_type": {"client_credentials"}, "client_id": {keycloak.PlatformClient}, "client_secret": {string(s.Data["token"])}})
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(readBody(t, resp)), &tok); err != nil || tok.AccessToken == "" {
		t.Fatalf("identity token: %v", err)
	}
	admin := func(method, path string, in any) string {
		raw, _ := json.Marshal(in)
		req, _ := http.NewRequest(method, base+"/admin/realms/"+keycloak.Realm+"/"+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		out := readBody(t, resp)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, out)
		}
		return out
	}
	var users []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(admin(http.MethodGet, "users?exact=true&username="+url.QueryEscape(username), nil)), &users); err != nil || len(users) != 1 {
		t.Fatalf("person %s at the identity: %v %v", username, users, err)
	}
	admin(http.MethodPut, "users/"+users[0].ID+"/reset-password", map[string]any{"type": "password", "value": password, "temporary": false})
}
