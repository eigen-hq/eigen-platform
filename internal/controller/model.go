package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ModelReconciler runs each Model's copies (E-230): a StatefulSet of
// llama.cpp servers from Image, each with its own volume for the file, and
// a Service the model gateway reaches them at. NetworkPolicy cell-models
// (deploy/base/models.yaml) lets only the gateway in, which checks each
// key. Both belong to the Model and go with it.
type ModelReconciler struct {
	client.Client
	Image string
}

func (r *ModelReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// The operator may not watch StatefulSets across the cluster (E-70): it
	// reads its own and looks again.
	return ctrl.NewControllerManagedBy(mgr).For(&cellv1.Model{}).Complete(r)
}

func (r *ModelReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	m := &cellv1.Model{}
	if err := r.Get(ctx, req.NamespacedName, m); err != nil || !m.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if r.Image == "" {
		return ctrl.Result{}, errors.New("the model server's image is not set (LLM_IMAGE)")
	}
	name := cell.ModelPrefix + m.Name
	labels := map[string]string{"app.kubernetes.io/name": name, "app.kubernetes.io/component": "model"}
	owner := []metav1.OwnerReference{*metav1.NewControllerRef(m, cellv1.GroupVersion.WithKind("Model"))}
	meta := metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name, Labels: labels, OwnerReferences: owner}
	storage := resource.MustParse("8Gi")
	if m.Spec.Storage != nil {
		storage = *m.Spec.Storage
	}
	replicas := ptr(int32(1))
	if m.Spec.Replicas != nil {
		replicas = m.Spec.Replicas
	}
	svc := &corev1.Service{ObjectMeta: meta, Spec: corev1.ServiceSpec{
		Selector: labels,
		Ports:    []corev1.ServicePort{{Name: "http", Port: 80, TargetPort: intstr.FromString("http")}},
	}}
	sts := &appsv1.StatefulSet{ObjectMeta: meta, Spec: appsv1.StatefulSetSpec{
		Replicas:    replicas,
		ServiceName: name,
		Selector:    &metav1.LabelSelector{MatchLabels: labels},
		// The copies download at once, not one after the other.
		PodManagementPolicy: appsv1.ParallelPodManagement,
		// A removed model frees its disk; a copy scaled away keeps its file
		// for when it comes back.
		PersistentVolumeClaimRetentionPolicy: &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
			WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
			WhenScaled:  appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
		},
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec:       llamaPod(r.Image, m.Spec.File, cell.LocalModelPrefix+m.Name, m.Spec.Embeddings, m.Spec.Resources),
		},
		VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
			ObjectMeta: metav1.ObjectMeta{Name: "models"},
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: storage}},
			},
		}},
	}}
	if _, err := serverApply(ctx, r.Client, svc, sts); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(sts), sts); err != nil {
		return ctrl.Result{}, err
	}
	// Why a copy waits is the scheduler's word: no machine has what it asks
	// for. The platform refuses nothing; it says so.
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": name}); err != nil {
		return ctrl.Result{}, err
	}
	// A changed spec replaces the copies: a copy counts once it runs the
	// StatefulSet's update revision, so agents wait for the new file.
	current := sts.Status.ObservedGeneration >= sts.Generation
	var st cellv1.ModelStatus
	for _, p := range pods.Items {
		for _, c := range p.Status.Conditions {
			switch {
			case c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue && current && p.DeletionTimestamp.IsZero() &&
				p.Labels[appsv1.ControllerRevisionHashLabelKey] == sts.Status.UpdateRevision:
				st.Ready++
			case c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && st.Waiting == "":
				st.Waiting = c.Message
			}
		}
		if p.DeletionTimestamp.IsZero() && st.Problem == "" {
			st.Problem = stopped(p.Status.ContainerStatuses)
		}
	}
	if st != m.Status {
		orig := m.DeepCopy()
		m.Status = st
		if err := r.Status().Patch(ctx, m, client.MergeFrom(orig)); err != nil {
			return ctrl.Result{}, err
		}
	}
	if st.Ready < *replicas {
		return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
	}
	return ctrl.Result{RequeueAfter: time.Minute}, nil
}

