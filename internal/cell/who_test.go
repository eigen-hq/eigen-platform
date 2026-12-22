package cell

import "testing"

func TestWho(t *testing.T) {
	for account, want := range map[string]string{
		AgentAccount("ops", "ba4bebae-0f0e"): "the Ops agent",
		"cell-operator":                      "the platform",
		"anna":                               "anna",
		"cell-agent-":                        "cell-agent-",
	} {
		if got := Who(account); got != want {
			t.Errorf("Who(%q) = %q, want %q", account, got, want)
		}
	}
}
