package cell

import "testing"

// A list is chosen by its zone; a known one takes its kind, and the answer
// that lists is told from a refusal (E-553).
func TestReputation(t *testing.T) {
	got, err := CheckReputation([]ReputationList{{Zone: " ZEN.dq.Spamhaus.net. "}, {Zone: "list.example.net", Domains: true}})
	if err != nil || got[0] != (ReputationList{Zone: "zen.dq.spamhaus.net", Keyed: true}) || got[1] != (ReputationList{Zone: "list.example.net", Domains: true}) {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range [][]ReputationList{{{Zone: "localhost"}}, {{Zone: "a b.example.net"}}, {{Zone: "x.example.net'"}}, {{Zone: "a.example"}, {Zone: "a.example"}}, make([]ReputationList, 9)} {
		if _, err := CheckReputation(bad); err == nil {
			t.Errorf("%v taken", bad)
		}
	}
	if q := got[0].QueryName("2.0.0.127", "k3y"); q != "2.0.0.127.k3y.zen.dq.spamhaus.net" {
		t.Errorf("keyed query %s", q)
	}
	if CheckReputationKey("abc-12") != nil || CheckReputationKey("a'b") == nil || CheckReputationKey("") == nil {
		t.Error("key check")
	}
	for code, listed := range map[string]bool{"127.0.0.2": true, "127.0.1.2": true, "127.0.0.1": false, "127.255.255.254": false, "127.0.1.255": false, "10.0.0.1": false} {
		if ReputationListed(code) != listed {
			t.Errorf("%s listed: %v", code, !listed)
		}
	}
}
