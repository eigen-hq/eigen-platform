package controller

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// LoginProxyImage is the login proxy in front of a proxy app (oauth2-proxy,
// E-207), set once at start from OAUTH2_PROXY_IMAGE.
var LoginProxyImage string

// PostgresImage is the operand image of every app database, set once at
// start from POSTGRES_IMAGE (pinned by digest, E-76). Empty (tests): the
// database operator picks its own default.
var PostgresImage string

// Names of objects the operator creates in an app namespace.
const (
	caConfigMap   = "cell-ca"
	dbCluster     = "db"
	dbCredentials = "db-credentials"
	oidcSecret    = "oidc"
	filesConfig   = "files"
	authMiddle    = "login"
	// insideMiddle lets in only the company's network and the mesh (E-528),
	// and stripMiddle drops the login's headers a visitor sends.
	insideMiddle = "inside"
	stripMiddle  = "no-login-headers"
	loginProxy   = cell.LoginProxy
	loginPort    = 4180
	// componentLabel marks the login proxy's pods and those of the jobs
	// that reach the backup gateway (backupClient).
	componentLabel = "app.kubernetes.io/component"
	backupClient   = "cell-backup"
	hibernateKey   = "cnpg.io/hibernation"
	helmDeployer   = "helm-deployer"
	appNetwork     = "cell-ingress"
	appEgress      = "cell-egress"
	cacheName      = "cell-cache"
	hostRoutes     = "cell-hosts"
	aliasRoutes    = "cell-aliases"
	cachePort      = 6379
	// identityHTTPS is Keycloak's HTTPS port, where copies sign in (E-318).
	identityHTTPS = 8443
)

// Namespace of an app.
func Namespace(app string) string { return "app-" + app }

func labels(app *cellv1.App) map[string]string {
	return map[string]string{
		cellv1.LabelApp:                app.Name,
		"app.kubernetes.io/name":       app.Name,
		"app.kubernetes.io/managed-by": "cell-operator",
	}
}

// backupPodLabels are the labels of a backup job's pod. Without LabelApp:
// the app's Service selects by it, and would send visitors to the job while
// it runs.
func backupPodLabels(app *cellv1.App) map[string]string {
	l := runLabels(labels(app), componentLabel, backupClient)
	delete(l, cellv1.LabelApp)
	return l
}

func meta(app *cellv1.App, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{Name: name, Namespace: Namespace(app.Name), Labels: labels(app)}
}

// grants give the operator and the API their rights in the app's namespace
// (E-70): the operator's ClusterRole holds no writes in it, the API's no reads.
func grants(app *cellv1.App) []client.Object {
	bind := func(account, role string) client.Object {
		return &rbacv1.RoleBinding{
			ObjectMeta: meta(app, account),
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: account, Namespace: cell.SystemNamespace}},
		}
	}
	return []client.Object{bind("cell-operator", "cell-operator-app"), bind("cell-api", "cell-api-app")}
}

// appLimits give every container of every app a memory request and limit
// where it names none (E-601), so the scheduler counts every app and a
// leak stops at its limit, whoever wrote the pod (the operator or a
// chart). A person's own app is walled in tighter (E-500): a container
// that names no limits gets smaller ones, none takes more than 2 CPUs or 4
// GiB of disk beside its volumes, and the app's pods together hold at most
// 8 GiB of memory beside its database's and 30 GiB on volumes beside a
// copy of company data an admin approved. Each volume and the database's
// memory are bounded where they are declared (cellv1.OwnRoom,
// cellv1.OwnDatabaseMemory), and it makes no pods of its own.
func appLimits(app *cellv1.App) []client.Object {
	if app.Spec.Owner == "" {
		return []client.Object{&corev1.LimitRange{ObjectMeta: meta(app, limitsName), Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{
			Type:           corev1.LimitTypeContainer,
			Default:        corev1.ResourceList{corev1.ResourceMemory: cellv1.AppMemoryLimit},
			DefaultRequest: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: cellv1.AppMemoryRequest},
		}}}}}
	}
	mem, disk := resource.MustParse("8Gi"), resource.MustParse("30Gi")
	if d := app.Spec.Needs.Database; d != nil && d.Memory != nil {
		// A copy of company data keeps what an admin gave it; any other
		// database counts at most OwnDatabaseMemory, whatever a patch says.
		m := *d.Memory
		if d.CopyOf == nil && m.Cmp(cellv1.OwnDatabaseMemory) > 0 {
			m = cellv1.OwnDatabaseMemory
		}
		mem.Add(m)
	}
	if d := app.Spec.Needs.Database; d != nil && d.CopyOf != nil {
		disk.Add(d.Room())
	}
	q := func(cpu, memory, disk string) corev1.ResourceList {
		l := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceEphemeralStorage: resource.MustParse(disk)}
		if memory != "" {
			l[corev1.ResourceMemory] = resource.MustParse(memory)
		}
		return l
	}
	return []client.Object{
		&corev1.LimitRange{ObjectMeta: meta(app, limitsName), Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{
			Type: corev1.LimitTypeContainer, Default: q("1", "512Mi", "2Gi"), DefaultRequest: q("50m", cellv1.OwnMemoryRequest.String(), "64Mi"), Max: q("2", "", "4Gi"),
		}}}},
		&corev1.ResourceQuota{ObjectMeta: meta(app, limitsName), Spec: corev1.ResourceQuotaSpec{Hard: corev1.ResourceList{
			corev1.ResourceLimitsMemory: mem, corev1.ResourcePods: resource.MustParse("20"), corev1.ResourceRequestsStorage: disk,
		}}},
	}
}

// limitsName is the same for every app: an own app made a company app
// gets the company's defaults in place, never two LimitRanges, whose
// defaults would apply in no fixed order.
const limitsName = "limits"

// namespaceObj is the app's namespace. Pods in it may not be privileged or
// use the host's paths, network or processes, whoever writes them (the
// operator or a chart): an app cannot reach past its namespace.
func namespaceObj(app *cellv1.App, retained bool) *corev1.Namespace {
	l := labels(app)
	l["pod-security.kubernetes.io/enforce"] = "baseline"
	if retained {
		l[cellv1.LabelRetained] = "true"
	}
	if !app.Spec.Guarded() {
		l[cellv1.LabelSetUp] = setUpMark(&app.Spec)
	}
	// The restore test finds its copy's data by it, to delete it (E-275).
	if t := app.Labels[cellv1.LabelRestoreTest]; t != "" {
		l[cellv1.LabelRestoreTest] = t
	}
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: Namespace(app.Name), Labels: l}}
	switch {
	case app.Spec.Owner != "":
		ns.Annotations = map[string]string{cellv1.AnnotationOwner: app.Spec.Owner}
	case app.Spec.CopyOf != nil:
		ns.Annotations = map[string]string{cellv1.AnnotationCopyOf: app.Spec.CopyOf.App}
	}
	return ns
}

