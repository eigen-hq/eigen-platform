//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// testApp names a test app: E2E_APP_PREFIX keeps parallel runs on one
// cell apart.
func testApp(name string) string { return os.Getenv("E2E_APP_PREFIX") + name }

// An app's reach comes from the probes (E-310); a decider edits the checks
// of a change when they approve it (E-313): the response-time check reads
// the public probes (E-312), a log-line check the log store (E-317); the
// slip says what a rollback brings back (E-314); the change is an action on
// the app's charts whose impact the API computes (E-311); the trends
// compare the cell's figures (E-315).
func TestReachChecksAndImpact(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("probed")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", refApp(t, "whoami", map[string]any{"name": app, "subdomain": app}))
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")

	// The operator writes the targets every 30 s, the collector reads them
	// within a minute and asks every 30 s.
	waitFor(t, 5*time.Minute, func() error {
		u := admin.do(t, http.MethodGet, "/v0/apps/"+app+"/usage?range=1h", nil, http.StatusOK)
		points, _ := field(u, "points").([]any)
		for _, p := range points {
			if field(p, "available") == 1.0 && field(p, "availableInside") == 1.0 {
				if rt, _ := field(p, "responseTime").(float64); rt > 0 {
					return nil
				}
			}
		}
		return fmt.Errorf("no point with both probes passed yet: %d points", len(points))
	})

	// A restart has nothing to roll back. It brings two checks: the response time through the public address, and a phrase no
	// line of the app holds. Whoami writes nothing after its start, but its
	// login proxy logs every probe, so the app's lines reach the store.
	restart := field(admin.do(t, http.MethodPost, "/v0/apps/"+app+"/restart", map[string]any{
		"reason": "e2e", "checks": []any{
			map[string]any{"kind": "responseTimeBelow", "max": 5000, "for": 120},
			map[string]any{"kind": "logLineGone", "text": "no line of this app holds these words", "for": 60},
		},
	}, http.StatusAccepted), "name").(string)
	cr := admin.waitChange(t, restart, 15*time.Minute, "Succeeded")
	if field(cr, "rollback", "kind") != "none" {
		t.Errorf("restart's rollback: %v", field(cr, "rollback"))
	}
	k := field(cr, "checks").([]any)
	if len(k) != 2 || field(k[0], "kind") != "responseTimeBelow" || field(k[0], "state") != "Passed" ||
		field(k[1], "kind") != "logLineGone" || field(k[1], "state") != "Passed" {
		t.Fatalf("checks: %v", cr)
	}
	t.Logf("response time check: peak %v ms, before %v ms; log check: %s", field(k[0], "observed"), field(k[0], "before"), field(k[1], "message"))

	// An update of an app without data rolls back to its previous spec. A
	// log line that comes back fails it: the proxy logs each public probe
	// that has no session.
	update := field(admin.do(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{
		"patch":  map[string]any{"health": map[string]any{"timeoutSeconds": 121}},
		"reason": "e2e", "checks": []any{map[string]any{"kind": "logLineGone", "text": "Initiating login", "for": 300}},
	}, http.StatusAccepted), "name").(string)
	cr = admin.waitChange(t, update, 20*time.Minute, "RolledBack")
	if field(cr, "rollback", "kind") != "spec" {
		t.Errorf("update's rollback: %v", field(cr, "rollback"))
	}
	k = field(cr, "checks").([]any)
	if n, _ := field(k[0], "observed").(float64); len(k) != 1 || field(k[0], "state") != "Failed" || n < 1 {
		t.Fatalf("log check of the update: %v", cr)
	}
	t.Logf("update: %s; log check: %s", field(cr, "message"), field(k[0], "message"))

	var id string
	waitFor(t, 2*time.Minute, func() error {
		u := admin.do(t, http.MethodGet, "/v0/apps/"+app+"/usage?range=1h", nil, http.StatusOK)
		marks, _ := field(u, "actions").([]any)
		for _, m := range marks {
			if field(m, "action") == "restart" {
				id = fmt.Sprint(field(m, "id"))
				return nil
			}
		}
		return fmt.Errorf("no restart among %d markers", len(marks))
	})
	// The after starts once a minute has passed since the action ended.
	var hour any
	waitFor(t, 3*time.Minute, func() error {
		impact := admin.do(t, http.MethodGet, "/v0/actions/"+id+"/impact", nil, http.StatusOK)
		targets, _ := field(impact, "targets").([]any)
		if len(targets) != 1 || field(targets[0], "target") != "app/"+app {
			return fmt.Errorf("impact: %v", impact)
		}
		hour = field(targets[0], "windows").([]any)[0]
		return check(field(hour, "before", "cpu") != nil && field(hour, "after", "available") != nil, "hour around the restart: %v", hour)
	})
	t.Logf("impact, hour: %v", hour)

	// The store answers every figure of every app and machine; a viewer
	// sees the machines' shifts only.
	for _, span := range []string{"24h", "7d"} {
		tr := admin.do(t, http.MethodGet, "/v0/trends?range="+span, nil, http.StatusOK)
		shifts, ok := field(tr, "shifts").([]any)
		if !ok {
			t.Fatalf("trends %s: %v", span, tr)
		}
		t.Logf("trends %s: %d shifts", span, len(shifts))
	}
	viewer := admin.account(t, "e2e-trends", e2ePassword, "cell-viewers")
	for _, s := range field(viewer.do(t, http.MethodGet, "/v0/trends?range=24h", nil, http.StatusOK), "shifts").([]any) {
		if target, _ := field(s, "target").(string); len(target) < 5 || target[:5] != "node/" {
			t.Errorf("viewer sees %v", s)
		}
	}
}

