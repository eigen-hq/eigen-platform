package controller

import (
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// On a cell with a wildcard certificate an app asks for none of its own:
// its routes name no Secret, so the ingress serves the wildcard; an own
// domain keeps its certificate (E-422).
func TestOnWildcard(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "git"}, Spec: cellv1.AppSpec{Access: cellv1.Access{Port: 3000, Auth: cellv1.Auth{Mode: "proxy"}}}}
	ssh := extraHost{Host: cellv1.Host{Name: "ssh", Subdomain: "ssh-git", Kind: "tcp", Port: 22}, FQDN: "ssh-git.cell.example", Service: "git"}
	objs := append(ingress(app, "git.cell.example", "git", []extraHost{ssh}, "git.example.com"),
		loginProxyObjects(app, "git.cell.example", "git.example.com", "auth.cell.example")...)
	objs = onWildcard(app, objs)
	ingresses := 0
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
				if tls, _, _ := unstructured.NestedMap(o.Object, "spec", "tls"); len(tls) != 0 {
					t.Errorf("tcp route names %v", tls)
				}
			}
		}
	}
	if ingresses != 2 || !hasKind(objs, "IngressRouteTCP") {
		t.Fatalf("routes lost: %d ingresses", ingresses)
	}
}

func hasKind(objs []client.Object, kind string) bool {
	for _, o := range objs {
		if u, ok := o.(*unstructured.Unstructured); ok && u.GetKind() == kind {
			return true
		}
	}
	return false
}
