package stalwart

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Limits are how much mail each sender sends out (E-541): past a limit
// the rest waits in the queue and goes in the next hour or day, never
// dropped. Only mail from a login counts (people, apps, assistants), not
// mail the cell's own services send or mail that arrives.
type Limits struct {
	// Hour and Day hold for every sender without a limit of its own; 0
	// for none.
	Hour, Day int
	// Senders have limits of their own (a newsletter, a shop).
	Senders map[string]Rate
	// Held senders' mail waits in the queue until an admin decides; a
	// held sender submits at most HeldSubmissions a day more, then the
	// server asks them to try later (452), so the queue stays small.
	Held []string
}

// Rate is a sender's own limit; 0 for none.
type Rate struct{ Hour, Day int }

// HeldSubmissions is what a held sender may still hand in a day.
const HeldSubmissions = 100

// throttlePrefix marks the throttles the platform keeps; others are left.
const throttlePrefix = "cell: "

const (
	hour = int64(time.Hour / time.Millisecond)
	day  = 24 * hour
	// heldPeriod holds a held sender's mail: one message a month.
	heldPeriod = 30 * day
)

// throttles are the server's outbound and inbound throttles for l, by
// description.
func (l Limits) throttles() (out, in map[string]map[string]any, err error) {
	for _, a := range slices.Concat(slices.Collect(maps.Keys(l.Senders)), l.Held) {
		if err := CheckAddress(a); err != nil {
			return nil, nil, err
		}
		if strings.Contains(a, "'") {
			return nil, nil, fmt.Errorf("the mail address %q holds a quote: the mail server cannot match it", a)
		}
	}
	is := func(addrs []string) string {
		var or []string
		for _, a := range addrs {
			or = append(or, "sender == '"+strings.ToLower(a)+"'")
		}
		return strings.Join(or, " || ")
	}
	expr := func(e string) map[string]any { return map[string]any{"match": map[string]any{}, "else": e} }
	rule := func(match string, count int, period int64) map[string]any {
		return map[string]any{"enable": true, "key": map[string]bool{"sender": true}, "match": expr(match),
			"rate": map[string]any{"count": count, "period": period}}
	}
	out, in = map[string]map[string]any{}, map[string]map[string]any{}
	own := slices.Sorted(maps.Keys(l.Senders))
	held := slices.Sorted(slices.Values(l.Held))
	every := "source == 'authenticated'"
	if others := slices.Concat(own, held); len(others) > 0 {
		every += " && !(" + is(others) + ")"
	}
	if l.Hour > 0 {
		out[throttlePrefix+"every sender, an hour"] = rule(every, l.Hour, hour)
	}
	if l.Day > 0 {
		out[throttlePrefix+"every sender, a day"] = rule(every, l.Day, day)
	}
	for _, a := range own {
		if slices.Contains(held, a) {
			continue
		}
		r := l.Senders[a]
		if r.Hour > 0 {
			out[throttlePrefix+a+", an hour"] = rule("source == 'authenticated' && "+is([]string{a}), r.Hour, hour)
		}
		if r.Day > 0 {
			out[throttlePrefix+a+", a day"] = rule("source == 'authenticated' && "+is([]string{a}), r.Day, day)
		}
	}
	if len(held) > 0 {
		out[throttlePrefix+"held"] = rule(is(held), 1, heldPeriod)
		in[throttlePrefix+"held, handed in"] = rule(is(held), HeldSubmissions, day)
	}
	for name, r := range out {
		r["description"] = name
	}
	for name, r := range in {
		r["description"] = name
	}
	return out, in, nil
}

// SetLimits brings the server's throttles to l and reloads its settings
// when they changed. ErrAsleep: they are not set, and are due once it runs.
func (c *Client) SetLimits(ctx context.Context, l Limits) error {
	out, in, err := l.throttles()
	if err != nil {
		return err
	}
	c.setup.Lock()
	defer c.setup.Unlock()
	changed := false
	for typ, want := range map[string]map[string]map[string]any{"MtaOutboundThrottle": out, "MtaInboundThrottle": in} {
		ch, err := c.syncThrottles(ctx, typ, want)
		if err != nil {
			return err
		}
		changed = changed || ch
	}
	if !changed && c.settled {
		return nil
	}
	if err := c.action(ctx, "ReloadSettings"); err != nil {
		c.settled = false
		return err
	}
	c.settled = true
	return nil
}