// network lets into an app's pods only its own namespace, the ingress
// (kube-system), the platform (cell-system: MCP gateway, operator) and the
// database operator. Other apps cannot reach it, so the login proxy's
// headers only ever come through the ingress or the gateway. An app's pods
// (all but its database's) reach out only to its namespace, DNS, the
// ingress (the cell's hosts resolve to it), public addresses on 80, 443
// and the ports it declares (port 0: all of them), over IPv6 too past the
// machines' sites (E-435), the devices in the
// company's network it names, never the cell's machines (E-419), and,
// with a bucket, the object storage's S3 port (E-191, A-24, E-303,
// E-381), and when it has files checked, the malware scanner (E-470). A company app reaches besides what its needs name in the cell:
// the identity when it signs in by OIDC, the mail server, the model
// gateway, the API for its context, the database it shares, people's
// mailboxes (E-446) and the TURN ports; its backup jobs the gateway (E-386). A copy's pods reach less (E-318): only its namespace,
// DNS and its bucket, and if it signs in by OIDC the identity's HTTPS port
// (its cell DNS sends it there); its backup jobs the gateway. So do a
// person's assistant's (E-503): of own apps it alone has backups.
func network(app *cellv1.App, cellNet cellv1.Network, env *cellv1.RuleEnv) []client.Object {
	objs := []client.Object{ingressPolicy(app)}
	copied := app.Spec.CopyOf != nil
	company := app.Spec.Owner == "" && !copied
	kube := func(key, value string) networkingv1.NetworkPolicyPeer {
		return networkingv1.NetworkPolicyPeer{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: "kube-system"}},
			PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{key: value}},
		}
	}
	platform := func(name string) networkingv1.NetworkPolicyPeer {
		return networkingv1.NetworkPolicyPeer{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: cell.SystemNamespace}},
			PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": name}},
		}
	}
	identity := platform("keycloak")
	public := publicPeers(cellNet)
	if proxied(app) {
		// The login proxy redeems the sign-in at the identity inside the cell.
		objs = append(objs, &networkingv1.NetworkPolicy{
			ObjectMeta: meta(app, loginProxy),
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{componentLabel: loginProxy}},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{{
					To:    []networkingv1.NetworkPolicyPeer{identity},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(8080))}},
				}, dnsEgress(kube("k8s-app", "kube-dns"), 53)},
			},
		})
	}
	ports := outboundPorts(app)
	if app.Spec.Internet() {
		ports = append([]networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(443))}, {Port: ptr(intstr.FromInt32(80))}}, ports...)
	}
	// What the app reaches outside the cell, under its rules (E-545).
	var out []networkingv1.NetworkPolicyEgressRule
	if len(ports) > 0 {
		out = append(out, networkingv1.NetworkPolicyEgressRule{To: public, Ports: ports})
	}
	if slices.ContainsFunc(app.Spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Port == 0 && o.Address == "" }) {
		// Every port and protocol: a rule without ports.
		out = append(out, networkingv1.NetworkPolicyEgressRule{To: public})
	}
	out = append(out, officeEgress(app, cellNet)...)
	apps := true
	if env != nil {
		out, apps = outside(app, env, out)
	}
	inside := []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}
	if company {
		inside = append(inside, kube("k8s-app", "kube-dns"))
		if apps {
			inside = append(inside, kube("app.kubernetes.io/name", "traefik"))
		}
	}
	egress := []networkingv1.NetworkPolicyEgressRule{{To: inside}}
	if app.Spec.Owner != "" {
		// An own app asks the cluster's DNS alone, and while it reaches
		// nothing outside, only the port that knows the cell's names
		// (E-491). It goes to no other app through the ingress.
		dns := 53
		if app.Spec.Inside() {
			dns = insideDNSPort
		}
		egress = append(egress, dnsEgress(kube("k8s-app", "kube-dns"), dns))
		if app.Spec.Needs.ModelKey() {
			// The calls alone (E-492), not the gateway's other ports.
			egress = append(egress, networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{platform("cell-models")},
				Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromString("http"))}}})
		}
		if app.Spec.IsAssistant() {
			// A person's assistant (E-503): its sign-in at the identity, the
			// MCP gateway at its public name through the ingress, and its
			// own mailbox, each at the name the inside DNS answers.
			egress = append(egress,
				networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{identity},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(identityHTTPS))}}},
				networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{kube("app.kubernetes.io/name", "traefik")},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromString("websecure"))}}},
				networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{platform("mail")},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(imapsPort))}, {Port: ptr(intstr.FromInt32(submissionsPort))}}})
		}
	}
	egress = append(egress, out...)
	if company {
		egress = append(egress, companyEgress(app, platform, cellNet.IPv6)...)
	}
	// A copy, and an app cut off for a malicious package (E-463), reaches its
	// own database and storage and nothing else.
	dns := kube("k8s-app", "kube-dns")
	if copied || app.CutOff() {
		own := []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}
		// Names asked of the DNS leave the cell too, and malicious packages
		// send what they steal that way: while one is in a cut off app, it
		// asks none, and may stop working. Other images ask again, to show
		// that they run (activity).
		if copied || !carriesMalware(app) || app.Status.Phase == cellv1.PhaseUpdating {
			own = append(own, dns)
		}
		egress = []networkingv1.NetworkPolicyEgressRule{{To: own}}
		// An app may not even start without its identity (Forgejo checks its
		// sign-in source at start). Its address resolves to Keycloak itself
		// for a copy, not to the ingress, so no other app is reached.
		if app.Spec.Access.Auth.Mode == "oidc" {
			egress = append(egress, networkingv1.NetworkPolicyEgressRule{
				To:    []networkingv1.NetworkPolicyPeer{identity},
				Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(identityHTTPS))}},
			})
		}
	}
	if !app.Spec.OwnTrial() {
		objs = append(objs, &networkingv1.NetworkPolicy{
			ObjectMeta: meta(app, backupClient),
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{componentLabel: backupClient}},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{{
					To:    []networkingv1.NetworkPolicyPeer{platform("backup-gateway")},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(8080))}},
				}, {To: []networkingv1.NetworkPolicyPeer{dns}}},
			},
		})
	}
	if app.Reads() {
		// The connector alone brings what it read to the API: the app's own
		// pods gain no way there (E-920).
		objs = append(objs, &networkingv1.NetworkPolicy{
			ObjectMeta: meta(app, cell.Connector),
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{componentLabel: cell.Connector}},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{{
					To:    []networkingv1.NetworkPolicyPeer{platform("cell-api")},
					Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(8080))}},
				}},
			},
		})
	}
	return append(objs, &networkingv1.NetworkPolicy{
		ObjectMeta: fenceMeta(app, appEgress),
		Spec: networkingv1.NetworkPolicySpec{
			// Every pod of the namespace, also the cache's, which carry no app
			// label. Only the database's are left out: its operator's instance
			// manager talks to the Kubernetes API, and the app's own user is
			// no superuser, so it cannot make Postgres connect out.
			PodSelector: metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
				{Key: "cnpg.io/cluster", Operator: metav1.LabelSelectorOpDoesNotExist}}},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
			Egress:      append(append(egress, bucketEgress(app)...), scanEgress(app)...),
		},
	})
}

