package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// planned sets planned work on a machine for a while, or ends it (E-420):
// cellctl planned <machine> <duration>|end. The machine's watchdog and the
// cell's health checks leave it alone until then. It returns the exit code.
func planned(ctx context.Context, c client.Client, args []string, w io.Writer, now time.Time) int {
	if len(args) != 2 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	name, how := args[0], args[1]
	var d time.Duration
	if how != "end" {
		var err error
		if d, err = time.ParseDuration(how); err != nil || d <= 0 || d > cell.MaxPlanned {
			fmt.Fprintf(os.Stderr, "%q: say how long, up to 24h, such as 2h or 90m, or end\n", how)
			return 2
		}
	}
	if err := c.Get(ctx, client.ObjectKey{Name: name}, &corev1.Node{}); err != nil {
		fmt.Fprintf(os.Stderr, "machine %s: %v\n", name, err)
		return 1
	}
	said, err := cell.ReadMachines(ctx, c)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	m := said[name]
	switch {
	case how != "end":
		m.Planned = &cell.Window{Until: now.Add(d).UTC().Truncate(time.Second), By: plannedBy()}
	case m.Planned == nil || !m.Planned.Until.After(now):
		_, _ = fmt.Fprintf(w, "%s has no planned work\n", name)
		return 0
	default:
		m.Planned.Until = now.UTC().Truncate(time.Second)
	}
	if err := cell.PutMachine(ctx, c, name, m); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if how == "end" {
		_, _ = fmt.Fprintf(w, "planned work on %s ended: its watchdog and the health checks look after it again\n", name)
	} else {
		_, _ = fmt.Fprintf(w, "planned work on %s until %s: its watchdog and the health checks leave it alone until then\n", name, m.Planned.Until.Local().Format("15:04 MST"))
	}
	return 0
}

// plannedBy names who set planned work from the server's command line.
func plannedBy() string {
	for _, v := range []string{"SUDO_USER", "USER"} {
		if u := os.Getenv(v); u != "" {
			return u + " (cellctl)"
		}
	}
	return "cellctl"
}
