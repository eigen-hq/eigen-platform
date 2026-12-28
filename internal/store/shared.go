package store

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// What every API pod reads alike (E-620): the turn an agent is in, the rate
// limits' buckets, the pages an agent may read, small state such as a
// sign-in under way, and the words the pods tell each other (LISTEN/NOTIFY).
// The turns and buckets change with every call and lose nothing when they
// go: their tables are unlogged, so their commits wait for no standby, and
// a failover or a restore starts them empty.

// Turn is what the agent of a running task says and does right now
// (E-248): the turn in flight, named by Message, and its steps that have
// no answer yet, by number.
type Turn struct {
	Message, Text, Reasoning string
	Steps                    map[int]string
}

// notifyChannel is where the API pods tell each other.
const notifyChannel = "cell"

// Tell tells msg to every API pod that listens (Listen), this one included.
func (d *DB) Tell(ctx context.Context, msg string) error {
	_, err := d.pool.Exec(ctx, "select pg_notify($1, $2)", notifyChannel, msg)
	return err
}

// Listen hears what the API pods tell until ctx ends: heard gets each
// word in order. A connection that breaks is made again, once a second
// while the database is away; lost hears of the break once it listens
// again, since what was told meanwhile is gone, and when ctx ends. A
// pod's first connections that fail lose nothing: nothing listened yet.
func (d *DB) Listen(ctx context.Context, heard func(string), lost func(error)) {
	var broke error
	listened := false
	for {
		err := d.listen(ctx, heard, func() {
			if broke != nil {
				lost(broke)
				broke = nil
			}
			listened = true
		})
		if ctx.Err() != nil {
			lost(err)
			return
		}
		if listened && broke == nil {
			broke = err
		}
		select {
		case <-ctx.Done():
			lost(ctx.Err())
			return
		case <-time.After(time.Second):
		}
	}
}

func (d *DB) listen(ctx context.Context, heard func(string), up func()) error {
	c, err := d.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// Its own from now on: a connection that listens goes back to no pool.
	conn := c.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "listen "+notifyChannel); err != nil {
		return err
	}
	up()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		heard(n.Payload)
	}
}

// Say adds to task's turn message what its agent said and thought since
// its last post; a new message starts the turn again. What would pass max
// bytes is left out: it shows once the turn is in the transcript.
func (d *DB) Say(ctx context.Context, task, message, text, reasoning string, max int) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into live_turns as l (task, message, text, reasoning)
		values ($1, $2, case when octet_length($3) > $5 then '' else $3 end, case when octet_length($4) > $5 then '' else $4 end)
		on conflict (task) do update set
			text = case when l.message <> $2 then excluded.text when octet_length(l.text) + octet_length($3) > $5 then l.text else l.text || $3 end,
			reasoning = case when l.message <> $2 then excluded.reasoning when octet_length(l.reasoning) + octet_length($4) > $5 then l.reasoning else l.reasoning || $4 end,
			message = $2, at = now()`, task, message, text, reasoning, max)
	return err
}

// EndTurn ends task's turn in flight: it went into the transcript.
func (d *DB) EndTurn(ctx context.Context, task string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "update live_turns set message = '', text = '', reasoning = '', at = now() where task = $1", task)
	return err
}

// Step tells that step n of task, call, runs.
func (d *DB) Step(ctx context.Context, task string, n int, call string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into live_turns as l (task, steps) values ($1, jsonb_build_object($2::text, $3::text))
		on conflict (task) do update set steps = l.steps || excluded.steps, at = now()`, task, strconv.Itoa(n), call)
	return err
}

// StepDone tells that step n of task has its answer.
func (d *DB) StepDone(ctx context.Context, task string, n int) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, "update live_turns set steps = steps - $2::text, at = now() where task = $1", task, strconv.Itoa(n))
	return err
}

// Turn is task's turn now; empty when its agent is in none.
func (d *DB) Turn(ctx context.Context, task string) (Turn, error) {
	if err := d.migrate(ctx); err != nil {
		return Turn{}, err
	}
	t := Turn{Steps: map[int]string{}}
	var steps map[string]string
	err := d.pool.QueryRow(ctx, "select message, text, reasoning, steps from live_turns where task = $1", task).
		Scan(&t.Message, &t.Text, &t.Reasoning, &steps)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	for k, v := range steps {
		n, err := strconv.Atoi(k)
		if err != nil {
			return t, err
		}
		t.Steps[n] = v
	}
	return t, nil
}

