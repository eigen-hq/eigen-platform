package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The mail guard (E-541): every sender's mail is limited an hour and a
// day, and a sender who sends like a spammer is held. Held mail waits in
// the queue, never dropped, until an admin releases it (it was the
// newsletter) or locks the mailbox (someone took it over). Mail to the
// sender arrives as before.

// MailGuard is the mail server's side of limits and holds;
// *stalwart.Client.
type MailGuard interface {
	SetLimits(ctx context.Context, l stalwart.Limits) error
	KeepQueued(ctx context.Context, sender string, until time.Time) error
	SendQueuedNow(ctx context.Context, sender string) (int, error)
	DropQueued(ctx context.Context, sender string) (int, error)
}

func (s *Server) mailGuard() MailGuard {
	g, _ := s.Mailboxes.(MailGuard)
	return g
}

// mailGuardConfig is the ConfigMap in cell-system with the held senders,
// the ones an admin released, the senders' counts and how far the guard
// read the mail server's lines; it ships without data.
const mailGuardConfig = "cell-mail-guard"

// The guard's rules: a sender is held who sends to more recipients in a
// day than guardTimes its usual day and than the hour's limit, or whose
// mail bounces more than one in guardBounce of at least guardBounceMin, or
// who sends more than usual while the cell is on a blocklist. Its usual
// day is the mean of the guardDays before.
const (
	guardDays      = 14
	guardTimes     = 4
	guardBounce    = 10
	guardBounceMin = 20
	// guardReleased: a sender an admin released is not held again by the
	// rules for a day, which its mail of that day counts in.
	guardReleased = 24 * time.Hour
	// guardKeep: held mail never bounces while the hold lasts; the guard
	// moves its end on every pass.
	guardKeep = 7 * 24 * time.Hour
	// guardBy is who the guard's holds are by.
	guardBy = "the cell's mail guard"
)

type mailHold struct {
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Why      string    `json:"why" said:"platform"`
	Evidence []string  `json:"evidence,omitempty" said:"platform"`
}

// senderCount are a sender's recipients and bounces by UTC day.
type senderCount struct {
	Sent    map[string]int `json:"sent,omitempty"`
	Bounced map[string]int `json:"bounced,omitempty"`
}

// inboundDay is the cell's incoming mail on one UTC day (E-566): mail
// that reached an inbox, and mail the spam filter put into Junk.
type inboundDay struct {
	Received int `json:"received"`
	Spam     int `json:"spam"`
}

type mailGuardState struct {
	Held     map[string]mailHold     `json:"held"`
	Released map[string]time.Time    `json:"released"`
	Counts   map[string]*senderCount `json:"counts"`
	// Inbound holds a day once the guard counted on it: a day without
	// one was not counted, which is not a day without mail.
	Inbound map[string]*inboundDay `json:"inbound"`
	Read    time.Time              `json:"read"`
}

func (s *Server) mailGuardState(ctx context.Context) (mailGuardState, error) {
	st := mailGuardState{Held: map[string]mailHold{}, Released: map[string]time.Time{}, Counts: map[string]*senderCount{}, Inbound: map[string]*inboundDay{}}
	cm, err := s.systemConfig(ctx, mailGuardConfig)
	if err != nil || cm == nil {
		return st, err
	}
	for key, to := range map[string]any{"held": &st.Held, "released": &st.Released, "counts": &st.Counts, "inbound": &st.Inbound, "read": &st.Read} {
		if v := cm.Data[key]; v != "" {
			if err := json.Unmarshal([]byte(v), to); err != nil {
				return st, fmt.Errorf("configmap %s: %s: %w", mailGuardConfig, key, err)
			}
		}
	}
	return st, nil
}

// writeMailGuard writes the keys of st named.
func (s *Server) writeMailGuard(ctx context.Context, st mailGuardState, keys ...string) error {
	all := map[string]any{"held": st.Held, "released": st.Released, "counts": st.Counts, "inbound": st.Inbound, "read": st.Read}
	data := map[string]any{}
	for _, k := range keys {
		b, err := json.Marshal(all[k])
		if err != nil {
			return err
		}
		data[k] = string(b)
	}
	return s.patchConfig(ctx, mailGuardConfig, data)
}

// held are the held senders.
func (s *Server) held(ctx context.Context) (map[string]mailHold, error) {
	st, err := s.mailGuardState(ctx)
	return st.Held, err
}

