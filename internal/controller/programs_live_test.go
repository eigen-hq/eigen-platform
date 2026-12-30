package controller

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	progsource "github.com/eigen-hq/eigen-platform/internal/program/source"
)

// The programs of an own app go to the target and come back on another cell
// with the real restic (E-1863): once, each was looked for where none lies.
// `make live-test` names the image.
func TestLiveProgramsComeBack(t *testing.T) {
	image := os.Getenv("RESTIC_TEST_IMAGE")
	if image == "" {
		t.Skip("RESTIC_TEST_IMAGE is not set: make live-test")
	}
	run := func(script string) string {
		t.Helper()
		cmd := exec.Command("docker", "run", "--rm", "-i", "--entrypoint", "sh", "-e", "APP=hello", "-e", "FOLDERS=aaa bbb",
			"-e", "RESTIC_REPOSITORY=/repo", "-e", "RESTIC_PASSWORD=throwaway", "-e", "RESTIC_CACHE_DIR=/tmp/cache", image)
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
}
