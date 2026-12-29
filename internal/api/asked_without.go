package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Who asks for an account often says what it goes without: "no invitation,
// she has no address yet, no department". That is no "no" to the account
// (E-899). The rule knows these few details, takes them out before it looks
// for a "no", and holds the call to them. Any other "no" stays one.

// detail is one thing a new account can go without, as a person reads it.
type detail string

const (
	noInvite  detail = "an invitation"
	noAddress detail = "a mail address"
	noGroup   detail = "a department or group"
	noAdmin   detail = "admin rights"
	noHuman   detail = "a person behind it"
	// Someone from outside gets single apps, often for a while: "the books
	// until the end of January, nothing else" (E-939).
	noOther   detail = "any other app"
	noOpenEnd detail = "an open end"
)

// The words for each, in a text of spoken.
const (
	inviteWords  = `einladung\p{L}*|invitations?|invites?`
	addressWords = `(?:e ?)?mail ?(?:adress|address)\p{L}*|adresse|address`
	// Without "address" it can mean both: she has none, or send her none.
	mailWords  = `e ?mails?|mails?`
	groupWords = `abteilung(?:en)?|teams?|gruppen?|departments?|groups?`
	adminWords = `admin\p{L}*(?: rechte?n?| rights?| access)?`
	humanWords = `mensch(?:en)?|person(?:en)?|humans?|people|mitarbeite\p{L}*|employees?`
	allDetails = inviteWords + `|` + addressWords + `|` + mailWords + `|` + groupWords + `|` + adminWords + `|` + humanWords
	// before is what stands in front of a "no" to a detail and says nothing
	// of its own.
	before = `(?:(?:nein|nö|no|nope|aber|but|und|and|bitte|please|also|auch|noch|yet|erstmal|vorerst|just) )*`
	// between stands between the "no" and the detail.
	// day is when something ends: "the end of January", "nächsten Freitag".
	day = `(?:(?:the|zum|zur|dem|end|beginning|middle|of|ende|anfang|mitte|this|next|dies\p{L}*|nächste\p{L}*|kommende\p{L}*|des|der) )*` +
		`(?:years?|months?|weeks?|quarter|jahr\p{L}*|monat\p{L}*|woche|quartals?|tomorrow|morgen|christmas|weihnachten|easter|ostern|\p{N}+\p{L}{0,2}|` +
		`jan(?:uary?|uar)?|feb(?:ruary|ruar)?|march|märz|april|may|mai|june|juni|july|juli|august|september|o[ck]tober|november|de[cz]ember|` +
		`monday|tuesday|wednesday|thursday|friday|saturday|sunday|montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag)`
	between = `(?:(?:noch|eine?\p{L}?|an?|any|eigene\p{L}?|own|bestimmte\p{L}?|feste\p{L}?|echte\p{L}?|real|für|for|von|to|in|the|der|die|das|den) )*`
)

var (
	// goesWithout are the ways to leave a detail out.
	goesWithout = []*regexp.Regexp{
		// "keine Einladung", "without an invitation or a department"
		regexp.MustCompile(` ` + before + `(?:keine?\p{L}?|ohne|weder|no|not|nicht|without|neither) ` + between + `(?:` + allDetails + `)(?: (?:oder|or|noch|nor) ` + between + `(?:` + allDetails + `))* `),
		// "do not send her an invitation", "nicht einladen"
		regexp.MustCompile(` ` + before + `(?:do not|dont) (?:yet )?(?:(?:send|mail) (?:(?:her|him|them|out) )?(?:(?:an?|any|the) )?(?:` + inviteWords + `|` + mailWords + `)|invite (?:her|him|them|anyone)) `),
		regexp.MustCompile(` ` + before + `(?:lade (?:sie|ihn) )?(?:noch |bitte )?nicht (?:gleich |sofort |jetzt )?(?:ein|einladen|eingeladen) `),
		// "Abteilung: keine", "the invitation is not needed"
		regexp.MustCompile(` (?:` + allDetails + `) ` + after + `(?:keine?\p{L}?|none|nicht (?:nötig|notwendig|erforderlich)|not (?:needed|necessary|required)|(?:erst )?später|later) `),
		regexp.MustCompile(` (?:` + inviteWords + `) ` + after + `nicht `),
		nothingElse,
		regexp.MustCompile(` until ` + day + ` `),
	}
	// nothingElse holds an account from outside to the apps they name.
	nothingElse = regexp.MustCompile(` ` + before + `(?:sonst nichts|nichts (?:anderes|weiter|weiteres|sonst)|nothing (?:else|more)|(?:no|not any) other (?:apps?|tools?|programs?)|keine (?:anderen?|weiteren?) (?:apps?|programme?|tools?)) `)
	// endsOn is the day they say it ends. German "bis" is no condition, so it
	// stands beside goesWithout.
	endsOn      = regexp.MustCompile(` (?:until|till|bis) ` + day + ` `)
	detailWords = map[detail]*regexp.Regexp{
		noInvite:  regexp.MustCompile(` (?:` + inviteWords + `|` + mailWords + `|invite|ein|einladen|eingeladen) `),
		noAddress: regexp.MustCompile(` (?:` + addressWords + `|` + mailWords + `) `),
		noGroup:   regexp.MustCompile(` (?:` + groupWords + `) `),
		noAdmin:   regexp.MustCompile(` (?:` + adminWords + `) `),
		noHuman:   regexp.MustCompile(` (?:` + humanWords + `) `),
		noOther:   nothingElse,
		noOpenEnd: regexp.MustCompile(` until `),
	}
	// clause ends what a "no" can reach. A colon does not: "department: none".
	clause = regexp.MustCompile(`[,;()\n]|\s[-–—]+\s|—`)
	// answers is a "no" that opens a sentence about a detail: "No, no invite".
	answers = regexp.MustCompile(`(?i)^(\s*(?:nein|nö|no|nope))\s*,`)
)