// carriesMalware is whether the last check found a malicious package in the
// app that no admin accepted.
func carriesMalware(app *cellv1.App) bool {
	return len(app.Status.Malware.Open(cell.AcceptedFinds(app, nil))) > 0
}

// The cluster's DNS for own apps that reach nothing outside (E-491,
// deploy/bootstrap.sh): CoreDNS on a port of its own, where no name outside
// the cell exists.
const (
	insideDNSPort = 5353
	insideDNSAddr = "10.43.0.53"
)

func dnsEgress(dns networkingv1.NetworkPolicyPeer, port int) networkingv1.NetworkPolicyEgressRule {
	return networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{dns}, Ports: []networkingv1.NetworkPolicyPort{
		{Protocol: ptr(corev1.ProtocolUDP), Port: ptr(intstr.FromInt(port))}, {Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt(port))}}}
}

// GateImage runs the network gate (busybox, with nc).
var GateImage string

// gateScript waits until the pod's egress policy holds: the identity's
// plain port, which no app pod's policy lets through, stops answering. A
// new pod is outside its namespace's policies until the cluster's policy
// controller saw it start, a second or a few (O-82). ponytail: while the
// identity is down it passes at once; the window is seconds then.
const gateScript = `i=0
while nc -z -w 1 keycloak.` + cell.SystemNamespace + `.svc.cluster.local 8080 2>/dev/null; do
  i=$((i+1))
  if [ "$i" -ge 120 ]; then echo "the app's network policy does not hold after 2 minutes" >&2; exit 1; fi
  sleep 1
done`

// gateWaits goes on until the services the gate is given answer: an app that
// starts before its database stops again, and the machine lets it try only
// after a growing pause (E-1236). A new database sets the app's password
// within a second of its first answer. After ten minutes the app starts
// anyway: it may say better what is wrong.
const gateWaits = `
end=$(($(date +%s) + 600))
for at; do
  until nc -z -w 2 "${at%:*}" "${at##*:}" 2>/dev/null; do
    if [ "$(date +%s)" -ge "$end" ]; then echo "$at does not answer after 10 minutes" >&2; exit 0; fi
    late=1
    sleep 1
  done
done
[ -z "$late" ] || sleep 1`

// networkGate holds an app's own containers back until its network policy
// holds (E-387) and the services it names, as host:port, answer. A failed
// gate restarts, as any init container.
func networkGate(services ...string) []corev1.Container {
	if GateImage == "" {
		return nil
	}
	command := []string{"sh", "-c", gateScript}
	if len(services) > 0 {
		command = append([]string{"sh", "-c", gateScript + gateWaits, "gate"}, services...)
	}
	return []corev1.Container{{
		Name: "network-gate", Image: GateImage, Command: command,
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("8Mi")},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("32Mi")},
		},
		SecurityContext: &corev1.SecurityContext{
			RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(65534)), AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
			Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}, SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
	}}
}

// ownServices are the database and the cache the app has for itself.
func ownServices(app *cellv1.App) []string {
	var out []string
	at := func(name string, port int) {
		out = append(out, fmt.Sprintf("%s.%s.svc.cluster.local:%d", name, Namespace(app.Name), port))
	}
	if app.Postgres() {
		at(dbCluster+"-rw", 5432)
	}
	if app.MySQL() {
		at(mysqlName, mysqlPort)
	}
	if app.Spec.Needs.Cache != nil {
		at(cacheName, cachePort)
	}
	return out
}

// withProbes gives container c the probes of the manifest (E-382); a port
// left out is the app's.
func withProbes(c *corev1.Container, p *cellv1.Probes, port int32) {
	if p == nil {
		return
	}
	probe := func(q *cellv1.Probe) *corev1.Probe {
		if q == nil {
			return nil
		}
		at := intstr.FromInt32(cmp.Or(q.Port, port))
		out := &corev1.Probe{PeriodSeconds: cmp.Or(q.PeriodSeconds, 10), TimeoutSeconds: cmp.Or(q.TimeoutSeconds, 5), FailureThreshold: cmp.Or(q.FailureThreshold, 3)}
		switch {
		case q.Path != "":
			out.HTTPGet = &corev1.HTTPGetAction{Path: q.Path, Port: at}
		case q.TCP:
			out.TCPSocket = &corev1.TCPSocketAction{Port: at}
		default:
			out.Exec = &corev1.ExecAction{Command: q.Command}
		}
		return out
	}
	c.StartupProbe, c.ReadinessProbe, c.LivenessProbe = probe(p.Start), probe(p.Ready), probe(p.Live)
}

