package cell

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

const details = "Details:"

var blank = regexp.MustCompile(`\n\s*\n`)

// Letter is a mail or a channel's warning as a person reads it (E-730, E-1540,
// E-1590): first what happened, then what they have to know, and one page to
// open. What only some want to know follows that, and the technical detail
// comes last. No sentence says what the reader sees anyway or already read.
// The code writes it in English, and it goes out in the language of whoever
// reads it (E-1134).
type Letter struct {
	// Subject is the mail's, and the headline of its page.
	Subject string `json:"subject"`
	// Feels is the face it opens with.
	Feels Feeling `json:"feels,omitempty"`
	// App is the mark of the app it is about (MarkOf), drawn beside the face.
	App string `json:"app,omitempty"`
	// Say are the paragraphs in the order a person needs them, only what they
	// have to know before they act. Empty ones are left out. They may hold
	// Markdown, as what an agent wrote does.
	Say []string `json:"say,omitempty"`
	// Code is one to type in somewhere, drawn large. Say names it too.
	Code string `json:"code,omitempty"`
	// Facts are what one looks up: when, by whom, until when. They say what
	// would make a sentence of its own otherwise.
	Facts []Fact `json:"facts,omitempty"`
	// Rows are several things of a kind, each on its own.
	Rows []Row `json:"rows,omitempty"`
	// More are paragraphs for whoever wants to know more, below the button.
	More []string `json:"more,omitempty"`
	// See is the button, the page at Link: a few words that say what one does
	// there ("Look at it and decide").
	See  string `json:"see,omitempty"`
	Link string `json:"link,omitempty"`
	// About is how a mail that comes again and again ends: small, at the end.
	About string `json:"about,omitempty"`
	// Raw is the technical detail: what the platform saw, names, codes.
	Raw string `json:"raw,omitempty"`
	// Domain is the cell it comes from: some people look after several.
	Domain string `json:"domain,omitempty"`
}

// Fact is a word or two and what they are here: "Since", a time.
type Fact struct {
	Name string `json:"name" said:"platform"`
	Is   string `json:"is" said:"mixed"`
}

// Row is one of several things: what it is, what stands beside it (a time, an
// amount), and a line about it.
type Row struct {
	Name   string `json:"name" said:"mixed"`
	Beside string `json:"beside,omitempty" said:"mixed"`
	About  string `json:"about,omitempty" said:"mixed"`
	// Theirs are a name and a line somebody else wrote, a person, an app or an
	// agent: they stay in their language.
	Theirs bool `json:"theirs,omitempty"`
	// Full is how much of it is used up, in percent; 0 draws no bar.
	Full int `json:"full,omitempty"`
}

// in is the row's name and line in lang.
func (r Row) in(lang string) (name, about string) {
	if r.Theirs {
		return r.Name, r.About
	}
	return say.In(lang, r.Name), say.In(lang, r.About)
}

// In is the letter as somebody reads it: in their language, and with the
// moments it names in the zone of the company.
func (l Letter) In(lang string, zone *time.Location) (subject, body string) {
	zone = cmp.Or(zone, time.UTC)
	if lang = l.goesOutIn(lang); lang == "" {
		return inwords.LocalTimes(l.Subject, zone), inwords.LocalTimes(l.Text(), zone)
	}
	return say.Times(lang, say.In(lang, l.Subject), zone), say.Times(lang, l.text(lang), zone)
}

// goesOutIn is lang, or "" for English while the subject has no words in it:
// no letter is half of one language and half of another.
func (l Letter) goesOutIn(lang string) string {
	if say.Knows(lang, l.Subject) {
		return lang
	}
	return ""
}

// Text is the letter's body in English, its moments in UTC.
func (l Letter) Text() string { return l.text("") }

