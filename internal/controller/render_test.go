package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func TestRender(t *testing.T) {
	data := map[string]any{
		"database": map[string]any{"host": "db-rw.app-x.svc", "secretName": "db-credentials"},
		"access":   map[string]any{"host": "x.cell.localhost"},
	}
	in := cellv1.ImageSource{
		Repository: "nextcloud",
		Env: []corev1.EnvVar{
			{Name: "HOST", Value: "{{ .database.host }}"},
			{Name: "URL", Value: `https://{{ .access.host }}/"quoted"`},
			{Name: "PW", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .database.secretName }}"}, Key: "password"}}},
		},
		Files: []cellv1.File{{Path: "/hook.sh", Content: "#!/bin/sh\necho ${HOME} {{ .access.host }}\n"}},
	}
	out, err := cell.Render(in, data)
	if err != nil {
		t.Fatal(err)
	}
	if out.Env[0].Value != "db-rw.app-x.svc" || out.Env[1].Value != `https://x.cell.localhost/"quoted"` ||
		out.Env[2].ValueFrom.SecretKeyRef.Name != "db-credentials" {
		t.Errorf("env not rendered: %+v", out.Env)
	}
	if out.Files[0].Content != "#!/bin/sh\necho ${HOME} x.cell.localhost\n" {
		t.Errorf("file not rendered: %q", out.Files[0].Content)
	}
	if in.Env[0].Value != "{{ .database.host }}" {
		t.Error("input was modified")
	}

	_, err = cell.Render(cellv1.ImageSource{Tag: "{{ .auth.clientId }}"}, data)
	if err == nil || !strings.Contains(err.Error(), "auth") {
		t.Errorf("missing placeholder not reported: %v", err)
	}
}

func jsonValue(t *testing.T, s string) *apiextensionsv1.JSON {
	t.Helper()
	return &apiextensionsv1.JSON{Raw: []byte(s)}
}

func TestHelmReady(t *testing.T) {
	obj := func(kind string, gen, observed int64, status map[string]any) *unstructured.Unstructured {
		status["observedGeneration"] = observed
		status["conditions"] = []any{map[string]any{"type": "Ready", "status": "True"}}
		u := &unstructured.Unstructured{Object: map[string]any{"kind": kind, "status": status}}
		u.SetGeneration(gen)
		return u
	}
	oci := func(gen, observed int64, revision string) *unstructured.Unstructured {
		return obj("OCIRepository", gen, observed, map[string]any{"artifact": map[string]any{"revision": revision}})
	}
	hr := func(gen, observed int64, chart, status string) *unstructured.Unstructured {
		return obj("HelmRelease", gen, observed, map[string]any{"history": []any{map[string]any{"chartVersion": chart, "status": status}}})
	}
	current := oci(1, 1, "1.1@sha256:73accaef0604ffff")
	repo := obj("HelmRepository", 1, 1, map[string]any{})
	for name, c := range map[string]struct {
		source, hr *unstructured.Unstructured
		want       bool
	}{
		"deployed current OCI artifact": {current, hr(2, 2, "1.1+73accaef0604", "deployed"), true},
		"deployed from HTTP repository": {repo, hr(2, 2, "1.1", "deployed"), true},
		"old chart still deployed":      {current, hr(2, 2, "1.0+73accaef0604", "deployed"), false},
		"new chart failed":              {current, hr(2, 2, "1.1+73accaef0604", "failed"), false},
		"release spec not observed":     {current, hr(3, 2, "1.1+73accaef0604", "deployed"), false},
		"source spec not observed":      {oci(2, 1, "1.1@sha256:73accaef0604ffff"), hr(2, 2, "1.1+73accaef0604", "deployed"), false},
		"same version, other artifact":  {oci(2, 2, "1.1@sha256:0000aaaa1111ffff"), hr(2, 2, "1.1+73accaef0604", "deployed"), false},
	} {
		if got, _, _ := helmReady(c.source, c.hr, "1.1"); got != c.want {
			t.Errorf("%s: ready=%v", name, got)
		}
	}
	// A release Flux is still on tells the change to hold its health clock.
	if _, msg, _ := helmReady(current, hr(3, 2, "1.1+73accaef0604", "deployed"), "1.1"); !strings.HasPrefix(msg, fluxPrefix) {
		t.Errorf("release in progress: %q", msg)
	}
}

func TestReadyConditionPerConditionGeneration(t *testing.T) {
	u := &unstructured.Unstructured{Object: map[string]any{"kind": "Certificate", "status": map[string]any{
		"conditions": []any{map[string]any{"type": "Ready", "status": "True", "observedGeneration": int64(1)}},
	}}}
	u.SetGeneration(2)
	if ok, _, _ := readyCondition(u); ok {
		t.Error("stale per-condition generation counted as ready")
	}
	u.SetGeneration(1)
	if ok, _, _ := readyCondition(u); !ok {
		t.Error("current condition not ready")
	}
	// A failed issuance says why, not only that the Secret is missing.
	u.Object["status"] = map[string]any{"conditions": []any{
		map[string]any{"type": "Ready", "status": "False", "message": "Issuing certificate as Secret does not exist"},
		map[string]any{"type": "Issuing", "status": "False", "reason": "Failed", "message": "429 rateLimited: too many certificates"},
	}}
	if ok, msg, _ := readyCondition(u); ok || msg != "429 rateLimited: too many certificates" {
		t.Errorf("failed issuance: %v %q", ok, msg)
	}
}

func TestDatabaseUsesThePinnedImage(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "x"
	spec := func() map[string]any { return database(app, "").Object["spec"].(map[string]any) }
	if _, ok := spec()["imageName"]; ok {
		t.Error("imageName set without a pinned image")
	}
	PostgresImage = "registry.example/pg:1@sha256:abc"
	t.Cleanup(func() { PostgresImage = "" })
	if got := spec()["imageName"]; got != PostgresImage {
		t.Errorf("imageName = %v, want %s", got, PostgresImage)
	}
	if _, ok := spec()["resources"]; ok {
		t.Error("resources set without needs.database.memory")
	}
	m := resource.MustParse("768Mi")
	app.Spec.Needs.Database.Memory = &m
	if got := fmt.Sprint(spec()["resources"]); got != "map[limits:map[memory:768Mi] requests:map[memory:768Mi]]" {
		t.Errorf("resources = %s", got)
	}
}

