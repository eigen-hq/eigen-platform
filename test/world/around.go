package world

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// around plays the building blocks beside the platform whose own programs do
// not run in the world: they take what the platform asks of them and say it
// is done. Certificates and the platform's own databases are real, only made
// here: cert-manager would ask Let's Encrypt, and CloudNativePG takes a
// minute for what two containers do at once.
type around struct {
	w    *World
	kube client.Client
	seen client.Reader
	ca   *authority
	// measures is when the machine next tells the metrics how it is, unless a
	// test changed it since: knows is how many of the changes they know. told
	// is whether they know its last days.
	measures time.Time
	knows    int
	told     bool
	// cleared are the claims whose folder was emptied before their first use.
	cleared map[types.UID]bool
}

// The kinds of theirs the platform uses.
var (
	certificates = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "Certificate"}
	clusters     = schema.GroupVersionKind{Group: "postgresql.cnpg.io", Version: "v1", Kind: "Cluster"}
	// ready are the kinds that only need to say that they are.
	readyKinds = []schema.GroupVersionKind{
		{Group: "cert-manager.io", Version: "v1", Kind: "ClusterIssuer"}, {Group: "cert-manager.io", Version: "v1", Kind: "Issuer"},
		{Group: "helm.toolkit.fluxcd.io", Version: "v2", Kind: "HelmRelease"}, {Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "OCIRepository"},
		{Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "HelmRepository"}, {Group: "source.toolkit.fluxcd.io", Version: "v1", Kind: "GitRepository"},
	}
)

// run looks after them until ctx ends.
func (a *around) run(ctx context.Context) {
	for ; ctx.Err() == nil; sleep(ctx, 300*time.Millisecond) {
		for what, do := range map[string]func(context.Context) error{
			"webhooks": a.webhooks, "certificates": a.certificates, "databases": a.databases, "volumes": a.volumes, "addresses": a.addresses, "delivery": a.delivery,
			"larger volumes": a.grown, "disks": a.disks, "database backups": a.copies, "metrics": a.measure,
		} {
			if err := do(ctx); err != nil && !apierrors.IsConflict(err) && !apierrors.IsNotFound(err) {
				warn(ctx, "around the platform", "what", what, "error", err)
			}
		}
	}
}

// list returns the objects of a kind; none while its CRD is not there yet.
func (a *around) list(ctx context.Context, kind schema.GroupVersionKind) ([]unstructured.Unstructured, error) {
	l := &unstructured.UnstructuredList{}
	l.SetGroupVersionKind(kind.GroupVersion().WithKind(kind.Kind + "List"))
	if err := a.seen.List(ctx, l); err != nil && !meta.IsNoMatchError(err) && !apierrors.IsNotFound(err) {
		return nil, err
	}
	return l.Items, nil
}

// isReady is whether an object says so of what it is now.
func isReady(o *unstructured.Unstructured) bool {
	all, _, _ := unstructured.NestedSlice(o.Object, "status", "conditions")
	return slices.ContainsFunc(all, func(c any) bool {
		m, _ := c.(map[string]any)
		return m["type"] == "Ready" && m["status"] == "True" && m["observedGeneration"] == o.GetGeneration()
	})
}

// say writes an object's status: Ready, and what else is named.
func (a *around) say(ctx context.Context, o *unstructured.Unstructured, more map[string]any) error {
	if isReady(o) {
		return nil
	}
	was := o.DeepCopy()
	status := map[string]any{"observedGeneration": o.GetGeneration(), "conditions": []any{map[string]any{
		"type": "Ready", "status": "True", "reason": "Ready", "message": "", "observedGeneration": o.GetGeneration(), "lastTransitionTime": time.Now().UTC().Format(time.RFC3339),
	}}}
	for k, v := range more {
		status[k] = v
	}
	o.Object["status"] = status
	return a.kube.Status().Patch(ctx, o, client.MergeFrom(was))
}

