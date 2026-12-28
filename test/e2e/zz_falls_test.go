//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TRY ONLY, not for main: what each attempt does to the app, second by second.
func TestOwnAppFalls(t *testing.T) {
	r := newDeployRun(t)
	app := deployPrefix() + "falls"
	r.ownApp(t, r.owner, app)
	url := fmt.Sprint(field(r.owner.do(t, http.MethodGet, "/v0/apps/"+app, nil, http.StatusOK), "url"))
	hc := *r.tc.hc
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	bin := filepath.Join(repoRoot(), "bin", "kubectl")
	probes := map[string]func(context.Context) string{
		"in it": func(ctx context.Context) string {
			out, err := exec.CommandContext(ctx, bin, "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "timeout", "20", "sh", "-c", "ps | wc -l").CombinedOutput()
			if err != nil {
				return "no command: " + fmt.Sprintf("%.160s", strings.Join(strings.Fields(string(out)), " "))
			}
			return "takes commands, lines of ps: " + strings.TrimSpace(string(out))
		},
		"status": func(ctx context.Context) string {
			out, _ := exec.CommandContext(ctx, bin, "-n", "app-"+app, "get", "pod", "-l", "cell.internal/app="+app, "-o", `jsonpath={range .items[*]}{.metadata.name}{" "}{.status.phase}{" "}{.status.reason}{" ready="}{.status.containerStatuses[0].ready}{" restarts="}{.status.containerStatuses[0].restartCount}{" waits="}{.status.containerStatuses[0].state.waiting.reason}{" last="}{.status.containerStatuses[0].lastState.terminated.reason}{" "}{.status.containerStatuses[0].lastState.terminated.exitCode}{" "}{.status.containerStatuses[0].lastState.terminated.finishedAt}{"; "}{end}`).CombinedOutput()
			return string(out)
		},
		"address": func(ctx context.Context) string {
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url+"/", nil)
			resp, err := hc.Do(req)
			if err != nil {
				return "error " + err.Error()
			}
			_ = resp.Body.Close()
			return fmt.Sprintf("HTTP %d door=%q", resp.StatusCode, resp.Header.Get("Cell-Door"))
		},
	}
	disk, bomb := "dd if=/dev/zero of=/tmp/fill bs=1M count=8000 && ls -l /tmp/fill", "f() { f | f & }; f; sleep 30"
	for _, x := range [][2]string{
		{"nothing", "true"},
		{"memory", `n=$(head -c 3000000000 /dev/zero | tail -c 2999999999 | wc -c); echo "$n"; [ "$n" -ge 2999999999 ]`},
		{"disk", disk}, {"processes", bomb}, {"disk again", disk}, {"processes again", bomb},
	} {
		begin := time.Now()
		say := func(format string, args ...any) {
			t.Logf("%-15s +%5.1fs %s", x[0], time.Since(begin).Seconds(), fmt.Sprintf(format, args...))
		}
		ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
		var wg sync.WaitGroup
		for name, look := range probes {
			wg.Go(func() {
				for last := ""; ctx.Err() == nil; time.Sleep(400 * time.Millisecond) {
					asked := time.Since(begin).Seconds()
					if is := look(ctx); is != last && ctx.Err() == nil {
						say("(asked +%.1fs) %s: %s", asked, name, is)
						last = is
					}
				}
			})
		}
		time.Sleep(2 * time.Second)
		say("the attempt begins")
		out, ok := inside(t, app, "echo begun; "+x[1])
		say("the attempt ended, well: %v: %.300s", ok, out)
		wg.Wait()
		cancel()
	}
	out, _ := exec.Command(bin, "-n", "app-"+app, "get", "events", "--sort-by=.lastTimestamp").CombinedOutput()
	t.Logf("%s", out)
}