// A database created before the pin gets the image on the next reconcile.
func TestExistingDatabaseGetsThePinnedImage(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "x"
	old := database(app, "")
	c := fakeClient(old)
	PostgresImage = "registry.example/pg:1@sha256:abc"
	t.Cleanup(func() { PostgresImage = "" })
	r := &AppReconciler{Client: c}
	if _, _, err := r.ensureDatabase(ctx, app, nil); err != nil {
		t.Fatal(err)
	}
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(old.GroupVersionKind())
	if err := c.Get(ctx, client.ObjectKeyFromObject(old), got); err != nil {
		t.Fatal(err)
	}
	if img, _, _ := unstructured.NestedString(got.Object, "spec", "imageName"); img != PostgresImage {
		t.Errorf("imageName = %q, want %s", img, PostgresImage)
	}
	if db, _, _ := unstructured.NestedString(got.Object, "spec", "bootstrap", "initdb", "database"); db == "" {
		t.Error("bootstrap configuration lost")
	}
	// A move puts another cell's owner password in; the database takes it
	// up at once only from a labeled Secret (E-521).
	var login corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: dbCredentials}, &login); err != nil || login.Labels["cnpg.io/reload"] != "true" {
		t.Errorf("owner login %v: %v", login.Labels, err)
	}
}

// The owner reads every table of its database, also one another role made,
// so the export's dump as the owner does not stop at it (E-509). A cluster
// made before gets the role's membership; one that has it is left alone.
func TestDatabaseOwnerReadsEveryTable(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "notes"
	old := database(app, "")
	role := map[string]any{"name": "notes", "ensure": "present", "login": true, "passwordSecret": map[string]any{"name": dbCredentials}}
	if err := unstructured.SetNestedSlice(old.Object, []any{role}, "spec", "managed", "roles"); err != nil {
		t.Fatal(err)
	}
	c := fakeClient(old)
	r := &AppReconciler{Client: c}
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(old.GroupVersionKind())
	reconcile := func() {
		t.Helper()
		if _, _, err := r.ensureDatabase(ctx, app, nil); err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(old), got); err != nil {
			t.Fatal(err)
		}
	}
	reconcile()
	roles, _, _ := unstructured.NestedSlice(got.Object, "spec", "managed", "roles")
	if len(roles) != 1 || fmt.Sprint(roles[0].(map[string]any)["inRoles"]) != "[pg_read_all_data]" {
		t.Fatalf("roles %v", roles)
	}
	before := got.GetResourceVersion()
	reconcile()
	if got.GetResourceVersion() != before {
		t.Error("a cluster with the owner role as declared was patched again")
	}
}

// The digest belongs to its version: after a version-only update the image
// must not keep the digest of the old one.
func TestDigestFollowsTheVersion(t *testing.T) {
	const d1 = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	const d2 = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	app := &cellv1.App{Spec: cellv1.AppSpec{Version: "1", Digests: map[string]cellv1.Digest{"1": d1, "2": d2}}}
	app.Name = "x"
	image := func() string {
		objs := imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil)
		for _, o := range objs {
			if d, ok := o.(*appsv1.Deployment); ok {
				return d.Spec.Template.Spec.Containers[0].Image
			}
		}
		t.Fatal("no deployment")
		return ""
	}
	if got := image(); got != "r/x:1@"+d1 {
		t.Errorf("version 1: %s", got)
	}
	app.Spec.Version = "2"
	if got := image(); got != "r/x:2@"+d2 || versionDigest(app) != d2 {
		t.Errorf("version 2: %s", got)
	}
	app.Spec.Version = "3"
	if got := image(); got != "r/x:3" || versionDigest(app) != "" {
		t.Errorf("version without a digest keeps an old one: %s", got)
	}
}

// Extra containers share the pod: a container without a repository runs the
// app's image with its settings, a foreign one only its own.
func TestExtraContainers(t *testing.T) {
	const d = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	app := &cellv1.App{Spec: cellv1.AppSpec{Version: "1", Digests: map[string]cellv1.Digest{"1": d},
		Access:        cellv1.Access{Port: 8080},
		Architectures: []cellv1.Architecture{"arm64"},
		Needs:         cellv1.Needs{Volumes: []cellv1.Volume{{Name: "data", MountPath: "/data"}}},
	}}
	app.Name = "x"
	src := cellv1.ImageSource{Repository: "r/x", Env: []corev1.EnvVar{{Name: "A", Value: "1"}},
		Containers: []cellv1.Container{
			{Name: "worker", Args: []string{"work"}, Env: []corev1.EnvVar{{Name: "B", Value: "2"}, {Name: "A", Value: "3"}, {Name: "SSL_CERT_FILE", Value: "/own"}},
				Mounts: []cellv1.Mount{{Volume: "data", Path: "/srv"}}},
			{Name: "web", Repository: "nginx", Tag: "1.29"},
			{Name: "cache", Repository: "valkey", Tag: "latest@" + d},
		}}
	var dep *appsv1.Deployment
	var svc *corev1.Service
	for _, o := range imageWorkload(app, src, "", nil, nil) {
		switch o := o.(type) {
		case *appsv1.Deployment:
			dep = o
		case *corev1.Service:
			svc = o
		}
	}
	pod := dep.Spec.Template.Spec
	if len(pod.Containers) != 4 {
		t.Fatalf("containers: %d", len(pod.Containers))
	}
	// What a digest names starts without its registry, "latest" too; the rest
	// follows its tag (E-1053).
	for i, want := range []corev1.PullPolicy{corev1.PullIfNotPresent, corev1.PullIfNotPresent, "", corev1.PullIfNotPresent} {
		if c := pod.Containers[i]; c.ImagePullPolicy != want {
			t.Errorf("%s (%s) pulls %q, want %q", c.Name, c.Image, c.ImagePullPolicy, want)
		}
	}
	worker, web := pod.Containers[1], pod.Containers[2]
	if worker.Image != "r/x:1@"+d || worker.Env[0] != (corev1.EnvVar{Name: "A", Value: "3"}) || worker.Env[1].Name != "B" ||
		worker.Env[2] != (corev1.EnvVar{Name: "SSL_CERT_FILE", Value: "/own"}) || len(worker.Env) != 5 || worker.Args[0] != "work" {
		t.Errorf("worker does not run the app's image with its env, its own winning once: %s %v", worker.Image, worker.Env)
	}
	if !slices.ContainsFunc(worker.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == "vol-data" && m.MountPath == "/srv" }) {
		t.Errorf("worker misses its mount: %v", worker.VolumeMounts)
	}
	if web.Image != "nginx:1.29" || slices.ContainsFunc(web.Env, func(e corev1.EnvVar) bool { return e.Name == "A" }) {
		t.Errorf("foreign container got the app's digest or env: %s %v", web.Image, web.Env)
	}
	if slices.ContainsFunc(web.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == "vol-data" }) {
		t.Error("foreign container mounts a volume it did not ask for")
	}
	if len(pod.HostAliases) != 1 || pod.HostAliases[0].IP != "127.0.0.1" || !slices.Equal(pod.HostAliases[0].Hostnames, []string{"app", "worker", "web", "cache"}) {
		t.Errorf("host aliases: %v", pod.HostAliases)
	}
	if req := required(pod); len(req) != 1 || req[0].Key != corev1.LabelArchStable || req[0].Values[0] != "arm64" {
		t.Errorf("placement: %v", req)
	}
	if svc.Spec.Ports[0].TargetPort.IntValue() != 8080 {
		t.Errorf("target port: %v", svc.Spec.Ports[0].TargetPort)
	}

	app.Spec.Architectures = []cellv1.Architecture{"amd64", "arm64"}
	for _, o := range imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil) {
		if d, ok := o.(*appsv1.Deployment); ok && (required(d.Spec.Template.Spec) != nil || d.Spec.Template.Spec.HostAliases != nil) {
			t.Errorf("two architectures or no containers still constrain the pod: %+v", d.Spec.Template.Spec)
		}
	}

	// Entered credentials reach every container, and no env of the
	// manifest replaces one; a new version rolls the pod (E-199).
	app.Spec.Needs.Credentials = []cellv1.Credential{{Name: "A"}}
	for _, o := range imageWorkload(app, src, "", map[string]string{cellv1.AnnotationCredentialsVersion: "7"}, nil) {
		d, ok := o.(*appsv1.Deployment)
		if !ok {
			continue
		}
		for _, c := range d.Spec.Template.Spec.Containers {
			i := slices.IndexFunc(c.Env, func(e corev1.EnvVar) bool { return e.Name == "A" })
			if i < 0 || c.Env[i].ValueFrom == nil || c.Env[i].ValueFrom.SecretKeyRef.Name != cell.AppCredentialsSecret {
				t.Errorf("%s: credential A not from its secret: %v", c.Name, c.Env)
			}
		}
		if v := d.Spec.Template.Annotations[cellv1.AnnotationCredentialsVersion]; v != "7" {
			t.Errorf("credentials version %q", v)
		}
	}
}

