package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

func (f *fakeIdentity) SignedIn(context.Context, []string, time.Time) (map[string][]string, error) {
	return f.signedIn, nil
}

// What to do about two apps for one job follows from the platform's own
// numbers (E-464): nobody is told to remove an app that does more, that
// people use, or whose use is not known.
func TestOverlapAdvice(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	app := func(name, basis string, signed, days int, who string, ids ...string) mapApp {
		a := mapApp{App: name, Title: name, readJobs: readJobs{Basis: basis, Capabilities: jobsOf(ids)},
			Use: appUse{InstalledAt: now.AddDate(0, 0, -days), who: map[string]bool{}}}
		for _, p := range strings.Fields(who) {
			a.Use.who[p] = true
		}
		a.Use.MayOpen = new(len(a.Use.who))
		if signed >= 0 {
			a.Use.SignedIn = &signed
		} else {
			a.Use.Unknown, a.Use.Open = "it has no sign-in with the cell's accounts", true
		}
		return a
	}
	for name, tc := range map[string]struct {
		apps         []mapApp
		jobs, keep   string
		advice, says string
	}{
		"nobody uses it":       {[]mapApp{app("a", fromSource, 5, 90, "x y", "wiki"), app("b", fromCatalog, 0, 90, "x", "wiki")}, "wiki", "a", adviseRemove, "Nobody signed in to it within 30 days."},
		"new, so not unused":   {[]mapApp{app("a", fromSource, 5, 90, "x y", "wiki"), app("b", fromSource, 0, 5, "x", "wiki")}, "wiki", "a", adviseMerge, "here for less than 30 days"},
		"use is not known":     {[]mapApp{app("a", fromSource, 5, 90, "x y", "wiki"), app("b", fromSource, -1, 90, "", "wiki")}, "wiki", "a", adviseMerge, "Ask around first"},
		"it does more":         {[]mapApp{app("a", fromCatalog, 5, 90, "x y", "wiki"), app("b", fromSource, 0, 90, "x", "wiki", "notes")}, "wiki", "a", adviseAgree, "Notes and shared drafts"},
		"others would lose it": {[]mapApp{app("a", fromCatalog, 5, 90, "x y", "wiki"), app("b", fromSource, 1, 90, "x z", "wiki")}, "wiki", "a", adviseMerge, "1 person who may open it may not open a yet."},
		"several jobs at once": {[]mapApp{app("a", fromCatalog, 5, 90, "x y", "calendar", "contacts"), app("b", fromSource, 1, 90, "x", "calendar", "contacts")}, "calendar contacts", "a", adviseMerge, "a does every job it does."},
	} {
		got := overlaps(tc.apps, now)
		if len(got) != 1 || strings.Join(got[0].Capabilities, " ") != tc.jobs || got[0].Keep != tc.keep || len(got[0].Why) == 0 || len(got[0].Others) != 1 ||
			got[0].Others[0].Advice != tc.advice || !strings.Contains(strings.Join(got[0].Others[0].Why, " "), tc.says) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := overlaps([]mapApp{app("a", fromSource, 1, 9, "x", "wiki"), app("b", fromSource, 1, 9, "x", "notes")}, now); len(got) != 0 {
		t.Errorf("different jobs overlap: %+v", got)
	}
}

// The packer picks only from the list, each pick with a file its source
// has; what an admin says wins over it and stays when a later version is
// read, but not for a later app of the same name.
func TestWhatAnAppIsFor(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(&registryFake{manifests: map[string][]byte{}})
	t.Cleanup(srv.Close)
	reg := &oci.Registry{URL: srv.URL, Password: "password-of-16-chars"}
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "./README.md", Mode: 0o644, Size: 4, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("wiki"))
	_ = tw.Close()
	_ = gz.Close()
	ref, err := reg.PushSource(ctx, "sources/dep-shop", "dep-shop", oci.SourceType, oci.MediaTarGz, &archive, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	app := installed("shop", "proxy")
	app.UID = types.UID("shop-1")
	first := understoodDeploy("dep-shop")
	first.Status.Source, first.Status.AppUID, first.Status.Task = &cellv1.DeploySource{Artifact: ref}, "shop-1", "dep-shop-pack"
	later := understoodDeploy("dep-later")
	later.CreationTimestamp, later.Status.AppUID = metav1.NewTime(time.Now().Add(time.Hour)), "shop-1"
	later.Spec.Capabilities = &cellv1.AppCapabilities{Picks: []cellv1.CapabilityPick{{Capability: "shop"}, {Capability: "gone-since"}}}
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "dep-shop-pack"},
		Spec:   cellv1.TaskSpec{Kind: "package", App: "shop", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}},
		Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	said := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Capabilities}}
	h := newHarness(t, app, first, task, said)
	h.server.Registry, h.agentTask = reg, task.Name

	put := func(who, path string, body any) (int, any) { t.Helper(); return h.do("PUT", path, who, body) }
	pick := func(id, file string) map[string]any {
		return map[string]any{"capabilities": []map[string]any{{"capability": id, "file": file}}}
	}
	for name, req := range map[string]map[string]any{
		"not on the list": pick("cooking", "README.md"),
		"no such file":    pick("wiki", "docs/WHAT.md"),
		"no file":         pick("wiki", ""),
		"twice":           {"capabilities": []map[string]any{{"capability": "wiki", "file": "README.md"}, {"capability": "wiki", "file": "README.md"}}},
		"an empty gap":    {"capabilities": []any{}, "gaps": []map[string]any{{"what": " ", "file": "README.md"}}},
	} {
		if code, body := put("agent", "/v0/deploys/dep-shop/capabilities", req); code != 400 {
			t.Errorf("%s: %d %v", name, code, body)
		}
	}
	// An admin corrects the app's jobs, not the packer's reading.
	if code, body := put("admin", "/v0/deploys/dep-shop/capabilities", pick("wiki", "README.md")); code != 403 {
		t.Errorf("an admin as the packer: %d %v", code, body)
	}
	good := pick("wiki", "./README.md")
	good["gaps"] = []map[string]any{{"what": "plans routes", "file": "README.md"}}
	if code, body := put("agent", "/v0/deploys/dep-shop/capabilities", good); code != 200 || field(body, "purpose", "basis") != fromSource ||
		field(nth(field(body, "purpose", "capabilities"), 0), "file") != "README.md" {
		t.Fatalf("a pick: %d %v", code, body)
	}

	mapped := func() any {
		t.Helper()
		code, body := h.do("GET", "/v0/capabilities", "admin", nil)
		if code != 200 || len(field(body, "apps").([]any)) != 1 {
			t.Fatalf("the map: %d %v", code, body)
		}
		return nth(field(body, "apps"), 0)
	}
	jobs := func(v any) string {
		var out []string
		for _, p := range field(v, "capabilities").([]any) {
			out = append(out, field(p, "capability").(string))
		}
		return strings.Join(out, " ")
	}
	if a := mapped(); jobs(a) != "wiki" || field(nth(field(a, "gaps"), 0), "what") != "plans routes" {
		t.Errorf("read: %v", a)
	}
	for _, who := range []string{"agent", "viewer", "app:shop"} {
		if code, _ := put(who, "/v0/apps/shop/capabilities", map[string]any{"capabilities": []string{"notes"}}); code != 403 {
			t.Errorf("%s corrected what an app is for: %d", who, code)
		}
	}
	if code, body := put("admin", "/v0/apps/shop/capabilities", map[string]any{"capabilities": []string{"notes", "forms"}}); code != 200 || field(body, "by") != "admin-user" {
		t.Fatalf("a correction: %d %v", code, body)
	}
	if code, _ := put("admin", "/v0/apps/shop/capabilities", map[string]any{"capabilities": []string{"cooking"}}); code != 400 {
		t.Errorf("a correction off the list: %d", code)
	}
	if err := h.kube.Create(ctx, later); err != nil {
		t.Fatal(err)
	}
	if a := mapped(); jobs(a) != "notes forms" || field(a, "basis") != fromPerson || len(field(a, "read").([]any)) != 1 || field(nth(field(a, "read"), 0), "capability") != "shop" {
		t.Errorf("after the next reading: %v", a)
	}
	if code, body := h.do("DELETE", "/v0/apps/shop/capabilities", "admin", nil); code != 200 || field(body, "basis") == fromPerson {
		t.Errorf("back to the reading: %d %v", code, body)
	}
}