type heldView struct {
	Address  string    `json:"address"`
	At       time.Time `json:"at"`
	By       string    `json:"by"`
	Why      string    `json:"why" said:"platform"`
	Evidence []string  `json:"evidence" said:"platform"`
	Says     string    `json:"says" said:"platform"`
}

func heldViews(held map[string]mailHold) []heldView {
	out := []heldView{}
	for _, a := range slices.Sorted(maps.Keys(held)) {
		h := held[a]
		out = append(out, heldView{Address: a, At: h.At, By: h.By, Why: h.Why, Evidence: append([]string{}, h.Evidence...), Says: stalwart.Hold(a)})
	}
	return out
}

// limitsOf are the mail server's limits for p and the held senders.
func limitsOf(p cell.Protection, held map[string]mailHold) stalwart.Limits {
	l := stalwart.Limits{Hour: p.MailHour, Day: p.MailDay, Senders: map[string]stalwart.Rate{}}
	for a, r := range p.Senders {
		l.Senders[a] = stalwart.Rate{Hour: r.Hour, Day: r.Day}
	}
	l.Held = slices.Sorted(maps.Keys(held))
	return l
}

// countLines adds the mail server's lines to st's counts: recipients of
// mail a sender handed in, bounces to a sender the guard counts, and the
// cell's incoming mail by day.
func countLines(st *mailGuardState, lines []cell.LogLine) {
	count := func(m *map[string]int, day string, n int) {
		if *m == nil {
			*m = map[string]int{}
		}
		(*m)[day] += n
	}
	for _, line := range lines {
		l, ok := stalwart.ParseLine(line.Msg)
		if !ok {
			continue
		}
		day := line.Time.UTC().Format(time.DateOnly)
		switch {
		case l.Event == "queue.authenticated-message-queued" && l.From != "":
			c := st.Counts[l.From]
			if c == nil {
				c = &senderCount{}
				st.Counts[l.From] = c
			}
			count(&c.Sent, day, max(len(l.To), 1))
		case l.Event == "queue.dsn-queued" || l.Event == "queue.message-queued" && l.From == "":
			for _, to := range l.To {
				if c := st.Counts[to]; c != nil {
					count(&c.Bounced, day, 1)
				}
			}
		case l.Event == "message-ingest.ham":
			inbound(st, day).Received++
		case l.Event == "message-ingest.spam":
			inbound(st, day).Spam++
		}
	}
}

// inbound is st's incoming mail of day, there from now on.
func inbound(st *mailGuardState, day string) *inboundDay {
	if st.Inbound == nil {
		st.Inbound = map[string]*inboundDay{}
	}
	d := st.Inbound[day]
	if d == nil {
		d = &inboundDay{}
		st.Inbound[day] = d
	}
	return d
}

// pruneCounts drops the days before the guard's window.
func pruneCounts(st *mailGuardState, today time.Time) {
	first := today.AddDate(0, 0, -guardDays).Format(time.DateOnly)
	for d := range st.Inbound {
		if d < first {
			delete(st.Inbound, d)
		}
	}
	for a, c := range st.Counts {
		for _, m := range []map[string]int{c.Sent, c.Bounced} {
			for d := range m {
				if d < first {
					delete(m, d)
				}
			}
		}
		if len(c.Sent) == 0 && len(c.Bounced) == 0 {
			delete(st.Counts, a)
		}
	}
}

// suspicious says why a sender's mail today looks like spam, "" when it
// does not: floor is the most a sender sends in a day without being
// looked at, listed a blocklist the cell is on.
func suspicious(c *senderCount, today time.Time, floor int, listed string) (string, []string) {
	if c == nil {
		return "", nil
	}
	day := today.Format(time.DateOnly)
	sent, bounced := c.Sent[day], c.Bounced[day]
	usual := 0
	for i := 1; i <= guardDays; i++ {
		usual += c.Sent[today.AddDate(0, 0, -i).Format(time.DateOnly)]
	}
	usual /= guardDays
	evidence := []string{fmt.Sprintf("Sent to %d recipients today; usually %d a day over the last %d days.", sent, usual, guardDays)}
	switch {
	case sent > floor && sent > guardTimes*usual:
		return fmt.Sprintf("It sent to %d recipients today, more than %d times its usual %d a day.", sent, guardTimes, usual), evidence
	case sent >= guardBounceMin && bounced*guardBounce > sent:
		return fmt.Sprintf("%d of its %d mails today bounced: it writes to addresses that do not exist, as spam does.", bounced, sent),
			append(evidence, fmt.Sprintf("%d bounces today.", bounced))
	case listed != "" && sent >= guardBounceMin && sent > 2*usual:
		return fmt.Sprintf("The cell's address is on the blocklist %s, and this sender sends more than usual.", listed),
			append(evidence, "The cell is on the blocklist "+listed+".")
	}
	return "", nil
}

