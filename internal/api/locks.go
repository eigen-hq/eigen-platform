package api

import (
	"context"
	"net/http"
	"sync"
)

// Locks hold a name across every API process (E-537), so the API runs as
// several pods and updates pod by pod: the platform database's.
type Locks interface {
	Lock(ctx context.Context, name string) (func(), error)
	TryLock(ctx context.Context, name string) (func(), bool, error)
}

// The names locked. Each keeps one kind of change in one order.
const (
	// lockAsking: counting a task's children and making one (E-165).
	lockAsking = "asking"
	// lockProposing: an agent's proposal and the checks of its task's
	// changes as one step.
	lockProposing = "proposing"
	// lockMyTools, with a person's ID: their tools from outside the cell and
	// the renewals of their access.
	lockMyTools = "tools/"
	// lockRemote: changes to remote agents and MCP servers and their tokens.
	lockRemote = "remote"
	// lockMail: a new mail password and a person's lock, removal or reset
	// (E-215), an invite and a change of its address.
	lockMail = "mail"
	// lockBudget: one budget warning at a time checks, sends and marks.
	lockBudget = "budget"
	// lockRequests: a request's change and its stamp (E-494).
	lockRequests = "requests"
	// lockDeciding: one admin's decision on requests at a time.
	lockDeciding = "deciding"
	// lockMailGuard: the held mail senders and their counts (E-541).
	lockMailGuard = "mail-guard"
	// lockModels: a save of the model providers and the view it saved
	// (E-211).
	lockModels = "models"
	// lockReporting: looking for the task about a problem and opening one
	// (E-892).
	lockReporting = "reporting"
	// lockMoving: the move under way (E-508), held while it runs.
	lockMoving = "moving"
	// lockSwitching: driving a company's move from Microsoft or Google
	// (E-960); lockSwitchover: one change of its state, never held long.
	lockSwitching  = "switching"
	lockSwitchover = "switchover"
)

// appending is how many tasks may hold their lock in this process at once: a
// lock keeps a connection to the database (store.DB.Lock) and its holder needs
// a second one, so a lock for each of twenty tasks would leave none to go on
// with.
var appending = make(chan struct{}, 8)

// lockTask holds the lock of one task: a transcript post, a step and a claim
// that takes the task up again go one after the other (E-184), so a post of
// the run's older process either lands before the claim answers or reads the
// new attempt and is refused. Two tasks share nothing it guards. Its holder
// takes no other lock, so whoever waits here never waits for themselves.
func (s *Server) lockTask(ctx context.Context, task string) (func(), error) {
	select {
	case appending <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	unlock, err := s.lock(ctx, "appending/"+task)
	if err != nil {
		<-appending
		return nil, err
	}
	return func() { unlock(); <-appending }, nil
}

// localLocks stand in without the database: tests run one process.
var localLocks sync.Map

// lock holds name until the returned func.
func (s *Server) lock(ctx context.Context, name string) (func(), error) {
	if s.Locks != nil {
		unlock, err := s.Locks.Lock(ctx, name)
		if err != nil {
			return nil, errorf(http.StatusServiceUnavailable, "The cell's own database does not answer | Nothing changed. It may be starting. | Try again in a minute. | raw: %v", err)
		}
		return unlock, nil
	}
	m, _ := localLocks.LoadOrStore(name, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock, nil
}

// tryLock holds name if no one does; false while another holds it.
func (s *Server) tryLock(ctx context.Context, name string) (func(), bool, error) {
	if s.Locks != nil {
		unlock, ok, err := s.Locks.TryLock(ctx, name)
		if err != nil {
			return nil, false, errorf(http.StatusServiceUnavailable, "The cell's own database does not answer | Nothing changed. It may be starting. | Try again in a minute. | raw: %v", err)
		}
		return unlock, ok, nil
	}
	m, _ := localLocks.LoadOrStore(name, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	if !mu.TryLock() {
		return nil, false, nil
	}
	return mu.Unlock, true, nil
}
