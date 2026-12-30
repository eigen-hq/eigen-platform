package deploy

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A storage named at the installation is written down as the console's is
// (E-1786): the operator takes the one for the other.
func TestInstallerWritesTheConsolesStorage(t *testing.T) {
	for _, c := range []struct {
		kind string
		env  []string
		want cell.TargetRequest
	}{
		{"sftp", []string{"CELL_BACKUP_SFTP_HOST=box.example.com", "CELL_BACKUP_SFTP_USER=box", "CELL_BACKUP_SFTP_PASSWORD=p;w \"1"},
			cell.TargetRequest{Type: cell.TargetSFTP, Host: "box.example.com", User: "box", Password: "p;w \"1"}},
		{"sftp", []string{"CELL_BACKUP_SFTP_HOST=box.example.com", "CELL_BACKUP_SFTP_PORT=23", "CELL_BACKUP_SFTP_USER=box", "CELL_BACKUP_SFTP_KEY=a2V5"},
			cell.TargetRequest{Type: cell.TargetSFTP, Host: "box.example.com", Port: 23, User: "box", PrivateKey: "key"}},
		{"webdav", []string{"CELL_BACKUP_WEBDAV_URL=https://cloud.example.com/dav", "CELL_BACKUP_WEBDAV_USER=anna@example.com", "CELL_BACKUP_WEBDAV_PASSWORD=x"},
			cell.TargetRequest{Type: cell.TargetWebDAV, Endpoint: "https://cloud.example.com/dav", Vendor: "other", User: "anna@example.com", Password: "x"}},
		{"smb", []string{"CELL_BACKUP_SMB_HOST=192.168.1.20", "CELL_BACKUP_SMB_SHARE=backups", "CELL_BACKUP_SMB_USER=cell", "CELL_BACKUP_SMB_PASSWORD=x", "CELL_BACKUP_SMB_DOMAIN=OFFICE"},
			cell.TargetRequest{Type: cell.TargetSMB, Host: "192.168.1.20", Share: "backups", User: "cell", Password: "x", Domain: "OFFICE"}},
		{"s3", []string{"CELL_BACKUP_S3_ENDPOINT=https://s3.example.com/", "CELL_BACKUP_S3_BUCKET=backups", "CELL_BACKUP_S3_ACCESS_KEY=ak", "CELL_BACKUP_S3_SECRET_KEY=sk"},
			cell.TargetRequest{Type: cell.TargetS3, Endpoint: "https://s3.example.com/", Bucket: "backups", AccessKey: "ak", SecretKey: "sk"}},
	} {
		if err := c.want.Check(); err != nil && c.want.PrivateKey == "" {
			t.Fatalf("%s: the console takes no such storage: %v", c.kind, err)
		}
		// rclone makes another text of a password each time.
		cmd := exec.Command("bash", "-c", `set -euo pipefail; . ./lib.sh; . ./backup-storage.sh
rclone() { cat >/dev/null; echo SEALED; }
storage_named; [ "$kind" = "$1" ] || { echo "it is taken for $kind"; exit 1; }
storage_ok "$kind"; storage_conf "$kind"`, "-", c.kind)
		cmd.Env = append(cmd.Environ(), append(c.env, "CELL_BACKUP_PASSWORD=key", "TMPDIR="+t.TempDir())...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", c.kind, err, out)
		}
		want := c.want.Conf()
		if c.want.Password != "" {
			want = strings.ReplaceAll(want, cell.Obscure(c.want.Password), "SEALED")
		}
		if string(out) != want {
			t.Errorf("%s: the installer writes\n%s\nthe console\n%s", c.kind, out, want)
		}
	}
}

// What a file leaves out is named at once, and what cannot work before the
// installer changes anything.
func TestInstallerRefusesAStorage(t *testing.T) {
	sftp := "CELL_BACKUP_SFTP_HOST=box.example.com CELL_BACKUP_SFTP_USER=box CELL_BACKUP_SFTP_PASSWORD=x"
	for env, want := range map[string]string{
		"CELL_BACKUP_SFTP_HOST=box.example.com":                                                                                                                 "CELL_BACKUP_SFTP_USER, CELL_BACKUP_PASSWORD, CELL_BACKUP_SFTP_PASSWORD (or CELL_BACKUP_SFTP_KEY_FILE)",
		sftp + " CELL_BACKUP_PASSWORD=k CELL_BACKUP_SMB_HOST=192.168.1.20":                                                                                      "more than one storage",
		sftp + " CELL_BACKUP_PASSWORD=k CELL_BACKUP_SFTP_PORT=99999":                                                                                            "CELL_BACKUP_SFTP_PORT",
		"CELL_BACKUP_SFTP_HOST=sftp://box.example.com CELL_BACKUP_SFTP_USER=box CELL_BACKUP_SFTP_PASSWORD=x CELL_BACKUP_PASSWORD=k":                             "CELL_BACKUP_SFTP_HOST",
		"CELL_BACKUP_WEBDAV_URL=http://cloud.example.com CELL_BACKUP_WEBDAV_USER=a CELL_BACKUP_WEBDAV_PASSWORD=x CELL_BACKUP_PASSWORD=k":                        "CELL_BACKUP_WEBDAV_URL",
		"CELL_BACKUP_SMB_HOST=203.0.113.9 CELL_BACKUP_SMB_SHARE=b CELL_BACKUP_SMB_USER=a CELL_BACKUP_SMB_PASSWORD=x CELL_BACKUP_PASSWORD=k":                     "CELL_BACKUP_SMB_HOST",
		"CELL_BACKUP_S3_ENDPOINT=https://s3.example.com CELL_BACKUP_S3_BUCKET=b-1 CELL_BACKUP_S3_ACCESS_KEY=a CELL_BACKUP_S3_SECRET_KEY=x CELL_MOVE_IN=backups": "CELL_BACKUP_PASSWORD",
	} {
		cmd := exec.Command("bash", "-c", `set -euo pipefail; . ./lib.sh; . ./backup-storage.sh; refuse() { echo "$1"; exit 2; }; storage_named; storage_ok "$kind"; echo taken`)
		cmd.Env = append(append(cmd.Environ(), strings.Fields(env)...), "TMPDIR="+t.TempDir())
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: %s", env, fmt.Sprintf("%v, want a word on %q:\n%s", err, want, out))
		}
	}
}