// blocklisted is a blocklist the mail server's address is on, "" for
// none, from the operator's last daily check.
func (s *Server) blocklisted(ctx context.Context) (string, error) {
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: mailcheck.ReportConfigMap}, &cm); err != nil {
		return "", client.IgnoreNotFound(err)
	}
	var r mailcheck.Report
	if err := json.Unmarshal([]byte(cm.Data[mailcheck.ReportKey]), &r); err != nil {
		return "", nil // a report of another release: no list known
	}
	for _, l := range r.Blocklists {
		if l.State == "listed" {
			return l.List, nil
		}
	}
	return "", nil
}

// guardMail reads the mail server's lines since the last pass, holds the
// senders that look like spam, and keeps the server's limits and holds.
func (s *Server) guardMail(ctx context.Context, p cell.Protection, g *guard) error {
	mg := s.mailGuard()
	if mg == nil {
		return nil
	}
	now := s.now().UTC()
	unlock, err := s.lock(ctx, lockMailGuard)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := s.mailGuardState(ctx)
	if err != nil {
		return err
	}
	// At most an hour a pass, so a long pause catches up step by step.
	from := st.Read
	if from.IsZero() || from.Before(now.Add(-24*time.Hour)) {
		from = now.Add(-5 * time.Minute)
	}
	to := from.Add(time.Hour)
	if to.After(now) {
		to = now
	}
	lines, err := cell.MailLines(ctx, s.Logs, from, to)
	if err != nil {
		return err
	}
	// A full page stops at its last line, so a flood of incoming mail
	// never crowds out the mail sent after it: the next pass reads on.
	if len(lines) == cell.DNSLinesMax {
		to = lines[len(lines)-1].Time
	}
	countLines(&st, lines)
	// Today is counted, also while no mail came.
	inbound(&st, to.UTC().Format(time.DateOnly))
	pruneCounts(&st, now)
	st.Read = to
	keys := []string{"counts", "inbound", "read"}
	if p.MailHold {
		listed, err := s.blocklisted(ctx)
		if err != nil {
			return err
		}
		floor := p.MailHour
		if floor == 0 {
			floor = cell.DefaultMailHour
		}
		for _, a := range slices.Sorted(maps.Keys(st.Counts)) {
			_, held := st.Held[a]
			if held || now.Sub(st.Released[a]) < guardReleased {
				continue
			}
			why, evidence := suspicious(st.Counts[a], now, max(floor, p.Senders[a].Day), listed)
			if why == "" {
				continue
			}
			st.Held[a] = mailHold{At: now, By: guardBy, Why: why, Evidence: evidence}
			keys = append(keys, "held")
			if s.Actions != nil {
				if _, err := s.Actions.RecordAction(ctx, store.Action{Key: fmt.Sprintf("hold/%s/%d", a, now.Unix()), ActorKind: store.ByOperator,
					Actor: guardBy, Action: "holdMailSender", Targets: []string{"sender/" + a}, Detail: why,
					Outcome: store.Succeeded, StartedAt: now, EndedAt: &now}); err != nil {
					return err
				}
			}
			s.log().Warn("mail guard: sender held", "sender", a, "why", why)
		}
	}
	for a, at := range st.Released {
		if now.Sub(at) >= guardReleased {
			delete(st.Released, a)
			keys = append(keys, "released")
		}
	}
	if err := s.writeMailGuard(ctx, st, slices.Compact(slices.Sorted(slices.Values(keys)))...); err != nil {
		return err
	}
	if l := limitsOf(p, st.Held); g.limits == nil || !reflect.DeepEqual(l, *g.limits) {
		if err := mg.SetLimits(ctx, l); errors.Is(err, stalwart.ErrAsleep) {
			return nil // it sends nothing; the first pass once it runs sets them
		} else if err != nil {
			return err
		}
		g.limits = &l
	}
	for a := range st.Held {
		if err := mg.KeepQueued(ctx, a, now.Add(guardKeep)); err != nil {
			return fmt.Errorf("keeping the held mail of %s: %w", a, err)
		}
	}
	return nil
}

