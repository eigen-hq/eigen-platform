package cell

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

const (
	technicians = "For technicians:"
	sentBy      = "Sent by your cell "
)

var (
	blank = regexp.MustCompile(`\n\s*\n`)
	// pageLink is the paragraph Letter ends with: what to see, and where.
	pageLink = regexp.MustCompile(`^([^\n]{1,120}):\n(https://[^\s"'<>]+)$`)
)

// Letter is a mail or a channel's warning as a person reads it (E-730):
// first what happened, then why it matters and what the platform does about
// it, then what they do, and one page to open. What only a technician reads
// comes last, under its own name.
type Letter struct {
	// Say are the paragraphs in the order a person needs them. Empty ones
	// are left out.
	Say []string
	// See names what the page at Link shows ("See how it is going").
	See, Link string
	// Raw is the technical detail: what the platform saw, names, codes.
	Raw string
	// Domain is the cell it comes from: some people look after several.
	Domain string
}

// Text is the letter's body.
func (l Letter) Text() string {
	var parts []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	for _, s := range l.Say {
		add(s)
	}
	if l.Link != "" {
		see := l.See
		if see == "" {
			see = "Have a look"
		}
		add(see + ":\n" + l.Link)
	}
	// Without blank lines, so nothing in it reads as a paragraph of ours.
	if raw := blank.ReplaceAllString(strings.TrimSpace(l.Raw), "\n"); raw != "" {
		sep := " "
		if strings.Contains(raw, "\n") {
			sep = "\n"
		}
		add(technicians + sep + raw)
	}
	if l.Domain != "" {
		add(sentBy + l.Domain)
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// mailStyle is how every mail of the cell looks: one quiet sheet in the
// console's ink and paper, in the reader's own light or dark.
const mailStyle = `body{margin:0;padding:32px 16px;background:#f3f2ef;color:#0e0f12;font:16px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif}
.s{max-width:560px;margin:0 auto;padding:36px 36px 28px;background:#ffffff;border-radius:16px}
h1{margin:0 0 20px;font-size:24px;line-height:1.25;letter-spacing:-0.02em;font-weight:600}
p{margin:0 0 16px}ul{margin:0 0 16px;padding-left:20px}li{margin:0 0 8px}
.b{display:inline-block;margin:8px 0 12px;padding:12px 20px;border-radius:10px;background:#0e0f12;color:#ffffff;text-decoration:none;font-weight:600}
.t{margin:20px 0 0;padding-top:16px;border-top:1px solid #e4e2dc;color:#66656a;font-size:13px;overflow-wrap:anywhere}
.f{max-width:560px;margin:16px auto 0;padding:0 36px;color:#66656a;font-size:13px}
@media (prefers-color-scheme:dark){body{background:#0e0f12;color:#f3f2ef}.s{background:#1a1b20}.b{background:#f3f2ef;color:#0e0f12}.t{border-color:#303137;color:#a3a2a8}.f{color:#a3a2a8}}
@media (max-width:480px){.s{padding:28px 22px 22px}.f{padding:0 22px}}`

// letterHTML draws a mail's text (Letter.Text, or any plain text) as a
// page: the subject as its headline, lists as lists, the link it ends with
// as a button. Every word is escaped, and only that last link is one: a text
// someone else wrote stays text.
func letterHTML(subject, text string) string {
	parts := blank.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), -1)
	button := len(parts) - 1
	for button > 0 && (strings.HasPrefix(parts[button], sentBy) || strings.HasPrefix(parts[button], technicians)) {
		button--
	}
	lines := func(s string) string { return strings.ReplaceAll(html.EscapeString(s), "\n", "<br>\n") }
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><meta name=\"color-scheme\" content=\"light dark\">\n<style>" +
		mailStyle + "</style></head>\n<body><div class=\"s\">\n<h1>" + html.EscapeString(subject) + "</h1>\n")
	foot := ""
	for i, p := range parts {
		link := pageLink.FindStringSubmatch(p)
		switch {
		case i == 0 && strings.TrimSuffix(p, ".") == subject:
			// The headline says it already.
		case i == button && link != nil:
			b.WriteString("<p><a class=\"b\" href=\"" + html.EscapeString(link[2]) + "\">" + html.EscapeString(link[1]) + "</a></p>\n")
		case i > button && strings.HasPrefix(p, sentBy):
			foot = "<p class=\"f\">" + lines(p) + "</p>\n"
		case i > button:
			b.WriteString("<p class=\"t\">" + lines(p) + "</p>\n")
		case strings.HasPrefix(p, "- "):
			b.WriteString("<ul>\n")
			for _, item := range strings.Split(strings.TrimPrefix(p, "- "), "\n- ") {
				b.WriteString("<li>" + lines(item) + "</li>\n")
			}
			b.WriteString("</ul>\n")
		default:
			b.WriteString("<p>" + lines(p) + "</p>\n")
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
