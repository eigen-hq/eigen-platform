package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

type promises interface {
	notes
	AddPromise(ctx context.Context, p Promise) (Promise, error)
	Promises(ctx context.Context, f PromiseFilter) ([]Promise, error)
	EndPromise(ctx context.Context, id int64, from, to, by, why string, check func(Promise) error) (Promise, error)
}

func TestMemoryPromises(t *testing.T) { testPromises(t, &Memory{}) }

func TestDBPromises(t *testing.T) { testPromises(t, testDB(t)) }

// A promise is open until its time, when it is kept or missed; its person
// lets the agent off and takes that back. Each person sees their own and,
// asked for, those promised to nobody (E-554). Notes have a kind and may
// be about a person (E-557).
func testPromises(t *testing.T, s promises) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	add := func(task, person string, due time.Duration) Promise {
		t.Helper()
		p, err := s.AddPromise(ctx, Promise{Task: task, Agent: "cell-agent-ops", Person: person, PersonID: "uid-" + person, What: "check " + task, Due: now.Add(due)})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	soon := add("ask-1", "anna", time.Minute)
	later := add("ask-1", "anna", time.Hour)
	other := add("ask-2", "ben", -time.Minute)
	if soon.State != PromiseOpen || soon.Person != "anna" || !soon.Due.Equal(now.Add(time.Minute)) {
		t.Fatalf("%+v", soon)
	}
	unowned, err := s.AddPromise(ctx, Promise{Task: "diagnose-1", Agent: "cell-agent-ops", What: "look again", Due: now.Add(2 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	due, err := s.Promises(ctx, PromiseFilter{DueBy: now.Add(2 * time.Minute)})
	if err != nil || len(due) != 2 || due[0].ID != other.ID || due[1].ID != soon.ID {
		t.Fatalf("due: %v %+v", err, due)
	}
	mine, err := s.Promises(ctx, PromiseFilter{PersonID: "uid-anna"})
	if err != nil || len(mine) != 2 || mine[1].ID != later.ID {
		t.Fatalf("anna's: %v %+v", err, mine)
	}
	if mine, _ := s.Promises(ctx, PromiseFilter{PersonID: "uid-anna", Unowned: true}); len(mine) != 3 || mine[2].ID != unowned.ID {
		t.Errorf("anna's and nobody's: %+v", mine)
	}

	refuse := errors.New("not yours")
	if _, err := s.EndPromise(ctx, soon.ID, PromiseOpen, PromiseReleased, "ben", "", func(Promise) error { return refuse }); !errors.Is(err, refuse) {
		t.Errorf("a refused release: %v", err)
	}
	p, err := s.EndPromise(ctx, soon.ID, PromiseOpen, PromiseReleased, "anna", "", nil)
	if err != nil || p.State != PromiseReleased || p.EndedAt == nil || p.EndedBy != "anna" {
		t.Fatalf("released: %v %+v", err, p)
	}
	if _, err := s.EndPromise(ctx, soon.ID, PromiseOpen, PromiseKept, "platform", "", nil); !errors.Is(err, ErrPromiseState) {
		t.Errorf("a released promise kept: %v", err)
	}
	if p, err := s.EndPromise(ctx, soon.ID, PromiseReleased, PromiseOpen, "anna", "", nil); err != nil || p.State != PromiseOpen || p.EndedAt != nil {
		t.Errorf("taken back: %v %+v", err, p)
	}
	if p, err := s.EndPromise(ctx, other.ID, PromiseOpen, PromiseMissed, "platform", "task ask-2 is gone", nil); err != nil || p.Why != "task ask-2 is gone" {
		t.Errorf("missed: %v %+v", err, p)
	}
	if _, err := s.EndPromise(ctx, 999999, PromiseOpen, PromiseKept, "platform", "", nil); !errors.Is(err, ErrNoPromise) {
		t.Errorf("no such promise: %v", err)
	}
	// An ended one stays listed for a while, never due again.
	if all, _ := s.Promises(ctx, PromiseFilter{PersonID: "uid-ben"}); len(all) != 1 || all[0].State != PromiseMissed {
		t.Errorf("ben's: %+v", all)
	}
	if due, _ := s.Promises(ctx, PromiseFilter{DueBy: now.Add(2 * time.Minute)}); len(due) != 1 || due[0].ID != soon.ID {
		t.Errorf("due after: %+v", due)
	}
	for i := 2; i < MaxPromises; i++ {
		add("ask-1", "anna", time.Hour)
	}
	if _, err := s.AddPromise(ctx, Promise{Task: "ask-1", Agent: "a", What: "x", Due: now}); !errors.Is(err, ErrPromises) {
		t.Errorf("past the limit: %v", err)
	}

	n, err := s.AddNote(ctx, Note{Scope: PersonScope("anna"), Kind: KindRule, Text: "Costs first.", WriterKind: ByAgent, Writer: "ops", Task: "ask-1"})
	if err != nil || n.Kind != KindRule || n.Scope.Kind != ScopePerson {
		t.Fatalf("a note about anna: %v %+v", err, n)
	}
	if f, err := s.AddNote(ctx, Note{Scope: CellScope(), Text: "x", WriterKind: ByPerson, Writer: "admin"}); err != nil || f.Kind != KindFact {
		t.Errorf("a note without a kind: %v %+v", err, f)
	}
	if r, err := s.ReplaceNote(ctx, n.ID, Note{Text: "Costs before anything starts.", WriterKind: ByAgent, Writer: "ops"}, nil); err != nil || r.Kind != KindRule || r.Scope != PersonScope("anna") {
		t.Errorf("a correction keeps kind and scope: %v %+v", err, r)
	}
	if got, err := s.Notes(ctx, []Scope{PersonScope("anna")}, false); err != nil || len(got) != 1 || got[0].Text != "Costs before anything starts." {
		t.Errorf("anna's notes: %v %+v", err, got)
	}
}
