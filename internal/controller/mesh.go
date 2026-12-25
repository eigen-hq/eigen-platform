package controller

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const (
	meshPolicy = "cell-mesh-policy"
	// meshServeConfig holds the router's TCP forwards (E-370).
	meshServeConfig = "cell-mesh-serve"
	meshName        = "cell-mesh"
	// policyAnnotation on the mesh's pods names the policy they read.
	policyAnnotation = "cell.internal/policy"
)

// MeshReconciler writes the mesh's access rules (E-56): the people's
// devices reach each other, and of the cell's address the web ports and the
// ports apps open (E-214), nothing else of the machine. The router gets its
// route without a manual approval.
type MeshReconciler struct {
	client.Client
}

func (r *MeshReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system(meshPolicy)}}
	})
	return ctrl.NewControllerManagedBy(mgr).
		Named("mesh").
		Watches(&corev1.ConfigMap{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && (o.GetName() == cell.ConfigName || o.GetName() == meshPolicy)
		}))).
		Watches(&corev1.Service{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetLabels()[portLabel] != "" || o.GetLabels()[outsideLabel] != ""
		}))).
		// The one just made names its rules at once: noticed only with the
		// next change of the rules, it would start twice on a new cell.
		Watches(&appsv1.Deployment{}, one, builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
			return o.GetNamespace() == cell.SystemNamespace && o.GetName() == meshName
		}))).
		Complete(r)
}

func (r *MeshReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return ctrl.Result{}, err
	}
	if cfg.Address == "" {
		return ctrl.Result{}, nil // no mesh: the cell has no address of its own
	}
	var open corev1.ServiceList
	if err := r.List(ctx, &open, client.HasLabels{portLabel}); err != nil {
		return ctrl.Result{}, err
	}
	var databases corev1.ServiceList
	if err := r.List(ctx, &databases, client.HasLabels{outsideLabel}); err != nil {
		return ctrl.Result{}, err
	}
	serve, routed, err := meshServe(databases.Items)
	if err != nil {
		return ctrl.Result{}, err
	}
	policy, err := meshRules(cfg.Addresses(), open.Items, routed)
	if err != nil {
		return ctrl.Result{}, err
	}
	// The router reads its forwards whenever they change (TS_SERVE_CONFIG).
	for name, data := range map[string]map[string]string{meshPolicy: {"policy.json": policy}, meshServeConfig: {"serve.json": serve}} {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cell.SystemNamespace}, Data: data}
		if _, err := serverApply(ctx, r.Client, cm); err != nil {
			return ctrl.Result{}, err
		}
	}
	var dep appsv1.Deployment
	if err := r.Get(ctx, system(meshName), &dep); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err) // it reads the policy when it starts
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(policy)))[:16]
	if dep.Spec.Template.Annotations[policyAnnotation] == sum {
		return ctrl.Result{}, nil
	}
	// ponytail: Headscale reads its policy only at start (or on SIGHUP), so a
	// changed port restarts it: tunnels stay, the relay is gone for some
	// seconds. A sidecar sending SIGHUP would spare that, should it matter.
	orig := dep.DeepCopy()
	if dep.Spec.Template.Annotations == nil {
		dep.Spec.Template.Annotations = map[string]string{}
	}
	dep.Spec.Template.Annotations[policyAnnotation] = sum
	return ctrl.Result{}, r.Patch(ctx, &dep, client.MergeFrom(orig))
}

type meshRule struct {
	Action string   `json:"action"`
	Src    []string `json:"src"`
	Proto  string   `json:"proto,omitempty"`
	Dst    []string `json:"dst"`
}

