package controller

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The computer an app works on (needs.computer, E-1616): the app's image in a
// pod of its own with a kernel of its own, reached over SSH by the app alone.
// Whatever runs there is taken for a stranger's: it holds no key, reaches
// nothing in the cell and is no way back into the app.

const (
	computerPort = 2222
	computerUser = "user" // SSH wants a name; the computer has one user and asks for none
	// computerProgram is where the pod finds the platform's program, which
	// lets the app in and starts what it asks for.
	computerProgram = "/run/cell/computer"
)

func computerHome(m *cellv1.Computer) string {
	if m.Home == "" {
		return "/home/user"
	}
	return m.Home
}

// ensureComputer runs the app's computer until it answers, or removes one the
// app no longer has, its disk included.
func (r *AppReconciler) ensureComputer(ctx context.Context, app *cellv1.App, data map[string]any) (bool, string, error) {
	ns := Namespace(app.Name)
	src := app.Spec.Source.Image
	if app.Spec.Needs.Computer == nil || src == nil {
		// The Deployment is read from the cache and goes last: while it is
		// there, something of the computer may be, and without it nothing is
		// asked of the cluster.
		key := metav1.ObjectMeta{Namespace: ns, Name: computerName}
		if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: computerName}, &appsv1.Deployment{}); err != nil {
			return apierrors.IsNotFound(err), "", client.IgnoreNotFound(err)
		}
		for _, o := range []client.Object{&corev1.Service{ObjectMeta: key}, &corev1.PersistentVolumeClaim{ObjectMeta: key},
			&corev1.Secret{ObjectMeta: key}, &appsv1.Deployment{ObjectMeta: key}} {
			if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
				return false, "", err
			}
		}
		return true, "", nil
	}
	if err := r.ensureComputerKeys(ctx, ns); err != nil {
		return false, "", err
	}
	if app.Spec.CopyOf != nil {
		return true, "", nil // tried without one: it works for nobody
	}
	img, err := cell.Render(cellv1.ImageSource{Repository: src.Repository, Tag: src.Tag}, data)
	if err != nil {
		return false, unfilled + cell.CauseDetails + err.Error(), nil
	}
	m, err := cell.Render(*app.Spec.Needs.Computer, data)
	if err != nil {
		return false, unfilled + cell.CauseDetails + err.Error(), nil
	}
	stop, err := r.stopped(ctx, app)
	if err != nil {
		return false, "", err
	}
	applied, err := r.apply(ctx, computerWorkload(app, m, imageRef(app, img), stop)...)
	if err != nil {
		return false, "", err
	}
	var d appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(applied, "Deployment").Object, &d); err != nil {
		return false, "", err
	}
	if !stop && !rolledOut(&d) {
		return false, "starting", nil
	}
	return true, "", nil
}

// ensureComputerKeys makes the keys once: the app's, which lets it in, and
// the computer's own, by which the app knows it again.
func (r *AppReconciler) ensureComputerKeys(ctx context.Context, ns string) error {
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: computerName}, &corev1.Secret{})
	if !apierrors.IsNotFound(err) {
		return err
	}
	key, pub, err := sshKey()
	if err != nil {
		return err
	}
	host, hostPub, err := sshKey()
	if err != nil {
		return err
	}
	_, err = r.ensureSecret(ctx, ns, computerName, corev1.SecretTypeOpaque, map[string]string{"key": key, "client.pub": pub, "host": host, "host.pub": hostPub})
	return err
}

// sshKey is a new key as OpenSSH writes it, and its public half.
func sshKey() (private, public string, err error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		return "", "", err
	}
	p, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	return string(pem.EncodeToMemory(block)), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(p))), nil
}

