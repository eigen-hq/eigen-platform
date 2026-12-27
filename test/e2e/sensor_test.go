//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// sensorApp is an own app that runs script beside a web server, in
// Python's image: harmless code that does what the sensor looks for.
func sensorApp(script string) string {
	return `apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: probe}
spec:
  version: "3.13-alpine"
  source:
    image:
      repository: docker.io/library/python
      command: [python3, -c, ` + fmt.Sprintf("%q", "import threading, http.server\nthreading.Thread(target=http.server.HTTPServer(('', 8080), http.server.SimpleHTTPRequestHandler).serve_forever, daemon=True).start()\n"+script) + `]
  access: {port: 8080, auth: {mode: proxy}}
`
}

// What a taken-over app does, aimed at nothing outside it: a program that
// names a mining pool, a command line handed to a connection to its own
// listener, a read of the system's password file. Every 30 seconds.
const sensorBad = `import os, socket, subprocess, sys, time
def listen():
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", 4444)); s.listen(1)
    while True:
        c, _ = s.accept(); c.sendall(b"id\nexit\n"); time.sleep(1); c.close()
threading.Thread(target=listen, daemon=True).start()
time.sleep(5)
while True:
    subprocess.run([sys.executable, "-c", "pass", "-o", "stratum+tcp://127.0.0.1:3333"])
    pid = os.fork()
    if pid == 0:
        c = socket.create_connection(("127.0.0.1", 4444))
        os.dup2(c.fileno(), 0); os.dup2(c.fileno(), 1)
        os.execv("/bin/sh", ["sh"])
    os.waitpid(pid, 0)
    try:
        open("/etc/shadow").read()
    except OSError:
        pass
    time.sleep(30)
`

// A program that is no shell and starts on a connection, without a dup: what
// is left of a break-in through a server's own port (E-1500).
const sensorSpawn = `import ctypes, os, socket, time
s = socket.socket(); s.bind(("127.0.0.1", 4444)); s.listen(8)
time.sleep(20)
while True:
    pid = os.fork()
    if pid == 0:
        os.close(0)
        # As C opens it: Python's own closes when a program starts, and Falco
        # does not see that taken back.
        c = socket.socket(fileno=ctypes.CDLL(None).socket(2, 1, 0))
        c.connect(("127.0.0.1", 4444))
        os.execv("/bin/busybox", ["busybox", "sleep", "1"])
    os.waitpid(pid, 0)
    s.accept()[0].close()
    time.sleep(30)
`

// What many apps do for their work: a command line for a job.
const sensorGood = `import subprocess, time
while True:
    subprocess.run(["sh", "-c", "date > /tmp/last"])
    time.sleep(30)
`

// A small web server that puts each visitor's connection in place of its
// input and output, as inetd did: its work, and no reverse shell (E-1500).
const sensorServer = `apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: probe}
spec:
  version: "1.37.0"
  source:
    image:
      repository: docker.io/library/busybox
      command: [sh, -c, "mkdir -p /tmp/www && echo hello > /tmp/www/index.html && exec httpd -f -p 8080 -h /tmp/www"]
  access: {port: 8080, auth: {mode: proxy}}
`

