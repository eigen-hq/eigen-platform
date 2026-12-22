package controller

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A bucket's backups and restores with rclone itself, folders in place of
// the object storage and the target: each snapshot brings back exactly its
// objects, also those replaced or deleted since, and what no snapshot
// needs any more goes (E-642).
func TestBucketScripts(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Skip("rclone is not installed")
	}
	dir := t.TempDir()
	bucket := filepath.Join(dir, "store", "app-x-abc123")
	target := filepath.Join(dir, "target")
	stage := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	stage("target/bucket")
	run := func(script, stage string, env ...string) (string, error) {
		cmd := exec.Command("sh", "-c", script)
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "STAGE=" + stage, "BUCKET=app-x-abc123",
			"RCLONE_CONFIG_BUCKET_TYPE=alias", "RCLONE_CONFIG_BUCKET_REMOTE=" + filepath.Join(dir, "store"),
			"RCLONE_CONFIG_GW_TYPE=alias", "RCLONE_CONFIG_GW_REMOTE=" + target}, env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	hold := func(objects map[string]string) {
		if err := os.RemoveAll(bucket); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(bucket, 0o755); err != nil {
			t.Fatal(err)
		}
		for k, v := range objects {
			p := filepath.Join(bucket, k)
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	holds := func() map[string]string {
		out := map[string]string{}
		_ = filepath.WalkDir(bucket, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				raw, _ := os.ReadFile(p)
				rel, _ := filepath.Rel(bucket, p)
				out[rel] = string(raw)
			}
			return nil
		})
		return out
	}
	states := []map[string]string{
		{"a b.txt": "one", "gone.txt": "g", `ü/"q".txt`: "same"},
		{"a b.txt": "two", "new.txt": "n", `ü/"q".txt`: "same"},
		{},
		{"a b.txt": "four", "gone.txt": "again"},
	}
	names := []string{"s0", "s1", "s2", "s3"}
	for i, s := range states {
		hold(s)
		if out, err := run(bucketBackupScript, stage(names[i])); err != nil {
			t.Fatalf("backup %d: %v %s", i, err, out)
		}
		time.Sleep(1100 * time.Millisecond) // each run has a second of its own
	}
	restore := func(from string, env ...string) (string, error) {
		to := stage("restore-" + from + "-" + time.Now().Format("150405.000000"))
		for _, f := range []string{"at", "objects"} {
			raw, err := os.ReadFile(filepath.Join(dir, from, f))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(to, f), raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return run(bucketRestoreScript, to, env...)
	}
	for _, i := range []int{0, 2, 1, 3, 0} {
		if out, err := restore(names[i]); err != nil || !maps.Equal(holds(), states[i]) {
			t.Errorf("restore %d: %v %s, holds %v", i, err, out, holds())
		}
	}
	// A restore test of a large bucket brings some of it.
	if _, err := exec.LookPath("shuf"); err != nil {
		t.Log("sample not tried: macOS has no shuf, the rclone image does")
	} else if out, err := restore("s0", "SAMPLE=1"); err != nil || len(holds()) != 1 {
		t.Errorf("sample: %v %s, holds %v", err, out, holds())
	}
	// Once the second snapshot is the oldest, the first one's objects go;
	// the second still comes back, the first says what it lacks and leaves
	// the bucket alone.
	hold(states[3])
	last := stage("s4")
	at, _ := os.ReadFile(filepath.Join(dir, "s1", "at"))
	if err := os.WriteFile(filepath.Join(last, "oldest"), append(at, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(bucketBackupScript, last); err != nil {
		t.Fatalf("backup with a cleanup: %v %s", err, out)
	}
	if out, err := restore("s0"); err == nil || !strings.Contains(out, "lacks") || !maps.Equal(holds(), states[3]) {
		t.Errorf("a snapshot whose objects went: %v %s, holds %v", err, out, holds())
	}
	if out, err := restore("s1"); err != nil || !maps.Equal(holds(), states[1]) {
		t.Errorf("the oldest snapshot after the cleanup: %v %s, holds %v", err, out, holds())
	}
}