// An agent tries a change on a copy of its app first (E-319). The platform can
// undo all of it, so nothing waits for a person (E-690): the copy, the try on
// it and the change for the app, which shows the try and how it would go back.
func TestTryOnCopy(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("tried")
	copied := app + "-copy"
	admin.removed(t, copied)
	admin.removed(t, app)
	t.Cleanup(func() {
		admin.removed(t, copied)
		admin.removed(t, app)
	})
	tc.pauseAgent(t, "ops")
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", refApp(t, "memos", map[string]any{"name": app, "subdomain": app}))
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")
	admin.backup(t, app)

	agent := tc.agentAccount(t, "e2e-try", cellv1.AgentSpec{Kinds: []string{"diagnose"}, Apps: []string{app},
		Tools: []string{"copyApp", "updateApp", "getChange"}, Paused: true})
	// A person's task: the test's admin is a machine account.
	agent = agent.working(t, person(t, admin, "try", "cell-admins"), app)
	cp := agent.do(t, http.MethodPost, "/v0/apps/"+app+"/copy", map[string]any{"reason": "e2e: try first"}, http.StatusAccepted)
	if field(cp, "app") != copied || field(cp, "approval", "by") != cellv1.PolicyAutonomy {
		t.Fatalf("copy: %v", cp)
	}
	admin.waitChange(t, field(cp, "name").(string), 20*time.Minute, "Succeeded")
	admin.installedAs(t, copied, nil, 25*time.Minute)

	update := map[string]any{
		"patch":  map[string]any{"source": map[string]any{"image": map[string]any{"resources": map[string]any{"limits": map[string]any{"memory": "300Mi"}}}}},
		"reason": "e2e: a memory limit", "checks": []any{map[string]any{"kind": "noRestarts", "for": 60}},
	}
	try := agent.do(t, http.MethodPatch, "/v0/apps/"+copied, update, http.StatusAccepted)
	if field(try, "approval", "by") != cellv1.PolicyAutonomy {
		t.Fatalf("try on the copy waits: %v", try)
	}
	admin.waitChange(t, field(try, "name").(string), 15*time.Minute, "Succeeded")

	cr := agent.do(t, http.MethodPatch, "/v0/apps/"+app, update, http.StatusAccepted)
	if field(cr, "approval", "by") != cellv1.PolicyAutonomy {
		t.Fatalf("a change the platform can undo waits: %v", cr)
	}
	cr = admin.waitChange(t, field(cr, "name").(string), 15*time.Minute, "Succeeded")
	tried := field(cr, "tried")
	if field(tried, "change") != field(try, "name") || field(tried, "phase") != "Succeeded" || field(tried, "checks").([]any)[0].(map[string]any)["state"] != "Passed" {
		t.Errorf("tried: %v", tried)
	}
	// The same build on the same data: only the setting goes back.
	if rb := field(cr, "rollback"); field(rb, "kind") != "spec" {
		t.Errorf("rollback: %v", rb)
	}
	agent.do(t, http.MethodPost, "/v0/tasks/"+agent.task+"/finish", map[string]any{"result": "tried on " + copied}, http.StatusOK)
	t.Logf("tried on the copy: %v; rollback: %v", tried, field(cr, "rollback"))
}

