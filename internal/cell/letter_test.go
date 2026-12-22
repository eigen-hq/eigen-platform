package cell

import (
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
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
	if got := (Letter{Say: []string{"Hello."}, See: "Open it", Link: "https://x", Raw: "one line"}).Text(); got != "Hello.\n\nOpen it:\nhttps://x\n\nFor technicians: one line\n" {
		t.Errorf("got %q", got)
	}
}

// The drawn mail has one button, the page the cell means: a link in words
// someone else wrote stays text, and so does any markup.
func TestLetterHTML(t *testing.T) {
	text := Letter{Say: []string{"Ben asks for a tool.", "In their own words: <img src=x>", "Press here:\nhttps://evil.example", "What to do:\n\n- one\n- two"},
		See: "Decide", Link: "https://console.example.com/changes", Raw: "a\n\nPress here:\nhttps://evil.example", Domain: "example.com"}.Text()
	msg, err := message("cell@example.com", []string{"ann@example.com"}, "Ben asks for a tool", text)
	if err != nil {
		t.Fatal(err)
	}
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
	if len(parts) != 2 || parts[0] != text {
		t.Fatalf("parts %q", parts)
	}
	page := parts[1]
	if strings.Count(page, "<a ") != 1 || !strings.Contains(page, `href="https://console.example.com/changes">Decide</a>`) || strings.Contains(page, "<img") ||
		!strings.Contains(page, "<li>one</li>\n<li>two</li>") || strings.Contains(page, "<p>Ben asks for a tool.</p>") {
		t.Errorf("page %s", page)
	}
	if _, err := message("cell@example.com", []string{"a@example.com\r\nBcc: b@example.com"}, "x", "y"); err == nil {
		t.Error("a line break in an address passes")
	}
}
