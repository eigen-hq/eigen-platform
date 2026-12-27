package controller

import (
	"context"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The app's edge (E-541): what one visitor may ask of a path, and the
// proof-of-work check while the app is under attack. Each limited or
// checked path gets an Ingress of its own beside the app's, for the same
// names and through the same middlewares, so the ingress picks it by its
// longer path; nothing changes for the rest of the app.

const (
	// anubis is the check (Anubis) in front of an app under attack: it
	// passes a visitor on to the app once their browser solved it.
	anubis     = cell.AttackCheck
	anubisPort = 8923
	// edgeLabel marks an app's routes and middlewares for its paths, so
	// those of a path it no longer has go.
	edgeLabel   = "cell.internal/edge"
	edgeService = cell.EdgeService
	// refusedPage turns a refusal of a limit (413, 429) into a page that
	// says why, or JSON for a script (deploy/base/api.yaml).
	refusedPage = "cell-system-cell-refused@kubernetescrd"
	// anubisPolicy is what Anubis checks: browsers solve the check once;
	// other clients (an app's sync, webhooks, probes) cannot, and pass, as
	// the ban list and the flood guard stop a flood from one address.
	anubisPolicy = `bots:
  - name: well-known
    path_regex: ^/(\.well-known/.*|robots\.txt|favicon\.ico)$
    action: ALLOW
  - name: browsers
    user_agent_regex: (Mozilla|Opera)
    action: CHALLENGE
    challenge:
      difficulty: 4
      algorithm: fast
`
)

// AnubisImage is the check's image (ANUBIS_IMAGE).
var AnubisImage string

// edgeKey names a path's objects: the same path, the same names.
func edgeKey(path string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(path)) // a hash never fails
	return fmt.Sprintf("%08x", h.Sum32())
}

// edge adds to the app's objects its routes for limited and checked paths,
// their middlewares and, while it is under attack, the check; ing is the
// app's Ingress and chain its middlewares. Under attack for the whole app,
// ing's routes to svc go to the check instead.
func edge(app *cellv1.App, ing *networkingv1.Ingress, svc string, chain []string, attack cell.UnderAttack, attacked bool) []client.Object {
	var objs []client.Object
	backend := func(path string) networkingv1.IngressBackend {
		if attacked && attack.Checks(path) {
			return networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: anubis, Port: networkingv1.ServiceBackendPort{Number: anubisPort}}}
		}
		return networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: svc, Port: networkingv1.ServiceBackendPort{Number: app.Spec.Access.Port}}}
	}
	// The app's own names: its subdomain and its live domain, which lead
	// to svc; extra hosts lead to other services and keep their way.
	var own []networkingv1.IngressRule
	for _, r := range ing.Spec.Rules {
		if b := r.HTTP.Paths[0].Backend.Service; b != nil && b.Name == svc {
			own = append(own, r)
		}
	}
	if attacked && len(attack.Paths) == 0 {
		for _, r := range own {
			r.HTTP.Paths[0].Backend = backend("/")
		}
		// The inside probe asks the app itself, not the check.
		ing.Annotations[edgeService] = svc
	}
	paths := map[string]*cellv1.RouteLimit{}
	for i, l := range app.Spec.Access.Limits {
		paths[l.Path] = &app.Spec.Access.Limits[i]
	}
	if attacked {
		for _, p := range attack.Paths {
			if _, ok := paths[p]; !ok {
				paths[p] = nil
				// Its route is the longest there, so the limit above it comes along.
				if l, ok := cellv1.LimitAt(app.Spec.Access.Limits, p); ok {
					paths[p] = &l
				}
			}
		}
	}
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	slices.Sort(keys)
	for _, path := range keys {
		key := edgeKey(path)
		var limits []string
		if l := paths[path]; l != nil {
			mws := limitMiddlewares(app, key, *l)
			for _, m := range mws {
				limits = append(limits, m.GetName())
			}
			objs = append(objs, mws...)
		}
		route := &networkingv1.Ingress{
			ObjectMeta: edgeMeta(app, "edge-"+key),
			Spec:       networkingv1.IngressSpec{IngressClassName: ing.Spec.IngressClassName, TLS: ing.Spec.TLS},
		}
		for _, r := range own {
			route.Spec.Rules = append(route.Spec.Rules, networkingv1.IngressRule{Host: r.Host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{Path: path, PathType: ptr(networkingv1.PathTypePrefix), Backend: backend(path)}},
			}}})
		}
		route.Annotations = map[string]string{}
		var mws string
		if len(chain) > 0 {
			mws = middlewares(app, chain...)
		}
		if len(limits) > 0 {
			// The refused page wraps the limits, so it turns their 429 and
			// 413 into a page; the app's own middlewares come first.
			mws = joinMiddlewares(joinMiddlewares(mws, refusedPage), middlewares(app, limits...))
		}
		if mws != "" {
			route.Annotations[routerMiddlewares] = mws
		}
		objs = append(objs, route)
	}
	if attacked {
		objs = append(objs, anubisObjects(app, svc)...)
	}
	return objs
}