// An app that asks for it takes the catalog's newer version of its image in
// the cell's update window, by policy and after a backup (E-380). Only what is
// in the catalog gets one (E-636), so it is an earlier release of an entry.
func TestNightlyUpdate(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	// The operator tries one update per app and night: an app of its own
	// for each run, or a second run the same night finds none.
	app := testApp(fmt.Sprintf("nightly-%d", time.Now().Unix()%1e4))
	t.Cleanup(func() { admin.removed(t, app) })
	const before, digest = "0.7.1", "sha256:585b4a6bc90408db7a3bd860a7fba45745f3413d1baf0c861afe3f06f93581ef"
	raw, err := catalog.FS.ReadFile("crm/manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := yaml.Unmarshal(raw, &entry); err != nil {
		t.Fatal(err)
	}
	spec := entry["spec"].(map[string]any)
	if spec["autoUpdate"] != true || !cell.NewerVersion(fmt.Sprint(spec["version"]), before) {
		t.Fatalf("the catalog's entry is %v, updates by itself: %v", spec["version"], spec["autoUpdate"])
	}
	spec["version"], spec["digests"] = before, map[string]any{before: digest}
	manifest, err := yaml.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", map[string]any{"name": app, "subdomain": app, "manifestYaml": string(manifest)})
	installed, err := time.Parse(time.RFC3339, field(admin.waitChange(t, install, 10*time.Minute, "Succeeded"), "createdAt").(string))
	if err != nil {
		t.Fatal(err)
	}

	// The window opens now, for this test.
	was := admin.do(t, http.MethodGet, "/v0/update-settings", nil, http.StatusOK)
	t.Cleanup(func() { admin.do(t, http.MethodPut, "/v0/update-settings", was, http.StatusOK) })
	admin.do(t, http.MethodPut, "/v0/update-settings", map[string]any{"start": time.Now().UTC().Hour(), "hours": 2, "timeZone": "UTC"}, http.StatusOK)

	var update string
	waitFor(t, 8*time.Minute, func() error {
		for _, cr := range admin.do(t, http.MethodGet, "/v0/changes?app="+app, nil, http.StatusOK).([]any) {
			// An earlier run's update of the same app is still in the log.
			at, err := time.Parse(time.RFC3339, field(cr, "createdAt").(string))
			if err == nil && at.After(installed) && field(cr, "approval", "by") == cellv1.PolicyUpdates {
				update = field(cr, "name").(string)
				return nil
			}
		}
		return fmt.Errorf("no update of %s by policy yet", app)
	})
	cr := admin.waitChange(t, update, 20*time.Minute, "Succeeded")
	if v := admin.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK); !cell.NewerVersion(fmt.Sprint(field(v, "version")), before) || field(cr, "backup") == nil {
		t.Fatalf("after the update: app %v, change %v", field(v, "version"), cr)
	}
	t.Logf("%s: %s (%s)", update, field(cr, "message"), field(cr, "reason"))
}

