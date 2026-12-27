package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app that comes as a Helm chart.

// helmWorkload is the chart source and Flux HelmRelease of a Helm app.
// PersistentVolumeClaims of the chart are kept on uninstall (data stays).
//
// The source's name is derived from what it points to (repository, and for
// OCI chart and version). Any source change therefore renames the source,
// which changes the HelmRelease spec: readiness for the HelmRelease's
// current generation then always means "deployed from the current source".
func helmWorkload(app *cellv1.App, src cellv1.HelmSource, restart map[string]string, dns *corev1.PodDNSConfig) ([]client.Object, error) {
	ns := Namespace(app.Name)
	m := func(apiVersion, kind, name string, spec map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": apiVersion, "kind": kind,
			"metadata": map[string]any{"name": name, "namespace": ns, "labels": toAny(labels(app))},
			"spec":     spec,
		}}
	}
	release := map[string]any{
		"interval": "10m",
		// Flux deploys the chart as the app's own deployer, which may change
		// only the app's namespace (not the cluster, as Flux itself may).
		"serviceAccountName": helmDeployer,
		// Never left suspended by the operator, and drift (e.g. workloads a
		// restore scaled to zero) is put back to the chart's state.
		"suspend": false,
		// Not what a chart's Secrets hold: a restore on another cell puts back
		// the keys the chart had made up there (E-501).
		"driftDetection": map[string]any{"mode": "enabled",
			"ignore": []any{map[string]any{"paths": []any{"/data"}, "target": map[string]any{"kind": "Secret"}}}},
		// A failed install or upgrade is tried again every five minutes
		// instead of stalling for good: the cause is often gone by then (a
		// volume that attaches again, E-243).
		"install": map[string]any{"strategy": map[string]any{"name": "RetryOnFailure"}},
		"upgrade": map[string]any{"strategy": map[string]any{"name": "RetryOnFailure"}},
	}
	patches := []any{map[string]any{
		"target": map[string]any{"kind": "PersistentVolumeClaim"},
		"patch":  "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata:\n  name: any\n  annotations:\n    helm.sh/resource-policy: keep\n",
	}}
	// The chart's pods run where the app may run, joined machines first
	// (E-240, E-350).
	// A CronJob's pods (a CI runner with credentials) follow the same rule.
	for _, kind := range []string{"Deployment", "StatefulSet", "Job", "CronJob"} {
		api := "apps/v1"
		if kind == "Job" || kind == "CronJob" {
			api = "batch/v1"
		}
		spec := map[string]any{"template": map[string]any{"spec": map[string]any{"affinity": map[string]any{"nodeAffinity": nodeAffinity(app)}}}}
		if kind == "CronJob" {
			spec = map[string]any{"jobTemplate": map[string]any{"spec": spec}}
		}
		patch, err := json.Marshal(map[string]any{"apiVersion": api, "kind": kind, "metadata": map[string]any{"name": "any"}, "spec": spec})
		if err != nil {
			return nil, err
		}
		patches = append(patches, map[string]any{"target": map[string]any{"kind": kind}, "patch": string(patch)})
	}
	// A copy runs none of its chart's CronJobs (E-318): one restored from
	// the backup (a CI runner) would run its original's work again.
	if app.Spec.CopyOf != nil {
		patches = append(patches, map[string]any{
			"target": map[string]any{"kind": "CronJob"},
			"patch":  "apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: any\nspec:\n  suspend: true\n",
		})
	}
	// Where the app is reached and what it reaches say its manifest alone
	// (E-1075). Network rules add up, so one of the chart's own would open a
	// way past them, and its own Ingress one past the login: left out here, a
	// chart that ships them installs all the same. Those made another way the
	// cluster refuses (cell-chart-fence).
	for _, kind := range []string{"NetworkPolicy", "Ingress"} {
		patches = append(patches, map[string]any{
			"target": map[string]any{"kind": kind},
			"patch":  "$patch: delete\napiVersion: networking.k8s.io/v1\nkind: " + kind + "\nmetadata:\n  name: any\n",
		})
	}
	// Its pods restart when people enter a credential anew or its
	// certificate is renewed, as an image app's do.
	if len(restart) > 0 {
		for _, kind := range []string{"Deployment", "StatefulSet", "DaemonSet"} {
			patch, err := json.Marshal(map[string]any{"apiVersion": "apps/v1", "kind": kind, "metadata": map[string]any{"name": "any"},
				"spec": map[string]any{"template": map[string]any{"metadata": map[string]any{"annotations": restart}}}})
			if err != nil {
				return nil, err
			}
			patches = append(patches, map[string]any{"target": map[string]any{"kind": kind}, "patch": string(patch)})
		}
	}
	// Its pods ask the relay for names while its rules name servers (E-547).
	if dns != nil {
		pod := map[string]any{"dnsPolicy": string(corev1.DNSNone), "dnsConfig": dns}
		for _, k := range []struct{ api, kind string }{{"apps/v1", "Deployment"}, {"apps/v1", "StatefulSet"}, {"apps/v1", "DaemonSet"}, {"batch/v1", "Job"}, {"batch/v1", "CronJob"}} {
			spec := map[string]any{"template": map[string]any{"spec": pod}}
			if k.kind == "CronJob" {
				spec = map[string]any{"jobTemplate": map[string]any{"spec": spec}}
			}
			patch, err := json.Marshal(map[string]any{"apiVersion": k.api, "kind": k.kind, "metadata": map[string]any{"name": "any"}, "spec": spec})
			if err != nil {
				return nil, err
			}
			patches = append(patches, map[string]any{"target": map[string]any{"kind": k.kind}, "patch": string(patch)})
		}
	}
	release["postRenderers"] = []any{map[string]any{"kustomize": map[string]any{"patches": patches}}}
	if src.Values != nil {
		var values map[string]any
		if err := json.Unmarshal(src.Values.Raw, &values); err != nil {
			return nil, fmt.Errorf("helm values: %w", err)
		}
		release["values"] = values
	}
	var source *unstructured.Unstructured
	if strings.HasPrefix(src.Repo, "oci://") {
		name := sourceName(app, src.Repo, src.Chart, src.Version)
		source = m("source.toolkit.fluxcd.io/v1", "OCIRepository", name, map[string]any{
			"interval": "1h",
			"url":      strings.TrimSuffix(src.Repo, "/") + "/" + src.Chart,
			"ref":      map[string]any{"tag": src.Version},
			"layerSelector": map[string]any{
				"mediaType": "application/vnd.cncf.helm.chart.content.v1.tar+gzip", "operation": "copy",
			},
		})
		release["chartRef"] = map[string]any{"kind": "OCIRepository", "name": name}
	} else {
		name := sourceName(app, src.Repo)
		source = m("source.toolkit.fluxcd.io/v1", "HelmRepository", name, map[string]any{"interval": "1h", "url": src.Repo})
		release["chart"] = map[string]any{"spec": map[string]any{
			"chart": src.Chart, "version": src.Version,
			"sourceRef": map[string]any{"kind": "HelmRepository", "name": name},
		}}
	}
	if app.Spec.CopyOf != nil {
		// The chart names the copy's volumes as its original's, so the
		// backup's volumes find theirs (E-318).
		release["releaseName"] = app.BackupApp()
	}
	deployer := &corev1.ServiceAccount{ObjectMeta: meta(app, helmDeployer)}
	binding := &rbacv1.RoleBinding{
		ObjectMeta: meta(app, helmDeployer),
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "admin"},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: helmDeployer, Namespace: ns}},
	}
	return []client.Object{deployer, binding, source, m("helm.toolkit.fluxcd.io/v2", "HelmRelease", app.Name, release)}, nil
}

func sourceName(app *cellv1.App, parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return app.Name + "-" + hex.EncodeToString(h[:])[:8]
}
