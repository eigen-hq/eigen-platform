package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app with needs.sfu gets a LiveKit of its own: a key only its server
// takes, the cell's TURN server, its events at its webhook, signaling at
// sfu-<app>, and a media port for TCP and UDP that no other app holds.
// Dropping the need removes the server and frees its ports (E-448).
func TestAppSFU(t *testing.T) {
	ctx := context.Background()
	SFUImage = "livekit:test"
	set := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.TurnSecret}}
	if err := k8s.Create(ctx, set); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, set) })
	start := func(name string) *cellv1.App {
		spec := plainSpec(name)
		spec.Needs.SFU = &cellv1.SFU{WebhookPath: "/hooks/livekit"}
		spec.Source.Image.Env = []corev1.EnvVar{{Name: "LIVEKIT_URL", Value: "{{ .sfu.url }}"}, {Name: "LIVEKIT_API", Value: "{{ .sfu.apiUrl }}"}}
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}
		if err := k8s.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = k8s.Delete(ctx, a) })
		return a
	}
	up := func(name string) {
		d := kubelet(t, "app-"+name, name)
		env := fmt.Sprint(d.Spec.Template.Spec.Containers[0].Env)
		if !strings.Contains(env, "wss://sfu-"+name+".cell.localhost") || !strings.Contains(env, "http://cell-sfu.app-"+name+".svc.cluster.local:7880") {
			t.Errorf("env %s", env)
		}
		// Plays the kubelet until the server answers: its config changes
		// once the app's TURN secret is there.
		eventually(t, func() error {
			var d appsv1.Deployment
			if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-" + name, Name: sfuName}, &d); err != nil {
				return err
			}
			if d.Status.ObservedGeneration != d.Generation {
				d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
				if err := k8s.Status().Update(ctx, &d); err != nil {
					return err
				}
			}
			if cert, err := get(ctx, gvkCertificate, "app-"+name, sfuName+"-tls"); err != nil {
				return err
			} else if ok, _, _ := readyCondition(cert); !ok {
				setReady(t, cert)
			}
			var a cellv1.App
			if err := k8s.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil {
				return err
			}
			if a.Status.SFU == nil || !a.Status.SFU.Ready {
				return fmt.Errorf("call server %+v", a.Status.SFU)
			}
			return nil
		})
		issued(t, name, name+".cell.localhost")
	}
	personal := plainSpec("mine")
	personal.Owner, personal.Needs.SFU = "ada", &cellv1.SFU{}
	if err := k8s.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "mine"}, Spec: personal}, client.DryRunAll); !apierrors.IsInvalid(err) || !strings.Contains(err.Error(), "has no call server") {
		t.Errorf("a personal app got a call server: %v", err)
	}
	// Two apps pick their ports before either opens one: they never share.
	calls, _ := start("calls"), start("meet")
	up("calls")
	up("meet")

	var key, conf corev1.Secret
	eventually(t, func() error {
		return k8s.Get(ctx, client.ObjectKey{Namespace: "app-calls", Name: sfuConfig}, &conf)
	})
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-calls", Name: sfuName}, &key); err != nil {
		t.Fatal(err)
	}
	var c struct {
		Keys map[string]string
		RTC  struct {
			TCPPort     int32            `json:"tcp_port"`
			UDPPort     int32            `json:"udp_port"`
			NodeIP      string           `json:"node_ip"`
			TurnServers []map[string]any `json:"turn_servers"`
		}
		Webhook struct {
			APIKey string `json:"api_key"`
			URLs   []string
		}
	}
	if err := yaml.Unmarshal(conf.Data["config.yaml"], &c); err != nil {
		t.Fatal(err)
	}
	apiKey := string(key.Data["apiKey"])
	if len(c.Keys) != 1 || c.Keys[apiKey] != string(key.Data["apiSecret"]) || len(key.Data["apiSecret"]) < 32 {
		t.Errorf("keys %v, secret %v", c.Keys, key.Data)
	}
	if c.RTC.TCPPort != c.RTC.UDPPort || c.RTC.TCPPort < sfuFirstPort || c.RTC.NodeIP != "192.0.2.10" || len(c.RTC.TurnServers) != 2 {
		t.Errorf("rtc %+v", c.RTC)
	}
	if c.Webhook.APIKey != apiKey || len(c.Webhook.URLs) != 1 || c.Webhook.URLs[0] != "http://calls.app-calls.svc.cluster.local:80/hooks/livekit" {
		t.Errorf("webhook %+v", c.Webhook)
	}
	var ing networkingv1.Ingress
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-calls", Name: sfuName}, &ing); err != nil || ing.Spec.Rules[0].Host != "sfu-calls.cell.localhost" {
		t.Errorf("signaling route %v %+v", err, ing.Spec.Rules)
	}

	// Its media ports open on the cell's address, held for it; a router
	// forwards the cell's public address, so the app says to forward them.
	opened := func(app string, port int32) {
		t.Helper()
		eventually(t, func() error {
			for _, proto := range []string{"tcp", "udp"} {
				var cm corev1.ConfigMap
				if err := k8s.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: fmt.Sprintf("port-%s-%d", proto, port)}, &cm); err != nil {
					return err
				}
				if cm.Labels[portOfLabel] != app {
					return fmt.Errorf("port %s/%d held by %q", proto, port, cm.Labels[portOfLabel])
				}
				var svc corev1.Service
				if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-" + app, Name: "port-sfu-" + proto}, &svc); err != nil {
					return err
				}
				if svc.Spec.Selector["app.kubernetes.io/name"] != sfuName || svc.Spec.ExternalIPs[0] != "10.0.0.5" {
					return fmt.Errorf("media service %+v", svc.Spec)
				}
			}
			return nil
		})
	}
	port := func(name string) int32 {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil || a.Status.SFU == nil {
			t.Fatalf("%s: %v %+v", name, err, a.Status.SFU)
		}
		return a.Status.SFU.TCPPort
	}
	if p, q := port("calls"), port("meet"); p == q || min(p, q) != sfuFirstPort || max(p, q) != sfuFirstPort+1 {
		t.Errorf("ports %d and %d", p, q)
	}
	opened("calls", port("calls"))
	opened("meet", port("meet"))
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(calls), &a); err != nil {
			return err
		}
		if st := a.Status.SFU; st == nil || !st.Ready || st.Reach != cellv1.ReachRouter || !strings.Contains(st.Message, fmt.Sprintf("TCP %d and UDP %d", st.TCPPort, st.UDPPort)) {
			return fmt.Errorf("status %+v", st)
		}
		return nil
	})

	// A company app's removal keeps its namespace and data; its call
	// server and route go with it all the same.
	var meet cellv1.App
	if err := k8s.Get(ctx, client.ObjectKey{Name: "meet"}, &meet); err != nil {
		t.Fatal(err)
	}
	if err := k8s.Delete(ctx, &meet); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		for _, o := range []client.Object{&appsv1.Deployment{}, &networkingv1.Ingress{}, &corev1.Service{}, &corev1.Secret{}} {
			if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-meet", Name: sfuName}, o); !apierrors.IsNotFound(err) {
				return fmt.Errorf("%T of a removed app still there: %v", o, err)
			}
		}
		return nil
	})

	// No longer needed: the server goes, its ports close.
	callsPort := port("calls")
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(calls), calls); err != nil {
			return err
		}
		calls.Spec.Needs.SFU = nil
		calls.Spec.Source.Image.Env = nil
		return k8s.Update(ctx, calls)
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		for _, o := range []client.Object{&appsv1.Deployment{}, &networkingv1.Ingress{}, &corev1.Secret{}} {
			if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-calls", Name: sfuName}, o); !apierrors.IsNotFound(err) {
				return fmt.Errorf("%T still there: %v", o, err)
			}
		}
		var cm corev1.ConfigMap
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: fmt.Sprintf("port-udp-%d", callsPort)}, &cm); !apierrors.IsNotFound(err) {
			return fmt.Errorf("media port still held: %v", err)
		}
		return nil
	})
}

