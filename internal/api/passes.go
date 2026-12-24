package api

import (
	"context"
	"log/slog"
	"time"
)

// Upkeep is what the passes ask of the platform's database beside its stores.
type Upkeep interface {
	// RelinkContext links what belongs together in the context index anew.
	RelinkContext(ctx context.Context) error
	PruneAttachments(ctx context.Context) error
	PruneQuarantine(ctx context.Context) error
}

// RunPasses starts the passes over the cell, which end with ctx. They run in
// one API pod, the one that holds the Lease (E-537): two would record, mail
// and meter everything twice.
func (s *Server) RunPasses(ctx context.Context, db Upkeep) {
	s.Leads(ctx)
	for _, p := range []struct {
		pass  func(ctx context.Context, every time.Duration)
		every time.Duration
	}{
		{s.RecordRuns, 30 * time.Second},
		{s.KeepTaskHeaders, 30 * time.Second},
		{s.WarnSecurity, 30 * time.Second},
		{s.MeterKeys, time.Minute},
		// Apps that ask for them get what the agents did (E-774).
		{s.SendTraces, time.Minute},
		{s.MeterLookups, time.Minute},
		{s.MeterTraffic, time.Minute},
		// The edge as its settings say, the flood rule and the mail guard
		// (E-541).
		{s.KeepProtection, time.Minute},
		{s.WatchCommits, 5 * time.Minute},
		// What staff asked for moves on and is told of (E-494 to E-496).
		{s.KeepRequests, 5 * time.Second},
		// Who leaves today loses their access on time (E-627).
		{s.RunLeaves, time.Minute},
		// The cell's host hears which release runs (E-750).
		{s.TellHost, time.Minute},
		// What agents promised comes due (E-555).
		{s.KeepPromises, 30 * time.Second},
		// The calls rules let run by themselves go once their app is backed
		// up (E-618).
		{s.SendCalls, 3 * time.Second},
		{s.KeepExports, 15 * time.Second},
		// A move an API restart interrupted goes on (E-631).
		{s.KeepMoving, 15 * time.Second},
		// A company's move from Microsoft or Google (E-960).
		{s.KeepSwitchover, 3 * time.Second},
		{s.SweepAppEntries, time.Minute},
		// Removed people go 20 days after their removal (E-271).
		{s.DeleteRemoved, time.Hour},
		{s.ExpireSupport, 30 * time.Second},
		// The hosting profile's support account (E-473) and the first person's
		// invite (E-474); without either it has nothing to do.
		{s.KeepHosting, 15 * time.Second},
		// The link the installation ended with goes once someone runs the cell (E-681).
		{s.KeepFirstLink, time.Minute},
		// The machines booked at the host come in by themselves (E-660).
		{s.KeepBookings, 15 * time.Second},
		// postmaster@ and abuse@ reach the admins (E-273).
		{s.KeepAdminMail, time.Minute},
		// Everyone who may open an app has an address there (E-540).
		{s.KeepAddresses, time.Minute},
	} {
		go p.pass(ctx, p.every)
	}
	go s.WatchPush(ctx)
	go s.KeepMeaning(ctx)
	// What belongs together goes by the rules of this release (E-466).
	go s.once(ctx, "the links in the context index", db.RelinkContext)
	// The guide of this release with this cell's addresses (E-406); the
	// domain changes only with a new install, which starts the API again.
	go s.once(ctx, "the guide in the context index", func(ctx context.Context) error { return s.WriteGuide(ctx, s.Domain) })
	// Files whose time is over go within the hour, sent or read or not (E-209).
	go s.prune(ctx, db, time.Hour)
}

// once does what a release does once after it starts, and tries again until it
// is done.
func (s *Server) once(ctx context.Context, what string, f func(context.Context) error) {
	_ = Retry(ctx, s.log(), what, func() error {
		err := f(ctx)
		if err != nil {
			s.log().Error("not done yet", "what", what, "error", err)
		}
		return err
	})
}

// prune takes away what is past its time.
func (s *Server) prune(ctx context.Context, db Upkeep, every time.Duration) {
	for tick := time.NewTicker(every); ; {
		for _, p := range []struct {
			what string
			f    func(context.Context) error
		}{{"files", db.PruneAttachments}, {"the quarantine", db.PruneQuarantine}, {"what the API pods share", s.PruneShared}} {
			if err := p.f(ctx); err != nil && ctx.Err() == nil {
				s.log().Error("pruning "+p.what, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Retry runs f until it succeeds or the context ends (the identity may still
// be starting).
func Retry(ctx context.Context, log *slog.Logger, what string, f func() error) error {
	for {
		err := f()
		if err == nil {
			return nil
		}
		log.Info("waiting", "for", what, "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}
