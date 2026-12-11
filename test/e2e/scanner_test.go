//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// scanClient is an app that has the files people give it checked. It packs
// the EICAR test file, which is harmless and made for this, into an archive
// of its own content, so a release here is for this run's archive alone.
const scanClient = `
import io, os, socket, struct, sys, zipfile
do, mark = sys.argv[1:3]
host = os.environ["CLAMAV_HOST"]
eicar = r"X5O!P%@AP[4\PZX54(P^)7CC)7}$EICAR-STANDARD-" + "ANTIVIRUS-TEST-FILE!$H+H*"
b = io.BytesIO()
with zipfile.ZipFile(b, "w") as z:
    z.writestr(zipfile.ZipInfo("mark.txt"), mark)
    if do != "clean": z.writestr(zipfile.ZipInfo("eicar.com"), eicar)
data = b.getvalue()
def talk(port, raw, to=host):
    s = socket.create_connection((to, port), timeout=15)
    s.settimeout(120)
    s.sendall(raw)
    s.shutdown(socket.SHUT_WR)
    out = b""
    while (p := s.recv(4096)): out += p
    return out.decode(errors="replace")
if do == "shutdown":
    print(talk(int(os.environ["CLAMAV_PORT"]), b"zSHUTDOWN\0"))
elif do == "engine":
    try: print("reached", talk(3310, b"zPING\0", host.replace("cell-scan", "cell-scan-engine", 1)))
    except OSError as e: print("blocked", e)
elif do == "stream":
    print(talk(int(os.environ["CLAMAV_PORT"]), b"zINSTREAM\0" + struct.pack(">I", len(data)) + data + struct.pack(">I", 0)))
else:
    head = b"PUT /Offers/" + mark.encode() + b".zip HTTP/1.1\r\nHost: files\r\n\r\n"
    print(talk(1344, b"REQMOD icap://%s/scan ICAP/1.0\r\nHost: scan\r\nAllow: 204\r\nConnection: close\r\nX-Client-Username: anna\r\nEncapsulated: req-hdr=0, req-body=%d\r\n\r\n%s%x\r\n%s\r\n0\r\n\r\n"
        % (host.encode(), len(head), head, len(data), data)))
`

// TestMalwareScanner: an app with needs.malwareScan has files checked over
// ICAP and clamd's protocol and can do nothing else to the scanner; the
// find names the file, its person and the app; a release lets exactly this
// content pass, and a deletion stops it again (E-470, E-471).
func TestMalwareScanner(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app = "t-scan"
	manifest := strings.Replace(mailApp(app, "needs: {malwareScan: true}"), "      command:", `      env:
        - {name: CLAMAV_HOST, value: "{{ .malwareScan.host }}"}
        - {name: CLAMAV_PORT, value: "{{ .malwareScan.clamdPort }}"}
      command:`, 1)
	admin.testApp(t, app, manifest, 10*time.Minute)

	quarantine := func() any { return admin.do(t, http.MethodGet, "/v0/quarantine", nil, http.StatusOK) }
	started := time.Now()
	forced := false
	waitFor(t, 20*time.Minute, func() error {
		s := field(quarantine(), "scanner")
		if field(s, "phase") == "noRoom" && !forced {
			t.Logf("no room: needs %v, %v has %v: %v; started anyway", field(s, "need"), field(s, "machine"), field(s, "free"), field(s, "why"))
			forced = true
			admin.do(t, http.MethodPut, "/v0/malware/scanner", map[string]any{"mode": "on"}, http.StatusOK)
			t.Cleanup(func() {
				admin.do(t, http.MethodPut, "/v0/malware/scanner", map[string]any{"mode": "auto"}, http.StatusOK)
			})
		}
		return check(field(s, "phase") == "on" && field(s, "checking") == true, "the scanner is %v: %v", field(s, "phase"), field(s, "why"))
	})
	s := field(quarantine(), "scanner")
	t.Logf("on after %s: %v, signatures %v of %v", time.Since(started).Round(time.Second), field(s, "engine"), field(s, "signatures"), field(s, "signaturesAt"))

	mark := fmt.Sprintf("e2e-%d", time.Now().Unix())
	// The scanner's front learns from a mounted file that checks are on,
	// within a minute or two.
	ask := func(do string) string {
		return kubectl(t, "-n", "app-"+app, "exec", "deploy/"+app, "--", "python3", "-c", scanClient, do, mark)
	}
	waitFor(t, 3*time.Minute, func() error {
		out := ask("icap")
		return check(strings.HasPrefix(out, "ICAP/1.0 200 ") && strings.Contains(out, "X-Virus-ID: "), "the infected file over ICAP: %q", out)
	})
	if out := ask("clean"); !strings.HasPrefix(out, "ICAP/1.0 204 ") {
		t.Errorf("a clean file: %q", out)
	}
	if out := ask("stream"); !strings.Contains(out, " FOUND") {
		t.Errorf("the infected file over clamd's protocol: %q", out)
	}
	if out := ask("shutdown"); !strings.Contains(out, "UNKNOWN COMMAND") {
		t.Errorf("SHUTDOWN: %q", out)
	}
	if out := ask("engine"); !strings.HasPrefix(out, "blocked") {
		t.Errorf("an app reaches the engine itself: %q", out)
	}

	find := func() any {
		for _, f := range field(quarantine(), "finds").([]any) {
			if field(f, "app") == app && field(f, "path") == "Offers/"+mark+".zip" {
				return f
			}
		}
		t.Fatalf("no find of %s", mark)
		return nil
	}
	f := find()
	t.Logf("the find: %v", f)
	if field(f, "user") != "anna" || field(f, "state") != "held" || field(f, "kept") != true || field(f, "title") != "Mailbox test" {
		t.Errorf("the find: %v", f)
	}
	path := "/v0/quarantine/" + field(f, "id").(string)
	if code, _ := admin.call(t, http.MethodGet, path+"/content", nil); code != http.StatusConflict {
		t.Errorf("the content of a held file: HTTP %d", code)
	}
	admin.do(t, http.MethodPost, path+"/release", nil, http.StatusOK)
	if out := ask("icap"); !strings.HasPrefix(out, "ICAP/1.0 204 ") {
		t.Errorf("after the release: %q", out)
	}
	admin.do(t, http.MethodDelete, path, nil, http.StatusOK)
	if out := ask("icap"); !strings.HasPrefix(out, "ICAP/1.0 200 ") {
		t.Errorf("after the deletion: %q", out)
	}
	for _, f := range field(quarantine(), "finds").([]any) {
		if field(f, "app") == app && field(f, "state") == "held" {
			admin.do(t, http.MethodDelete, "/v0/quarantine/"+field(f, "id").(string), nil, http.StatusOK)
		}
	}
	// Whether mail is held back: TestLiveScanner (internal/stalwart).
	t.Logf("the engine's memory: %s bytes", kubectl(t, "-n", "cell-system", "exec", "deploy/cell-scan-engine", "-c", "clamd", "--", "cat", "/sys/fs/cgroup/memory.current"))
}
