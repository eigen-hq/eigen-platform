package store

import (
	"context"
	"testing"
)

type traces interface {
	TraceWasSent(ctx context.Context, t TraceSent) error
	TracesSent(ctx context.Context, app string) ([]TraceSent, error)
	RecordUsage(ctx context.Context, u Usage) error
	UsageOf(ctx context.Context, task string) ([]Usage, error)
}

func TestMemoryTraces(t *testing.T) { testTraces(t, &Memory{}) }

func TestDBTraces(t *testing.T) { testTraces(t, testDB(t)) }

// What an app got is kept once per answer, apart from what others got; a
// task's model calls come in the order of its transcript.
func testTraces(t *testing.T, db traces) {
	ctx := context.Background()
	for _, s := range []TraceSent{{App: "a", Task: "t", Run: 1}, {App: "a", Task: "t", Run: 1}, {App: "a", Task: "t", Run: 2}, {App: "b", Task: "t", Run: 1}} {
		if err := db.TraceWasSent(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.TracesSent(ctx, "a")
	if err != nil || len(got) != 2 || got[0].Run != 1 || got[1].Run != 2 || got[1].At.IsZero() {
		t.Errorf("sent to a: %v, %v", got, err)
	}
	for _, u := range []Usage{{Task: "t", Seq: 4, Agent: "ops", Model: "m", Tokens: Tokens{Input: 9, Cached: 6, Written: 2, Output: 1}}, {Task: "t", Seq: 1, Agent: "ops", Model: "m", Tokens: Tokens{Input: 5}}, {Task: "x", Seq: 1, Agent: "ops", Model: "m", Tokens: Tokens{Input: 5}}} {
		if err := db.RecordUsage(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	us, err := db.UsageOf(ctx, "t")
	if err != nil || len(us) != 2 || us[0].Seq != 1 || us[1].Cached != 6 || us[1].Written != 2 || us[1].Output != 1 || us[1].At.IsZero() {
		t.Errorf("calls of t: %+v, %v", us, err)
	}
}
