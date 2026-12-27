package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The app's call server (E-448): one LiveKit per app that declares
// needs.sfu, in the app's namespace, made and removed with that need.
// LiveKit has no room space per key (any key of a server lists, joins and
// deletes every room) and one webhook per server, so a server shared by
// apps would let one app into another's calls. This file is the one place
// that knows LiveKit (guardrail 9): its configuration, its health check
// and its ports. The app speaks LiveKit's protocol to it, as it speaks
// Postgres's to its database.
const (
	sfuName       = "cell-sfu"
	sfuConfig     = "cell-sfu-config"
	sfuSignalPort = 7880
	// sfuFirstPort is where the media ports start: LiveKit's own TCP
	// port. An app's call server takes the lowest number free for both
	// TCP and UDP from here.
	sfuFirstPort = 7881
	sfuLastPort  = 7999
)

// SFUImage is LiveKit's image, set once at start from LIVEKIT_IMAGE
// (pinned by digest, E-76).
var SFUImage string

// sfuPods are the call server's pods; never the app's label, or the app's
// own Service would send its web traffic there.
var sfuPods = map[string]string{"app.kubernetes.io/name": sfuName}

// sfuSub is the subdomain browsers reach the app's call server at.
func sfuSub(app *cellv1.App) string { return "sfu-" + app.Name }

// portsOf are the app's ports on the cell's address: those it declares
// and its call server's.
func portsOf(app *cellv1.App) []cellv1.Port {
	return app.Ports(sfuName)
}

// pickSFUPort keeps the app's media port, or picks the lowest one free for
// TCP and UDP: no other app reserved it and the machine does not listen on
// it. A taken one shows as a blocked port.
func (r *AppReconciler) pickSFUPort(ctx context.Context, app *cellv1.App, cfg cell.Config) (int32, error) {
	var cms corev1.ConfigMapList
	if err := r.List(ctx, &cms, client.InNamespace(cell.SystemNamespace), client.HasLabels{portOfLabel}); err != nil {
		return 0, err
	}
	taken := map[string]bool{}
	for _, cm := range cms.Items {
		if cm.Labels[portOfLabel] != app.Name {
			taken[cm.Name] = true
		}
	}
	// Another app's server may have picked a port it has not opened yet.
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return 0, err
	}
	for _, a := range apps.Items {
		if st := a.Status.SFU; a.Name != app.Name && st != nil && st.TCPPort != 0 {
			taken[portReservation(cellv1.Port{Port: st.TCPPort, Protocol: corev1.ProtocolTCP})] = true
			taken[portReservation(cellv1.Port{Port: st.UDPPort, Protocol: corev1.ProtocolUDP})] = true
		}
	}
	if st := app.Status.SFU; st != nil && st.TCPPort != 0 &&
		!taken[portReservation(cellv1.Port{Port: st.TCPPort, Protocol: corev1.ProtocolTCP})] &&
		!taken[portReservation(cellv1.Port{Port: st.UDPPort, Protocol: corev1.ProtocolUDP})] {
		return st.TCPPort, nil
	}
	held, err := r.hostPorts(ctx, cfg)
	if err != nil {
		return 0, err
	}
	for n := int32(sfuFirstPort); n <= sfuLastPort; n++ {
		free := true
		for _, p := range []cellv1.Port{{Port: n, Protocol: corev1.ProtocolTCP}, {Port: n, Protocol: corev1.ProtocolUDP}} {
			st, h := held(p)
			free = free && !taken[portReservation(p)] && !cellv1.CellPort(string(p.Protocol), n) && (!h || st.State == cellv1.PortWaiting)
		}
		if free {
			return n, nil
		}
	}
	return 0, fmt.Errorf("no port from %d to %d is free for a call server on TCP and UDP", sfuFirstPort, sfuLastPort)
}