func (l Letter) text(lang string) string {
	var parts []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	for _, s := range l.Say {
		add(plain(say.In(lang, strings.TrimSpace(s))))
	}
	var lines []string
	for _, f := range l.Facts {
		lines = append(lines, say.In(lang, f.Name)+": "+say.In(lang, f.Is))
	}
	add(strings.Join(lines, "\n"))
	lines = nil
	for _, r := range l.Rows {
		name, about := r.in(lang)
		line := "- " + plain(name)
		if r.Beside != "" {
			line += " (" + say.In(lang, r.Beside) + ")"
		}
		if about != "" {
			line += "\n  " + strings.ReplaceAll(plain(about), "\n", "\n  ")
		}
		lines = append(lines, line)
	}
	add(strings.Join(lines, "\n"))
	if l.Link != "" {
		add(say.In(lang, cmp.Or(l.See, "Have a look")) + ":\n" + l.Link)
	}
	for _, s := range l.More {
		add(plain(say.In(lang, strings.TrimSpace(s))))
	}
	// Without blank lines, so nothing in it reads as a paragraph of ours.
	if raw := blank.ReplaceAllString(strings.TrimSpace(l.Raw), "\n"); raw != "" {
		sep := " "
		if strings.Contains(raw, "\n") {
			sep = "\n"
		}
		add(say.In(lang, details) + sep + raw)
	}
	if l.About != "" {
		add(say.In(lang, l.About))
	}
	add(l.Domain)
	return strings.Join(parts, "\n\n") + "\n"
}

// plain is a text without the marks that only a drawn page has a use for.
func plain(s string) string { return strings.NewReplacer("**", "", "`", "").Replace(s) }

// Excerpt is the start of a Markdown text, at most n characters of it: it
// keeps its lines, and ends with one where it can.
func Excerpt(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	s = string(r[:n])
	if at := strings.LastIndex(s, "\n"); at > len(s)/2 {
		return strings.TrimSpace(s[:at]) + "\n\n..."
	}
	return strings.TrimSpace(s) + " ..."
}

// Reader is somebody the cell writes to, with the language they read; "" for
// one who never said.
type Reader struct {
	Address  string `json:"address"`
	Language string `json:"language,omitempty"`
}

// Copy is a letter in one language, for those who read it; "" is English.
type Copy struct {
	Language      string
	To            []string
	Subject, Body string
	Page          Page
}

// Letters is a letter that calls something by the word its readers have for
// it, as an app by what stands on its tile: what it says for each language.
type Letters func(lang string) Letter

// Alike is l for every language.
func (l Letter) Alike() Letters { return func(string) Letter { return l } }

// Copies are the letter for each of to in their language, or in the
// company's.
func (l Letter) Copies(to []Reader, company string, zone *time.Location) []Copy {
	return l.Alike().Copies(to, company, zone)
}

// Copies are the letter for each of to in their language, or in the
// company's.
func (ls Letters) Copies(to []Reader, company string, zone *time.Location) (copies []Copy) {
	in := map[string][]string{}
	for _, r := range to {
		lang := cmp.Or(r.Language, company)
		lang = ls(lang).goesOutIn(lang)
		in[lang] = append(in[lang], r.Address)
	}
	for _, lang := range slices.Sorted(maps.Keys(in)) {
		subject, body := ls(lang).In(lang, zone)
		copies = append(copies, Copy{Language: lang, To: in[lang], Subject: subject, Body: body, Page: ls(lang).page(lang, cmp.Or(zone, time.UTC))})
	}
	return copies
}

// Post mails the letter to everyone in their language, or in the company's.
// send is the mail server's way, or a test's. Once it went out to somebody it
// counts: trying again would repeat it to them.
func (ls Letters) Post(ctx context.Context, m Mail, to []Reader, company string, zone *time.Location, send func(ctx context.Context, m Mail, to []string, subject, body string) error) error {
	copies := ls.Copies(to, company, zone)
	var failed []error
	for _, c := range copies {
		m.Language, m.Page = c.Language, c.Page
		if err := send(ctx, m, c.To, c.Subject, c.Body); err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) < len(copies) {
		return nil
	}
	return errors.Join(failed...)
}

// Unfit is why a value a person entered does not fit, in the parts of a
// message (E-730, E-1540): "What is wrong | Why | What to do | raw: technical text".
// The API answers with the parts.
func Unfit(format string, args ...any) error { return unfit(fmt.Sprintf(format, args...)) }

type unfit string

func (u unfit) Error() string { return string(u) }

// Sentences is an error's text to show in one piece: the parts of one Unfit
// wrote as sentences, without the technical one; any other as it is.
func Sentences(err error) string {
	said, _, _ := strings.Cut(err.Error(), " | raw: ")
	return strings.ReplaceAll(strings.Replace(said, " | ", ". ", 1), " | ", " ")
}
