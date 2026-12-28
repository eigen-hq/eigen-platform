package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// What is past its time goes, more than a batch of it too; what is younger,
// what the cluster still has and who joined stay.
func TestDBForget(t *testing.T) {
	ctx, db := context.Background(), testDB(t)
	if _, err := db.AdoptCell(ctx, "here"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := db.pool.Exec(ctx, `
		with t (uid, ended, kept) as (select 'old-' || i, now() - interval '400 days', now() - interval '3 days' from generate_series(1, 120) i
			union all values ('young', now() - interval '300 days', now() - interval '3 days'), ('back', now() - interval '400 days', now() - interval '3 days'),
				('leaving', now() - interval '400 days', now()))
			insert into history (uid, kind, name, app, task, person, created_at, ended_at, kept_at, object) select uid, 'task', uid, '', '', '', ended, ended, kept, '{}' from t;
		insert into task_headers (uid, name, cell, task, at) values ('back', 'back', 'here', '{}', now() - interval '400 days'),
			('live', 'live', 'here', '{}', now() - interval '400 days'), ('lost', 'lost', 'gone', '{}', now() - interval '400 days'), ('late', 'late', 'gone', '{}', now());
		insert into task_items (task, seq, item, at) select uid, 0, '{}', now() - interval '400 days' from (select uid from history union select uid from task_headers) x;
		insert into task_steps (task, n, run, at, call) select task, 0, 0, at, 'GET /v0/apps' from task_items;
		insert into task_ratings (task, seq, person_id, person, up) select task, 0, 'p', 'anna', true from task_items;
		insert into web_seen (task, url) select task, 'https://example.com' from task_items;
		insert into promises (task, agent, what, due_at, state, ended_at) values ('a', 'ops', 'old', now(), 'kept', now() - interval '8 days'),
			('a', 'ops', 'young', now(), 'kept', now()), ('a', 'ops', 'open', now() - interval '400 days', 'open', null);
		insert into model_usage (task, seq, agent, model, input_tokens, output_tokens, at) values ('a', 0, 'ops', 'old', 1, 1, now() - interval '400 days'), ('a', 1, 'ops', 'young', 1, 1, now());
		insert into gateway_usage (account, model, input_tokens, output_tokens, at) values ('a', 'old', 1, 1, now() - interval '400 days'), ('a', 'young', 1, 1, now())`); err != nil {
		t.Fatal(err)
	}
	for days, url := range map[int]string{0: "https://today.example", 1: "https://yesterday.example", 5: "https://old.example"} {
		if err := db.Saw(ctx, SeenByAssistant("p", now.AddDate(0, 0, -days)), []string{url}); err != nil {
			t.Fatal(err)
		}
	}
	first := RecordFrom(now)
	if _, err := db.pool.Exec(ctx, `insert into history (uid, kind, name, app, task, person, created_at, ended_at, kept_at, object)
			values ('c-old', 'change', 'c-old', '', '', '', now(), $1::timestamptz - interval '1 second', now() - interval '3 days', '{}'), ('c-young', 'change', 'c-young', '', '', '', now(), $1, now() - interval '3 days', '{}'),
				('c-leaving', 'change', 'c-leaving', '', '', '', now(), $1::timestamptz - interval '1 second', now(), '{}')`, first); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, `insert into actions (key, actor_kind, actor, action, targets, started_at) values (null, 'person', 'old', 'x', '{}', $1::timestamptz - interval '1 second'),
			('run/1', 'operator', 'old', 'x', '{}', $1::timestamptz - interval '1 year'), ('join/1', 'machine', 'm1', 'join', '{}', $1::timestamptz - interval '1 year'), (null, 'person', 'young', 'x', '{}', $1)`, first); err != nil {
		t.Fatal(err)
	}
	for range 2 { // again, with nothing left to do
		if err := db.Forget(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct{ what, sql, want string }{
		{"conversations and changes", "select string_agg(uid, ' ' order by uid) from history", "back c-leaving c-young leaving young"},
		{"headers", "select string_agg(uid, ' ' order by uid) from task_headers", "back late live"},
		{"transcripts", "select string_agg(task, ' ' order by task) from task_items", "back late leaving live young"},
		{"steps", "select string_agg(task, ' ' order by task) from task_steps", "back late leaving live young"},
		{"ratings", "select string_agg(task, ' ' order by task) from task_ratings", "back late leaving live young"},
		{"pages read", "select string_agg(task, ' ' order by task) from web_seen where url = 'https://example.com'", "back late leaving live young"},
		{"pages of assistants", "select string_agg(url, ' ' order by url) from web_seen where url <> 'https://example.com'", "https://today.example https://yesterday.example"},
		{"promises", "select string_agg(what, ' ' order by what) from promises", "open young"},
		{"what models used", "select string_agg(model, ' ') from model_usage", "young"},
		{"what keys used", "select string_agg(model, ' ') from gateway_usage", "young"},
		{"audit log", "select string_agg(actor, ' ' order by actor) from actions", "m1 young"},
	} {
		var got string
		if err := db.pool.QueryRow(ctx, "select coalesce(("+x.sql+"), '')").Scan(&got); err != nil || got != x.want {
			t.Errorf("%s: %q %v, want %q", x.what, got, err, x.want)
		}
	}
}

// The record reaches back three whole years and the one under way.
func TestRecordFrom(t *testing.T) {
	for now, want := range map[string]string{"2026-12-31T23:59:59Z": "2023-01-01", "2027-01-01T00:00:00+01:00": "2023-01-01", "2027-01-01T00:00:00Z": "2024-01-01"} {
		at, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := RecordFrom(at).Format(time.DateOnly); got != want {
			t.Errorf("at %s: from %s, want %s", now, got, want)
		}
	}
}

func TestMemoryDropsTalks(t *testing.T) { testDropTalks(t, &Memory{}) }

func TestDBDropsTalks(t *testing.T) { testDropTalks(t, testDB(t)) }

// Of a conversation that is deleted nothing is left but what its models used,
// and the others keep all of theirs.
func testDropTalks(t *testing.T, db interface {
	history
	Append(ctx context.Context, task string, from int, items []json.RawMessage) error
	Items(ctx context.Context, task string) ([]Item, error)
	AddStep(ctx context.Context, task string, st Step, max int, repeat bool) (int, *Step, error)
	Steps(ctx context.Context, task string, excerpts bool) ([]Step, error)
	Rate(ctx context.Context, r Rating) error
	Ratings(ctx context.Context, tasks ...string) ([]Rating, error)
	PutAttachment(ctx context.Context, a Attachment, data []byte, room int64) error
	BindAttachments(ctx context.Context, task, uploader string, ids []string) (int, error)
	Attachments(ctx context.Context, task string, ids []string) ([]Attachment, error)
	KeepTasks(ctx context.Context, cell string, changed []Header, live []string) error
	TasksBefore(ctx context.Context, cell string) ([]Header, error)
	AddPromise(ctx context.Context, p Promise) (Promise, error)
	Promises(ctx context.Context, f PromiseFilter) ([]Promise, error)
	RecordUsage(ctx context.Context, u Usage) error
	UsageOf(ctx context.Context, task string) ([]Usage, error)
	DropTalks(ctx context.Context, uids, names []string) error
}) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []string{"gone", "stays"} {
		uid, name := "uid-"+x, "ask-"+x
		must(db.Append(ctx, uid, 0, []json.RawMessage{json.RawMessage(`{"text":"x"}`)}))
		_, _, err := db.AddStep(ctx, uid, Step{Run: 1, At: time.Now(), Call: "GET /v0/apps"}, 10, false)
		must(err)
		must(db.Rate(ctx, Rating{Task: uid, Seq: 1, PersonID: "ben", Person: "ben"}))
		must(db.PutAttachment(ctx, Attachment{ID: "file-" + x, Uploader: "ben", Name: "a.txt", MediaType: "text/plain", Size: 1, At: time.Now()}, []byte("x"), 1000))
		_, err = db.BindAttachments(ctx, uid, "ben", []string{"file-" + x})
		must(err)
		_, err = db.AddPromise(ctx, Promise{Task: name, Agent: "ops", What: "Look again", Due: time.Now().Add(time.Hour)})
		must(err)
		must(db.RecordUsage(ctx, Usage{Task: uid, Agent: "ops", Model: "m", Tokens: Tokens{Input: 1, Output: 1}}))
		must(db.KeepPast(ctx, []Past{
			{Kind: PastTask, UID: uid, Name: name, Person: "ben", Created: time.Now(), Ended: time.Now(), Object: json.RawMessage(`{"spec":{}}`)},
			{Kind: PastTask, UID: uid + "-child", Name: name + "-child", Person: "ben", Created: time.Now(), Ended: time.Now(), Object: json.RawMessage(`{"spec":{"parent":"` + name + `"}}`)},
		}, time.Now()))
	}
	must(db.KeepTasks(ctx, "a-lost-cell", []Header{{UID: "uid-gone", Name: "ask-gone", Task: json.RawMessage(`{}`)}, {UID: "uid-stays", Name: "ask-stays", Task: json.RawMessage(`{}`)}}, []string{"uid-gone", "uid-stays"}))
	below, err := db.Past(ctx, PastFilter{Kind: PastTask, Parents: []string{"ask-gone"}})
	if err != nil || len(below) != 1 || below[0].UID != "uid-gone-child" {
		t.Fatalf("what it asked other agents for: %+v %v", below, err)
	}
	for range 2 { // twice is as good as once
		must(db.DropTalks(ctx, []string{"uid-gone", "uid-gone-child"}, []string{"ask-gone", "ask-gone-child"}))
	}
	left := func(x string) []int {
		t.Helper()
		uid, name := "uid-"+x, "ask-"+x
		items, err := db.Items(ctx, uid)
		must(err)
		steps, err := db.Steps(ctx, uid, true)
		must(err)
		ratings, err := db.Ratings(ctx, uid)
		must(err)
		files, err := db.Attachments(ctx, uid, nil)
		must(err)
		past, err := db.Past(ctx, PastFilter{Kind: PastTask, Name: name})
		must(err)
		child, err := db.Past(ctx, PastFilter{Kind: PastTask, Parents: []string{name}})
		must(err)
		headers, err := db.TasksBefore(ctx, "here")
		must(err)
		headers = slices.DeleteFunc(headers, func(h Header) bool { return h.UID != uid })
		promises, err := db.Promises(ctx, PromiseFilter{})
		must(err)
		promises = slices.DeleteFunc(promises, func(p Promise) bool { return p.Task != name })
		used, err := db.UsageOf(ctx, uid)
		must(err)
		return []int{len(items), len(steps), len(ratings), len(files), len(past), len(child), len(headers), len(promises), len(used)}
	}
	if got := left("gone"); !slices.Equal(got, []int{0, 0, 0, 0, 0, 0, 0, 0, 1}) {
		t.Errorf("of the deleted one is left: %v", got)
	}
	if got := left("stays"); !slices.Equal(got, []int{1, 1, 1, 1, 1, 1, 1, 1, 1}) {
		t.Errorf("of the other one is left: %v", got)
	}
}
