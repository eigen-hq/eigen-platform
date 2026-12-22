package api

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A port of an app opens at the host's firewall without anybody (E-720), and
// is not called open before it is.
func TestPortsAtTheHost(t *testing.T) {
	ctx := context.Background()
	f := newFakeHost(t)
	game := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "game"}, Spec: cellv1.AppSpec{Title: "Game", Version: "1.0.0"}}
	game.Spec.Access.Ports = []cellv1.Port{{Name: "play", Port: 25565, Protocol: corev1.ProtocolTCP}, {Name: "voice", Port: 5060, Protocol: corev1.ProtocolUDP}, {Name: "taken", Port: 111, Protocol: corev1.ProtocolTCP}}
	open := []cellv1.PortStatus{{Name: "play", State: cellv1.PortOpen, Address: "203.0.113.1"}, {Name: "voice", State: cellv1.PortWaiting}, {Name: "taken", State: cellv1.PortBlocked}, {Name: "gone", State: cellv1.PortOpen}}
	game.Status.Ports = open
	h := newHarness(t, game, config(cell.BookingsConfig, nil),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": f.URL + "/account", "bookingURL": f.URL + "/cell"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, Data: map[string][]byte{cell.HostingToken: []byte("the-cells-own-token")}})
	now := time.Now()
	h.server.Now = func() time.Time { return now }
	var last bookingRounds
	pass := func(after time.Duration, want ...string) {
		t.Helper()
		now, f.ports = now.Add(after), nil
		if err := h.server.keepBookings(ctx, &last); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.ports, want) {
			t.Fatalf("the host heard %q, not %q", f.ports, want)
		}
	}
	port := func(state, says string) {
		t.Helper()
		_, body := h.do("GET", "/v0/apps/game", "admin", nil)
		p := field(body, "ports").([]any)[0]
		msg, _ := field(p, "message").(string)
		if field(p, "state") != state || !strings.Contains(msg, says) || (msg == "") != (says == "") {
			t.Fatalf("the port: %v", p)
		}
	}
	change := func(ports []cellv1.PortStatus) {
		t.Helper()
		var a cellv1.App
		if err := h.kube.Get(ctx, client.ObjectKey{Name: "game"}, &a); err != nil {
			t.Fatal(err)
		}
		a.Status.Ports = ports
		if err := h.kube.Update(ctx, &a); err != nil {
			t.Fatal(err)
		}
	}

	port("Waiting", "Example Hosting opens it at its firewall")
	pass(0, "25565/tcp 5060/udp")
	pass(15 * time.Second)
	pass(time.Minute, "25565/tcp 5060/udp") // it is not through yet
	port("Waiting", "a few minutes")
	pass(31*time.Minute, "25565/tcp 5060/udp")
	port("Waiting", "has not opened it")
	f.through = `"25565/tcp","5060/udp","22/tcp"`
	pass(time.Minute, "25565/tcp 5060/udp")
	port("Open", "")
	pass(30 * time.Minute)
	pass(31*time.Minute, "25565/tcp 5060/udp") // in case it forgot

	// A closed port is told at once, and the last one too.
	change(open[1:3])
	pass(15*time.Second, "5060/udp")
	change(nil)
	pass(15*time.Second, "")
	change(open[:1])
	f.through = "404"
	pass(15 * time.Second)
	port("Open", "")
}