// webhooks takes the checks away whose servers are only played: nobody would
// answer them, and Kubernetes would refuse everything they look at.
func (a *around) webhooks(ctx context.Context) error {
	var v admissionv1.ValidatingWebhookConfigurationList
	if err := a.seen.List(ctx, &v); err != nil {
		return err
	}
	for i := range v.Items {
		if err := a.kube.Delete(ctx, &v.Items[i]); err != nil {
			return err
		}
	}
	var mut admissionv1.MutatingWebhookConfigurationList
	if err := a.seen.List(ctx, &mut); err != nil {
		return err
	}
	for i := range mut.Items {
		if err := a.kube.Delete(ctx, &mut.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

// certificates is cert-manager: a Certificate for every Ingress that asks for
// one, and a signed one in the Secret of each.
func (a *around) certificates(ctx context.Context) error {
	have, err := a.list(ctx, certificates)
	if err != nil {
		return err
	}
	var in networkingv1.IngressList
	if err := a.seen.List(ctx, &in); err != nil {
		return err
	}
	for i := range in.Items {
		ing := &in.Items[i]
		issuer := ing.Annotations["cert-manager.io/cluster-issuer"]
		for _, t := range ing.Spec.TLS {
			if issuer == "" || t.SecretName == "" || slices.ContainsFunc(have, func(c unstructured.Unstructured) bool {
				return c.GetNamespace() == ing.Namespace && c.GetName() == t.SecretName
			}) {
				continue
			}
			c := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"secretName": t.SecretName, "dnsNames": toAny(t.Hosts), "issuerRef": map[string]any{"name": issuer, "kind": "ClusterIssuer", "group": "cert-manager.io"}}}}
			c.SetGroupVersionKind(certificates)
			c.SetNamespace(ing.Namespace)
			c.SetName(t.SecretName)
			c.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(ing, networkingv1.SchemeGroupVersion.WithKind("Ingress"))})
			if err := a.kube.Create(ctx, c); err != nil && !apierrors.IsAlreadyExists(err) && !meta.IsNoMatchError(err) {
				return err
			}
		}
	}
	for i := range have {
		c := &have[i]
		if isReady(c) {
			continue
		}
		name, _, _ := unstructured.NestedString(c.Object, "spec", "secretName")
		hosts, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames")
		isCA, _, _ := unstructured.NestedBool(c.Object, "spec", "isCA")
		crt, key := a.ca.pem, a.ca.keyPEM
		if !isCA {
			if crt, key, err = a.ca.issue(hosts); err != nil {
				return err
			}
		}
		if err := a.keep(ctx, c, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: c.GetNamespace(), Name: name}, Type: corev1.SecretTypeTLS,
			Data: map[string][]byte{"tls.crt": crt, "tls.key": key, "ca.crt": a.ca.pem}}); err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := a.say(ctx, c, map[string]any{"notBefore": now.Format(time.RFC3339), "notAfter": now.Add(90 * 24 * time.Hour).Format(time.RFC3339), "renewalTime": now.Add(60 * 24 * time.Hour).Format(time.RFC3339), "revision": int64(1)}); err != nil {
			return err
		}
	}
	return nil
}

// keep makes an object that belongs to owner, or leaves the one that is there.
func (a *around) keep(ctx context.Context, owner *unstructured.Unstructured, o client.Object) error {
	if a.seen.Get(ctx, client.ObjectKeyFromObject(o), o.DeepCopyObject().(client.Object)) == nil {
		return nil
	}
	if owner != nil {
		o.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: owner.GetAPIVersion(), Kind: owner.GetKind(), Name: owner.GetName(), UID: owner.GetUID()}})
	}
	if err := a.kube.Create(ctx, o); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// databases is CloudNativePG: for each Cluster a pod with its Services and
