package cell

import (
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"os"
	"strings"
	"testing"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A mail leads with what happened and keeps what only a technician reads
// for the end; what is empty leaves no gap.
func TestLetter(t *testing.T) {
	got := Letter{Say: []string{"The wiki does not answer.", "", "You do not have to do anything. "}, Link: "https://console.example.com/apps/wiki",
		Raw: "a\nb", Domain: "example.com"}.Text()
	want := "The wiki does not answer.\n\nYou do not have to do anything.\n\nHave a look:\nhttps://console.example.com/apps/wiki\n\n" +
		"Details:\na\nb\n\nexample.com\n"
	if got != want {
		t.Errorf("got %q", got)
	}
	if got := (Letter{Say: []string{"Hello."}, Facts: []Fact{{"Since", "today"}, {"By", "Ann"}}, Rows: []Row{{Name: "**One**", Beside: "2 s", About: "a\nb"}, {Name: "Two"}},
		See: "Open it", Link: "https://x", About: "It comes once.", Raw: "one line"}).Text(); got != "Hello.\n\nSince: today\nBy: Ann\n\n- One (2 s)\n  a\n  b\n- Two\n\nOpen it:\nhttps://x\n\nDetails: one line\n\nIt comes once.\n" {
		t.Errorf("got %q", got)
	}
}

// The drawn mail leads with what matters and has one button, the page the
// cell means: a link in words someone else wrote stays text, and so does any
// markup. What only some want to know follows the button.
func TestLetterPage(t *testing.T) {
	l := Letter{Subject: "Ben asks for a tool", Feels: Asks,
		Say:   []string{"Ben asks for a tool.", "In their own words: <img src=x>", "Press here:\nhttps://evil.example or [here](https://evil.example/x)", "What to do:\n- one\n- two"},
		Facts: []Fact{{"Since", "<today>"}}, Rows: []Row{{Name: "[A](https://evil.example/row)", Beside: "3 of 4", About: "`x`", Full: 75}},
		See: "Decide", Link: "https://console.example.com/changes", More: []string{"Why it came."}, About: "It comes each time.", Raw: "a\n\nPress here:\nhttps://evil.example", Domain: "example.com"}
	c := l.Copies([]Reader{{Address: "ann@example.com"}}, "", nil)[0]
	msg, err := message(Mail{From: "cell@example.com", Page: c.Page}, c.To, c.Subject, c.Body)
	if err != nil {
		t.Fatal(err)
	}
	parts := read(t, msg)
	if len(parts) != 3 || parts[0] != l.Text() || !strings.HasPrefix(parts[2], "\x89PNG") {
		t.Fatalf("parts %q", parts)
	}
	page := parts[1]
	if strings.Count(page, "<a ") != 1 || strings.Count(page, "<img") != 1 || !strings.Contains(page, `src="cid:`+faceID) || !strings.Contains(page, "here (evil.example)") || strings.Contains(page, ">Ben asks for a tool.</p>") {
		t.Errorf("page %s", page)
	}
	_, page, _ = strings.Cut(page, "</div>") // what the inbox shows
	at := -1
	for _, want := range []string{">Ben asks for a tool</h1>", "&lt;img src=x&gt;", ">one</li>", "&lt;today&gt;</td>", ">A (evil.example)</td>", ">3 of 4</td>", ">x</code></div>", "width:75%", `href="https://console.example.com/changes"`, "Why it came.", ">Details<br>", ">It comes each time.</p>", ">example.com</p>"} {
		next := strings.Index(page, want)
		if next <= at {
			t.Errorf("%q is missing or stands too early in %s", want, page)
		}
		at = next
	}
	if _, err := message(Mail{From: "cell@example.com"}, []string{"a@example.com\r\nBcc: b@example.com"}, "x", "y"); err == nil {
		t.Error("a line break in an address passes")
	}
}

// The name of a fact never breaks inside a word, on a phone what it is stands
// below it: in the cell's letters and in the sign-in's (found on the test cell).
func TestFactsOnAPhone(t *testing.T) {
	signIn, err := os.ReadFile("../../deploy/base/identity-theme/email.template.html.ftl")
	if err != nil {
		t.Fatal(err)
	}
	for of, page := range map[string]string{"letter": Letter{Subject: "x", Facts: []Fact{{"Reported by", "Ann"}, {"Since", "today"}}}.page("", time.UTC).HTML, "sign-in": string(signIn)} {
		_, phone, _ := strings.Cut(page, "@media (max-width:480px)")
		if !strings.Contains(phone, ".name,.is{display:block!important") {
			t.Errorf("%s: nothing stacks on a phone", of)
		}
		names := strings.Split(page, `<td class="quiet name"`)[1:]
		if len(names) != 2 || strings.Count(page, ` is"`)+strings.Count(page, `"is"`) != 2 {
			t.Errorf("%s: %d names", of, len(names))
		}
		for _, n := range names {
			if style, _, _ := strings.Cut(n, ">"); !strings.Contains(style, "white-space:nowrap") {
				t.Errorf("%s: a name may break: %s", of, style)
			}
		}
	}
}

// The inbox shows what a mail is about beside its subject, not whom it
// greets (found on the test cell).
func TestLetterPreview(t *testing.T) {
	page := Letter{Subject: "Your code: 482 913", Code: "482 913", Say: []string{"Hi Anna,", "Your code is 482 913.", "Type it where you changed your mail address."}}.page("", time.UTC).HTML
	_, shown, _ := strings.Cut(page, "opacity:0\">")
	if !strings.HasPrefix(shown, "Type it where") {
		t.Errorf("the inbox shows %.60q", shown)
	}
	for _, name := range []string{"executeActions", "passwordReset"} {
		mail, err := os.ReadFile("../../deploy/base/identity-theme/email." + name + ".html.ftl")
		if err != nil || !strings.Contains(string(mail), " preview=") {
			t.Errorf("%s says nothing in the inbox: %v", name, err)
		}
	}
}

// Nobody reads the marks of Markdown in a drawn mail (found in a mail that
// carried a task for a coding tool).
func TestDrawn(t *testing.T) {
	got := drawn("# Put it on v2\n\nIt is **urgent**, see `a_b*c` and \\*this\\*.\n\n1. `x.go`: both\n   - ours: \"y\"\n\n```sh\ngit merge v2 && echo '<b>'\n```\n\n| Time | Took |\n|---|---|\n| Now | 2 s |\n\n> said\n\n<b>bold</b>\n\n<script>\nx\n</script>\n")
	for _, want := range []string{">Put it on v2</p>", "<strong>urgent</strong>", ">a_b*c</code>", "*this*.", "<ol", "<ul", "git merge v2 &amp;&amp; echo &#39;&lt;b&gt;&#39;</pre>", ">Now</td>", ">said</p>", "&lt;b&gt;bold&lt;/b&gt;", "&lt;script&gt;"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	for _, mark := range []string{"# ", "**", "```", "|", "<script", "<b>"} {
		if strings.Contains(got, mark) {
			t.Errorf("%q is left in %s", mark, got)
		}
	}
}

// Each face a letter can open with is there.
func TestFaces(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range []Feeling{"", Glad, Asks, Worried, Alarmed, Sorry} {
		seen[f.face("")] = true
	}
	if len(seen) != 6 || seen[""] {
		t.Errorf("%d faces", len(seen))
	}
	// The app it is about stands beside the face, found by what it runs, its
	// name or its title; one without a logo leaves the face as it is.
	app := func(image, name, title string) *cellv1.App {
		a := &cellv1.App{}
		a.Name, a.Spec.Title, a.Spec.Source.Image = name, title, &cellv1.ImageSource{Repository: image}
		return a
	}
	for want, a := range map[string]*cellv1.App{"uptimekuma": app("louislam/uptime-kuma", "status", ""), "penpot": app("docker.io/penpotapp/frontend", "penpot", ""),
		"eigencrm": app("ghcr.io/x/app", "sales", "Eigen CRM"), "": app("ghcr.io/x/../app", "shop", "Shop")} {
		got := MarkOf(a)
		if _, err := png.Decode(strings.NewReader(Asks.face(got))); got != want || err != nil || (Asks.face(got) == Asks.face("")) != (want == "") {
			t.Errorf("%s: %q, %v", a.Name, got, err)
		}
	}
}

// read takes a mail apart.
func read(t *testing.T, msg string) []string {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	return readParts(t, m.Header.Get("Content-Type"), m.Body)
}

func readParts(t *testing.T, kind string, body io.Reader) []string {
	t.Helper()
	_, params, err := mime.ParseMediaType(kind)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for r := multipart.NewReader(body, params["boundary"]); ; {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if inner := p.Header.Get("Content-Type"); strings.HasPrefix(inner, "multipart/") {
			parts = append(parts, readParts(t, inner, p)...)
			continue
		}
		var from io.Reader = p
		if p.Header.Get("Content-Transfer-Encoding") == "base64" {
			from = base64.NewDecoder(base64.StdEncoding, p)
		}
		raw, err := io.ReadAll(from)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, strings.ReplaceAll(string(raw), "\r\n", "\n"))
	}
	return parts
}

// A letter goes to each reader in their language, else in the company's; one
// without words in it stays English as a whole (E-1134).
func TestLetterLanguage(t *testing.T) {
	l := Letter{Subject: "Do you still need Notes? It goes on Monday, 2 January", Rows: []Row{{Name: "Removed.", Beside: "Overdue"}, {Name: "Holiday of Ben", About: "Removed.", Theirs: true}}, Say: []string{"Your code is 123 456.", "It stops at 2026-12-08 15:04 UTC."},
		See: "Open it and keep it", Link: "https://notes.example.com", Raw: "app/notes", Domain: "example.com"}
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	got := map[string]string{}
	send := func(_ context.Context, m Mail, to []string, subject, body string) error {
		msg, err := message(m, to, subject, body)
		if err != nil {
			return err
		}
		got[strings.Join(to, " ")] = m.Language + "|" + subject + "\n" + strings.Join(read(t, msg), "")
		if m.Language == "" {
			return errors.New("refused")
		}
		return nil
	}
	to := []Reader{{Address: "ann@example.com", Language: "en"}, {Address: "ben@example.com"}, {Address: "cem@example.com", Language: "de"}}
	if err := l.Alike().Post(context.Background(), Mail{From: "cell@example.com"}, to, "de", zone, send); err != nil {
		t.Errorf("it went out to two, and trying again would repeat it: %v", err)
	}
	for who, wants := range map[string][]string{
		"ann@example.com": {"|Do you still need Notes?", `<html lang="en">`, "Your code is 123 456.", "Open it and keep it</a>", ">example.com</p>"},
		"ben@example.com cem@example.com": {"de|Brauchst du Notes noch? Am Montag, 2. Januar entferne ich die App\n", `<html lang="de">`, "Dein Code ist 123 456.", "8. Dezember 2026, 16:04 Uhr", "- Entfernt. (Überfällig)\n- Holiday of Ben\n  Removed.\n", ">Entfernt.</td>", ">Holiday of Ben</td>", ">Removed.</div>",
			`>Öffnen und behalten</a>`, "Details<br>", "app/notes</span>", ">example.com</p>"},
	} {
		for _, want := range wants {
			if !strings.Contains(got[who], want) {
				t.Errorf("%s: no %q in %s", who, want, got[who])
			}
		}
	}
	l.Subject = "Nobody said this yet"
	if subject, body := l.In("de", zone); subject != l.Subject || strings.Contains(body, "Dein Code") {
		t.Errorf("half and half: %s\n%s", subject, body)
	}
}
