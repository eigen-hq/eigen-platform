package controller

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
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
			writes := func(key, app string) {
				t.Helper()
				put("/target/password", key)
				var gw map[string]string
				if err := json.Unmarshal([]byte(in(`{"user": "`+app+`.db"}`, cm.Data["proxy"], "RCLONE_CONFIG=/target/rclone.conf")), &gw); err != nil {
					t.Fatal(err)
				}
				put("/target/gateway.conf", fmt.Sprintf("[target]\n%s[gw]\ntype = %s\nupstreams = %s\n", conf, gw["type"], gw["upstreams"]))
				in(key, "rclone rcat gw:postgres/crypt-1/wal", "RCLONE_CONFIG=/target/gateway.conf")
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
			writes("old", "cell-db")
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
			writes("new", "cell-identity")
			if !taken("old") || !taken("new") {
				t.Error("two cells in one folder, and one of them is not seen")
			}
		})
	}
}
