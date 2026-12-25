package store

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Who looked at a conversation that is not their own (E-1080). An admin or a
// support person reads the conversations of others, as an IT department reads
// its tickets; the person it is with gets to see who did, once per reader and
// day, so "who has read what I wrote to the agent?" has an answer (GDPR, Art.
// 15). A conversation's person reading their own is nobody looking, and an
// agent is none either. The reads go with the conversation (DropTalks).

// TalkRead is one person, on one day, looking at somebody else's
// conversation.
type TalkRead struct {
	// Task is the conversation's UID; Reader the account id of who looked,
	// and Name their username then.
	Task, Reader, Name string
	// At is the last moment they looked that day.
	At time.Time
}

// NoteRead keeps that reader (account id, username) looked at the conversation
// of UID task at at: once per reader and day, with the latest moment.
func (d *DB) NoteRead(ctx context.Context, task, reader, name string, at time.Time) error {
	if task == "" || reader == "" {
		return nil
	}
	if err := d.migrate(ctx); err != nil {
		return err
	}
	_, err := d.pool.Exec(ctx, `insert into talk_reads (task, reader, name, day, at) values ($1, $2, $3, ($4 at time zone 'UTC')::date, $4)
		on conflict (task, reader, day) do update set name = excluded.name, at = excluded.at where talk_reads.at < excluded.at`,
		task, reader, name, at.UTC())
	return err
}

// ReadsOf is who looked at each of these conversations (their UIDs), newest
// first; it leaves out nobody but reads nothing of what the conversations say.
func (d *DB) ReadsOf(ctx context.Context, tasks []string) ([]TalkRead, error) {
	if len(tasks) == 0 {
		return nil, nil
	}
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, err := d.pool.Query(ctx, "select task, reader, name, at from talk_reads where task = any($1) order by at desc", tasks)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TalkRead])
}

func (m *Memory) NoteRead(_ context.Context, task, reader, name string, at time.Time) error {
	if task == "" || reader == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	day := at.UTC().Format(time.DateOnly)
	for i := range m.reads {
		r := &m.reads[i]
		if r.Task == task && r.Reader == reader && r.At.UTC().Format(time.DateOnly) == day {
			if r.At.Before(at) {
				r.Name, r.At = name, at.UTC()
			}
			return nil
		}
	}
	m.reads = append(m.reads, TalkRead{Task: task, Reader: reader, Name: name, At: at.UTC()})
	return nil
}

func (m *Memory) ReadsOf(_ context.Context, tasks []string) ([]TalkRead, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []TalkRead{}
	for _, r := range m.reads {
		for _, t := range tasks {
			if r.Task == t {
				out = append(out, r)
				break
			}
		}
	}
	slices.SortFunc(out, func(a, b TalkRead) int { return b.At.Compare(a.At) })
	return out, nil
}