// guard is what the protection's passes keep between them in the pod that
// leads.
type guard struct {
	on, appSec bool
	trusted    []string
	signedIn   []string
	limits     *stalwart.Limits
}

// senderAddress reads the {address} of a path.
func senderAddress(r *http.Request) (string, error) {
	a := strings.ToLower(strings.TrimSpace(r.PathValue("address")))
	if err := mailAddress(a); err != nil {
		return "", err
	}
	return a, nil
}

func mailAddress(a string) error {
	local, domain, ok := strings.Cut(a, "@")
	if !ok || local == "" || !strings.Contains(domain, ".") || stalwart.CheckAddress(a) != nil || strings.Contains(a, "'") {
		return &Error{Status: http.StatusBadRequest, Code: "sender-address", Msg: "That is no mail address",
			Detail: fmt.Sprintf("%q is no address such as news@example.com.", a), Next: []Step{{Text: "See the senders the cell knows.", Operation: "listMailSenders"}}}
	}
	return nil
}

// syncMailLimits sets the mail server's limits now, after a person's or an
// agent's change; the guard's pass would take a minute.
func (s *Server) syncMailLimits(ctx context.Context, held map[string]mailHold) error {
	mg := s.mailGuard()
	if mg == nil {
		return nil
	}
	p, _, err := s.protection(ctx)
	if err != nil {
		return err
	}
	if err := mg.SetLimits(ctx, limitsOf(p, held)); !errors.Is(err, stalwart.ErrAsleep) {
		return err
	}
	return nil // the guard's pass sets them once it runs
}

type senderToday struct {
	Address string `json:"address"`
	Sent    int    `json:"sent"`
	Bounced int    `json:"bounced"`
	Usual   int    `json:"usual"`
}

type ownLimitView struct {
	Address string `json:"address"`
	cell.SenderLimit
}

// mailDay is the cell's mail on one UTC day (E-566): Sent and Bounced
// add up the senders' counts; Received and Spam are absent on a day the
// guard did not count incoming mail.
type mailDay struct {
	Day      time.Time `json:"day"`
	Sent     int       `json:"sent"`
	Bounced  int       `json:"bounced"`
	Received *int      `json:"received,omitempty"`
	Spam     *int      `json:"spam,omitempty"`
}

// mailDays are the cell's mail on each of the guard's days up to now's,
// today last.
func mailDays(st mailGuardState, now time.Time) []mailDay {
	y, m, d := now.UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	out := make([]mailDay, 0, guardDays)
	for i := guardDays - 1; i >= 0; i-- {
		at := today.AddDate(0, 0, -i)
		key := at.Format(time.DateOnly)
		v := mailDay{Day: at}
		for _, c := range st.Counts {
			v.Sent += c.Sent[key]
			v.Bounced += c.Bounced[key]
		}
		if in := st.Inbound[key]; in != nil {
			v.Received, v.Spam = &in.Received, &in.Spam
		}
		out = append(out, v)
	}
	return out
}

type mailSendersView struct {
	// Hour and Day hold for every sender without a limit of its own.
	Hour int            `json:"hour"`
	Day  int            `json:"day"`
	Hold bool           `json:"hold"`
	Held []heldView     `json:"held"`
	Own  []ownLimitView `json:"own"`
	// Today are the senders that sent the most today, at most 20.
	Today []senderToday `json:"today"`
	// Days are the cell's mail per day, today last.
	Days []mailDay `json:"days"`
}

