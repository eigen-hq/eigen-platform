package api

import (
	"context"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// Who looked at a conversation is kept and shown to its person, not to the one
// reading it, and an agent is nobody looking (E-1080).
func TestLookedAt(t *testing.T) {
	ctx := context.Background()
	when := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	s := &Server{Transcripts: &store.Memory{}, Now: func() time.Time { return when }}
	task := &cellv1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: "lea-mail", UID: types.UID("u1")},
		Spec:       cellv1.TaskSpec{Requester: cellv1.Requester{Kind: "Human", Name: "lea", ID: "p1"}},
	}
	look := func(c *Caller, v *taskView) *taskView {
		if err := s.looked(ctx, c, task, v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// An agent reading is nobody looking: nothing kept, nothing shown.
	if v := look(&Caller{ID: "ops", Role: RoleAgent}, &taskView{}); v.LookedBy != nil {
		t.Errorf("agent got LookedBy: %+v", v.LookedBy)
	}
	// An admin opens it: kept, but not shown to the admin themselves.
	if v := look(&Caller{ID: "a1", Username: "anna", Role: RoleAdmin}, &taskView{}); len(v.LookedBy) != 0 {
		t.Errorf("admin saw their own look: %+v", v.LookedBy)
	}
	// The person sees the admin opened their conversation, and only that.
	v := look(&Caller{ID: "p1", Username: "lea", Role: "member"}, &taskView{})
	if len(v.LookedBy) != 1 || v.LookedBy[0].Who != "anna" || !v.LookedBy[0].At.Equal(when) {
		t.Fatalf("person's LookedBy: %+v", v.LookedBy)
	}
	// A withheld view keeps nothing: the reader got none of the content.
	look(&Caller{ID: "b1", Username: "bob", Role: RoleAdmin}, &taskView{Withheld: true})
	reads, err := s.Transcripts.ReadsOf(ctx, []string{"u1"})
	if err != nil || len(reads) != 1 || reads[0].Name != "anna" {
		t.Fatalf("withheld read was kept: %+v %v", reads, err)
	}
}
