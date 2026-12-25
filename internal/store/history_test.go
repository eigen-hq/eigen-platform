package store

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

type history interface {
	KeepPast(ctx context.Context, ps []Past, at time.Time) error
	KeptPast(ctx context.Context, uids []string) (map[string]Kept, error)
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
	}, at.Add(30*day)); err != nil {
		t.Fatal(err)
	}
	// Written again, as it changed since.
	again := past("a", "wiki-1", "wiki", "", at, at)
	again.Object = json.RawMessage(`{"n": "again", "metadata": {"resourceVersion": "7"}}`)
	if err := s.KeepPast(ctx, []Past{again}, at.Add(31*day)); err != nil {
		t.Fatal(err)
	}
	kept, err := s.KeptPast(ctx, []string{"a", "b", "never"})
	if err != nil || len(kept) != 2 || kept["a"].Version != "7" || !kept["a"].At.Equal(at.Add(31*day)) || !kept["b"].At.Equal(at.Add(30*day)) {
		t.Errorf("what is written, and since when: %+v %v", kept, err)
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
	if got, _ := s.Past(ctx, PastFilter{Kind: PastChange, Name: "wiki-1"}); len(got) != 1 || !strings.Contains(string(got[0].Object), `"n": "again"`) || !got[0].Ended.Equal(at) {
		t.Errorf("what was written again: %+v", got)
	}
}
