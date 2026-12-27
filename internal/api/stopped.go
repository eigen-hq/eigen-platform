package api

import (
	"context"
	"fmt"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

const (
	// stoppedAfter is how long the cell may go without a finished check
	// before the admins hear of it (E-1054): a new release and a move off a
	// machine that died take less.
	stoppedAfter = 12 * time.Minute
	// backAfter is how long the checks come again before that is told: an
	// operator that dies anew within it is one incident.
	backAfter = 10 * time.Minute
)

// watchChecks tells the admins when the operator stopped, which looks after
// everything else and tells everything else (E-1054), and once more when it is
// back. What was told is kept, so neither a restart nor another API pod tells
// it again before a week is over. A platform update and planned work are no
// failure: the time counts anew after them, as it does when this pass starts,
// for the cell may have been off.
func (s *Server) watchChecks() func(context.Context) error {
	// stopped is what was told; noted, that the Secret says so. Once told it is
	// not told anew each minute, even while the Secret takes nothing.
	var stopped *notify.Stopped
	noted := true
	var watched, next, back time.Time
	note := func(ctx context.Context) error {
		err := notify.SetStopped(ctx, s.Kube, stopped)
		noted = err == nil
		return err
	}
	return func(ctx context.Context) error {
		now := s.now().UTC()
		if now.Before(next) {
			return nil
		}
		if watched.IsZero() {
			at, err := notify.ReadStopped(ctx, s.Kube)
			if err != nil {
				return err
			}
			watched, stopped = now, at
		}
		if !noted {
			if err := note(ctx); err != nil {
				return err
			}
		}
		st, err := health.Load(ctx, s.Kube, now)
		if err != nil {
			return err
		}
		switch {
		case st.Checked.IsZero(): // still being set up
			next = now.Add(stoppedAfter)
			return nil
		case !st.Stale() && stopped == nil:
			next = st.Checked.Add(stoppedAfter) // no sooner can it be that long
			return nil
		case !st.Stale():
			if back.IsZero() {
				back = now
			}
			if now.Sub(back) < backAfter {
				return nil
			}
			if _, err := s.tellAll(ctx, cell.Letter{Subject: "Your cell looks after itself again", Feels: cell.Glad, Say: []string{
				fmt.Sprintf("It had stopped on %s. For the last %s it has checked itself every minute again.", stopped.Since.UTC().Format(cell.Stamp), cell.Took(backAfter)),
				"Backups, updates and repairs that were due meanwhile come by themselves. You do not have to do anything."},
				See: "See how your cell is now"}, now); err != nil {
				return err
			}
			stopped = nil
			return note(ctx)
		case stopped != nil && now.Sub(stopped.Told) < health.RemindAfter:
			back = time.Time{}
			// The operator brings the ways what they missed; it is away. What
			// can wait waits for it.
			nobody := func(context.Context) ([]cell.Reader, error) { return nil, nil }
			return notify.Later(ctx, s.Kube, s.Send, nobody, s.urgent, now)
		}
		back = time.Time{}
		if planned, err := s.restsNow(ctx, now); err != nil || planned {
			watched = now
			return err
		}
		if now.Sub(st.Checked) < stoppedAfter || now.Sub(watched) < stoppedAfter {
			return nil
		}
		went, err := s.tellAll(ctx, cell.Letter{Subject: "Your cell has stopped looking after itself", Feels: cell.Alarmed, Say: []string{
			fmt.Sprintf("Since %s your cell has not checked itself. Your apps keep running, but until that works again nothing is repaired, no new backup is made, no update comes, and you hear of no other problem.", st.Checked.UTC().Format(cell.Stamp)),
			"What helps most often: restart the cell's first machine, with the restart button at its hosting provider or on the machine itself. The apps on it are away for a few minutes. The cell tells you once it looks after itself again."},
			See: "See what else is known",
			Raw: "the operator finished no health check since then; on the first machine sudo k3s kubectl -n " + cell.SystemNamespace + " get pods shows its state, and rollout restart deployment/cell-operator starts it anew"}, now)
		if err != nil || !went {
			return err // nowhere to tell it yet: tried again
		}
		stopped = &notify.Stopped{Since: st.Checked, Told: now}
		return note(ctx)
	}
}

// restsNow tells whether the operator may be away as planned: a platform
// update replaces it, or an admin works on a machine.
func (s *Server) restsNow(ctx context.Context, now time.Time) (bool, error) {
	u, err := cell.ReadPlatformUpdate(ctx, s.Kube)
	if err != nil || u.Active(now) {
		return true, err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	for _, m := range said {
		if m.Planned != nil && m.Planned.Until.After(now) {
			return true, nil
		}
	}
	return false, err
}

// tellAll sends l to every admin an emergency reaches and to the channels;
// went is false while the cell has neither mail nor a channel.
func (s *Server) tellAll(ctx context.Context, l cell.Letter, now time.Time) (went bool, err error) {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return false, err
	}
	l.Link, l.Domain = "https://"+cfg.Host("console")+"/", cfg.Domain
	to, unknown := s.urgent(ctx)
	told, err := notify.Tell(ctx, s.Kube, s.Send, notify.Message{Letter: l, To: to, Unknown: unknown}, now)
	return !told.Nowhere, err
}

// urgent are the admins an emergency is mailed to.
func (s *Server) urgent(ctx context.Context) ([]cell.Reader, error) {
	admins, err := notify.Admins(ctx, s.Kube, s.Identity.ListUsers)
	if err != nil {
		return nil, err
	}
	channels, err := notify.Read(ctx, s.Kube)
	var to []cell.Reader
	for _, a := range admins {
		if a.Urgent(len(channels)) {
			to = append(to, a.Reader())
		}
	}
	return to, err
}
