package api

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An admin takes the emergency sheet out of the cell (E-905); its code
// gives the installer of a new cell, through the installer's own reader,
// every line the API packed.
func TestEmergencySheet(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	status := func(changed time.Time) map[string]string {
		raw, _ := json.Marshal(cell.BackupTarget{Configured: true, Kind: "sftp", Where: "sftp://u1.example.net/backups/acme.example",
			Check: &cell.BackupCheck{State: cell.CheckPassed, At: changed}, Places: []cell.BackupPlace{{Name: "nas", Title: "Office NAS", Where: "https://10.0.0.5/b"}}})
		return map[string]string{cell.BackupTargetStatusKey: string(raw)}
	}
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, Data: map[string][]byte{
		"rclone.conf": []byte("[target]\ntype = sftp\nhost = u1.example.net\n"), "root": []byte("backups/acme.example"), "prefix": []byte("acme.example"),
		"password": []byte("0badc0de"), "gatewayKey": []byte("g4teway"), "knownHosts": []byte("u1 ssh-ed25519 AAAA\n"), "privateKey": []byte("-----KEY-----\nabc\n")}}
	names := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.NamesSecretNamespace, Name: cell.NamesSecret},
		Data: map[string][]byte{"url": []byte("https://names.example"), "label": []byte("acme-x1"), "token": []byte("t0ken")}}
	own := map[string]string{"domain": "acme.example", "tls": "acme", "acmeEmail": "it@acme.example", "publicAddress": "203.0.113.7", "appsDomain": "acme-apps.example"}
	named := map[string]string{"domain": "acme-x1.cells.example", "tls": "names", "wildcard": "true", "address": "203.0.113.7"}
	take := func(h *harness, who string) (int, http.Header, string) {
		req, _ := http.NewRequest("POST", h.srv.URL+"/v0/emergency-sheet", nil)
		req.Header.Set("Authorization", "Bearer "+who)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Body.Close() }()
		body, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header, string(body)
	}
	code := regexp.MustCompile(`(?s)<code id="code"[^>]*>(.*?)</code>`)
	opened := func(page string) string {
		m := code.FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("no code in the sheet: %s", page)
		}
		to := filepath.Join(t.TempDir(), "etc", "recovery.env")
		if out, err := exec.Command("bash", "-c", `set -euo pipefail; source ../../deploy/lib.sh; recovery_open "$1" "$2"`, "_", html.UnescapeString(m[1]), to).CombinedOutput(); err != nil {
			t.Fatalf("the installer does not open the code: %v %s", err, out)
		}
		raw, err := os.ReadFile(to)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for name, cfg := range map[string]map[string]string{"a domain of its own": own, "a name from the naming service": named} {
		h := newHarness(t, config("cell-config", cfg), config(cell.BackupTargetStatus, status(at.Add(-time.Hour))), config(cell.BackupSettings, nil), target.DeepCopy(), names.DeepCopy())
		h.server.Now = func() time.Time { return at }
		if _, body := h.do("GET", "/v0/backup-target", "admin", nil); field(body, "sheet", "current") != false || field(body, "sheet", "at") != nil {
			t.Errorf("%s: before anybody took one: %v", name, body)
		}
		if got, _, _ := take(h, "viewer"); got != 403 {
			t.Errorf("%s: a viewer takes the key to every backup: %d", name, got)
		}
		got, header, page := take(h, "admin")
		if got != 200 || !strings.Contains(header.Get("Content-Disposition"), "emergency-sheet-"+cfg["domain"]+".html") || header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %v %s", name, got, header, page)
		}
		lines := opened(page)
		packed, err := h.server.recoveryLines(context.Background(), mustConfig(t, h), target.Data)
		if err != nil || lines != strings.Join(packed, "\n")+"\n" {
			t.Errorf("%s: the installer takes\n%s\nof\n%s (%v)", name, lines, strings.Join(packed, "\n"), err)
		}
		if strings.Contains(page+lines, "g4teway") {
			t.Errorf("%s: the gateway's key left the cell", name)
		}
		if own := !strings.Contains(lines, "CELL_NAMES_TOKEN=t0ken"); own != (cfg["wildcard"] == "") || own != strings.Contains(page, "Send your address") {
			t.Errorf("%s: how the address moves: %s", name, lines)
		}
		if _, body := h.do("GET", "/v0/backup-target", "admin", nil); field(body, "sheet", "current") != true || field(body, "sheet", "by") != "admin-user" {
			t.Errorf("%s: after: %v", name, field(body, "sheet"))
		}
		if _, body := h.do("GET", "/v0/backup-target", "viewer", nil); field(body, "sheet") != nil {
			t.Errorf("%s: a viewer reads who has the sheet: %v", name, body)
		}
		// On another machine, as a cell that came back runs: the sheet looks
		// for the lost cell where this one no longer is.
		moved := func(to string) {
			var cm corev1.ConfigMap
			if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: "cell-config"}, &cm); err != nil {
				t.Fatal(err)
			}
			cm.Data["publicAddress"] = to
			if err := h.kube.Update(context.Background(), &cm); err != nil {
				t.Fatal(err)
			}
		}
		moved("198.51.100.99")
		if _, body := h.do("GET", "/v0/backup-target", "admin", nil); field(body, "sheet", "current") != false {
			t.Errorf("%s: on another machine: %v", name, field(body, "sheet"))
		}
		moved(cfg["publicAddress"])
		// Another check of the same place changes nothing, also the one that
		// passes while somebody takes the sheet already.
		var cm corev1.ConfigMap
		if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus}, &cm); err != nil {
			t.Fatal(err)
		}
		cm.Data = status(at.Add(time.Hour))
		if err := h.kube.Update(context.Background(), &cm); err != nil {
			t.Fatal(err)
		}
		if _, body := h.do("GET", "/v0/backup-target", "admin", nil); field(body, "sheet", "current") != true {
			t.Errorf("%s: after another check: %v", name, field(body, "sheet"))
		}
		// The backups go elsewhere now: the sheet leads to the old place.
		var sec corev1.Secret
		if err := h.kube.Get(context.Background(), client.ObjectKeyFromObject(target), &sec); err != nil {
			t.Fatal(err)
		}
		sec.Data["root"] = []byte("elsewhere/acme.example")
		if err := h.kube.Update(context.Background(), &sec); err != nil {
			t.Fatal(err)
		}
		if _, body := h.do("GET", "/v0/backup-target", "admin", nil); field(body, "sheet", "current") != false || field(body, "sheet", "at") == nil {
			t.Errorf("%s: after a new target: %v", name, field(body, "sheet"))
		}
	}
	h := newHarness(t, config("cell-config", own))
	if got, _, body := take(h, "admin"); got != 409 || !strings.Contains(body, "no backups to come back from") {
		t.Errorf("without a target: %d %s", got, body)
	}
	h = newHarness(t, config("cell-config", own), config(cell.BackupTargetStatus, status(at)), target.DeepCopy(),
		config(cell.HostingProfile, map[string]string{"planName": "Example Hosting", "planURL": "https://hosting.example", "planBackups": "sftp://u1.example.net/backups"}))
	if got, _, body := take(h, "admin"); got != 409 || !strings.Contains(body, "Example Hosting") {
		t.Errorf("the host keeps the backups: %d %s", got, body)
	}
}

