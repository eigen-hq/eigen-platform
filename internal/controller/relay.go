package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The relay of an app whose rules let it out to servers by name (E-547):
// one pod in the app's namespace, only while such a rule holds. Its DNS
// answers the app's lookups of those names with the relay itself and the
// rest with the cluster's; its TLS pass-through reads the name the app's
// TLS asks for and connects only to the names the rules let out, without
// opening the connection. The app's pods ask the relay's DNS.

const (
	relay = "cell-relay"
	// relayDNSPort and relayBase are the relay's own ports: DNS, and the
	// first of its pass-through ports, one per port the rules name.
	relayDNSPort = 5353
	relayBase    = 20000
)

var (
	// RelayImage is the TLS pass-through's image (RELAY_IMAGE): nginx.
	RelayImage string
	// RelayDNSImage is the relay's DNS (RELAY_DNS_IMAGE): CoreDNS.
	RelayDNSImage string
)

// relayed tells whether the app gets a relay: its rules name servers, and
// it may reach outside the cell (a copy and a cut-off app may not).
func relayed(app *cellv1.App) bool {
	return len(app.Spec.OutNames()) > 0 && !app.CutOff() && !app.Hidden() && app.Spec.CopyOf == nil
}

// dropRelay removes the app's relay.
func (r *AppReconciler) dropRelay(ctx context.Context, app *cellv1.App) error {
	for _, o := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}, &corev1.ConfigMap{}, &networkingv1.NetworkPolicy{}} {
		o.SetNamespace(Namespace(app.Name))
		o.SetName(relay)
		if err := r.deleteOwn(ctx, o); err != nil {
			return err
		}
	}
	return nil
}

// ensureRelay runs the app's relay while it is relayed and says the DNS
// its pods then ask; nil otherwise. A relay no rule needs any more stays
// until the pods stopped asking it (install drops it then), one the app may
// no longer use goes at once.
func (r *AppReconciler) ensureRelay(ctx context.Context, app *cellv1.App, cellNet cellv1.Network) (*corev1.PodDNSConfig, error) {
	if !relayed(app) {
		if len(app.Spec.OutNames()) > 0 {
			return nil, r.dropRelay(ctx, app)
		}
		return nil, nil
	}
	names := app.Spec.OutNames()
	// The operator lists services everywhere (the mesh), it reads none
	// outside the apps.
	var sys corev1.ServiceList
	if err := r.List(ctx, &sys, client.InNamespace("kube-system"), client.MatchingFields{"metadata.name": "kube-dns"}); err != nil {
		return nil, fmt.Errorf("the cluster's DNS: %w", err)
	}
	if len(sys.Items) == 0 || sys.Items[0].Spec.ClusterIP == "" {
		return nil, fmt.Errorf("the cluster's DNS has no service kube-system/kube-dns")
	}
	kubeDNS := sys.Items[0]
	ports := cellv1.RelayPorts(names)
	svc := relayService(app, ports)
	if _, err := r.apply(ctx, svc); err != nil {
		return nil, err
	}
	var got corev1.Service
	if err := r.Get(ctx, client.ObjectKey{Namespace: svc.Namespace, Name: relay}, &got); err != nil {
		return nil, err
	}
	if got.Spec.ClusterIP == "" || got.Spec.ClusterIP == corev1.ClusterIPNone {
		return nil, fmt.Errorf("the relay's service has no address yet")
	}
	if _, err := r.apply(ctx, relayObjects(app, names, got.Spec.ClusterIP, kubeDNS.Spec.ClusterIP, cellNet)...); err != nil {
		return nil, err
	}
	ns := Namespace(app.Name)
	return &corev1.PodDNSConfig{
		Nameservers: []string{got.Spec.ClusterIP},
		Searches:    []string{ns + ".svc.cluster.local", "svc.cluster.local", "cluster.local"},
		Options:     []corev1.PodDNSConfigOption{{Name: "ndots", Value: ptr("5")}},
	}, nil
}