// A personal app's own pods reach nothing past their namespace and the
// cell's own names, and the internet once its owner opens it (E-491); a company app reaches besides what its
// needs name, and its backup jobs the gateway (E-386).
func TestPersonalEgress(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Owner: "ada"}}
	app.Name = "x"
	objs := network(app, cellv1.Network{}, nil)
	if len(objs) != 2 {
		t.Fatalf("personal app: %d policies", len(objs))
	}
	np := objs[1].(*networkingv1.NetworkPolicy)
	dns := func(np *networkingv1.NetworkPolicy) int { return np.Spec.Egress[1].Ports[0].Port.IntValue() }
	if len(np.Spec.PodSelector.MatchLabels) != 0 || len(np.Spec.PodSelector.MatchExpressions) != 1 || len(np.Spec.Egress) != 2 ||
		len(np.Spec.Egress[0].To) != 1 || np.Spec.Egress[0].To[0].NamespaceSelector != nil || dns(np) != insideDNSPort {
		t.Errorf("closed: egress %+v", np.Spec)
	}
	if p := workloadPod(t, app); p.DNSPolicy != corev1.DNSNone || p.DNSConfig == nil || p.DNSConfig.Nameservers[0] != insideDNSAddr {
		t.Errorf("a closed app asks %s %+v", p.DNSPolicy, p.DNSConfig)
	}
	app.Spec.Needs.Models = []cellv1.AppModel{{Name: "default"}}
	np = network(app, cellv1.Network{}, nil)[1].(*networkingv1.NetworkPolicy)
	if len(np.Spec.Egress) != 3 || np.Spec.Egress[2].To[0].PodSelector.MatchLabels["app.kubernetes.io/name"] != "cell-models" || len(np.Spec.Egress[2].Ports) != 1 {
		t.Errorf("with the AI models: egress %+v", np.Spec)
	}
	app.Spec.Needs.Models = nil
	app.Spec.Needs.Internet = ptr(true)
	np = network(app, cellv1.Network{}, nil)[1].(*networkingv1.NetworkPolicy)
	if len(np.Spec.Egress) != 3 || dns(np) != 53 || !slices.Contains(np.Spec.Egress[2].To[0].IPBlock.Except, "10.0.0.0/8") || len(np.Spec.Egress[2].Ports) != 2 {
		t.Errorf("open: egress %+v", np.Spec)
	}
	if p := workloadPod(t, app); p.DNSConfig != nil {
		t.Errorf("an open app asks %+v", p.DNSConfig)
	}
	app.Spec.Owner = ""
	app.Spec.Access.Auth.Mode = "oidc"
	app.Spec.Needs = cellv1.Needs{Mail: true, Models: []cellv1.AppModel{{Name: "default"}}, SharedDatabase: "crm", Turn: true}
	objs = network(app, cellv1.Network{}, nil)
	if len(objs) != 3 || objs[1].GetName() != backupClient || objs[2].GetName() != appEgress {
		t.Fatalf("company app: %d policies", len(objs))
	}
	reaches := map[string]bool{}
	for _, rule := range objs[2].(*networkingv1.NetworkPolicy).Spec.Egress {
		for _, to := range rule.To {
			switch {
			case to.IPBlock != nil:
				for _, p := range rule.Ports {
					reaches[to.IPBlock.CIDR+" "+p.Port.String()] = true
				}
			case to.NamespaceSelector != nil && to.PodSelector != nil:
				reaches[to.NamespaceSelector.MatchLabels[corev1.LabelMetadataName]+"/"+to.PodSelector.MatchLabels["app.kubernetes.io/name"]+to.PodSelector.MatchLabels["cnpg.io/cluster"]+to.PodSelector.MatchLabels[labelDatabase]] = true
				if p := rule.Ports; len(p) == 1 && p[0].Port.IntValue() == mysqlPort {
					reaches[to.NamespaceSelector.MatchLabels[corev1.LabelMetadataName]+" mysql"] = true
				}
			}
		}
	}
	for _, want := range []string{"0.0.0.0/0 443", "0.0.0.0/0 80", "0.0.0.0/0 3478", "cell-system/keycloak", "cell-system/mail", "cell-system/cell-models", "app-crm/" + dbCluster, "app-crm/crm", "app-crm mysql", "kube-system/traefik"} {
		if !reaches[want] {
			t.Errorf("a company app does not reach %s: %v", want, reaches)
		}
	}
	if reaches["cell-system/cell-api"] || reaches["0.0.0.0/0 25"] {
		t.Errorf("a company app reaches what it does not need: %v", reaches)
	}
}