// Spend spends one call of bucket key, which fills by one call every
// every up to burst calls, or says how long to wait for one (generic cell
// rate algorithm: tat is when the bucket is full again). The database's
// clock counts, the one every pod shares.
func (d *DB) Spend(ctx context.Context, key string, every time.Duration, burst int) (time.Duration, error) {
	if err := d.migrate(ctx); err != nil {
		return 0, err
	}
	t, room := every.Microseconds(), (time.Duration(burst-1) * every).Microseconds()
	tag, err := d.pool.Exec(ctx, `insert into rate_buckets as b (key, tat) values ($1, now() + $2::float8 * interval '1 microsecond')
		on conflict (key) do update set tat = greatest(b.tat, now()) + $2::float8 * interval '1 microsecond'
		where greatest(b.tat, now()) - now() <= $3::float8 * interval '1 microsecond'`, key, t, room)
	if err != nil || tag.RowsAffected() == 1 {
		return 0, err
	}
	var ahead float64
	if err := d.pool.QueryRow(ctx, "select extract(epoch from greatest(tat, now()) - now()) from rate_buckets where key = $1", key).Scan(&ahead); err != nil {
		return 0, err
	}
	return time.Duration(ahead*float64(time.Second)) - time.Duration(room)*time.Microsecond, nil
}

// maxSeen bounds the addresses one task may read.
const maxSeen = 5000

// SeenByAssistant is the task under which the addresses that person's
// assistant came across that day are kept (E-1613). Forget goes by the day.
func SeenByAssistant(personID string, day time.Time) string {
	return "assistant/" + day.UTC().Format(time.DateOnly) + "/" + personID
}

// Saw adds urls to the addresses task's agent may read (E-359).
func (d *DB) Saw(ctx context.Context, task string, urls []string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into web_seen (task, url) select $1, u from unnest($2::text[]) u
		where (select count(*) from web_seen where task = $1) < $3
		on conflict do nothing`, task, urls, maxSeen)
	return err
}

// Seen tells whether task's agent came across one of urls.
func (d *DB) Seen(ctx context.Context, task string, urls []string) (bool, error) {
	if err := d.migrate(ctx); err != nil {
		return false, err
	}
	var ok bool
	err := d.pool.QueryRow(ctx, "select exists (select 1 from web_seen where task = $1 and url = any($2))", task, urls).Scan(&ok)
	return ok, err
}

// PutState keeps value under name; nil removes it.
func (d *DB) PutState(ctx context.Context, name string, value []byte) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	if value == nil {
		_, err := d.pool.Exec(ctx, "delete from shared_state where name = $1", name)
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into shared_state (name, value) values ($1, $2)
		on conflict (name) do update set value = excluded.value, at = now()`, name, json.RawMessage(value))
	return err
}

// State is what is kept under name, nil for nothing.
func (d *DB) State(ctx context.Context, name string) ([]byte, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	var v []byte
	err := d.pool.QueryRow(ctx, "select value from shared_state where name = $1", name).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

// TakeState is what is kept under name, removed at once: one taker gets it.
func (d *DB) TakeState(ctx context.Context, name string) ([]byte, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	var v []byte
	err := d.pool.QueryRow(ctx, "delete from shared_state where name = $1 returning value", name).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}

// ChangeState changes what is kept under name in one go, whoever else changes
// it at the same time: change gets what is there, nil for nothing, and answers
// what is to be there, nil for nothing.
func (d *DB) ChangeState(ctx context.Context, name string, change func([]byte) ([]byte, error)) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		// A row that is not there yet cannot be held, a name can.
		if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1, 0))", name); err != nil {
			return err
		}
		var v []byte
		if err := tx.QueryRow(ctx, "select value from shared_state where name = $1", name).Scan(&v); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		v, err := change(v)
		switch {
		case err != nil:
			return err
		case v == nil:
			_, err = tx.Exec(ctx, "delete from shared_state where name = $1", name)
		default:
			_, err = tx.Exec(ctx, `insert into shared_state (name, value) values ($1, $2)
				on conflict (name) do update set value = excluded.value, at = now()`, name, json.RawMessage(v))
		}
		return err
	})
}

// States is all that is kept under names that begin with prefix.
func (d *DB) States(ctx context.Context, prefix string) (map[string][]byte, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select name, value from shared_state where starts_with(name, $1)", prefix)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	var name string
	var v []byte
	_, err = pgx.ForEachRow(rows, []any{&name, &v}, func() error {
		out[name] = slices.Clone(v)
		return nil
	})
	return out, err
}

// PruneShared drops what no one needs any more: turns of agents that went
// quiet, buckets that are full again, and state under prefix older than
// age.
func (d *DB) PruneShared(ctx context.Context, prefix string, age time.Duration) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `delete from live_turns where at < now() - interval '15 minutes';
		delete from rate_buckets where tat < now()`)
	if err != nil {
		return err
	}
	_, err = d.pool.Exec(ctx, "delete from shared_state where starts_with(name, $1) and at < $2", prefix, time.Now().Add(-age))
	return err
}

// The same in memory, for tests and an API without the database.

type memShared struct {
	turns   map[string]*Turn
	buckets map[string]time.Time
	seen    map[string]map[string]bool
	state   map[string]memState
	ears    map[int]func(string)
	ear     int
}