// companyEgress is what a company app's needs reach in the cell (E-386):
// the identity's HTTPS port when it signs in by OIDC (the cell's DNS sends
// auth.<domain> there), the mail server, the model gateway, the API for
// its context, the database it shares, and the TURN server on the cell's
// public address. Each of them checks who comes in.
func companyEgress(app *cellv1.App, platform func(string) networkingv1.NetworkPolicyPeer, ipv6 bool) []networkingv1.NetworkPolicyEgressRule {
	n := app.Spec.Needs
	var out []networkingv1.NetworkPolicyEgressRule
	if app.Spec.Access.Auth.Mode == "oidc" {
		out = append(out, networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{platform("keycloak")},
			Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(identityHTTPS))}}})
	}
	var to []networkingv1.NetworkPolicyPeer
	if n.Mail {
		to = append(to, platform("mail"))
	}
	if n.ModelKey() {
		to = append(to, platform("cell-models"))
	}
	if n.Context {
		to = append(to, platform("cell-api"))
	}
	if len(to) > 0 {
		out = append(out, networkingv1.NetworkPolicyEgressRule{To: to})
	}
	if n.Mailboxes && !n.Mail {
		// People's mailboxes, at the server's own name (E-446).
		out = append(out, networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{platform("mail")},
			Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(imapsPort))}, {Port: ptr(intstr.FromInt32(submissionsPort))}}})
	}
	if n.SharedDatabase != "" {
		// The shared database's server, PostgreSQL or MariaDB and MySQL
		// (E-418): the app's spec does not say which.
		in := &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: Namespace(n.SharedDatabase)}}
		for _, to := range []struct {
			key, value string
			port       int32
		}{{"cnpg.io/cluster", dbCluster, postgresPort}, {labelDatabase, n.SharedDatabase, mysqlPort}} {
			out = append(out, networkingv1.NetworkPolicyEgressRule{
				To:    []networkingv1.NetworkPolicyPeer{{NamespaceSelector: in, PodSelector: &metav1.LabelSelector{MatchLabels: map[string]string{to.key: to.value}}}},
				Ports: []networkingv1.NetworkPolicyPort{{Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt32(to.port))}},
			})
		}
	}
	if n.Turn {
		to := []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{CIDR: "0.0.0.0/0"}}}
		if ipv6 {
			to = append(to, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: "::/0"}})
		}
		out = append(out, networkingv1.NetworkPolicyEgressRule{
			To: to,
			Ports: []networkingv1.NetworkPolicyPort{
				{Protocol: ptr(corev1.ProtocolUDP), Port: ptr(intstr.FromInt32(cell.TurnPort))},
				{Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt32(cell.TurnPort))}},
		})
	}
	return out
}

// outboundPorts are the ports the app declared it reaches on the internet
// (E-381); a person approved them with the change that declared them. Port
// 0, every port, is a rule of its own.
func outboundPorts(app *cellv1.App) []networkingv1.NetworkPolicyPort {
	var out []networkingv1.NetworkPolicyPort
	for _, o := range app.Spec.Needs.Outbound {
		if o.Port == 0 || o.Address != "" {
			continue
		}
		out = append(out, networkingv1.NetworkPolicyPort{Protocol: ptr(cmp.Or(o.Protocol, corev1.ProtocolTCP)), Port: ptr(intstr.FromInt32(o.Port))})
	}
	return out
}

// officeEgress opens the devices in the company's own network an app
// names (E-419), each a rule of its own, without the cell's machines and
// network inside a range. ponytail: an entry Office refuses (a machine
// that joined at the device's address) is left out silently; the API
// refused it when it was written.
func officeEgress(app *cellv1.App, cellNet cellv1.Network) []networkingv1.NetworkPolicyEgressRule {
	var out []networkingv1.NetworkPolicyEgressRule
	for _, o := range app.Spec.Needs.Outbound {
		if o.IsName() {
			if rule, ok := nameEgress(app, o, cellNet); ok {
				out = append(out, rule)
			}
			continue
		}
		p, why := o.Office(cellNet)
		if o.Address == "" || why != "" {
			continue
		}
		block := &networkingv1.IPBlock{CIDR: p.String()}
		for _, r := range cellv1.CellRanges {
			if r.Bits() > p.Bits() && p.Contains(r.Addr()) {
				block.Except = append(block.Except, r.String())
			}
		}
		for _, m := range cellNet.Machines {
			if !p.IsSingleIP() && p.Contains(m) {
				out := netip.PrefixFrom(m, m.BitLen())
				if m.Is6() {
					out = cellv1.MachineNet(m) // Office refused a range inside it
				}
				if !slices.Contains(block.Except, out.String()) { // machines that share a /64
					block.Except = append(block.Except, out.String())
				}
			}
		}
		out = append(out, withPort(networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{{IPBlock: block}}}, o))
	}
	return out
}

// nameEgress opens the addresses a device's name resolved to (E-424), as
// the app's status records them, each checked again as an address of its
// own: a machine may have joined at one since.
func nameEgress(app *cellv1.App, o cellv1.Outbound, cellNet cellv1.Network) (networkingv1.NetworkPolicyEgressRule, bool) {
	var rule networkingv1.NetworkPolicyEgressRule
	i := slices.IndexFunc(app.Status.OfficeNames, func(n cellv1.OfficeName) bool { return n.Name == o.Address })
	if i < 0 {
		return rule, false
	}
	for _, a := range app.Status.OfficeNames[i].Addresses {
		if p, why := (cellv1.Outbound{Address: a}).Office(cellNet); why == "" && p.IsSingleIP() {
			rule.To = append(rule.To, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: p.String()}})
		}
	}
	return withPort(rule, o), len(rule.To) > 0
}

// withPort limits rule to o's port; port 0 is every port and protocol.
func withPort(rule networkingv1.NetworkPolicyEgressRule, o cellv1.Outbound) networkingv1.NetworkPolicyEgressRule {
	if o.Port != 0 {
		rule.Ports = []networkingv1.NetworkPolicyPort{{Protocol: ptr(cmp.Or(o.Protocol, corev1.ProtocolTCP)), Port: ptr(intstr.FromInt32(o.Port))}}
	}
	return rule
}

// bucketEgress lets a personal app with a bucket reach the object
// storage's S3 port; its key reaches only its own bucket.
func bucketEgress(app *cellv1.App) []networkingv1.NetworkPolicyEgressRule {
	if !app.Spec.Needs.Bucket {
		return nil
	}
	return []networkingv1.NetworkPolicyEgressRule{{
		To: []networkingv1.NetworkPolicyPeer{{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: cell.SystemNamespace}},
			PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": bucketBlock}},
		}},
		Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(bucketS3Port))}},
	}}
}

