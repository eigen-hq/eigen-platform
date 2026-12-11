package v1alpha1

import "testing"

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