// listMailSenders are the limits for mail senders, who is held and why,
// who sent the most today, and the cell's mail per day.
func (s *Server) listMailSenders(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	p, _, err := s.protection(ctx)
	if err != nil {
		return err
	}
	st, err := s.mailGuardState(ctx)
	if err != nil {
		return err
	}
	v := mailSendersView{Hour: p.MailHour, Day: p.MailDay, Hold: p.MailHold, Held: heldViews(st.Held), Own: []ownLimitView{}, Today: []senderToday{}}
	for _, a := range slices.Sorted(maps.Keys(p.Senders)) {
		v.Own = append(v.Own, ownLimitView{a, p.Senders[a]})
	}
	now := s.now().UTC()
	day := now.Format(time.DateOnly)
	for a, c := range st.Counts {
		if c.Sent[day] == 0 {
			continue
		}
		usual := 0
		for i := 1; i <= guardDays; i++ {
			usual += c.Sent[now.AddDate(0, 0, -i).Format(time.DateOnly)]
		}
		v.Today = append(v.Today, senderToday{Address: a, Sent: c.Sent[day], Bounced: c.Bounced[day], Usual: usual / guardDays})
	}
	slices.SortFunc(v.Today, func(a, b senderToday) int { return b.Sent - a.Sent })
	v.Today = v.Today[:min(len(v.Today), 20)]
	v.Days = mailDays(st, now)
	writeJSON(w, http.StatusOK, v)
	return nil
}

// holdMailSender holds a sender's mail for an admin to decide. An agent
// holds a sender itself: nothing is lost, and an admin releases it.
func (s *Server) holdMailSender(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := senderAddress(r)
	if err != nil {
		return err
	}
	var q struct {
		Why string `json:"why"`
	}
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if strings.TrimSpace(q.Why) == "" {
		return &Error{Status: http.StatusBadRequest, Code: "hold-why", Msg: "Say why the mail is held", Detail: "The admin who decides reads it first."}
	}
	if s.mailGuard() == nil {
		return noMailServer()
	}
	unlock, err := s.lock(ctx, lockMailGuard)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := s.mailGuardState(ctx)
	if err != nil {
		return err
	}
	if _, ok := st.Held[a]; ok {
		return &Error{Status: http.StatusConflict, Code: "hold-already", Msg: "Mail from " + a + " is held already",
			Detail: "An admin decides: release it or lock the mailbox.", Next: []Step{{Text: "See the held senders.", Operation: "listMailSenders"}}}
	}
	st.Held[a] = mailHold{At: s.now().UTC(), By: c.Username, Why: q.Why}
	delete(st.Released, a)
	if err := s.writeMailGuard(ctx, st, "held", "released"); err != nil {
		return err
	}
	if err := s.syncMailLimits(ctx, st.Held); err != nil {
		return upstream(http.StatusBadGateway, err, "The hold is noted; the mail server takes it within a minute")
	}
	actionDetail(ctx, q.Why)
	writeJSON(w, http.StatusOK, heldViews(map[string]mailHold{a: st.Held[a]})[0])
	return nil
}

// releaseMailSender lets a held sender's mail go: what waits goes out now.
func (s *Server) releaseMailSender(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	a, err := senderAddress(r)
	if err != nil {
		return err
	}
	mg := s.mailGuard()
	if mg == nil {
		return noMailServer()
	}
	unlock, err := s.lock(ctx, lockMailGuard)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := s.mailGuardState(ctx)
	if err != nil {
		return err
	}
	if _, ok := st.Held[a]; !ok {
		return notHeld(a)
	}
	delete(st.Held, a)
	st.Released[a] = s.now().UTC()
	if err := s.writeMailGuard(ctx, st, "held", "released"); err != nil {
		return err
	}
	if err := s.syncMailLimits(ctx, st.Held); err != nil {
		return upstream(http.StatusBadGateway, err, "The release is noted; the mail server takes it within a minute")
	}
	n, err := mg.SendQueuedNow(ctx, a)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "Released; the held mail goes out at the server's next try")
	}
	actionDetail(ctx, fmt.Sprintf("%d held mails sent", n))
	writeJSON(w, http.StatusOK, map[string]any{"address": a, "released": true, "sent": n,
		"says": fmt.Sprintf("%d mails of %s go out now, within the sender's limits. The guard leaves it alone for a day. If it sends this much regularly, such as a newsletter, give it a limit of its own so it is not held again.", n, a),
		"next": []Step{{Text: "Give it a limit of its own.", Operation: "setSenderLimit"}}})
	return nil
}

