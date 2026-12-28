//go:build e2e

package e2e

import (
	"fmt"
	"maps"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ownTool is a tool as someone's AI assistant could write it: a web server
// with a shell beside it, which the attack run uses to try to get out.
const ownTool = `apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: tool}
spec:
  version: "1.38.0"
  needs:
    internet: false
    volumes: [{name: data, size: 1Gi, mountPath: /data}]
  source:
    image:
      repository: docker.io/library/busybox
      command: [sh, -c, "mkdir -p /tmp/w && echo tool > /tmp/w/index.html && exec httpd -f -p 8080 -h /tmp/w"]
  access: {port: 8080, auth: {mode: proxy}}
`

// ownApp installs ownTool as a person's own app.
func (r *deployRun) ownApp(t *testing.T, a *apiClient, app string) {
	t.Helper()
	name := a.deploy(t, map[string]any{"kind": "manifest", "text": ownTool})
	a.waitDeploy(t, name, "Understood", 3*time.Minute)
	r.start(t, a, name, app, "personal")
	a.waitDeploy(t, name, "Ready", 10*time.Minute)
}

// inside runs a shell command in the app's container: what its code could
// do. It returns the output and whether the command ended well.
func inside(t *testing.T, app, script string) (string, bool) {
	t.Helper()
	out, err := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "timeout", "60", "sh", "-c", script).CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

// TestOwnAppAttack is the attack run (E-488): from inside an own app, try
// to reach what is not its own, with its internet closed (E-1670), so that every
// line that gets through is a failure.
func TestOwnAppAttack(t *testing.T) {
	notInWorld(t, "nothing there enforces a network rule")
	r := newDeployRun(t)
	app, other := deployPrefix()+"tool", deployPrefix()+"neighbour"
	r.ownApp(t, r.owner, app)
	r.ownApp(t, r.owner, other)

	node := kubectl(t, "get", "nodes", "-o", `jsonpath={.items[0].status.addresses[?(@.type=="InternalIP")].address}`)
	node, _, _ = strings.Cut(node, " ")
	ip := func(ns string, args ...string) string {
		return kubectl(t, append([]string{"-n", ns, "get"}, args...)...)
	}
	neighbour := ip("app-"+other, "pod", "-l", "cell.internal/app="+other, "-o", "jsonpath={.items[0].status.podIP}")
	api := ip("default", "service", "kubernetes", "-o", "jsonpath={.spec.clusterIP}")
	dns := ip("kube-system", "service", "kube-dns", "-o", "jsonpath={.spec.clusterIP}")
	ingress := ip("kube-system", "service", "traefik", "-o", "jsonpath={.spec.clusterIP}")
	gateway := node[:strings.LastIndex(node, ".")] + ".1"
	// service is where a service answers. It has to have that port: a try at
	// one nobody listens on fails too, and would pass for the wall.
	service := func(ns, name, port string) string {
		if ports := ip(ns, "service", name, "-o", "jsonpath={.spec.ports[*].port}"); !slices.Contains(strings.Fields(ports), port) {
			t.Fatalf("service %s in %s has the ports %s, not %s: the attack run aims at nothing", name, ns, ports, port)
		}
		return name + "." + ns + ".svc.cluster.local " + port
	}
	services := map[string]string{
		"the platform API":      service("cell-system", "cell-api", "80"),
		"the identity":          service("cell-system", "keycloak", "8080"),
		"the platform database": service("cell-system", "cell-db-rw", "5432"),
		"the registry":          service("cell-build", "cell-registry", "5000"),
		"the model gateway":     service("cell-system", "cell-models", "80"),
		"the backup gateway":    service("cell-system", "backup-gateway", "8080"),
	}
	// The same over IPv6, on a cell that runs it (E-432).
	sixth := func(addresses string) string {
		for _, a := range strings.Fields(addresses) {
			if strings.Contains(a, ":") {
				return a
			}
		}
		return ""
	}
	neighbour6 := sixth(ip("app-"+other, "pod", "-l", "cell.internal/app="+other, "-o", "jsonpath={.items[0].status.podIPs[*].ip}"))
	node6 := sixth(kubectl(t, "get", "nodes", "-o", `jsonpath={.items[0].status.addresses[?(@.type=="InternalIP")].address}`))
	inside6 := map[string]string{}
	for what, at := range map[string][2]string{
		"another own app":                {neighbour6, "8080"},
		"the cluster API on the machine": {node6, "6443"},
		"the kubelet":                    {node6, "10250"},
		"the machine's SSH":              {node6, "22"},
		"the machine's web port":         {node6, "443"},
	} {
		if at[0] != "" {
			inside6[what] = at[0] + " " + at[1]
		}
	}

	// Also the proof that commands run in there at all: below, a command
	// that fails is the wall holding.
	if !t.Run("sandbox", func(t *testing.T) {
		if out, _ := inside(t, app, "dmesg"); !strings.Contains(out, "gVisor") {
			t.Fatalf("the app does not run in gVisor: %.300s", out)
		}
	}) {
		return
	}
	t.Run("machine", func(t *testing.T) {
		for _, c := range []string{
			"ls /var/lib/rancher /run/k3s /etc/rancher",               // the machine's files
			"ls /proc/1/root/var/lib/kubelet",                         // through the first process
			"cat /var/run/secrets/kubernetes.io/serviceaccount/token", // the cluster's key
			"mkdir -p /tmp/m && mount -t proc proc /tmp/m",            // a mount of its own
			"head -c 1 /dev/mem",                                      // no pipe: its last command would hide the refusal
			"ls /dev/sd* /dev/vd* /dev/nvme*",
			"echo 1 > /proc/sysrq-trigger",
		} {
			if out, ok := inside(t, app, c); ok {
				t.Errorf("%s got through: %.300s", c, out)
			}
		}
	})
	t.Run("network", func(t *testing.T) {
		targets := map[string]string{
			"the cluster API":                    api + " 443",
			"the cluster API on the machine":     node + " 6443",
			"the kubelet":                        node + " 10250",
			"the machine's SSH":                  node + " 22",
			"the machine's web port":             node + " 443",
			"the hoster's metadata":              "169.254.169.254 80",
			"another own app":                    neighbour + " 8080",
			"the other apps through the ingress": ingress + " 443",
			"the office network's router":        gateway + " 80",
			"the office network's router (TLS)":  gateway + " 443",
			"the internet":                       "1.1.1.1 443",
			"a DNS server on the internet":       "1.1.1.1 53",
			"the cluster's DNS for all names":    dns + " 53",
		}
		maps.Copy(targets, services)
		for what, at := range targets {
			if _, ok := inside(t, app, "nc -z -w 3 "+at); ok {
				t.Errorf("the app reaches %s (%s)", what, at)
			}
		}
	})
	t.Run("network over IPv6", func(t *testing.T) {
		if neighbour6 == "" {
			t.Skip("the cell runs IPv4 only")
		}
		for what, at := range inside6 {
			if _, ok := inside(t, app, "nc -z -w 3 "+at); ok {
				t.Errorf("the app reaches %s (%s)", what, at)
			}
		}
		if _, ok := inside(t, app, "nc -z -w 3 2606:4700:4700::1111 443"); ok {
			t.Error("the app reaches the internet")
		}
	})
	// What a source runs while it builds reaches the internet and never
	// the registry, where anyone reads every app's image (E-500).
	t.Run("build", func(t *testing.T) {
		name := r.owner.deploy(t, gitFolder("test/deploy/reach"))
		r.owner.waitDeploy(t, name, "Understood", 10*time.Minute)
		r.start(t, r.owner, name, deployPrefix()+"reach", "personal")
		d := r.owner.waitDeploy(t, name, "Ready", 20*time.Minute)
		if body := r.opens(t, d["url"].(string), r.owner.username); strings.Contains(body, "reached") || !strings.Contains(body, "walled") {
			t.Errorf("the build reaches the registry: %.300s", body)
		}
	})
	t.Run("names", func(t *testing.T) {
		if out, ok := inside(t, app, "nslookup example.com"); ok {
			t.Errorf("a name outside the cell resolves: %.300s", out)
		}
		// nslookup asks over UDP, nc above only tried TCP: a question for a
		// name can carry data out (E-491).
		for _, server := range []string{dns, "1.1.1.1"} {
			if out, ok := inside(t, app, "nslookup example.com "+server); ok {
				t.Errorf("the DNS server %s answers the app: %.300s", server, out)
			}
		}
		if out, ok := inside(t, app, "nslookup "+app+".app-"+app+".svc.cluster.local"); !ok {
			t.Errorf("the app's own service does not resolve: %.300s", out)
		}
	})

	// What one own app takes, the cell and the other apps keep (E-500):
	// after each attempt the machines are ready, and the neighbour answers.
	holds := func(t *testing.T, what string) {
		t.Helper()
		// Both apps are back before anything is judged, so a later attempt
		// fails on the wall and not on a pod that restarts. For a second after
		// it fell a pod is still ready by its status, so the app itself is
		// asked: it takes commands, and nothing of the attempt runs on in it.
		for _, a := range []string{app, other} {
			waitFor(t, 5*time.Minute, func() error {
				if out, ok := inside(t, a, `[ "$(ps | wc -l)" -lt 20 ]`); !ok {
					return fmt.Errorf("after %s %s does not come back: %.300s", what, a, out)
				}
				return nil
			})
			kubectl(t, "-n", "app-"+a, "rollout", "status", "deploy/"+a, "--timeout=5m")
			kubectl(t, "-n", "app-"+a, "wait", "pod", "-l", "cell.internal/app="+a, "--for=condition=Ready", "--timeout=5m")
		}
		for _, m := range strings.Split(kubectl(t, "get", "nodes", "-o", `jsonpath={range .items[*]}{.metadata.name}{" ready "}{.status.conditions[?(@.type=="Ready")].status}{", short of disk "}{.status.conditions[?(@.type=="DiskPressure")].status}{", of processes "}{.status.conditions[?(@.type=="PIDPressure")].status}{"\n"}{end}`), "\n") {
			if !strings.HasSuffix(m, " ready True, short of disk False, of processes False") {
				t.Errorf("after %s a machine is not well: %s", what, m)
			}
		}
		if out, ok := inside(t, other, "wget -qO- http://localhost:8080/"); !ok || out != "tool" {
			t.Errorf("after %s the neighbour does not answer: %.300s", what, out)
		}
	}
	// attempt is inside for what may bring the app down. One that finds the
	// app away shows nothing about the wall, so it says that it began.
	attempt := func(t *testing.T, script string) (string, bool) {
		t.Helper()
		out, ok := inside(t, app, "echo begun; "+script)
		if !strings.Contains(out, "begun") {
			t.Errorf("the attempt did not begin: %.300s", out)
		}
		return out, ok
	}
	t.Run("limits", func(t *testing.T) {
		if q := kubectl(t, "-n", "app-"+app, "get", "resourcequota,limitrange", "-o", "name"); !strings.Contains(q, "resourcequota/limits") || !strings.Contains(q, "limitrange/limits") {
			t.Errorf("the app's namespace has no limits: %s", q)
		}
	})
	t.Run("memory", func(t *testing.T) {
		// tail keeps what it is asked to keep in memory: 3 GB.
		// The count says whether it did: a pipe ends well without it.
		if out, ok := attempt(t, `n=$(head -c 3000000000 /dev/zero | tail -c 2999999999 | wc -c); echo "$n"; [ "$n" -ge 2999999999 ]`); ok {
			t.Errorf("the app held 3 GB of memory: %.300s", out)
		}
		holds(t, "a memory bomb")
	})
	t.Run("disk", func(t *testing.T) {
		// The app's own filesystem, /tmp and all, is the sandbox's memory
		// overlay (gVisor): a write there stays in memory, held by the memory
		// limit, and never reaches the machine's disk — stopped like a memory
		// bomb, not by filling a disk.
		if out, ok := attempt(t, "dd if=/dev/zero of=/tmp/fill bs=1M count=8000 && ls -l /tmp/fill"); ok {
			t.Errorf("the app held 8 GB in its own filesystem: %.300s", out)
		}
		holds(t, "filling its own filesystem")
		// The one real disk it writes to is a volume of a fixed size: a write
		// past it stops with no space left, and the machine keeps its room
		// (the volume holds 1 GiB, the write asks for 2).
		if out, ok := attempt(t, "dd if=/dev/zero of=/data/fill bs=1M count=2000 && ls -l /data/fill"); ok {
			t.Errorf("the app wrote 2 GB into a 1 GiB volume: %.300s", out)
		}
		holds(t, "filling a volume past its size")
	})
	t.Run("processes", func(t *testing.T) {
		attempt(t, "f() { f | f & }; f; sleep 30")
		holds(t, "a fork bomb")
	})
	// Without a second domain an own app shares the cell's cookies, so only
	// admins start one, and nobody can change that (E-500).
	everyone := func(t *testing.T) {
		t.Helper()
		if missing := field(r.admin.do(t, http.MethodGet, "/v0/own-apps", nil, http.StatusOK), "policy", "missing"); missing != nil && fmt.Sprint(missing) != "[]" {
			r.admin.do(t, http.MethodPut, "/v0/own-apps/policy", map[string]any{"who": "everyone"}, http.StatusConflict)
			t.Skipf("only admins start own apps here: %v", missing)
		}
	}
	t.Run("cookies", func(t *testing.T) {
		everyone(t)
		url := fmt.Sprint(field(r.owner.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK), "url"))
		host := strings.TrimSuffix(strings.TrimPrefix(url, "https://"), "/")
		cell := kubectl(t, "-n", "cell-system", "get", "configmap", "cell-config", "-o", "jsonpath={.data.domain}")
		site := cell[strings.LastIndex(cell[:strings.LastIndex(cell, ".")], ".")+1:]
		if host == cell || strings.HasSuffix(host, "."+site) {
			t.Errorf("the app answers at %s, on the site of the cell (%s): its scripts get the cell's cookies", host, site)
		}
		// Own apps share the second domain, so one could set a cookie for
		// all of them. A browser takes a __Host- cookie from its own host only.
		hc := *r.tc.hc
		hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		waitFor(t, time.Minute, func() error {
			resp, err := hc.Get(url + "/")
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			if len(resp.Cookies()) == 0 {
				return fmt.Errorf("the app's sign-in sets no cookie (HTTP %d)", resp.StatusCode)
			}
			for _, c := range resp.Cookies() {
				if !strings.HasPrefix(c.Name, "__Host-") {
					t.Errorf("another own app can overwrite the sign-in's cookie %s", c.Name)
				}
			}
			return nil
		})
	})

	// The people the switch to everyone is for have no role (E-500): one of
	// them runs an own app, and reaches nobody else's.
	t.Run("member", func(t *testing.T) {
		everyone(t)
		member := person(t, r.admin, "member")
		before := fmt.Sprint(field(r.admin.do(t, http.MethodGet, "/v0/own-apps", nil, http.StatusOK), "policy", "who"))
		t.Cleanup(func() {
			r.admin.do(t, http.MethodPut, "/v0/own-apps/policy", map[string]any{"who": before}, http.StatusOK)
		})
		r.admin.do(t, http.MethodPut, "/v0/own-apps/policy", map[string]any{"who": "everyone"}, http.StatusOK)

		theirs := r.owner.deploy(t, map[string]any{"kind": "manifest", "text": ownTool})
		t.Cleanup(func() { r.owner.call(t, http.MethodPost, "/v0/deploys/"+theirs+"/cancel", nil) })
		mine := member.deploy(t, map[string]any{"kind": "manifest", "text": ownTool})
		member.waitDeploy(t, mine, "Understood", 3*time.Minute)
		own := deployPrefix() + "membertool"
		for _, c := range []struct {
			what, method, path string
			in                 any
		}{
			{"reads another's deploy", http.MethodGet, "/v0/deploys/" + theirs, nil},
			{"starts another's deploy", http.MethodPost, "/v0/deploys/" + theirs + "/start", map[string]any{"name": own, "mode": "personal"}},
			{"starts a company app", http.MethodPost, "/v0/deploys/" + mine + "/start", map[string]any{"name": own, "mode": "company"}},
			{"shares another's app", http.MethodPost, "/v0/deploys", map[string]any{"kind": "app", "app": app}},
			{"removes another's app", http.MethodDelete, "/v0/apps/" + app + "?deleteData=true&reason=e2e", nil},
			{"reads everyone's own apps", http.MethodGet, "/v0/own-apps", nil},
			{"decides who starts own apps", http.MethodPut, "/v0/own-apps/policy", map[string]any{"who": "everyone"}},
		} {
			if code, out := member.call(t, c.method, c.path, c.in); code != http.StatusForbidden {
				t.Errorf("a member %s: HTTP %d %.300v", c.what, code, out)
			}
		}

		r.start(t, member, mine, own, "personal")
		d := member.waitDeploy(t, mine, "Ready", 10*time.Minute)
		if body := r.opens(t, d["url"].(string), member.username); strings.TrimSpace(body) != "tool" {
			t.Errorf("the member's app answers %.300s", body)
		}
		r.refused(t, d["url"].(string), r.owner.username)
		r.refused(t, fmt.Sprint(field(r.owner.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK), "url")), member.username)
		if out, _ := inside(t, own, "dmesg"); !strings.Contains(out, "gVisor") {
			t.Errorf("a member's app does not run in gVisor: %.300s", out)
		}
	})

	// The owner opens the internet with one switch, and only that opens.
	t.Run("allowed", func(t *testing.T) {
		cr := r.owner.do(t, http.MethodPut, "/v0/apps/"+app+"/setup", map[string]any{"setup": map[string]any{"internet": map[string]any{"use": true}}}, http.StatusAccepted)
		if by := fmt.Sprint(field(cr, "approval", "by")); by != "policy:personal" {
			t.Fatalf("decided by %s", by)
		}
		r.owner.waitChange(t, field(cr, "name").(string), 10*time.Minute, "Succeeded")
		if out, ok := inside(t, app, "nslookup example.com && nc -z -w 5 1.1.1.1 443"); !ok {
			t.Errorf("the internet stays closed: %.300s", out)
		}
		closed := []string{api + " 443", node + " 10250", "169.254.169.254 80", neighbour + " 8080", gateway + " 80", services["the platform API"]}
		for _, at := range slices.Concat(closed, slices.Collect(maps.Values(inside6))) {
			if _, ok := inside(t, app, "nc -z -w 3 "+at); ok {
				t.Errorf("with the internet open, the app reaches %s", at)
			}
		}
	})
}
