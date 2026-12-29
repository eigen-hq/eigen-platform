package api

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	fakecorev1 "k8s.io/client-go/kubernetes/typed/core/v1/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	shipped "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A person switches their assistant on with one consent (E-502, E-504):
// the API hands out the identity's sign-in, takes the code back only for
// that person, stores the sign-in as the copy's credential and records the
// install decided by the person; nobody installs it from the catalog, and
// nobody reads its logs or copies it.
func TestOwnAssistant(t *testing.T) {
	ctx := context.Background()
	hermes, err := os.ReadFile("../../catalog/hermes/manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.test"}}
	// The cell ships the assistants' settings empty (deploy/base/web.yaml).
	settings := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}}
	h := newHarness(t, cfg, settings)
	h.server.Catalog = fstest.MapFS{"notes/manifest.yaml": {Data: []byte(manifest)}, "hermes/manifest.yaml": {Data: hermes}}

	version := regexp.MustCompile(`(?m)^  version: "(.+)"`).FindSubmatch(hermes)
	if version == nil {
		t.Fatal("the catalog names no version of Hermes")
	}

	// Without the cell's own mail server it cannot be switched on, and the
	// card says why.
	code, body := h.do("GET", "/v0/me/assistant", "none", nil)
	if code != 200 || field(body, "state") != "off" || !strings.Contains(field(body, "unavailable").(string), "mail server") || field(body, "software") != "Hermes Agent "+string(version[1]) {
		t.Fatalf("without mail: %d %v", code, body)
	}
	// What it takes is what the catalog asks for it: 512Mi and 96Mi.
	if field(body, "memory") != "608 MB" {
		t.Errorf("the memory it takes: %v", field(body, "memory"))
	}
	if code, _ := h.do("POST", "/v0/me/assistant", "none", nil); code != 409 {
		t.Fatalf("switch on without mail: %d", code)
	}
	for _, o := range []client.Object{
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
			Data: map[string]string{"domain": "example.test", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus},
			Data: map[string]string{cell.ModelsStatusKey: `{"configured":true,"model":"anthropic/m1","providers":[{"name":"anthropic","provider":"anthropic","model":"m1"}]}`}},
	} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	// It talks by mail: someone who reads none here is asked for their
	// address first (E-953). An address of the cell's own that is no
	// mailbox of theirs is nobody's.
	ident := h.server.Identity.(*fakeIdentity)
	reads := func(email string) {
		ident.users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Email: email, Active: true}
	}
	for _, email := range []string{"", "none-user@example.test"} {
		reads(email)
		if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "needsAddress") != true || !strings.Contains(fmt.Sprint(field(body, "unavailable")), "where you read") {
			t.Fatalf("with the address %q: %d %v", email, code, body)
		}
		if code, body := h.do("POST", "/v0/me/assistant", "none", nil); code != 409 || field(body, "code") != "nowhere-to-write" || field(body, "next").([]any)[0].(map[string]any)["operation"] != "setMyMailAddress" {
			t.Fatalf("switch on with the address %q: %d %v", email, code, body)
		}
	}
	reads("mia@home.test")
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "unavailable") != nil || field(body, "needsAddress") != nil || field(body, "maxLimit") != 30.0 || field(body, "quietTo") != "07:00" {
		t.Fatalf("ready to switch on: %d %v", code, body)
	}

	// The catalog shows it per person and refuses to install it.
	if code, body := h.do("GET", "/v0/catalog/hermes", "admin", nil); code != 200 || field(body, "perPerson") != true {
		t.Fatalf("catalog entry: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/apps", "admin", map[string]any{"catalog": "hermes"}); code < 400 {
		t.Fatalf("install from the catalog: %d", code)
	}

	signin := func() url.Values {
		t.Helper()
		code, body := h.do("POST", "/v0/me/assistant", "none", nil)
		if code != 200 {
			t.Fatalf("switch on: %d %v", code, body)
		}
		u, err := url.Parse(field(body, "authorizeUrl").(string))
		if err != nil || u.Host != "auth.example.test" {
			t.Fatalf("authorize: %v %v", u, err)
		}
		q := u.Query()
		if q.Get("client_id") != keycloak.AssistantPrefix+"assistant-none-user" || q.Get("redirect_uri") != "https://console.example.test/assistant" ||
			q.Get("code_challenge_method") != "S256" || !strings.Contains(q.Get("scope"), "offline_access") || q.Get("login_hint") != "none-user" {
			t.Fatalf("authorize query: %v", q)
		}
		return q
	}

	// Someone else's consent, or a state that is not the person's, is refused.
	q := signin()
	if code, _ := h.do("POST", "/v0/me/assistant/signin", "viewer", map[string]any{"code": "code-viewer-user", "state": q.Get("state")}); code != 409 {
		t.Fatalf("another person's state: %d", code)
	}
	q = signin()
	if code, _ := h.do("POST", "/v0/me/assistant/signin", "none", map[string]any{"code": "code-viewer-user", "state": q.Get("state")}); code != 403 {
		t.Fatalf("another person's consent: %d", code)
	}
	if code, _ := h.do("POST", "/v0/me/assistant/signin", "none", map[string]any{"code": "code-none-user", "state": q.Get("state")}); code != 409 {
		t.Fatalf("a state used twice: %d", code)
	}
	// They agreed on the sign-in page and it went no further: nothing of
	// theirs is on, so nothing works in their name.
	ident.own[keycloak.AssistantPrefix+"assistant-none-user"] = "none-user"
	if code, body := h.do("GET", "/v0/me/assistants", "none", nil); code != 200 || strings.Contains(fmt.Sprint(body), "assistant-none-user") {
		t.Fatalf("at work without being switched on: %d %v", code, body)
	}

	// The browser may bring the code back to another API pod (E-620), and
	// hours later: the sign-in page takes their password then too.
	q = signin()
	later := h.pod()
	later.server.Now = func() time.Time { return h.server.now().Add(5 * time.Hour) }
	code, body = later.do("POST", "/v0/me/assistant/signin", "none", map[string]any{"code": "code-none-user", "state": q.Get("state")})
	if code != 200 || field(body, "state") != "starting" || field(body, "app") != "assistant-none-user" {
		t.Fatalf("signed in: %d %v", code, body)
	}
	var store corev1.Secret
	if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore("assistant-none-user", "none-user")}, &store); err != nil || string(store.Data["CELL_SIGNIN"]) != "refresh-none-user" {
		t.Fatalf("its sign-in: %v %v", err, store.Data)
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	installs := 0
	for _, cr := range crs.Items {
		if cr.Spec.App == "assistant-none-user" && cr.Spec.Action == "install" {
			installs++
			if cr.Spec.Approval.By != cellv1.PolicyPersonal || cr.Spec.Requester.Name != "none-user" ||
				!strings.Contains(string(cr.Spec.Patch.Raw), `"owner":"none-user"`) || !strings.Contains(string(cr.Spec.Patch.Raw), `"assistant":{}`) ||
				!strings.Contains(string(cr.Spec.Patch.Raw), `"title":"Mika"`) {
				t.Errorf("install: %+v %s", cr.Spec, cr.Spec.Patch.Raw)
			}
		}
	}
	if installs != 1 {
		t.Fatalf("%d installs", installs)
	}
	// Signing in again while it installs records no second install.
	q = signin()
	if code, body := h.do("POST", "/v0/me/assistant/signin", "none", map[string]any{"code": "code-none-user", "state": q.Get("state")}); code != 200 || field(body, "state") != "starting" {
		t.Fatalf("again while installing: %d %v", code, body)
	}

	// An install that fails says why, and the switch works again.
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	for _, cr := range crs.Items {
		cr.Status.Phase, cr.Status.Message = cellv1.RunFailed, "the image could not be pulled."
		if err := h.kube.Update(ctx, &cr); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "failed" || !strings.Contains(field(body, "why").(string), "image could not be pulled. Try again") {
		t.Fatalf("failed install: %d %v", code, body)
	}

	// The operator made it: it runs, and its person changes it.
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user"},
		Spec:   cellv1.AppSpec{Owner: "none-user", Assistant: &cellv1.AssistantSettings{}},
		Status: cellv1.AppStatus{Phase: cellv1.PhaseReady, Mail: &cellv1.MailStatus{Address: "assistant-none-user@example.test"}}}
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	for _, cr := range crs.Items {
		cr.Status.Phase = cellv1.RunSucceeded
		if err := h.kube.Update(ctx, &cr); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.kube.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	// Among their sign-ins it goes by the name they gave it.
	if code, body := h.do("GET", "/v0/me/assistants", "none", nil); code != 200 || field(body.([]any)[2], "name") != "assistant-none-user" {
		t.Errorf("their sign-ins: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "running" || field(body, "address") != "assistant-none-user@example.test" {
		t.Fatalf("running: %d %v", code, body)
	}
	// One from before people named theirs is called like the program: a new
	// sign-in gives it a name. A name that is none is refused before the sign-in.
	again := func(name, want string) {
		t.Helper()
		var called any
		if name != "" {
			called = map[string]any{"name": name}
		}
		code, body := h.do("POST", "/v0/me/assistant", "none", called)
		if code != 200 {
			t.Fatalf("sign in again as %q: %d %v", name, code, body)
		}
		u, err := url.Parse(field(body, "authorizeUrl").(string))
		if err != nil {
			t.Fatal(err)
		}
		if code, body := h.do("POST", "/v0/me/assistant/signin", "none", map[string]any{"code": "code-none-user", "state": u.Query().Get("state")}); code != 200 {
			t.Fatalf("signed in again as %q: %d %v", name, code, body)
		}
		var crs cellv1.ChangeRequestList
		if err := h.kube.List(ctx, &crs); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, cr := range crs.Items {
			if cr.Spec.Action == "update" && cr.Spec.App == app.Name {
				found = found || string(cr.Spec.Patch.Raw) == want && cr.Spec.Approval.By == cellv1.PolicyPersonal
				if err := h.kube.Delete(ctx, &cr); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !found {
			t.Errorf("signed in again as %q: no change %s", name, want)
		}
	}
	app.Spec.Title = "Hermes Agent"
	if err := h.kube.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	again("", `{"title":"Mika"}`)
	again("Ada", `{"title":"Ada"}`)
	if code, _ := h.do("POST", "/v0/me/assistant", "none", map[string]any{"name": "two\nlines"}); code != 400 {
		t.Errorf("a name on two lines: %d", code)
	}
	// Their address is gone: it sleeps, and says what wakes it.
	reads("")
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "noAddress" || field(body, "needsAddress") != true {
		t.Fatalf("without an address: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/assistants", "admin", nil); code != 200 || field(body, "people").([]any)[0].(map[string]any)["state"] != "noAddress" {
		t.Fatalf("everyone's without an address: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/me/mail-address", "none", nil); code != 200 || field(body, "assistant") != true {
		t.Fatalf("what taking the address out costs: %d %v", code, body)
	}
	reads("mia@home.test")
	// Signed out, it rests: an admin reads the same as its person.
	ident = h.server.Identity.(*fakeIdentity)
	client, its := keycloak.AssistantPrefix+"assistant-none-user", ""
	ident.mu.Lock()
	its, ident.own[client] = ident.own[client], ""
	ident.mu.Unlock()
	mine, body := h.do("GET", "/v0/me/assistant", "none", nil)
	if all, everyone := h.do("GET", "/v0/assistants", "admin", nil); mine != 200 || all != 200 || field(body, "state") != "signedOut" || field(nth(field(everyone, "people"), 0), "state") != "signedOut" {
		t.Fatalf("signed out: %d %v, %d %v", mine, body, all, everyone)
	}
	ident.mu.Lock()
	ident.own[client] = its
	ident.mu.Unlock()
	if code, body := h.do("PATCH", "/v0/me/assistant", "none", map[string]any{"limit": 31}); code != 400 {
		t.Fatalf("a limit above the admin's: %d %v", code, body)
	}
	// Nobody changes it past Your assistant: no reach, setting or image.
	if code, body := h.do("PATCH", "/v0/apps/assistant-none-user", "admin", map[string]any{"patch": map[string]any{"needs": map[string]any{"internet": true}}, "reason": "open it"}); code != 403 {
		t.Errorf("an admin opens its reach: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/assistant-none-user/restart", "admin", map[string]any{"reason": "stuck"}); code >= 300 {
		t.Errorf("an admin restarts it: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/apps", "admin", nil); code != 200 || strings.Contains(fmt.Sprint(body), "assistant-none-user") {
		t.Errorf("it shows among the apps: %v", body)
	}

	// A change of it is recorded, decided by its person; the operator
	// applies it within a minute.
	if code, body := h.do("PATCH", "/v0/me/assistant", "none", map[string]any{"paused": true, "limit": 2, "quietFrom": "21:30"}); code != 200 || field(body, "changing") != true {
		t.Fatalf("pause: %d %v", code, body)
	}
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	patched := false
	for _, cr := range crs.Items {
		if cr.Spec.Action == "update" && cr.Spec.App == app.Name {
			patched = cr.Spec.Approval.By == cellv1.PolicyPersonal && string(cr.Spec.Patch.Raw) == `{"assistant":{"limit":"2.00","paused":true,"quietFrom":"21:30","quietTo":"07:00"}}`
			if !patched {
				t.Errorf("update: %+v %s", cr.Spec, cr.Spec.Patch.Raw)
			}
			cr.Status.Phase = cellv1.RunSucceeded
			if err := h.kube.Update(ctx, &cr); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !patched {
		t.Fatal("no update recorded")
	}
	app.Spec.Assistant = &cellv1.AssistantSettings{Paused: true, Limit: "2.00", QuietFrom: "21:30", QuietTo: "07:00"}
	if err := h.kube.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "paused" || field(body, "limit") != 2.0 || field(body, "quietFrom") != "21:30" {
		t.Fatalf("paused: %d %v", code, body)
	}

	// An admin sees state and cost, never logs or a copy.
	if code, body := h.do("GET", "/v0/assistants", "admin", nil); code != 200 || len(field(body, "people").([]any)) != 1 || field(body, "people").([]any)[0].(map[string]any)["state"] != "paused" {
		t.Fatalf("everyone's: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/assistants", "viewer", nil); code != 403 {
		t.Fatalf("a viewer reads everyone's: %d", code)
	}
	if code, _ := h.do("GET", "/v0/apps/assistant-none-user/logs", "admin", nil); code != 403 {
		t.Fatalf("an admin reads its logs: %d", code)
	}
	// Nor a line of its log as a wish for the internet (E-491).
	if err := h.kube.Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none-user", Name: "assistant"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app"}}}}); err != nil {
		t.Fatal(err)
	}
	h.server.Pods.(*fakecorev1.FakeCoreV1).PrependReactor("get", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		return a.GetSubresource() == "log", &runtime.Unknown{Raw: []byte("my bank pin is 1234: lookup bank.example.com: no such host")}, nil
	})
	if code, body := h.do("GET", "/v0/apps/assistant-none-user/wishes", "admin", nil); code != 200 || len(body.([]any)) != 0 {
		t.Fatalf("an admin reads its log as wishes: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/assistants/settings", "admin", map[string]any{"off": true, "limit": 3, "quietFrom": "20:00", "quietTo": "07:00"}); code != 200 || field(body, "settings", "off") != true {
		t.Fatalf("switch off: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "stopped" || field(body, "maxLimit") != 3.0 {
		t.Fatalf("stopped: %d %v", code, body)
	}

	// Removing it deletes its client and records the removal with its data.
	if code, _ := h.do("DELETE", "/v0/me/assistant", "none", nil); code != 204 {
		t.Fatalf("remove: %d", code)
	}
	if _, ok := h.server.Identity.(*fakeIdentity).own[keycloak.AssistantPrefix+"assistant-none-user"]; ok {
		t.Error("its client stays")
	}
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	removed := false
	for _, cr := range crs.Items {
		removed = removed || cr.Spec.App == app.Name && cr.Spec.Action == "remove" && cr.Spec.DeleteData
	}
	if !removed {
		t.Error("no removal with its data")
	}
}

// What the next update window brings an assistant, its person may take at once
// (E-1607), once: it goes the way of the nightly one, with a backup first.
func TestUpdateOwnAssistantNow(t *testing.T) {
	ctx := context.Background()
	entries, err := shipped.Entries(shipped.FS)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(entries, func(e cellv1.App) bool { return e.Name == "hermes" })
	app := entries[i].DeepCopy()
	app.ObjectMeta = metav1.ObjectMeta{Name: "assistant-none-user", UID: "u-1", Generation: 3}
	app.Spec.Owner, app.Spec.Title, app.Spec.Assistant = "none-user", "Ada", &cellv1.AssistantSettings{}
	app.Spec.Source.Image.Files[0].Content = "the start script of an older release"
	app.Status = cellv1.AppStatus{Phase: cellv1.PhaseReady}
	h := newHarness(t, app, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.test"}})
	h.server.Catalog = shipped.FS
	update := func(want string) {
		t.Helper()
		if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || fmt.Sprint(field(body, "update")) != want {
			t.Fatalf("update, want %s: %d %v", want, code, body)
		}
	}
	// With no place for its backup it waits.
	update("<nil>")
	if err := h.kube.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus},
		Data: map[string]string{cell.BackupTargetStatusKey: `{"configured":true}`}}); err != nil {
		t.Fatal(err)
	}
	update("ready")
	for range 2 { // pressed twice, it is one update
		if code, body := h.do("POST", "/v0/me/assistant/update", "none", nil); code != 200 || field(body, "update") != "running" || field(body, "changing") != true {
			t.Fatalf("update now: %d %v", code, body)
		}
	}
	var crs cellv1.ChangeRequestList
	if err := h.kube.List(ctx, &crs); err != nil {
		t.Fatal(err)
	}
	if len(crs.Items) != 1 {
		t.Fatalf("%d changes", len(crs.Items))
	}
	cr := &crs.Items[0]
	next, _, err := cr.Spec.Next(app)
	if err != nil || !equality.Semantic.DeepEqual(next.Source, entries[i].Spec.Source) || next.Title != "Ada" || cr.Labels[cell.LabelUpdateForm] == "" ||
		cr.Spec.Approval.By != cellv1.PolicyPersonal || cr.Spec.ForAdmin(app) != "" || cr.Annotations[cellv1.AnnotationAppGeneration] != "3" {
		t.Errorf("change: %+v %v", cr, err)
	}
	// One that went back is not offered again.
	cr.Status.Phase = cellv1.RunRolledBack
	if err := h.kube.Update(ctx, cr); err != nil {
		t.Fatal(err)
	}
	update("<nil>")
	if code, _ := h.do("POST", "/v0/me/assistant/update", "none", nil); code != 409 {
		t.Errorf("nothing to update: %d", code)
	}
	if code, _ := h.do("POST", "/v0/me/assistant/update", "admin", nil); code != 404 {
		t.Errorf("someone without one: %d", code)
	}
}

// Without room an assistant says so, and its install ends when its person or
// an admin lets it go: it does not start by itself long after (E-1656).
func TestAssistantWithoutRoom(t *testing.T) {
	for what, end := range map[string]func(h *harness) error{
		"their own no": func(h *harness) error {
			if code, body := h.do("DELETE", "/v0/me/assistant", "none", nil); code != 204 {
				return fmt.Errorf("%d %v", code, body)
			}
			return nil
		},
		"their leaving": func(h *harness) error {
			_, _, err := h.server.takeOwnApps(t.Context(), &Caller{Username: "admin-user", Role: RoleAdmin}, "none-user")
			return err
		},
	} {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user-install-1"}, Spec: cellv1.ChangeRequestSpec{App: "assistant-none-user", Action: "install",
			Requester: cellv1.Requester{Kind: "Human", Name: "none-user"}, Approval: cellv1.Approval{Required: true, Decision: "Approved"}, Patch: &apiextensionsv1.JSON{Raw: []byte(`{"title":"Mika"}`)}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunPending, Code: cellv1.CodeNoRoom,
				Message: "Waits for room. It needs 896 MB of memory, and no machine has more than 200 MB free. It starts by itself once there is room."}}
		h := newHarness(t, cellConfigured(), cr)
		id, signin := h.server.Identity.(*fakeIdentity), keycloak.AssistantPrefix+cr.Spec.App
		id.own, id.slow = map[string]string{signin: "none-user"}, make(chan struct{})
		if code, body := h.do("GET", "/v0/me/assistant", "none", nil); code != 200 || field(body, "state") != "waiting" || field(body, "name") != "Mika" || !strings.HasPrefix(field(body, "why").(string), "It needs 896 MB") {
			t.Errorf("without room: %d %v", code, body)
		}
		if err := end(h); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if err := h.kube.Get(t.Context(), client.ObjectKeyFromObject(cr), cr); err != nil || cr.Spec.Approval.Decision != "Rejected" {
			t.Errorf("after %s its install still waits: %v", what, err)
		}
		if _, body := h.do("GET", "/v0/me/assistant", "none", nil); field(body, "state") != "off" {
			t.Errorf("after %s: %v", what, body)
		}
		// All of that without its sign-in, which takes its time to go (E-1660).
		close(id.slow)
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			id.mu.Lock()
			_, there := id.own[signin]
			id.mu.Unlock()
			if !there {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("after %s its sign-in stays", what)
			}
		}
	}
}

// A change of someone's own assistant says whose it is and, to them and
// admins, by the name they gave it: also once the assistant is gone.
func TestAssistantInChanges(t *testing.T) {
	change := func(name, app, action, patch string) *cellv1.ChangeRequest {
		cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: app, Action: action, Risk: "low", Requester: cellv1.Requester{Kind: "Human", Name: "tilda"}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded}}
		if patch != "" {
			cr.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(patch)}
		}
		return cr
	}
	h := newHarness(t,
		change("came", "assistant-tilda", "install", `{"title":"Mika","owner":"tilda","assistant":{}}`), change("went", "assistant-tilda", "remove", ""),
		change("old", "assistant-tom", "remove", ""), change("bot", "assistant-bot", "install", `{"title":"Helper"}`), change("wiki", "wiki", "remove", ""))
	want := map[string][2]any{"came": {"tilda", "Mika"}, "went": {"tilda", "Mika"}, "old": {"tom", nil}, "bot": {nil, nil}, "wiki": {nil, nil}}
	for _, role := range []string{"admin", "viewer"} {
		_, body := h.do("GET", "/v0/changes", role, nil)
		list, _ := body.([]any)
		if len(list) != len(want) {
			t.Fatalf("%s: %v", role, body)
		}
		for _, x := range list {
			w := want[field(x, "name").(string)]
			if role == "viewer" {
				w[1] = nil
			}
			if field(x, "assistantOf") != w[0] || field(x, "called") != w[1] {
				t.Errorf("%s reads %v", role, x)
			}
		}
		if _, one := h.do("GET", "/v0/changes/went", role, nil); field(one, "assistantOf") != "tilda" || (field(one, "called") == "Mika") != (role == "admin") {
			t.Errorf("%s opens %v", role, one)
		}
	}
}
