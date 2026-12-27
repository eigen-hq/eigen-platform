package cell

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

const (
	aboutMail   = "About this mail:"
	technicians = "For technicians:"
	sentBy      = "Sent by your cell"
)

var (
	blank = regexp.MustCompile(`\n\s*\n`)
	// pageLink is the paragraph Letter ends with: what to see, and where.
	pageLink = regexp.MustCompile(`^([^\n]{1,120}):\n(https://[^\s"'<>]+)$`)
)

// Letter is a mail or a channel's warning as a person reads it (E-730):
// first what happened, then why it matters and what the platform does about
// it, then what they do, and one page to open. What only a technician reads
// comes last, under its own name. The code writes it in English, and it goes
// out in the language of whoever reads it (E-1134).
type Letter struct {
	// Subject is the mail's, and the headline of its page.
	Subject string `json:"subject"`
	// Say are the paragraphs in the order a person needs them. Empty ones
	// are left out.
	Say []string `json:"say,omitempty"`
	// Quoted follows them as it is: words of somebody else's, or a task for
	// a coding tool.
	Quoted string `json:"quoted,omitempty"`
	// See names what the page at Link shows ("See how it is going").
	See  string `json:"see,omitempty"`
	Link string `json:"link,omitempty"`
	// About is why a mail that comes again and again comes, and how it ends:
	// small, below the page to open.
	About string `json:"about,omitempty"`
	// Raw is the technical detail: what the platform saw, names, codes.
	Raw string `json:"raw,omitempty"`
	// Domain is the cell it comes from: some people look after several.
	Domain string `json:"domain,omitempty"`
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
		add(say.In(lang, strings.TrimSpace(s)))
	}
	add(l.Quoted)
	if l.Link != "" {
		add(say.In(lang, cmp.Or(l.See, "Have a look")) + ":\n" + l.Link)
	}
	if l.About != "" {
		add(say.In(lang, aboutMail) + " " + say.In(lang, l.About))
	}
	// Without blank lines, so nothing in it reads as a paragraph of ours.
	if raw := blank.ReplaceAllString(strings.TrimSpace(l.Raw), "\n"); raw != "" {
		sep := " "
		if strings.Contains(raw, "\n") {
			sep = "\n"
		}
		add(say.In(lang, technicians) + sep + raw)
	}
	if l.Domain != "" {
		add(say.In(lang, sentBy) + " " + l.Domain)
	}
	return strings.Join(parts, "\n\n") + "\n"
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
		copies = append(copies, Copy{Language: lang, To: in[lang], Subject: subject, Body: body})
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
		m.Language = c.Language
		if err := send(ctx, m, c.To, c.Subject, c.Body); err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) < len(copies) {
		return nil
	}
	return errors.Join(failed...)
}

// mailStyle is how every mail of the cell looks: one quiet sheet in the
// console's ink and paper, in the reader's own light or dark. The mails of
// the sign-in look the same (email.template.html.ftl).
const mailStyle = `body{margin:0;padding:32px 16px;background:#f1f2f5;color:#121317;font:16px/1.5 "Plus Jakarta Sans",system-ui,-apple-system,"Segoe UI",Roboto,Helvetica,Arial,sans-serif}
.s{max-width:464px;margin:0 auto;padding:28px;background:#ffffff;border-radius:20px}
h1{margin:0 0 16px;font-size:26px;line-height:1.2;letter-spacing:-0.025em;font-weight:700}
p{margin:0 0 16px}ul{margin:0 0 16px;padding-left:20px}li{margin:0 0 8px}
.b{display:inline-block;margin:8px 0;padding:12px 22px;border-radius:999px;background:#121317;color:#ffffff;text-decoration:none;font-weight:600}
.t{margin:12px 0 0;padding-top:16px;border-top:1px solid #e3e4e8;color:#5c5e63;font-size:14px;overflow-wrap:anywhere}
.f{max-width:464px;margin:16px auto 0;padding:0 28px;color:#5c5e63;font-size:14px}
@media (prefers-color-scheme:dark){body{background:#0e0f11;color:#f1f2f4}.s{background:#1b1c1f}.b{background:#f1f2f4;color:#121317}.t{border-color:#33343a;color:#a4a5a8}.f{color:#a4a5a8}}`

// letterHTML draws a mail's text (Letter.Text, or any plain text) as a
// page: the subject as its headline, lists as lists, the link it ends with
// as a button. Every word is escaped, and only that last link is one: a text
// someone else wrote stays text.
func letterHTML(lang, subject, text string) string {
	parts := blank.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), -1)
	is := func(part, end string) bool {
		return strings.HasPrefix(part, end) || strings.HasPrefix(part, say.In(lang, end))
	}
	button := len(parts) - 1
	for button > 0 && (is(parts[button], sentBy) || is(parts[button], technicians) || is(parts[button], aboutMail)) {
		button--
	}
	lines := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>\n") }
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"" + cmp.Or(lang, "en") + "\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><meta name=\"color-scheme\" content=\"light dark\">\n<title>" + html.EscapeString(subject) + "</title>\n<style>" +
		mailStyle + "</style></head>\n<body><div class=\"s\">\n<h1>" + html.EscapeString(subject) + "</h1>\n")
	foot := ""
	for i, p := range parts {
		link := pageLink.FindStringSubmatch(p)
		switch {
		case i == 0 && strings.TrimSuffix(p, ".") == subject:
			// The headline says it already.
		case i == button && link != nil:
			b.WriteString("<p><a class=\"b\" href=\"" + html.EscapeString(link[2]) + "\">" + html.EscapeString(link[1]) + "</a></p>\n")
		case i > button && is(p, sentBy):
			foot = "<p class=\"f\">" + lines(p) + "</p>\n"
		case i > button:
			b.WriteString("<p class=\"t\">" + lines(p) + "</p>\n")
		default:
			said, list, ok := strings.Cut("\n"+p, "\n- ")
			if said = strings.TrimPrefix(said, "\n"); said != "" {
				b.WriteString("<p>" + lines(said) + "</p>\n")
			}
			if !ok {
				break
			}
			b.WriteString("<ul>\n")
			for _, item := range strings.Split(list, "\n- ") {
				b.WriteString("<li>" + lines(item) + "</li>\n")
			}
			b.WriteString("</ul>\n")
		}
	}
	return b.String() + "</div>\n" + foot + "</body></html>\n"
}

// Unfit is why a value a person entered does not fit, in the parts of a
// message (E-730): "What is wrong | Why | What to do | raw: technical text".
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