// ensureSFUKeys gives the app its call server's key and picks its media
// port. It returns what templates see as .sfu; the server itself starts
// once the app's web service is known (ensureSFU).
func (r *AppReconciler) ensureSFUKeys(ctx context.Context, app *cellv1.App, cfg cell.Config) (map[string]any, error) {
	if _, err := r.ensureSecret(ctx, Namespace(app.Name), sfuName, corev1.SecretTypeOpaque, map[string]string{
		"apiKey": "API" + randomHex(6), "apiSecret": token(),
	}); err != nil {
		return nil, err
	}
	port, err := r.pickSFUPort(ctx, app, cfg)
	if err != nil {
		return nil, err
	}
	url := "wss://" + cfg.Host(sfuSub(app))
	if app.Status.SFU == nil || app.Status.SFU.URL != url || app.Status.SFU.TCPPort != port {
		app.Status.SFU = &cellv1.SFUStatus{URL: url, TCPPort: port, UDPPort: port}
	}
	return map[string]any{
		"url": url, "apiUrl": fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", sfuName, Namespace(app.Name), sfuSignalPort),
		"secretName": sfuName, "tcpPort": fmt.Sprint(port), "udpPort": fmt.Sprint(port),
	}, nil
}

// sfuReach says how far callers get to the media ports, in the admin's
// words: the cell's address decides it, no outside check (E-448). host names
// whoever opens the ports at its own firewall (E-720), empty for nobody.
func sfuReach(cfg cell.Config, port int32, host string) (reach, msg string) {
	ports := fmt.Sprintf("TCP %d and UDP %d", port, port)
	switch {
	case cfg.Address == "":
		return cellv1.ReachCell, "The cell has no address outside itself, so no caller reaches its call server. Calls of a few people still connect browser to browser."
	case !cfg.Public():
		return cellv1.ReachNetwork, fmt.Sprintf("The cell's address %s is inside a private network: people there and on the cell's network for devices join calls, nobody from the internet. To let everyone in, forward %s from a public address to %s.", cfg.PublicAddress, ports, cfg.Address)
	case cfg.PublicAddress != cfg.Address:
		return cellv1.ReachRouter, fmt.Sprintf("A router forwards %s to the cell at %s. Forward %s to %s too, or callers from the internet do not get through.", cfg.PublicAddress, cfg.Address, ports, cfg.Address)
	}
	if host != "" {
		return cellv1.ReachInternet, fmt.Sprintf("Callers reach the call server at %s. %s lets %s through its firewall by itself.", cfg.PublicAddress, host, ports)
	}
	return cellv1.ReachInternet, fmt.Sprintf("Callers reach the call server at %s. If your provider runs a firewall in front of the machine, open %s there too.", cfg.PublicAddress, ports)
}

// ensureSFU runs the app's call server until it answers: its config with
// the app's key, the cell's TURN server and the app's webhook, signaling
// at wss://sfu-<app>.<domain>. turnSecret is the app's TURN secret, empty
// on a cell without a TURN server. wait says why calls do not work yet.
func (r *AppReconciler) ensureSFU(ctx context.Context, app *cellv1.App, cfg cell.Config, data map[string]any, turnSecret []byte) (string, error) {
	st := app.Status.SFU
	key, err := r.ensureSecret(ctx, Namespace(app.Name), sfuName, corev1.SecretTypeOpaque, nil)
	if err != nil {
		return "", err
	}
	st.Webhook = ""
	if p := app.Spec.Needs.SFU.WebhookPath; p != "" {
		if st.Webhook, err = serviceURL(app, data, p); err != nil {
			return "", err
		}
	}
	conf, err := sfuConfigOf(cfg, st, string(key["apiKey"]), string(key["apiSecret"]), turnSecret)
	if err != nil {
		return "", err
	}
	var cur appsv1.Deployment
	err = r.Get(ctx, client.ObjectKey{Namespace: Namespace(app.Name), Name: sfuName}, &cur)
	if client.IgnoreNotFound(err) != nil {
		return "", err
	}
	image, healthy, failed := blockImage(ctx, &cur, err == nil, SFUImage, "call server of "+app.Name)
	host := cfg.Host(sfuSub(app))
	objs := []client.Object{
		&corev1.Secret{ObjectMeta: meta(app, sfuConfig), Type: corev1.SecretTypeOpaque, Data: map[string][]byte{"config.yaml": conf}},
		sfuDeployment(app, image, healthy, failed, conf),
		&corev1.Service{ObjectMeta: meta(app, sfuName), Spec: corev1.ServiceSpec{Selector: sfuPods,
			Ports: []corev1.ServicePort{{Name: "signal", Port: sfuSignalPort, TargetPort: intstr.FromInt32(sfuSignalPort)}}}},
		sfuIngress(app, host),
		certificate(app, sfuName+"-tls", []string{host}),
	}
	if !cfg.Wildcard {
		if err := ensureACMEAccount(ctx, r.Client, cfg, host); err != nil {
			return "", err
		}
	} else {
		objs = objs[:len(objs)-1]
		objs[len(objs)-1].(*networkingv1.Ingress).Spec.TLS[0].SecretName = ""
		if err := r.deleteOwn(ctx, obj(gvkCertificate, Namespace(app.Name), sfuName+"-tls")); err != nil {
			return "", err
		}
	}
	if err := r.takeCertificates(ctx, objs...); err != nil {
		return "", err
	}
	applied, err := r.apply(ctx, objs...)
	if err != nil {
		return "", err
	}
	var d appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(applied, "Deployment").Object, &d); err != nil {
		return "", err
	}
	st.Image, st.Ready, st.Address = image, rolledOut(&d), cfg.PublicAddress
	var hosting corev1.ConfigMap
	if err := r.Get(ctx, system(cell.HostingProfile), &hosting); client.IgnoreNotFound(err) != nil {
		return "", err
	}
	// A profile that cannot be read says so on Organization, not here.
	h, _ := cell.ReadHosting(hosting.Data)
	opens := ""
	if h.BookingURL != "" {
		opens = h.PlanName // it opens the ports of apps (E-720)
	}
	st.Reach, st.Message = sfuReach(cfg, st.TCPPort, opens)
	if !st.Ready {
		return cell.PartCalls.Waits("starting"), nil
	}
	if c := findKind(applied, "Certificate"); c != nil {
		if ok, msg, err := r.issued(ctx, app, c); err != nil || !ok {
			return cell.PartCallCertificate.Waits(msg), err
		}
	}
	return "", nil
}