// meshRules is the Headscale policy for the cell's addresses, IPv4 and
// IPv6 (E-435), and the ports apps hold open on them: the operator's port
// Services on those addresses (an app's own Service gets none,
// cell-external-ips).
func meshRules(addresses []string, open []corev1.Service, routed []meshPort) (string, error) {
	members := []string{"autogroup:member"}
	var hosts []string
	for _, a := range addresses {
		if strings.Contains(a, ":") {
			hosts = append(hosts, a+"/128")
		} else {
			hosts = append(hosts, a+"/32")
		}
	}
	dst := func(ports string) []string {
		var out []string
		for _, h := range hosts {
			out = append(out, h+":"+ports)
		}
		return out
	}
	ports := map[string][]int32{}
	for _, svc := range open {
		if !slices.Contains(svc.Spec.ExternalIPs, addresses[0]) || svc.Annotations[meshAnnotation] == "false" {
			continue
		}
		for _, sp := range svc.Spec.Ports {
			proto := strings.ToLower(string(sp.Protocol))
			ports[proto] = append(ports[proto], sp.Port)
		}
	}
	acls := []meshRule{
		{Action: "accept", Src: members, Dst: []string{"autogroup:member:*"}},
		{Action: "accept", Src: members, Proto: "tcp", Dst: dst("80,443")},
	}
	// Each app port rule names its protocol: one without opens both, and
	// 22/udp of an app would open the machine's SSH to every device.
	for _, proto := range []string{"tcp", "udp"} {
		if p := ports[proto]; len(p) > 0 {
			slices.Sort(p)
			var list []string
			for _, n := range slices.Compact(p) {
				list = append(list, strconv.Itoa(int(n)))
			}
			acls = append(acls, meshRule{Action: "accept", Src: members, Proto: proto, Dst: dst(strings.Join(list, ","))})
		}
	}
	// The databases the router forwards (E-370), on its own mesh address: a
	// company app's to every member, a personal app's to its owner's
	// devices only (E-431).
	var shared []string
	for _, p := range routed {
		port := strconv.Itoa(int(p.port))
		if p.owner == "" {
			shared = append(shared, port)
		} else if user, ok := meshUser(p.owner); ok {
			acls = append(acls, meshRule{Action: "accept", Src: []string{user}, Proto: "tcp", Dst: []string{"tag:cell:" + port}})
		}
	}
	if len(shared) > 0 {
		acls = append(acls, meshRule{Action: "accept", Src: members, Proto: "tcp", Dst: []string{"tag:cell:" + strings.Join(shared, ",")}})
	}
	b, err := json.MarshalIndent(map[string]any{
		"tagOwners":     map[string][]string{"tag:cell": {}},
		"autoApprovers": map[string]any{"routes": routes(hosts)},
		"acls":          acls,
	}, "", "  ")
	return string(b), err
}

// routes approves the router's routes to the cell's addresses.
func routes(hosts []string) map[string][]string {
	out := map[string][]string{}
	for _, h := range hosts {
		out[h] = []string{"tag:cell"}
	}
	return out
}

// meshPort is a database port the router forwards; owner names the person
// whose devices alone reach it (a personal app's, E-431), else every
// member's do.
type meshPort struct {
	port  int32
	owner string
}

// meshServe is the router's serve config: each database opened to clients
// outside the cell (E-370) on its port of the router's mesh address,
// forwarded to its Service; routed are those ports, sorted.
func meshServe(databases []corev1.Service) (string, []meshPort, error) {
	tcp := map[string]any{}
	var routed []meshPort
	for _, svc := range databases {
		for _, p := range svc.Spec.Ports {
			tcp[strconv.Itoa(int(p.Port))] = map[string]any{"TCPForward": fmt.Sprintf("%s.%s.svc.cluster.local:%d", svc.Name, svc.Namespace, p.Port)}
			routed = append(routed, meshPort{port: p.Port, owner: svc.Annotations[outsideOwner]})
		}
	}
	slices.SortFunc(routed, func(a, b meshPort) int { return int(a.port - b.port) })
	b, err := json.Marshal(map[string]any{"TCP": tcp})
	return string(b), slices.CompactFunc(routed, func(a, b meshPort) bool { return a.port == b.port }), err
}

// meshUser is how Headscale's policy names a person: the cell's account
// name, which it takes from the login's preferred_username, with the one @
// it asks for. A name with more @ has none: the policy would not load.
func meshUser(name string) (string, bool) {
	switch strings.Count(name, "@") {
	case 0:
		return name + "@", true
	case 1:
		return name, true
	}
	return "", false
}
