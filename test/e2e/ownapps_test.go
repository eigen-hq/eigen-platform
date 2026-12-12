//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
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
// to reach what is not its own. Every line that gets through is a failure.
func TestOwnAppAttack(t *testing.T) {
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
			"cat /dev/mem | head -c 1",
			"ls /dev/sd* /dev/vd* /dev/nvme*",
			"echo 1 > /proc/sysrq-trigger",
		} {
			if out, ok := inside(t, app, c); ok {
				t.Errorf("%s got through: %.300s", c, out)
			}
		}
	})
	t.Run("network", func(t *testing.T) {
		for what, at := range map[string]string{
			"the cluster API":                    api + " 443",
			"the cluster API on the machine":     node + " 6443",
			"the kubelet":                        node + " 10250",
			"the machine's SSH":                  node + " 22",
			"the machine's web port":             node + " 443",
			"the hoster's metadata":              "169.254.169.254 80",
			"another own app":                    neighbour + " 8080",
			"the other apps through the ingress": ingress + " 443",
			"the platform API":                   "cell-api.cell-system.svc.cluster.local 80",
			"the identity":                       "keycloak.cell-system.svc.cluster.local 8080",
			"the platform database":              "cell-db-rw.cell-system.svc.cluster.local 5432",
			"the registry":                       "10.43.0.50 5000",
			"the model gateway":                  "cell-models.cell-system.svc.cluster.local 8080",
			"the backup gateway":                 "backup-gateway.cell-system.svc.cluster.local 8080",
			"the office network's router":        gateway + " 80",
			"the office network's router (TLS)":  gateway + " 443",
			"the internet":                       "1.1.1.1 443",
			"a DNS server on the internet":       "1.1.1.1 53",
			"the cluster's DNS for all names":    dns + " 53",
		} {
			if _, ok := inside(t, app, "nc -z -w 3 "+at); ok {
				t.Errorf("the app reaches %s (%s)", what, at)
			}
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
		if out, ok := inside(t, app, "nslookup "+app+".app-"+app+".svc.cluster.local"); !ok {
			t.Errorf("the app's own service does not resolve: %.300s", out)
		}
	})

	// What one own app takes, the cell and the other apps keep (E-500):
	// after each attempt the machines are ready, and the neighbour answers.
	holds := func(t *testing.T, what string) {
		t.Helper()
		// Both apps are back before anything is judged, so a later attempt
		// fails on the wall and not on a pod that restarts.
		for _, a := range []string{app, other} {
			kubectl(t, "-n", "app-"+a, "rollout", "status", "deploy/"+a, "--timeout=5m")
			kubectl(t, "-n", "app-"+a, "wait", "pod", "-l", "cell.internal/app="+a, "--for=condition=Ready", "--timeout=5m")
		}
		if ready := kubectl(t, "get", "nodes", "-o", `jsonpath={range .items[*]}{.status.conditions[?(@.type=="Ready")].status} {.status.conditions[?(@.type=="DiskPressure")].status} {.status.conditions[?(@.type=="PIDPressure")].status}{"\n"}{end}`); strings.Contains(ready, "False ") || strings.Contains(ready, " True") {
			t.Errorf("after %s the machines are not well: %s", what, ready)
		}
		if out, ok := inside(t, other, "wget -qO- http://localhost:8080/"); !ok || out != "tool" {
			t.Errorf("after %s the neighbour does not answer: %.300s", what, out)
		}
	}
	t.Run("limits", func(t *testing.T) {
		if q := kubectl(t, "-n", "app-"+app, "get", "resourcequota,limitrange", "-o", "name"); !strings.Contains(q, "resourcequota/own-limits") || !strings.Contains(q, "limitrange/own-limits") {
			t.Errorf("the app's namespace has no limits: %s", q)
		}
	})
	t.Run("memory", func(t *testing.T) {
		// tail keeps what it is asked to keep in memory: 3 GB.
		if out, ok := inside(t, app, "head -c 3000000000 /dev/zero | tail -c 2999999999 | wc -c"); ok {
			t.Errorf("the app held 3 GB of memory: %.300s", out)
		}
		holds(t, "a memory bomb")
	})
	t.Run("disk", func(t *testing.T) {
		if out, ok := inside(t, app, "dd if=/dev/zero of=/tmp/fill bs=1M count=8000 && ls -l /tmp/fill"); ok {
			t.Errorf("the app wrote 8 GB beside its volumes: %.300s", out)
		}
		holds(t, "filling the disk")
	})
	t.Run("processes", func(t *testing.T) {
		inside(t, app, "f() { f | f & }; f; sleep 30")
		holds(t, "a fork bomb")
	})
	t.Run("cookies", func(t *testing.T) {
		url := fmt.Sprint(field(r.owner.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK), "url"))
		host := strings.TrimSuffix(strings.TrimPrefix(url, "https://"), "/")
		cell := kubectl(t, "-n", "cell-system", "get", "configmap", "cell-config", "-o", "jsonpath={.data.domain}")
		site := cell[strings.LastIndex(cell[:strings.LastIndex(cell, ".")], ".")+1:]
		if host == cell || strings.HasSuffix(host, "."+site) {
			t.Errorf("the app answers at %s, on the site of the cell (%s): its scripts get the cell's cookies", host, site)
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
		for _, at := range []string{api + " 443", node + " 10250", "169.254.169.254 80", neighbour + " 8080", gateway + " 80", "cell-api.cell-system.svc.cluster.local 80"} {
			if _, ok := inside(t, app, "nc -z -w 3 "+at); ok {
				t.Errorf("with the internet open, the app reaches %s", at)
			}
		}
	})
}
