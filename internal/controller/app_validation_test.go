package controller

import (
	"context"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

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