// lockMailSender locks the person whose mailbox someone took over: they
// can no longer sign in, their mail passwords end, and the spam waiting in
// the queue is deleted without a bounce.
func (s *Server) lockMailSender(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := senderAddress(r)
	if err != nil {
		return err
	}
	mg := s.mailGuard()
	if mg == nil {
		return noMailServer()
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	name, domain, _ := strings.Cut(a, "@")
	if o == nil || domain != o.domain || s.Identity.CheckPerson(ctx, name) != nil {
		return &Error{Status: http.StatusConflict, Code: "sender-no-person", Msg: a + " is no person's mailbox",
			Detail: "An app or a program logs in with it, so there is nobody to lock. Its mail stays held.",
			Next:   []Step{{Text: "Find the app that sends as it, and disconnect it.", Operation: "listApps"}, {Text: "Release it if the mail is wanted.", Operation: "releaseMailSender"}}}
	}
	if err := notYourself(name, c, "lock"); err != nil {
		return err
	}
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	// Neither a client that goes away nor an API that ends after the lock
	// may leave the mail passwords valid (E-215).
	dctx, cancel := detached(ctx)
	defer cancel()
	if err := s.holdMail(dctx, name); err != nil {
		return err
	}
	if _, err := s.Identity.LockUser(dctx, name); err != nil {
		return identityError(err)
	}
	s.accessChanged(dctx, name)
	if _, err := s.revokeMail(dctx, name, name+" is locked"); err != nil {
		return err
	}
	dropped, err := mg.DropQueued(dctx, a)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "%s is locked; the mail waiting in the queue is still held", name)
	}
	gunlock, err := s.lock(dctx, lockMailGuard)
	if err != nil {
		return err
	}
	defer gunlock()
	st, err := s.mailGuardState(dctx)
	if err != nil {
		return err
	}
	delete(st.Held, a)
	if err := s.writeMailGuard(dctx, st, "held"); err != nil {
		return err
	}
	if err := s.syncMailLimits(dctx, st.Held); err != nil {
		return err
	}
	actionDetail(ctx, fmt.Sprintf("locked %s, %d queued mails deleted", name, dropped))
	writeJSON(w, http.StatusOK, map[string]any{"address": a, "locked": name, "deleted": dropped,
		"says": fmt.Sprintf("%s is locked: they cannot sign in, their mail passwords no longer work, and %d mails waiting in the queue are deleted. Mail to them still arrives. When you have spoken with them, unlock them and have them choose a new password.", name, dropped),
		"next": []Step{{Text: "Unlock them once they choose a new password.", Operation: "unlockUser"}}})
	return nil
}

// setSenderLimit gives a sender a limit of its own, such as a newsletter
// to 3,000 people a month; 0 for both takes it away.
func (s *Server) setSenderLimit(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var q senderLimitRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := q.check(); err != nil {
		return err
	}
	p, ceil, err := s.protection(ctx)
	if err != nil {
		return err
	}
	if p.Senders == nil {
		p.Senders = map[string]cell.SenderLimit{}
	}
	a := strings.ToLower(q.Address)
	if q.Hour == 0 && q.Day == 0 {
		delete(p.Senders, a)
	} else {
		p.Senders[a] = cell.SenderLimit{Hour: q.Hour, Day: q.Day, Why: q.Why, By: c.Username, At: s.now().UTC()}
	}
	if over := ceil.Within(p); over != "" {
		return &Error{Status: http.StatusConflict, Code: "protection-ceiling", Msg: "Whoever hosts the cell does not allow that",
			Detail: strings.ToUpper(over[:1]) + over[1:] + ".", Next: []Step{{Text: "Set a limit within the host's.", Operation: "setSenderLimit"}}}
	}
	if err := s.writeProtection(ctx, p); err != nil {
		return err
	}
	held, err := s.held(ctx)
	if err != nil {
		return err
	}
	if err := s.syncMailLimits(ctx, held); err != nil {
		return upstream(http.StatusBadGateway, err, "The limit is saved; the mail server takes it within a minute")
	}
	actionDetail(ctx, fmt.Sprintf("%s: %d an hour, %d a day: %s", a, q.Hour, q.Day, q.Why))
	says := fmt.Sprintf("%s sends at most %d mails an hour and %d a day; past that the rest waits in the queue and goes later.", a, q.Hour, q.Day)
	if q.Hour == 0 && q.Day == 0 {
		says = fmt.Sprintf("%s has the cell's limits again: %d an hour, %d a day.", a, p.MailHour, p.MailDay)
	}
	writeJSON(w, http.StatusOK, map[string]any{"address": a, "hour": q.Hour, "day": q.Day, "says": says,
		"advice": []string{
			"Send a newsletter with a List-Unsubscribe header (newsletter tools add it): receivers then file it as a newsletter, not as spam, and fewer people mark it as spam.",
			"Send it from an address of its own, such as news@ your domain, not from a person's mailbox: its bounces and complaints then stay apart from people's mail.",
			"Remove addresses that bounce after each sending: a list with many dead addresses gets the cell's address on blocklists.",
		}})
	return nil
}