// the Secret an app signs in with. The platform's two run for real, and those
// of the apps a test wants so (Real), which start from a backup if they are to.
func (a *around) databases(ctx context.Context) error {
	all, err := a.list(ctx, clusters)
	if err != nil {
		return err
	}
	for i := range all {
		c := &all[i]
		ns, name := c.GetNamespace(), c.GetName()
		// A paused app's sleeps. A real one keeps its data in its pod, which stays.
		if c.GetAnnotations()["cnpg.io/hibernation"] == "on" && !a.w.isReal(ns) {
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-1"}}
			if err := a.kube.Delete(ctx, pod); client.IgnoreNotFound(err) != nil {
				return err
			}
			if up, _, _ := unstructured.NestedInt64(c.Object, "status", "readyInstances"); up > 0 {
				was := c.DeepCopy()
				c.Object["status"] = map[string]any{"instances": int64(0), "readyInstances": int64(0), "phase": "Cluster is hibernated"}
				if err := a.kube.Status().Patch(ctx, c, client.MergeFrom(was)); err != nil {
					return err
				}
			}
			continue
		}
		image, _, _ := unstructured.NestedString(c.Object, "spec", "imageName")
		db, _, _ := unstructured.NestedString(c.Object, "spec", "bootstrap", "initdb", "database")
		owner, _, _ := unstructured.NestedString(c.Object, "spec", "bootstrap", "initdb", "owner")
		given, _, _ := unstructured.NestedString(c.Object, "spec", "bootstrap", "initdb", "secret", "name")
		var from string // the backup it starts from, below the archive (copies)
		if again, ok, _ := unstructured.NestedMap(c.Object, "spec", "bootstrap", "recovery"); ok {
			db, _, _ = unstructured.NestedString(again, "database")
			owner, _, _ = unstructured.NestedString(again, "owner")
			given, _, _ = unstructured.NestedString(again, "secret", "name")
			id, _, _ := unstructured.NestedString(again, "recoveryTarget", "backupID")
			others, _, _ := unstructured.NestedSlice(c.Object, "spec", "externalClusters")
			if a.w.isReal(ns) && len(others) > 0 {
				of, _ := others[0].(map[string]any)
				as, _, _ := unstructured.NestedString(of, "plugin", "parameters", "serverName")
				from = filepath.Join(as, id)
			}
		}
		if db == "" {
			db = "app"
		}
		if owner == "" {
			owner = db
		}
		secret := given
		if secret == "" {
			secret = name + "-app"
			password, host := word(), name+"-rw."+ns
			uri := fmt.Sprintf("postgresql://%s:%s@%s:5432/%s", owner, password, host, db)
			if err := a.keep(ctx, c, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: secret}, Type: corev1.SecretTypeBasicAuth,
				StringData: map[string]string{"username": owner, "user": owner, "password": password, "dbname": db, "host": host, "port": "5432", "uri": uri, "pgpass": host + ":5432:" + db + ":" + owner + ":" + password}}); err != nil {
				return err
			}
		}
		if err := a.keep(ctx, c, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-ca"}, Data: map[string][]byte{"ca.crt": a.ca.pem}}); err != nil {
			return err
		}
		labels := map[string]string{"cnpg.io/cluster": name, "cnpg.io/instanceName": name + "-1", "cnpg.io/instanceRole": "primary", "role": "primary", "cnpg.io/podRole": "instance"}
		for _, s := range []string{"-rw", "-ro", "-r"} {
			if err := a.keep(ctx, c, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + s, Labels: map[string]string{"cnpg.io/cluster": name}},
				Spec: corev1.ServiceSpec{Selector: map[string]string{"cnpg.io/cluster": name, "cnpg.io/instanceRole": "primary"}, Ports: []corev1.ServicePort{{Name: "postgres", Port: 5432, TargetPort: intstr.FromInt32(5432)}}}}); err != nil {
				return err
			}
		}
		is := func(key string) *corev1.EnvVarSource {
			return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: key}}
		}
		// An extension the image lacks comes from an image of its own.
		var volumes []corev1.Volume
		var mounts []corev1.VolumeMount
		controls, libraries := "$system", "$libdir"
		if a.w.isReal(ns) {
			// Its certificate, which an app asks for, and the copies of the databases.
			crt, key, err := a.ca.issue([]string{name + "-rw", name + "-rw." + ns})
			if err == nil {
				err = a.keep(ctx, c, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-server"}, Type: corev1.SecretTypeTLS, Data: map[string][]byte{"tls.crt": crt, "tls.key": key}})
			}
			if err == nil {
				err = os.MkdirAll(a.w.archive(), 0o755)
			}
			if err != nil {
				return err
			}
			volumes = append(volumes, corev1.Volume{Name: "server", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: name + "-server"}}},
				corev1.Volume{Name: archiveVolume})
			mounts = append(mounts, corev1.VolumeMount{Name: "server", MountPath: "/server", ReadOnly: true}, corev1.VolumeMount{Name: archiveVolume, MountPath: "/archive", ReadOnly: true})
		}
		extensions, _, _ := unstructured.NestedSlice(c.Object, "spec", "postgresql", "extensions")
		for _, e := range extensions {
			e, _ := e.(map[string]any)
			extension, _, _ := unstructured.NestedString(e, "name")
			image, _, _ := unstructured.NestedString(e, "image", "reference")
			at := "/extensions/" + extension
			volumes = append(volumes, corev1.Volume{Name: extension, VolumeSource: corev1.VolumeSource{Image: &corev1.ImageVolumeSource{Reference: image}}})
			mounts = append(mounts, corev1.VolumeMount{Name: extension, MountPath: at, ReadOnly: true})
			controls, libraries = controls+":"+at+"/share", libraries+":"+at+"/lib"
		}
		if err := a.keep(ctx, c, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-1", Labels: labels}, Spec: corev1.PodSpec{
			Volumes:         volumes,
			SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(26)), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
			// What would archive its changes (copies): the platform waits for it.
			InitContainers: []corev1.Container{{Name: "plugin-barman-cloud", Image: image, Command: []string{"true"}}},
			Containers: []corev1.Container{{Name: "postgres", Image: image, Command: []string{"bash", "-ec", postgresScript},
				Env: []corev1.EnvVar{{Name: "DB", Value: db}, {Name: "DB_OWNER", ValueFrom: is("username")}, {Name: "DB_PASSWORD", ValueFrom: is("password")},
					{Name: "CONTROLS", Value: controls}, {Name: "LIBRARIES", Value: libraries}, {Name: "BACKUP", Value: from}},
				VolumeMounts:    mounts,
				Ports:           []corev1.ContainerPort{{Name: "postgresql", ContainerPort: 5432}},
				ReadinessProbe:  &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(5432)}}},
				Resources:       corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("64Mi")}},
				SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
			}}}}); err != nil {
			return err
		}
		var p corev1.Pod
		if err := a.seen.Get(ctx, client.ObjectKey{Namespace: ns, Name: name + "-1"}, &p); err != nil {
			return err
		}
		up, _, _ := unstructured.NestedInt64(c.Object, "status", "readyInstances")
		if ready(&p) == (up == 1) {
			continue
		}
		was := c.DeepCopy()
		status := map[string]any{"instances": int64(1), "readyInstances": int64(0), "phase": "Setting up primary", "currentPrimary": name + "-1", "targetPrimary": name + "-1", "instanceNames": []any{name + "-1"}}
		if ready(&p) {
			status["readyInstances"], status["phase"] = int64(1), "Cluster in healthy state"
			status["conditions"] = []any{map[string]any{"type": "Ready", "status": "True", "reason": "ClusterIsReady", "message": "Cluster is Ready", "lastTransitionTime": time.Now().UTC().Format(time.RFC3339)}}
		}
		c.Object["status"] = status
		if err := a.kube.Status().Patch(ctx, c, client.MergeFrom(was)); err != nil {
			return err
		}
	}
	return nil
}

