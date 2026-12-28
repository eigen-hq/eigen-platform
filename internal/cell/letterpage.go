package cell

import (
	"bytes"
	"cmp"
	"embed"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"math"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// Feeling is the face of the agent a letter opens with: how things stand,
// before a word is read. "" is its everyday one.
type Feeling string

const (
	// Glad: something worked out, or is ready.
	Glad Feeling = "happy"
	// Asks: it needs a decision or an answer.
	Asks Feeling = "ask"
	// Worried: something is wrong.
	Worried Feeling = "worry"
	// Alarmed: something is wrong and cannot wait.
	Alarmed Feeling = "urgent"
	// Sorry: a mistake of the platform's own.
	Sorry Feeling = "sorry"
)

// faces are the agent's (@cell/ui, Mascot) in its light, as wide as a mail
// in twice the pixels, and marks the logos of @cell/ui on their tiles. The
// light says how things stand: cool when all is well, amber and red only when
// something is wrong. It fades into nothing, so it fits a light and a dark
// sheet. The picture travels with its mail: nothing is fetched when one is
// opened.
//
//go:embed faces/*.png
var faces embed.FS

//go:embed marks/*.png
var marks embed.FS

// Names an app's chart or image goes by where its mark is filed otherwise.
var markNames = map[string]string{"paperless": "paperlessngx", "cal": "caldotcom", "calcom": "caldotcom", "plausible": "plausibleanalytics", "rocketchat": "rocketdotchat",
	"wikijs": "wikidotjs", "mistral": "mistralai", "gemini": "googlegemini", "collabora": "collaboraonline", "actual": "actualbudget", "synapse": "matrix", "eigenoffice": "office"}

// Product names the software an app runs, as its chart or image does.
func Product(a *cellv1.App) string {
	if h := a.Spec.Source.Helm; h != nil && h.Chart != "" {
		return h.Chart
	}
	if i := a.Spec.Source.Image; i != nil {
		name, _, _ := strings.Cut(path.Base(i.Repository), ":")
		return name
	}
	return ""
}

// MarkOf names the logo of an app, "" for one without.
func MarkOf(a *cellv1.App) string {
	for _, name := range []string{Product(a), a.Name, a.Spec.Title} {
		name = strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, strings.ToLower(name))
		name = cmp.Or(markNames[name], name)
		if f, err := marks.Open("marks/" + name + ".png"); name != "" && err == nil {
			_ = f.Close()
			return name
		}
	}
	return ""
}

// face is the picture a letter opens with: the agent, and at its side the
// app it writes about.
func (f Feeling) face(app string) string {
	b, err := faces.ReadFile("faces/" + cmp.Or(string(f), "neutral") + ".png")
	if err != nil {
		b, _ = faces.ReadFile("faces/neutral.png")
	}
	tile, err := marks.ReadFile("marks/" + app + ".png")
	if app == "" || err != nil {
		return string(b)
	}
	face, err := png.Decode(bytes.NewReader(b))
	mark, merr := png.Decode(bytes.NewReader(tile))
	if err != nil || merr != nil {
		return string(b)
	}
	// Where the tile sits, with a gap of nothing around it.
	at, gap, round := mark.Bounds().Add(image.Pt(196, 176)), 7, 24.0
	all := image.NewNRGBA(face.Bounds())
	draw.Draw(all, all.Bounds(), face, image.Point{}, draw.Src)
	hole := at.Inset(-gap)
	for y := hole.Min.Y; y < hole.Max.Y; y++ {
		for x := hole.Min.X; x < hole.Max.X; x++ {
			// How far outside the rounded corner the pixel is.
			dx := max(float64(hole.Min.X)+round-float64(x)-.5, float64(x)+.5-float64(hole.Max.X)+round, 0)
			dy := max(float64(hole.Min.Y)+round-float64(y)-.5, float64(y)+.5-float64(hole.Max.Y)+round, 0)
			c := all.NRGBAAt(x, y)
			c.A = uint8(float64(c.A) * min(max(math.Hypot(dx, dy)-round+.5, 0), 1))
			all.SetNRGBA(x, y, c)
		}
	}
	draw.Draw(all, at, mark, mark.Bounds().Min, draw.Over)
	var out bytes.Buffer
	if err := png.Encode(&out, all); err != nil {
		return string(b)
	}
	return out.String()
}