// syncThrottles creates, changes and removes the platform's throttles of
// typ to want.
func (c *Client) syncThrottles(ctx context.Context, typ string, want map[string]map[string]any) (bool, error) {
	var have []map[string]any
	if err := c.list(ctx, typ, nil, &have); err != nil {
		return false, err
	}
	update, destroy := map[string]any{}, []string{}
	create := maps.Clone(want)
	for _, h := range have {
		id, _ := h["id"].(string)
		name, _ := h["description"].(string)
		if !strings.HasPrefix(name, throttlePrefix) {
			continue
		}
		w, ok := want[name]
		delete(create, name)
		switch {
		case !ok:
			destroy = append(destroy, id)
		case !sameThrottle(h, w):
			update[id] = w
		}
	}
	if len(create) == 0 && len(update) == 0 && len(destroy) == 0 {
		return false, nil
	}
	args := map[string]any{}
	if len(create) > 0 {
		args["create"] = create
	}
	if len(update) > 0 {
		args["update"] = update
	}
	if len(destroy) > 0 {
		args["destroy"] = destroy
	}
	_, err := c.set(ctx, typ, args)
	return true, err
}

func sameThrottle(have, want map[string]any) bool {
	for k, v := range want {
		if !sameJSON(have[k], v) {
			return false
		}
	}
	return true
}

// Queued is a message in the server's queue.
type Queued struct {
	ID         string
	ReturnPath string
	Created    time.Time
	// Recipients and when each would bounce.
	Recipients map[string]time.Time
}

// maxQueued bounds what one call reads of a sender's queue.
const maxQueued = 500

// HoldsMail tells whether the server keeps mail for anyone or still has some
// to deliver: a person's or a shared mailbox on any domain, so a client that
// does not know the mail domain never takes a full server for an empty one.
func (c *Client) HoldsMail(ctx context.Context) (bool, error) {
	var all []account
	if err := c.list(ctx, "Account", nil, &all); err != nil {
		return false, err
	}
	if slices.ContainsFunc(all, func(a account) bool { return !a.isApp() }) {
		return true, nil
	}
	var q struct {
		IDs []string `json:"ids"`
	}
	err := c.call(ctx, "x:QueuedMessage/query", map[string]any{"limit": 1}, &q)
	return len(q.IDs) > 0, err
}

// QueuedFrom are the messages of sender in the queue, at most maxQueued.
func (c *Client) QueuedFrom(ctx context.Context, sender string) ([]Queued, error) {
	var q struct {
		IDs []string `json:"ids"`
	}
	if err := c.call(ctx, "x:QueuedMessage/query", map[string]any{"filter": map[string]any{"returnPath": sender}, "limit": maxQueued}, &q); err != nil {
		return nil, err
	}
	if len(q.IDs) == 0 {
		return nil, nil
	}
	var list []struct {
		ID         string    `json:"id"`
		ReturnPath string    `json:"returnPath"`
		CreatedAt  time.Time `json:"createdAt"`
		Recipients map[string]struct {
			Expires struct {
				ExpiresAt *time.Time `json:"expiresAt"`
			} `json:"expires"`
		} `json:"recipients"`
	}
	if err := c.list(ctx, "QueuedMessage", map[string]any{"ids": q.IDs, "properties": []string{"returnPath", "createdAt", "recipients"}}, &list); err != nil {
		return nil, err
	}
	var out []Queued
	for _, m := range list {
		// The filter matches part of the address: only this sender's.
		if !strings.EqualFold(m.ReturnPath, sender) {
			continue
		}
		q := Queued{ID: m.ID, ReturnPath: m.ReturnPath, Created: m.CreatedAt, Recipients: map[string]time.Time{}}
		for r, st := range m.Recipients {
			if st.Expires.ExpiresAt != nil {
				q.Recipients[r] = *st.Expires.ExpiresAt
			}
		}
		out = append(out, q)
	}
	return out, nil
}

// KeepQueued keeps sender's queued mail from bouncing before until: a
// held sender's mail waits for an admin, however long they take.
func (c *Client) KeepQueued(ctx context.Context, sender string, until time.Time) error {
	ms, err := c.QueuedFrom(ctx, sender)
	if err != nil {
		return err
	}
	update := map[string]any{}
	for _, m := range ms {
		patch := map[string]any{}
		for r, exp := range m.Recipients {
			if exp.Before(until) {
				patch["recipients/"+jsonPointer(r)+"/expires"] = map[string]any{"@type": "Ttl", "expiresAt": until.UTC().Format(time.RFC3339)}
			}
		}
		if len(patch) > 0 {
			update[m.ID] = patch
		}
	}
	if len(update) == 0 {
		return nil
	}
	_, err = c.set(ctx, "QueuedMessage", map[string]any{"update": update})
	return err
}