// The reach follows the cell's address, and says what to forward or open.
func TestSFUReach(t *testing.T) {
	for _, c := range []struct {
		cfg   cell.Config
		reach string
		says  string
		host  string
	}{
		{cell.Config{}, cellv1.ReachCell, "no address outside", ""},
		{cell.Config{Address: "10.0.0.5", PublicAddress: "10.0.0.5"}, cellv1.ReachNetwork, "forward TCP 7881 and UDP 7881 from a public address to 10.0.0.5", "Example Hosting"},
		{cell.Config{Address: "10.0.0.5", PublicAddress: "203.0.114.7"}, cellv1.ReachRouter, "Forward TCP 7881 and UDP 7881 to 10.0.0.5", ""},
		{cell.Config{Address: "203.0.114.7", PublicAddress: "203.0.114.7"}, cellv1.ReachInternet, "open TCP 7881 and UDP 7881", ""},
		{cell.Config{Address: "203.0.114.7", PublicAddress: "203.0.114.7"}, cellv1.ReachInternet, "Example Hosting lets TCP 7881 and UDP 7881 through", "Example Hosting"},
	} {
		reach, msg := sfuReach(c.cfg, 7881, c.host)
		if reach != c.reach || !strings.Contains(msg, c.says) {
			t.Errorf("%+v: %s %q", c.cfg, reach, msg)
		}
	}
}

// A cell without a TURN server and an app without a webhook get neither in
// the server's config; LiveKit's own TURN stays off.
func TestSFUConfigBare(t *testing.T) {
	out, err := sfuConfigOf(cell.Config{Domain: "cell.localhost"}, &cellv1.SFUStatus{TCPPort: 7881, UDPPort: 7881}, "k", "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := yaml.Unmarshal(out, &c); err != nil {
		t.Fatal(err)
	}
	rtc := c["rtc"].(map[string]any)
	if _, ok := c["webhook"]; ok || rtc["turn_servers"] != nil || rtc["node_ip"] != nil || c["turn"].(map[string]any)["enabled"] != false {
		t.Errorf("config %s", out)
	}
	// Callers never get the pod's own IPv6 address, which only the cell reaches.
	if !strings.Contains(string(out), "excludes:\n    - ::/0\n") {
		t.Errorf("the pod's IPv6 address is announced: %s", out)
	}
}

func TestAddsSFU(t *testing.T) {
	with := cellv1.AppSpec{Needs: cellv1.Needs{SFU: &cellv1.SFU{}}}
	if !cellv1.AddsSFU(&cellv1.AppSpec{}, &with) || cellv1.AddsSFU(&with, &with) || cellv1.AddsSFU(&with, &cellv1.AppSpec{}) {
		t.Error("AddsSFU")
	}
}