func joinMiddlewares(a, b string) string {
	if a == "" {
		return b
	}
	return a + "," + b
}

// edgeMeta is meta for an object of the app's edge.
func edgeMeta(app *cellv1.App, name string) metav1.ObjectMeta {
	m := meta(app, name)
	m.Labels[edgeLabel] = "true"
	return m
}

// limitMiddlewares are the middlewares of one path's limit: per minute and
// per day for each visitor (an IPv6 address by its /64, as the flood guard
// counts), and the largest request.
func limitMiddlewares(app *cellv1.App, key string, l cellv1.RouteLimit) []client.Object {
	source := map[string]any{"ipStrategy": map[string]any{"ipv6Subnet": int64(64)}}
	var out []client.Object
	mw := func(name string, spec map[string]any) {
		u := middleware(app, name, spec)
		u.SetLabels(edgeMeta(app, name).Labels)
		out = append(out, u)
	}
	if l.PerMinute > 0 {
		mw("limit-"+key+"-minute", map[string]any{"rateLimit": map[string]any{
			"average": int64(l.PerMinute), "period": "1m", "burst": int64(l.PerMinute), "sourceCriterion": source}})
	}
	if l.PerDay > 0 {
		mw("limit-"+key+"-day", map[string]any{"rateLimit": map[string]any{
			"average": int64(l.PerDay), "period": "24h", "burst": int64(l.PerDay), "sourceCriterion": source}})
	}
	if l.MaxBody != nil && l.MaxBody.Sign() > 0 {
		mw("limit-"+key+"-body", map[string]any{"buffering": map[string]any{"maxRequestBodyBytes": l.MaxBody.Value()}})
	}
	return out
}

// anubisObjects run the check for the app while it is under attack, in
// the app's namespace, in front of svc. Its key lives as long as the check:
// a visitor who passed stays passed for a week of the same attack.
func anubisObjects(app *cellv1.App, svc string) []client.Object {
	pods := map[string]string{componentLabel: anubis}
	port := intstr.FromInt32(anubisPort)
	return []client.Object{
		&corev1.ConfigMap{ObjectMeta: edgeMeta(app, anubis), Data: map[string]string{"policy.yaml": anubisPolicy}},
		&appsv1.Deployment{
			ObjectMeta: edgeMeta(app, anubis),
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false), NodeSelector: map[string]string{serverLabel: "true"},
						Containers: []corev1.Container{{
							Name: anubis, Image: AnubisImage,
							Env: []corev1.EnvVar{
								{Name: "BIND", Value: ":" + strconv.Itoa(anubisPort)},
								{Name: "TARGET", Value: fmt.Sprintf("http://%s:%d", svc, app.Spec.Access.Port)},
								{Name: "POLICY_FNAME", Value: "/etc/anubis/policy.yaml"},
								{Name: "DIFFICULTY", Value: "4"},
								{Name: "ED25519_PRIVATE_KEY_HEX", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
									LocalObjectReference: corev1.LocalObjectReference{Name: anubis}, Key: "key"}}},
							},
							Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: anubisPort}},
							ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: port}}},
							VolumeMounts:   []corev1.VolumeMount{{Name: "policy", MountPath: "/etc/anubis", ReadOnly: true}},
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
								Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
							},
							SecurityContext: &corev1.SecurityContext{
								RunAsUser: ptr(int64(1000)), RunAsNonRoot: ptr(true), ReadOnlyRootFilesystem: ptr(true),
								AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
								SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
							},
						}},
						Volumes: []corev1.Volume{{Name: "policy", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: anubis}}}}},
					},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: edgeMeta(app, anubis),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "http", Port: anubisPort, TargetPort: port}}},
		},
		// It reaches the app and the cluster's DNS, nothing else.
		&networkingv1.NetworkPolicy{
			ObjectMeta: edgeMeta(app, anubis),
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{MatchLabels: pods},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{{To: []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}},
					dnsEgress(networkingv1.NetworkPolicyPeer{
						NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: "kube-system"}},
						PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"k8s-app": "kube-dns"}},
					}, 53)},
			},
		},
	}
}

// edgeObject is one of an app's edge objects with its kind, which a typed
// object read from a list does not name itself.
type edgeObject struct {
	kind string
	client.Object
}

