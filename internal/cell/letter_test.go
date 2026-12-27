package cell

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// A mail leads with what happened and keeps what only a technician reads
// for the end; what is empty leaves no gap.
func TestLetter(t *testing.T) {
	got := Letter{Say: []string{"The wiki does not answer.", "", "You do not have to do anything. "}, Link: "https://console.example.com/apps/wiki",
		Raw: "a\nb", Domain: "example.com"}.Text()
	want := "The wiki does not answer.\n\nYou do not have to do anything.\n\nHave a look:\nhttps://console.example.com/apps/wiki\n\n" +
		"For technicians:\na\nb\n\nSent by your cell example.com\n"
	if got != want {
		t.Errorf("got %q", got)
	}
	if got := (Letter{Say: []string{"Hello."}, See: "Open it", Link: "https://x", About: "It comes once.", Raw: "one line"}).Text(); got != "Hello.\n\nOpen it:\nhttps://x\n\nAbout this mail: It comes once.\n\nFor technicians: one line\n" {
		t.Errorf("got %q", got)
	}
}

// The drawn mail has one button, the page the cell means: a link in words
// someone else wrote stays text, and so does any markup.
func TestLetterHTML(t *testing.T) {
	text := Letter{Say: []string{"Ben asks for a tool.", "In their own words: <img src=x>", "Press here:\nhttps://evil.example", "What to do:\n\n- one\n- two", "And then:\n- three"},
		See: "Decide", Link: "https://console.example.com/changes", About: "It comes each time.", Raw: "a\n\nPress here:\nhttps://evil.example", Domain: "example.com"}.Text()
	msg, err := message("", "cell@example.com", []string{"ann@example.com"}, "Ben asks for a tool", text)
	if err != nil {
		t.Fatal(err)
	}
	parts := read(t, msg)
	if len(parts) != 2 || parts[0] != text {
		t.Fatalf("parts %q", parts)
	}
	page := parts[1]
	if strings.Count(page, "<a ") != 1 || !strings.Contains(page, `href="https://console.example.com/changes">Decide</a>`) || !strings.Contains(page, `<p class="t">About this mail: It comes each time.</p>`) || strings.Contains(page, "<img") ||
		!strings.Contains(page, "<li>one</li>\n<li>two</li>") || !strings.Contains(page, "<p>And then:</p>\n<ul>\n<li>three</li>") || strings.Contains(page, "<p>Ben asks for a tool.</p>") {
		t.Errorf("page %s", page)
	}
	if _, err := message("", "cell@example.com", []string{"a@example.com\r\nBcc: b@example.com"}, "x", "y"); err == nil {
		t.Error("a line break in an address passes")
	}
}

// read takes a mail apart.
func read(t *testing.T, msg string) []string {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for r := multipart.NewReader(m.Body, params["boundary"]); ; {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(p)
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
	l := Letter{Subject: "Do you still need Notes? It goes on Monday, 2 January", Say: []string{"Your code is 123 456.", "It stops at 2026-12-08 15:04 UTC."},
		See: "Open it and keep it", Link: "https://notes.example.com", Raw: "app/notes", Domain: "example.com"}
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	got := map[string]string{}
	send := func(_ context.Context, m Mail, to []string, subject, body string) error {
		msg, err := message(m.Language, "cell@example.com", to, subject, body)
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
	if err := l.Alike().Post(context.Background(), Mail{}, to, "de", zone, send); err != nil {
		t.Errorf("it went out to two, and trying again would repeat it: %v", err)
	}
	for who, wants := range map[string][]string{
		"ann@example.com": {"|Do you still need Notes?", `<html lang="en">`, "Your code is 123 456.", "Open it and keep it</a>", "Sent by your cell example.com</p>"},
		"ben@example.com cem@example.com": {"de|Brauchst du Notes noch? Am Montag, 2. Januar entferne ich die App\n", `<html lang="de">`, "Dein Code ist 123 456.", "8. Dezember 2026, 16:04 Uhr",
			`>Öffnen und behalten</a>`, `<p class="t">Für die Technik: app/notes</p>`, `<p class="f">Gesendet von deiner Plattform example.com</p>`},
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
