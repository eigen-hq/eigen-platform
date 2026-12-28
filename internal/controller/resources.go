package controller

import (
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
	computerName   = cell.Computer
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