// scanEgress lets an app that has its files checked reach the malware
// scanner (E-470): a personal app and a copy too.
func scanEgress(app *cellv1.App) []networkingv1.NetworkPolicyEgressRule {
	if !app.Spec.Needs.MalwareScan {
		return nil
	}
	return []networkingv1.NetworkPolicyEgressRule{{
		To: []networkingv1.NetworkPolicyPeer{{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: cell.SystemNamespace}},
			PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": cell.Scan}},
		}},
		Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromInt32(cell.ScanICAP))}, {Port: ptr(intstr.FromInt32(cell.ScanClamd))}},
	}}
}

func ingressPolicy(app *cellv1.App) *networkingv1.NetworkPolicy {
	from := []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}
	for _, ns := range []string{"kube-system", cell.SystemNamespace, "cnpg-system"} {
		peer := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{
			MatchLabels: map[string]string{corev1.LabelMetadataName: ns},
		}}
		if app.CutOff() || app.Hidden() {
			// Cut off (E-463), or a restore test's copy (E-476): no visitor
			// and no agent, only the operator's health check.
			switch ns {
			case "kube-system":
				continue
			case cell.SystemNamespace:
				peer.PodSelector = &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": "cell-operator"}}
			}
		}
		from = append(from, peer)
	}
	return &networkingv1.NetworkPolicy{
		ObjectMeta: fenceMeta(app, appNetwork),
		Spec: networkingv1.NetworkPolicySpec{
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
			Ingress:     []networkingv1.NetworkPolicyIngressRule{{From: from}},
		},
	}
}

// fenceMeta is meta for a network rule: one that cuts the app off says so,
// so the change that asked for it sees it in place.
func fenceMeta(app *cellv1.App, name string) metav1.ObjectMeta {
	m := meta(app, name)
	if app.CutOff() {
		m.Annotations = map[string]string{cellv1.AnnotationCutOff: app.Annotations[cellv1.AnnotationCutOff]}
	}
	return m
}

// caBundle holds the cell CA alone (ca.crt) and together with the public
// roots of the operator image (ca-certificates.crt), so apps trust both.
func caBundle(app *cellv1.App, cellCA, systemCAs []byte) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: meta(app, caConfigMap),
		Data:       map[string]string{"ca.crt": string(cellCA), "ca-certificates.crt": trustBundle(systemCAs, cellCA)},
	}
}

// dbName names the app's database and its owner. A copy keeps its
// original's (E-318): its database is the original's, recovered.
// An own app's copy of company data keeps its source's (E-493).
func dbName(app *cellv1.App) string { return app.DatabaseName() }

// walSegment is how large the files of a new database's log are, in MB
// (E-1127). A database hands its log over every five minutes, however little
// it holds, and writes the file to its end before: with PostgreSQL's 16 MB,
// one that sleeps wrote 10 GB a day. It is set for good when the database is
// made; one recovered from a backup keeps its own.
const walSegment = int64(4)

// database is the app's single-instance CloudNativePG cluster as created.
// The owner role is managed, so its password always follows the
// db-credentials secret (also after restoring another cell's database).
// archive names the WAL archive; empty means the cell has no backup target.
func database(app *cellv1.App, archive string) *unstructured.Unstructured {
	room := app.Spec.Needs.Database.Room()
	size := room.String()
	spec := map[string]any{
		"instances":    int64(1),
		"primaryLease": primaryLease(1),
		"probes":       databaseProbes(),
		// It stops at once: an app's pooled connections never end by
		// themselves, and until they do nobody gets a new one (E-1023).
		"smartShutdownTimeout": int64(0),
		"storage":              map[string]any{"size": size},
		"affinity":             map[string]any{"nodeAffinity": nodeAffinity(app)},
		"bootstrap": map[string]any{"initdb": map[string]any{
			"database": dbName(app), "owner": dbName(app),
			"secret":         map[string]any{"name": dbCredentials},
			"walSegmentSize": walSegment,
		}},
		"managed": map[string]any{"roles": []any{ownerRole(app)}},
		"postgresql": map[string]any{
			"pg_hba": []any{outsideTLS},
			// No standby will ever ask for the 512 MB of its log that
			// CloudNativePG keeps for one: half of a volume of 1 GiB.
			"parameters": map[string]any{"wal_keep_size": "0"},
		},
	}
	if PostgresImage != "" {
		spec["imageName"] = PostgresImage
	}
	if m := app.Spec.Needs.Database.Memory; m != nil {
		spec["resources"] = map[string]any{"requests": map[string]any{"memory": m.String()}, "limits": map[string]any{"memory": m.String()}}
	}
	if archive != "" {
		spec["plugins"] = []any{archiverPlugin(archive)}
	}
	spec["monitoring"] = dbQueriesMonitoring()
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": dbCluster, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec":       spec,
	}}
}

// dbQueriesMonitoring has the database's exporter run the platform's
// queries: the connections per client address (E-530) and the size
// (E-534).
func dbQueriesMonitoring() map[string]any {
	return map[string]any{"customQueriesConfigMap": []any{map[string]any{"name": cell.DBQueriesConfigMap, "key": cell.DBQueriesKey}}}
}

// dbQueries holds the queries of dbQueriesMonitoring; the label has the
// database reload them when they change.
func dbQueries(app *cellv1.App) *corev1.ConfigMap {
	m := meta(app, cell.DBQueriesConfigMap)
	m.Labels["cnpg.io/reload"] = ""
	return &corev1.ConfigMap{ObjectMeta: m, Data: map[string]string{cell.DBQueriesKey: cell.DBQueries}}
}

// outsideTLS refuses the logins of clients outside the cell without TLS
// (E-370).
const outsideTLS = "hostnossl all /^outside_ all reject"

// ownerRole is the app's database owner. It reads every table of its
// database, also one another role made (an outside client, a person at the
// database): the export dumps the database as its owner (E-507).
func ownerRole(app *cellv1.App) map[string]any {
	return map[string]any{
		"name": dbName(app), "ensure": "present", "login": true,
		"passwordSecret": map[string]any{"name": dbCredentials},
		"inRoles":        []any{"pg_read_all_data"},
	}
}