type memState struct {
	value []byte
	at    time.Time
}

func (m *Memory) shared() *memShared {
	if m.sh.turns == nil {
		m.sh = memShared{turns: map[string]*Turn{}, buckets: map[string]time.Time{}, seen: map[string]map[string]bool{},
			state: map[string]memState{}, ears: map[int]func(string){}}
	}
	return &m.sh
}

func (m *Memory) Tell(_ context.Context, msg string) error {
	m.mu.Lock()
	ears := slices.Collect(maps.Values(m.shared().ears))
	m.mu.Unlock()
	for _, h := range ears {
		h(msg)
	}
	return nil
}

// Listen hears what is told until ctx ends; nothing breaks in memory.
func (m *Memory) Listen(ctx context.Context, heard func(string), lost func(error)) {
	stop := m.Hear(heard)
	<-ctx.Done()
	stop()
	lost(ctx.Err())
}

// Hear hears what is told from now on, until stop.
func (m *Memory) Hear(heard func(string)) (stop func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh := m.shared()
	sh.ear++
	id := sh.ear
	sh.ears[id] = heard
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(sh.ears, id)
	}
}

func (m *Memory) turn(task string) *Turn {
	sh := m.shared()
	t := sh.turns[task]
	if t == nil {
		t = &Turn{Steps: map[int]string{}}
		sh.turns[task] = t
	}
	return t
}

func (m *Memory) Say(_ context.Context, task, message, text, reasoning string, max int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.turn(task)
	if t.Message != message {
		t.Message, t.Text, t.Reasoning = message, "", ""
	}
	if len(t.Text)+len(text) <= max {
		t.Text += text
	}
	if len(t.Reasoning)+len(reasoning) <= max {
		t.Reasoning += reasoning
	}
	return nil
}

func (m *Memory) EndTurn(_ context.Context, task string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := m.shared().turns[task]; t != nil {
		t.Message, t.Text, t.Reasoning = "", "", ""
	}
	return nil
}

func (m *Memory) Step(_ context.Context, task string, n int, call string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turn(task).Steps[n] = call
	return nil
}

func (m *Memory) StepDone(_ context.Context, task string, n int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := m.shared().turns[task]; t != nil {
		delete(t.Steps, n)
	}
	return nil
}

func (m *Memory) Turn(_ context.Context, task string) (Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := Turn{Steps: map[int]string{}}
	if have := m.shared().turns[task]; have != nil {
		t = *have
		t.Steps = maps.Clone(have.Steps)
	}
	return t, nil
}

func (m *Memory) Spend(_ context.Context, key string, every time.Duration, burst int) (time.Duration, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh, now := m.shared(), time.Now()
	tat := sh.buckets[key]
	if tat.Before(now) {
		tat = now
	}
	if ahead, room := tat.Sub(now), time.Duration(burst-1)*every; ahead > room {
		return ahead - room, nil
	}
	sh.buckets[key] = tat.Add(every)
	return 0, nil
}

func (m *Memory) Saw(_ context.Context, task string, urls []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh := m.shared()
	if sh.seen[task] == nil {
		sh.seen[task] = map[string]bool{}
	}
	for _, u := range urls {
		if len(sh.seen[task]) >= maxSeen {
			break
		}
		sh.seen[task][u] = true
	}
	return nil
}

func (m *Memory) Seen(_ context.Context, task string, urls []string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(urls, func(u string) bool { return m.shared().seen[task][u] }), nil
}

func (m *Memory) PutState(_ context.Context, name string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if value == nil {
		delete(m.shared().state, name)
	} else {
		m.shared().state[name] = memState{slices.Clone(value), time.Now()}
	}
	return nil
}

func (m *Memory) State(_ context.Context, name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.shared().state[name].value), nil
}

func (m *Memory) TakeState(_ context.Context, name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.shared().state[name].value
	delete(m.shared().state, name)
	return v, nil
}

func (m *Memory) ChangeState(_ context.Context, name string, change func([]byte) ([]byte, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, err := change(slices.Clone(m.shared().state[name].value))
	if err != nil {
		return err
	}
	if v == nil {
		delete(m.shared().state, name)
	} else {
		m.shared().state[name] = memState{slices.Clone(v), time.Now()}
	}
	return nil
}

func (m *Memory) States(_ context.Context, prefix string) (map[string][]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string][]byte{}
	for name, v := range m.shared().state {
		if strings.HasPrefix(name, prefix) {
			out[name] = slices.Clone(v.value)
		}
	}
	return out, nil
}

func (m *Memory) PruneShared(_ context.Context, prefix string, age time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, v := range m.shared().state {
		if strings.HasPrefix(name, prefix) && time.Since(v.at) > age {
			delete(m.shared().state, name)
		}
	}
	return nil
}