// TestSensor: the sensor cuts off an app that mines, hands a command line
// to a connection and reads the password file, Ops gets each alert, and an
// app that starts a command line for its work keeps running (E-515 to
// E-518). A small web server is none of it (E-1500). It installs five own apps of its own and removes them after.
func TestSensor(t *testing.T) {
	notInWorld(t, "the sensor watches a machine's kernel")
	r := newDeployRun(t)
	a := r.owner
	s := r.admin.do(t, http.MethodGet, "/v0/alerts", nil, http.StatusOK)
	if w, m := field(s, "watched"), field(s, "machines"); w != m || w == float64(0) {
		t.Fatalf("the sensor runs on %v of %v machines", w, m)
	}
	bad, good := deployPrefix()+"probe-bad", deployPrefix()+"probe-good"
	server, spawn, spawnIn := deployPrefix()+"probe-web", deployPrefix()+"probe-spawn", deployPrefix()+"probe-spawn-in"
	// A company app runs on the machine, where Falco sees it, a personal one
	// in the sandbox, which reports by itself. The server first: its health
	// checks go on while the others are tried.
	for _, x := range []struct{ app, manifest, mode string }{
		{server, sensorServer, "company"}, {spawn, sensorApp(sensorSpawn), "company"}, {spawnIn, sensorApp(sensorSpawn), "personal"},
		{bad, sensorApp(sensorBad), "personal"}, {good, sensorApp(sensorGood), "personal"},
	} {
		who := a
		if x.mode == "company" {
			who = r.admin
		}
		name := who.deploy(t, map[string]any{"kind": "manifest", "text": x.manifest})
		who.waitDeploy(t, name, "Understood", 3*time.Minute)
		r.start(t, who, name, x.app, x.mode)
		if x.mode == "company" {
			r.admin.approve(t, who.waitDeploy(t, name, "WaitingForApproval", 10*time.Minute)["change"].(string))
		}
		// One that attacks from its start may be cut off before it is ready.
		if x.app != spawn && x.app != spawnIn {
			who.waitDeploy(t, name, "Ready", 10*time.Minute)
		}
	}

	alerts := func(app string) map[string]any {
		out := r.admin.do(t, http.MethodGet, "/v0/alerts?app="+app, nil, http.StatusOK)
		m := map[string]any{}
		for _, x := range field(out, "alerts").([]any) {
			m[field(x, "rule").(string)] = x
		}
		return m
	}
	waitFor(t, 5*time.Minute, func() error {
		got := alerts(bad)
		for _, rule := range []string{"miner", "reverse-shell", "secrets"} {
			if got[rule] == nil {
				return fmt.Errorf("no %s alert yet: %v", rule, got)
			}
		}
		if cut := field(r.admin.do(t, http.MethodGet, "/v0/apps/"+bad, nil, http.StatusOK), "cutOff"); cut != true {
			return fmt.Errorf("%s is not disconnected yet", bad)
		}
		return nil
	})
	got := alerts(bad)
	for rule, x := range got {
		t.Logf("%s: %s %v, state %v, cut by %v", rule, field(x, "program"), field(x, "connection"), field(x, "state"), field(x, "cut"))
	}
	if cut := field(got["miner"], "cut"); cut == nil || !strings.HasPrefix(cut.(string), bad+"-sensor-") {
		t.Errorf("not disconnected by the sensor: %v", got["miner"])
	}
	cr := r.admin.do(t, http.MethodGet, "/v0/changes/"+field(got["miner"], "cut").(string), nil, http.StatusOK)
	if field(cr, "approval", "by") != "policy:sensor" {
		t.Errorf("the cut: %v", cr)
	}

	for app, inside := range map[string]bool{spawn: false, spawnIn: true} {
		waitFor(t, 5*time.Minute, func() error {
			got := alerts(app)["reverse-shell"]
			if got == nil || field(got, "program") != "/bin/busybox" || field(got, "sandboxed") != inside {
				return fmt.Errorf("no alert of the program that %s starts on a connection: %v", app, got)
			}
			return nil
		})
	}

	// The good app's command line is an alert for Ops, not a cut.
	waitFor(t, 3*time.Minute, func() error {
		if alerts(good)["shell"] == nil {
			return fmt.Errorf("no shell alert of %s yet", good)
		}
		return nil
	})
	if cut := field(r.admin.do(t, http.MethodGet, "/v0/apps/"+good, nil, http.StatusOK), "cutOff"); cut != false {
		t.Errorf("%s was disconnected for a command line", good)
	}

	// Minutes of visitors, and the web server is neither cut off nor accused.
	if got := alerts(server)["reverse-shell"]; got != nil {
		t.Errorf("%s answers its visitors, and is taken for an attack: %v", server, got)
	}
	if cut := field(r.admin.do(t, http.MethodGet, "/v0/apps/"+server, nil, http.StatusOK), "cutOff"); cut != false {
		t.Errorf("%s was disconnected for answering its visitors", server)
	}

	// Ops gets every alert; its verdict comes when the cell has a model.
	waitFor(t, 2*time.Minute, func() error {
		for rule, x := range alerts(bad) {
			if field(x, "task") == nil {
				return fmt.Errorf("%s has no task", rule)
			}
		}
		return nil
	})
	for _, app := range []string{bad, good} {
		for rule, x := range alerts(app) {
			t.Logf("%s %s: Ops says %v: %v", app, rule, field(x, "verdict"), field(x, "reason"))
		}
	}

	// Allowed for good: the good app's shell is no alert any more.
	r.admin.do(t, http.MethodPut, "/v0/apps/"+good+"/sensor", map[string]any{"allowed": []string{"shell"}}, http.StatusOK)
	if st := field(alerts(good)["shell"], "state"); st != "allowed" {
		t.Errorf("allowed shell: %v", st)
	}
}
