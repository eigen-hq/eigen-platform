package api

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"golang.org/x/time/rate"
)

// Rate limits (E-437). Every call counts against its caller: a person, an
// agent or an app by its account, a call without one by its address. The
// figures sit far above what people and the cell's own agents do (about ten
// calls a second per person at the busiest minute), so they stop a loop
// gone wrong or a flood, never work. What costs something outside the call
// itself (mail to outside, builds, backups, agent work, an open
// registration) has a tighter limit of its own on top.

// limit is a token bucket: n calls per window on average, burst of them at
// once.
type limit struct {
	what   string // what the caller did too often, for the answer
	n      int
	window time.Duration
	burst  int
}

var (
	// callLimit is every call of a signed-in caller: a page of the console
	// asks a few dozen things at once.
	callLimit = limit{"calls", 20, time.Second, 200}
	// anonLimit is every call without an account, per address.
	anonLimit = limit{"calls from your address", 10, time.Second, 50}
	// handsLimit is what a person types and points at on a screen, which goes
	// out as it happens and is counted apart from their other calls (E-1617).
	handsLimit = limit{"movements on a screen", 40, time.Second, 200}
	// costly are the operations that cost something beyond the call.
	costly = map[string]limit{}
)

const screenInput = "POST /v0/me/assistant/screen/{view}/input"

// a2aMessages stands in costly for the messages of an outside agent: they
// give an agent work. Its other calls on the same path, how a task stands
// above all, cost no more than any call.
const a2aMessages = "A2A message"

func init() {
	for what, l := range map[limit][]string{
		// Mail to people outside the cell: an invitation goes to every
		// newcomer of a company at once, a loop sends spam in its name.
		{"mails to people", 300, 24 * time.Hour, 300}: {"POST /v0/users/{name}/invite", "POST /v0/channels/{name}/test"},
		// Each new address gets a code by mail, wherever it is: without a
		// limit an account writes to anyone in the company's name.
		{"changes of your mail address", 20, time.Hour, 10}: {"PUT /v0/me/mail-address"},
		{"builds", 60, time.Hour, 20}: {
			"POST /v0/deploys", "POST /v0/deploys/upload", "POST /v0/deploys/{name}/start",
			"POST /v0/deploys/{name}/adjust", "POST /v0/deploys/{name}/again",
		},
		{"backups and restores", 30, time.Hour, 10}: {
			"POST /v0/backups", "POST /v0/apps/{name}/backups", "POST /v0/apps/{name}/restore",
			"POST /v0/apps/{name}/copy", "POST /v0/mail/restore",
		},
		// Model money has its budgets (E-169); this stops a loop that opens
		// tasks long before a budget would.
		{"tasks for agents", 120, time.Hour, 30}: {"POST /v0/tasks", a2aMessages, "POST /v0/agents/{name}/messages"},
		// A few are what a person needs at once (E-494).
		{"requests", 20, 24 * time.Hour, 20}:   {"POST /v0/me/requests"},
		{"voice requests", 600, time.Hour, 60}: {"POST /v0/transcriptions", "POST /v0/speech"},
		{"calls to services outside the cell", 1200, time.Hour, 120}: {
			"POST /v0/mcp-servers/{name}/tools/{tool}", "POST /v0/remote-agents/{name}/messages",
		},
		// Anyone may register an assistant; one person registers a few.
		{"assistant registrations from your address", 30, time.Hour, 10}: {"POST " + RegistrationPath},
		// A sign-in may read an assistant's document on the internet.
		{"assistant sign-ins from your address", 120, time.Hour, 40}: {"GET " + AuthorizePath},
	} {
		for _, r := range l {
			costly[r] = what
		}
	}
}

// unlimited are the probes of the cell itself.
// The ingress asks /v0/geo/pass for each request a country rule filters
// (E-547): a visitor's page with many parts would outrun a limit.
var unlimited = map[string]bool{"GET /healthz": true, "GET /readyz": true, "POST /v0/quarantine": true, "GET /v0/geo/pass": true,
	// All of them come from the identity's one address, and one that got lost
	// leaves somebody signed in; without its key it does nothing (E-1146).
	"POST " + cell.SignOutsPath: true,
	// The call a tool stands for counts, not the way to it (E-1200).
	"POST " + toolsPath: true}

// limiter keeps a bucket per limit and caller in this process: while the
// platform database does not answer, or without one (tests).
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	swept   time.Time
}

