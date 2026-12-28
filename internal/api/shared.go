package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Shared is what every API pod reads alike (E-620), so two pods on two
// machines give the same answers: the platform database's, or memory for
// one process (tests). Pods tell each other with Tell (tellPods); each hears it
// through Listen (main) as Heard.
type Shared interface {
	Tell(ctx context.Context, msg string) error
	// The turn a running task's agent is in (E-248), by the task's UID.
	Say(ctx context.Context, task, message, text, reasoning string, max int) error
	EndTurn(ctx context.Context, task string) error
	Step(ctx context.Context, task string, n int, call string) error
	StepDone(ctx context.Context, task string, n int) error
	Turn(ctx context.Context, task string) (store.Turn, error)
	// Spend spends a call of a rate limit's bucket (E-437).
	Spend(ctx context.Context, key string, every time.Duration, burst int) (time.Duration, error)
	// The addresses an agent's task may read (E-359), by the task's UID.
	Saw(ctx context.Context, task string, urls []string) error
	Seen(ctx context.Context, task string, urls []string) (bool, error)
	// Small state by name: a sign-in under way, a move, what the passes
	// found for the search.
	PutState(ctx context.Context, name string, value []byte) error
	State(ctx context.Context, name string) ([]byte, error)
	TakeState(ctx context.Context, name string) ([]byte, error)
	ChangeState(ctx context.Context, name string, change func([]byte) ([]byte, error)) error
	States(ctx context.Context, prefix string) (map[string][]byte, error)
	PruneShared(ctx context.Context, prefix string, age time.Duration) error
}

// PruneShared drops what no pod needs any more: sign-ins never finished,
// links and downloads that ended when somebody signed in last and on what.
func (s *Server) PruneShared(ctx context.Context) error {
	return errors.Join(s.shared().PruneShared(ctx, signinState, signinFor), s.shared().PruneShared(ctx, handoffState, handoffKept), s.shared().PruneShared(ctx, passState, passFor), s.shared().PruneShared(ctx, againState, today),
		s.shared().PruneShared(ctx, deviceState, keycloak.LongestStay), s.shared().PruneShared(ctx, talkState, talkKept))
}

// shared is Shared, or this process's memory without it.
func (s *Server) shared() Shared {
	if s.Shared != nil {
		return s.Shared
	}
	s.localOnce.Do(func() { s.local = &store.Memory{} })
	return s.local
}

// tellPods tells msg to every API pod, this one included. A word that does not
// get through is lost like one a stream missed: what it says comes again
// with the next change.
func (s *Server) tellPods(ctx context.Context, msg string) {
	if s.Shared == nil {
		s.Heard(msg)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := s.Shared.Tell(ctx, msg); err != nil {
		s.log().Warn("not told to the API pods", "what", msg, "error", err)
	}
}

// dbDown answers a call the platform database did not answer for.
func dbDown(err error) error {
	return upstream(http.StatusServiceUnavailable, err, "The cell's own database does not answer")
}

// What the pods tell each other.
const (
	// toldTurn <uid>: a task's turn moved.
	toldTurn = "turn"
	// toldTask <name> <uid>: a task's transcript grew, which changes no
	// resource, and so its turn ended.
	toldTask = "task"
	// toldStep <name> <uid> <n> [<call>]: step n of a task runs call, or
	// has its answer without one.
	toldStep = "step"
	// toldRequests: a request changed; the leader moves it on now.
	toldRequests = "requests"
	// toldMeaning: an admin chose another model for the search.
	toldMeaning = "meaning"
	// toldAccess [<username> ...]: what these people may do or open changed,
	// without a name everybody's.
	toldAccess = "access"
	// toldSignOut <sid>: the sign-in with that session id ended.
	toldSignOut = "signout"
)

// Heard takes what an API pod told.
func (s *Server) Heard(msg string) {
	kind, rest, _ := strings.Cut(msg, " ")
	switch kind {
	case toldTurn:
		s.turns.tell(rest, news{})
	case toldTask:
		name, uid, _ := strings.Cut(rest, " ")
		s.grown.send(name)
		s.turns.tell(uid, news{})
	case toldStep:
		f := strings.SplitN(rest, " ", 4)
		if len(f) < 3 {
			s.log().Warn("an API pod told a step this one does not read", "what", msg)
			return
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			s.log().Warn("an API pod told a step this one does not read", "what", msg)
			return
		}
		s.grown.send(f[0])
		st := news{step: n}
		if len(f) == 4 {
			st.call = f[3]
		}
		s.turns.tell(f[1], st)
	case toldRequests:
		select {
		case s.kicks() <- struct{}{}:
		default:
		}
	case toldMeaning:
		select {
		case s.meaningWake() <- struct{}{}:
		default:
		}
	case toldSignOut:
		if s.SignInEnded != nil {
			s.SignInEnded(rest)
		}
		s.signedOuts.send(rest)
	case toldAccess:
		who := strings.Fields(rest)
		if len(who) == 0 {
			who = []string{""}
		}
		for _, name := range who {
			s.rights.forget(name, s.now())
			s.reach.send(name)
		}
	}
}

// Lost is told that words may have gone missing: the open streams end,
// and their clients read again when they reconnect. One of the words may have
// been about somebody's access, so each token is checked anew too.
func (s *Server) Lost(err error) {
	if last := s.lostSaid.Load(); err != nil && !errors.Is(err, context.Canceled) && time.Now().Unix()-last >= 60 && s.lostSaid.CompareAndSwap(last, time.Now().Unix()) {
		s.log().Warn("the API pods' words are not heard: the open streams end, and this pod listens again", "error", err)
	}
	if s.Forget != nil {
		s.Forget()
	}
	s.turns.drop()
	s.grown.drop()
	s.reach.drop()
	s.signedOuts.drop()
}

// Leads marks this pod as the one that runs the passes over the cell until
// ctx ends.
func (s *Server) Leads(ctx context.Context) {
	s.leading.Store(true)
	context.AfterFunc(ctx, func() { s.leading.Store(false) })
}

// news is what a task's stream hears: that its turn moved (step 0), or
// that step started call or got its answer ("").
type news struct {
	step int
	call string
}

// wakes are this pod's task streams by the UID of the task they follow.
type wakes struct {
	mu   sync.Mutex
	subs map[string]map[chan news]struct{}
}

// follow hears the news of task uid. The channel closes when the stream is
// behind or words may have gone missing: the client reconnects and is
// shown the turn as it is.
func (w *wakes) follow(uid string) (chan news, func()) {
	ch := make(chan news, 64)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.subs == nil {
		w.subs = map[string]map[chan news]struct{}{}
	}
	if w.subs[uid] == nil {
		w.subs[uid] = map[chan news]struct{}{}
	}
	w.subs[uid][ch] = struct{}{}
	return ch, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if _, ok := w.subs[uid][ch]; ok {
			delete(w.subs[uid], ch)
			if len(w.subs[uid]) == 0 {
				delete(w.subs, uid)
			}
		}
	}
}

func (w *wakes) tell(uid string, n news) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for ch := range w.subs[uid] {
		select {
		case ch <- n:
		default:
			delete(w.subs[uid], ch)
			close(ch)
		}
	}
}

func (w *wakes) drop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, subs := range w.subs {
		for ch := range subs {
			close(ch)
		}
	}
	w.subs = nil
}
