package controller

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// plainKubernetes is an app as it runs here, in plain Kubernetes (E-617):
// its Deployments, StatefulSets, Services, ConfigMaps and volume claims,
// without what only this cluster knows (status, ids, cluster addresses,
// placement on its machines, its runtime classes, the platform's
// annotations). Any Kubernetes applies it, and podman kube play runs it on
// one machine: what a company that leaves needs to run the app without the
// platform, beside its data in the export. Its Secrets are the export's
// keys/; its PostgreSQL database is plain SQL there, so CloudNativePG's own
// objects stay out.
func plainKubernetes(ctx context.Context, c client.Reader, app *cellv1.App) ([]byte, error) {
	ns := client.InNamespace(Namespace(app.Name))
	lists := []client.ObjectList{&appsv1.DeploymentList{}, &appsv1.StatefulSetList{}, &corev1.ServiceList{}, &corev1.ConfigMapList{}, &corev1.PersistentVolumeClaimList{}}
	kinds := []string{"Deployment", "StatefulSet", "Service", "ConfigMap", "PersistentVolumeClaim"}
	var out bytes.Buffer
	fmt.Fprintf(&out, "# %s as it ran in its cell, in plain Kubernetes. Its Secrets are in keys/ beside this file,\n# its files in files/, its database in database/. See the README of the export.\n", app.Name)
	for i, l := range lists {
		if err := c.List(ctx, l, ns); err != nil {
			return nil, fmt.Errorf("%s of %s: %w", kinds[i], app.Name, err)
		}
		items, err := runtime.DefaultUnstructuredConverter.ToUnstructured(l)
		if err != nil {
			return nil, err
		}
		raw, _ := items["items"].([]any)
		for _, it := range raw {
			o, _ := it.(map[string]any)
			if o == nil || !plainOwn(o) {
				continue
			}
			plain(o, kinds[i])
			b, err := yaml.Marshal(o)
			if err != nil {
				return nil, err
			}
			out.WriteString("---\n")
			out.Write(b)
		}
	}
	return out.Bytes(), nil
}

// plainOwn: the object is the app's, not the cluster's or the database
// operator's.
func plainOwn(o map[string]any) bool {
	meta, _ := o["metadata"].(map[string]any)
	if meta["name"] == "kube-root-ca.crt" {
		return false
	}
	owners, _ := meta["ownerReferences"].([]any)
	return !slices.ContainsFunc(owners, func(x any) bool {
		ref, _ := x.(map[string]any)
		api, _ := ref["apiVersion"].(string)
		return strings.HasPrefix(api, "postgresql.cnpg.io/")
	})
}

// plain strips what only this cluster knows from an object.
func plain(o map[string]any, kind string) {
	api := "v1"
	if kind == "Deployment" || kind == "StatefulSet" {
		api = "apps/v1"
	}
	o["apiVersion"], o["kind"] = api, kind
	delete(o, "status")
	meta, _ := o["metadata"].(map[string]any)
	o["metadata"] = map[string]any{"name": meta["name"]}
	if l, ok := meta["labels"]; ok {
		o["metadata"].(map[string]any)["labels"] = l
	}
	spec, _ := o["spec"].(map[string]any)
	switch kind {
	case "Service":
		for _, k := range []string{"clusterIP", "clusterIPs", "externalIPs", "ipFamilies", "ipFamilyPolicy", "internalTrafficPolicy", "healthCheckNodePort"} {
			delete(spec, k)
		}
	case "PersistentVolumeClaim":
		for _, k := range []string{"volumeName", "storageClassName", "volumeMode", "dataSource", "dataSourceRef"} {
			delete(spec, k)
		}
	case "Deployment", "StatefulSet":
		delete(spec, "revisionHistoryLimit")
		tpl, _ := spec["template"].(map[string]any)
		if tm, ok := tpl["metadata"].(map[string]any); ok {
			delete(tm, "annotations")
			delete(tm, "creationTimestamp")
		}
		if ps, ok := tpl["spec"].(map[string]any); ok {
			// Placement on this cell's machines and its own classes.
			for _, k := range []string{"nodeName", "nodeSelector", "affinity", "tolerations", "topologySpreadConstraints", "priorityClassName", "runtimeClassName", "schedulerName", "serviceAccountName", "serviceAccount", "imagePullSecrets"} {
				delete(ps, k)
			}
		}
		if claims, ok := spec["volumeClaimTemplates"].([]any); ok {
			for _, c := range claims {
				cm, _ := c.(map[string]any)
				delete(cm, "status")
				if cs, ok := cm["spec"].(map[string]any); ok {
					delete(cs, "storageClassName")
				}
				if m, ok := cm["metadata"].(map[string]any); ok {
					cm["metadata"] = map[string]any{"name": m["name"]}
				}
			}
		}
	}
}