// recoveryDatabase is the cluster recovered to the end of a base backup,
// or with at to that moment from the WAL after it (E-534), archiving into
// a new WAL archive.
func recoveryDatabase(app *cellv1.App, from cellv1.DatabaseBackup, archive, restoreUID string, at *metav1.Time) *unstructured.Unstructured {
	u := database(app, archive)
	u.SetAnnotations(map[string]string{restoreAnnotation: restoreUID})
	spec := u.Object["spec"].(map[string]any)
	// Only the version that wrote it reads it; ensureDatabase moves it on
	// (E-1431).
	if image, err := imageForArchive(PostgresImage, from.ServerName); err == nil && image != "" {
		spec["imageName"] = image
	}
	target := map[string]any{"backupID": from.BackupID, "targetImmediate": true}
	if at != nil {
		target = map[string]any{"backupID": from.BackupID, "targetTime": at.UTC().Format(time.RFC3339)}
	}
	spec["bootstrap"] = map[string]any{"recovery": map[string]any{
		"source": "origin", "database": dbName(app), "owner": dbName(app),
		"secret":         map[string]any{"name": dbCredentials},
		"recoveryTarget": target,
	}}
	spec["externalClusters"] = []any{map[string]any{
		"name": "origin",
		"plugin": map[string]any{"name": barmanPlugin, "parameters": map[string]any{
			"barmanObjectName": cryptStore, "serverName": from.ServerName,
		}},
	}}
	return u
}

func toAny(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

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

// imageWorkload is the Deployment, Service, volumes and files of an image app.
// bridgeImage, if set, adds the loopback bridge of local cells (see bridge.go).
// restart are annotations of its pods whose change starts them again: the
// version of its credentials, of its certificate. routed are the service
// ports the app's published routes still reach.
func imageWorkload(app *cellv1.App, src cellv1.ImageSource, bridgeImage string, restart map[string]string, routed []int32) []client.Object {
	var objs []client.Object
	tag := src.Tag
	if tag == "" {
		tag = app.Spec.Version
	}
	image := src.Repository + ":" + tag + digestSuffix(app)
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

// certificate for the app's hosts from the cell issuer, in the Secret of
// its name. The operator owns it (instead of the ingress annotation) so it
// can wait for its issuance.
func certificate(app *cellv1.App, name string, hosts []string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "cert-manager.io/v1", "kind": "Certificate",
		"metadata": map[string]any{"name": name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec": map[string]any{
			"secretName": name,
			"dnsNames":   toAnySlice(hosts),
			"issuerRef":  map[string]any{"kind": "ClusterIssuer", "name": cell.Issuer},
		},
	}}
}

// onWildcard serves the app's hosts with the cell's wildcard certificate
// (E-422): no certificate of its own, and its routes name no Secret, so the
// ingress answers with its default one, the wildcard. An own domain keeps
// its certificate.
func onWildcard(app *cellv1.App, objs []client.Object) []client.Object {
	own := app.Name + "-tls"
	return slices.DeleteFunc(objs, func(o client.Object) bool {
		switch o := o.(type) {
		case *networkingv1.Ingress:
			for i := range o.Spec.TLS {
				if o.Spec.TLS[i].SecretName == own {
					o.Spec.TLS[i].SecretName = ""
				}
			}
		case *unstructured.Unstructured:
			switch o.GetKind() {
			case "Certificate":
				return o.GetName() == own
			case "IngressRouteTCP":
				// A host's own name keeps its certificate (E-442).
				if o.GetName() == hostRoutes {
					o.Object["spec"].(map[string]any)["tls"] = map[string]any{}
				}
			}
		}
		return false
	})
}

// extraHost is a host of access.hosts as the routes serve it.
type extraHost struct {
	cellv1.Host
	FQDN, Service string
	// PortName names the TCP port of a service the app makes, when it has
	// a name.
	PortName string
	// Own is the host's own name once it is live (E-442).
	Own string
}

// extraHosts resolves the app's hosts of access.hosts: their names, kinds,
// ports and services. A host's service reads the app's name only, like a
// port's: no change moves a host onto other pods. wait says what is wrong.
func extraHosts(app *cellv1.App, cfg cell.Config) (hosts []extraHost, wait string) {
	for _, h := range app.Spec.Access.Hosts {
		tmpl := cmp.Or(h.Service, app.Spec.Access.Service)
		svc, err := cellv1.ServiceName(tmpl, app.Name)
		if err != nil {
			return nil, "host " + h.Name + ": service " + tmpl + " reads only the app's name and namespace: " + err.Error()
		}
		if errs := validation.IsDNS1123Label(svc); len(errs) > 0 {
			return nil, "host " + h.Name + ": " + svc + " is not a service name: " + strings.Join(errs, "; ")
		}
		h.Kind, h.Port = cmp.Or(h.Kind, "http"), cmp.Or(h.Port, app.Spec.Access.Port)
		hosts = append(hosts, extraHost{Host: h, FQDN: cfg.Host(h.Subdomain), Service: svc})
	}
	return hosts, ""
}

