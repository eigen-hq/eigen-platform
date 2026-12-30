package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Upkeep is what the passes ask of the platform's database beside its stores.
type Upkeep interface {
	// RelinkContext links what belongs together in the context index anew.
	RelinkContext(ctx context.Context) error
	PruneAttachments(ctx context.Context) error
	PruneQuarantine(ctx context.Context) error
	// EndCutOff ends the records of what a pod that went was doing.
	EndCutOff(ctx context.Context) error
	// Forget lets go of what is kept longer than its time (E-1078).
	Forget(ctx context.Context, now time.Time) error
}

// repeated is one look over the cell, made again and again: it finds what is to
// do now and does it.
type repeated struct {
	// what the pass does, for the log when it fails.
	what  string
	every time.Duration
	// waits: it mostly fails because something is not up yet, which is no
	// error.
	waits bool
	// memory: it lists what the API keeps in memory (E-991).
	memory bool
	run    func(context.Context) error
}

// in is the context the pass runs in.
func (p repeated) in(ctx context.Context) context.Context {
	if p.memory {
		return context.WithValue(ctx, looksOver{}, true)
	}
	return ctx
}

// RunPasses starts the passes over the cell, which end with ctx. They run in
// one API pod, the one that holds the Lease (E-537): two would record, mail
// and meter everything twice.
func (s *Server) RunPasses(ctx context.Context, db Upkeep) {
	s.Leads(ctx)
	for _, p := range s.passes(db) {
		go s.repeat(ctx, p)
	}
	// These two also wake when somebody does something.
	go s.keepRequests(ctx)
	go s.keepMeaning(ctx)
	// What belongs together goes by the rules of this release (E-466).
	go s.once(ctx, "the links in the context index", db.RelinkContext)
	// The guide of this release with this cell's addresses (E-406); the
	// domain changes only with a new install, which starts the API again.
	go s.once(ctx, "the guide in the context index", func(ctx context.Context) error { return s.WriteGuide(ctx, s.Domain) })
}

