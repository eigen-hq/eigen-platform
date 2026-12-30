package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Another cell's backups in a folder are seen by the real rclone, in what the
// gateway's own proxy wrote there: over S3, and in folders as SFTP, WebDAV and
// SMB have them (E-1784). `make live-test` runs the container.
func TestLiveAnotherCellsBackups(t *testing.T) {
	at := os.Getenv("RCLONE_TEST_CONTAINER")
	if at == "" {
		t.Skip("RCLONE_TEST_CONTAINER is not set: make live-test")
	}
	raw, err := os.ReadFile("../../deploy/base/backup-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := yaml.Unmarshal([]byte(strings.SplitN(string(raw), "\n---\n", 2)[0]), &cm); err != nil {
		t.Fatal(err)
	}
	in := func(stdin, script string, env ...string) string {
		t.Helper()
		args := []string{"exec", "-i"}
		for _, e := range env {
			args = append(args, "-e", e)
		}
		cmd := exec.Command("docker", append(args, at, "sh", "-c", script)...)
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.Output()
		if err != nil {
			var stderr []byte
			if x, ok := err.(*exec.ExitError); ok {
				stderr = x.Stderr
			}
			t.Fatalf("%.80s: %v %s", script, err, stderr)
		}
		return string(out)
	}
	put := func(file, text string) { t.Helper(); in(text, `mkdir -p "$(dirname "$F")" && cat >"$F"`, "F="+file) }
	put("/proxy/hold", cm.Data["hold"])
	for kind, conf := range map[string]string{
		"s3":      "type = s3\nprovider = Other\nendpoint = http://127.0.0.1:8080\naccess_key_id = cell-exports\nsecret_access_key = s3cret\ndirectory_markers = true\n",
		"folders": "type = alias\nremote = /tmp\n",
	} {
		t.Run(kind, func(t *testing.T) {
			// A quote in the path: each quoting has to hold.
			root := "bkt-" + kind + "/the cell's/acme"
			put("/target/rclone.conf", "[target]\n"+conf)
			put("/target/root", root)
			put("/target/gatewayKey", "gk")
			// Made through the storage: it remembers which buckets there are.
			in("", "rclone mkdir target:bkt-"+kind, "RCLONE_CONFIG=/target/rclone.conf")
			// writes puts a file of a database's archive there, as the gateway of
			// the cell with this key does.
			writes := func(key, app string) bool {
				t.Helper()
				put("/target/password", key)
				in("", "rm -f /tmp/holder")
				var gw map[string]string
				if err := json.Unmarshal([]byte(in(`{"user": "`+app+`.db"}`, cm.Data["proxy"], "RCLONE_CONFIG=/target/rclone.conf")), &gw); err != nil {
					t.Fatal(err)
				}
				put("/target/gateway.conf", fmt.Sprintf("[target]\n%s[gw]\ntype = %s\nupstreams = %s\n", conf, gw["type"], gw["upstreams"]))
				return in(key, "rclone rcat gw:postgres/crypt-1/wal 2>/dev/null && echo wrote || :", "RCLONE_CONFIG=/target/gateway.conf") == "wrote\n"
			}
			taken := func(key string, env ...string) bool {
				t.Helper()
				put("/own/password", key)
				in("", ": >/tmp/says; "+strings.ReplaceAll(checkScript, "/dev/termination-log", "/tmp/says"),
					append(env, "ROOT="+root, "OBJECT=.check", "RCLONE_CONFIG=/target/rclone.conf", "RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET=true", "RCLONE_RETRIES=1")...)
				switch said := in("", "cat /tmp/says"); said {
				case "":
					return false
				case folderTaken + "\n":
					return true
				default:
					t.Fatalf("the check says %q", said)
				}
				return false
			}
			if taken("old") {
				t.Error("an empty folder counts as another cell's")
			}
			if !writes("old", "cell-db") {
				t.Fatal("nothing can be written")
			}
			if taken("old") || !taken("new") {
				t.Errorf("one cell's records: its own key taken=%v, another taken=%v", taken("old"), taken("new"))
			}
			if taken("old", "COPY=true") {
				t.Error("the cell's own copy counts as another's")
			}
			in("theirs", `rclone rcat "target:$ROOT/beta-4f2a9c/apps/umami/config"`, "ROOT="+root, "RCLONE_CONFIG=/target/rclone.conf")
			if taken("old") || !taken("old", "COPY=true") {
				t.Error("a copy would take over a folder that holds another cell's further down")
			}
			// One cell writes to the folder (E-1785): the gateway of the one that
			// took it over last, and the hourly look of the other says so.
			hold := func(key, how string) string {
				t.Helper()
				put("/target/gatewayKey", key)
				return strings.TrimSpace(in("", "rm -f /tmp/holder; sh /proxy/hold "+how, "RCLONE_CONFIG=/target/rclone.conf"))
			}
			looks := func(key string, env ...string) string {
				t.Helper()
				mark := sha256.Sum256([]byte("holder:" + key))
				in("", "rm -rf /own; : >/tmp/says; "+strings.ReplaceAll(checkScript, "/dev/termination-log", "/tmp/says"),
					append(env, "MARK="+hex.EncodeToString(mark[:])[:16], "ROOT="+root, "OBJECT=.check", "RCLONE_CONFIG=/target/rclone.conf", "RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET=true", "RCLONE_RETRIES=1")...)
				return strings.TrimSpace(in("", "cat /tmp/says"))
			}
			if hold("gk-old", "") != "ours" || hold("gk-new", "") != "ours" {
				t.Error("a folder nobody holds is not free")
			}
			if looks("gk-old") != "" || hold("gk-old", "") != "ours" || hold("gk-new", "") != "other" {
				t.Error("the hourly look does not hold a free folder for its cell")
			}
			if hold("gk-new", "take") != "ours" || hold("gk-old", "") != "other" || !strings.HasPrefix(looks("gk-old"), folderHeld+" 20") || looks("gk-new") != "" {
				t.Error("the folder is not the new cell's")
			}
			if looks("gk-old", "TAKE=true") != folderTook || looks("gk-old", "TAKE=true") != "" || hold("gk-old", "") != "ours" || hold("gk-new", "") != "other" {
				t.Error("a person cannot give the folder back to the old cell")
			}
			// While the storage does not say, what it said last counts; with nothing
			// said yet, nobody writes.
			put("/target/away.conf", "[target]\ntype = webdav\nurl = http://127.0.0.1:9\n")
			in("", "touch -d '2026-01-01 00:00' /tmp/holder")
			if got := strings.TrimSpace(in("", "sh /proxy/hold", "RCLONE_CONFIG=/target/away.conf")); got != "other" {
				t.Errorf("a storage that is away for a moment: %q", got)
			}
			if got := in("", "rm /tmp/holder; sh /proxy/hold 2>/dev/null || echo unknown", "RCLONE_CONFIG=/target/away.conf"); got != "unknown\n" {
				t.Errorf("a storage that never said: %q", got)
			}
			// A copy leaves out who holds the folder, and ends once a cell goes on in it.
			put("/place/rclone.conf", "[target]\ntype = alias\nremote = /tmp/place-"+kind+"\n")
			copies := func() string {
				t.Helper()
				return in("", "("+strings.ReplaceAll(placeScript, "/dev/termination-log", "/tmp/says")+") >/tmp/copy.log 2>&1 && echo copied || tail -n 1 /tmp/copy.log",
					"ROOT="+root, "PLACE_ROOT=there", "REMOVED=there.removed", "DAY=2026-12-30", "CUT=2026-12-01", "MARK=0123456789abcdef")
			}
			if got := copies(); got != "copied\n" || in("", "ls -A /tmp/place-"+kind+"/there/apps") != "cell-db\n" {
				t.Errorf("the copy: %q, it holds %q", got, in("", "ls -A /tmp/place-"+kind+"/there/apps"))
			}
			put("/tmp/place-"+kind+"/there/apps/.holder", "fedcba9876543210 2026-12-30T10:00:00Z\n")
			if got := copies(); !strings.Contains(got, "another cell goes on") || strings.Contains(cell.StorageCause(got), "I cannot place") {
				t.Errorf("a copy over a cell that goes on there: %q", got)
			}
			put("/target/gatewayKey", "gk")
			in("", `rclone purge "target:$ROOT/beta-4f2a9c"`, "ROOT="+root, "RCLONE_CONFIG=/target/rclone.conf")
			if taken("old", "COPY=true") {
				t.Error("the holder's file counts as another's in a copy")
			}
			if writes("new", "cell-identity") || hold("gk", "take") != "ours" || !writes("new", "cell-identity") {
				t.Error("a cell writes to a folder another one holds, or not to its own")
			}
			if !taken("old") || !taken("new") {
				t.Error("two cells in one folder, and one of them is not seen")
			}
		})
	}
}
