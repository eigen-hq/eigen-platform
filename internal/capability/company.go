package capability

import (
	"slices"
	"strings"
	"unicode"
)

// Need is a job a company needs done, and the words of its own that say so.
type Need struct {
	ID string
	// Words are the parts of the text that asked for it, as they stand
	// there.
	Words []string
	// Trade: nobody asked for it; companies in this line of work need it.
	Trade bool
}

// Basics is what nearly every company needs, whatever it does: where to
// begin when it said nothing that names a job.
var Basics = []string{"file-storage", "calendar", "projects", "office-editing"}

// trade is a line of work and the jobs a small company in it needs first.
// A word that ends in * stands for every word that begins with it, as
// German puts words together: "handwerk*" is Handwerksbetrieb too.
type trade struct {
	words []string
	jobs  []string
}

// trades are in no order that matters: a text may name several.
var trades = []trade{
	{[]string{"construction", "builder", "builders", "building company", "building firm", "building contractor", "build houses", "timber", "carpenter", "carpenters", "carpentry", "plumber", "plumbers", "plumbing", "electrician", "electricians", "roofer", "roofers", "roofing", "painter", "painters", "joinery", "craftsmen", "trades", "landscaping", "gardener", "gardeners", "heating",
		"bau", "bauen", "holzbau*", "baufirma", "bauunternehm*", "bauleit*", "handwerk*", "zimmerei*", "zimmerer", "tischler*", "schreiner*", "dachdeck*", "elektrik*", "elektro*", "maler*", "sanitär*", "heizung*", "klempner*", "installateur*", "gartenbau*", "galabau", "metallbau*", "fliesenleger*"},
		[]string{"file-storage", "projects", "calendar"}},
	{[]string{"architect", "architects", "architecture", "engineering", "engineers", "surveyor", "surveyors", "architekt*", "ingenieur*", "planungsbüro", "statiker*", "vermess*"},
		[]string{"file-storage", "projects", "office-editing"}},
	{[]string{"agency", "marketing", "advertising", "design studio", "branding", "public relations", "film production", "agentur*", "werbe*", "designbüro", "filmproduktion*", "mediengestalt*"},
		[]string{"projects", "file-storage", "office-editing", "analytics"}},
	{[]string{"software", "saas", "developers", "app development", "programmers", "startup", "start-up", "tech company", "it company", "softwarefirma", "softwareentwickl*", "entwickler*", "it-firma", "it-dienstleist*", "systemhaus"},
		[]string{"code", "issues", "wiki", "monitoring"}},
	{[]string{"law firm", "lawyer", "lawyers", "attorney", "attorneys", "notary", "tax advisor", "tax advisors", "accountants", "accounting firm", "kanzlei*", "anwalt*", "anwält*", "rechtsanwalt*", "rechtsanwält*", "notar*", "steuerberat*", "wirtschaftsprüf*"},
		[]string{"file-storage", "calendar", "office-editing"}},
	{[]string{"consulting", "consultancy", "consultants", "coaching", "coach", "unternehmensberat*", "beratung*", "berater*"},
		[]string{"calendar", "file-storage", "office-editing", "projects"}},
	{[]string{"doctor", "doctors", "dentist", "dentists", "medical practice", "clinic", "physiotherapist", "physiotherapy", "veterinarian", "vet practice", "care service", "arzt*", "ärzt*", "zahnarzt*", "zahnärzt*", "tierarzt*", "praxis", "physio*", "pflegedienst*", "therapeut*", "heilpraktik*", "apotheke*"},
		[]string{"calendar", "file-storage", "wiki"}},
	{[]string{"online shop", "web shop", "onlineshop*", "onlinehandel*", "webshop*"},
		[]string{"projects", "file-storage", "analytics"}},
	{[]string{"retail", "retailer", "we sell", "shops", "store owner", "einzelhandel*", "großhandel*", "laden", "ladengeschäft", "händler*", "verkaufen", "filiale*"},
		[]string{"projects", "file-storage", "calendar"}},
	{[]string{"restaurant", "restaurants", "café", "cafe", "bar", "bakery", "bakeries", "baker", "bake", "catering", "hotel", "hotels", "guesthouse", "gastronom*", "bäcker*", "backen", "metzger*", "konditor*", "brauerei*", "pension", "ferienwohnung*"},
		[]string{"calendar", "file-storage", "projects"}},
	{[]string{"manufacturing", "manufacturer", "factory", "workshop", "machine shop", "repair shop", "repairs", "we repair", "fertigung*", "produktion*", "herstell*", "werkstatt*", "reparatur*", "reparier*", "maschinenbau*", "kfz*", "autohaus*"},
		[]string{"file-storage", "projects", "wiki"}},
	{[]string{"logistics", "transport", "haulage", "freight", "logistik*", "spedition*", "fuhrunternehm*", "umzugsunternehm*"},
		[]string{"calendar", "file-storage", "projects"}},
	{[]string{"association", "charity", "non-profit", "nonprofit", "ngo", "foundation", "sports club", "church", "parish", "verein*", "stiftung*", "gemeinnützig*", "gemeinde*", "kirchengemeinde*"},
		[]string{"file-storage", "calendar", "notes"}},
	{[]string{"school", "schools", "kindergarten", "daycare", "nursery", "university", "teachers", "tutoring", "music school", "schule*", "kita*", "lehrer*", "nachhilfe*", "hochschule*", "musikschule*", "fahrschule*"},
		[]string{"calendar", "file-storage", "wiki"}},
	{[]string{"real estate", "property management", "estate agent", "estate agents", "realtor", "landlord", "immobilien*", "hausverwaltung*", "makler*"},
		[]string{"file-storage", "calendar", "projects"}},
	{[]string{"photographer", "photographers", "photography", "event agency", "events", "wedding", "fotograf*", "veranstaltung*", "eventagentur*", "hochzeit*"},
		[]string{"calendar", "file-storage", "projects"}},
	{[]string{"hairdresser", "hairdressers", "hair salon", "beauty salon", "barber", "barbershop", "spa", "gym", "fitness studio", "yoga studio", "friseur*", "frisör*", "kosmetik*", "nagelstudio*", "fitnessstudio*", "yogastudio*", "tattoo*"},
		[]string{"calendar", "file-storage", "notes"}},
	{[]string{"cleaning company", "cleaning service", "janitor", "janitors", "facility management", "security service", "reinigungsfirma*", "gebäudereinig*", "reinigungsdienst*", "hausmeister*", "sicherheitsdienst*"},
		[]string{"calendar", "projects", "file-storage"}},
	{[]string{"farm", "farmer", "farmers", "agriculture", "winery", "vineyard", "landwirt*", "bauernhof", "weingut*", "winzer*"},
		[]string{"calendar", "projects", "file-storage"}},
}