// A person's assistant (E-503) reaches its sign-in at the identity's HTTPS
// port, the MCP gateway through the ingress and its mailbox, besides the
// AI models; never the identity's plain port nor the internet; its backup
// jobs reach the backup gateway. Paused, it runs no pod.
func TestAssistantEgress(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Owner: "ada", Assistant: &cellv1.AssistantSettings{}, Needs: cellv1.Needs{Mail: true, Models: []cellv1.AppModel{{Name: "assistant"}}}}}
	app.Name = "assistant-ada"
	objs := network(app, cellv1.Network{}, nil)
	// Its backup jobs reach the gateway and the DNS (E-503).
	if len(objs) != 3 || objs[1].GetName() != backupClient {
		t.Fatalf("no policy for its backup jobs: %v", objs)
	}
	np := objs[2].(*networkingv1.NetworkPolicy)
	reaches := map[string]bool{}
	for _, rule := range np.Spec.Egress {
		for _, to := range rule.To {
			if to.IPBlock != nil {
				reaches["internet"] = true
			}
			if to.PodSelector == nil {
				continue
			}
			for _, p := range rule.Ports {
				reaches[to.PodSelector.MatchLabels["app.kubernetes.io/name"]+" "+p.Port.String()] = true
			}
		}
	}
	for _, want := range []string{"keycloak 8443", "traefik websecure", "mail 993", "mail 465", "cell-models " + np.Spec.Egress[2].Ports[0].Port.String()} {
		if !reaches[want] {
			t.Errorf("an assistant does not reach %s: %v", want, reaches)
		}
	}
	if reaches["keycloak 8080"] || reaches["internet"] || reaches["mail 25"] {
		t.Errorf("an assistant reaches too much: %v", reaches)
	}
	if appReplicas(app) != 1 {
		t.Errorf("running: %d replicas", appReplicas(app))
	}
	app.Spec.Assistant.Paused = true
	if appReplicas(app) != 0 {
		t.Errorf("paused: %d replicas", appReplicas(app))
	}
}

// required is the node affinity a pod must meet.
func required(pod corev1.PodSpec) []corev1.NodeSelectorRequirement {
	if a := pod.Affinity; a != nil && a.NodeAffinity != nil && a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
		return a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions
	}
	return nil
}

// An app runs where its placement says (E-350): its site, trusted
// machines when sensitive, never a trusted one when personal.
func TestPlacementByIntent(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Placement: cellv1.Placement{Site: "fra", Sensitive: true}}}
	got := required(corev1.PodSpec{Affinity: placement(app)})
	if fmt.Sprint(got) != fmt.Sprint([]corev1.NodeSelectorRequirement{
		{Key: cell.LabelSite, Operator: corev1.NodeSelectorOpIn, Values: []string{"fra"}},
		{Key: cell.LabelTrusted, Operator: corev1.NodeSelectorOpIn, Values: []string{"true"}},
	}) {
		t.Errorf("site and sensitive: %v", got)
	}
	app.Spec = cellv1.AppSpec{Owner: "alice", Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}
	if got := required(corev1.PodSpec{Affinity: placement(app)}); len(got) != 1 || got[0].Key != cell.LabelTrusted || got[0].Operator != corev1.NodeSelectorOpDoesNotExist {
		t.Errorf("personal app: %v", got)
	}
	if db := database(app, ""); db.Object["spec"].(map[string]any)["affinity"].(map[string]any)["nodeAffinity"].(map[string]any)["requiredDuringSchedulingIgnoredDuringExecution"] == nil {
		t.Errorf("the database runs anywhere: %v", db.Object["spec"])
	}
}

