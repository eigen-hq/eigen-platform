// Command inside is the part of the world that runs in the cell's own
// network, in a container beside the others. It answers at every address the
// cell knows and no container has: it passes what goes to a Service on to its
// pods, as kube-proxy does on a machine, and answers for the pods that are
// only played. Beyond the cell it is the whole internet: its name server
// knows only itself, and one mail server takes the mail for everyone.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	"k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/eigen-hq/eigen-platform/internal/movefake"
	"github.com/eigen-hq/eigen-platform/internal/passon"
)

func main() {
	own := flag.String("ip", "", "this container's address")
	domain := flag.String("domain", "", "the cell's domain")
	kubeconfig := flag.String("kubeconfig", "", "how to reach the cell's Kubernetes")
	cert := flag.String("cert", "", "the certificate the outside world shows")
	key := flag.String("key", "", "its key")
	ca := flag.String("ca", "", "the authority the cell's own certificates come from")
	registries := flag.String("registries", "", "where images come from, by commas")
	registry := flag.String("registry", "", "their address")
	images := flag.String("images", "", "who passes on what is asked of them")
	flag.Parse()
	if err := run(netip.MustParseAddr(*own), *domain, *kubeconfig, *cert, *key, *ca, strings.Split(*registries, ","), netip.MustParseAddr(*registry), *images); err != nil {
		log.Fatal(err)
	}
}

