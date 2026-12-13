package controller

import (
	"fmt"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// On a cell with a wildcard certificate an app asks for none of its own:
// its routes name no Secret, so the ingress serves the wildcard; an own
// domain keeps its certificate (E-422), as does a host's own name (E-442).
func TestOnWildcard(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "git"}, Spec: cellv1.AppSpec{Access: cellv1.Access{Port: 3000, Auth: cellv1.Auth{Mode: "proxy"}}}}
	ssh := extraHost{Host: cellv1.Host{Name: "ssh", Subdomain: "ssh-git", Kind: "tcp", Port: 22}, FQDN: "ssh-git.cell.example", Service: "git", Own: "ssh.example.com"}
	objs := append(ingress(app, "git.cell.example", "git", []extraHost{ssh}, "git.example.com", nil, cell.UnderAttack{}, false),
		loginProxyObjects(app, "git.cell.example", "git.example.com", "auth.cell.example")...)
	objs = onWildcard(app, objs)
	ingresses, tcp := 0, 0
	for _, o := range objs {
		switch o := o.(type) {
		case *networkingv1.Ingress:
			ingresses++
			if len(o.Spec.TLS) != 2 || o.Spec.TLS[0].SecretName != "" || o.Spec.TLS[1].SecretName != domainCert(app, "git.example.com") {
				t.Errorf("ingress %s: tls %+v", o.Name, o.Spec.TLS)
			}
		case *unstructured.Unstructured:
			if o.GetKind() == "Certificate" {
				t.Errorf("certificate %s asked for", o.GetName())
			}
			if o.GetKind() == "IngressRouteTCP" {
				tcp++
				tls, _, _ := unstructured.NestedMap(o.Object, "spec", "tls")
				want := map[string]any{}
				if o.GetName() == hostRoutes+"-ssh" {
					want = map[string]any{"secretName": domainCert(app, "ssh.example.com")}
				}
				if fmt.Sprint(tls) != fmt.Sprint(want) {
					t.Errorf("tcp route %s names %v", o.GetName(), tls)
				}
			}
		}
	}
	if ingresses != 2 || tcp != 2 {
		t.Fatalf("routes lost: %d ingresses, %d tcp routes", ingresses, tcp)
	}
}