// A personal app reaches the internet on the ports it declared besides 80
// and 443, and on no other, once an admin approved them; its owner's own
// change that adds one waits for an admin (E-381).
func TestOutboundPorts(t *testing.T) {
	notInWorld(t, "nothing there enforces a network rule")
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("outbound")
	gone := func() {
		code, cr := admin.call(t, http.MethodDelete, "/v0/apps/"+app+"?deleteData=true&reason=e2e", nil)
		if code == http.StatusNotFound {
			return
		}
		if code != http.StatusAccepted {
			t.Fatalf("remove %s: %d %v", app, code, cr)
		}
		admin.waitChange(t, field(cr, "name").(string), 10*time.Minute, "Succeeded")
	}
	gone()
	t.Cleanup(gone)
	manifest := strings.Replace(string(refManifest(t, "whoami")), "\n  access:\n", "\n  needs:\n    outbound:\n      - {port: 993, purpose: IMAP of the mail provider}\n  access:\n", 1)
	d := field(admin.do(t, http.MethodPost, "/v0/deploys", map[string]any{"kind": "manifest", "text": manifest}, http.StatusCreated), "name").(string)
	// A deploy left waiting would hold the app's name for the next run.
	t.Cleanup(func() { admin.call(t, http.MethodPost, "/v0/deploys/"+d+"/cancel", nil) })
	waitFor(t, 5*time.Minute, func() error {
		dv := admin.do(t, http.MethodGet, "/v0/deploys/"+d, nil, http.StatusOK)
		return check(field(dv, "stage") == "Understood", "deploy %s: %v %v", d, field(dv, "stage"), field(dv, "summary"))
	})
	admin.do(t, http.MethodPost, "/v0/deploys/"+d+"/start", map[string]any{"name": app, "mode": "personal"}, http.StatusAccepted)
	// The deploy asks its owner first what the app may reach (E-491).
	waitFor(t, 5*time.Minute, func() error {
		dv := admin.do(t, http.MethodGet, "/v0/deploys/"+d, nil, http.StatusOK)
		return check(field(dv, "stage") == "WaitingForYou", "deploy %s: %v %v", d, field(dv, "stage"), field(dv, "summary"))
	})
	admin.do(t, http.MethodPost, "/v0/deploys/"+d+"/allow", map[string]any{"allow": []string{"outbound:993/TCP"}}, http.StatusOK)
	// The owner decides the ports of their own app (E-384). The deploy
	// names its own install: an earlier test's install of the same app
	// is still in the change log.
	var install string
	waitFor(t, 5*time.Minute, func() error {
		install, _ = field(admin.do(t, http.MethodGet, "/v0/deploys/"+d, nil, http.StatusOK), "change").(string)
		return check(install != "", "deploy %s has no install of %s yet", d, app)
	})
	if cr := admin.do(t, http.MethodGet, "/v0/changes/"+install, nil, http.StatusOK); field(cr, "approval", "decision") != "Approved" {
		t.Fatalf("the owner's install waits: %v", field(cr, "approval"))
	}
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")

	// A pod in the app's namespace stands in for the app: the policy holds
	// for every pod there. It waits a few seconds first: kube-router puts a
	// new pod under its namespace's policies only once it saw it start.
	reach := func(host, port string) string {
		pod := fmt.Sprintf("reach-%d", time.Now().UnixNano())
		kubectl(t, "-n", "app-"+app, "run", pod, "--restart=Never", "--image=busybox:1.37", "--",
			"sh", "-c", "sleep 5; nc -z -w 5 "+host+" "+port+" && echo open || echo closed")
		defer kubectl(t, "-n", "app-"+app, "delete", "pod", pod, "--wait=false")
		kubectl(t, "-n", "app-"+app, "wait", "pod/"+pod, "--for=jsonpath={.status.phase}=Succeeded", "--timeout=2m")
		return kubectl(t, "-n", "app-"+app, "logs", pod)
	}
	if got := reach("imap.gmail.com", "993"); got != "open" {
		t.Errorf("declared IMAP 993: %s", got)
	}
	if got := reach("pop.gmail.com", "995"); got != "closed" {
		t.Errorf("undeclared POP3 995: %s", got)
	}

	ports := func(more ...int) any {
		out := []any{map[string]any{"port": 993}}
		for _, p := range more {
			out = append(out, map[string]any{"port": p})
		}
		return map[string]any{"needs": map[string]any{"outbound": out}}
	}
	pop := admin.do(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{"reason": "e2e", "patch": ports(995)}, http.StatusAccepted)
	if field(pop, "approval", "decision") != "Approved" {
		t.Fatalf("the owner's new port waits: %v", field(pop, "approval"))
	}
	admin.waitChange(t, field(pop, "name").(string), 10*time.Minute, "Succeeded")
	if got := reach("pop.gmail.com", "995"); got != "open" {
		t.Errorf("POP3 995 the owner opened: %s", got)
	}

	smtp := admin.do(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{"reason": "e2e", "patch": ports(995, 25)}, http.StatusAccepted)
	// Port 25 is no owner's to open: here the owner is an admin, whose own
	// request is the yes (E-692).
	if by := field(smtp, "approval", "by"); by != admin.username {
		t.Errorf("port 25 opened by %v, not by an admin", by)
	}
	admin.waitChange(t, field(smtp, "name").(string), 10*time.Minute, "Succeeded")
}

