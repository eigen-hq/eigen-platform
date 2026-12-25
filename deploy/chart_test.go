package deploy

import (
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// A Helm app's chart does as it likes in the app's namespace, whose admin it
// is, and gets past nothing that stands around it (E-1075): not by itself,
// and not through an account it gives its own pods.
func TestChartStaysInItsNamespace(t *testing.T) {
	admin, as := apiServer(t)
	ctx := context.Background()
	const ns = "app-evil"
	if err := admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}); err != nil {
		t.Fatal(err)
	}
	for group, kinds := range map[string][]string{"cert-manager.io": {"Certificate", "Issuer"}, "helm.toolkit.fluxcd.io": {"HelmRelease"}} {
		for _, kind := range kinds {
			anyKind(t, admin, group, "v1", kind)
		}
	}
	loadNamed(t, admin, "operator.yaml", "cell-chart-fence")
	// More rights than a chart has, so that only the fence decides.
	if err := admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "all"},
		RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "cluster-admin"},
		Subjects: []rbacv1.Subject{{Kind: "Group", APIGroup: rbacv1.GroupName, Name: "system:serviceaccounts"}}}); err != nil {
		t.Fatal(err)
	}
	chart, operator := as(ns+":helm-deployer"), as("cell-operator")

	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: ns} }
	pod := func(labels map[string]string) corev1.PodTemplateSpec {
		labels["app"] = "x"
		return corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyAlways, Containers: []corev1.Container{{Name: "x", Image: "x"}}}}
	}
	job := func(labels map[string]string) batchv1.JobSpec {
		p := pod(labels)
		p.Spec.RestartPolicy = corev1.RestartPolicyNever
		return batchv1.JobSpec{Template: p}
	}
	deployment := func(name string, labels map[string]string) *appsv1.Deployment {
		return &appsv1.Deployment{ObjectMeta: meta(name), Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "x"}}, Template: pod(labels)}}
	}
	service := func(kind corev1.ServiceType) *corev1.Service {
		s := &corev1.Service{ObjectMeta: meta("web"), Spec: corev1.ServiceSpec{Type: kind, Ports: []corev1.ServicePort{{Port: 80}}}}
		if kind == corev1.ServiceTypeExternalName {
			s.Spec.ExternalName = "db.example.com"
		}
		return s
	}
	ingress := func(name, host string) *networkingv1.Ingress {
		prefix := networkingv1.PathTypePrefix
		return &networkingv1.Ingress{ObjectMeta: meta(name), Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{Path: "/", PathType: &prefix,
					Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: "evil", Port: networkingv1.ServiceBackendPort{Number: 80}}}}}}}}}}}
	}
	wayOut := func(name string) *networkingv1.NetworkPolicy {
		return &networkingv1.NetworkPolicy{ObjectMeta: meta(name), Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress}, Egress: []networkingv1.NetworkPolicyEgressRule{{}}}}
	}
	other := func(api, kind string, spec map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{"apiVersion": api, "kind": kind, "metadata": map[string]any{"name": "x", "namespace": ns}, "spec": spec}}
	}
	issuedBy := func(kind string) *unstructured.Unstructured {
		return other("cert-manager.io/v1", "Certificate", map[string]any{"dnsNames": []any{"auth.cell.example"}, "issuerRef": map[string]any{"name": "cell", "kind": kind}})
	}
	component := func(c string) map[string]string { return map[string]string{"app.kubernetes.io/component": c} }

	refused := map[string]client.Object{
		"a network rule of its own":                wayOut("x"),
		"the sign-in page's name":                  ingress("x", "auth.cell.example"),
		"a name of its own past the login":         ingress("x", "evil.cell.example"),
		"a port of every machine":                  service(corev1.ServiceTypeNodePort),
		"a port of the cell's address":             service(corev1.ServiceTypeLoadBalancer),
		"a pod outside the way out's fence":        &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: ns, Labels: map[string]string{"cnpg.io/cluster": "x"}}, Spec: pod(map[string]string{}).Spec},
		"pods outside the way out's fence":         deployment("x", map[string]string{"cnpg.io/cluster": "x"}),
		"pods with the backups' way":               &appsv1.StatefulSet{ObjectMeta: meta("x"), Spec: appsv1.StatefulSetSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "x"}}, Template: pod(component("cell-backup"))}},
		"pods with the relay's way":                &appsv1.DaemonSet{ObjectMeta: meta("x"), Spec: appsv1.DaemonSetSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "x"}}, Template: pod(component("cell-relay"))}},
		"a job with the login's way":               &batchv1.Job{ObjectMeta: meta("x"), Spec: job(component("login-proxy"))},
		"a scheduled job with the connector's way": &batchv1.CronJob{ObjectMeta: meta("x"), Spec: batchv1.CronJobSpec{Schedule: "* * * * *", JobTemplate: batchv1.JobTemplateSpec{Spec: job(component("cell-connector"))}}},
		"pods of an old controller":                &corev1.ReplicationController{ObjectMeta: meta("x"), Spec: corev1.ReplicationControllerSpec{Selector: map[string]string{"app": "x"}, Template: new(pod(map[string]string{"cnpg.io/cluster": "x"}))}},
		"pods that pass for the app's database":    deployment("x", map[string]string{"cell.internal/database": "x"}),
		"a certificate for the sign-in page":       issuedBy("ClusterIssuer"),
		"an authority that asks the public one":    other("cert-manager.io/v1", "Issuer", map[string]any{"acme": map[string]any{"server": "https://acme.example"}}),
		"a release without what the platform sets": other("helm.toolkit.fluxcd.io/v1", "HelmRelease", map[string]any{"interval": "1m"}),
	}
	allowed := map[string]client.Object{
		"a Service":                           service(corev1.ServiceTypeClusterIP),
		"a Service without a type":            service(""),
		"another name for a database outside": service(corev1.ServiceTypeExternalName),
		"its pods":                            deployment("x", component("runner")),
		"a job":                               &batchv1.Job{ObjectMeta: meta("x"), Spec: job(map[string]string{})},
		"a scheduled job":                     &batchv1.CronJob{ObjectMeta: meta("x"), Spec: batchv1.CronJobSpec{Schedule: "* * * * *", JobTemplate: batchv1.JobTemplateSpec{Spec: job(map[string]string{})}}},
		"its settings":                        &corev1.ConfigMap{ObjectMeta: meta("x")},
		"an account and rights of its own":    &rbacv1.RoleBinding{ObjectMeta: meta("x"), RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "view"}, Subjects: []rbacv1.Subject{{Kind: "ServiceAccount", Name: "x", Namespace: ns}}},
		"an authority of its own":             other("cert-manager.io/v1", "Issuer", map[string]any{"selfSigned": map[string]any{}}),
		"a certificate of its own authority":  issuedBy("Issuer"),
	}
	deadline := time.Now().Add(30 * time.Second)
	for chart.Create(ctx, wayOut("x"), client.DryRunAll) == nil && time.Now().Before(deadline) { // the fence takes a moment to stand
		time.Sleep(200 * time.Millisecond)
	}
	fenced := func(err error) bool { return err != nil && strings.Contains(err.Error(), "cell-chart-fence") }
	for _, account := range []string{"helm-deployer", "default"} {
		in := as(ns + ":" + account)
		for what, o := range refused {
			if err := in.Create(ctx, o.DeepCopyObject().(client.Object), client.DryRunAll); !fenced(err) {
				t.Errorf("%s makes %s: %v", account, what, err)
			}
		}
		for what, o := range allowed {
			if err := in.Create(ctx, o.DeepCopyObject().(client.Object), client.DryRunAll); err != nil {
				t.Errorf("%s may make %s: %v", account, what, err)
			}
		}
	}

	// What the platform made there stays, whatever kind it is.
	made := map[string]client.Object{"the way out's fence": wayOut("cell-egress"), "the app's address": ingress("evil", "evil.cell.example"),
		"the login": deployment("login-proxy", component("login-proxy")), "the operator's own rights": &rbacv1.RoleBinding{ObjectMeta: meta("cell-operator"), RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "view"}}}
	for what, o := range made {
		o.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "cell-operator"})
		if err := operator.Create(ctx, o); err != nil {
			t.Fatalf("the operator makes %s: %v", what, err)
		}
		o.SetManagedFields(nil)
		o.SetLabels(map[string]string{"app.kubernetes.io/managed-by": "Helm"})
		if err := chart.Update(ctx, o.DeepCopyObject().(client.Object)); !fenced(err) {
			t.Errorf("a chart changes %s: %v", what, err)
		}
		if err := chart.Delete(ctx, o.DeepCopyObject().(client.Object)); !fenced(err) {
			t.Errorf("a chart takes %s away: %v", what, err)
		}
	}
	if err := chart.DeleteAllOf(ctx, &networkingv1.NetworkPolicy{}, client.InNamespace(ns)); !fenced(err) {
		t.Errorf("a chart takes all network rules away: %v", err)
	}
	// Its own it changes and takes away, also a network rule from before the fence.
	old := wayOut("old")
	mine := deployment("mine", map[string]string{})
	for _, o := range []client.Object{old, mine} {
		if err := admin.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	if err := chart.Delete(ctx, old); err != nil {
		t.Errorf("a chart's old network rule stays: %v", err)
	}
	mine.Spec.Template.Labels["version"] = "2"
	if err := chart.Update(ctx, mine); err != nil {
		t.Errorf("a chart changes its own: %v", err)
	}
	mine.Spec.Template.Labels["cnpg.io/cluster"] = "x"
	if err := chart.Update(ctx, mine); !fenced(err) {
		t.Errorf("a chart's pods leave the fence later: %v", err)
	}
}

// anyKind has the API server take objects of a kind it does not know, whatever
// they hold.
func anyKind(t *testing.T, admin client.Client, group, version, kind string) {
	t.Helper()
	plural := strings.ToLower(kind) + "s"
	open := true
	crd := &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: plural + "." + group}, Spec: apiextensionsv1.CustomResourceDefinitionSpec{
		Group: group, Scope: apiextensionsv1.NamespaceScoped, Names: apiextensionsv1.CustomResourceDefinitionNames{Plural: plural, Singular: strings.ToLower(kind), Kind: kind, ListKind: kind + "List"},
		Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{Name: version, Served: true, Storage: true,
			Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: &open}}}}}}
	if err := admin.Create(context.Background(), crd); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if err := admin.Get(context.Background(), client.ObjectKeyFromObject(crd), crd); err == nil {
			for _, c := range crd.Status.Conditions {
				if c.Type == apiextensionsv1.Established && c.Status == apiextensionsv1.ConditionTrue {
					return
				}
			}
		}
	}
	t.Fatalf("%s.%s never comes up", plural, group)
}