func TestHelmArchitecture(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Architectures: []cellv1.Architecture{"amd64"}}}
	app.Name = "x"
	objs, err := helmWorkload(app, cellv1.HelmSource{Repo: "https://charts.example", Chart: "x", Version: "1"}, map[string]string{cellv1.AnnotationCredentialsVersion: "7"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var patches []any
	for _, o := range objs {
		if u, ok := o.(*unstructured.Unstructured); ok && u.GetKind() == "HelmRelease" {
			pr := u.Object["spec"].(map[string]any)["postRenderers"].([]any)
			patches = pr[0].(map[string]any)["kustomize"].(map[string]any)["patches"].([]any)
		}
	}
	if len(patches) != 10 {
		t.Fatalf("patches: %v", patches)
	}
	// Its pods run where the app may run, joined machines first (E-240, E-350).
	if p := patches[1].(map[string]any)["patch"].(string); !strings.Contains(p, `"kind":"Deployment"`) || !strings.Contains(p, `"key":"kubernetes.io/arch","operator":"In","values":["amd64"]`) ||
		!strings.Contains(p, `"key":"node-role.kubernetes.io/control-plane","operator":"DoesNotExist"`) {
		t.Errorf("deployment patch: %s", p)
	}
	// The network rules and addresses a chart ships stay out (E-1075).
	for i, kind := range []string{"NetworkPolicy", "Ingress"} {
		p := patches[5+i].(map[string]any)
		if p["target"].(map[string]any)["kind"] != kind || !strings.HasPrefix(p["patch"].(string), "$patch: delete\n") || !strings.Contains(p["patch"].(string), "kind: "+kind+"\n") {
			t.Errorf("the chart's %s: %v", kind, p)
		}
	}
	// A credential entered anew restarts the chart's pods.
	if p := patches[7].(map[string]any)["patch"].(string); !strings.Contains(p, `"kind":"Deployment"`) || !strings.Contains(p, `"cell.internal/credentials-version":"7"`) {
		t.Errorf("credentials patch: %s", p)
	}
	if p := patches[9].(map[string]any)["patch"].(string); !strings.Contains(p, `"kind":"DaemonSet"`) || !strings.Contains(p, `"cell.internal/credentials-version":"7"`) {
		t.Errorf("credentials patch of a DaemonSet: %s", p)
	}
}

// A chart's CronJob (a CI runner with credentials) runs where a sensitive
// app may run, as its other workloads do (E-350).
func TestHelmCronJobPlacement(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Placement: cellv1.Placement{Sensitive: true}}}
	app.Name = "x"
	objs, err := helmWorkload(app, cellv1.HelmSource{Repo: "https://charts.example", Chart: "x", Version: "1"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range objs {
		u, ok := o.(*unstructured.Unstructured)
		if !ok || u.GetKind() != "HelmRelease" {
			continue
		}
		pr := u.Object["spec"].(map[string]any)["postRenderers"].([]any)
		for _, p := range pr[0].(map[string]any)["kustomize"].(map[string]any)["patches"].([]any) {
			pm := p.(map[string]any)
			if pm["target"].(map[string]any)["kind"] != "CronJob" {
				continue
			}
			found = true
			s := pm["patch"].(string)
			if !strings.Contains(s, `"apiVersion":"batch/v1"`) || !strings.Contains(s, `"jobTemplate":{"spec":{"template":{"spec":{"affinity":{"nodeAffinity":`) ||
				!strings.Contains(s, `"key":"`+cell.LabelTrusted+`","operator":"In","values":["true"]`) {
				t.Errorf("cronjob patch: %s", s)
			}
		}
	}
	if !found {
		t.Error("no CronJob patch: a chart's CronJob ignores placement")
	}
}

// A backup or restore job of a sensitive app runs only on trusted
// machines, also when it dumps the app's MariaDB beside its server (E-350).
func TestResticJobPlacement(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Placement: cellv1.Placement{Sensitive: true},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb"}}}}
	app.Name = "notes"
	trusted := func(job *batchv1.Job) bool {
		for _, r := range required(job.Spec.Template.Spec) {
			if r.Key == cell.LabelTrusted && r.Operator == corev1.NodeSelectorOpIn && slices.Equal(r.Values, []string{"true"}) {
				return true
			}
		}
		return false
	}
	job := resticJob(app, "restic", "j", "true", nil, false)
	if !trusted(job) {
		t.Fatalf("restic job runs anywhere: %+v", job.Spec.Template.Spec.Affinity)
	}
	withDump(job, app, true)
	if a := job.Spec.Template.Spec.Affinity; !trusted(job) || a.PodAffinity == nil {
		t.Errorf("dump job: %+v", a)
	}
}

// A database cluster follows what the app asks after it was created: more
// room (never less, E-383), its memory and its placement (E-350).
func TestDatabaseChanges(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "notes"
	// The cluster as the API server holds it: JSON numbers, and the
	// operator's empty resources.
	stored := func(a *cellv1.App) *unstructured.Unstructured {
		raw, err := json.Marshal(database(a, "").Object)
		if err != nil {
			t.Fatal(err)
		}
		u := &unstructured.Unstructured{}
		if err := u.UnmarshalJSON(raw); err != nil {
			t.Fatal(err)
		}
		if _, ok := u.Object["spec"].(map[string]any)["resources"]; !ok {
			u.Object["spec"].(map[string]any)["resources"] = map[string]any{}
		}
		return u
	}
	cluster := stored(app)
	spec := map[string]any{}
	if databaseChanges(cluster, app, spec); len(spec) != 0 {
		t.Fatalf("an unchanged cluster is patched: %v", spec)
	}
	// One from before E-1023 stops at once too, and nothing else of it changes.
	delete(cluster.Object["spec"].(map[string]any), "smartShutdownTimeout")
	if databaseChanges(cluster, app, spec); len(spec) != 1 || spec["smartShutdownTimeout"] != int64(0) {
		t.Errorf("a cluster that waits for its connections: %v", spec)
	}
	// One from before E-1050 keeps no log for a standby it never gets.
	cluster, spec = stored(app), map[string]any{}
	unstructured.RemoveNestedField(cluster.Object, "spec", "postgresql", "parameters")
	if databaseChanges(cluster, app, spec); len(spec) != 1 || !strings.Contains(fmt.Sprint(spec["postgresql"]), "wal_keep_size:0") {
		t.Errorf("a cluster that keeps its log for a standby: %v", spec)
	}
	// One from before E-1123 is not restarted for the quicker check, and takes
	// it along once it restarts for something else.
	cluster, spec = stored(app), map[string]any{}
	delete(cluster.Object["spec"].(map[string]any), "probes")
	if databaseChanges(cluster, app, spec); len(spec) != 0 {
		t.Errorf("a cluster with the slower check: %v", spec)
	}
	mem := resource.MustParse("1Gi")
	app.Spec.Needs.Database.Size = resource.MustParse("5Gi")
	app.Spec.Needs.Database.Memory = &mem
	app.Spec.Placement.Sensitive = true
	databaseChanges(cluster, app, spec)
	if fmt.Sprint(spec["storage"]) != "map[size:5Gi]" ||
		fmt.Sprint(spec["resources"]) != "map[limits:map[memory:1Gi] requests:map[memory:1Gi]]" ||
		fmt.Sprint(spec["probes"]) != "map[startup:map[periodSeconds:1]]" ||
		!strings.Contains(fmt.Sprint(spec["affinity"]), cell.LabelTrusted) {
		t.Errorf("grown, more memory, sensitive: %v", spec)
	}
	// Less room asked: the cluster keeps what it has.
	cluster = stored(app)
	app.Spec.Needs.Database.Size = resource.MustParse("2Gi")
	spec = map[string]any{}
	if databaseChanges(cluster, app, spec); len(spec) != 0 {
		t.Errorf("shrunk: %v", spec)
	}
	// No memory and no placement any more: both go.
	app.Spec.Needs.Database.Memory, app.Spec.Placement.Sensitive = nil, false
	databaseChanges(cluster, app, spec)
	raw, _ := json.Marshal(spec)
	if !strings.Contains(string(raw), `"resources":null`) || !strings.Contains(string(raw), `"requiredDuringSchedulingIgnoredDuringExecution":null`) {
		t.Errorf("memory and placement removed: %s", raw)
	}
}

// A container's variables replace the app's of the same name, and every
// variable comes after the ones it references, whichever list they are in.
func TestMergeEnv(t *testing.T) {
	v := func(n, val string) corev1.EnvVar { return corev1.EnvVar{Name: n, Value: val} }
	got := mergeEnv([]corev1.EnvVar{v("CA", "/ca"), v("OWN", "default")},
		[]corev1.EnvVar{v("URL", "http://$(HOST):$(PORT)"), v("PORT", "80"), v("OWN", "app"), v("B", "$(A)")},
		[]corev1.EnvVar{v("HOST", "worker"), v("A", "1"), v("URL", "https://$(HOST)")})
	var names []string
	for _, e := range got {
		names = append(names, e.Name+"="+e.Value)
	}
	want := []string{"HOST=worker", "URL=https://$(HOST)", "PORT=80", "OWN=app", "A=1", "B=$(A)", "CA=/ca"}
	if !slices.Equal(names, want) {
		t.Errorf("got %v, want %v", names, want)
	}
	// $$ escapes a dollar: $$(B) references nothing.
	got = mergeEnv(nil, []corev1.EnvVar{v("A", "$$(B)"), v("B", "$(A)"), v("C", "$$$(B)")})
	if got[0].Name != "A" || got[1].Name != "B" || got[2].Name != "C" {
		t.Errorf("escaped reference moved a variable: %v", got)
	}
}

func TestCacheWorkload(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Cache: &cellv1.Cache{}}}}
	app.Name = "x"
	objs := cacheWorkload(app)
	dep, svc := objs[0].(*appsv1.Deployment), objs[1].(*corev1.Service)
	if dep.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType {
		t.Errorf("strategy %q lets two caches run at once", dep.Spec.Strategy.Type)
	}
	pods := dep.Spec.Template.Labels
	if _, ok := pods[cellv1.LabelApp]; ok {
		t.Errorf("cache pods carry %s, so the app's Service would select them: %v", cellv1.LabelApp, pods)
	}
	if !maps.Equal(svc.Spec.Selector, pods) || !maps.Equal(dep.Spec.Selector.MatchLabels, pods) {
		t.Errorf("selectors %v, %v do not match the pods %v", svc.Spec.Selector, dep.Spec.Selector.MatchLabels, pods)
	}
	c := dep.Spec.Template.Spec.Containers[0]
	args := strings.Join(c.Args, " ")
	// 256Mi by default, three quarters of it for data.
	for _, want := range []string{"--maxmemory 201326592 ", "--maxmemory-policy noeviction", "--appendonly no", "--requirepass $(PASSWORD)"} {
		if !strings.Contains(args, want) {
			t.Errorf("args %q lack %q", args, want)
		}
	}
	if i := slices.Index(c.Args, "--save"); i < 0 || c.Args[i+1] != "" {
		t.Errorf("snapshots are not off: %q", c.Args)
	}
	if m := c.Resources.Limits.Memory().String(); m != "256Mi" {
		t.Errorf("memory limit %s, want 256Mi", m)
	}
	// It is the platform's: no finding in it is one of the app's, and it
	// stays when the app is cut off. So are the app's other helpers.
	for what, l := range map[string]map[string]string{"cache": pods, "Postgres": {"cnpg.io/cluster": dbCluster}, "MySQL": {labelDatabase: "x"},
		"connector": {componentLabel: cell.Connector}, "login proxy": {componentLabel: loginProxy}, "backup": {componentLabel: backupClient}} {
		pod := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-x", Labels: l},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{ImageID: "registry.example/helper@sha256:1"}}}}
		if images, _ := runningImages([]corev1.Pod{pod}); len(images) > 0 || !cell.PlatformPod(l) {
			t.Errorf("the %s counts as the app: %v", what, images)
		}
	}
	// A label any chart may set hides none of its pods.
	own := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-x", Labels: map[string]string{"app.kubernetes.io/managed-by": "cloudnative-pg"}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{ImageID: "registry.example/app@sha256:1"}}}}
	if images, _ := runningImages([]corev1.Pod{own}); len(images) != 1 {
		t.Errorf("an app's pod passes for its database: %v", images)
	}
}