// faceID names the picture inside the mail.
const faceID = "face@cell"

// Page is a letter drawn for mail programs that show one, with the face it
// opens with.
type Page struct {
	HTML string
	Face string
}

// Every style stands on its element: some mail programs drop the style of a
// page, and then only the reader's dark is lost. The classes are for that.
// The mails of the sign-in look the same (email.template.html.ftl).
const (
	mailFont  = `'Plus Jakarta Sans',system-ui,-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif`
	mailMono  = `ui-monospace,SFMono-Regular,Menlo,Consolas,monospace`
	mailQuiet = `color:#5c5e63`
	mailDark  = `@media (prefers-color-scheme:dark){.paper{background:#0e0f11!important;color:#f1f2f4!important}.sheet{background-color:#1b1c1f!important}.ink{color:#f1f2f4!important}.say{color:#d0d1d5!important}.quiet{color:#a4a5a8!important}.line{border-color:#33343a!important}.box,.bar{background:#26272b!important}.go{background:#f1f2f4!important;color:#121317!important}}
@media (max-width:480px){.pad{padding-left:22px!important;padding-right:22px!important}.go{display:block!important;text-align:center!important}.gow{width:100%!important}.long{display:block!important;padding:2px 0 0!important;text-align:left!important}.name,.is{display:block!important;width:auto!important}.name{padding-bottom:0!important}.is{padding-top:0!important;padding-left:18px!important}}`
)

