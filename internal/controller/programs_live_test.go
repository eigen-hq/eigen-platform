package controller

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	progsource "github.com/eigen-hq/eigen-platform/internal/program/source"
)

// The programs of an own app (E-1863) and the mail go to the target and come
// back on another cell with the real restic: once, both were looked for where
// none lie. `make live-test` names the image.
func TestLiveCopiesComeBack(t *testing.T) {
	image := os.Getenv("RESTIC_TEST_IMAGE")
	if image == "" {
		t.Skip("RESTIC_TEST_IMAGE is not set: make live-test")
	}
	run := func(script string) string {
		t.Helper()
		cmd := exec.Command("docker", "run", "--rm", "-i", "--entrypoint", "sh", "-e", "APP=hello", "-e", "FOLDERS=aaa bbb",
			"-e", "RESTIC_REPOSITORY=/repo", "-e", "RESTIC_PASSWORD=throwaway", "-e", "RESTIC_CACHE_DIR=/tmp/cache",
			"-e", "KEEP_DAYS=30", "-e", "KEEP_COPIES=3", "-e", "PART=", "-e", "COPY=newest", image)
		cmd.Stdin = strings.NewReader(script)
		var said strings.Builder
		cmd.Stderr = &said
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %s", err, said.String())
		}
		return string(out)
	}
	step := func(script string) string {
		return "( " + strings.ReplaceAll(script, "/dev/termination-log", "/dev/stderr") + "\n) </dev/null || exit 1\n"
	}
	got := run("mkdir -p /work/aaa/blobs /work/bbb; echo one >/work/aaa/blobs/x; echo two >/work/bbb/y\n" + step(programsSaveScript) +
		"rm -rf /work; mkdir /work\n" + step(programsFetchScript) + "cd /work; cat aaa/blobs/x bbb/y; ls " + progsource.Whole)
	if got != "one\ntwo\n"+progsource.Whole+"\n" {
		t.Errorf("what came back: %q", got)
	}
	// A target without them says so by leaving the mark out, and is no failure.
	if got := run("mkdir /work\n" + step(programsFetchScript) + "ls -A /work"); got != "" {
		t.Errorf("an empty target gave %q", got)
	}
	got = run("mkdir -p /data/backup/backup-20261230T170000Z; echo hi >/data/backup/backup-20261230T170000Z/f\n" + step(mailBackupScript) +
		"rm -rf /data\n" + step(mailFetchScript) + "cat /data/restore/newest/f")
	if !strings.HasSuffix(got, "hi\n") {
		t.Errorf("the mail that came back: %q", got)
	}
}