// postgresScript starts an empty database with its owner, or one from a
// backup, whose owner has the password of today. Nothing in it is
// kept, so nothing waits for the disk. The knowledge's vectors (E-482) are
// there where the Cluster brings them.
const postgresScript = `cd /usr/lib/postgresql/*/bin
serve() { exec ./postgres -D /tmp/data -c listen_addresses='*' -c unix_socket_directories=/tmp -c fsync=off -c max_connections=200; }
if [ -s /tmp/data/PG_VERSION ]; then rm -f /tmp/data/postmaster.pid; serve; fi
if [ -n "$BACKUP" ]; then
  mkdir -m 700 /tmp/data
  tar -xf "/archive/$BACKUP.tar" -C /tmp/data
  ./pg_ctl -D /tmp/data -o "-c listen_addresses='' -c unix_socket_directories=/tmp" -w start >/dev/null
  ./psql -h /tmp -U postgres -v ON_ERROR_STOP=1 -v owner="$DB_OWNER" -v password="$DB_PASSWORD" <<'EOF' >/dev/null
alter role :"owner" login password :'password';
EOF
  ./pg_ctl -D /tmp/data -m fast -w stop >/dev/null
  serve
fi
./initdb -D /tmp/data -U postgres -A trust -E UTF8 --locale=C --no-sync >/dev/null
echo "host all all all scram-sha-256" >>/tmp/data/pg_hba.conf
if [ -d /server ]; then
  install -m 600 /server/tls.crt /server/tls.key /tmp/data/
  printf "ssl = on\nssl_cert_file = 'tls.crt'\nssl_key_file = 'tls.key'\n" >>/tmp/data/postgresql.conf
fi
printf "%s = '%s'\n" extension_control_path "$CONTROLS" dynamic_library_path "$LIBRARIES" >>/tmp/data/postgresql.conf
./pg_ctl -D /tmp/data -o "-c listen_addresses='' -c unix_socket_directories=/tmp" -w start >/dev/null
./psql -h /tmp -U postgres -v ON_ERROR_STOP=1 -v db="$DB" -v owner="$DB_OWNER" -v password="$DB_PASSWORD" <<'EOF' >/dev/null
create role :"owner" login password :'password' in role pg_read_all_data;
create database :"db" owner :"owner";
\c :"db"
select 'create extension vector' from pg_available_extensions where name = 'vector' \gexec
EOF
./pg_ctl -D /tmp/data -m fast -w stop >/dev/null
serve
`