// ingress publishes the app under its subdomain and its extra hosts with its
// certificate: http hosts on its Ingress, tcp hosts on a TCP route whose TLS
// ends at the ingress. An app with the cell login in front (never with
// extra hosts) goes through the login proxy's middleware
// (loginProxyObjects); one open only in the company's network first through
// the ranges of inside (Network.Inside, E-528). A live own domain (E-330) leads to the app
// as its subdomain does, with its own certificate; the subdomain stays the
// first rule.
// Limited and checked paths get routes of their own (edge, E-541).
func ingress(app *cellv1.App, host, svc string, extra []extraHost, domain string, inside []string, attack cell.UnderAttack, attacked bool) []client.Object {
	prefix := networkingv1.PathTypePrefix
	rule := func(host, path, service string, port int32) networkingv1.IngressRule {
		return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Path: path, PathType: &prefix, Backend: networkingv1.IngressBackend{
				Service: &networkingv1.IngressServiceBackend{Name: service, Port: networkingv1.ServiceBackendPort{Number: port}},
			}}},
		}}}
	}
	ing := &networkingv1.Ingress{
		ObjectMeta: meta(app, app.Name),
		Spec: networkingv1.IngressSpec{
			IngressClassName: ptr("traefik"),
			TLS:              []networkingv1.IngressTLS{{Hosts: []string{host}, SecretName: app.Name + "-tls"}},
			Rules:            []networkingv1.IngressRule{rule(host, "/", svc, app.Spec.Access.Port)},
		},
	}
	names := []string{host}
	var routes []any
	var ownRoutes []client.Object
	for _, h := range extra {
		names = append(names, h.FQDN)
		if h.Kind == "tcp" {
			port := any(int64(h.Port))
			if h.PortName != "" {
				port = h.PortName
			}
			route := func(name string) map[string]any {
				return map[string]any{
					"match":    "HostSNI(`" + name + "`)",
					"services": []any{map[string]any{"name": h.Service, "port": port}},
				}
			}
			routes = append(routes, route(h.FQDN))
			// A host's own name has a route of its own: a TCP route names
			// one certificate, and Traefik picks it by the name (E-442).
			if h.Own != "" {
				ownRoutes = append(ownRoutes, &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRouteTCP",
					"metadata": map[string]any{"name": hostRoutes + "-" + h.Name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
					"spec": map[string]any{
						"entryPoints": []any{"websecure"},
						"routes":      []any{route(h.Own)},
						"tls":         map[string]any{"secretName": domainCert(app, h.Own)},
					},
				}})
			}
			continue
		}
		for _, name := range []string{h.FQDN, h.Own} {
			if name == "" {
				continue
			}
			r := rule(name, "/", h.Service, h.Port)
			if h.PortName != "" {
				r.HTTP.Paths[0].Backend.Service.Port = networkingv1.ServiceBackendPort{Name: h.PortName}
			}
			ing.Spec.Rules = append(ing.Spec.Rules, r)
		}
		ing.Spec.TLS[0].Hosts = append(ing.Spec.TLS[0].Hosts, h.FQDN)
		if h.Own != "" {
			ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{h.Own}, SecretName: domainCert(app, h.Own)})
		}
	}
	if domain != "" {
		ing.Spec.Rules = append(ing.Spec.Rules, rule(domain, "/", svc, app.Spec.Access.Port))
		ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{domain}, SecretName: domainCert(app, domain)})
	}
	objs := []client.Object{certificate(app, app.Name+"-tls", names), ing}
	if routes != nil {
		objs = append(objs, &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRouteTCP",
			"metadata": map[string]any{"name": hostRoutes, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
			"spec": map[string]any{
				"entryPoints": []any{"websecure"},
				"routes":      routes,
				"tls":         map[string]any{"secretName": app.Name + "-tls"},
			},
		}})
	}
	objs = append(objs, ownRoutes...)
	ing.Annotations = map[string]string{}
	var chain []string
	if app.Spec.Reach() == cellv1.AppReachNetwork {
		chain = append(chain, insideMiddle)
		objs = append(objs, middleware(app, insideMiddle, map[string]any{"ipAllowList": map[string]any{
			// No ipStrategy: the connection's own address, which no
			// header can fake.
			"sourceRange": toAnySlice(inside),
		}}))
	}
	if app.Spec.Access.Auth.Mode == "proxy" {
		// The app trusts the login's headers: nobody may send them to pass as
		// a person signed in, with or without a login in front.
		chain = append(chain, stripMiddle)
		objs = append(objs, middleware(app, stripMiddle, dropLoginHeaders()))
	}
	if app.Spec.CellLogin() || app.Spec.Guarded() {
		chain = append(chain, authMiddle)
	}
	if len(chain) > 0 {
		ing.Annotations[routerMiddlewares] = middlewares(app, chain...)
	}
	return append(objs, edge(app, ing, svc, chain, attack, attacked)...)
}

const routerMiddlewares = "traefik.ingress.kubernetes.io/router.middlewares"

// middlewares names the app's middlewares as an Ingress lists them.
func middlewares(app *cellv1.App, names ...string) string {
	full := make([]string, len(names))
	for i, n := range names {
		full[i] = Namespace(app.Name) + "-" + n + "@kubernetescrd"
	}
	return strings.Join(full, ",")
}

// middleware is a Traefik middleware of the app's.
func middleware(app *cellv1.App, name string, spec map[string]any) client.Object {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "traefik.io/v1alpha1", "kind": "Middleware",
		"metadata": map[string]any{"name": name, "namespace": Namespace(app.Name), "labels": toAny(labels(app))},
		"spec":     spec,
	}}
}

// proxied tells whether the login proxy stands in front of the app: its
// reach puts the cell login there (E-528), or it waits for its setup
// (E-420).
func proxied(app *cellv1.App) bool {
	return app.Spec.CellLogin() || app.Spec.Guarded() || app.Spec.RulesSignIn()
}

// setupClient is the login client of the proxy in front of an app with a
// login of its own (or none) while it waits for its setup (E-420).
func setupClient(app *cellv1.App) string { return cell.SetupClient(app.Name) }

// proxyClient is the login client the app's login proxy signs in with.
func proxyClient(app *cellv1.App) string {
	if app.Spec.Access.Auth.Mode == "proxy" {
		return app.Name
	}
	return setupClient(app)
}

