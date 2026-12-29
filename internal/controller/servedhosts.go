package controller

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ServedHosts tells the cluster DNS which hosts of the cell's domain the
// cell serves (E-538, narrows E-151): every host of an Ingress or a TCP
// route. A pod reaches those at the ingress without asking public DNS, and
// every other name of the domain (a homepage elsewhere, get. at GitHub
// Pages) where public DNS says. CoreDNS reads the hosts file from key
// ServedHostsKey of ConfigMap kube-system/coredns-custom, every 5 seconds.
type ServedHosts struct {
	Client client.Client
	// Reader lists without a cache: the operator only lists these.
	Reader client.Reader
}

const (
	ServedHostsKey = "served.hosts"
	corednsCustom  = "coredns-custom"
)

// platformHosts are the platform's own names under the cell's domain. They
// answer from the start, also before a new cell's installer comes to the part
// behind one: CoreDNS takes up to a minute and a half to see a name that comes
// later, and the mesh's router waited for its own (E-1125).
var platformHosts = []string{"api", "assistant", "auth", "console", "mcp", "mesh", "models", "start"}

var hostSNI = regexp.MustCompile("HostSNI\\(`([^`]+)`\\)")

func (s *ServedHosts) Start(ctx context.Context) error {
	return again(ctx, 20*time.Second, "hosts the cell serves, for the cluster DNS", s.Run)
}

// Run writes the hosts file when the served hosts changed.
func (s *ServedHosts) Run(ctx context.Context) error {
	cfg, err := cell.LoadConfig(ctx, s.Reader)
	if err != nil {
		return err
	}
	var svcs corev1.ServiceList
	if err := s.Reader.List(ctx, &svcs, client.InNamespace("kube-system"), client.MatchingFields{"metadata.name": "traefik"}); err != nil {
		return err
	}
	if len(svcs.Items) == 0 || svcs.Items[0].Spec.ClusterIP == "" {
		return nil
	}
	var ings networkingv1.IngressList
	if err := s.Reader.List(ctx, &ings); err != nil {
		return err
	}
	var hosts []string
	for _, ing := range ings.Items {
		for _, r := range ing.Spec.Rules {
			hosts = append(hosts, r.Host)
		}
	}
	routes := &unstructured.UnstructuredList{}
	routes.SetGroupVersionKind(schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "IngressRouteTCPList"})
	if err := s.Reader.List(ctx, routes); err != nil {
		return err
	}
	for _, rt := range routes.Items {
		list, _, _ := unstructured.NestedSlice(rt.Object, "spec", "routes")
		for _, x := range list {
			if m, ok := x.(map[string]any); ok {
				match, _ := m["match"].(string)
				for _, f := range hostSNI.FindAllStringSubmatch(match, -1) {
					hosts = append(hosts, f[1])
				}
			}
		}
	}
	want := ServedHostsFile(svcs.Items[0].Spec.ClusterIP, cfg.Domain, hosts)
	var cm corev1.ConfigMap
	if err := s.Reader.Get(ctx, client.ObjectKey{Namespace: "kube-system", Name: corednsCustom}, &cm); err != nil {
		return client.IgnoreNotFound(err)
	}
	if cm.Data[ServedHostsKey] == want {
		return nil
	}
	patch, err := json.Marshal(map[string]any{"data": map[string]string{ServedHostsKey: want}})
	if err != nil {
		return err
	}
	return s.Client.Patch(ctx, &cm, client.RawPatch("application/merge-patch+json", patch))
}

// ServedHostsFile is the hosts file that answers the platform's own names and
// each of hosts under domain with the ingress. The mail server's name stays
// out: the cell's DNS answers it apart (E-446), and outside apps reach it at
// its address.
func ServedHostsFile(ingress, domain string, hosts []string) string {
	var in []string
	for _, h := range platformHosts {
		in = append(in, h+"."+domain)
	}
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSuffix(h, "."))
		if (h == domain || strings.HasSuffix(h, "."+domain)) && h != "mail."+domain && !strings.Contains(h, "*") {
			in = append(in, h)
		}
	}
	slices.Sort(in)
	b := strings.Builder{}
	b.WriteString("# The hosts the cell serves, at its ingress (E-538); the operator writes this.\n")
	for _, h := range slices.Compact(in) {
		b.WriteString(ingress + " " + h + "\n")
	}
	return b.String()
}
