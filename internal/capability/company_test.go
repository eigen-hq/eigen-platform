package capability

import (
	"strings"
	"testing"
)

// A company says what it does in its own words, in English or German; each
// job comes with the words that asked for it.
func TestNeeds(t *testing.T) {
	for text, want := range map[string]string{
		"We build houses with 14 people, share plans from the site and lose track of who does what.": "file-storage(plans) projects(who does what) calendar(*build houses)",
		"Wir sind ein Handwerksbetrieb und machen Termine per WhatsApp":                              "calendar(Termine) chat(WhatsApp) file-storage(*Handwerksbetrieb) projects(*Handwerksbetrieb)",
		"Building company, 15 people":  "file-storage(*Building company) projects(*Building company) calendar(*Building company)",
		"Bauunternehmen mit 15 Leuten": "file-storage(*Bauunternehmen) projects(*Bauunternehmen) calendar(*Bauunternehmen)",
		"Video calls and a wiki":       "video-calls(Video calls) wiki(wiki)",
		"Zahnarztpraxis in Köln":       "calendar(*Zahnarztpraxis) file-storage(*Zahnarztpraxis) wiki(*Zahnarztpraxis)",
		"Wir reparieren Fahrräder und brauchen eine Kasse und Lohnabrechnungen": "erp(Kasse) accounting(Lohnabrechnungen) file-storage(*reparieren) projects(*reparieren) wiki(*reparieren)",
		"We send invoices and PASSWORDS":                                        "invoices(invoices) passwords(PASSWORDS)",
		"Hello there":                                                           "",
		"":                                                                      "",
	} {
		var got []string
		for _, n := range Needs(text) {
			star := ""
			if n.Trade {
				star = "*"
			}
			got = append(got, n.ID+"("+star+strings.Join(n.Words, "|")+")")
		}
		if g := strings.Join(got, " "); g != want {
			t.Errorf("Needs(%q)\n got %s\nwant %s", text, g, want)
		}
	}
	for _, tr := range trades {
		for _, id := range tr.jobs {
			if _, ok := Get(id); !ok {
				t.Errorf("%s needs %s, which is no job", tr.words[0], id)
			}
		}
	}
	for _, id := range Basics {
		if _, ok := Get(id); !ok {
			t.Errorf("%s is no job", id)
		}
	}
}