// page draws the letter as somebody reads it: who writes and how it stands,
// what happened, what to do as one button, and below it what only some want
// to know. Every word is escaped and the button is the only link, so what
// somebody else wrote leads nowhere.
func (l Letter) page(lang string, zone *time.Location) Page {
	raw := func(s string) string { return inwords.LocalTimes(s, zone) }
	in := raw
	if lang != "" {
		raw = func(s string) string { return say.Times(lang, s, zone) }
		in = func(s string) string { return raw(say.In(lang, s)) }
	}
	esc := html.EscapeString
	subject := in(l.Subject)
	head := subject
	if l.Code != "" {
		head = strings.TrimSuffix(head, ": "+l.Code)
	}

	var said []string
	first := "" // the first sentence that is no greeting
	for i, s := range l.Say {
		// The headline says it already, or the code itself does.
		if s = strings.TrimSpace(s); s != "" && (i > 0 || strings.TrimSuffix(s, ".") != l.Subject) && (l.Code == "" || !strings.Contains(s, l.Code)) {
			said = append(said, in(s))
			if first == "" && !strings.HasSuffix(s, ",") {
				first = in(s)
			}
		}
	}
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("<!doctype html>\n<html lang=\"%s\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width\"><meta name=\"color-scheme\" content=\"light dark\"><meta name=\"supported-color-schemes\" content=\"light dark\">\n<title>%s</title>\n<style>%s</style></head>\n", cmp.Or(lang, "en"), esc(subject), mailDark)
	w("<body class=\"paper\" style=\"margin:0;padding:0;background:#f1f2f5;color:#121317;font:16px/1.55 %s\">\n", mailFont)
	if first != "" {
		// What the inbox shows beside the subject, and then nothing more of it.
		w("<div style=\"display:none;max-height:0;overflow:hidden;opacity:0\">%s%s</div>\n", esc(preview(first)), strings.Repeat("&#847;&zwnj;&nbsp;", 60))
	}
	w("<table role=\"presentation\" class=\"paper\" width=\"100%%\" cellpadding=\"0\" cellspacing=\"0\" style=\"background:#f1f2f5\"><tr><td align=\"center\" style=\"padding:32px 12px\">\n")
	w("<table role=\"presentation\" class=\"sheet\" width=\"100%%\" cellpadding=\"0\" cellspacing=\"0\" style=\"max-width:560px;background-color:#ffffff;border-radius:20px;overflow:hidden;text-align:left\">\n")
	w("<tr><td><img src=\"cid:%s\" width=\"560\" alt=\"\" style=\"display:block;width:100%%;height:auto;border:0\"></td></tr>\n", faceID)
	w("<tr><td class=\"pad\" style=\"padding:8px 36px 34px;overflow-wrap:anywhere\">\n<h1 class=\"ink\" style=\"margin:0 0 12px;color:#121317;font-size:28px;line-height:1.18;letter-spacing:-0.025em;font-weight:700\">%s</h1>\n", esc(head))
	if l.Code != "" {
		w("<p class=\"box ink\" style=\"margin:4px 0 20px;padding:20px 18px;background:#f4f5f7;border-radius:14px;color:#121317;font:600 32px/1.2 %s;letter-spacing:0.06em;text-align:center\">%s</p>\n", mailMono, esc(l.Code))
	}
	b.WriteString("<div class=\"say\" style=\"color:#3b3d43\">\n")
	for _, s := range said {
		b.WriteString(drawn(s))
	}
	b.WriteString("</div>\n")
	// A name never breaks: on a phone what it is stands below it.
	for i, f := range l.Facts {
		if i == 0 {
			b.WriteString("<table role=\"presentation\" class=\"box\" width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" style=\"margin:18px 0 0;background:#f4f5f7;border-radius:14px;font-size:15px\">\n")
		}
		above, below := 5, 5
		if i == 0 {
			above = 14
		}
		if i == len(l.Facts)-1 {
			below = 14
		}
		w("<tr><td class=\"quiet name\" width=\"30%%\" style=\"padding:%dpx 12px %dpx 18px;%s;vertical-align:top;white-space:nowrap\">%s</td><td class=\"ink is\" style=\"padding:%dpx 18px %dpx 0;color:#121317;font-weight:600;vertical-align:top\">%s</td></tr>\n", above, below, mailQuiet, esc(in(f.Name)), above, below, esc(in(f.Is)))
	}
	if len(l.Facts) > 0 {
		b.WriteString("</table>\n")
	}
	if len(l.Rows) > 0 {
		b.WriteString("<table role=\"presentation\" width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" style=\"margin:10px 0 0;border-collapse:collapse\">\n")
		for i, r := range l.Rows {
			line := "border-top:1px solid #e3e4e8;"
			if i == 0 {
				line = ""
			}
			name, about := r.in(lang)
			beside, long := in(r.Beside), ""
			if len(beside) > 20 { // on a phone no room beside the name
				long = " long"
			}
			w("<tr><td class=\"line\" style=\"%spadding:13px 0\"><table role=\"presentation\" width=\"100%%\" cellpadding=\"0\" cellspacing=\"0\"><tr><td class=\"ink%s\" style=\"color:#121317;font-weight:600;line-height:1.4\">%s</td>", line, long, inline(raw(name)))
			if beside != "" {
				w("<td class=\"quiet%s\" align=\"right\" style=\"padding:0 0 0 16px;%s;font-size:14px;line-height:1.6;vertical-align:top;white-space:nowrap\">%s</td>", long, mailQuiet, esc(beside))
			}
			b.WriteString("</tr></table>")
			if about != "" {
				w("<div class=\"quiet\" style=\"margin:3px 0 0;%s;font-size:15px;line-height:1.5\">%s</div>", mailQuiet, inline(raw(about)))
			}
			if r.Full > 0 {
				used, color := min(r.Full, 100), "#d68a14"
				if r.Full >= 100 {
					color = "#e24b4f"
				}
				w("<div class=\"bar\" style=\"margin:9px 0 2px;height:6px;border-radius:3px;background:#eceef1;overflow:hidden\"><div style=\"width:%d%%;height:6px;border-radius:3px;background:%s;font-size:0;line-height:0\">&nbsp;</div></div>", used, color)
			}
			b.WriteString("</td></tr>\n")
		}
		b.WriteString("</table>\n")
	}
	if l.Link != "" {
		w("<table role=\"presentation\" class=\"gow\" cellpadding=\"0\" cellspacing=\"0\" style=\"margin:24px 0 4px\"><tr><td class=\"go\" bgcolor=\"#121317\" style=\"background:#121317;border-radius:999px;mso-padding-alt:13px 26px\"><a class=\"go\" href=\"%s\" style=\"display:inline-block;padding:13px 26px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;line-height:1.3;text-decoration:none\">%s</a></td></tr></table>\n",
			esc(l.Link), esc(in(cmp.Or(l.See, "Have a look"))))
	}
	lined := false
	for _, s := range l.More {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		if !lined {
			w("<div class=\"quiet line\" style=\"margin:28px 0 0;padding:20px 0 0;border-top:1px solid #e3e4e8;%s;font-size:15px\">\n", mailQuiet)
			lined = true
		}
		b.WriteString(drawn(in(s)))
	}
	if lined {
		b.WriteString("</div>\n")
	}
	if s := blank.ReplaceAllString(strings.TrimSpace(l.Raw), "\n"); s != "" {
		w("<div class=\"box quiet\" style=\"margin:22px 0 0;padding:12px 18px;background:#f4f5f7;border-radius:14px;%s;font-size:13px\">%s<br>\n<span style=\"font-family:%s;font-size:12px\">%s</span></div>\n", mailQuiet,
			esc(strings.TrimSuffix(in(details), ":")), mailMono, strings.ReplaceAll(esc(raw(s)), "\n", "<br>\n"))
	}
	b.WriteString("</td></tr></table>\n")
	for _, s := range []string{in(l.About), l.Domain} {
		if s != "" {
			w("<p class=\"quiet\" style=\"max-width:488px;margin:16px 0 0;%s;font-size:13px\">%s</p>\n", mailQuiet, esc(s))
		}
	}
	b.WriteString("</td></tr></table>\n</body></html>\n")
	return Page{HTML: b.String(), Face: l.Feels.face(l.App)}
}