func mustConfig(t *testing.T, h *harness) cell.Config {
	t.Helper()
	cfg, err := cell.LoadConfig(context.Background(), h.kube)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// A cell that came back with the code brings its apps in by itself (E-905):
// the installer goes on at once, the apps follow once the operator looked.
func TestLostCellComesBack(t *testing.T) {
	ctx, at := context.Background(), time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	found := func(f cell.FoundBackups) map[string]string {
		raw, _ := json.Marshal(f)
		return map[string]string{cell.FoundKey: string(raw)}
	}
	start := func(f cell.FoundBackups) *harness {
		h := newHarness(t, config("cell-config", map[string]string{"domain": "acme.example"}), config(cell.FoundBackupsMap, found(f)),
			config(cell.AskedMoveConfig, map[string]string{"export": "backups", "asked": at.Format(time.RFC3339)}))
		h.server.Now = func() time.Time { return at.Add(2 * time.Minute) }
		if err := h.server.askedMove(ctx); err != nil {
			t.Fatal(err)
		}
		if got := configData(t, h, cell.AskedMoveConfig)["people"]; got != at.Format(time.RFC3339) {
			t.Fatalf("the installer waits for people who are here: %q", got)
		}
		return h
	}
	if got := configData(t, start(cell.FoundBackups{}), cell.AskedMoveConfig); got["started"] != "" || got["error"] != "" {
		t.Errorf("before the operator looked: %v", got)
	}
	h := start(cell.FoundBackups{Checked: at, Error: "the place did not answer"})
	if configData(t, h, cell.AskedMoveConfig)["started"] != "" || configData(t, h, cell.FoundBackupsMap)[cell.FoundRequestedKey] == "" {
		t.Errorf("a look that failed is not asked for again")
	}
	if got := configData(t, start(cell.FoundBackups{Checked: at, People: true}), cell.AskedMoveConfig); got["done"] != "true" {
		t.Errorf("a lost cell without apps: %v", got)
	}
	h = start(cell.FoundBackups{Checked: at, People: true, Apps: []cell.FoundApp{{Name: "notes", Title: "Notes", Manifest: "apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata: {name: notes}\nspec: {source: {image: {repository: example.com/notes, tag: \"1\", digest: \"sha256:" + strings.Repeat("a", 64) + "\"}}, port: 8080}\n",
		Backups: []cell.FoundBackup{{Name: "notes-20261224-020000", At: at, Bytes: 1, Keys: true}}}}})
	run := waitMoved(t, h.server)
	if got := configData(t, h, cell.AskedMoveConfig); run.By != byInstallation || got["folder"] != cell.MovedInBackups || got["started"] == "" {
		t.Errorf("the apps come in: %+v %v", run, got)
	}
	v, err := h.server.moveView(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if body := movedLetter(v, 0, nil, mustConfig(t, h)).Text(); strings.Contains(body, "old cell") || !strings.Contains(body, "acme.example runs again") {
		t.Errorf("the mail: %s", body)
	}
}
