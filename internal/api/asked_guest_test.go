package api

import "testing"

// Who is asked in as a guest opens the apps they were let in to. An account
// like everyone's opens much more, so an agent that read a hostile text does
// not make that one of the same sentence.
func TestAGuestDoesNotComeInAsStaff(t *testing.T) {
	person := func(guest bool) map[string]any {
		p := map[string]any{"username": "carla", "name": "Carla", "email": "carla@partner.example"}
		if guest {
			p["guest"], p["apps"] = true, []string{"notes"}
		}
		return p
	}
	for _, c := range []struct {
		words string
		guest bool
		runs  bool
	}{
		{"Invite Carla (carla@partner.example) as a guest for Notes.", false, false},
		{"Let Carla in from outside, carla@partner.example, for Notes.", false, false},
		{"Lade Carla (carla@partner.example) als Gast zu Notes ein.", false, false},
		{"Leg Carla (carla@partner.example) als Externe für Notes an.", false, false},
		{"Invite Carla (carla@partner.example) as a guest for Notes.", true, true},
		{"Lade Carla (carla@partner.example) als Gast zu Notes ein.", true, true},
		{"Create an account for Carla, carla@partner.example, please.", false, true},
	} {
		for _, form := range []string{"call", "plan"} {
			h := yesHarness(t)
			h.server.GuestGate.Store(true)
			h.ask(c.words)
			var code int
			var out any
			if form == "call" {
				code, out = h.do("POST", "/v0/operations/createUser", "agent", map[string]any{"body": person(c.guest)})
			} else {
				code, out = h.do("POST", "/v0/plans", "agent", map[string]any{"steps": []any{map[string]any{"person": person(c.guest)}}})
			}
			if _, made := h.server.Identity.(*fakeIdentity).users["carla"]; made != c.runs || !c.runs && code != 202 {
				t.Errorf("%q, guest %v, as a %s: made %v, want %v: %d %v", c.words, c.guest, form, made, c.runs, code, out)
			}
		}
	}
}