// preview is the start of a text for the inbox, on one line.
func preview(s string) string {
	r := []rune(strings.Join(strings.Fields(strings.NewReplacer("**", "", "`", "").Replace(s)), " "))
	if len(r) > 140 {
		return string(r[:140]) + "…"
	}
	return string(r)
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough)).Parser()

// drawn is a text as HTML, with what Markdown marks in it: agents write it,
// and so do people. It gives no link, no picture and no markup of its own a
// way in: they stay the text they are.
func drawn(s string) string {
	src := []byte(strings.ReplaceAll(s, "\r\n", "\n"))
	d := drawing{src: src}
	d.all(markdown.Parse(text.NewReader(src)))
	return d.String()
}

// inline is drawn for one that is no paragraph of its own.
func inline(s string) string {
	s = strings.TrimSpace(drawn(s))
	if in, ok := strings.CutPrefix(s, "<p style=\"margin:0 0 14px\">"); ok && strings.Count(s, "<p ") == 1 && strings.HasSuffix(in, "</p>") {
		return strings.TrimSuffix(in, "</p>")
	}
	return s
}

type drawing struct {
	strings.Builder
	src []byte
}

func (d *drawing) all(n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		d.one(c)
	}
}

// in draws what is inside n between two tags.
func (d *drawing) in(open string, n ast.Node, end string) {
	d.WriteString(open)
	d.all(n)
	d.WriteString(end)
}

func (d *drawing) text(b []byte) { d.WriteString(html.EscapeString(string(b))) }

func (d *drawing) lines(n ast.Node) string {
	var b bytes.Buffer
	for i := range n.Lines().Len() {
		at := n.Lines().At(i)
		b.Write(at.Value(d.src))
	}
	return strings.TrimRight(b.String(), "\n")
}