// "There is an app for that" names only apps the person may open, also when
// an agent asks for them.
func TestAppForThat(t *testing.T) {
	wiki, pay := installed("handbook", "oidc"), installed("payroll", "oidc")
	wiki.Spec.Title, pay.Spec.Title = "Handbook", "Payroll"
	wiki.UID, pay.UID = "w", "p"
	read := func(name, uid, id string) *cellv1.Deploy {
		d := understoodDeploy(name)
		d.Status.AppUID = uid
		d.Spec.Capabilities = &cellv1.AppCapabilities{Picks: []cellv1.CapabilityPick{{Capability: id, File: "README.md"}}}
		return d
	}
	ask := func(name string, r cellv1.Requester) *cellv1.Task {
		return &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{assistantAnnotation: "false"}},
			Spec: cellv1.TaskSpec{Kind: "ask", Requester: r}, Status: cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}}
	}
	about := ask("app-ask", cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"})
	about.Spec.App = "payroll"
	h := newHarness(t, wiki, pay, read("dep-w", "w", "wiki"), read("dep-p", "p", "staff"),
		ask("viewer-ask", cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}), ask("own-ask", cellv1.Requester{Kind: "Operator"}), about)
	id := h.server.Identity.(*fakeIdentity)
	id.users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true, Groups: []string{GroupViewers}}
	id.access = map[[2]string]bool{{"admin-user", "handbook"}: true, {"admin-user", "payroll"}: true, {"viewer-user", "handbook"}: true}
	names := func(who, q string) string {
		t.Helper()
		code, body := h.do("GET", "/v0/me/apps?for="+q, who, nil)
		if code != 200 {
			t.Fatalf("%s asks for %q: %d %v", who, q, code, body)
		}
		var out []string
		for _, a := range body.([]any) {
			n := field(a, "name").(string)
			if field(a, "closed") == true { // it is there, but not for them (E-937)
				n += "(closed)"
			}
			out = append(out, n)
		}
		return strings.Join(out, " ")
	}
	for _, tc := range []struct{ who, q, want string }{
		{"admin", "", "handbook payroll"}, {"admin", "confluence", "handbook"}, {"admin", "human+resources", "payroll"}, {"admin", "invoices", ""},
		{"admin", "where+is+the+Payroll", "payroll"}, {"viewer", "human+resources", "payroll(closed)"}, {"viewer", "a+wiki", "handbook"}, {"viewer", "", "handbook"},
	} {
		if got := names(tc.who, tc.q); got != tc.want {
			t.Errorf("%s asks for %q: %q, want %q", tc.who, tc.q, got, tc.want)
		}
	}
	// Before a second app comes in, an admin hears of every one, also of one
	// they may not open themselves.
	delete(id.access, [2]string{"admin-user", "payroll"})
	if code, body := h.do("GET", "/v0/apps?for=personio", "admin", nil); code != 200 || len(body.([]any)) != 1 || field(nth(body, 0), "name") != "payroll" {
		t.Errorf("the apps that do a job: %d %v", code, body)
	}
	// A viewer reads what an app is for, not which file of its source shows it.
	for _, path := range []string{"/v0/apps/handbook", "/v0/apps?for=wiki", "/v0/me/apps?for=wiki"} {
		for who, sees := range map[string]bool{"admin": true, "viewer": false} {
			if code, body := h.do("GET", path, who, nil); code != 200 || !strings.Contains(fmt.Sprint(body), "wiki") || strings.Contains(fmt.Sprint(body), "README.md") != sees {
				t.Errorf("%s reads %s: %d %v", who, path, code, body)
			}
		}
	}
	h.agentTask = "viewer-ask"
	if got := names("agent", "human+resources") + " " + names("agent", "wiki"); got != "payroll(closed) handbook" {
		t.Errorf("an agent in a viewer's task finds %q", got)
	}
	if code, _ := h.do("GET", "/v0/capabilities", "agent", nil); code != 403 {
		t.Errorf("the whole map in a viewer's task: %d", code)
	}
	h.agentTask = "app-ask"
	for _, path := range []string{"/v0/me/apps?for=wiki", "/v0/capabilities"} {
		if code, _ := h.do("GET", path, "agent", nil); code != 200 {
			t.Errorf("%s in a conversation about one app: %d", path, code)
		}
	}
	h.agentTask = "own-ask"
	if code, _ := h.do("GET", "/v0/me/apps", "agent", nil); code != 403 {
		t.Errorf("a task for no person: %d", code)
	}
}

