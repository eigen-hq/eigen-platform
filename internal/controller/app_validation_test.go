package controller

import (
	"context"
	"io/fs"
	"slices"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A restore test, a trial of an update and "Open as a copy" all start from
// CopySpec, and the schema takes what it makes of any app: of each one in the
// catalog, and of one that has everything a copy goes without (E-987).
func TestEveryAppCanBeCopied(t *testing.T) {
	ctx := context.Background()
	full := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "copied-full"}, Spec: cellv1.AppSpec{Version: "1",
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/x"}},
		Health: cellv1.Health{Path: "/"}, MCP: &cellv1.MCP{Path: "/mcp"}, SecondCopy: true, TraceModels: true,
		Connector: &cellv1.Connector{Name: "bookstack", Secret: "connector"},
		Access: cellv1.Access{Subdomain: "copied-full", Port: 80, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}},
			Domain: "www.example.com", Aliases: []string{"example.com"}, AppTools: []cellv1.AppTools{{App: "wiki"}},
			Ports:   []cellv1.Port{{Name: "ssh", Port: 2222}},
			Hosts:   []cellv1.Host{{Name: "files", Subdomain: "copied-files"}},
			Clients: []cellv1.Client{{Name: "phone", RedirectURIs: []string{"com.example.phone:/cb"}}}},
		Needs: cellv1.Needs{Secrets: []string{"connector"}, Context: true, Bucket: true, BucketPublic: true, Mail: true, SharedMailboxes: true, Mailboxes: true, Turn: true,
			Optional: []string{"mail", "mailboxes", "turn"}, SFU: &cellv1.SFU{}, Traces: &cellv1.Traces{Path: "/v1/traces"}}}}
	apps := []cellv1.App{full}
	files, err := fs.Glob(catalog.FS, "*/manifest.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("manifests %v: %v", files, err)
	}
	for _, f := range files {
		raw, err := fs.ReadFile(catalog.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		var app cellv1.App
		if err := yaml.UnmarshalStrict(raw, &app); err != nil {
			t.Fatal(err)
		}
		apps = append(apps, app)
	}
	for _, app := range apps {
		// A personal assistant has no copy, and neither has an app on a shared database.
		if app.Annotations[cellv1.AnnotationPerPerson] != "" || app.Spec.Needs.SharedDatabase != "" {
			continue
		}
		optional := slices.Clone(app.Spec.Needs.Optional)
		if err := k8s.Create(ctx, app.DeepCopy(), client.DryRunAll); err != nil {
			t.Errorf("%s itself: %v", app.Name, err)
			continue
		}
		cp := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: app.Name + restoreTestSuffix}, Spec: app.CopySpec(app.Name+"-1", restoreTestSuffix, "restore test")}
		if err := k8s.Create(ctx, cp, client.DryRunAll); err != nil {
			t.Errorf("a copy of %s: %v", app.Name, err)
		}
		// It starts: each value its settings name is there, though it goes
		// without some of what its original has (E-1249).
		has := cp.Values()
		if err := (&AppReconciler{Client: fakeClient(k8s.Scheme(), app.DeepCopy())}).copyWithout(ctx, cp, has); err != nil {
			t.Errorf("a copy of %s: %v", app.Name, err)
		}
		if _, err := cell.Render(app.Spec.Source, has); err != nil {
			t.Errorf("a copy of %s does not start: %v", app.Name, err)
		}
		if b, _ := has["bucket"].(map[string]any); app.Spec.Needs.BucketPublic && b["publicUrl"] != b["url"] {
			t.Errorf("a copy of %s keeps its files at %v", app.Name, b["publicUrl"])
		}
		if !slices.Equal(app.Spec.Needs.Optional, optional) {
			t.Errorf("copying %s changed it: optional %v, was %v", app.Name, app.Spec.Needs.Optional, optional)
		}
	}
}

