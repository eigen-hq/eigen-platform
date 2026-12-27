package world

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A world at rest does not ask Docker, and what changes is seen all the same:
// by a command of the world, by itself, and while Docker tells of nothing.
func TestAsksDockerOnlyAfterAChange(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	// A docker that says what lies in the folder, and tells of an event for
	// each line of a file as long as there is one.
	write("docker", `#!/bin/sh
cd "`+dir+`"
case $1 in
ps) echo id ;;
inspect) echo asked >>asked; cat is ;;
events) n=0; while [ -f events ]; do while [ $n -lt $(wc -l <events) ]; do echo start; n=$((n + 1)); done; sleep 0.05; done ;;
esac
`, 0o755) //nolint:gosec // a script
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	write("asked", "", 0o600)
	write("is", "/pod true 0 10.42.0.7\n", 0o600)
	write("events", "", 0o600)
	asked := func() int {
		all, err := os.ReadFile(filepath.Join(dir, "asked"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(all), "asked")
	}
	soon := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !is(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal(what)
			}
		}
	}
	var s states
	look := func() state {
		t.Helper()
		is, err := s.of(t.Context(), "pod")
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	go s.follow(t.Context())
	soon("nobody listens to Docker", s.told.Load)

	if is := look(); !is.up || is.ip != "10.42.0.7" {
		t.Fatalf("a container that runs: %+v", is)
	}
	for range 20 {
		look()
	}
	if n := asked(); n != 1 {
		t.Errorf("%d questions while nothing changed, want 1", n)
	}
	write("is", "/pod false 137\n", 0o600)
	if _, err := docker(t.Context(), "kill", "pod"); err != nil {
		t.Fatal(err)
	}
	if is := look(); is.up || is.code != 137 || is.ip != "" {
		t.Errorf("after the world ended it: %+v", is)
	}
	write("is", "/pod true 0 10.42.0.7\n", 0o600)
	write("events", "start\n", 0o600)
	soon("what Docker tells of is not seen", func() bool { return look().up })

	// Docker went away: nobody tells of anything, so each look asks.
	if err := os.Remove(filepath.Join(dir, "events")); err != nil {
		t.Fatal(err)
	}
	soon("still believes that Docker tells of changes", func() bool { return !s.told.Load() })
	write("is", "/pod false 1\n", 0o600)
	if is := look(); is.up || is.code != 1 {
		t.Errorf("while Docker tells of nothing: %+v", is)
	}
}