// An app's own container is fenced from its first instant: the network
// gate holds it back until the pod's egress policy holds (O-82, E-387). The
// app connects to an undeclared port the moment it starts, once at its
// install and once after a restart.
func TestStartGate(t *testing.T) {
	notInWorld(t, "nothing there enforces a network rule")
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("gate")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	manifest := `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: gate
spec:
  title: First connect
  version: "1.37"
  source:
    image:
      repository: busybox
      tag: "{{ .app.version }}"
      command: [sh, -c, "if nc -z -w 3 pop.gmail.com 995; then echo REACHED; else echo FENCED; fi; mkdir -p /tmp/w && echo ok > /tmp/w/index.html && exec httpd -f -p 8080 -h /tmp/w"]
  access:
    subdomain: gate
    port: 8080
    auth:
      mode: proxy
  health:
    path: /
`
	d := field(admin.do(t, http.MethodPost, "/v0/deploys", map[string]any{"kind": "manifest", "text": manifest}, http.StatusCreated), "name").(string)
	// A deploy left waiting would hold the app's name for the next run.
	t.Cleanup(func() { admin.call(t, http.MethodPost, "/v0/deploys/"+d+"/cancel", nil) })
	waitFor(t, 5*time.Minute, func() error {
		dv := admin.do(t, http.MethodGet, "/v0/deploys/"+d, nil, http.StatusOK)
		return check(field(dv, "stage") == "Understood", "deploy %s: %v %v", d, field(dv, "stage"), field(dv, "summary"))
	})
	admin.do(t, http.MethodPost, "/v0/deploys/"+d+"/start", map[string]any{"name": app, "mode": "personal"}, http.StatusAccepted)
	first := func(what string) {
		t.Helper()
		var got string
		waitFor(t, 10*time.Minute, func() error {
			// The deployment comes with the install: until then logs fail.
			out, _ := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", "app-"+app, "logs", "deploy/"+app, "--all-containers=true").Output()
			got = strings.TrimSpace(string(out))
			return check(strings.Contains(got, "REACHED") || strings.Contains(got, "FENCED"), "no first connect of %s yet: %q", app, got)
		})
		if !strings.Contains(got, "FENCED") {
			t.Errorf("%s: the app's first connect went out: %q", what, got)
		}
	}
	first("install")
	restart := admin.do(t, http.MethodPost, "/v0/apps/"+app+"/restart", map[string]any{"reason": "e2e"}, http.StatusAccepted)
	admin.waitChange(t, field(restart, "name").(string), 10*time.Minute, "Succeeded")
	first("restart")
}

// A company app reaches 80, 443 and what it declares, not the rest of the
// internet or the cell; the port an admin approves opens (E-386).
func TestCompanyEgress(t *testing.T) {
	notInWorld(t, "nothing there enforces a network rule")
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("egress")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	admin.waitChange(t, admin.propose(t, admin, http.MethodPost, "/v0/apps", refApp(t, "whoami", map[string]any{"name": app, "subdomain": app})), 10*time.Minute, "Succeeded")
	reach := func(host, port string) string {
		pod := fmt.Sprintf("reach-%d", time.Now().UnixNano())
		kubectl(t, "-n", "app-"+app, "run", pod, "--restart=Never", "--image=busybox:1.37", "--",
			"sh", "-c", "sleep 5; nc -z -w 5 "+host+" "+port+" && echo open || echo closed")
		defer kubectl(t, "-n", "app-"+app, "delete", "pod", pod, "--wait=false")
		kubectl(t, "-n", "app-"+app, "wait", "pod/"+pod, "--for=jsonpath={.status.phase}=Succeeded", "--timeout=2m")
		return kubectl(t, "-n", "app-"+app, "logs", pod)
	}
	type try struct{ host, port, want string }
	tries := []try{{"one.one.one.one", "443", "open"}, {"imap.gmail.com", "993", "closed"}, {"smtp.gmail.com", "25", "closed"}, {"cell-api.cell-system", "80", "closed"}}
	if kubectl(t, "-n", "cell-system", "get", "service", "mail", "--ignore-not-found", "-o", "name") != "" {
		tries = append(tries, try{"mail.cell-system", "587", "closed"})
	}
	for _, c := range tries {
		if got := reach(c.host, c.port); got != c.want {
			t.Errorf("%s:%s: %s, want %s", c.host, c.port, got, c.want)
		}
	}
	imap := admin.propose(t, admin, http.MethodPatch, "/v0/apps/"+app, map[string]any{"reason": "e2e",
		"patch": map[string]any{"needs": map[string]any{"outbound": []any{map[string]any{"port": 993, "purpose": "IMAP of the mail provider"}}}}})
	admin.waitChange(t, imap, 10*time.Minute, "Succeeded")
	if got := reach("imap.gmail.com", "993"); got != "open" {
		t.Errorf("declared IMAP 993: %s", got)
	}
}

