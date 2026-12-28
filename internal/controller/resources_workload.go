package controller

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What runs of an app: its own containers, its cache and its connector.

// versionDigest is the digest of the current version, empty without one.
func versionDigest(app *cellv1.App) string { return string(app.Spec.Digests[app.Spec.Version]) }

// digestSuffix pins the image to the digest of the current version, if there
// is one. A digest of another version never applies.
func digestSuffix(app *cellv1.App) string {
	if d := versionDigest(app); d != "" {
		return "@" + d
	}
	return ""
}

// pullOf is when a machine asks the registry for image. Kubernetes asks at
// each start for any tag "latest", also one named by its digest, so without
// the internet the app stays down though its image lies there (E-1053). A
// digest names the same image for good. One without, such as a container
// whose tag is the app's version, keeps Kubernetes' way: it follows its tag.
func pullOf(image string) corev1.PullPolicy {
	if cell.PinnedTag.MatchString(image) {
		return corev1.PullIfNotPresent
	}
	return ""
}

// imageRef is the app's own image of src, pinned to its version's digest.
func imageRef(app *cellv1.App, src cellv1.ImageSource) string {
	return src.Repository + ":" + cmp.Or(src.Tag, app.Spec.Version) + digestSuffix(app)
}

// imageWorkload is the Deployment, Service, volumes and files of an image app.
// bridgeImage, if set, adds the loopback bridge of local cells (see bridge.go).
// restart are annotations of its pods whose change starts them again: the
// version of its credentials, of its certificate. routed are the service
// ports the app's published routes still reach.
func imageWorkload(app *cellv1.App, src cellv1.ImageSource, bridgeImage string, restart map[string]string, routed []int32) []client.Object {
	var objs []client.Object
	image := imageRef(app, src)
	// Every container trusts the cell CA and sees the app's files.
	shared := []corev1.EnvVar{
		{Name: "SSL_CERT_FILE", Value: "/etc/ssl/certs/ca-certificates.crt"},
		{Name: "REQUESTS_CA_BUNDLE", Value: "/etc/ssl/certs/ca-certificates.crt"},
		{Name: "NODE_EXTRA_CA_CERTS", Value: "/etc/cell/ca.crt"},
	}
	mounts := []corev1.VolumeMount{
		{Name: caConfigMap, MountPath: "/etc/ssl/certs/ca-certificates.crt", SubPath: "ca-certificates.crt", ReadOnly: true},
		{Name: caConfigMap, MountPath: "/etc/cell/ca.crt", SubPath: "ca.crt", ReadOnly: true},
	}
	volumes := []corev1.Volume{{Name: caConfigMap, VolumeSource: corev1.VolumeSource{
		ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: caConfigMap}},
	}}}
	// The certificate the app ends TLS with itself (E-442).
	if app.Spec.Needs.Certificate {
		mounts = append(mounts, corev1.VolumeMount{Name: "cell-cert", MountPath: certDir, ReadOnly: true})
		volumes = append(volumes, corev1.Volume{Name: "cell-cert", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: appCert(app)}}})
	}

	var appMounts, fileMounts []corev1.VolumeMount
	for _, v := range app.Spec.Needs.Volumes {
		objs = append(objs, &corev1.PersistentVolumeClaim{
			ObjectMeta: meta(app, v.Name),
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: v.Size}},
			},
		})
		volumes = append(volumes, corev1.Volume{Name: "vol-" + v.Name, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: v.Name},
		}})
		if v.MountPath != "" {
			appMounts = append(appMounts, corev1.VolumeMount{Name: "vol-" + v.Name, MountPath: v.MountPath})
		}
	}

	hash := sha256.New()
	if len(src.Files) > 0 {
		cm := &corev1.ConfigMap{ObjectMeta: meta(app, filesConfig), Data: map[string]string{}}
		var items []corev1.KeyToPath
		for i, f := range src.Files {
			key := fmt.Sprintf("f%d", i)
			cm.Data[key] = f.Content
			mode := int32(0o644)
			if f.Executable {
				mode = 0o755
			}
			items = append(items, corev1.KeyToPath{Key: key, Path: key, Mode: &mode})
			fileMounts = append(fileMounts, corev1.VolumeMount{Name: filesConfig, MountPath: f.Path, SubPath: key, ReadOnly: true})
			_, _ = fmt.Fprintf(hash, "%s\x00%s\x00%v\x00", f.Path, f.Content, f.Executable)
		}
		objs = append(objs, cm)
		volumes = append(volumes, corev1.Volume{Name: filesConfig, VolumeSource: corev1.VolumeSource{
			ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: filesConfig}, Items: items},
		}})
	}

	// Credentials come last: no env of the manifest replaces them (E-199).
	var creds []corev1.EnvVar
	for _, c := range app.Spec.Needs.Credentials {
		creds = append(creds, corev1.EnvVar{Name: c.Name, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: cell.AppCredentialsSecret}, Key: c.Name,
		}}})
	}
	containers := []corev1.Container{{
		Name:            "app",
		Image:           image,
		ImagePullPolicy: pullOf(image),
		Command:         src.Command,
		Args:            src.Args,
		Env:             mergeEnv(shared, src.Env, creds),
		Ports:           []corev1.ContainerPort{{Name: "http", ContainerPort: app.Spec.Access.Port}},
		VolumeMounts:    slices.Concat(mounts, appMounts, fileMounts),
		Resources:       src.Resources,
	}}
	withProbes(&containers[0], src.Probes, app.Spec.Access.Port)
	names := []string{"app"}
	for _, c := range src.Containers {
		img, env := c.Repository+":"+c.Tag, mergeEnv(shared, c.Env, creds)
		if c.Repository == "" {
			// The app's image: its settings too.
			img, env = image, mergeEnv(shared, src.Env, c.Env, creds)
			if c.Tag != "" {
				img = src.Repository + ":" + c.Tag
			}
		}
		own := slices.Concat(mounts, fileMounts)
		for _, m := range c.Mounts {
			own = append(own, corev1.VolumeMount{Name: "vol-" + m.Volume, MountPath: m.Path})
		}
		containers = append(containers, corev1.Container{
			Name: c.Name, Image: img, ImagePullPolicy: pullOf(img), Command: c.Command, Args: c.Args,
			Env: env, VolumeMounts: own, Resources: c.Resources,
		})
		withProbes(&containers[len(containers)-1], c.Probes, app.Spec.Access.Port)
		names = append(names, c.Name)
	}

	// No service links: Kubernetes would set <SERVICE>_PORT=tcp://... for
	// the app's own Service, which apps read as their own settings (Memos
	// takes MEMOS_PORT as its port).
	// A new volume is root's, mode 0755: an image that runs as another user
	// (USER in its Dockerfile) could not write it. Docker fills a new volume
	// from the image, its owner included; here the pod's group owns the
	// volume and may write it, and every process of the pod is in that
	// group. Set once, at the first mount: later files keep their modes.
	pod := corev1.PodSpec{InitContainers: networkGate(ownServices(app)...), Containers: containers, Volumes: volumes, EnableServiceLinks: ptr(false), Affinity: placement(app),
		SecurityContext: &corev1.PodSecurityContext{FSGroup: ptr(int64(1000)), FSGroupChangePolicy: ptr(corev1.FSGroupChangeOnRootMismatch)}}
	if app.Spec.Owner != "" {
		// Nobody reviewed a person's own app: a kernel of its own stands
		// between its code and the machine's (E-490).
		pod.RuntimeClassName, pod.AutomountServiceAccountToken = ptr(cell.Sandbox), ptr(false)
		if app.Spec.Inside() {
			ns := Namespace(app.Name)
			pod.DNSPolicy = corev1.DNSNone
			pod.DNSConfig = &corev1.PodDNSConfig{Nameservers: []string{insideDNSAddr},
				Searches: []string{ns + ".svc.cluster.local", "svc.cluster.local", "cluster.local"},
				Options:  []corev1.PodDNSConfigOption{{Name: "ndots", Value: ptr("5")}}}
		}
		for i := range pod.Containers {
			// ownAppWhy reads there why it stopped.
			pod.Containers[i].TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
		}
	}
	// A copy is tried, not used: it waits for room and goes first when a
	// machine runs short (E-601).
	if app.Spec.CopyOf != nil {
		pod.PriorityClassName = cell.PriorityBackground
	}
	for i := range pod.Containers {
		// What an own app asks for is also its limit where it names none;
		// another app's limit is the namespace's default unless it asks for
		// more: a default limit below the request would make the pod invalid
		// (appLimits).
		res := &pod.Containers[i].Resources
		for k, q := range res.Requests {
			if _, set := res.Limits[k]; set || k == corev1.ResourceCPU ||
				app.Spec.Owner == "" && (k != corev1.ResourceMemory || q.Cmp(cellv1.AppMemoryLimit) <= 0) {
				continue
			}
			if res.Limits == nil {
				res.Limits = corev1.ResourceList{}
			}
			res.Limits[k] = q
		}
	}
	// The services of a Compose file call each other by name; in one pod
	// they are all at localhost, the app itself also as "app".
	if len(src.Containers) > 0 {
		pod.HostAliases = []corev1.HostAlias{{IP: "127.0.0.1", Hostnames: names}}
	}
	if bridgeImage != "" {
		pod.Containers = append(pod.Containers, corev1.Container{
			Name:  "localhost-bridge",
			Image: bridgeImage,
		})
		// The bridge listens on 443; allow it without root.
		pod.SecurityContext.Sysctls = []corev1.Sysctl{{Name: "net.ipv4.ip_unprivileged_port_start", Value: "0"}}
	}
	selector := map[string]string{cellv1.LabelApp: app.Name}
	annotations := map[string]string{cellv1.GroupVersion.Group + "/files-hash": hex.EncodeToString(hash.Sum(nil))[:16]}
	maps.Copy(annotations, restart)
	objs = append(objs,
		&appsv1.Deployment{
			ObjectMeta: meta(app, app.Name),
			Spec: appsv1.DeploymentSpec{
				Replicas:        ptr(appReplicas(app)),
				MinReadySeconds: knownAfter,
				Selector:        &metav1.LabelSelector{MatchLabels: selector},
				// Volumes are ReadWriteOnce: never run old and new pod together.
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{
						Labels:      labels(app),
						Annotations: annotations,
					},
					Spec: pod,
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, app.Name),
			Spec: corev1.ServiceSpec{
				Selector: selector,
				// By number: any container of the pod may serve it (a web
				// server in front of the app).
				Ports: servicePorts(app, routed),
			},
		},
	)
	return objs
}