// stopped is why a copy stopped by itself and does not answer again: the end
// of what the server said, or the kubelet's reason, such as OOMKilled. ""
// while it runs its first time or answers.
func stopped(cs []corev1.ContainerStatus) string {
	for _, c := range cs {
		end := c.LastTerminationState.Terminated
		if c.State.Terminated != nil {
			end = c.State.Terminated
		}
		if c.Ready || end == nil {
			continue
		}
		// The kubelet's reason first: the log of one that ran out of memory
		// says nothing of it.
		if end.Reason != "" && end.Reason != "Error" {
			return end.Reason
		}
		said := strings.TrimSpace(end.Message)
		if said == "" {
			said = "exit code " + strconv.Itoa(int(end.ExitCode))
		}
		return said[max(len(said)-1000, 0):]
	}
	return ""
}

// llamaPod runs llama.cpp's server on the model file at source under the
// name alias. It downloads the file into volume models at the first start
// and reads it from there later, from a directory named by its address: a
// new address that fails never serves the file of the old one, and a file
// split in parts lands there too. What an earlier address left goes before
// the start. One request at a time gets the whole context; the others wait.
// ponytail: a 32k context with its cache in 8 bits needs about 5 GiB for a
// 4B model; CPU only, at the speed of the machine's cores. An embedding
// model reads each text whole, so its batch is its context, on two threads:
// it works in the background.
func llamaPod(image, source, alias string, embeddings bool, res corev1.ResourceRequirements, volumes ...corev1.Volume) corev1.PodSpec {
	sum := sha256.Sum256([]byte(source))
	key := hex.EncodeToString(sum[:8])
	dir := "/models/" + key
	secure := &corev1.SecurityContext{
		AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
		Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
	}
	models := corev1.VolumeMount{Name: "models", MountPath: "/models"}
	args := []string{"-m", dir + "/" + path.Base(source), "-mu", source, "-a", alias, "--host", "0.0.0.0", "--port", "8080", "--no-webui", "-np", "1"}
	if embeddings {
		args = append(args, "--embeddings", "-c", "2048", "-b", "2048", "-ub", "2048", "-t", "2")
	} else {
		// On processors alone, a model that thinks to itself first takes
		// minutes before it says a word (E-1560).
		args = append(args, "--jinja", "--reasoning", "off", "-c", strconv.Itoa(cell.LocalModelContext), "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0", "--cache-ram", "512")
	}
	return corev1.PodSpec{
		AutomountServiceAccountToken: ptr(false),
		SecurityContext:              &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(65532)), FSGroup: ptr(int64(65532))},
		// Only the hex key reaches the shell.
		InitContainers: []corev1.Container{{
			Name: "prune", Image: image, ImagePullPolicy: corev1.PullIfNotPresent,
			Command:         []string{"sh", "-c", "find /models -mindepth 1 -maxdepth 1 ! -name " + key + " ! -name lost+found -exec rm -rf {} + && mkdir -p " + dir},
			SecurityContext: secure, VolumeMounts: []corev1.VolumeMount{models},
		}},
		Containers: []corev1.Container{{
			Name: "llm", Image: image, ImagePullPolicy: corev1.PullIfNotPresent,
			Args:  args,
			Env:   []corev1.EnvVar{{Name: "LLAMA_CACHE", Value: dir}},
			Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8080}},
			// What it said last tells why it stopped (Model's status).
			TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
			// No liveness probe: the first start downloads for minutes.
			ReadinessProbe:  &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromString("http")}}, PeriodSeconds: 10},
			Resources:       res,
			SecurityContext: secure,
			VolumeMounts:    []corev1.VolumeMount{models, {Name: "tmp", MountPath: "/tmp"}},
		}},
		Volumes: append(volumes, corev1.Volume{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}),
	}
}