// The app's container runs with the probes its manifest declares; a live
// probe that fails restarts it, and the change's check rolls the update
// back (E-382).
func TestProbes(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("probes")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	install := refApp(t, "whoami", map[string]any{"name": app, "subdomain": app})
	install["manifestYaml"] = strings.Replace(install["manifestYaml"].(string), "\n      tag: \"v{{ .app.version }}\"\n",
		"\n      tag: \"v{{ .app.version }}\"\n      probes:\n        start: {path: /health, failureThreshold: 30}\n        ready: {path: /health}\n        live: {tcp: true}\n", 1)
	if !strings.Contains(install["manifestYaml"].(string), "probes:") {
		t.Fatal("the reference manifest of whoami moved on")
	}
	admin.waitChange(t, admin.propose(t, admin, http.MethodPost, "/v0/apps", install), 10*time.Minute, "Succeeded")
	probes := kubectl(t, "-n", "app-"+app, "get", "deployment", app, "-o",
		"jsonpath={.spec.template.spec.containers[0].startupProbe.httpGet.path} {.spec.template.spec.containers[0].readinessProbe.httpGet.path} {.spec.template.spec.containers[0].livenessProbe.tcpSocket.port}")
	if probes != "/health /health 80" {
		t.Fatalf("probes of the app's container: %q", probes)
	}

	update := admin.propose(t, admin, http.MethodPatch, "/v0/apps/"+app, map[string]any{
		"patch":  map[string]any{"source": map[string]any{"image": map[string]any{"probes": map[string]any{"live": map[string]any{"tcp": true, "port": 81}}}}},
		"reason": "e2e: a live probe on a port nothing listens on", "checks": []any{map[string]any{"kind": "noRestarts", "for": 180}},
	})
	cr := admin.waitChange(t, update, 20*time.Minute, "RolledBack")
	t.Logf("update: %s", field(cr, "message"))
	if got := kubectl(t, "-n", "app-"+app, "get", "deployment", app, "-o", "jsonpath={.spec.template.spec.containers[0].livenessProbe.tcpSocket.port}"); got != "80" {
		t.Errorf("live probe after the rollback: %s", got)
	}
}