// after stands between a detail and the "none" behind it.
const after = `(?:(?:hat|gibt|braucht|brauchen|kommt|folgt|schicke|schicken|verschicke|verschicken|mache|machen|she|he|they|has|sie|er|es|wir|ich|we|is|are|can|noch|yet|an|bitte|please|erstmal|vorerst|derzeit|aktuell) )*`

// leftOut is sentence s without the details of an account it leaves out, and
// which these are.
func leftOut(s string) (rest string, out []detail) {
	text := answers.ReplaceAllString(s, "$1 ")
	var b strings.Builder
	at := 0
	add := func(said, end string) {
		p := spoken(said)
		for _, re := range goesWithout {
			for loc := re.FindStringIndex(p); loc != nil; loc = re.FindStringIndex(p) {
				for d, words := range detailWords {
					if words.MatchString(p[loc[0]:loc[1]]) {
						out = append(out, d)
					}
				}
				p = p[:loc[0]] + " " + p[loc[1]:]
			}
		}
		switch {
		case p == spoken(said):
			p = said
		case strings.Contains(said, "?"):
			p += "?"
		}
		b.WriteString(p + end)
	}
	for _, loc := range clause.FindAllStringIndex(text, -1) {
		add(text[at:loc[0]], text[loc[0]:loc[1]])
		at = loc[1]
	}
	add(text[at:], "")
	if len(out) == 0 {
		return s, nil
	}
	return b.String(), out
}

// keeps tells whether plan p is about an account, which is all that Without
// can be about, and names the first detail it has in spite of the request.
func (q request) keeps(p *plan) (account bool, against detail) {
	has, outside := map[detail]bool{}, false
	person := func(guest bool, until *time.Time) {
		outside = outside || guest
		has[noOther] = has[noOther] || !guest
		has[noOpenEnd] = has[noOpenEnd] || until == nil
	}
	joins := func(groups ...string) {
		has[noGroup] = has[noGroup] || len(groups) > 0
		for _, g := range groups {
			has[noAdmin] = has[noAdmin] || roleGroup(g)
		}
	}
	for _, st := range p.Steps {
		switch {
		case st.Person != nil:
			account = true
			has[noHuman] = true
			person(st.Person.Guest, st.Person.Until)
			has[noInvite] = has[noInvite] || st.Person.Invite
			has[noAddress] = has[noAddress] || st.Person.Email != ""
		case st.Members != nil && len(st.Members.Add) > 0:
			joins(st.Members.Group)
		case st.Operation != nil:
			switch op := st.Operation; op.Operation {
			case "createUser":
				var u struct {
					Email   string
					Groups  []string
					Machine bool
					Guest   bool
					Until   *time.Time
					Invite  bool
				}
				if raw, err := json.Marshal(op.Body); err != nil || json.Unmarshal(raw, &u) != nil {
					return false, ""
				}
				account = true
				has[noHuman] = has[noHuman] || !u.Machine
				has[noAddress] = has[noAddress] || u.Email != ""
				has[noInvite] = has[noInvite] || u.Invite
				joins(u.Groups...)
				person(u.Guest, u.Until)
			case "setGuestApps":
				account, outside = true, true
			case "inviteUser":
				has[noInvite] = true
			case "changeGroupMembers":
				joins(op.Path["name"])
			}
		}
	}
	without := q.Without
	if outside && endsOn.MatchString(spoken(q.Words)) {
		without = append(slices.Clone(without), noOpenEnd)
	}
	if slices.Contains(without, noOther) && !outside {
		return false, "" // of what else, only they can say
	}
	for _, d := range without {
		if has[d] {
			return account, d
		}
	}
	return account, ""
}

// notClear refuses words that are no clear yes, so the agent quotes better,
// goes on without them or asks back.
func notClear(name, doubt string) *Error {
	if doubt != "" {
		doubt = " This one reads so: \"" + doubt + "\""
	}
	return &Error{Status: http.StatusBadRequest, Code: "not-clear", Msg: "These words are no clear yes",
		Detail: "A sentence that says no, sets a condition or asks a question is no request, and neither is one that " + name + " took back or limited later. What counts is the whole sentence around the words." + doubt,
		Next: []Step{
			{Text: "Quote only the sentence that asks for it."},
			{Text: "If that is the one and they want it, make the call without askedFor: what needs no yes is done at once, and the rest waits for one click of theirs."},
			{Text: "If they said no, set a condition or only asked, leave it, and ask them once, in one short question that names it all."},
		}}
}

// leavesOut refuses a plan with a detail its person said to leave out, so the
// agent corrects it instead of asking them again.
func leavesOut(by *keycloak.User, d detail) *Error {
	return &Error{Status: http.StatusBadRequest, Code: "left-out", Msg: "They want this without " + string(d),
		Detail: by.Username + " wrote so in this task, and this would do it all the same. Nothing happened yet.",
		Next:   []Step{{Text: "Make the call again without it, with the same askedFor. Tell them at the end what you left out."}}}
}