// edgeObjects reads what stands in front of the app in ns.
func (r *AppReconciler) edgeObjects(ctx context.Context, ns string) ([]edgeObject, error) {
	mw := &unstructured.UnstructuredList{}
	mw.SetGroupVersionKind(gvkMiddleware.GroupVersion().WithKind(gvkMiddleware.Kind + "List"))
	routes := &unstructured.UnstructuredList{}
	routes.SetGroupVersionKind(gvkRoute.GroupVersion().WithKind(gvkRoute.Kind + "List"))
	var found []edgeObject
	for _, list := range []client.ObjectList{&networkingv1.IngressList{}, &appsv1.DeploymentList{}, &corev1.ServiceList{}, &corev1.ConfigMapList{}, &networkingv1.NetworkPolicyList{}, mw, routes} {
		if err := r.List(ctx, list, client.InNamespace(ns), client.MatchingLabels{edgeLabel: "true"}); err != nil {
			return nil, err
		}
		items, err := apimeta.ExtractList(list)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			o := it.(client.Object)
			kind := o.GetObjectKind().GroupVersionKind().Kind
			if kind == "" {
				gvks, _, err := r.Scheme().ObjectKinds(o)
				if err != nil {
					return nil, err
				}
				kind = gvks[0].Kind
			}
			found = append(found, edgeObject{kind, o})
		}
	}
	return found, nil
}

// dropEdge removes the app's edge objects that published no longer holds:
// a path without its limit, the check after the attack, and its key.
func (r *AppReconciler) dropEdge(ctx context.Context, app *cellv1.App, published []*unstructured.Unstructured, attacked bool) error {
	ns := Namespace(app.Name)
	kept := func(kind, name string) bool {
		return slices.ContainsFunc(published, func(o *unstructured.Unstructured) bool { return o.GetKind() == kind && o.GetName() == name })
	}
	found, err := r.edgeObjects(ctx, ns)
	if err != nil {
		return err
	}
	for _, o := range found {
		if !kept(o.kind, o.GetName()) && (o.kind == "Ingress" || o.kind == gvkRoute.Kind || r.letGo(app, o.kind, o.GetName())) {
			if err := r.deleteOwn(ctx, o.Object); err != nil {
				return err
			}
		}
	}
	if !attacked {
		return r.dropCheckKey(ctx, ns)
	}
	return nil
}

// dropCheckKey removes the key of the check, which only the operator makes
// (ensureSecret, which leaves no mark of whose it is).
func (r *AppReconciler) dropCheckKey(ctx context.Context, ns string) error {
	key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: anubis}}
	if err := r.Get(ctx, client.ObjectKeyFromObject(key), key); err != nil || key.Labels[cellv1.LabelApp] == "" {
		return client.IgnoreNotFound(err)
	}
	return client.IgnoreNotFound(r.Delete(ctx, key))
}

// removeEdge removes all that stands in front of an app being removed: its
// routes would hold the host against the next app that gets it.
func (r *AppReconciler) removeEdge(ctx context.Context, ns string) error {
	found, err := r.edgeObjects(ctx, ns)
	if err != nil {
		return err
	}
	for _, o := range found {
		if err := r.deleteOwn(ctx, o.Object); err != nil {
			return err
		}
	}
	return r.dropCheckKey(ctx, ns)
}

// egressBandwidth is the pod annotation the CNI's bandwidth plugin reads.
const egressBandwidth = "kubernetes.io/egress-bandwidth"

// bandwidth is what the app sends out at most, in Mbit/s, 0 for no cap:
// its own, else the cell's, never above the hosting profile's ceiling.
func (r *AppReconciler) bandwidth(ctx context.Context, app *cellv1.App) (int32, error) {
	p, c, err := readProtection(ctx, r)
	if err != nil {
		return 0, err
	}
	return app.Spec.BandwidthOf(p.Bandwidth, c.Bandwidth), nil
}

// readProtection reads the cell's protection and the host's ceilings.
func readProtection(ctx context.Context, c client.Reader) (cell.Protection, cell.Ceilings, error) {
	var pcm, hcm corev1.ConfigMap
	if err := c.Get(ctx, system(cell.ProtectionConfig), &pcm); client.IgnoreNotFound(err) != nil {
		return cell.Protection{}, cell.Ceilings{}, err
	}
	p, err := cell.ReadProtection(pcm.Data)
	if err != nil {
		return p, cell.Ceilings{}, err
	}
	if err := c.Get(ctx, system(cell.HostingProfile), &hcm); client.IgnoreNotFound(err) != nil {
		return p, cell.Ceilings{}, err
	}
	h, err := cell.ReadHosting(hcm.Data)
	return p, h.Ceilings, err
}

// underAttackApps wakes the apps cell.UnderAttackConfig names, before and
// after a change: one whose attack ended is no longer in it.
func underAttackApps(_ context.Context, o client.Object) []reconcile.Request {
	cm, ok := o.(*corev1.ConfigMap)
	if !ok {
		return nil
	}
	var out []reconcile.Request
	for app := range cm.Data {
		out = append(out, reconcile.Request{NamespacedName: client.ObjectKey{Name: app}})
	}
	return out
}