// passes are all of them, each with what it keeps from one time to the next.
func (s *Server) passes(db Upkeep) []repeated {
	var (
		recorded = map[string]bool{}
		metered  = map[string]time.Time{}
		booked   bookingRounds
		looked   time.Time
		quiet    time.Time
		ended    = map[string]bool{}
		written  = map[string]string{}
		adopted  bool
	)
	return []repeated{
		s.pushes(),
		{what: "sending the calls rules let run by themselves", every: 3 * time.Second, memory: true, run: s.sendCalls},
		{what: "the move from the old provider", every: 3 * time.Second, waits: true, run: s.driveSwitch},
		{what: "the move to a new server", every: 3 * time.Second, waits: true, run: s.watchMoveOut(&quiet)},
		{what: "exports", every: 15 * time.Second, waits: true, run: s.keepExports},
		{what: "going on with the move that stopped", every: 15 * time.Second, waits: true, run: s.goOnMoving},
		{what: "the hosting profile or the first invite", every: 15 * time.Second, run: s.keepHosting},
		{what: "sending mail as before the move", every: mailAgain, run: s.sendAsBefore},
		{what: "the machines booked at the host", every: 15 * time.Second, run: func(ctx context.Context) error { return s.keepBookings(ctx, &booked) }},
		{what: "recording the operator's runs", every: 30 * time.Second, memory: true, run: func(ctx context.Context) error { return s.recordRuns(ctx, recorded) }},
		{what: "recording what breaks", every: 30 * time.Second, memory: true, run: func(ctx context.Context) error { return s.recordIncidents(ctx, ended) }},
		{what: "keeping the tasks in the platform database", every: 30 * time.Second, memory: true, run: func(ctx context.Context) error { return s.keepHeaders(ctx, written, &adopted) }},
		{what: "security warnings", every: 30 * time.Second, run: s.warnSecurity},
		{what: "whether the identity holds what was set", every: time.Minute, waits: true, run: s.watchSignIn()},
		{what: "the cases of data that may have got out", every: 30 * time.Second, run: s.keepBreaches},
		{what: "what the agents owe people", every: 30 * time.Second, memory: true, run: s.keepWord},
		{what: "whether the cell still looks after itself", every: time.Minute, run: s.watchChecks()},
		{what: "ending support access", every: 30 * time.Second, run: s.expireSupport},
		{what: "ending week-old sign-ins of who has a role", every: staysEvery, waits: true, run: s.endStays},
		{what: "ending outside assistants after a new password", every: time.Minute, waits: true, run: s.endOutsideAssistants()},
		{what: "making people's figures", every: 5 * time.Second, waits: true, run: s.makeFigures()},
		{what: "ending what was cut off", every: time.Minute, waits: true, run: db.EndCutOff},
		{what: "metering keys", every: time.Minute, memory: true, run: s.keyMeter()},
		{what: "looking after the videos being made", every: 10 * time.Second, waits: true, run: s.keepMade},
		{what: "sending traces", every: time.Minute, memory: true, run: s.sendTraces},
		{what: "metering DNS lookups", every: time.Minute, memory: true, run: func(ctx context.Context) (err error) {
			looked, err = s.meterLookups(ctx, looked)
			return err
		}},
		{what: "metering traffic", every: time.Minute, memory: true, run: func(ctx context.Context) error { return s.meterTraffic(ctx, metered) }},
		{what: "protection", every: time.Minute, run: s.protectionKeeper()},
		{what: "leaves on their date", every: time.Minute, run: s.runLeaves},
		{what: "telling the cell's host which release runs", every: time.Minute, waits: true, run: s.hostNews()},
		{what: "sweeping what apps wrote into the context index", every: time.Minute, memory: true, run: s.sweepAppEntries},
		{what: "closing the link for the first person", every: time.Minute, run: s.endFirstLink},
		{what: "setting postmaster and abuse", every: time.Minute, waits: true, run: s.syncAdminMail},
		{what: "going on with mailboxes that become shared", every: time.Minute, waits: true, run: s.finishShares},
		{what: "addresses for people without one", every: time.Minute, waits: true, run: s.giveAddresses},
		{what: "telling people what waits for them", every: 5 * time.Minute, waits: true, memory: true, run: s.tellWaiting},
		{what: "watching repositories for new commits", every: 5 * time.Minute, memory: true, run: s.watchCommits},
		{what: "deleting removed people", every: time.Hour, run: s.deleteRemoved},
		{what: "moving what ended long ago out of the cluster", every: time.Hour, memory: true, run: s.archive},
		// Files whose time is over go within the hour, sent or read or not (E-209).
		{what: "pruning files", every: time.Hour, run: db.PruneAttachments},
		{what: "pruning the pictures and videos made", every: time.Hour, run: s.pruneMade},
		{what: "pruning the quarantine", every: time.Hour, run: db.PruneQuarantine},
		{what: "letting go of what is past its time", every: time.Hour, run: func(ctx context.Context) error { return db.Forget(ctx, s.now()) }},
		{what: "conversations with people's assistants", every: time.Minute, run: s.PassTalks},
		{what: "pruning what the API pods share", every: time.Hour, run: s.PruneShared},
	}
}

// repeat makes a pass until ctx ends.
func (s *Server) repeat(ctx context.Context, p repeated) {
	level := slog.LevelError
	if p.waits {
		level = slog.LevelWarn
	}
	cell.Every(p.in(ctx), p.run, func() time.Duration { return p.every }, func(err error) { s.log().Log(ctx, level, p.what, "error", err) })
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

// Retry runs f until it succeeds or the context ends (the identity may still
// be starting).
func Retry(ctx context.Context, log *slog.Logger, what string, f func() error) error {
	for {
		err := cell.Try(ctx, func(context.Context) error { return f() })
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