func relayLabels() map[string]string { return map[string]string{componentLabel: relay} }

func relayService(app *cellv1.App, ports []int32) *corev1.Service {
	sp := []corev1.ServicePort{
		{Name: "dns", Port: 53, Protocol: corev1.ProtocolUDP, TargetPort: intstr.FromInt32(relayDNSPort)},
		{Name: "dns-tcp", Port: 53, Protocol: corev1.ProtocolTCP, TargetPort: intstr.FromInt32(relayDNSPort)},
	}
	for i, p := range ports {
		sp = append(sp, corev1.ServicePort{Name: fmt.Sprintf("tls-%d", p), Port: p, Protocol: corev1.ProtocolTCP, TargetPort: intstr.FromInt32(relayBase + int32(i))})
	}
	return &corev1.Service{
		TypeMeta:   metav1.TypeMeta{APIVersion: "v1", Kind: "Service"},
		ObjectMeta: meta(app, relay),
		Spec:       corev1.ServiceSpec{Selector: relayLabels(), Ports: sp},
	}
}

// relayObjects are the relay's settings, its pod and its network rule:
// it reaches the cluster's DNS and the internet on the rules' ports,
// nothing of the cell.
func relayObjects(app *cellv1.App, names []cellv1.NamePort, self, kubeDNS string, cellNet cellv1.Network) []client.Object {
	ports := cellv1.RelayPorts(names)
	var np []networkingv1.NetworkPolicyPort
	for _, p := range ports {
		np = append(np, networkingv1.NetworkPolicyPort{Protocol: ptr(corev1.ProtocolTCP), Port: ptr(intstr.FromInt32(p))})
	}
	sec := func(uid int64) *corev1.SecurityContext {
		return &corev1.SecurityContext{
			RunAsUser: ptr(uid), RunAsNonRoot: ptr(true), ReadOnlyRootFilesystem: ptr(true),
			AllowPrivilegeEscalation: ptr(false), Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		}
	}
	// CoreDNS's binary carries the capability to bind low ports, and the
	// kernel refuses to start it without that capability in reach, as
	// Kubernetes' own CoreDNS keeps it.
	dnsSec := sec(65532)
	dnsSec.Capabilities.Add = []corev1.Capability{"NET_BIND_SERVICE"}
	res := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("5m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("64Mi")},
	}
	conf := map[string]string{"Corefile": relayCorefile(names, self, kubeDNS), "nginx.conf": relayNginx(names, kubeDNS)}
	mount := []corev1.VolumeMount{{Name: "conf", MountPath: "/etc/relay", ReadOnly: true}}
	return []client.Object{
		&corev1.ConfigMap{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"}, ObjectMeta: meta(app, relay), Data: conf},
		&appsv1.Deployment{
			TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
			ObjectMeta: meta(app, relay),
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: relayLabels()},
				Template: corev1.PodTemplateSpec{
					// A new list of names restarts it.
					ObjectMeta: metav1.ObjectMeta{Labels: relayLabels(), Annotations: map[string]string{"cell.internal/relay": relayHash(conf)}},
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false),
						Containers: []corev1.Container{
							{Name: "dns", Image: RelayDNSImage, Args: []string{"-conf", "/etc/relay/Corefile"},
								Ports:          []corev1.ContainerPort{{Name: "dns", ContainerPort: relayDNSPort, Protocol: corev1.ProtocolUDP}, {Name: "dns-tcp", ContainerPort: relayDNSPort}},
								ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(relayDNSPort)}}},
								VolumeMounts:   mount, Resources: res, SecurityContext: dnsSec},
							{Name: "tls", Image: RelayImage, Command: []string{"nginx", "-c", "/etc/relay/nginx.conf", "-g", "daemon off;"},
								ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromInt32(relayBase)}}},
								VolumeMounts:   append(mount, corev1.VolumeMount{Name: "tmp", MountPath: "/tmp"}), Resources: res, SecurityContext: sec(101)},
						},
						Volumes: []corev1.Volume{
							{Name: "conf", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: relay}}}},
							{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
						},
					},
				},
			},
		},
		&networkingv1.NetworkPolicy{
			TypeMeta:   metav1.TypeMeta{APIVersion: "networking.k8s.io/v1", Kind: "NetworkPolicy"},
			ObjectMeta: meta(app, relay),
			Spec: networkingv1.NetworkPolicySpec{
				PodSelector: metav1.LabelSelector{MatchLabels: relayLabels()},
				PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeEgress},
				Egress: []networkingv1.NetworkPolicyEgressRule{
					dnsEgress(networkingv1.NetworkPolicyPeer{
						NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{corev1.LabelMetadataName: "kube-system"}},
						PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{"k8s-app": "kube-dns"}},
					}, 53),
					{To: publicPeers(cellNet), Ports: np},
				},
			},
		},
	}
}