// appReplicas is how many copies of an image app run: none of an assistant
// its person paused (E-506).
func appReplicas(app *cellv1.App) int32 {
	if app.Spec.AssistantPaused() {
		return 0
	}
	return 1
}

// servicePorts are the web port of an image app's service, each other port
// an extra host reaches on it (E-228), the port of its context check
// (E-241) and the ports its published routes still reach: routes follow
// once the changed workload is ready, so a moved host or web port keeps its
// old port until then.
func servicePorts(app *cellv1.App, routed []int32) []corev1.ServicePort {
	var want []int32
	if c := app.Spec.ContextCheck; c != nil && c.Port != 0 {
		want = append(want, c.Port)
	}
	for _, h := range app.Spec.Access.Hosts {
		if svc, err := cellv1.ServiceName(cmp.Or(h.Service, app.Spec.Access.Service), app.Name); err == nil && svc == app.Name {
			want = append(want, cmp.Or(h.Port, app.Spec.Access.Port))
		}
	}
	ports := []corev1.ServicePort{{Name: "http", Port: app.Spec.Access.Port, TargetPort: intstr.FromInt32(app.Spec.Access.Port)}}
	for _, port := range append(want, routed...) {
		if !slices.ContainsFunc(ports, func(p corev1.ServicePort) bool { return p.Port == port }) {
			ports = append(ports, corev1.ServicePort{Name: fmt.Sprintf("port-%d", port), Port: port, TargetPort: intstr.FromInt32(port)})
		}
	}
	return ports
}