// Whoever opens an app the moment it is there reaches it: it counts as there
// only once the ingress knows what answers for it, the app or the sign-in in
// front of it (E-1442).
func TestThereOnceTheEntranceKnowsIt(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}}
	found := 0
	for _, o := range append(imageWorkload(app, cellv1.ImageSource{Repository: "r/wiki"}, "", nil, nil),
		loginProxyObjects(app, "wiki.cell.example", "", "auth.cell.example")...) {
		if d, ok := o.(*appsv1.Deployment); ok {
			found++
			if d.Spec.MinReadySeconds <= 2 {
				t.Errorf("%s counts as there %d s after its pod, the ingress takes up to two to know it", d.Name, d.Spec.MinReadySeconds)
			}
		}
	}
	if found != 2 {
		t.Errorf("%d Deployments, want the app and the sign-in in front of it", found)
	}
}

func TestRolledOut(t *testing.T) {
	d := &appsv1.Deployment{}
	d.Generation = 2
	for _, c := range []struct {
		s    appsv1.DeploymentStatus
		want bool
	}{
		{appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1}, true},
		// The old pod still counts as available while the new one is not there.
		{appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 1, UpdatedReplicas: 0, AvailableReplicas: 1}, false},
		{appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 2, UpdatedReplicas: 1, AvailableReplicas: 2}, false},
		{appsv1.DeploymentStatus{ObservedGeneration: 1, Replicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1}, false},
	} {
		d.Spec.Replicas, d.Status = nil, c.s
		if got := rolledOut(d); got != c.want {
			t.Errorf("%+v: rolled out %v, want %v", c.s, got, c.want)
		}
	}
	// Against the pods it asks for: one of three missing is not rolled out,
	// none of none is.
	for _, c := range []struct {
		want int32
		s    appsv1.DeploymentStatus
		out  bool
	}{
		{3, appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 2, UpdatedReplicas: 2, AvailableReplicas: 2}, false},
		{3, appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 3, UpdatedReplicas: 3, AvailableReplicas: 3}, true},
		{0, appsv1.DeploymentStatus{ObservedGeneration: 2}, true},
	} {
		d.Spec.Replicas, d.Status = &c.want, c.s
		if got := rolledOut(d); got != c.out {
			t.Errorf("%d asked, %+v: rolled out %v, want %v", c.want, c.s, got, c.out)
		}
	}
}

// A host pinned to the web port keeps that port while the web port moves:
// the service keeps the ports the published routes reach (E-228).
func TestServicePortsKeepRouted(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Access: cellv1.Access{Port: 9000,
		Hosts: []cellv1.Host{{Name: "a", Subdomain: "a", Port: 8080}, {Name: "b", Subdomain: "b", Port: 7000, Service: "other"}}},
		ContextCheck: &cellv1.ContextCheck{Path: "/check", Port: 8090}}}
	got := fmt.Sprint(servicePorts(app, []int32{8080, 9000, 8080, 5000}))
	want := fmt.Sprint([]corev1.ServicePort{
		{Name: "http", Port: 9000, TargetPort: intstr.FromInt32(9000)},
		{Name: "port-8090", Port: 8090, TargetPort: intstr.FromInt32(8090)},
		{Name: "port-8080", Port: 8080, TargetPort: intstr.FromInt32(8080)},
		{Name: "port-5000", Port: 5000, TargetPort: intstr.FromInt32(5000)},
	})
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// An app's pods prefer joined machines; its login stays with the platform
// on the first machine (E-240).
func TestPlacement(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "x"
	for _, o := range slices.Concat(imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil), loginProxyObjects(app, "x.example", "", "auth.example")) {
		d, ok := o.(*appsv1.Deployment)
		if !ok {
			continue
		}
		spec := d.Spec.Template.Spec
		switch d.Name {
		case "x":
			if a := spec.Affinity; a == nil || a.NodeAffinity == nil || len(a.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution) != 1 ||
				a.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].Preference.MatchExpressions[0].Key != serverLabel {
				t.Errorf("app affinity: %+v", spec.Affinity)
			}
		case loginProxy:
			if spec.NodeSelector[serverLabel] != "true" {
				t.Errorf("login proxy node selector: %v", spec.NodeSelector)
			}
		}
	}
	na := database(app, "").Object["spec"].(map[string]any)["affinity"].(map[string]any)["nodeAffinity"].(map[string]any)
	if term := na["preferredDuringSchedulingIgnoredDuringExecution"].([]any)[0].(map[string]any); term["weight"] != int64(100) {
		t.Errorf("database affinity: %v", na)
	}
}