type bucket struct {
	*rate.Limiter
	used time.Time
}

// take spends one call of l for key, or says how long to wait.
func (lm *limiter) take(l limit, key string, now time.Time) time.Duration {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	if lm.buckets == nil {
		lm.buckets = map[string]*bucket{}
	}
	// A bucket unused for a day is full again: it goes.
	if now.Sub(lm.swept) > time.Hour {
		for k, b := range lm.buckets {
			if now.Sub(b.used) > 24*time.Hour {
				delete(lm.buckets, k)
			}
		}
		lm.swept = now
	}
	k := l.what + "\x00" + key
	b := lm.buckets[k]
	if b == nil {
		b = &bucket{Limiter: rate.NewLimiter(rate.Every(l.window/time.Duration(l.n)), l.burst)}
		lm.buckets[k] = b
	}
	b.used = now
	r := b.ReserveN(now, 1)
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return d
	}
	return 0
}

// limited checks the limits of a call to rt by c (nil without an account).
func (s *Server) limited(rt route, r *http.Request, c *Caller) error {
	key := rt.method + " " + rt.path
	if !s.RateLimits || unlimited[key] {
		return nil
	}
	if c == nil {
		return s.within(r.Context(), "address "+clientAddress(r), anonLimit, costly[key])
	}
	if key == screenInput {
		return s.within(r.Context(), c.account(), handsLimit)
	}
	return s.within(r.Context(), c.account(), callLimit, costly[key])
}

// account is whom a caller's calls count against.
func (c *Caller) account() string {
	if c.ID == "" {
		return "user " + c.Username
	}
	return "account " + c.ID
}

// within spends one call of who in each of limits, or says which is used up.
func (s *Server) within(ctx context.Context, who string, limits ...limit) error {
	for _, l := range limits {
		if l.n == 0 {
			continue
		}
		if wait := s.spend(ctx, l, who); wait > 0 {
			return &Error{Status: http.StatusTooManyRequests, Retry: wait,
				Msg:    fmt.Sprintf("Too many %s", l.what),
				Detail: fmt.Sprintf("The cell takes at most %s.", l.per()),
				Next:   []Step{{Text: fmt.Sprintf("Try again in %s.", waitText(wait))}}}
		}
	}
	return nil
}

// spend spends one call of l for who in the buckets every API pod shares
// (E-620), or says how long to wait. A database that does not answer in a
// moment holds up no call: this pod's own buckets count meanwhile.
func (s *Server) spend(ctx context.Context, l limit, who string) time.Duration {
	// Wall time, not the API's clock: a test that stops that clock still
	// lets the buckets fill.
	if s.Shared == nil {
		return s.limits.take(l, who, time.Now())
	}
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	wait, err := s.Shared.Spend(ctx, l.what+" | "+who, l.window/time.Duration(l.n), l.burst)
	if err != nil {
		if last := s.limitsWarned.Load(); time.Now().Unix()-last >= 60 && s.limitsWarned.CompareAndSwap(last, time.Now().Unix()) {
			s.log().Warn("rate limits count in this API pod alone: the platform database does not answer", "error", err)
		}
		return s.limits.take(l, who, time.Now())
	}
	return wait
}

// per says a limit in words: "300 a day".
func (l limit) per() string {
	switch l.window {
	case 24 * time.Hour:
		return fmt.Sprintf("%d a day", l.n)
	case time.Hour:
		return fmt.Sprintf("%d an hour", l.n)
	case time.Second:
		return fmt.Sprintf("%d a second", l.n)
	}
	return fmt.Sprintf("%d in %s", l.n, cell.Took(l.window))
}

// waitText rounds a wait up for people: "4 s", "2 min".
func waitText(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(math.Ceil(d.Seconds())))
	}
	return fmt.Sprintf("%d min", int(math.Ceil(d.Minutes())))
}

// clientAddress is the caller's address: the ingress puts the visitor's
// own one in X-Real-Ip (E-436); a call from inside the cell has none. An
// IPv6 address counts by its /64, which one connection usually holds.
func clientAddress(r *http.Request) string {
	ip, err := netip.ParseAddr(r.Header.Get("X-Real-Ip"))
	if err != nil {
		a, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip, err = netip.ParseAddr(a); err != nil {
			return a
		}
	}
	if ip.Is6() && !ip.Is4In6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.Unmap().String()
}