// relayCorefile answers the names with the relay, empty for IPv6 so the
// app asks for IPv4, and the rest from the cluster's DNS.
func relayCorefile(names []cellv1.NamePort, self, kubeDNS string) string {
	re := "^(" + nameRegex(names) + ")\\.$"
	return fmt.Sprintf(`.:%d {
    errors
    template IN A {
        match "%s"
        answer "{{ .Name }} 30 IN A %s"
        fallthrough
    }
    template IN AAAA {
        match "%s"
        rcode NOERROR
        fallthrough
    }
    forward . %s
    cache 30
}
`, relayDNSPort, re, self, re, kubeDNS)
}

func nameRegex(names []cellv1.NamePort) string {
	var alts []string
	for _, n := range names {
		if rest, ok := strings.CutPrefix(n.Name, "*."); ok {
			alts = append(alts, ".+\\."+regexp.QuoteMeta(rest))
		} else {
			alts = append(alts, regexp.QuoteMeta(n.Name))
		}
	}
	return strings.Join(alts, "|")
}

// relayNginx passes TLS on to the name it asks for, on each port, when a
// rule lets that name out there; anything else it closes.
func relayNginx(names []cellv1.NamePort, kubeDNS string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `worker_processes 1;
pid /tmp/nginx.pid;
error_log stderr warn;
events { worker_connections 1024; }
stream {
    resolver %s valid=30s ipv6=off;
    log_format relay '$remote_addr $ssl_preread_server_name $server_port $status $bytes_sent $bytes_received $session_time';
    access_log /dev/stdout relay;
`, kubeDNS)
	for i, p := range cellv1.RelayPorts(names) {
		fmt.Fprintf(&b, "    map $ssl_preread_server_name $to_%d {\n        hostnames;\n", p)
		for _, n := range names {
			if slices.Contains(n.Ports, p) {
				fmt.Fprintf(&b, "        %s $ssl_preread_server_name:%d;\n", n.Name, p)
			}
		}
		fmt.Fprintf(&b, "        default \"\";\n    }\n    server {\n        listen %d;\n        ssl_preread on;\n        proxy_pass $to_%d;\n    }\n", relayBase+i, p)
	}
	b.WriteString("}\n")
	return b.String()
}

func relayHash(conf map[string]string) string {
	h := sha256.Sum256([]byte(conf["Corefile"] + "\x00" + conf["nginx.conf"]))
	return hex.EncodeToString(h[:8])
}

// withRelayDNS points the pods of objs at the relay's DNS.
func withRelayDNS(objs []client.Object, dns *corev1.PodDNSConfig) {
	if dns == nil {
		return
	}
	for _, o := range objs {
		var spec *corev1.PodSpec
		switch w := o.(type) {
		case *appsv1.Deployment:
			spec = &w.Spec.Template.Spec
		case *appsv1.StatefulSet:
			spec = &w.Spec.Template.Spec
		}
		if spec != nil {
			spec.DNSPolicy, spec.DNSConfig = corev1.DNSNone, dns
		}
	}
}
