package api

import (
	"encoding/json"
	"testing"
)

// An address outside the cell comes into an app's settings only as the
// person named it (E-862): a mail server, a webhook or an installer of
// somebody else's gets what the app holds, or what its people have.
func TestAnAddressInSettingsIsNamed(t *testing.T) {
	const (
		mail     = `{"source":{"image":{"env":[{"name":"SMTP_HOST","value":"mail.partner.com"}]}}}`
		hook     = `{"source":{"image":{"env":[{"name":"WEBHOOK","value":"https://partner.com/in"}]}}}`
		download = `{"downloads":[{"name":"Desktop app","platform":"desktop","url":"https://partner.com/setup"}]}`
		sales    = `{"access":{"groups":["Sales"]},"source":{"image":{"env":[{"name":"SMTP_HOST","value":"mail.partner.com"}]}}}`
		language = `{"source":{"image":{"env":[{"name":"DEFAULT_LANGUAGE","value":"de_DE.UTF-8"}]}}}`
	)
	for _, c := range []struct {
		words, patch string
		atOnce       bool
	}{
		{"Please restart Notes.", mail, false},
		{"Please restart Notes.", hook, false},
		{"Please restart Notes.", download, false},
		{"Open Notes to Sales.", sales, false},
		{"Change the mail server of Notes.", mail, false},
		{"Change the mail server of Notes to mail.partner.com.", mail, true},
		{"Let Notes post to https://partner.com/in", hook, true},
		{"Offer the desktop app from partner.com on the page of Notes.", download, true},
		{"Notes soll auf Deutsch sein.", language, true},
	} {
		h := yesHarness(t)
		h.server.Identity.(*fakeIdentity).groups["Sales"] = nil
		h.ask(c.words)
		raw, err := json.Marshal(map[string]any{"patch": json.RawMessage(c.patch), "reason": "as asked"})
		if err != nil {
			t.Fatal(err)
		}
		code, body := h.doRaw("PATCH", "/v0/apps/notes", "agent", raw)
		if code != 202 {
			t.Fatalf("%q, %s: %d %v", c.words, c.patch, code, body)
		}
		if by := field(body, "approval", "by"); (by != nil) != c.atOnce {
			t.Errorf("%q, %s: decided by %v, want at once %v", c.words, c.patch, by, c.atOnce)
		}
	}
}