func run(own netip.Addr, domain, kubeconfig, cert, key, ca string, registries []string, registry netip.Addr, images string) error {
	// Every address of the cell's Services and pods is this container's own,
	// and it says so to whoever asks on the network. The containers that run
	// for real have theirs in 10.42.255.0/24.
	for _, net := range []string{"10.43.0.0/16", "10.42.0.0/17"} {
		if out, err := exec.Command("ip", "route", "replace", "local", net, "dev", "eth0").CombinedOutput(); err != nil {
			return fmt.Errorf("take the addresses %s: %w: %s", net, err, out)
		}
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return err
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return err
	}
	kube, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	mails, ai := openMailbox("/mails.json"), newModel()
	// What stands on the internet, by its name.
	old, domains := movefake.New(movefake.Sample("nordlicht.example", 12)), &entries{}
	sites := map[string]http.Handler{aiHost: ai, "s3.provider.example": leadsTo(provider)}
	for _, h := range movefake.Hosts {
		sites[h] = old
	}
	for _, region := range []string{"fsn1", "nbg1", "hel1"} { // the one the setup recommends
		sites[region+".your-objectstorage.com"] = leadsTo(provider)
	}
	for _, h := range registries {
		sites[h] = leadsTo(images)
	}
	var fetches atomic.Bool
	at := func(name string) (ip netip.Addr) {
		switch {
		case slices.Contains(registries, name):
			if fetches.Load() {
				ip = registry
			}
		case strings.HasSuffix(name, ".example") || sites[name] != nil:
			ip = own
		}
		return ip
	}
	secure := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	n := &network{own: []netip.Addr{own, registry}, played: &conns{ch: make(chan net.Conn)}, open: map[int]bool{}}
	web := &conns{ch: make(chan net.Conn)}
	n.self = map[uint16]func(net.Conn){
		25:  func(c net.Conn) { mails.serve(c, secure) },
		465: func(c net.Conn) { mails.serve(tls.Server(c, secure), nil) },
		587: func(c net.Conn) { mails.serve(c, secure) },
		443: func(c net.Conn) { web.ch <- tls.Server(c, secure) },
		// What comes from the computer the world runs on: to the cell's ingress.
		7443: func(c net.Conn) { n.forward(c, n.service("kube-system", "traefik", "websecure")) },
		7080: func(c net.Conn) { n.forward(c, n.service("kube-system", "traefik", "web")) },
	}
	played, err := newApps(n, cfg, domain, ca)
	if err != nil {
		return err
	}
	go func() {
		log.Fatal((&http.Server{Handler: played, ReadHeaderTimeout: 10 * time.Second}).Serve(n.played))
	}()
	go func() {
		log.Fatal((&http.Server{Handler: theWeb(sites), ReadHeaderTimeout: 10 * time.Second}).Serve(web))
	}()
	go n.follow(context.Background(), kube)
	for _, proto := range []string{"udp", "tcp"} {
		go func() {
			log.Fatal((&dns.Server{Addr: net.JoinHostPort(own.String(), "53"), Net: proto, Handler: dns.HandlerFunc(outside(at, domains))}).ListenAndServe())
		}()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /mails", mails.list)
	mux.HandleFunc("DELETE /mails", mails.clear)
	mux.HandleFunc("GET /model", ai.told)
	mux.HandleFunc("POST /model", ai.cue)
	mux.HandleFunc("GET /model/open", ai.questions)
	mux.HandleFunc("POST /model/open", ai.questions)
	mux.HandleFunc("POST /model/answer", ai.answered)
	// The company's old Microsoft 365: its admin says yes there, and it knows
	// what a move changed on its side.
	mux.HandleFunc("POST /microsoft", func(http.ResponseWriter, *http.Request) { old.Approve() })
	mux.HandleFunc("DELETE /microsoft", func(http.ResponseWriter, *http.Request) { old.Forget() })
	mux.HandleFunc("GET /microsoft", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"writes": old.Writes(), "unknown": old.Unknown(), "apps": old.Apps()})
	})
	mux.HandleFunc("POST /entry", domains.add)
	mux.HandleFunc("DELETE /entry", domains.clear)
	mux.HandleFunc("POST /keep", played.keep)
	mux.HandleFunc("POST /registries", func(http.ResponseWriter, *http.Request) { fetches.Store(true) })
	mux.HandleFunc("GET /open", open)
	// Two ways in from the computer the world runs on: as somebody on the
	// internet, who finds the cell's own addresses and nothing else, and as
	// one of the cell's pods, for whom every name and address in it works.
	public := func(ctx context.Context, _, at string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(at)
		if err != nil || host != domain && !strings.HasSuffix(host, "."+domain) {
			return nil, fmt.Errorf("%s is not on the internet", at)
		}
		entry := n.service("kube-system", "traefik", map[string]string{"80": "web", "443": "websecure"}[port])
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", entry.String())
	}
	go func() {
		log.Fatal((&http.Server{Addr: net.JoinHostPort(own.String(), "7001"), Handler: proxy(public, http.NotFoundHandler()), ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
	}()
	log.Print("inside is up")
	pod := (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	return (&http.Server{Addr: net.JoinHostPort(own.String(), "7000"), Handler: proxy(pod, mux), ReadHeaderTimeout: 10 * time.Second}).ListenAndServe()
}

// theWeb is the internet's websites by their name.
func theWeb(sites map[string]http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if site := sites[r.Host]; site != nil {
			site.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}

// provider is where a provider of storage has its S3, a container of its own
// (test/world/storage.go).
const provider = "http://10.42.255.4:9000"

// leadsTo passes a site's requests on to at, under the site's own name: a
// signature holds the name it was made for.
func leadsTo(at string) http.Handler {
	to, err := url.Parse(at)
	if err != nil {
		log.Fatal(err)
	}
	there := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(to)
		r.Out.Host = r.In.Host
	}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { passon.Whole(there, w, r) })
}

// open says whether an address in the network takes connections.
func open(w http.ResponseWriter, r *http.Request) {
	c, err := net.DialTimeout("tcp", r.FormValue("at"), 2*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	_ = c.Close()
}

// proxy is an HTTP proxy that reaches what dial reaches. Requests to itself
// go to next.
func proxy(dial func(context.Context, string, string) (net.Conn, error), next http.Handler) http.Handler {
	plain := &httputil.ReverseProxy{Rewrite: func(*httputil.ProxyRequest) {}, Transport: &http.Transport{DialContext: dial}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodConnect:
			up, err := dial(r.Context(), "tcp", r.Host)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusOK)
			c, early, err := http.NewResponseController(w).Hijack()
			if err != nil {
				_ = up.Close()
				return
			}
			if left := early.Reader.Buffered(); left > 0 {
				_, _ = io.CopyN(up, early, int64(left))
			}
			join(c, up)
		case r.URL.IsAbs():
			passon.Whole(plain, w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// join passes on what two connections say to each other until both are done.
func join(a, b net.Conn) {
	var wg sync.WaitGroup
	for _, way := range [][2]net.Conn{{a, b}, {b, a}} {
		wg.Go(func() {
			_, _ = io.Copy(way[0], way[1])
			if t, ok := way[0].(*net.TCPConn); ok {
				_ = t.CloseWrite()
			}
		})
	}
	wg.Wait()
	_, _ = a.Close(), b.Close()
}

// outside answers for the internet: every name of a *.example domain and the
// sites' are this container, and no other name exists. So nothing a test does
// leaves the computer, and a program that needs the internet shows it. Only an
// app that runs for real has its image looked up where it comes from. What
// people entered at their domains it answers as they entered it.
func outside(at func(name string) netip.Addr, domains *entries) dns.HandlerFunc {
	return func(w dns.ResponseWriter, q *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(q)
		m.RecursionAvailable = true
		if len(q.Question) == 1 {
			name := strings.ToLower(q.Question[0].Name)
			if ip := at(strings.TrimSuffix(name, ".")); !ip.IsValid() {
				m.Rcode = dns.RcodeNameError
			} else if q.Question[0].Qtype == dns.TypeA {
				m.Answer = append(m.Answer, &dns.A{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 30}, A: ip.AsSlice()})
			}
			m.Answer = append(m.Answer, domains.of(name, q.Question[0].Qtype)...)
		}
		_ = w.WriteMsg(m)
	}
}

// entries are what people entered where they manage a domain.
type entries struct {
	mu  sync.Mutex
	all []dns.RR
}

// add takes one the way such a page asks for it: type, name and value.
func (e *entries) add(w http.ResponseWriter, r *http.Request) {
	value := r.FormValue("value")
	if r.FormValue("type") == "TXT" { // a longer one, such as a key for signing mail, goes in pieces
		var parts []string
		for part := range slices.Chunk([]byte(value), 255) {
			parts = append(parts, strconv.Quote(string(part)))
		}
		value = strings.Join(parts, " ")
	}
	rr, err := dns.NewRR(dns.Fqdn(r.FormValue("name")) + " 30 IN " + r.FormValue("type") + " " + value)
	if err != nil || rr == nil {
		http.Error(w, fmt.Sprintf("no entry of a domain: %v", err), http.StatusBadRequest)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.all = append(e.all, rr)
}

func (e *entries) clear(http.ResponseWriter, *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.all = nil
}

func (e *entries) of(name string, kind uint16) (out []dns.RR) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, rr := range e.all {
		if h := rr.Header(); h.Rrtype == kind && strings.EqualFold(h.Name, name) {
			out = append(out, rr)
		}
	}
	return out
}

// network knows where the cell's Services lead.
type network struct {
	own    []netip.Addr
	played *conns
	// self is what this container's own ports do.
	self map[uint16]func(net.Conn)

	mu sync.RWMutex
	// services are the pods behind each address and port of a Service, pods
	// the namespaces of the ones only played, and named the Services by
	// "namespace/name/port".
	services map[netip.AddrPort][]netip.AddrPort
	pods     map[netip.AddrPort]string
	named    map[string]netip.AddrPort
	open     map[int]bool
}

// follow keeps the network as the cell's Services and pods are.
func (n *network) follow(ctx context.Context, kube kubernetes.Interface) {
	f := informers.NewSharedInformerFactory(kube, 0)
	services, slices := f.Core().V1().Services(), f.Discovery().V1().EndpointSlices()
	changed := make(chan struct{}, 1)
	tell := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	for _, i := range []cache.SharedIndexInformer{services.Informer(), slices.Informer()} {
		_, err := i.AddEventHandler(cache.ResourceEventHandlerFuncs{AddFunc: func(any) { tell() }, UpdateFunc: func(any, any) { tell() }, DeleteFunc: func(any) { tell() }})
		runtime.Must(err)
	}
	f.Start(ctx.Done())
	f.WaitForCacheSync(ctx.Done())
	tell()
	for range changed {
		var ss []*corev1.Service
		for _, o := range services.Informer().GetStore().List() {
			ss = append(ss, o.(*corev1.Service))
		}
		var es []*discoveryv1.EndpointSlice
		for _, o := range slices.Informer().GetStore().List() {
			es = append(es, o.(*discoveryv1.EndpointSlice))
		}
		n.set(ss, es)
	}
}

// real is where the containers have their addresses that run for real.
var real = netip.MustParsePrefix("10.42.255.0/24")

func (n *network) set(services []*corev1.Service, slices []*discoveryv1.EndpointSlice) {
	behind := map[string][]netip.AddrPort{}
	pods := map[netip.AddrPort]string{}
	ports := map[int]bool{}
	for _, s := range slices {
		if s.AddressType != discoveryv1.AddressTypeIPv4 {
			continue
		}
		for _, p := range s.Ports {
			if p.Port == nil || (p.Protocol != nil && *p.Protocol != corev1.ProtocolTCP) {
				continue
			}
			name := ""
			if p.Name != nil {
				name = *p.Name
			}
			for _, e := range s.Endpoints {
				if e.Conditions.Ready != nil && !*e.Conditions.Ready {
					continue
				}
				for _, a := range e.Addresses {
					ip, err := netip.ParseAddr(a)
					if err != nil {
						continue
					}
					at := netip.AddrPortFrom(ip, uint16(*p.Port)) //nolint:gosec // a port
					k := s.Namespace + "/" + s.Labels[discoveryv1.LabelServiceName] + "/" + name
					behind[k] = append(behind[k], at)
					if !real.Contains(ip) {
						pods[at], ports[int(*p.Port)] = s.Namespace, true
					}
				}
			}
		}
	}
	for p := range n.self {
		ports[int(p)] = true
	}
	where, named := map[netip.AddrPort][]netip.AddrPort{}, map[string]netip.AddrPort{}
	for _, s := range services {
		ip, err := netip.ParseAddr(s.Spec.ClusterIP)
		if err != nil {
			continue
		}
		for _, p := range s.Spec.Ports {
			if p.Protocol != corev1.ProtocolTCP && p.Protocol != "" {
				continue
			}
			at, k := netip.AddrPortFrom(ip, uint16(p.Port)), s.Namespace+"/"+s.Name+"/"+p.Name //nolint:gosec // a port
			where[at], named[k], ports[int(p.Port)] = behind[k], at, true
		}
	}
	n.mu.Lock()
	n.services, n.pods, n.named = where, pods, named
	var fresh []int
	for p := range ports {
		if !n.open[p] {
			n.open[p] = true
			fresh = append(fresh, p)
		}
	}
	n.mu.Unlock()
	for _, p := range fresh {
		ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", p))
		if err != nil {
			log.Printf("port %d: %v", p, err)
			continue
		}
		go n.accept(ln)
	}
}

// accept takes the connections to one port, whatever address they are for.
func (n *network) accept(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Printf("%s: %v", ln.Addr(), err)
			return
		}
		at := c.LocalAddr().(*net.TCPAddr).AddrPort()
		at = netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
		if do := n.self[at.Port()]; do != nil && slices.Contains(n.own, at.Addr()) {
			go do(c)
			continue
		}
		go n.forward(c, at)
	}
}

// service is the address of a Service's port by name.
func (n *network) service(ns, name, port string) netip.AddrPort {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.named[ns+"/"+name+"/"+port]
}

// whose is the namespace of a played pod.
func (n *network) whose(at netip.AddrPort) string {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.pods[at]
}

// forward passes a connection on to one of the pods behind at, or to the
// played pod that has this address.
func (n *network) forward(c net.Conn, at netip.AddrPort) {
	n.mu.RLock()
	to := n.services[at]
	if n.pods[at] != "" {
		to = []netip.AddrPort{at}
	}
	n.mu.RUnlock()
	if len(to) == 0 {
		// Nobody is there: refuse, as a closed port does.
		if t, ok := c.(*net.TCPConn); ok {
			_ = t.SetLinger(0)
		}
		_ = c.Close()
		return
	}
	pod := to[rand.IntN(len(to))]
	if !real.Contains(pod.Addr()) && pod.Port() == clamd {
		scanner(c)
		return
	}
	if !real.Contains(pod.Addr()) {
		n.played.ch <- &played{Conn: c, at: net.TCPAddrFromAddrPort(pod)}
		return
	}
	up, err := net.DialTimeout("tcp", pod.String(), 3*time.Second)
	if err != nil {
		_ = c.Close()
		return
	}
	join(c, up)
}

// conns hands accepted connections to a server.
type conns struct{ ch chan net.Conn }

func (c *conns) Accept() (net.Conn, error) { return <-c.ch, nil }
func (c *conns) Close() error              { return nil }
func (c *conns) Addr() net.Addr            { return &net.TCPAddr{} }

// played is a connection to a played pod, at the pod's own address.
type played struct {
	net.Conn
	at net.Addr
}

func (p *played) LocalAddr() net.Addr { return p.at }
