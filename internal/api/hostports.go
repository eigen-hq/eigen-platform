package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The ports apps open besides the web, at the firewall of the cell's host
// (E-720). A company whose cell somebody hosts has no access to that firewall:
// the cell says which ports its apps have open, and the host lets them
// through. Until it does, the port's row says so and does not say Open.

const (
	// portsEvery is how often the cell asks again while a port is not through.
	portsEvery = time.Minute
	// portsSlow is after how long a person hears that the host is late.
	portsSlow = 30 * time.Minute
)

// hostPorts is what the cell told its host last, and what came of it.
type hostPorts struct {
	// Asked are all ports of apps, such as 5060/udp; Open the ones of them
	// the host lets through.
	Asked []string `json:"asked"`
	Open  []string `json:"open"`
	// Since is when the first of the missing ones was asked for.
	Since time.Time `json:"since,omitzero"`
}

func hostPort(proto corev1.Protocol, port int32) string {
	return fmt.Sprintf("%d/%s", port, strings.ToLower(string(proto)))
}

// publicPorts are the ports people outside the cell reach apps on, besides the
// cell's own. A port that waits counts too: an app that runs a change closes
// its ports for a moment, and the firewall need not follow.
func publicPorts(apps []cellv1.App) []string {
	out := []string{}
	for i := range apps {
		a := &apps[i]
		if !a.DeletionTimestamp.IsZero() {
			continue
		}
		declared := portNumbers(a)
		for _, st := range a.Status.Ports {
			if p, ok := declared[st.Name]; ok && (st.State == cellv1.PortOpen || st.State == cellv1.PortWaiting) {
				out = append(out, p)
			}
		}
		if o := a.Status.Outside; o != nil && o.Public != "" && o.Port != 0 {
			out = append(out, hostPort(corev1.ProtocolTCP, o.Port))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// portNumbers are the ports of an app by the name its status has for them.
func portNumbers(a *cellv1.App) map[string]string {
	out := map[string]string{}
	for _, p := range a.Ports("") {
		out[p.Name] = hostPort(p.Protocol, p.Port)
	}
	return out
}

// tellPorts tells the host which ports apps have open when that changed, and
// again while one is not through, and once in a while in case the host forgot.
func (s *Server) tellPorts(ctx context.Context, h *hostClient, b *bookings, told *time.Time) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	now, want := s.now(), publicPorts(apps.Items)
	if b.ports == nil && len(want) == 0 {
		return nil
	}
	had := hostPorts{}
	if b.ports != nil {
		had = *b.ports
	}
	next := hostPorts{Asked: want, Open: among(had.Open, want), Since: had.Since}
	every := lookRarely
	if len(next.Open) < len(want) {
		every = portsEvery
	}
	changed := b.ports == nil || !slices.Equal(had.Asked, want)
	if !changed && now.Sub(*told) < every {
		return nil
	}
	*told = now
	var got struct {
		Open []string `json:"open"`
	}
	err := h.call(ctx, http.MethodPut, "/ports", map[string][]string{"ports": want}, &got)
	if r := (hostRefusal{}); errors.As(err, &r) && r.code == http.StatusNotFound {
		// Nothing of this host stands in front of the machines.
		got.Open, err = want, nil
	}
	if err == nil {
		next.Open = among(got.Open, want)
	}
	switch {
	case len(next.Open) == len(want):
		next.Since = time.Time{}
	case next.Since.IsZero():
		next.Since = now.UTC().Truncate(time.Second)
	}
	b.ports = &next
	if err != nil {
		return fmt.Errorf("the ports of apps at the host: %w", err)
	}
	return nil
}

// among are the ports of these that are wanted, each once.
func among(these, wanted []string) []string {
	out := []string{}
	for _, p := range wanted {
		if slices.Contains(these, p) {
			out = append(out, p)
		}
	}
	return out
}

// hostFirewall turns an app's open ports back to waiting while the cell's
// host does not let them through yet.
type hostFirewall struct {
	plan  string
	ports hostPorts
	slow  bool
}

// firewall is nil on a cell without such a host.
func (s *Server) firewall(ctx context.Context) (*hostFirewall, error) {
	cm, err := s.systemConfig(ctx, cell.HostingProfile)
	if err != nil || cm == nil {
		return nil, err
	}
	h, err := cell.ReadHosting(cm.Data)
	if err != nil {
		// Organization shows it; no app's page fails for it.
		s.log().Error("the hosting profile", "error", err)
		return nil, nil
	}
	if h.BookingURL == "" {
		return nil, nil
	}
	b, _, err := s.readBookings(ctx)
	if err != nil {
		return nil, err
	}
	f := &hostFirewall{plan: h.PlanName}
	if b.ports != nil {
		f.ports = *b.ports
		f.slow = !f.ports.Since.IsZero() && s.now().Sub(f.ports.Since) > portsSlow
	}
	return f, nil
}

// on is a's ports as people reach them.
func (f *hostFirewall) on(a *cellv1.App, ports []cellv1.PortStatus) {
	if f == nil {
		return
	}
	declared := portNumbers(a)
	for i, p := range ports {
		if p.State != cellv1.PortOpen || slices.Contains(f.ports.Open, declared[p.Name]) {
			continue
		}
		ports[i].State, ports[i].Address = cellv1.PortWaiting, ""
		ports[i].Message = f.plan + " opens it at its firewall, which takes a few minutes"
		if f.slow {
			ports[i].Message = f.plan + " has not opened it at its firewall since " + f.ports.Since.UTC().Format(cell.Stamp) + "; the cell keeps asking, and its support can help"
		}
	}
}