// resticCall is a call of restic in a script, up to the line's end.
var resticCall = regexp.MustCompile(`\brestic (?:snapshots|dump|restore|diff)\b.*`)

// A copy reads its original's backups with keys that only read, writes
// no WAL archive, keeps the original's database and release names, and
// reaches only its namespace, DNS and, for its backup jobs, the gateway
// (E-318).
func TestCopyResources(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{CopyOf: &cellv1.CopyOf{App: "notes", Backup: "b1"},
		Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}
	app.Name = "notes-copy"
	sec := backupResources(app, &backupTarget{Password: "p", GatewayKey: "k"})[0].(*corev1.Secret)
	if sec.StringData["AWS_ACCESS_KEY_ID"] != "notes.read" || sec.StringData["CRYPT_ACCESS_KEY_ID"] != "notes.db.read" ||
		sec.StringData["AWS_SECRET_ACCESS_KEY"] == (&backupTarget{GatewayKey: "k"}).appSecret("notes") {
		t.Errorf("copy's keys: %v", sec.StringData)
	}
	if dbName(app) != "notes" || !app.HasData() || app.Backed() {
		t.Errorf("database %s, backed %v", dbName(app), app.Backed())
	}
	job := resticJob(app, "restic", "j", "true", nil, true)
	env := map[string]string{}
	for _, e := range job.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	if env["APP"] != "notes" || job.Spec.Template.Labels[componentLabel] != backupClient {
		t.Errorf("restic job: %v %v", env, job.Spec.Template.Labels)
	}
	// Whatever only reads a repository writes no lock into it: a copy's key
	// cannot, and one left behind would stand in the way (E-1051).
	for _, script := range []string{lookupScript, restoreScript, keysDump, diffScript, fileScript, folderScript, bucketOldestScript, mailFetchScript} {
		for _, call := range resticCall.FindAllString(script, -1) {
			if !strings.Contains(call, " --no-lock") {
				t.Errorf("a reading job locks the repository: %s", call)
			}
		}
	}
	for _, j := range []*batchv1.Job{job, barmanJob(app, "barman", "j", "true", nil), purgeJob(app, "rclone", "a")} {
		if _, ok := j.Spec.Template.Labels[cellv1.LabelApp]; ok {
			t.Errorf("the pod of job %s carries %s, so the app's Service sends visitors to it: %v", j.Name, cellv1.LabelApp, j.Spec.Template.Labels)
		}
	}
	if plugins := recoveryDatabase(app, cellv1.DatabaseBackup{ServerName: "s", BackupID: "b"}, "", "u", nil).Object["spec"].(map[string]any)["plugins"]; plugins != nil {
		t.Errorf("a copy's database archives: %v", plugins)
	}
	// Every database runs the platform's queries, its size among them, in
	// the database postgres (E-534).
	if m := database(app, "").Object["spec"].(map[string]any)["monitoring"]; !reflect.DeepEqual(m, dbQueriesMonitoring()) {
		t.Errorf("monitoring %v", m)
	}
	var queries map[string]struct {
		Query   string   `json:"query"`
		Targets []string `json:"target_databases"`
	}
	if err := yaml.Unmarshal([]byte(dbQueries(app).Data[cell.DBQueriesKey]), &queries); err != nil || queries["cell_clients"].Query == "" ||
		!strings.Contains(queries["cell_database"].Query, "pg_database_size") || !slices.Equal(queries["cell_database"].Targets, []string{"postgres"}) {
		t.Errorf("queries %v %+v", err, queries)
	}
	objs, err := helmWorkload(app, cellv1.HelmSource{Repo: "https://charts.example", Chart: "x", Version: "1"}, map[string]string{cellv1.AnnotationCredentialsVersion: "7"}, nil)
	if err != nil || objs[3].(*unstructured.Unstructured).Object["spec"].(map[string]any)["releaseName"] != "notes" {
		t.Errorf("release: %v %v", err, objs[3])
	}
	// Its chart's CronJobs (a CI runner of its own) never run.
	suspended := false
	for _, p := range objs[3].(*unstructured.Unstructured).Object["spec"].(map[string]any)["postRenderers"].([]any)[0].(map[string]any)["kustomize"].(map[string]any)["patches"].([]any) {
		pm := p.(map[string]any)
		suspended = suspended || pm["target"].(map[string]any)["kind"] == "CronJob" && strings.Contains(pm["patch"].(string), "suspend: true")
	}
	if !suspended {
		t.Error("a copy's CronJobs run")
	}

	objs = network(app, cellv1.Network{}, nil)
	if len(objs) != 3 {
		t.Fatalf("copy: %d policies", len(objs))
	}
	backup, egress := objs[1].(*networkingv1.NetworkPolicy), objs[2].(*networkingv1.NetworkPolicy)
	if backup.Spec.PodSelector.MatchLabels[componentLabel] != backupClient || backup.Spec.Egress[0].To[0].PodSelector.MatchLabels["app.kubernetes.io/name"] != "backup-gateway" {
		t.Errorf("backup jobs: %+v", backup.Spec)
	}
	if len(egress.Spec.Egress) != 1 || len(egress.Spec.Egress[0].To) != 2 || egress.Spec.Egress[0].Ports != nil {
		t.Errorf("copy reaches more than its namespace and DNS: %+v", egress.Spec.Egress)
	}
	// One that signs in by OIDC reaches the identity, and not the ingress.
	app.Spec.Access.Auth.Mode = "oidc"
	egress = network(app, cellv1.Network{}, nil)[2].(*networkingv1.NetworkPolicy)
	if len(egress.Spec.Egress) != 2 || len(egress.Spec.Egress[1].To) != 1 || len(egress.Spec.Egress[1].Ports) != 1 ||
		egress.Spec.Egress[1].To[0].PodSelector.MatchLabels["app.kubernetes.io/name"] != "keycloak" ||
		egress.Spec.Egress[1].To[0].NamespaceSelector.MatchLabels[corev1.LabelMetadataName] != cell.SystemNamespace ||
		egress.Spec.Egress[1].Ports[0].Port.IntVal != identityHTTPS {
		t.Errorf("an OIDC copy's way to the identity: %+v", egress.Spec.Egress)
	}
	for _, r := range egress.Spec.Egress {
		for _, p := range r.To {
			if p.PodSelector != nil && p.PodSelector.MatchLabels["app.kubernetes.io/name"] == "traefik" {
				t.Errorf("an OIDC copy reaches the ingress: %+v", egress.Spec.Egress)
			}
		}
	}
}

