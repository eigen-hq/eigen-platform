package controller

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// standing lists what stands in the app's namespace, or what names the app in
// any other: of every kind the API server knows, as "Kind/name". What an
// object owns goes with it.
func standing(t *testing.T, app *cellv1.App, elsewhere bool) []string {
	t.Helper()
	lists, err := discovery.NewDiscoveryClientForConfigOrDie(restCfg).ServerPreferredNamespacedResources()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, l := range lists {
		gv, err := schema.ParseGroupVersion(l.GroupVersion)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range l.APIResources {
			// Kubernetes' own of any namespace, and what tells of others.
			if !slices.Contains(k.Verbs, "list") || k.Kind == "Event" || k.Kind == "EndpointSlice" || k.Kind == "Endpoints" {
				continue
			}
			u := &unstructured.UnstructuredList{}
			u.SetGroupVersionKind(gv.WithKind(k.Kind + "List"))
			if err := k8s.List(context.Background(), u); err != nil {
				t.Fatalf("%s: %v", k.Kind, err)
			}
			for _, o := range u.Items {
				if at := o.GetNamespace() == Namespace(app.Name); at == elsewhere || len(o.GetOwnerReferences()) > 0 || o.GetDeletionTimestamp() != nil { // a disk on its way goes with its pod, which runs nowhere here
					continue
				}
				raw, err := o.MarshalJSON()
				if err != nil {
					t.Fatal(err)
				}
				if !elsewhere || strings.Contains(string(raw), app.Name) {
					found[k.Kind+"/"+o.GetName()] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// An app that has all an app can have goes, and only its data stays, with
// what is needed to read it (E-1462). What an install learns to make and a
// removal does not know shows up here.
func TestARemovedAppLeavesItsData(t *testing.T) {
	SFUImage, ConnectorImage, AnubisImage, CacheImage = "livekit:test", "platform:test", "anubis:test", "valkey:test"
	data := []cellv1.Volume{{Name: "data", MountPath: "/data", Size: resource.MustParse("1Gi")}}
	own := plainSpec("everything")
	own.Source.Image.Files = []cellv1.File{{Path: "/hooks/setup.sh", Content: "echo"}}
	own.MCP = &cellv1.MCP{Path: "/mcp"}
	own.Connector = &cellv1.Connector{Name: "bookstack", Secret: "connector"}
	own.Access = cellv1.Access{Subdomain: "everything", Port: 80, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}},
		Domain: "everything.example.org", Aliases: []string{"www.everything.example.org"},
		Ports: []cellv1.Port{{Name: "ssh", Port: 2244}},
		Hosts: []cellv1.Host{{Name: "files", Subdomain: "everything-files"},
			{Name: "broker", Subdomain: "everything-broker", Kind: "tcp", Port: 8883, Domain: "broker.everything.example.org"}},
		Clients: []cellv1.Client{{Name: "phone", RedirectURIs: []string{"com.example.phone:/cb"}}},
		Groups:  []string{"sales"}, PlatformAPI: []string{"whoami"}, PlatformEvents: &cellv1.PlatformEvents{Path: "/events"}, AppTools: []cellv1.AppTools{{App: "wiki"}}, APIDocs: "/openapi.json"}
	own.Needs = cellv1.Needs{Secrets: []string{"connector"}, Context: true, Turn: true, SFU: &cellv1.SFU{}, Certificate: true,
		Mail: true, Mailboxes: true, SharedMailboxes: true, Optional: []string{"turn", "mail", "mailboxes"}, Bucket: true, BucketPublic: true, MalwareScan: true, Speech: true, Traces: &cellv1.Traces{Path: "/v1/traces"},
		Models:   []cellv1.AppModel{{Name: "default", Model: "cell-qwen"}},
		Cache:    &cellv1.Cache{Memory: resource.MustParse("64Mi")},
		Database: &cellv1.Database{Engine: "mariadb", Size: resource.MustParse("1Gi")},
		Computer: &cellv1.Computer{},
		Volumes:  data}
	own.Rules = []cellv1.Rule{{Name: "erp", Direction: "out", Effect: "allow", When: []cellv1.Match{{Names: []string{"erp.example.com"}}}}}
	for _, name := range []string{own.Access.Domain, own.Access.Aliases[0], own.Access.Hosts[1].Domain} {
		dns.Store(name, []string{"192.0.2.10"})
	}
	proxied := plainSpec("fronted")
	proxied.Access.Auth.Mode, proxied.Access.Reach = "proxy", "network"
	proxied.Rules = []cellv1.Rule{{Name: "slow", Effect: "limit", Limit: &cellv1.VisitorLimit{PerMinute: 10}}, {Name: "bots", Effect: "check"}}
	proxied.Needs = cellv1.Needs{Volumes: data, Database: &cellv1.Database{Engine: "postgres"}, Credentials: []cellv1.Credential{{Name: "TOKEN", Optional: true}},
		Outbound: []cellv1.Outbound{{Port: 993, Purpose: "its mail provider"}}, Internet: ptr(true), Bandwidth: 20}
	chart := plainSpec("charted")
	chart.Source = cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://charts.example.org", Chart: "wiki", Version: "2.0.0"}}
	chart.Access.Service, chart.Access.Limits = "wiki-web", []cellv1.RouteLimit{{Path: "/api", PerMinute: 10}}
	// Something new an app can ask for belongs into one of the three. A
	// database of others is in TestSharedMySQL.
	for _, part := range []func(*cellv1.AppSpec) any{func(s *cellv1.AppSpec) any { return s.Needs }, func(s *cellv1.AppSpec) any { return s.Access }} {
		typ := reflect.TypeOf(part(&own))
		for i := range typ.NumField() {
			if f := typ.Field(i); f.Name != "SharedDatabase" && !slices.ContainsFunc([]*cellv1.AppSpec{&own, &proxied, &chart}, func(s *cellv1.AppSpec) bool { return !reflect.ValueOf(part(s)).Field(i).IsZero() }) {
				t.Errorf("no app here has %s.%s", typ.Name(), f.Name)
			}
		}
	}
	// The frame of every namespace that keeps data.
	frame := []string{"ConfigMap/cell-ca", "LimitRange/limits", "NetworkPolicy/cell-backup", "NetworkPolicy/cell-egress", "NetworkPolicy/cell-ingress",
		"RoleBinding/cell-api", "RoleBinding/cell-operator", "Secret/backup-s3"}
	dns := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "kube-dns"}, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 53, Protocol: corev1.ProtocolUDP}}}}
	if err := k8s.Create(context.Background(), dns); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(context.Background(), dns) })
	t.Cleanup(func() { // the next app that needs a bucket starts the storage again
		_ = k8s.Delete(context.Background(), &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: bucketBlock, Namespace: cell.SystemNamespace}})
	})
	for name, tt := range map[string]struct {
		spec cellv1.AppSpec
		kept []string // its data, and what opens it
	}{
		"everything": {own, []string{"PersistentVolumeClaim/cell-mysql", "PersistentVolumeClaim/data", "Secret/cell-bucket", "Secret/cell-cache", "Secret/cell-context", "Secret/cell-events",
			"Secret/cell-first-sign-in", "Secret/cell-models", "Secret/cell-mysql", "Secret/cell-mysql-root", "Secret/cell-mysql-tls", "Secret/cell-smtp", "Secret/cell-traces", "Secret/oidc", "Secret/secret-connector"}},
		"fronted": {proxied, []string{"Cluster/db", "ConfigMap/cell-db-queries", "ObjectStore/backup-crypt", "PersistentVolumeClaim/data", "Secret/cell-first-sign-in", "Secret/db-credentials", "Secret/login-proxy"}},
		// Helm takes its own record along.
		"charted": {chart, []string{"RoleBinding/helm-deployer", "Secret/cell-first-sign-in", "Secret/sh.helm.release.v1.charted.v1", "ServiceAccount/helm-deployer"}},
	} {
		t.Run(name, func(t *testing.T) {
			spec := tt.spec
			ctx, ns := context.Background(), Namespace(name)
			app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}
			healthy.Store(name, true)
			if err := k8s.Create(ctx, app); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(2 * time.Minute)
			if spec.Source.Helm != nil {
				eventually(t, func() error { _, err := get(ctx, gvkHelmRelease, ns, name); return err })
				deployed(t, ns, name, spec.Source.Helm.Version, "")
			}
			for app.Status.Phase != cellv1.PhaseReady {
				if time.Now().After(deadline) {
					t.Fatalf("%s: %+v\n%s", app.Status.Phase, app.Status.Conditions, strings.Join(standing(t, app, false), "\n"))
				}
				time.Sleep(200 * time.Millisecond)
				comesUp(ctx, ns)
				if err := k8s.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
					t.Fatal(err)
				}
			}
			if err := k8s.Delete(ctx, app); err != nil {
				t.Fatal(err)
			}
			gone(t, app)
			if left, want := standing(t, app, false), slices.Sorted(slices.Values(slices.Concat(frame, tt.kept))); !slices.Equal(left, want) {
				t.Errorf("left in its namespace:\n%s\nwant:\n%s", strings.Join(left, "\n"), strings.Join(want, "\n"))
			}
			if left := standing(t, app, true); len(left) > 0 {
				t.Errorf("left elsewhere: %v", left)
			}
			ident.mu.Lock()
			defer ident.mu.Unlock()
			for client := range ident.oidc {
				if strings.HasPrefix(client, name) && !slices.Contains(ident.deleted, client) {
					t.Errorf("client %s still signs in", client)
				}
			}
		})
	}
}

