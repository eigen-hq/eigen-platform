package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app whose data the platform reads for the cell's knowledge (E-920)
// gets the connector's pod with the app's own login to its database and
// bucket and with its volumes, all to read only.

// volumesAt is where the connector finds a folder per volume.
const volumesAt = "/volumes"

// attached is which of claims the app's own pods mount, and the machine
// those run on: a volume is attached to one at a time. Without own pods it
// is nothing. ponytail: volumes attached to two machines are read on the
// first one's alone.
func attached(ctx context.Context, c client.Reader, ns string, claims []string) (mounted []string, node string, err error) {
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(ns)); err != nil {
		return nil, "", err
	}
	slices.SortFunc(pods.Items, func(a, b corev1.Pod) int { return strings.Compare(a.Name, b.Name) })
	for _, p := range pods.Items {
		if p.Spec.NodeName == "" || cell.PlatformPod(p.Labels) || p.Labels["job-name"] != "" || p.DeletionTimestamp != nil ||
			p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed || node != "" && p.Spec.NodeName != node {
			continue
		}
		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim == nil || !slices.Contains(claims, v.PersistentVolumeClaim.ClaimName) {
				continue
			}
			node = p.Spec.NodeName
			if !slices.Contains(mounted, v.PersistentVolumeClaim.ClaimName) {
				mounted = append(mounted, v.PersistentVolumeClaim.ClaimName)
			}
		}
	}
	slices.Sort(mounted)
	return mounted, node, nil
}

// clearVolumes ends the connector where it holds the app's volumes on
// another machine than the app's pods wait for them on. ensureReader starts
// it again next to them.
func (r *AppReconciler) clearVolumes(ctx context.Context, app *cellv1.App) error {
	if !app.Reads() {
		return nil
	}
	var d appsv1.Deployment
	if err := r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: cell.Connector}, &d); err != nil {
		return client.IgnoreNotFound(err)
	}
	var claims []string
	for _, v := range d.Spec.Template.Spec.Volumes {
		if v.PersistentVolumeClaim != nil {
			claims = append(claims, v.PersistentVolumeClaim.ClaimName)
		}
	}
	_, node, err := attached(ctx, r, d.Namespace, claims)
	if err != nil || node == "" || node == pinnedNode(&d.Spec.Template.Spec) {
		return err
	}
	return client.IgnoreNotFound(r.Delete(ctx, &d))
}

// ensureReader runs the connector that reads the app's data, once the app
// itself runs: it goes where the app's volumes are.
func (r *AppReconciler) ensureReader(ctx context.Context, app *cellv1.App, data map[string]any, address string) error {
	if !app.Reads() || ConnectorImage == "" {
		return nil
	}
	claims, err := dataClaims(ctx, r, app)
	if err != nil {
		return err
	}
	claims, node, err := attached(ctx, r, Namespace(app.Name), claims)
	if err != nil {
		return err
	}
	_, err = r.apply(ctx, readerWorkload(app, data, address, claims, node)...)
	return err
}

// readerWorkload is the connector of an app the platform reads itself. Files
// belong to whatever user the app runs as, so it reads them as root, which
// here may pass by file permissions and nothing else; a file's text is taken
// by a child process of no user at all (internal/program/connector).
func readerWorkload(app *cellv1.App, data map[string]any, address string, claims []string, node string) []client.Object {
	pods := map[string]string{componentLabel: cell.Connector}
	port := intstr.FromInt32(cell.ConnectorPort)
	secret := func(env, name, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: name}, Key: key}}}
	}
	env := []corev1.EnvVar{
		{Name: "APP_URL", Value: address},
		{Name: "DOCUMENTS_URL", Value: cell.AppDocumentsURL(app.Name)},
		secret("CONTEXT_KEY", cell.AppContextSecret, cell.AppContextKey),
		{Name: "LEAVE_OUT", Value: literal(strings.Join(app.Spec.Knowledge.LeaveOut, "\n"))},
	}
	if shared := app.Spec.Knowledge.Shared; len(shared) > 0 {
		raw, _ := json.Marshal(shared) // strings alone, it cannot fail
		env = append(env, corev1.EnvVar{Name: "SHARED", Value: literal(string(raw))})
	}
	text := func(of map[string]any, key string) string { s, _ := of[key].(string); return s }
	if db, ok := data["database"].(map[string]any); ok && app.Spec.Needs.Database != nil {
		engine := "postgres"
		if app.MySQL() {
			engine = "mysql"
			env = append(env, secret("DATABASE_CERT", mysqlTLS, corev1.TLSCertKey))
		}
		env = append(env, corev1.EnvVar{Name: "DATABASE_ENGINE", Value: engine},
			corev1.EnvVar{Name: "DATABASE_ADDRESS", Value: text(db, "host") + ":" + text(db, "port")},
			corev1.EnvVar{Name: "DATABASE_NAME", Value: text(db, "name")},
			corev1.EnvVar{Name: "DATABASE_USER", Value: text(db, "user")},
			secret("DATABASE_PASSWORD", text(db, "secretName"), "password"))
	}
	if b, ok := data["bucket"].(map[string]any); ok {
		env = append(env, corev1.EnvVar{Name: "BUCKET_URL", Value: text(b, "url")}, corev1.EnvVar{Name: "BUCKET_REGION", Value: text(b, "region")},
			corev1.EnvVar{Name: "BUCKET", Value: text(b, "name")},
			secret("BUCKET_KEY", text(b, "secretName"), "accessKeyId"), secret("BUCKET_SECRET", text(b, "secretName"), "secretAccessKey"))
	}
	volumes := []corev1.Volume{{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("2Gi"))}}}}
	mounts := []corev1.VolumeMount{{Name: "tmp", MountPath: "/tmp"}}
	for i, c := range claims {
		name := fmt.Sprintf("volume-%d", i)
		volumes = append(volumes, corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: c}}})
		mounts = append(mounts, corev1.VolumeMount{Name: name, MountPath: path.Join(volumesAt, c), ReadOnly: true})
	}
	if len(claims) > 0 {
		env = append(env, corev1.EnvVar{Name: "VOLUMES", Value: volumesAt})
	}
	spec := corev1.PodSpec{
		AutomountServiceAccountToken: ptr(false), EnableServiceLinks: ptr(false), InitContainers: networkGate(),
		SecurityContext: &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Containers: []corev1.Container{{
			Name: "connector", Image: ConnectorImage, ImagePullPolicy: corev1.PullIfNotPresent,
			Command:        []string{"/connector", "data"},
			Env:            env,
			Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: cell.ConnectorPort}},
			ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/healthz", Port: port}}},
			VolumeMounts:   mounts,
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
				Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("384Mi")},
			},
			SecurityContext: &corev1.SecurityContext{
				RunAsUser: ptr(int64(0)), RunAsNonRoot: ptr(false), AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
				// DAC_OVERRIDE reads files of any user (the mounts are read only);
				// the rest starts the child process as nobody and ends it.
				Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}, Add: []corev1.Capability{"DAC_OVERRIDE", "SETUID", "SETGID", "KILL"}},
			},
		}},
		Volumes: volumes,
	}
	if node == "" {
		// The platform image is on the first machine.
		spec.NodeSelector = map[string]string{serverLabel: "true"}
	}
	onNode(&spec, node)
	return []client.Object{
		&appsv1.Deployment{
			ObjectMeta: meta(app, cell.Connector),
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
				Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: pods}, Spec: spec},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, cell.Connector),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "http", Port: cell.ConnectorPort, TargetPort: port}}},
		},
	}
}
