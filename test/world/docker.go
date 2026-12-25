package world

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// label marks everything the world puts into Docker, so taking it down finds
// it all, also what a run that was cut off left behind.
const label = "cell-world"

// docker runs a docker command and returns what it prints.
func docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(errs.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// state is what Docker says of a container: whether it runs, how it ended and
// its address, where it has one of its own.
type state struct {
	up   bool
	code int
	ip   string
}

// states answers for all containers of the world at once: each start of the
// docker command costs more than what it asks, and every pod looks four times
// a second.
type states struct {
	mu    sync.Mutex
	asked time.Time
	all   map[string]state
}

// of is how a container is now, never how it was before the call: a caller
// takes the answer of another only when that one asked later.
func (s *states) of(ctx context.Context, name string) (state, error) {
	called := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.asked.After(called) {
		asked := time.Now()
		ids, err := docker(ctx, "ps", "-aq", "--no-trunc", "--filter", "label="+label)
		if err != nil {
			return state{}, err
		}
		out, err := exec.CommandContext(ctx, "docker", append([]string{"inspect", "-f", "{{.Name}} {{.State.Running}} {{.State.ExitCode}} {{range $name, $at := .NetworkSettings.Networks}}{{if eq $name \"" + label + "\"}}{{$at.IPAddress}}{{end}}{{end}}"}, strings.Fields(ids)...)...).Output()
		if err != nil && len(out) == 0 { // one that went in between is no failure of the others
			return state{}, err
		}
		s.asked, s.all = asked, map[string]state{}
		for line := range strings.Lines(string(out)) {
			f := append(strings.Fields(line), "", "", "")
			one := state{up: f[1] == "true"}
			one.code, _ = strconv.Atoi(f[2])
			if _, err := netip.ParseAddr(f[3]); err == nil { // an ended container has none
				one.ip = f[3]
			}
			s.all[strings.TrimPrefix(f[0], "/")] = one
		}
	}
	one, ok := s.all[name]
	if !ok {
		return state{}, fmt.Errorf("no container %s", name)
	}
	return one, nil
}

// logs are the last lines a container wrote, on either of its outputs.
func logs(ctx context.Context, container string, lines int) string {
	out, _ := exec.CommandContext(ctx, "docker", "logs", "--tail", strconv.Itoa(lines), container).CombinedOutput()
	return strings.TrimSpace(string(out))
}

// dockerRuns makes sure a Docker daemon answers. In a container without an
// init system, such as an agent's cloud machine, nobody started the one that
// is installed: the world does.
func dockerRuns(ctx context.Context) error {
	if _, err := docker(ctx, "info", "-f", "{{.ServerVersion}}"); err == nil {
		return nil
	}
	if _, err := exec.LookPath("dockerd"); err != nil {
		return fmt.Errorf("the world runs its containers in Docker, and none answers: start Docker and try again")
	}
	daemon := exec.Command("dockerd")
	daemon.SysProcAttr = detached()
	if err := daemon.Start(); err != nil {
		return fmt.Errorf("start dockerd: %w", err)
	}
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if _, err := docker(ctx, "info", "-f", "{{.ServerVersion}}"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("dockerd does not come up here: start Docker and try again")
}

// clean takes everything of a world away that Docker holds.
func clean(ctx context.Context) error {
	ids, err := docker(ctx, "ps", "-aq", "--filter", "label="+label)
	if err != nil {
		return err
	}
	if ids != "" {
		if _, err := docker(ctx, append([]string{"rm", "-fv"}, strings.Fields(ids)...)...); err != nil {
			return err
		}
	}
	if have, err := docker(ctx, "network", "ls", "-q", "--filter", "label="+label); err != nil {
		return err
	} else if have != "" {
		if _, err := docker(ctx, append([]string{"network", "rm"}, strings.Fields(have)...)...); err != nil {
			return err
		}
	}
	return nil
}