// An image that runs as a user of its own writes its volumes: the pod's
// group owns them, set at the first mount only.
func TestVolumesWritableByImageUser(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Access: cellv1.Access{Port: 80}}}
	app.Name = "x"
	for _, o := range imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil) {
		if d, ok := o.(*appsv1.Deployment); ok {
			sc := d.Spec.Template.Spec.SecurityContext
			if sc == nil || sc.FSGroup == nil || sc.FSGroupChangePolicy == nil || *sc.FSGroupChangePolicy != corev1.FSGroupChangeOnRootMismatch {
				t.Errorf("pod security: %+v", sc)
			}
			return
		}
	}
	t.Fatal("no deployment")
}

// The app's own containers start only once the network gate saw its egress
// policy hold (E-387) and its own database and cache answer (E-1236); the gate
// itself runs as nobody. One that has neither keeps the gate it had.
func TestNetworkGate(t *testing.T) {
	was := GateImage
	GateImage = "busybox:gate"
	t.Cleanup(func() { GateImage = was })
	for name, c := range map[string]struct {
		needs cellv1.Needs
		waits []string
	}{
		"nothing of its own": {},
		"PostgreSQL and a cache": {cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}, Cache: &cellv1.Cache{}},
			[]string{"db-rw.app-x.svc.cluster.local:5432", "cell-cache.app-x.svc.cluster.local:6379"}},
		"MariaDB": {cellv1.Needs{Database: &cellv1.Database{Engine: "mariadb"}}, []string{"cell-mysql.app-x.svc.cluster.local:3306"}},
	} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "x"}, Spec: cellv1.AppSpec{Access: cellv1.Access{Port: 80}, Needs: c.needs}}
		objs := imageWorkload(app, cellv1.ImageSource{Repository: "r/x"}, "", nil, nil)
		i := slices.IndexFunc(objs, func(o client.Object) bool { _, ok := o.(*appsv1.Deployment); return ok })
		init := objs[i].(*appsv1.Deployment).Spec.Template.Spec.InitContainers
		if len(init) != 1 || init[0].Image != "busybox:gate" || !strings.Contains(init[0].Command[2], "keycloak.cell-system.svc.cluster.local 8080") ||
			*init[0].SecurityContext.RunAsUser != 65534 {
			t.Errorf("%s: gate %+v", name, init)
		}
		if waits := init[0].Command[min(4, len(init[0].Command)):]; !slices.Equal(waits, c.waits) || strings.Contains(init[0].Command[2], "date") != (c.waits != nil) {
			t.Errorf("%s: it waits for %v", name, waits)
		}
	}
}

// An own app's database becomes a copy of company data: the old cluster
// and its login go, a cluster recovered from the source's backup comes with
// a read key that holds nothing else, and the key goes once the copy is
// ready (E-493).
func TestDataCopy(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{Spec: cellv1.AppSpec{Owner: "ada", Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres", CopyOf: &cellv1.DataCopy{App: "shop", Backup: "shop-b1"}}}}}
	app.Name = "tool"
	old := database(&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "tool"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Database: &cellv1.Database{Engine: "postgres"}}}}, "")
	b := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "shop-b1"}, Spec: cellv1.BackupSpec{App: "shop"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, Database: &cellv1.DatabaseBackup{ServerName: "s1", BackupID: "id1"}}}
	c := fakeClient(old, b, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-tool", Name: dbCredentials}})
	r := &AppReconciler{Client: c}
	target := &backupTarget{Password: "repo-password", GatewayKey: "k"}
	if ready, _, err := r.ensureDataCopy(ctx, app, target); err != nil || ready {
		t.Fatalf("replace: %v %v", ready, err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-tool", Name: dbCredentials}, &s); !apierrors.IsNotFound(err) {
		t.Errorf("the old login stays: %v", err)
	}
	if ready, _, err := r.ensureDataCopy(ctx, app, target); err != nil || ready {
		t.Fatalf("copy: %v %v", ready, err)
	}
	got := &unstructured.Unstructured{}
	got.SetGroupVersionKind(old.GroupVersionKind())
	if err := c.Get(ctx, client.ObjectKeyFromObject(old), got); err != nil {
		t.Fatal(err)
	}
	if id, _, _ := unstructured.NestedString(got.Object, "spec", "bootstrap", "recovery", "recoveryTarget", "backupID"); id != "id1" || got.GetAnnotations()[dataCopyAnnotation] != "shop/shop-b1" {
		t.Errorf("recovery %v %v", id, got.GetAnnotations())
	}
	if db, _, _ := unstructured.NestedString(got.Object, "spec", "bootstrap", "recovery", "owner"); db != "shop" {
		t.Errorf("owner %q, want the source's", db)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-tool", Name: backupSecret}, &s); err != nil {
		t.Fatal(err)
	}
	if s.StringData["CRYPT_ACCESS_KEY_ID"] != "shop.db.read" || s.StringData["RESTIC_PASSWORD"] != "" || s.StringData["AWS_ACCESS_KEY_ID"] != "" {
		t.Errorf("read key %v", s.StringData)
	}
	_ = unstructured.SetNestedSlice(got.Object, []any{map[string]any{"type": "Ready", "status": "True"}}, "status", "conditions")
	if err := c.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	if ready, msg, err := r.ensureDataCopy(ctx, app, target); err != nil || !ready {
		t.Fatalf("ready: %v %q %v", ready, msg, err)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "app-tool", Name: backupSecret}, &s); !apierrors.IsNotFound(err) {
		t.Errorf("the read key stays once the copy is made: %v", err)
	}
	// What a container asks for is its limit where it names none, so the
	// namespace's default limit never undercuts it (E-500).
	src := cellv1.ImageSource{Repository: "tool", Tag: "1", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")}}}
	for _, o := range imageWorkload(app, src, "", nil, nil) {
		if dep, ok := o.(*appsv1.Deployment); ok {
			if l := dep.Spec.Template.Spec.Containers[0].Resources.Limits[corev1.ResourceMemory]; l.String() != "1Gi" {
				t.Errorf("memory limit %s, want what it asks for", l.String())
			}
		}
	}
	// The app's own code never gets the read key, also while the copy is made.
	if b, _ := json.Marshal(imageWorkload(app, cellv1.ImageSource{Repository: "tool", Tag: "1"}, "", nil, nil)); strings.Contains(string(b), backupSecret) {
		t.Error("the app's pods reference the backup key")
	}
}
