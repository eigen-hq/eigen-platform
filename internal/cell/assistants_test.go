package cell

import (
	"regexp"
	"testing"
)

// A person's assistant is named after them (E-503): a name of the cell's
// apps whatever their username holds, with a hash when someone else's
// assistant or an app has that name already.
func TestAssistantApp(t *testing.T) {
	none := func(string) bool { return false }
	valid := regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	for _, c := range []struct{ username, want string }{
		{"anna", "assistant-anna"},
		{"Anna.Weber@Example.com", "assistant-anna-weber-example-com"},
		{"a-very-long-username-that-goes-on", "assistant-a-very-long-username-tha"},
		{"jürgen", "assistant-j-rgen"},
		{"...", "assistant-" + ShortHash("...")},
	} {
		if got := AssistantApp(c.username, none); got != c.want || !valid.MatchString(got) {
			t.Errorf("%q: %q, want %q", c.username, got, c.want)
		}
	}
	if got := AssistantApp("anna", func(n string) bool { return n == "assistant-anna" }); got != "assistant-anna-"+ShortHash("anna") {
		t.Errorf("taken: %q", got)
	}
}

// Quiet hours are times of day; the limit is no negative amount.
func TestAssistantSettingsCheck(t *testing.T) {
	if err := DefaultAssistants.Check(); err != nil {
		t.Errorf("defaults: %v", err)
	}
	for _, s := range []AssistantSettings{{Limit: -1, QuietFrom: "20:00", QuietTo: "07:00"}, {Limit: 5, QuietFrom: "24:00", QuietTo: "07:00"}, {Limit: 5, QuietFrom: "20:00", QuietTo: "7"}} {
		if s.Check() == nil {
			t.Errorf("%+v passes", s)
		}
	}
}