// envRef matches $(VAR), or $$, which escapes a dollar ($$(VAR) is no reference).
var envRef = regexp.MustCompile(`\$\$|\$\(([^)]+)\)`)

// literal is s for a container's variable or command that has to arrive as it
// is: Kubernetes reads $$ and $(VAR) in there as its own.
func literal(s string) string { return strings.ReplaceAll(s, "$", "$$") }

// mergeEnv joins env lists. A later variable replaces an earlier one of the
// same name (Kubernetes rejects two of one name); defaults come last and
// never replace what the app sets. Kubernetes expands $(VAR) only from
// variables before it, so each variable moves behind the ones it references;
// the rest keeps its order.
func mergeEnv(defaults []corev1.EnvVar, lists ...[]corev1.EnvVar) []corev1.EnvVar {
	var vars []corev1.EnvVar
	at := func(name string) int {
		return slices.IndexFunc(vars, func(e corev1.EnvVar) bool { return e.Name == name })
	}
	for _, l := range lists {
		for _, e := range l {
			if i := at(e.Name); i >= 0 {
				vars[i] = e
			} else {
				vars = append(vars, e)
			}
		}
	}
	for _, e := range defaults {
		if at(e.Name) < 0 {
			vars = append(vars, e)
		}
	}
	out := make([]corev1.EnvVar, 0, len(vars))
	seen := make([]bool, len(vars))
	var visit func(int)
	visit = func(i int) {
		if seen[i] { // placed, or a cycle that no order resolves
			return
		}
		seen[i] = true
		for _, m := range envRef.FindAllStringSubmatch(vars[i].Value, -1) {
			if j := at(m[1]); m[1] != "" && j >= 0 {
				visit(j)
			}
		}
		out = append(out, vars[i])
	}
	for i := range vars {
		visit(i)
	}
	return out
}