// computerWorkload is the computer: a Deployment, a Service and a disk
// cell-computer. Its pod carries no app label, so the app's Service never
// selects it, and only the public half of the app's key.
func computerWorkload(app *cellv1.App, m cellv1.Computer, image string, stop bool) []client.Object {
	pods := map[string]string{componentLabel: computerName}
	port := intstr.FromInt32(computerPort)
	home := computerHome(&m)
	size := m.Size
	if size.IsZero() {
		size = resource.MustParse("5Gi")
	}
	user := m.User
	if user == 0 {
		user = 1000
	}
	res := *m.Resources.DeepCopy()
	if res.Requests == nil {
		res.Requests = corev1.ResourceList{}
	}
	if res.Limits == nil {
		res.Limits = corev1.ResourceList{}
	}
	if res.Requests.Memory().IsZero() {
		res.Requests[corev1.ResourceMemory] = cellv1.ComputerMemoryRequest
	}
	if res.Limits.Memory().IsZero() {
		res.Limits[corev1.ResourceMemory] = resource.MustParse("2Gi")
	}
	env := []corev1.EnvVar{{Name: "HOME", Value: home}, {Name: "COMPUTER_MEMORY", Value: strconv.FormatInt(res.Limits.Memory().Value(), 10)}}
	for _, e := range m.Env {
		// A $ is a $: Kubernetes would fill in other variables.
		env = append(env, corev1.EnvVar{Name: e.Name, Value: strings.ReplaceAll(e.Value, "$", "$$")})
	}
	fenced := func() *corev1.SecurityContext {
		return &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}
	}
	empty := func(name string, dir corev1.EmptyDirVolumeSource) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &dir}}
	}
	replicas, annotations := int32(1), map[string]string{}
	if stop {
		replicas = 0
	}
	if of := app.Status.FromCell; of != nil && of.Bandwidth > 0 {
		annotations[egressBandwidth] = fmt.Sprintf("%dM", of.Bandwidth)
	}
	return []client.Object{
		&corev1.PersistentVolumeClaim{
			ObjectMeta: meta(app, computerName),
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
			},
		},
		&appsv1.Deployment{
			ObjectMeta: meta(app, computerName),
			Spec: appsv1.DeploymentSpec{
				Replicas: &replicas,
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType}, // one disk
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods, Annotations: annotations},
					Spec: corev1.PodSpec{
						RuntimeClassName: ptr(cell.Sandbox), AutomountServiceAccountToken: ptr(false), EnableServiceLinks: ptr(false),
						Affinity: placement(app), Hostname: "computer",
						// What runs there may not listen to a goodbye.
						TerminationGracePeriodSeconds: ptr(int64(5)),
						SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: &user, RunAsGroup: &user, FSGroup: &user,
							FSGroupChangePolicy: ptr(corev1.FSGroupChangeOnRootMismatch),
							SeccompProfile:      &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
						InitContainers: append(networkGate(), corev1.Container{
							Name: "program", Image: ConnectorImage, ImagePullPolicy: corev1.PullIfNotPresent,
							Command:         []string{"/computer", "install", computerProgram},
							VolumeMounts:    []corev1.VolumeMount{{Name: "program", MountPath: "/run/cell"}},
							SecurityContext: fenced(),
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
								Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")},
							},
						}),
						Containers: []corev1.Container{{
							Name: "computer", Image: image, Command: []string{computerProgram}, Env: env,
							Ports:          []corev1.ContainerPort{{Name: "ssh", ContainerPort: computerPort}},
							ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: port}}},
							Resources:      res, SecurityContext: fenced(),
							TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
							VolumeMounts: []corev1.VolumeMount{
								{Name: "home", MountPath: home},
								{Name: "program", MountPath: "/run/cell", ReadOnly: true},
								{Name: "keys", MountPath: "/etc/computer", ReadOnly: true},
								{Name: "shm", MountPath: "/dev/shm"}, // a browser's pages: more than the 64 MB a container has
							},
						}},
						Volumes: []corev1.Volume{
							{Name: "home", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: computerName}}},
							empty("program", corev1.EmptyDirVolumeSource{}),
							empty("shm", corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory, SizeLimit: ptr(resource.MustParse("1Gi"))}),
							{Name: "keys", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: computerName,
								Items: []corev1.KeyToPath{{Key: "client.pub", Path: "client.pub"}, {Key: "host", Path: "host"}}}}},
						},
					},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, computerName),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "ssh", Port: computerPort, TargetPort: port}}},
		},
	}
}

// computerWeb tells whether the app's computer reaches the internet: as the
// app does. A person's assistant itself does not, but it works in the web
// from its computer, unless the cell keeps the web from its agents (E-359).
func (r *AppReconciler) computerWeb(ctx context.Context, app *cellv1.App) (bool, error) {
	if app.Spec.Needs.Computer == nil || !app.Spec.IsAssistant() {
		return app.Spec.Internet(), nil
	}
	var cm corev1.ConfigMap
	if err := r.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, &cm); client.IgnoreNotFound(err) != nil {
		return false, err
	}
	return cell.WebOn(cm.Data), nil
}

// computerEgress is all a computer reaches: the web on its two ports, within
// the app's rules, and the names for it. Nothing of the cell, not even the
// app. It is there for every app, so a computer never starts without it.
func computerEgress(app *cellv1.App, cellNet cellv1.Network, env *cellv1.RuleEnv, web bool) *networkingv1.NetworkPolicy {
	np := &networkingv1.NetworkPolicy{
		ObjectMeta: fenceMeta(app, computerName),
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{componentLabel: computerName}},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
		},
	}
	if !web || app.CutOff() || app.Spec.CopyOf != nil {
		return np
	}
	out := []networkingv1.NetworkPolicyEgressRule{{To: publicPeers(cellNet),
		Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(443))}, {Port: ptr(intstr.FromInt32(80))}}}}
	if env != nil {
		out, _ = outside(app, env, out)
	}
	np.Spec.Egress = append(out, dnsEgress(networkingv1.NetworkPolicyPeer{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: "kube-system"}},
		PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"k8s-app": "kube-dns"}},
	}, 53))
	return np
}