type senderLimitRequest struct {
	Address string `json:"address"`
	Hour    int    `json:"hour"`
	Day     int    `json:"day"`
	Why     string `json:"why,omitempty"`
}

func (q senderLimitRequest) check() error {
	if err := mailAddress(strings.ToLower(q.Address)); err != nil {
		return err
	}
	if q.Hour < 0 || q.Day < 0 || q.Hour > 1_000_000 || q.Day > 1_000_000 {
		return &Error{Status: http.StatusBadRequest, Code: "sender-limit", Msg: "A limit is a number from 0 (none) to 1,000,000",
			Detail: fmt.Sprintf("hour %d, day %d.", q.Hour, q.Day)}
	}
	return nil
}

// proposeSenderLimit checks an agent's proposal of a sender's limit.
func proposeSenderLimit(body []byte) (any, []string, error) {
	var q senderLimitRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	return q, nil, q.check()
}

func notHeld(a string) error {
	return &Error{Status: http.StatusNotFound, Code: "hold-none", Msg: "Mail from " + a + " is not held",
		Detail: "Its mail goes out within its limits.", Next: []Step{{Text: "See the held senders.", Operation: "listMailSenders"}}}
}

func noMailServer() error {
	return &Error{Status: http.StatusConflict, Code: "mail-none", Msg: "The cell runs no mail server of its own",
		Detail: "Limits and holds are for mail the cell's own server sends."}
}

// waitingHolds are the held senders an admin decides on.
func (s *Server) waitingHolds(ctx context.Context, add func(inboxItem)) error {
	held, err := s.held(ctx)
	if err != nil {
		return err
	}
	for _, h := range heldViews(held) {
		addr := ref("", "address", h.Address)
		why := h.Why
		if len(h.Evidence) > 0 {
			why += " " + strings.Join(h.Evidence, " ")
		}
		by := inboxBy{Kind: "operator", Name: "Mail guard"}
		if h.By != guardBy {
			by = byName(h.By)
		}
		add(inboxItem{ID: "hold:" + h.Address, Kind: "hold", Title: "Mail from " + h.Address + " is held", Ours: true, Why: why, By: by, At: h.At,
			Open: refp("listMailSenders"),
			Actions: []inboxAction{
				act("release", "Release, it was wanted", with(addr, "releaseMailSender"), nil),
				act("lock", "Lock the mailbox", with(addr, "lockMailSender"), nil),
			}})
	}
	return nil
}

// byName is who an account is, for the inbox.
func byName(account string) inboxBy {
	if agent, _, ok := cell.AgentOf(account); ok {
		return inboxBy{Kind: "agent", Name: agent}
	}
	return inboxBy{Kind: "person", Name: account}
}

// waitingAttacks are the apps that check their visitors now, for the
// admins to know and end.
func (s *Server) waitingAttacks(ctx context.Context, add func(inboxItem)) error {
	cm, err := s.systemConfig(ctx, cell.UnderAttackConfig)
	if err != nil || cm == nil {
		return err
	}
	now := s.now()
	for _, app := range slices.Sorted(maps.Keys(cm.Data)) {
		u, ok := cell.UnderAttackOf(cm.Data, app, now)
		if !ok {
			continue
		}
		name := ref("", "name", app)
		by := inboxBy{Kind: "operator", Name: "Flood rule"}
		if u.By != cell.FloodRule {
			by = byName(u.By)
		}
		add(inboxItem{ID: "attack:" + app + ":" + fmt.Sprint(u.Since.Unix()), Kind: "attack", App: app,
			Title: app + " checks its visitors until " + u.Until.Format(cell.Stamp), Ours: true, Why: u.Why, By: by, At: u.Since,
			Open: refp("getProtection"),
			Actions: []inboxAction{
				act("off", "Switch the check off", with(name, "setUnderAttack"), map[string]any{"on": false}),
				act("day", "Keep it a day", with(name, "setUnderAttack"), map[string]any{"on": true, "minutes": 1440}),
			}})
	}
	return nil
}