// An app of the catalog's image does what the catalog says, in any version.
func TestCatalogAppsCarryTheirJobs(t *testing.T) {
	entry := installed("wiki", "oidc")
	entry.Annotations = map[string]string{cellv1.AnnotationCapabilities: "wiki, notes"}
	app := installed("our-wiki", "oidc")
	app.Spec.Source.Image.Repository, app.Spec.Version = "docker.io/example/notes", "7"
	if j := readingOf(app, []cellv1.App{*entry}, nil); j.Basis != fromCatalog || !slices.Equal(j.ids(), []string{"wiki", "notes"}) {
		t.Errorf("read %+v", j)
	}
	app.Spec.Source.Image.Repository = "example/other"
	if j := readingOf(app, []cellv1.App{*entry}, nil); j.Basis != fromNobody || len(j.ids()) != 0 {
		t.Errorf("another image: %+v", j)
	}
}

// An app is found by a word of its title, every one that has it (E-845);
// one closed to the caller is marked so and names no address (E-937).
func TestAppByItsTitle(t *testing.T) {
	titled := func(name, title, owner string) *cellv1.App {
		a := installed(name, "oidc")
		a.Spec.Title, a.Spec.Owner = title, owner
		return a
	}
	h := newHarness(t, titled("shop", "E2E notes", ""), titled("board", "Sales Notes", ""), titled("mine", "My notes", "admin-user"), titled("crm", "Customers", ""))
	h.server.Identity.(*fakeIdentity).access = map[[2]string]bool{{"viewer-user", "board"}: true, {"viewer-user", "crm"}: true}
	for _, tc := range []struct{ who, path, q, want string }{
		{"admin", "/v0/apps", "notes", "board mine shop"}, {"admin", "/v0/apps", "e2e+notes", "shop"}, {"admin", "/v0/apps", "the+sales+app", "board"},
		{"admin", "/v0/apps", "invoicing+notes", ""}, {"viewer", "/v0/me/apps", "notes", "board shop(closed)"},
	} {
		code, body := h.do("GET", tc.path+"?for="+tc.q, tc.who, nil)
		var got []string
		if code == 200 {
			for _, a := range body.([]any) {
				n := field(a, "name").(string)
				if field(a, "closed") == true && field(a, "url") == nil {
					n += "(closed)"
				}
				got = append(got, n)
			}
		}
		if slices.Sort(got); code != 200 || strings.Join(got, " ") != tc.want {
			t.Errorf("%s %s?for=%s: %d %v, want %s", tc.who, tc.path, tc.q, code, got, tc.want)
		}
	}
	// An agent looks with words of its own: what the person called by its
	// name is there all the same (E-945).
	h.server.Identity.(*fakeIdentity).users["viewer-user"] = keycloak.User{UID: "uid-viewer-user", Username: "viewer-user", Active: true}
	talk := pendingTask("talk")
	talk.UID = "u-talk"
	talk.Spec = cellv1.TaskSpec{Kind: "ask", Input: "Ich brauche E2E Notes für eine Umfrage im Team", Requester: cellv1.Requester{Kind: "Human", Name: "viewer-user", ID: "uid-viewer-user"}}
	talk.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	if err := h.kube.Create(context.Background(), talk); err != nil {
		t.Fatal(err)
	}
	h.agentTask = "talk"
	for _, q := range []string{"?for=survey+poll", ""} {
		_, body := h.do("GET", "/v0/me/apps"+q, "agent", nil)
		if got := jsonOf(body); !strings.Contains(got, `"name":"shop"`) || !strings.Contains(got, `"closed":true`) || strings.Contains(got, "My notes") {
			t.Errorf("the app they named%s: %s", q, got)
		}
	}
	if code, body := h.do("POST", "/v0/operations/findSoftware", "agent", map[string]any{"query": map[string]any{"for": "survey poll"}}); code != 200 || field(nth(field(body, "items"), 0), "name") != "shop" || field(nth(field(body, "items"), 0), "state") != "closed" {
		t.Errorf("software they named: %d %v", code, body)
	}
}