// loginProxyObjects put an oauth2-proxy in front of a proxy app (E-207):
// Traefik asks it about every request (forward auth); it sends who is not
// signed in to the identity and passes the person on as headers. Its own
// paths (/oauth2: callback, sign-out) bypass the check. It redeems the
// sign-in at the identity inside the cell; the browser goes to the public
// one. An app open to some accounts lets in only those with its access
// role. It asks the identity again once a minute, so whoever was signed out,
// locked or shut out there is out here within that minute. It sends a sign-in
// back to the host it started at: the subdomain or the app's live own
// domain.
func loginProxyObjects(app *cellv1.App, host, domain, authHost string) []client.Object {
	// No app label: the app's services select by it.
	pods := map[string]string{componentLabel: loginProxy}
	issuer := keycloak.Issuer("https://" + authHost)
	inside := "http://keycloak." + cell.SystemNamespace + ".svc.cluster.local:8080/realms/" + keycloak.Realm + "/protocol/openid-connect/"
	args := []string{
		"--provider=keycloak-oidc", "--client-id=" + proxyClient(app),
		"--whitelist-domain=" + host,
		"--oidc-issuer-url=" + issuer, "--skip-oidc-discovery", "--login-url=" + issuer + "/protocol/openid-connect/auth",
		"--redeem-url=" + inside + "token", "--oidc-jwks-url=" + inside + "certs",
		"--profile-url=" + inside + "userinfo", "--validate-url=" + inside + "userinfo",
		"--upstream=static://202", "--reverse-proxy", "--set-xauthrequest", "--skip-provider-button",
		// A browser takes a __Host- cookie only from the host itself: people's
		// own apps share a domain (E-500), and one could overwrite the others'.
		"--cookie-name=" + loginCookie,
		"--code-challenge-method=S256", "--cookie-refresh=1m", "--cookie-expire=24h",
		// People need no mail address: the username stands in for it.
		"--scope=openid profile", "--oidc-email-claim=preferred_username", "--insecure-oidc-allow-unverified-email", "--email-domain=*",
		fmt.Sprintf("--http-address=0.0.0.0:%d", loginPort),
	}
	if domain != "" {
		args = append(args, "--whitelist-domain="+domain)
	}
	if len(cell.OpensTo(&app.Spec)) > 0 || app.Spec.Owner != "" {
		args = append(args, "--allowed-role="+proxyClient(app)+":access")
	}
	callback := func(host string) networkingv1.IngressRule {
		return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
			Paths: []networkingv1.HTTPIngressPath{{Path: "/oauth2", PathType: ptr(networkingv1.PathTypePrefix), Backend: networkingv1.IngressBackend{
				Service: &networkingv1.IngressServiceBackend{Name: loginProxy, Port: networkingv1.ServiceBackendPort{Number: loginPort}},
			}}},
		}}}
	}
	callbacks := &networkingv1.Ingress{
		ObjectMeta: meta(app, loginProxy),
		Spec: networkingv1.IngressSpec{
			IngressClassName: ptr("traefik"),
			TLS:              []networkingv1.IngressTLS{{Hosts: []string{host}, SecretName: app.Name + "-tls"}},
			Rules:            []networkingv1.IngressRule{callback(host)},
		},
	}
	if domain != "" {
		callbacks.Spec.TLS = append(callbacks.Spec.TLS, networkingv1.IngressTLS{Hosts: []string{domain}, SecretName: domainCert(app, domain)})
		callbacks.Spec.Rules = append(callbacks.Spec.Rules, callback(domain))
	}
	if app.Spec.Reach() == cellv1.AppReachNetwork {
		// The sign-in's own paths answer only where the app does (E-528).
		callbacks.Annotations = map[string]string{routerMiddlewares: middlewares(app, insideMiddle)}
	}
	secret := func(env, key string) corev1.EnvVar {
		return corev1.EnvVar{Name: env, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: loginProxy}, Key: key}}}
	}
	port := intstr.FromInt32(loginPort)
	return []client.Object{
		&appsv1.Deployment{
			ObjectMeta: meta(app, loginProxy),
			Spec: appsv1.DeploymentSpec{
				Replicas:        ptr(int32(1)),
				MinReadySeconds: knownAfter,
				Selector:        &metav1.LabelSelector{MatchLabels: pods},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					// The login stays with the platform (E-240).
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false), NodeSelector: map[string]string{serverLabel: "true"}, Containers: []corev1.Container{{
						Name: "proxy", Image: LoginProxyImage, Args: args,
						Env:            []corev1.EnvVar{secret("OAUTH2_PROXY_CLIENT_SECRET", "client-secret"), secret("OAUTH2_PROXY_COOKIE_SECRET", "cookie-secret")},
						Ports:          []corev1.ContainerPort{{Name: "http", ContainerPort: loginPort}},
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/ping", Port: port}}},
						// Who may open the app is an argument, so sharing it restarts
						// this: keep serving while the ingress stops sending requests
						// to this pod, or a sign-in at that moment gets a 502.
						Lifecycle: &corev1.Lifecycle{PreStop: &corev1.LifecycleHandler{Sleep: &corev1.SleepAction{Seconds: 5}}},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("32Mi")},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
						},
						SecurityContext: &corev1.SecurityContext{
							RunAsUser: ptr(int64(65532)), RunAsNonRoot: ptr(true), ReadOnlyRootFilesystem: ptr(true),
							AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
						},
					}}},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: meta(app, loginProxy),
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "http", Port: loginPort, TargetPort: port}}},
		},
		middleware(app, authMiddle, map[string]any{"forwardAuth": map[string]any{
			"address":             fmt.Sprintf("http://%s.%s.svc.cluster.local:%d/", loginProxy, Namespace(app.Name), loginPort),
			"trustForwardHeader":  true,
			"authResponseHeaders": toAnySlice(proxyHeaders),
			// The cookie of a refreshed sign-in goes on to the browser, or the
			// proxy asks the identity at every request once the first is old.
			"addAuthCookiesToResponse": loginCookies(),
		}}),
		callbacks,
	}
}

// loginCookie holds a sign-in at the login proxy; one that is too long for a
// cookie goes into numbered ones.
const loginCookie = "__Host-login"

func loginCookies() []any {
	out := []any{loginCookie}
	for i := range 4 {
		out = append(out, fmt.Sprintf("%s_%d", loginCookie, i))
	}
	return out
}

// proxyHeaders name the person the login proxy let in (auth mode proxy).
// Apps may trust them; the MCP gateway sets the first and removes the rest.
var proxyHeaders = []string{cell.UserHeader, "X-Auth-Request-User", "X-Auth-Request-Email", "X-Auth-Request-Groups"}

// dropLoginHeaders takes the login's headers off a visitor's request, in each
// spelling an app may read as one: PHP, WSGI and CGI turn every dash of a
// name into an underscore, and PHP every dot too, so X_Auth.Request-User
// would name the person there beside the login's own (E-1074). Not all names
// with an underscore: some apps take their API key in one.
func dropLoginHeaders() map[string]any {
	drop := map[string]any{}
	for _, h := range proxyHeaders {
		for _, n := range spellings(h) {
			drop[n] = ""
		}
	}
	return map[string]any{"headers": map[string]any{"customRequestHeaders": drop}}
}

// spellings are header h and its names with a dot or an underscore for any
// of its dashes.
func spellings(h string) []string {
	out := []string{""}
	for i, part := range strings.Split(h, "-") {
		var next []string
		for _, o := range out {
			if i == 0 {
				next = append(next, part)
				continue
			}
			for _, sep := range []string{"-", "_", "."} {
				next = append(next, o+sep+part)
			}
		}
		out = next
	}
	return out
}

func toAnySlice(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func ptr[T any](v T) *T { return &v }

// publicPeers are the internet's addresses, IPv6 too where the cell has
// it (E-435), past the machines' sites.
func publicPeers(cellNet cellv1.Network) []networkingv1.NetworkPolicyPeer {
	public := []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{CIDR: "0.0.0.0/0",
		Except: cellv1.Private4()}}}
	if cellNet.IPv6 {
		public = append(public, networkingv1.NetworkPolicyPeer{IPBlock: &networkingv1.IPBlock{CIDR: cellv1.GlobalRange6.String(), Except: cellNet.Closed6()}})
	}
	return public
}