// SendQueuedNow tries sender's queued mail at once: after a hold ends.
func (c *Client) SendQueuedNow(ctx context.Context, sender string) (int, error) {
	ms, err := c.QueuedFrom(ctx, sender)
	if err != nil || len(ms) == 0 {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	update := map[string]any{}
	for _, m := range ms {
		update[m.ID] = map[string]any{"nextRetry": now}
	}
	_, err = c.set(ctx, "QueuedMessage", map[string]any{"update": update})
	return len(ms), err
}

// DropQueued removes sender's queued mail without a bounce: the spam of a
// mailbox someone took over.
func (c *Client) DropQueued(ctx context.Context, sender string) (int, error) {
	ms, err := c.QueuedFrom(ctx, sender)
	if err != nil || len(ms) == 0 {
		return 0, err
	}
	ids := make([]string, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.ID)
	}
	_, err = c.set(ctx, "QueuedMessage", map[string]any{"destroy": ids})
	return len(ms), err
}

// jsonPointer escapes a key for a JMAP patch path (RFC 6901).
func jsonPointer(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

// Events are what the server writes to its output for the platform to
// count each sender's mail (E-541): mail handed in after a login, the
// server's own bounces, and mail that arrives (a bounce from elsewhere has
// no sender); and the cell's incoming mail per day (E-566): mail that
// reached an inbox and mail the spam filter put into Junk. Their lines
// carry ids and sizes, never a subject or an address of the mail. The
// text is as the server's own log file has it.
var Events = []string{"queue.authenticated-message-queued", "queue.dsn-queued", "queue.message-queued", "message-ingest.ham", "message-ingest.spam"}

// ensureTracer writes Events and BanEvents to the server's output at level
// info, which the cell's log store keeps (logs.yaml).
func (c *Client) ensureTracer(ctx context.Context) error {
	events := map[string]bool{}
	for _, e := range slices.Concat(Events, BanEvents) {
		events[e] = true
	}
	want := map[string]any{"@type": "Stdout", "enable": true, "level": "info", "ansi": false, "multiline": false, "buffered": false,
		"lossy": false, "events": events, "eventsPolicy": "include"}
	var tracers []map[string]any
	if err := c.list(ctx, "Tracer", nil, &tracers); err != nil {
		return err
	}
	for _, t := range tracers {
		if t["@type"] != "Stdout" {
			continue
		}
		if sameThrottle(t, want) {
			return nil
		}
		id, _ := t["id"].(string)
		c.settled = false
		_, err := c.set(ctx, "Tracer", map[string]any{"update": map[string]any{id: want}})
		return err
	}
	c.settled = false
	_, err := c.create(ctx, "Tracer", want)
	return err
}

// Line is one of Events as the server wrote it.
type Line struct {
	Event string
	From  string
	To    []string
}

// ParseLine reads a line of the server's output; ok false for any other.
// The server writes `<time> INFO <text> (<event>) key = value, ...`,
// strings quoted and lists in brackets.
func ParseLine(s string) (Line, bool) {
	open := strings.Index(s, " (")
	if open < 0 {
		return Line{}, false
	}
	end := strings.Index(s[open:], ") ")
	if end < 0 {
		return Line{}, false
	}
	l := Line{Event: s[open+2 : open+end]}
	if !slices.Contains(Events, l.Event) {
		return Line{}, false
	}
	rest := s[open+end+2:]
	if v, ok := field(rest, "from"); ok {
		l.From = strings.ToLower(strings.Trim(v, `"`))
	}
	if v, ok := field(rest, "to"); ok {
		for t := range strings.SplitSeq(strings.Trim(v, "[]"), ",") {
			if t = strings.ToLower(strings.Trim(strings.TrimSpace(t), `"`)); t != "" {
				l.To = append(l.To, t)
			}
		}
	}
	return l, true
}

// field is the value of key in a line's `key = value, ...` list.
func field(s, key string) (string, bool) {
	_, v, ok := strings.Cut(" "+s, " "+key+" = ")
	if !ok {
		return "", false
	}
	switch {
	case strings.HasPrefix(v, "["):
		if l, _, ok := strings.Cut(v, "]"); ok {
			return l + "]", true
		}
	case strings.HasPrefix(v, `"`):
		if l, _, ok := strings.Cut(v[1:], `"`); ok {
			return `"` + l + `"`, true
		}
	}
	l, _, _ := strings.Cut(v, ", ")
	return l, true
}

// Hold says what holding a sender does, for people.
func Hold(sender string) string {
	return fmt.Sprintf("Mail from %s waits in the queue; at most %d more a day are taken in, then the mail program is asked to try later. Mail to %s arrives as before.", sender, HeldSubmissions, sender)
}