// dropSFU removes the app's call server once it no longer declares one;
// its ports close with the app's others.
func (r *AppReconciler) dropSFU(ctx context.Context, app *cellv1.App) error {
	app.Status.SFU = nil
	ns := Namespace(app.Name)
	for _, o := range []client.Object{
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		obj(gvkCertificate, ns, sfuName+"-tls"),
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuName}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: sfuConfig}},
	} {
		if err := r.deleteOwn(ctx, o); err != nil {
			return err
		}
	}
	// The key, made once by ensureSecret, which marks it with the app.
	var key corev1.Secret
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: sfuName}, &key); err != nil || key.Labels[cellv1.LabelApp] != app.Name {
		return client.IgnoreNotFound(err)
	}
	return client.IgnoreNotFound(r.Delete(ctx, &key))
}

// sfuConfigOf is LiveKit's configuration for the app's server: one key,
// its media ports announced at the cell's public address, the cell's TURN
// server instead of LiveKit's own, and the app's webhook.
func sfuConfigOf(cfg cell.Config, st *cellv1.SFUStatus, apiKey, apiSecret string, turnSecret []byte) ([]byte, error) {
	rtc := map[string]any{"tcp_port": st.TCPPort, "udp_port": st.UDPPort, "use_external_ip": false,
		// node_ip replaces the pod's IPv4 address only: LiveKit would offer
		// callers the pod's IPv6 address first, which only the cell reaches.
		"ips": map[string]any{"excludes": []string{"::/0"}}}
	if cfg.PublicAddress != "" {
		rtc["node_ip"] = cfg.PublicAddress
	}
	if len(turnSecret) > 0 {
		// LiveKit hands each participant time-limited credentials made
		// with the app's secret (coturn's use-auth-secret, E-257).
		rtc["turn_servers"] = []map[string]any{
			{"host": cfg.Host("turn"), "port": 443, "protocol": "tls", "secret": string(turnSecret)},
			{"host": cfg.PublicAddress, "port": cell.TurnPort, "protocol": "udp", "secret": string(turnSecret)},
		}
	}
	c := map[string]any{
		"port":    sfuSignalPort,
		"keys":    map[string]string{apiKey: apiSecret},
		"rtc":     rtc,
		"turn":    map[string]any{"enabled": false},
		"logging": map[string]any{"level": "info"},
	}
	if st.Webhook != "" {
		c["webhook"] = map[string]any{"api_key": apiKey, "urls": []string{st.Webhook}}
	}
	return yaml.Marshal(c)
}