// volumes is the storage: a claim gets its volume once a pod asks for it.
func (a *around) volumes(ctx context.Context) error {
	var claims corev1.PersistentVolumeClaimList
	if err := a.seen.List(ctx, &claims); err != nil {
		return err
	}
	for i := range claims.Items {
		c := &claims.Items[i]
		if c.Spec.VolumeName != "" || c.Annotations["volume.kubernetes.io/selected-node"] == "" || c.Spec.StorageClassName == nil {
			continue
		}
		// A new volume is empty: what an app before it kept under the same
		// name went with that one's volume.
		if !a.cleared[c.UID] {
			if err := a.w.remove("claims", c.Namespace, c.Name); err != nil {
				return err
			}
			a.cleared[c.UID] = true
		}
		if err := a.keep(ctx, nil, &corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "pvc-" + string(c.UID)}, Spec: corev1.PersistentVolumeSpec{
			Capacity: c.Spec.Resources.Requests, AccessModes: c.Spec.AccessModes, StorageClassName: *c.Spec.StorageClassName, PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain,
			ClaimRef:               &corev1.ObjectReference{Kind: "PersistentVolumeClaim", APIVersion: "v1", Namespace: c.Namespace, Name: c.Name, UID: c.UID},
			PersistentVolumeSource: corev1.PersistentVolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/var/lib/rancher/k3s/storage/pvc-" + string(c.UID)}},
		}}); err != nil {
			return err
		}
	}
	var all corev1.PersistentVolumeList
	if err := a.seen.List(ctx, &all); err != nil {
		return err
	}
	for i := range all.Items {
		if v := &all.Items[i]; v.Status.Phase == corev1.VolumeReleased && v.DeletionTimestamp == nil {
			if err := a.kube.Delete(ctx, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// addresses gives a service that asks for one the machine's address.
func (a *around) addresses(ctx context.Context) error {
	var all corev1.ServiceList
	if err := a.seen.List(ctx, &all); err != nil {
		return err
	}
	for i := range all.Items {
		s := &all.Items[i]
		if s.Spec.Type != corev1.ServiceTypeLoadBalancer || len(s.Status.LoadBalancer.Ingress) > 0 {
			continue
		}
		was := s.DeepCopy()
		s.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: Address}}
		if err := a.kube.Status().Patch(ctx, s, client.MergeFrom(was)); err != nil {
			return err
		}
	}
	return nil
}

// delivery is Flux, and whoever else only needs to say that it is ready.
func (a *around) delivery(ctx context.Context) error {
	for _, kind := range readyKinds {
		all, err := a.list(ctx, kind)
		if err != nil {
			return err
		}
		for i := range all {
			if err := a.say(ctx, &all[i], nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func ptr[T any](v T) *T { return &v }

func toAny(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

// word is a random password.
func word() string { return strings.ToLower(rand.Text()) }