// The API refuses manifest fields the operator turns into addresses or
// names when they would point elsewhere or break a reconcile: a health path
// or redirect path with a host part, a secret name that is no Secret name.
func TestAppFieldValidation(t *testing.T) {
	ctx := context.Background()
	base := func(name string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Version: "1",
			Access: cellv1.Access{Subdomain: name, Port: 80, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/oidc/callback"}}},
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/x"}},
			Health: cellv1.Health{Path: "/status.php"}}}
	}
	cases := []struct {
		name   string
		change func(*cellv1.App)
		ok     bool
	}{
		{"valid", func(*cellv1.App) {}, true},
		{"health-host", func(a *cellv1.App) { a.Spec.Health.Path = "@x/" }, false},
		{"health-no-slash", func(a *cellv1.App) { a.Spec.Health.Path = "x/health" }, false},
		{"redirect-host", func(a *cellv1.App) { a.Spec.Access.Auth.RedirectPaths = []string{"@x/cb"} }, false},
		{"redirect-wildcard", func(a *cellv1.App) { a.Spec.Access.Auth.RedirectPaths = []string{"/*"} }, false},
		{"secret-ok", func(a *cellv1.App) { a.Spec.Needs.Secrets = []string{"appkey", "jwt2"} }, true},
		{"secret-name", func(a *cellv1.App) { a.Spec.Needs.Secrets = []string{"My_Key"} }, false},
		{"secret-hyphen", func(a *cellv1.App) { a.Spec.Needs.Secrets = []string{"app-key"} }, false},
		// Only a need the app declares is optional (E-444, E-987).
		{"optional-all", func(a *cellv1.App) {
			a.Spec.Needs.Mail, a.Spec.Needs.Turn, a.Spec.Needs.Mailboxes = true, true, true
			a.Spec.Needs.Optional = []string{"mail", "turn", "mailboxes"}
		}, true},
		{"optional-mailboxes", func(a *cellv1.App) {
			a.Spec.Needs.Mailboxes, a.Spec.Needs.Optional = true, []string{"mailboxes"}
		}, true},
		{"optional-undeclared", func(a *cellv1.App) {
			a.Spec.Needs.Mail, a.Spec.Needs.Optional = true, []string{"mailboxes"}
		}, false},
		{"mount-relative", func(a *cellv1.App) {
			a.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "data"}}
		}, false},
		{"file-relative", func(a *cellv1.App) { a.Spec.Source.Image.Files = []cellv1.File{{Path: "etc/x.conf", Content: "x"}} }, false},
		// A device in the office: an IPv4 address, a range or its full name,
		// named by a person (E-419, E-424).
		{"office", func(a *cellv1.App) {
			a.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "192.168.1.20", Port: 445, Purpose: "Office file server"}, {Address: "10.1.0.0/16", Purpose: "Office network"}}
		}, true},
		{"office-unnamed", func(a *cellv1.App) { a.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "192.168.1.20", Port: 445}} }, false},
		{"office-name", func(a *cellv1.App) {
			a.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "nas.office.lan", Port: 445, Purpose: "NAS"}}
		}, true},
		// Events need an operation to read what changed with (E-495).
		{"events", func(a *cellv1.App) {
			a.Spec.Access.PlatformAPI, a.Spec.Access.PlatformEvents = []string{"getMyRequest"}, &cellv1.PlatformEvents{Path: "/hooks/platform"}
		}, true},
		{"events-alone", func(a *cellv1.App) { a.Spec.Access.PlatformEvents = &cellv1.PlatformEvents{Path: "/hooks"} }, false},
		{"events-host", func(a *cellv1.App) {
			a.Spec.Access.PlatformAPI, a.Spec.Access.PlatformEvents = []string{"getMyRequest"}, &cellv1.PlatformEvents{Path: "@x/hooks"}
		}, false},
		// From where it opens (E-528): the company network's limit covers
		// the web alone, the cell login turns away an app's own clients.
		{"reach-network", func(a *cellv1.App) { a.Spec.Access.Reach = "network" }, true},
		{"reach-network-ports", func(a *cellv1.App) {
			a.Spec.Access.Reach, a.Spec.Access.Ports = "network", []cellv1.Port{{Name: "ssh", Port: 2222}}
		}, false},
		{"reach-network-tcp", func(a *cellv1.App) {
			a.Spec.Access.Reach, a.Spec.Access.Hosts = "network", []cellv1.Host{{Name: "turn", Subdomain: "turn-x", Kind: "tcp"}}
		}, false},
		{"reach-signed-in-clients", func(a *cellv1.App) {
			a.Spec.Access.Reach, a.Spec.Access.Clients = "signedIn", []cellv1.Client{{Name: "phone", RedirectURIs: []string{"/cb"}}}
		}, false},
		{"reach-unknown", func(a *cellv1.App) { a.Spec.Access.Reach = "internet" }, false},
		{"office-no-dot", func(a *cellv1.App) {
			a.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "nas", Port: 445, Purpose: "NAS"}}
		}, false},
		{"office-upper", func(a *cellv1.App) {
			a.Spec.Needs.Outbound = []cellv1.Outbound{{Address: "NAS.office.lan", Port: 445, Purpose: "NAS"}}
		}, false},
	}
	for _, c := range cases {
		app := base("valid-" + c.name)
		c.change(app)
		err := k8s.Create(ctx, app)
		if err == nil {
			t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
		}
		if (err == nil) != c.ok {
			t.Errorf("%s: ok %v, got %v", c.name, c.ok, err)
		}
	}
}
