package controller

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Who an app may talk to, and who may talk to it.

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
				Ports: []networkingv1.NetworkPolicyPort{{Port: ptr(intstr.FromString("http"))}, {Port: ptr(intstr.FromString("media"))}}})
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
			// label. Left out are the database's: its operator's instance
			// manager talks to the Kubernetes API, and the app's own user is
			// no superuser, so it cannot make Postgres connect out. And the
			// computer, which reaches less (computerEgress).
			PodSelector: metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
				{Key: "cnpg.io/cluster", Operator: metav1.LabelSelectorOpDoesNotExist},
				{Key: componentLabel, Operator: metav1.LabelSelectorOpNotIn, Values: []string{computerName}}}},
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
		if ns == "kube-system" && app.Unaddressed() {
			continue // the ingress has no way to it (E-1629)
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
