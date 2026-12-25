package say

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testTable(t *testing.T, entries ...Entry) {
	t.Helper()
	tb := &table{whole: map[string]*sentence{}, open: map[string][]*sentence{}, rows: map[string]int{}, grammar: german}
	for _, err := range tb.add(entries) {
		t.Fatal(err)
	}
	tables["xx"] = func() *table { return tb }
	t.Cleanup(func() { delete(tables, "xx") })
}

// What the platform says comes out in German with the same names in it; what
// it did not say stays.
func TestIn(t *testing.T) {
	testTable(t,
		Entry{Key: "{title} is gone", Text: "{title} ist weg"},
		Entry{Key: "{name} and {other} cannot run together", Text: "{name} und {other} laufen nicht zusammen"},
		Entry{Key: "Try again in a minute.", Text: "Versuch es in einer Minute noch einmal."},
		Entry{Key: "the app did not become healthy, because {~why}", Text: "die App ist nicht gesund geworden, denn {why}"},
		Entry{Key: "it ran out of memory", Text: "ihr ging der Arbeitsspeicher aus"},
		Entry{Key: "The update of {title}", Text: "Das Update von {title}"},
		Entry{Key: "It goes to {&names}.", Text: "Es geht an {names}."},
		Entry{Key: "It keeps {&~parts}.", Text: "Es behält {parts}."},
		Entry{Key: "{#n} apps", Text: "{n} Apps"},
		Entry{Key: "1 app", Text: "1 App"},
		Entry{Key: "the mail", Text: "die Mail"},
		Entry{Key: "{#n} of {#all} machines answer", Text: "{n|1=Ein Server antwortet|{n} Server antworten} von {all}"},
		Entry{Key: "It ends in {@left}.", Text: "Es endet in {left}."},
		Entry{Key: "It takes {@time}.", Text: "Es dauert {time}."},
		Entry{Key: "Remove {~what} of {title}", Text: "{what|the key=Den Schlüssel|the file=Die Datei|{what}} von {title} entfernen"},
		Entry{Key: "the key", Text: "der Schlüssel"},
		Entry{Key: "It takes {size} of memory.", Text: "Es braucht {size} Arbeitsspeicher."},
		Entry{Key: "{~who} ran out of memory", Text: "{who|backups=Den Backups|{who}} ging der Arbeitsspeicher aus"},
		Entry{Key: "It says {&~parts} too.", Text: "Es nennt auch {parts|mail=die Mail|{parts}}."},
		Entry{Key: "from {/names}", Text: "aus {names}"},
		Entry{Key: "signed in", Text: "angemeldet"},
		Entry{Key: "nobody {~words} gets in", Text: "niemand {words} kommt hinein"},
		Entry{Key: "It goes on {@day}.", Text: "Am {day} geht es."},
		Entry{Key: "{&~who} may open it.", Text: "{who|nobody=Niemand|{who}} darf es öffnen."},
		Entry{Key: "{first} and {#n} others", Text: "{first} und {n} weitere"},
		Entry{Key: "Calendar", Text: "Kalender"},
		Entry{Key: "Team chat", Text: "Team-Chat"},
		Entry{Key: "{~name} {~said}, and the account is open.", Text: "{name} {said}, und das Konto ist offen."},
		Entry{Key: "never signed in since {@day}", Text: "war seit {day} nie angemeldet"},
		Entry{Key: "{by} {~decision} it.", Text: "{by} hat {decision|approved=Ja|declined=Nein|{decision}} gesagt."},
		Entry{Key: "Your computer{name} is lost.", Text: "Dein Computer{name} ist weg."},
		Entry{Key: "It is there since {@day}", Text: "Es ist seit dem {day} da"},
		Entry{Key: "Open {title}", Text: "{title} öffnen"},
		Entry{Key: "Look at {title}", Text: "Sieh dir an: {title}"},
		Entry{Key: "It connects to {~parts}.", Text: "Es verbindet sich mit {parts}."},
		Entry{Key: "Did you know?", Text: "Wusstest du das?"},
		Entry{Key: "{username} has {#n} apps", Text: "{username} hat {n} Apps"},
		Entry{Key: "Guest Wi-Fi of this house", Text: "Gäste-WLAN dieses Hauses"},
		Entry{Key: "{@from} to {@~to}", Text: "{from} bis {to|now=jetzt|{to}}"},
		Entry{Key: "at {doc}", Text: "unter {doc}"},
		Entry{Key: "restart {name}", Text: "{name} neu starten"},
		Entry{Key: "Undo of {name}", Text: "Rücknahme von {name}"},
		Entry{Key: "open {title} to {~whom}", Text: "{title} für {whom|anyone who reaches the cell=alle öffnen, die hierherkommen|{whom} öffnen}"},
		Entry{Key: "{&names} is", Text: "{names} weg ist"},
		Entry{Key: "In {app}, use the tool {tool} with {sent}", Text: "In {app} ein Werkzeug nutzen: {tool} mit {sent}"},
		Entry{Key: "Holes that are {/~levels} count", Text: "{levels|critical, high or medium=Mindestens mittelschwere Lücken|{levels}} zählen"},
	)
	for in, want := range map[string]string{
		"Files is gone":        "Files ist weg",
		"Files is gone.":       "Files ist weg.",
		"Gone Fishing is gone": "Gone Fishing ist weg",
		"Files is here":        "Files is here",
		// More than a name.
		"It was there, but now it is gone": "It was there, but now it is gone",
		"":                                 "",
		// A name with "and" could be read in two ways: nothing changes.
		"Food and Drink and Wiki cannot run together": "Food and Drink and Wiki cannot run together",
		"Food and Wiki cannot run together":           "Food und Wiki laufen nicht zusammen",
		// A cause within its message, and one the platform does not know.
		"The update of Files: the app did not become healthy, because it ran out of memory. Try again in a minute. Details: exit 137: it ran out of memory": "Das Update von Files: die App ist nicht gesund geworden, denn ihr ging der Arbeitsspeicher aus. Versuch es in einer Minute noch einmal. Details: exit 137: it ran out of memory",
		"the app did not become healthy, because panic: nil map":       "die App ist nicht gesund geworden, denn panic: nil map",
		"Files is gone. Try again in a minute.":                        "Files ist weg. Versuch es in einer Minute noch einmal.",
		"Files is gone. Ask Tom.":                                      "Files ist weg. Ask Tom.",
		"It ran out of memory.":                                        "Ihr ging der Arbeitsspeicher aus.",
		"It goes to Files, Mail and Wiki.":                             "Es geht an Files, Mail und Wiki.",
		"It goes to Files.":                                            "Es geht an Files.",
		"It goes to Research and Development" + Joined + ".":           "Es geht an Research and Development.",
		"It goes to Sales and" + Joined + " Research and Development.": "Es geht an Sales und Research and Development.",
		"It keeps 3 apps, 1 app and the mail.":                         "Es behält 3 Apps, 1 App und die Mail.",
		"1 of 3 machines answer":                                       "Ein Server antwortet von 3",
		"2 of 3 machines answer":                                       "2 Server antworten von 3",
		"some of 3 machines answer":                                    "some of 3 machines answer",
		"It ends in 3 days 4 hours.":                                   "Es endet in 3 Tagen und 4 Stunden.",
		"It takes 3 days 4 hours.":                                     "Es dauert 3 Tage und 4 Stunden.",
		"It takes 1 minute.":                                           "Es dauert 1 Minute.",
		"Remove the key of Files":                                      "Den Schlüssel von Files entfernen",
		"Remove the mail of Files":                                     "die Mail von Files entfernen",
		"It takes 1.5 GB of memory.":                                   "Es braucht 1,5 GB Arbeitsspeicher.",
		"It takes 1.5.2 of memory.":                                    "Es braucht 1.5.2 Arbeitsspeicher.",
		"Files is gone\nTry again in a minute.":                        "Files ist weg\nVersuch es in einer Minute noch einmal.",
		"It goes on Monday, 2 November 2026.":                          "Am Montag, 2. November 2026 geht es.",
		"It goes on 2 January.":                                        "Am 2. Januar geht es.",
		"It is there since 2 January 2026.":                            "Es ist seit dem 2. Januar 2026 da.",
		"Open Acme Inc.":                                               "Acme Inc öffnen.",
		"Look at Acme Inc.":                                            "Sieh dir an: Acme Inc.",
		"It goes on 2026-11-02.":                                       "Am 2026-11-02 geht es.",
		"Ana, Ben and 2 others may open it.":                           "Ana, Ben und 2 weitere darf es öffnen.",
		"Ana and Food and Drink may open it.":                          "Ana and Food und Drink darf es öffnen.",
		"nobody may open it.":                                          "Niemand darf es öffnen.",
		// Where one ends and the next begins, its own words tell.
		"Anna von der Lee never signed in since 3 days, and the account is open.": "Anna von der Lee war seit 3 Tagen nie angemeldet, und das Konto ist offen.",
		"Ben never signed in since 1 January 2026, and the account is open.":      "Ben war seit 1. Januar 2026 nie angemeldet, und das Konto ist offen.",
		"Anna Lee approved it.":      "Anna Lee hat Ja gesagt.",
		"Anna Lee thought about it.": "Anna Lee thought about it.",
		// A name that touches a word brings its space.
		"Your computer is lost.":     "Dein Computer ist weg.",
		"Your computer Mia is lost.": "Dein Computer Mia ist weg.",
		"Your computers is lost.":    "Dein Computers ist weg.",
		// Lists the code puts together.
		"nobody from Food and Drink, Sales or Ops gets in":       "niemand aus Food and Drink, Sales oder Ops kommt hinein",
		"nobody signed in and from Sales or from Berlin gets in": "niemand angemeldet und aus Sales oder aus Berlin kommt hinein",
		"nobody from this or that" + Joined + " gets in":         "niemand aus this or that kommt hinein",
		"signed in; or from Sales":                               "angemeldet; oder aus Sales",
		"signed in and well":                                     "signed in and well",
		// The platform has these words, and an app can have them as its name.
		"Calendar":                                "Kalender",
		"Calendar ran out of memory":              "Calendar ging der Arbeitsspeicher aus",
		"Team chat ran out of memory":             "Team chat ging der Arbeitsspeicher aus",
		"backups ran out of memory":               "Den Backups ging der Arbeitsspeicher aus",
		"Calendar: it ran out of memory":          "Calendar: ihr ging der Arbeitsspeicher aus",
		"Team chat: it ran out of memory":         "Team chat: ihr ging der Arbeitsspeicher aus",
		"It says Calendar, mail and the key too.": "Es nennt auch Calendar, die Mail und der Schlüssel.",
		// The last thing in a sentence may be long, whatever ends it.
		"It connects to the mail: 1 app.": "Es verbindet sich mit die Mail: 1 App.",
		// A name in small letters starts a sentence too.
		"Did you know? ada has 3 apps":               "Wusstest du das? ada hat 3 Apps",
		"Files is gone. ada has 3 apps. It is there": "Files ist weg. ada hat 3 Apps. It is there",
		"Files is gone. ada has 3 apps":              "Files ist weg. ada hat 3 Apps",
		// What stands in brackets is mostly a name or a number.
		"It ran out of memory (exit 137).":              "Ihr ging der Arbeitsspeicher aus (exit 137).",
		"It ran out of memory (signed in)":              "Ihr ging der Arbeitsspeicher aus (angemeldet)",
		"Food (it ran out of memory)":                   "Food (it ran out of memory)",
		"Guest Wi-Fi of this house: on":                 "Gäste-WLAN dieses Hauses: an",
		"Files: off":                                    "Files: off",
		"Holes that are critical, high or medium count": "Mindestens mittelschwere Lücken zählen",
		// "to" and "at" make no sentence of what is around them.
		"2 January to 5 January":          "2. Januar bis 5. Januar",
		"2026-11-02 15:04 UTC to now":     "2026-11-02 15:04 UTC bis jetzt",
		"nobody asked to replace the key": "nobody asked to replace the key",
		"Offer to switch":                 "Offer to switch",
		"at Acme Cloud":                   "unter Acme Cloud",
		"at most 200 bytes":               "at most 200 bytes",
		"leaves it as it is":              "leaves it as it is",
		"Files, Food and Drink is":        "Files, Food und Drink weg ist",
		`In Files, use the tool send with {"it is":"at a, to b"}`: `In Files ein Werkzeug nutzen: send mit {"it is":"at a, to b"}`,
		// However many ways there are to cut what nobody knows, it ends soon.
		strings.Repeat("this and that, or: more (so) of it. ", 100) + "Files is gone": strings.Repeat("this and that, or: more (so) of it. ", 100) + "Files is gone",
		strings.Repeat("Files is gone\n", 500):                                        strings.Repeat("Files ist weg\n", 500),
	} {
		if got := In("xx", in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
		if got := In("en", in); got != in {
			t.Errorf("English %q became %q", in, got)
		}
	}
	// In a text somebody else may have written, only whole ones count.
	for in, want := range map[string]string{
		"Files is gone":                                "Files is gone", // two words of its own
		"The update of Files":                          "Das Update von Files",
		"Try again in a minute.":                       "Versuch es in einer Minute noch einmal.",
		"I looked. Try again in a minute.":             "I looked. Try again in a minute.",
		"the mail":                                     "the mail",
		strings.Repeat("Try again in a minute. ", 200): strings.Repeat("Try again in a minute. ", 200),
		// What the platform notes in small letters, and what it names, it knows.
		"restart wiki":                              "wiki neu starten",
		"restart it when you can":                   "restart it when you can",
		"Undo of wiki-update-a":                     "Rücknahme von wiki-update-a",
		"Undo of Files":                             "Undo of Files",
		"open it to nobody":                         "open it to nobody",
		"open Files to anyone who reaches the cell": "Files für alle öffnen, die hierherkommen",
	} {
		if got := Whole("xx", in); got != want {
			t.Errorf("mixed %q\n got %q\nwant %q", in, got, want)
		}
	}
}

// An answer changes where its types say so, and only for who asked.
func TestAnswer(t *testing.T) {
	testTable(t,
		Entry{Key: "It is ready", Text: "Es ist bereit"},
		Entry{Key: "{name} is on its way", Text: "{name} ist unterwegs"},
	)
	type inner struct {
		Says []string          `json:"says" said:"platform"`
		By   map[string]string `json:"by" said:"platform"`
	}
	type Base struct {
		Note string `json:"note" said:"mixed"`
	}
	type view struct {
		Base
		Title string  `json:"title"`
		Name  string  `json:"name" said:"platform,Ours"`
		Ours  bool    `json:"-"`
		Why   *string `json:"why" said:"platform"`
		In    *inner  `json:"in"`
		All   []inner `json:"all"`
		Any   any     `json:"any"`
		Self  *view   `json:"self,omitempty"`
		when  time.Time
	}
	ready := "It is ready"
	in := &inner{Says: []string{ready, "Anna"}, By: map[string]string{"a": ready}}
	v := view{Base: Base{Note: ready}, Title: ready, Name: ready, Why: &ready, In: in, All: []inner{*in, {}}, Any: map[string]any{"x": in, "y": ready}, Self: &view{Name: ready, Ours: true, Why: &ready}}
	before, _ := json.Marshal(v)
	got, _ := json.Marshal(Answer("xx", v))
	want := strings.ReplaceAll(string(before), ready, "Es ist bereit")
	want = strings.ReplaceAll(want, `"title":"Es ist bereit"`, `"title":"It is ready"`)
	want = strings.ReplaceAll(want, `"y":"Es ist bereit"`, `"y":"It is ready"`)
	want = strings.Replace(want, `"name":"Es ist bereit"`, `"name":"It is ready"`, 1)
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if after, _ := json.Marshal(v); string(after) != string(before) {
		t.Errorf("the value itself changed: %s", after)
	}
	if out := Answer("en", v); out.(view).Why != &ready {
		t.Error("English was copied")
	}
	if got := Answer("xx", []any{nil, 1, view{}}); got.([]any)[1] != 1 {
		t.Errorf("got %v", got)
	}
}

func TestTimes(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	if got := Times("de", "Seit 2026-12-08 15:04 UTC steht sie still.", zone); got != "Seit 8. Dezember 2026, 16:04 Uhr steht sie still." {
		t.Error(got)
	}
}