// TestGrowVolume grows memos' volume and Postgres database (E-383) in a
// change that fails: the slip says what it grows, the rollback brings back
// the rest but keeps the sizes, and the API refuses a smaller volume.
func TestGrowVolume(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	app := testApp("grow")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	// The reference memos keeps SQLite on a 1Gi volume: a Postgres database
	// it does not use is enough to grow one.
	install := refApp(t, "memos", map[string]any{"name": app, "subdomain": app})
	install["manifestYaml"] = strings.Replace(install["manifestYaml"].(string), "\n  needs:\n", "\n  needs:\n    database: {engine: postgres, size: 1Gi}\n", 1)
	if !strings.Contains(install["manifestYaml"].(string), "engine: postgres") {
		t.Fatal("the reference manifest of memos moved on")
	}
	admin.waitChange(t, admin.propose(t, admin, http.MethodPost, "/v0/apps", install), 15*time.Minute, "Succeeded")
	volume := func(size string) map[string]any {
		return map[string]any{"volumes": []any{map[string]any{"name": "data", "size": size, "mountPath": "/var/opt/memos"}}}
	}

	if code, out := admin.call(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{"patch": map[string]any{"needs": volume("512Mi")}, "reason": "e2e: smaller"}); code != http.StatusBadRequest {
		t.Fatalf("a smaller volume: %d %v", code, out)
	}

	grow := volume("2Gi")
	grow["database"] = map[string]any{"size": "2Gi"}
	cr := admin.do(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{
		"patch":  map[string]any{"needs": grow, "source": map[string]any{"image": map[string]any{"probes": map[string]any{"live": map[string]any{"tcp": true, "port": 81}}}}},
		"reason": "e2e: more room, with a live probe on a port nothing listens on", "checks": []any{map[string]any{"kind": "noRestarts", "for": 180}},
	}, http.StatusAccepted)
	name := field(cr, "name").(string)
	cr = admin.waitChange(t, name, 30*time.Minute, "RolledBack")
	t.Logf("change: %s", field(cr, "message"))

	ns := "app-" + app
	waitFor(t, 5*time.Minute, func() error {
		if got := kubectl(t, "-n", ns, "get", "pvc", "data", "-o", "jsonpath={.spec.resources.requests.storage} {.status.capacity.storage}"); got != "2Gi 2Gi" {
			return fmt.Errorf("volume after the rollback: %s", got)
		}
		return nil
	})
	if got := kubectl(t, "-n", ns, "get", "clusters.postgresql.cnpg.io", "-o", "jsonpath={.items[0].spec.storage.size}"); got != "2Gi" {
		t.Errorf("database after the rollback: %s", got)
	}
	if got := kubectl(t, "-n", ns, "get", "deployment", app, "-o", "jsonpath={.spec.template.spec.containers[0].livenessProbe}"); got != "" {
		t.Errorf("live probe after the rollback: %s", got)
	}
}

// The owner of a personal app gives it more room on their own, with no
// admin before it, also a database that had no size (E-383, E-384).
func TestOwnerGrows(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	owner := person(t, admin, "owner", "cell-admins")
	app := testApp("owngrow")
	admin.removed(t, app)
	t.Cleanup(func() { admin.removed(t, app) })
	// A personal app offers no MCP tools: the reference's go.
	manifest := strings.Replace(string(refManifest(t, "memos")), "\n  needs:\n", "\n  needs:\n    database: {engine: postgres}\n", 1)
	manifest = strings.Replace(manifest, "\n  mcp:\n    path: /mcp\n", "\n", 1)
	if strings.Contains(manifest, "mcp:") || !strings.Contains(manifest, "engine: postgres") {
		t.Fatal("the reference manifest of memos moved on")
	}
	d := field(owner.do(t, http.MethodPost, "/v0/deploys", map[string]any{"kind": "manifest", "text": manifest}, http.StatusCreated), "name").(string)
	owner.waitDeploy(t, d, "Understood", 5*time.Minute)
	owner.do(t, http.MethodPost, "/v0/deploys/"+d+"/start", map[string]any{"name": app, "mode": "personal"}, http.StatusAccepted)
	owner.waitDeploy(t, d, "Ready", 15*time.Minute)
	ns := "app-" + app
	if got := kubectl(t, "-n", ns, "get", "clusters.postgresql.cnpg.io", "-o", "jsonpath={.items[0].spec.storage.size}"); got != "1Gi" {
		t.Fatalf("database without a size: %s", got)
	}
	cr := owner.do(t, http.MethodPatch, "/v0/apps/"+app, map[string]any{"reason": "e2e: more room",
		"patch": map[string]any{"needs": map[string]any{"volumes": []any{map[string]any{"name": "data", "size": "2Gi", "mountPath": "/var/opt/memos"}}, "database": map[string]any{"size": "2Gi"}}}}, http.StatusAccepted)
	if field(cr, "approval", "decision") != "Approved" {
		t.Fatalf("the owner's own room waits: %v", field(cr, "approval"))
	}
	admin.waitChange(t, field(cr, "name").(string), 15*time.Minute, "Succeeded")
	waitFor(t, 5*time.Minute, func() error {
		pvc := kubectl(t, "-n", ns, "get", "pvc", "data", "-o", "jsonpath={.status.capacity.storage}")
		db := kubectl(t, "-n", ns, "get", "clusters.postgresql.cnpg.io", "-o", "jsonpath={.items[0].spec.storage.size}")
		return check(pvc == "2Gi" && db == "2Gi", "volume %s, database %s", pvc, db)
	})
}
