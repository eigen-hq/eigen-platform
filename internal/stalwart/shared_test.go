package stalwart

import (
	"errors"
	"slices"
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

// sharing is jane's mailbox, with further addresses and mail in two folders.
func sharing(t *testing.T) (f *fakeMail, jane string) {
	f = newFakeMail(t)
	if _, err := f.c.Create(t.Context(), "jane", "Jane"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.AddAliases(t.Context(), "jane", []string{"j.doe", "sales"}); err != nil {
		t.Fatal(err)
	}
	if no, err := f.c.Nobodys(t.Context(), []string{"jane", "Sales", "jane+shop", "jonas"}); err != nil || !slices.Equal(no, []string{"jonas"}) {
		t.Fatalf("nobody's: %v %v", no, err)
	}

	jane = f.account("jane")["id"].(string)
	if _, err := f.c.EnsureFolder(t.Context(), jane, "Orders", ""); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"one", "two", "two"} {
		f.put(jane, "inbox", x)
	}
	f.put(jane, "Orders", "three")
	return f, jane
}

// A mailbox that becomes a shared one keeps its addresses and all its mail,
// each once, also what arrives meanwhile, wherever the way there breaks off:
// the process ends or the server refuses, at every single call, and the next
// try goes on.
func TestShareMailboxLosesNothing(t *testing.T) {
	for _, dies := range []bool{false, true} {
		for at, done := 1, false; !done; at++ {
			f, jane := sharing(t)
			calls, down, took := 0, false, false
			f.on = func(method, account string) bool {
				if method == "x:Account/get" || method == "x:Domain/get" {
					return !down
				}
				if calls++; calls == at {
					// Mail comes in at the worst moment. While the address
					// changes hands it is refused, and its sender hears.
					took, down = f.deliver("sales", "late"), dies
					return false
				}
				return !down
			}
			_, err := f.c.ShareMailbox(t.Context(), "jane", "Orders desk")
			f.on = nil
			if done = calls < at; done {
				if err != nil {
					t.Fatalf("nothing went wrong: %v", err)
				}
				break
			}
			if took && !slices.Contains(slices.Concat(f.holds("User"), f.holds("Group")), "Inbox/late") {
				t.Fatalf("call %d: the mail that arrived is gone", at)
			}
			// Whoever looks finds the mailbox: the person's or the shared one.
			_, perr := f.c.AccountID(t.Context(), "jane")
			_, serr := f.c.sharedNamed(t.Context(), "jane")
			if perr != nil && serr != nil {
				t.Fatalf("call %d: the mailbox is nowhere: %v %v", at, perr, serr)
			}
			if err != nil && !errors.Is(err, ErrSharing) && !dies {
				if a := f.account("jane"); a == nil || a["id"] != jane || f.account("sales")["id"] != jane || a["description"] != "Jane" {
					t.Fatalf("call %d: %v, and the mailbox is not as before: %v", at, err, f.objects["Account"])
				}
			}
			s, err := f.c.ShareMailbox(t.Context(), "jane", "Orders desk")
			if err != nil || s.Name != "jane" || s.Description != "Orders desk" {
				t.Fatalf("call %d: the next try: %+v %v", at, s, err)
			}
			g := f.account("jane")
			if g["@type"] != "Group" || f.account("sales")["id"] != g["id"] || f.account("j.doe")["id"] != g["id"] || len(f.objects["Account"]) != 1 {
				t.Fatalf("call %d: the addresses: %v", at, f.objects["Account"])
			}
			want := []string{"Inbox/one", "Inbox/two", "Inbox/two", "Orders/three"}
			if took {
				want = slices.Insert(want, 0, "Inbox/late")
			}
			if got := f.holds("Group"); !slices.Equal(got, want) {
				t.Fatalf("call %d: it holds %v, want %v", at, got, want)
			}
		}
	}
}

// Whoever removes the mailbox while the last of its mail is on its way to the
// shared one takes none of it along.
func TestRemovingAHalfSharedMailbox(t *testing.T) {
	f, _ := sharing(t)
	moved := false
	f.on = func(method, _ string) bool {
		now := f.account("jane")
		if now != nil && now["@type"] == "Group" {
			moved = true
		} else if method == "x:Account/set" && len(f.holds("Group")) == 4 && now != nil {
			f.deliver("jane", "late")
		}
		return !moved || method != "Email/query"
	}
	if _, err := f.c.ShareMailbox(t.Context(), "jane", "Orders"); !errors.Is(err, ErrSharing) {
		t.Fatalf("a share that breaks off: %v", err)
	}
	f.on = nil
	if err := f.c.Remove(t.Context(), "jane"); !errors.Is(err, ErrSharing) {
		t.Errorf("removing it: %v", err)
	}
	if _, err := f.c.ShareMailbox(t.Context(), "jane", "Orders"); err != nil {
		t.Fatal(err)
	}
	if got := f.holds("Group"); !slices.ContainsFunc(got, func(m string) bool { return strings.Contains(m, "late") }) {
		t.Errorf("the shared mailbox holds %v", got)
	}
}
