package stalwart

import (
	"strings"
	"testing"
)

// Only a reader the platform lets send passes the senders' rule; a shared
// mailbox nobody may send as refuses everyone, also before the platform
// said who (E-573).
func TestSharedSenders(t *testing.T) {
	groups := []account{{ID: "g1", Name: "contact", Address: "Contact@corp.test"}, {ID: "g2", Name: "desk", Address: "desk@corp.test"}}
	people := []account{{Name: "ann", Address: "ann@corp.test"}, {Name: "bob", Address: "bob@corp.test"}}
	got := sendersOf(groups, people, map[string]SharedAccess{"contact": {Readers: []string{"ann"}, Senders: []string{"ann", "bob"}}})
	if len(got) != 2 || got[0].address != "contact@corp.test" || strings.Join(got[0].senders, ",") != "ann@corp.test" || len(got[1].senders) != 0 {
		t.Fatalf("senders %+v", got)
	}
	s := fromSieve(got)
	if !strings.Contains(s, `:is "from" "contact@corp.test" {
    if not string :comparator "i;unicode-casemap" :is "${env.authenticated_as}" ["ann@corp.test"] {`) ||
		!strings.Contains(s, `:is "from" "desk@corp.test" {
    reject "550 5.7.1 Only the people allowed to send as desk@corp.test do; ask an admin.";
}`) {
		t.Errorf("rule:\n%s", s)
	}
	if closed := sendersOf(groups, people, nil); len(closed) != 2 || len(closed[0].senders)+len(closed[1].senders) != 0 {
		t.Errorf("before the platform said: %+v", closed)
	}
}
