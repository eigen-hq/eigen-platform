package world

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// label marks everything the world puts into Docker, so taking it down finds
// it all, also what a run that was cut off left behind.
const label = "cell-world"

// turns counts what may have changed a container: the world's own commands, and
// what Docker tells of by itself.
var turns atomic.Int64

// docker runs a docker command and returns what it prints. A registry that is
// busy for a moment turns docker run away at once: it is asked again, twice
// (test/images.sh does the same).
func docker(ctx context.Context, args ...string) (string, error) {
	switch args[0] {
	case "run", "start", "stop", "kill", "rm", "network":
		defer turns.Add(1)
	}
	for pauses := []time.Duration{5 * time.Second, 20 * time.Second}; ; pauses = pauses[1:] {
		cmd := exec.CommandContext(ctx, "docker", args...)
		var out, errs bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errs
		err := cmd.Run()
		if err == nil {
			return strings.TrimSpace(out.String()), nil
		}
		busy := args[0] == "run" && strings.Contains(errs.String(), "toomanyrequests")
		if !busy || len(pauses) == 0 || !sleep(ctx, pauses[0]) {
			return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(errs.String()))
		}
	}
}

// state is what Docker says of a container: whether it runs, how it ended and
// its address, where it has one of its own.
type state struct {
	up   bool
	code int
	ip   string
}

// states answers for all containers of the world at once. Every pod looks four
// times a second, and each question to Docker costs more than its answer: a
// world at rest would keep a whole core busy with them. So Docker is asked
// again only once something changed.
type states struct {
	// told is whether Docker tells of changes at the moment (follow).
	told  atomic.Bool
	mu    sync.Mutex
	asked time.Time
	known int64 // the turns the answer holds
	all   map[string]state
}

// follow counts the changes Docker tells of, until ctx ends. Whenever it
// does not tell, each look asks.
func (s *states) follow(ctx context.Context) {
	for since := time.Now(); ctx.Err() == nil; sleep(ctx, time.Second) {
		// What changed since the last word comes along, a little more for a
		// Docker whose clock runs behind.
		cmd := exec.CommandContext(ctx, "docker", "events", "--since", strconv.FormatInt(since.Add(-10*time.Second).Unix(), 10),
			"--filter", "label="+label, "--filter", "event=start", "--filter", "event=die", "--filter", "event=destroy", "--format", "{{.Action}}")
		out, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			continue
		}
		s.told.Store(true)
		for lines := bufio.NewScanner(out); lines.Scan(); {
			turns.Add(1)
		}
		s.told.Store(false)
		since = time.Now()
		_ = cmd.Wait()
	}
}

// of is how a container is now, never how it was before the call: an answer
// from before holds as long as nothing changed since.
func (s *states) of(ctx context.Context, name string) (state, error) {
	called := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if now := turns.Load(); s.all == nil || now != s.known || !s.told.Load() && !s.asked.After(called) {
		asked := time.Now()
		ids, err := docker(ctx, "ps", "-aq", "--no-trunc", "--filter", "label="+label)
		if err != nil {
			return state{}, err
		}
		out, err := exec.CommandContext(ctx, "docker", append([]string{"inspect", "-f", "{{.Name}} {{.State.Running}} {{.State.ExitCode}} {{range $name, $at := .NetworkSettings.Networks}}{{if eq $name \"" + label + "\"}}{{$at.IPAddress}}{{end}}{{end}}"}, strings.Fields(ids)...)...).Output()
		if err != nil && len(out) == 0 { // one that went in between is no failure of the others
			return state{}, err
		}
		s.asked, s.known, s.all = asked, now, map[string]state{}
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
