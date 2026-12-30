package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

type health struct {
	Says     string    `json:"says"`
	State    string    `json:"state"`
	Findings []finding `json:"findings"`
}

type finding struct {
	Component string `json:"component"`
	Severity  string `json:"severity"`
	Detail    string `json:"detail"`
	Since     string `json:"since"`
}

type platformUpdate struct {
	Version string `json:"version"`
	Latest  string `json:"latest"`
	Says    string `json:"says"`
	RunsAt  string `json:"runsAt"`
}

// statusCmd answers "is everything all right?" in one look: the doctor's
// sentence first, then what there is and what waits.
func (a *app) statusCmd() *cobra.Command {
	var details bool
	c := &cobra.Command{Use: "status", Short: say("Is everything all right?"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		c, err := a.connect(ctx)
		if err != nil {
			return err
		}
		var h health
		var apps []appView
		var machines []machine
		var box inbox
		var wait []pendingUpdate
		var own platformUpdate
		parts := []struct {
			name, path string
			into       any
			raw        json.RawMessage
			err        error
		}{{name: "health", path: "/v0/health", into: &h}, {name: "apps", path: "/v0/apps", into: &apps}, {name: "machines", path: "/v0/nodes", into: &machines},
			{name: "inbox", path: "/v0/inbox", into: &box}, {name: "updates", path: "/v0/updates", into: &wait}, {name: "platform", path: "/v0/platform-update", into: &own}}
		d := a.doing(say("Checking"))
		// The first alone: whoever has to sign in does it once.
		parts[0].raw, parts[0].err = c.get(ctx, parts[0].path, parts[0].into)
		var all sync.WaitGroup
		for i := 1; i < len(parts); i++ {
			all.Go(func() { p := &parts[i]; p.raw, p.err = c.get(ctx, p.path, p.into) })
		}
		all.Wait()
		d.end()
		// What somebody may not see is left out, as in the console.
		got, whole := map[string]bool{}, map[string]json.RawMessage{}
		for _, p := range parts {
			var f *failure
			if p.err != nil && (!errors.As(p.err, &f) || f.status != 403 && f.status != 404) {
				return p.err
			}
			if p.err == nil {
				got[p.name], whole[p.name] = true, p.raw
			}
		}
		raw, err := json.Marshal(whole)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			if got["health"] {
				st, mark := good, "✓"
				if h.State == "degraded" {
					st, mark = bad, "✗"
				} else if len(h.Findings) > 0 {
					st, mark = care, "!"
				}
				says := strings.Split(wrap(safe(h.Says), a.lineWidth()), "\n")
				if a.pretty {
					_, _ = a.out.Write([]byte(a.paint(st, mark) + " " + strings.Join(says, "\n  ") + "\n\n"))
				} else {
					a.facts(say("State"), both(h.Says, h.State))
				}
			}
			running, paused := 0, 0
			var look []string
			for _, v := range apps {
				switch v.Phase {
				case "Ready":
					running++
				case "Paused":
					paused++
				case "NeedsAttention":
					look = append(look, v.title())
				}
			}
			said := say("%d running", running)
			if paused > 0 {
				said += ", " + say("%d paused", paused)
			}
			if len(look) > 0 {
				said += ", " + say("needs a look: %s", strings.Join(look, ", "))
			}
			var named []string
			for _, m := range machines {
				s := m.state()
				named = append(named, m.Name+" "+strings.TrimLeft(s.said, "●○◐ "))
			}
			var rows []any
			row := func(on bool, name, text, command string) {
				if on && text != "" {
					if command != "" && a.pretty {
						text += " " + a.paint(dim, "→ "+Name+" "+command)
					}
					rows = append(rows, name, text)
				}
			}
			row(got["apps"], say("Apps"), said, "")
			row(got["machines"], say("Machines"), strings.Join(named, ", "), "")
			if box.Count > 0 {
				n := say("%d wait for you", box.Count)
				if box.Count == 1 {
					n = say("%d waits for you", 1)
				}
				row(true, say("Inbox"), n, "inbox")
			} else {
				row(got["inbox"], say("Inbox"), say("nothing waits"), "")
			}
			if n := len(wait); n > 0 {
				row(true, say("Updates"), say("%d apps", n), "apps update")
			}
			ver := own.Version
			if own.Latest != "" && own.Latest != own.Version {
				if own.RunsAt != "" {
					ver += ", " + say("%s comes %s", own.Latest, clockAt(own.RunsAt))
				} else {
					ver += ", " + safe(own.Says)
				}
			}
			row(got["platform"], say("Platform"), ver, "")
			a.facts(rows...)
			if details && len(h.Findings) > 0 {
				slices.SortStableFunc(h.Findings, func(x, y finding) int { return cmp.Compare(x.Severity, y.Severity) })
				for _, f := range h.Findings {
					st := care
					if f.Severity == "fail" {
						st = bad
					}
					a.tellOut("\n%s %s  %s\n%s", a.paint(st, "●"), a.paint(bold, safe(f.Component)), a.paint(dim, ago(a.now(), f.Since)), indent(wrap(safe(f.Detail), a.lineWidth()), "  "))
				}
			} else if len(h.Findings) > 0 {
				a.hint(Name + " status --details")
			}
			return nil
		})
	}}
	c.Flags().BoolVar(&details, "details", false, say("Every finding of the checks"))
	return ops(c, "cellHealth", "listApps", "listNodes", "listInbox", "listUpdates", "getPlatformUpdate")
}

// asked runs a call that shows it is under way.
func (a *app) asked(ctx context.Context, text string, call func(context.Context) error) error {
	d := a.doing(text)
	defer d.end()
	return call(ctx)
}
