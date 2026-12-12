package v1alpha1

import (
	"slices"
	"testing"
)

// An own app's owner is asked once for each thing outside its walls; what
// they chose themselves, refused, or the app reaches already is decided
// (E-491).
func TestAsks(t *testing.T) {
	yes := true
	spec := func() *AppSpec {
		return &AppSpec{Owner: "ada", Needs: Needs{Internet: &yes, Outbound: []Outbound{{Port: 993, Purpose: "the mailbox"}}}}
	}
	for name, c := range map[string]struct {
		st   DeploySpec
		cur  *AppSpec
		want int
	}{
		"first":        {want: 2},
		"switched on":  {st: DeploySpec{Start: &DeployStart{Setup: &DeploySetup{Internet: &SetupBlock{Use: true}}}}, want: 1},
		"one allowed":  {st: DeploySpec{Answers: Answers{Allowed: []string{"outbound:993/TCP"}}}, want: 1},
		"both decided": {st: DeploySpec{Answers: Answers{Allowed: []string{"internet"}, Refused: []string{"outbound:993/TCP"}}}},
		"has it":       {cur: spec()},
		"assistant":    {st: DeploySpec{Start: &DeployStart{Assistant: true, Setup: &DeploySetup{Internet: &SetupBlock{Use: true}}}}, want: 2},
	} {
		s := spec()
		if got := c.st.Asks(s, c.cur); len(got) != c.want {
			t.Errorf("%s: asks %v", name, got)
		}
		if len(c.st.Answers.Refused) > 0 && len(s.Needs.Outbound) != 0 {
			t.Errorf("%s: what they refused stays: %+v", name, s.Needs.Outbound)
		}
	}
	if s := spec(); (&DeploySpec{Answers: Answers{Refused: []string{"internet"}}}).Asks(s, nil) == nil || s.Internet() {
		t.Error("the internet stays though refused")
	}
	company := spec()
	company.Owner = ""
	if got := (&DeploySpec{}).Asks(company, nil); len(got) != 0 {
		t.Errorf("a company app asks its starter: %v", got)
	}
}

// An own app keeps what is its own and what it shares within limits;
// everything else of the cell is left out and named (E-492).
func TestSettleOwn(t *testing.T) {
	s := &AppSpec{Needs: Needs{Database: &Database{}, SharedDatabase: "erp", Models: []AppModel{{Name: "default"}}, Turn: true, Context: true}}
	left := (&DeployStart{Owner: "ada", Name: "tool"}).Settle(s)
	if want := []string{"the cell's relay for calls", "the company's database erp", "writing to the cell's knowledge"}; !slices.Equal(left, want) {
		t.Errorf("left out %v, want %v", left, want)
	}
	if n := s.Needs; n.Database == nil || len(n.Models) != 1 || n.SharedDatabase != "" || n.Turn || n.Context {
		t.Errorf("it needs %+v", n)
	}
	if w := s.Wishes(); len(w) != 1 || w[0].Key != WishModels {
		t.Errorf("it asks for %v", w)
	}
	// The question tells the port the network opens, not only what the app says.
	if got := (Outbound{Port: 993, Purpose: "the mailbox"}).text(); got != `any server on the internet on port 993 (it says: "the mailbox")` {
		t.Error(got)
	}
}
