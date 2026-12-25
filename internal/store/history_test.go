package store

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

type history interface {
	KeepPast(ctx context.Context, ps []Past) error
	Past(ctx context.Context, f PastFilter) ([]Past, error)
}

func TestMemoryPast(t *testing.T) { testPast(t, &Memory{}) }

func TestDBPast(t *testing.T) { testPast(t, testDB(t)) }

func testPast(t *testing.T, s history) {
	ctx := context.Background()
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	past := func(uid, name, app, task string, made, ended time.Time) Past {
		return Past{Kind: PastChange, UID: uid, Name: name, App: app, Task: task, Created: made, Ended: ended, Object: json.RawMessage(`{"n": "` + uid + `"}`)}
	}
	talk := Past{Kind: PastTask, UID: "t", Name: "talk", Person: "p1", Created: at, Ended: at, Object: json.RawMessage(`{}`)}
	if err := s.KeepPast(ctx, []Past{
		past("a", "wiki-1", "wiki", "", at, at), past("b", "wiki-2", "wiki", "talk", at.Add(day), at.Add(5*day)),
		past("c", "crm-1", "crm", "", at.Add(day), at.Add(day)), past("d", "crm-2", "crm", "", at.Add(2*day), at.Add(2*day)), talk,
	}); err != nil {
		t.Fatal(err)
	}
	// Written again after a try that did not get to the end.
	again := past("a", "wiki-1", "wiki", "", at, at)
	again.Object = json.RawMessage(`{"n": "again"}`)
	if err := s.KeepPast(ctx, []Past{again}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		what string
		f    PastFilter
		want []string
	}{
		{"all changes, newest first", PastFilter{Kind: PastChange}, []string{"d", "b", "c", "a"}},
		{"two made in the same second end no page", PastFilter{Kind: PastChange, Limit: 2}, []string{"d", "b", "c"}},
		{"the next page", PastFilter{Kind: PastChange, Limit: 2, Before: at.Add(day)}, []string{"a"}},
		{"under way in a period", PastFilter{Kind: PastChange, Since: at.Add(4 * day), Before: at.Add(9 * day)}, []string{"b"}},
		{"one app's", PastFilter{Kind: PastChange, Apps: []string{"wiki"}}, []string{"b", "a"}},
		{"no app's", PastFilter{Kind: PastChange, Apps: []string{}}, nil},
		{"a task's", PastFilter{Kind: PastChange, Task: "talk"}, []string{"b"}},
		{"by name", PastFilter{Kind: PastChange, Name: "crm-1"}, []string{"c"}},
		{"a person's", PastFilter{Kind: PastTask, Person: "p1"}, []string{"t"}},
		{"another person's", PastFilter{Kind: PastTask, Person: "p2"}, nil},
	} {
		got, err := s.Past(ctx, x.f)
		if err != nil {
			t.Fatalf("%s: %v", x.what, err)
		}
		var uids []string
		for _, p := range got {
			uids = append(uids, p.UID)
		}
		slices.SortFunc(uids, func(a, b string) int { return slices.Index(x.want, a) - slices.Index(x.want, b) })
		if !slices.Equal(uids, x.want) {
			t.Errorf("%s: %v, want %v", x.what, uids, x.want)
		}
		for i := 1; i < len(got); i++ {
			if got[i-1].Created.Before(got[i].Created) {
				t.Errorf("%s: %s is not newest first", x.what, got[i].UID)
			}
		}
	}
	if got, _ := s.Past(ctx, PastFilter{Kind: PastChange, Name: "wiki-1"}); len(got) != 1 || string(got[0].Object) != `{"n": "again"}` || !got[0].Ended.Equal(at) {
		t.Errorf("what was written again: %+v", got)
	}
}

// What is past its time goes, more than a batch of it too; what is younger, a
// conversation the cluster still has and who joined stay.
func TestDBForget(t *testing.T) {
	ctx, db := context.Background(), testDB(t)
	if _, err := db.AdoptCell(ctx, "here"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, `
		with t (uid, ended) as (select 'old-' || i, now() - interval '400 days' from generate_series(1, 120) i
			union all values ('young', now() - interval '300 days'), ('back', now() - interval '400 days'))
			insert into history (uid, kind, name, app, task, person, created_at, ended_at, object) select uid, 'task', uid, '', '', '', ended, ended, '{}' from t;
		insert into task_headers (uid, name, cell, task, at) values ('back', 'back', 'here', '{}', now() - interval '400 days'),
			('live', 'live', 'here', '{}', now() - interval '400 days'), ('lost', 'lost', 'gone', '{}', now() - interval '400 days'), ('late', 'late', 'gone', '{}', now());
		insert into task_items (task, seq, item, at) select uid, 0, '{}', now() - interval '400 days' from (select uid from history union select uid from task_headers) x;
		insert into task_steps (task, n, run, at, call) select task, 0, 0, at, 'GET /v0/apps' from task_items;
		insert into task_ratings (task, seq, person_id, person, up) select task, 0, 'p', 'anna', true from task_items;
		insert into web_seen (task, url) select task, 'https://example.com' from task_items;
		insert into promises (task, agent, what, due_at, state, ended_at) values ('a', 'ops', 'old', now(), 'kept', now() - interval '400 days'),
			('a', 'ops', 'young', now(), 'kept', now()), ('a', 'ops', 'open', now() - interval '400 days', 'open', null);
		insert into model_usage (task, seq, agent, model, input_tokens, output_tokens, at) values ('a', 0, 'ops', 'old', 1, 1, now() - interval '400 days'), ('a', 1, 'ops', 'young', 1, 1, now());
		insert into gateway_usage (account, model, input_tokens, output_tokens, at) values ('a', 'old', 1, 1, now() - interval '400 days'), ('a', 'young', 1, 1, now());
		insert into history (uid, kind, name, app, task, person, created_at, ended_at, object)
			values ('c-old', 'change', 'c-old', '', '', '', now(), now() - interval '4 years', '{}'), ('c-young', 'change', 'c-young', '', '', '', now(), now() - interval '2 years', '{}');
		insert into actions (key, actor_kind, actor, action, targets, started_at) values (null, 'person', 'old', 'x', '{}', now() - interval '11 years'),
			('run/1', 'operator', 'old', 'x', '{}', now() - interval '11 years'), ('join/1', 'machine', 'm1', 'join', '{}', now() - interval '11 years'), (null, 'person', 'young', 'x', '{}', now() - interval '9 years')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Forget(ctx); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ what, sql, want string }{
		{"conversations and changes", "select string_agg(uid, ' ' order by uid) from history", "back c-young young"},
		{"headers", "select string_agg(uid, ' ' order by uid) from task_headers", "back late live"},
		{"transcripts", "select string_agg(task, ' ' order by task) from task_items", "back late live young"},
		{"steps", "select string_agg(task, ' ' order by task) from task_steps", "back late live young"},
		{"ratings", "select string_agg(task, ' ' order by task) from task_ratings", "back late live young"},
		{"pages read", "select string_agg(task, ' ' order by task) from web_seen", "back late live young"},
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