// CacheImage is the Valkey image of every app cache, set once at start from
// VALKEY_IMAGE (pinned by digest, E-76).
var CacheImage string

// cacheWorkload is the app's Valkey: a Deployment and Service cell-cache,
// its password in the Secret cell-cache. The pods carry no app label, so the
// app's Service never selects them.
func cacheWorkload(app *cellv1.App) []client.Object {
	mem := app.Spec.Needs.Cache.Memory
	if mem.IsZero() {
		mem = resource.MustParse("256Mi")
	}
	pods := map[string]string{cellv1.GroupVersion.Group + "/cache": app.Name}
	port := intstr.FromInt32(cachePort)
	return []client.Object{
		&appsv1.Deployment{
			ObjectMeta: meta(app, cacheName),
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				// Never two caches at once: a queue or a lock would split.
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), Affinity: placement(app), Containers: []corev1.Container{{
						Name:  "valkey",
						Image: CacheImage,
						// Memory only: no snapshots, no append log. A quarter of
						// the limit stays free for the server itself.
						Args: []string{"--requirepass", "$(PASSWORD)", "--maxmemory", fmt.Sprint(mem.Value() * 3 / 4),
							"--maxmemory-policy", "noeviction", "--save", "", "--appendonly", "no"},
						Env: []corev1.EnvVar{{Name: "PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
							LocalObjectReference: corev1.LocalObjectReference{Name: cacheName}, Key: "password"}}}},
						Ports:          []corev1.ContainerPort{{Name: "valkey", ContainerPort: cachePort}},
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: port}}},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceMemory: mem},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: mem},
						},
					}}},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, cacheName),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "valkey", Port: cachePort, TargetPort: port}}},
		},
	}
}

// ConnectorImage is the platform's image, which holds the connectors, set
// once at start from AGENT_IMAGE.
var ConnectorImage string