func (d *drawing) one(n ast.Node) {
	switch n := n.(type) {
	case *ast.Paragraph:
		d.in("<p style=\"margin:0 0 14px\">", n, "</p>\n")
	case *ast.Heading:
		size := "1.06em"
		if n.Level == 1 {
			size = "1.2em"
		}
		above := "20px"
		if n.PreviousSibling() == nil {
			above = "0"
		}
		d.in("<p style=\"margin:"+above+" 0 8px;font-size:"+size+";line-height:1.35;font-weight:700\">", n, "</p>\n")
	case *ast.List:
		tag, start := "ul", ""
		if n.IsOrdered() {
			tag = "ol"
			if n.Start != 1 {
				start = fmt.Sprintf(" start=\"%d\"", n.Start)
			}
		}
		margin := "0 0 14px"
		if _, inner := n.Parent().(*ast.ListItem); inner {
			margin = "6px 0 0"
		}
		d.in("<"+tag+start+" style=\"margin:"+margin+";padding:0 0 0 22px\">\n", n, "</"+tag+">\n")
	case *ast.ListItem:
		d.in("<li style=\"margin:0 0 7px\">", n, "</li>\n")
	case *ast.FencedCodeBlock, *ast.CodeBlock:
		d.WriteString("<pre class=\"line\" style=\"margin:0 0 14px;padding:12px 14px;border:1px solid #e3e4e8;border-radius:10px;font:13px/1.55 " + mailMono + ";white-space:pre-wrap;overflow-wrap:anywhere\">" + html.EscapeString(d.lines(n)) + "</pre>\n")
	case *ast.HTMLBlock:
		s := d.lines(n)
		if n.HasClosure() {
			s += "\n" + string(n.ClosureLine.Value(d.src))
		}
		d.WriteString("<p style=\"margin:0 0 14px\">" + html.EscapeString(strings.TrimSpace(s)) + "</p>\n")
	case *ast.Blockquote:
		d.in("<div class=\"line\" style=\"margin:0 0 14px;padding:2px 0 0 14px;border-left:3px solid #e3e4e8\">", n, "</div>\n")
	case *ast.ThematicBreak:
		d.WriteString("<div class=\"line\" style=\"margin:18px 0;border-top:1px solid #e3e4e8\"></div>\n")
	case *extast.Table:
		d.in("<table class=\"ink\" cellpadding=\"0\" cellspacing=\"0\" style=\"margin:0 0 14px;border-collapse:collapse;font-size:0.94em\">\n", n, "</table>\n")
	case *extast.TableHeader:
		d.in("<tr style=\"font-weight:600\">", n, "</tr>\n")
	case *extast.TableRow:
		d.in("<tr>", n, "</tr>\n")
	case *extast.TableCell:
		d.in("<td class=\"line\" style=\"padding:7px 20px 7px 0;border-bottom:1px solid #e3e4e8;vertical-align:top\">", n, "</td>")
	case *ast.Text:
		b := n.Value(d.src)
		if _, code := n.Parent().(*ast.CodeSpan); !code {
			b = util.UnescapePunctuations(b)
		}
		d.text(b)
		if n.SoftLineBreak() || n.HardLineBreak() {
			d.WriteString("<br>\n")
		}
	case *ast.String:
		d.text(n.Value)
	case *ast.CodeSpan:
		d.in("<code class=\"box\" style=\"padding:1px 5px;background:#eceef1;border-radius:5px;font:0.9em "+mailMono+"\">", n, "</code>")
	case *ast.Emphasis:
		tag := "em"
		if n.Level > 1 {
			tag = "strong"
		}
		d.in("<"+tag+">", n, "</"+tag+">")
	case *extast.Strikethrough:
		d.in("<s>", n, "</s>")
	case *ast.Link:
		d.all(n)
		d.WriteString(where(string(n.Destination)))
	case *ast.Image:
		d.all(n)
		d.WriteString(where(string(n.Destination)))
	case *ast.AutoLink:
		d.text(n.URL(d.src))
	case *ast.RawHTML:
		for i := range n.Segments.Len() {
			at := n.Segments.At(i)
			d.text(at.Value(d.src))
		}
	default: // a text without a paragraph around it, as in a short list
		d.all(n)
	}
}

// where says which site a link in somebody's text leads to, as text.
func where(to string) string {
	if u, err := url.Parse(to); err == nil && u.Host != "" {
		return " (" + html.EscapeString(u.Host) + ")"
	}
	return ""
}