// sfuDeployment is the app's LiveKit. Its config comes in by environment
// (LIVEKIT_CONFIG): a mounted key file would be readable by the pod's
// group, which LiveKit refuses. A new config restarts it.
func sfuDeployment(app *cellv1.App, image, healthy, failed string, conf []byte) *appsv1.Deployment {
	ann := map[string]string{}
	if healthy != "" {
		ann[annHealthyImage] = healthy
	}
	if failed != "" {
		ann[annFailedImage] = failed
	}
	sum := sha256.Sum256(conf)
	m := meta(app, sfuName)
	m.Annotations = ann
	return &appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: m,
		Spec: appsv1.DeploymentSpec{
			Replicas: ptr(int32(1)),
			Selector: &metav1.LabelSelector{MatchLabels: sfuPods},
			// Rooms live in one process: never two servers at once.
			Strategy:                appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
			ProgressDeadlineSeconds: ptr(int32(300)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: sfuPods, Annotations: map[string]string{
					cellv1.GroupVersion.Group + "/config": hex.EncodeToString(sum[:8])}},
				Spec: corev1.PodSpec{
					EnableServiceLinks:           ptr(false),
					AutomountServiceAccountToken: ptr(false),
					Affinity:                     placement(app),
					SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(65534)), RunAsGroup: ptr(int64(65534)),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					Containers: []corev1.Container{{
						Name:  "livekit",
						Image: image,
						Env: []corev1.EnvVar{{Name: "LIVEKIT_CONFIG", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
							LocalObjectReference: corev1.LocalObjectReference{Name: sfuConfig}, Key: "config.yaml"}}}},
						Ports: []corev1.ContainerPort{{Name: "signal", ContainerPort: sfuSignalPort},
							{Name: "media-tcp", ContainerPort: app.Status.SFU.TCPPort},
							{Name: "media-udp", ContainerPort: app.Status.SFU.UDPPort, Protocol: corev1.ProtocolUDP}},
						// 200 once its node stats are current.
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
							Path: "/", Port: intstr.FromInt32(sfuSignalPort)}}, PeriodSeconds: 5},
						LivenessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
							Path: "/", Port: intstr.FromInt32(sfuSignalPort)}}, PeriodSeconds: 10, FailureThreshold: 6},
						// ponytail: sized for a call of about 20 people on a
						// small machine, not measured on a cell (E-448).
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m"), corev1.ResourceMemory: resource.MustParse("64Mi")},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")},
						},
						SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
							Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
					}},
				},
			},
		},
	}
}

// sfuIngress routes the call server's signaling (WebSocket and its HTTP
// API) at its own host, past the app's login: LiveKit checks the token.
func sfuIngress(app *cellv1.App, host string) *networkingv1.Ingress {
	prefix := networkingv1.PathTypePrefix
	return &networkingv1.Ingress{
		ObjectMeta: meta(app, sfuName),
		Spec: networkingv1.IngressSpec{
			IngressClassName: ptr("traefik"),
			TLS:              []networkingv1.IngressTLS{{Hosts: []string{host}, SecretName: sfuName + "-tls"}},
			Rules: []networkingv1.IngressRule{{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
				Paths: []networkingv1.HTTPIngressPath{{Path: "/", PathType: &prefix, Backend: networkingv1.IngressBackend{
					Service: &networkingv1.IngressServiceBackend{Name: sfuName, Port: networkingv1.ServiceBackendPort{Number: sfuSignalPort}}}}},
			}}}},
		},
	}
}

// blockImage picks the image a building block runs: the pinned one, or
// the last one that ran while the pinned one's rollout failed, which is
// not tried again until another is pinned (E-300). cur is the block's
// Deployment as it stands, when exists.
func blockImage(ctx context.Context, cur *appsv1.Deployment, exists bool, pinned, what string) (want, healthy, failed string) {
	healthy, failed = cur.Annotations[annHealthyImage], cur.Annotations[annFailedImage]
	running := ""
	if exists && len(cur.Spec.Template.Spec.Containers) > 0 {
		running = cur.Spec.Template.Spec.Containers[0].Image
	}
	if exists && rolledOut(cur) {
		healthy = running
	}
	if exists && running != healthy && progressFailed(cur) {
		failed = running
		ctrl.LoggerFrom(ctx).Info(what+": the rollout failed, back to the last image that ran", "failed", running, "back to", healthy)
	}
	want = pinned
	if want == failed && healthy != "" {
		want = healthy
	}
	return want, healthy, failed
}