// connectorWorkload is the app's connector (E-479): a Deployment and
// Service cell-connector that reads the app at url, which people open at
// address. A pod of its own: an update of the platform replaces it without
// a restart of the app. It holds the app's context key and its own access
// to the app, nothing of the cluster.
func connectorWorkload(app *cellv1.App, url, address string) []client.Object {
	pods := map[string]string{componentLabel: cell.Connector}
	port := intstr.FromInt32(cell.ConnectorPort)
	secret := func(env, name, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: name}, Key: key}}}
	}
	return []client.Object{
		&appsv1.Deployment{
			ObjectMeta: meta(app, cell.Connector),
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				// Two would read the app twice.
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					Spec: corev1.PodSpec{
						AutomountServiceAccountToken: ptr(false), EnableServiceLinks: ptr(false), InitContainers: networkGate(),
						// The platform image is on the first machine.
						NodeSelector: map[string]string{serverLabel: "true"},
						Containers: []corev1.Container{{
							Name: "connector", Image: ConnectorImage, ImagePullPolicy: corev1.PullIfNotPresent,
							Command: []string{"/connector", app.Spec.Connector.Name},
							Env: []corev1.EnvVar{
								{Name: "APP_ADDRESS", Value: url},
								{Name: "APP_URL", Value: address},
								secret("APP_SECRET", "secret-"+app.Spec.Connector.Secret, "password"),
								{Name: "DOCUMENTS_URL", Value: cell.AppDocumentsURL(app.Name)},
								secret("CONTEXT_KEY", cell.AppContextSecret, cell.AppContextKey),
							},
							Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: cell.ConnectorPort}},
							ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/healthz", Port: port}}},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
								Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")},
							},
							SecurityContext: &corev1.SecurityContext{
								AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
								Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
							},
						}},
					},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, cell.Connector),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "http", Port: cell.ConnectorPort, TargetPort: port}}},
		},
	}
}

// serverLabel marks the cell's first machine, where the platform runs
// (E-61, E-240).
const serverLabel = "node-role.kubernetes.io/control-plane"

// elsewhere has an app's pods prefer joined machines, which carry the load,
// so the first machine keeps its room for the platform (E-240). A cell of
// one machine runs them there.
func elsewhere() *corev1.Affinity {
	return &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{{
			Weight: 100,
			Preference: corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
				{Key: serverLabel, Operator: corev1.NodeSelectorOpDoesNotExist},
			}},
		}},
	}}
}

// placement keeps the app's pods on the machines it may run on (E-350):
// those its images run on (E-112), in its site, trusted ones for a
// sensitive app and never a trusted one for a personal app; among them it
// prefers joined machines (E-240). cell.Allows is the same rule.
// ponytail: one architecture or both known ones; a third needs In.
func placement(app *cellv1.App) *corev1.Affinity {
	a := elsewhere()
	in := func(key string, v ...string) corev1.NodeSelectorRequirement {
		return corev1.NodeSelectorRequirement{Key: key, Operator: corev1.NodeSelectorOpIn, Values: v}
	}
	var req []corev1.NodeSelectorRequirement
	if len(app.Spec.Architectures) == 1 {
		req = append(req, in(corev1.LabelArchStable, string(app.Spec.Architectures[0])))
	}
	if site := app.Spec.Placement.Site; site != "" {
		req = append(req, in(cell.LabelSite, site))
	}
	if app.Spec.Placement.Sensitive {
		req = append(req, in(cell.LabelTrusted, "true"))
	}
	if app.Spec.Owner != "" {
		req = append(req, corev1.NodeSelectorRequirement{Key: cell.LabelTrusted, Operator: corev1.NodeSelectorOpDoesNotExist})
	}
	if app.Spec.SourceRules() {
		// A port whose rules go by address sees each visitor's own only on
		// the machine that holds the cell's address (E-545).
		req = append(req, corev1.NodeSelectorRequirement{Key: serverLabel, Operator: corev1.NodeSelectorOpExists})
	}
	if len(req) > 0 {
		a.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution = &corev1.NodeSelector{
			NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: req}}}
	}
	return a
}

// nodeAffinity is placement's node affinity as plain JSON values, for the
// database's cluster and a chart's workloads.
func nodeAffinity(app *cellv1.App) map[string]any {
	m, err := runtime.DefaultUnstructuredConverter.ToUnstructured(placement(app).NodeAffinity)
	if err != nil {
		panic(err) // a typed NodeAffinity always converts
	}
	return m
}
