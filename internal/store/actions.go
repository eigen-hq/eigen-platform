package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ByOperator is the operator as the actor of an action: it runs approved
// changes and scheduled backups.
const ByOperator = "operator"

// ByMachine is a machine as the actor of an action: it joins or leaves
// the cell.
const ByMachine = "machine"

// Outcomes of an action; one that has not ended has none.
const (
	Succeeded = "succeeded"
	// Accepted is what the API took on without an end yet: a proposal, or work
	// that goes on after the call. Who reads the record gets what became of it.
	Accepted   = "accepted"
	Failed     = "failed"
	RolledBack = "rolledBack"
)

// Action is one record of what a person, an agent or the operator did in
// the cell, for the audit log. It holds no request body: a body may carry a
// password or a key.
type Action struct {
	ID int64 `json:"id,string"`
	// Key makes a record of a run unique, so writing it twice adds it once.
	Key       string `json:"-"`
	ActorKind string `json:"actorKind"`
	Actor     string `json:"actor"`
	// Action is the API operation (createUser), or what the operator ran
	// (update, restart, backup).
	Action string `json:"action"`
	// Targets are what it acted on, as kind/name (app/wiki, user/alice), or
	// cell for the cell's settings.
	Targets   []string   `json:"targets"`
	Task      string     `json:"task,omitempty"`
	Detail    string     `json:"detail,omitempty" said:"mixed"`
	Outcome   string     `json:"outcome,omitempty"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	// Security says what the action means for the cell's security; the
	// API sets it, it is not stored (E-261).
	Security string `json:"security,omitempty" said:"mixed"`
	// Parts are the things it did, where it did several or can be taken
	// back, UndoneBy is the action that took it back, and Undo says which of
	// the two it is, which the API sets (E-1033).
	Parts    []Part `json:"parts,omitempty"`
	UndoneBy int64  `json:"undoneBy,omitempty,string"`
	Undo     string `json:"undo,omitempty"`
	// Run is the run of Task it was done in, for one with parts: those of one
	// run are taken back together (E-1040).
	Run int32 `json:"run,omitempty"`
}

// Part is one thing an action did, called as an action of its own.
type Part struct {
	Action  string   `json:"action"`
	Targets []string `json:"targets"`
	// Back is the call that takes it back, as the API keeps it; "" when
	// nothing does. No reader of the record sees it, only that an undo
	// leaves it: Stays, which the API adds.
	Back  json.RawMessage `json:"-"`
	Stays bool            `json:"stays,omitempty"`
}

// keptPart is a part as it is stored.
type keptPart struct {
	Part
	Back json.RawMessage `json:"back,omitempty"`
}

// ActionFilter picks actions by when they started; Before is the id of the
// last action of the page before, Limit the most to return.
type ActionFilter struct {
	Since, Until time.Time
	Before       int64
	// EndedAfter picks only those that ended after it or have not ended.
	EndedAfter time.Time
	// KeyPrefix picks only actions whose key starts with it.
	KeyPrefix string
	// Task and Target pick only the actions of a task, and those that
	// acted on the target.
	Task, Target string
	// Person picks only what a person did themselves, by their username, and
	// what was done to their account.
	Person string
	// Run picks, of those of a task, the ones of one run.
	Run int32
	// ID picks the one action of that id.
	ID    int64
	Limit int
}

// ErrNoAction is an end of an action that is not there or ended already.
var ErrNoAction = errors.New("no such open action")

const actionCols = "id, coalesce(key, ''), actor_kind, actor, action, targets, task, detail, outcome, started_at, ended_at, parts, coalesce(undone_by, 0), run"

func scanAction(row pgx.CollectableRow) (Action, error) {
	var a Action
	var kept []keptPart
	err := row.Scan(&a.ID, &a.Key, &a.ActorKind, &a.Actor, &a.Action, &a.Targets, &a.Task, &a.Detail, &a.Outcome, &a.StartedAt, &a.EndedAt, &kept, &a.UndoneBy, &a.Run)
	for _, k := range kept {
		k.Part.Back = k.Back
		a.Parts = append(a.Parts, k.Part)
	}
	return a, err
}

// clean is s as Postgres takes it: its text holds neither NUL nor broken UTF-8.
func clean(s string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", "\uFFFD"), "\uFFFD")
}

// merge adds the targets of more that targets lacks, in order.
func merge(targets, more []string) []string {
	out := append([]string{}, targets...)
	for _, t := range more {
		if t = clean(t); !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func orNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// startLimit is how long the record of an action may take to begin. Nothing
// happens in the cell before it stands: while the database takes the question
// and stays silent, whoever clicked would wait without a word (E-1244).
var startLimit = 10 * time.Second

// StartAction records a (actor, action, targets, task, start) as begun and
// returns its id; EndAction ends it.
func (d *DB) StartAction(ctx context.Context, a Action) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	if err := d.migrate(ctx); err != nil {
		return 0, err
	}
	var id int64
	err := d.pool.QueryRow(ctx, `insert into actions (actor_kind, actor, action, targets, task, started_at)
		values ($1, $2, $3, $4, $5, $6) returning id`,
		a.ActorKind, a.Actor, a.Action, merge(nil, a.Targets), a.Task, a.StartedAt).Scan(&id)
	if err == nil {
		d.running.Store(id, nil)
	}
	return id, err
}

type actionEnd struct {
	at              time.Time
	outcome, detail string
	targets         []string
}

// cutOff is what is known of an action whose process went while it ran.
const cutOff = "cut off: the platform restarted while this ran; what it did until then stands"

// silent is how long nobody spoke for an action that was cut off: several
// times what KeepActions rests between two rounds.
const silent = "5 minutes"

// KeepActions says for the actions this process runs that they still do, and
// writes the ends the database did not take when they came. One that was ended
// as cut off, because the database did not hear this process for a while, runs
// again. Every API process does so, every minute.
func (d *DB) KeepActions(ctx context.Context) error {
	var ids []int64
	var errs []error
	for id, end := range d.running.Range {
		if e, over := end.(actionEnd); !over {
			ids = append(ids, id.(int64))
		} else if err := d.EndAction(ctx, id.(int64), e.at, e.outcome, e.detail, e.targets); err != nil && !errors.Is(err, ErrNoAction) {
			errs = append(errs, err)
		}
	}
	if len(ids) > 0 {
		_, err := d.pool.Exec(ctx, `update actions set alive_at = now(), ended_at = null, outcome = '', detail = ''
			where id = any($1) and (ended_at is null or detail = $2)`, ids, cutOff)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// EndCutOff ends the actions whose process went while they ran, at its last
// sign of life. One that does end after all says how (EndAction). A run with a
// key is no process's: it ends when RecordAction says so.
func (d *DB) EndCutOff(ctx context.Context) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	// This process's own first: after a database that was away they are silent
	// too. One it cannot write keeps no other from its end.
	kept := d.KeepActions(ctx)
	_, err := d.pool.Exec(ctx, `update actions set outcome = $1, detail = $2, ended_at = greatest(started_at, alive_at),
		targets = case when targets = '{}' then '{cell}' else targets end
		where ended_at is null and key is null and alive_at < now() - $3::interval`, Failed, cutOff, silent)
	return errors.Join(kept, err)
}

// EndAction ends the open action id with its outcome and adds the targets
// it named on the way.
func (d *DB) EndAction(ctx context.Context, id int64, at time.Time, outcome, detail string, targets []string) error {
	err := d.endAction(ctx, id, at, outcome, detail, targets)
	if err == nil || errors.Is(err, ErrNoAction) {
		d.running.Delete(id)
	} else {
		d.running.Store(id, actionEnd{at, outcome, detail, targets})
	}
	return err
}

func (d *DB) endAction(ctx context.Context, id int64, at time.Time, outcome, detail string, targets []string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		var have []string
		err := tx.QueryRow(ctx, "select targets from actions where id = $1 and (ended_at is null or detail = $2) for update", id, cutOff).Scan(&have)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %d", ErrNoAction, id)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update actions set ended_at = $2, outcome = $3, detail = $4, targets = $5 where id = $1",
			id, at, outcome, clean(detail), merge(have, targets))
		return err
	})
}

// KeepParts keeps what the action id did, thing by thing, with the way back
// of each (E-1033), and in which run of its task, 0 without one.
func (d *DB) KeepParts(ctx context.Context, id int64, run int32, parts []Part) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	kept := make([]keptPart, len(parts))
	for i, p := range parts {
		p.Targets = merge(nil, p.Targets)
		kept[i] = keptPart{Part: p, Back: p.Back}
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	tag, err := d.pool.Exec(ctx, "update actions set parts = $2, run = $3 where id = $1", id, raw, run)
	if err == nil && tag.RowsAffected() == 0 {
		err = fmt.Errorf("%w: %d", ErrNoAction, id)
	}
	return err
}

// errTaken ends TakeBack without a trace: somebody else has one of them.
var errTaken = errors.New("taken back already")

// TakeBack marks the actions ids as taken back by the action by, all or none,
// and tells whether they were not yet: of two at once, one does it. by 0 opens
// them again, for what did not get through.
func (d *DB) TakeBack(ctx context.Context, ids []int64, by int64) (bool, error) {
	if err := d.migrate(ctx); err != nil {
		return false, err
	}
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "update actions set undone_by = nullif($2::bigint, 0) where id = any($1) and ($2::bigint = 0 or undone_by is null)", ids, by)
		if err == nil && int(tag.RowsAffected()) < len(ids) {
			return errTaken
		}
		return err
	})
	if errors.Is(err, errTaken) {
		return false, nil
	}
	return err == nil, err
}

// AddTargets adds targets to the open action id now, before it ends: for
// a target a later call checks while the action may still be open.
func (d *DB) AddTargets(ctx context.Context, id int64, targets []string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	tag, err := d.pool.Exec(ctx, `update actions set targets = targets || array(select t from unnest($2::text[]) t where t <> all(targets))
		where id = $1 and ended_at is null`, id, merge(nil, targets))
	if err == nil && tag.RowsAffected() == 0 {
		err = fmt.Errorf("%w: %d", ErrNoAction, id)
	}
	return err
}

// RecordAction records a run once by its key. One that lasts (no EndedAt)
// takes what changed with the next write; once it ended, nothing changes it,
// and a write returns false.
func (d *DB) RecordAction(ctx context.Context, a Action) (bool, error) {
	if err := d.migrate(ctx); err != nil {
		return false, err
	}
	tag, err := d.pool.Exec(ctx, `insert into actions as was (key, actor_kind, actor, action, targets, task, detail, outcome, started_at, ended_at)
		values (nullif($1, ''), $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict (key) do update
		set action = excluded.action, targets = excluded.targets, task = excluded.task, detail = excluded.detail, outcome = excluded.outcome, ended_at = excluded.ended_at
		where was.ended_at is null`,
		a.Key, a.ActorKind, a.Actor, a.Action, merge(nil, a.Targets), a.Task, clean(a.Detail), a.Outcome, a.StartedAt, a.EndedAt)
	return tag.RowsAffected() == 1, err
}

// Actions are the actions f picks, the newest start first.
func (d *DB) Actions(ctx context.Context, f ActionFilter) ([]Action, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select "+actionCols+` from actions
		where ($1::timestamptz is null or started_at >= $1)
		and ($2::timestamptz is null or started_at < $2)
		and ($3::bigint = 0 or (started_at, id) < (select started_at, id from actions where id = $3))
		and ($5::text = '' or starts_with(key, $5))
		and ($6::text = '' or task = $6)
		and ($7::text = '' or $7 = any(targets))
		and ($8::bigint = 0 or id = $8)
		and ($9::timestamptz is null or ended_at is null or ended_at > $9)
		and ($10::integer = 0 or run = $10)
		and ($11::text = '' or actor_kind = 'person' and actor = $11 or 'user/' || $11 = any(targets))
		order by started_at desc, id desc limit $4`, orNil(f.Since), orNil(f.Until), f.Before, f.Limit, f.KeyPrefix, f.Task, f.Target, f.ID, orNil(f.EndedAfter), f.Run, f.Person)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanAction)
}

func (m *Memory) StartAction(_ context.Context, a Action) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ids++
	a.ID, a.Key, a.Targets, a.Detail, a.Outcome, a.EndedAt = m.ids, "", merge(nil, a.Targets), "", "", nil
	m.actions = append(m.actions, a)
	return a.ID, nil
}

func (m *Memory) EndAction(_ context.Context, id int64, at time.Time, outcome, detail string, targets []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.actions, func(a Action) bool { return a.ID == id && a.EndedAt == nil })
	if i < 0 {
		return fmt.Errorf("%w: %d", ErrNoAction, id)
	}
	a := &m.actions[i]
	a.EndedAt, a.Outcome, a.Detail, a.Targets = &at, outcome, detail, merge(a.Targets, targets)
	return nil
}

func (m *Memory) KeepParts(_ context.Context, id int64, run int32, parts []Part) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.actions, func(a Action) bool { return a.ID == id })
	if i < 0 {
		return fmt.Errorf("%w: %d", ErrNoAction, id)
	}
	m.actions[i].Parts, m.actions[i].Run = slices.Clone(parts), run
	return nil
}

func (m *Memory) TakeBack(_ context.Context, ids []int64, by int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var them []*Action
	for i := range m.actions {
		if a := &m.actions[i]; slices.Contains(ids, a.ID) && (by == 0 || a.UndoneBy == 0) {
			them = append(them, a)
		}
	}
	if len(them) < len(ids) {
		return false, nil
	}
	for _, a := range them {
		a.UndoneBy = by
	}
	return true, nil
}

func (m *Memory) AddTargets(_ context.Context, id int64, targets []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.actions, func(a Action) bool { return a.ID == id && a.EndedAt == nil })
	if i < 0 {
		return fmt.Errorf("%w: %d", ErrNoAction, id)
	}
	m.actions[i].Targets = merge(m.actions[i].Targets, targets)
	return nil
}

func (m *Memory) RecordAction(_ context.Context, a Action) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a.Targets = merge(nil, a.Targets)
	if i := slices.IndexFunc(m.actions, func(b Action) bool { return a.Key != "" && b.Key == a.Key }); i >= 0 {
		was := &m.actions[i]
		if was.EndedAt != nil {
			return false, nil
		}
		was.Action, was.Targets, was.Task, was.Detail, was.Outcome, was.EndedAt = a.Action, a.Targets, a.Task, a.Detail, a.Outcome, a.EndedAt
		return true, nil
	}
	m.ids++
	a.ID = m.ids
	m.actions = append(m.actions, a)
	return true, nil
}

func (m *Memory) Actions(_ context.Context, f ActionFilter) ([]Action, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	newest := func(a, b Action) int { return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID)) }
	all := slices.SortedFunc(slices.Values(m.actions), newest)
	cut := -1
	if f.Before != 0 {
		cut = slices.IndexFunc(all, func(a Action) bool { return a.ID == f.Before })
		if cut < 0 {
			return []Action{}, nil
		}
	}
	out := []Action{}
	for _, a := range all[cut+1:] {
		if len(out) == f.Limit {
			break
		}
		if (f.Since.IsZero() || !a.StartedAt.Before(f.Since)) && (f.Until.IsZero() || a.StartedAt.Before(f.Until)) && strings.HasPrefix(a.Key, f.KeyPrefix) &&
			(f.Task == "" || a.Task == f.Task) && (f.Run == 0 || a.Run == f.Run) && (f.Target == "" || slices.Contains(a.Targets, f.Target)) && (f.ID == 0 || a.ID == f.ID) &&
			(f.Person == "" || a.ActorKind == ByPerson && a.Actor == f.Person || slices.Contains(a.Targets, "user/"+f.Person)) &&
			(f.EndedAfter.IsZero() || a.EndedAt == nil || a.EndedAt.After(f.EndedAfter)) {
			out = append(out, a)
		}
	}
	return out, nil
}