// comesUp plays the cluster for what an app waits for: its programs run, its
// certificates and databases are there, and so is the cell's object storage.
func comesUp(ctx context.Context, ns string) {
	var ds, block appsv1.DeploymentList
	_ = k8s.List(ctx, &ds, client.InNamespace(ns))
	_ = k8s.List(ctx, &block, client.InNamespace(cell.SystemNamespace), client.MatchingFields{"metadata.name": bucketBlock})
	ds.Items = append(ds.Items, block.Items...)
	for _, d := range ds.Items {
		d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
		_ = k8s.Status().Update(ctx, &d)
	}
	var ss appsv1.StatefulSetList
	_ = k8s.List(ctx, &ss, client.InNamespace(ns))
	for _, s := range ss.Items {
		s.Status = appsv1.StatefulSetStatus{ObservedGeneration: s.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
		_ = k8s.Status().Update(ctx, &s)
	}
	for _, gvk := range []schema.GroupVersionKind{gvkCertificate, gvkCluster, gvkHelmRelease, gvkHelmRepo} {
		us := &unstructured.UnstructuredList{}
		us.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
		_ = k8s.List(ctx, us, client.InNamespace(ns))
		for _, u := range us.Items {
			_ = unstructured.SetNestedField(u.Object, u.GetGeneration(), "status", "observedGeneration")
			_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{"type": "Ready", "status": "True", "reason": "Test", "message": "",
				"observedGeneration": u.GetGeneration(), "lastTransitionTime": time.Now().UTC().Format(time.RFC3339)}}, "status", "conditions")
			_ = k8s.Status().Update(ctx, &u)
			if name, ok, _ := unstructured.NestedString(u.Object, "spec", "secretName"); ok && gvk == gvkCertificate {
				_ = k8s.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name,
					Annotations: map[string]string{"cert-manager.io/certificate-name": u.GetName()}}, Type: corev1.SecretTypeTLS,
					Data: map[string][]byte{"tls.crt": []byte("cert"), "tls.key": []byte("key")}})
			}
		}
	}
}