// Needs reads what a company says about itself ("we build houses with 14
// people and share plans from the site"): first the jobs it names, in the
// order of the text, then what its line of work needs beside them. None
// when it names neither.
func Needs(text string) []Need {
	in := read(text)
	var out []Need
	at := map[string]int{}
	add := func(id string, words []string, trade bool) {
		for i := range out {
			if out[i].ID == id {
				return
			}
		}
		out = append(out, Need{ID: id, Words: words, Trade: trade})
	}
	for _, c := range List {
		var said []string
		first := len(in)
		for _, w := range append([]string{c.ID, c.Title}, c.words...) {
			for _, i := range found(in, w) {
				first = min(first, i[0])
				if q := text[in[i[0]].from:in[i[1]-1].to]; !slices.Contains(said, q) {
					said = append(said, q)
				}
			}
		}
		if len(said) > 0 {
			at[c.ID] = first
			add(c.ID, longest(said), false)
		}
	}
	slices.SortStableFunc(out, func(a, b Need) int { return at[a.ID] - at[b.ID] })
	for _, t := range trades {
		var said []string
		for _, w := range t.words {
			for _, i := range found(in, w) {
				if q := text[in[i[0]].from:in[i[1]-1].to]; !slices.Contains(said, q) {
					said = append(said, q)
				}
			}
		}
		if len(said) == 0 {
			continue
		}
		for _, id := range t.jobs {
			add(id, longest(said), true)
		}
	}
	return out
}

// longest drops what is part of another: "video" beside "video calls".
func longest(said []string) []string {
	return slices.DeleteFunc(slices.Clone(said), func(a string) bool {
		return slices.ContainsFunc(said, func(b string) bool { return len(b) > len(a) && strings.Contains(b, a) })
	})
}

// token is a word of a text in lower case, and where it stands in it.
type token struct {
	word     string
	from, to int
}

func read(text string) []token {
	var out []token
	from := -1
	for i, r := range text + " " {
		letter := unicode.IsLetter(r) || unicode.IsDigit(r)
		if letter && from < 0 {
			from = i
		}
		if !letter && from >= 0 {
			out = append(out, token{strings.ToLower(text[from:i]), from, i})
			from = -1
		}
	}
	return out
}

// found are the places phrase stands at in in, each as the first word and
// the one after the last; a phrase that ends in * takes any ending.
func found(in []token, phrase string) [][2]int {
	stem := strings.HasSuffix(phrase, "*")
	want := words(phrase)
	var out [][2]int
	for i := 0; len(want) > 0 && i+len(want) <= len(in); i++ {
		if !slices.EqualFunc(in[i:i+len(want)], want, func(t token, w string) bool {
			return t.word == w || stem && w == want[len(want)-1] && strings.HasPrefix(t.word, w)
		}) {
			continue
		}
		out = append(out, [2]int{i, i + len(want)})
	}
	return out
}
