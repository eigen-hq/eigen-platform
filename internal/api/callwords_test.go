package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// A call of the platform is told to the person who decides on it in a line of
// their language, without a word of the contract's, and every value of it
// that the line does not name stands below (E-1283).
func TestCallWords(t *testing.T) {
	h := deedsHarness(t)
	ctx := context.Background()
	raw := func(body string) map[string]json.RawMessage {
		out := map[string]json.RawMessage{}
		if body != "" {
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	for _, c := range []struct {
		op     string
		path   strs
		body   string
		en, de string
	}{
		{"restartApp", strs{"name": "crm"}, `{"reason":"It hangs."}`, "Restart CRM (Reason: It hangs.)", "CRM neu starten"},
		{"setAppBandwidth", strs{"name": "crm"}, `{"mbit":5}`, "Limit what CRM sends out (Megabits a second: 5)", "Die Bandbreite von CRM begrenzen"},
		{"createMyRequest", nil, `{"kind":"app","product":"Documenso","what":"Sign contracts","for":"me"}`, "Ask the admins for Documenso (What for: Sign contracts)", "Die Admins um Documenso bitten"},
		{"createMyRequest", nil, `{"kind":"access","app":"wiki"}`, "Ask the admins to let you open Wiki", "Die Admins bitten, dass du Wiki öffnen darfst"},
		{"changeGroupMembers", strs{"name": "sales"}, `{"add":["ben"]}`, "Add Ben to Sales", "Zu Sales hinzufügen: Ben"},
		{"setAccess", strs{"name": "wiki"}, `{"groups":["sales"]}`, "Open Wiki to Sales (now: Sales, support)", "Wiki für Sales öffnen (bisher Sales, support)"},
		{"unlockUser", strs{"name": "lea"}, ``, "Unlock Lea Winter", "Lea Winter entsperren"},
		{"createUser", nil, `{"username":"jo","name":"Jo Klein","email":"jo@example.com","invite":true}`, "Create an account for Jo Klein (jo, jo@example.com) and mail an invite", "Ein Konto für Jo Klein erstellen (jo, jo@example.com)"},
		{"setWebAccess", nil, `{"enabled":false}`, "Keep the agents off the web", "Die Agenten nicht ins Web lassen"},
		{"setExpectedHosts", strs{"name": "crm"}, `{"hosts":["evil.example","b.example"]}`, "Confirm where CRM connects to (Addresses it connects to: evil.example, b.example)", "Die Verbindungen von CRM nach außen bestätigen"},
		{"approveChange", strs{"name": "crm-update-x7k2p"}, ``, "Approve a change (Name: crm-update-x7k2p)", "Eine Änderung genehmigen"},
	} {
		op, err := callableOf(c.op)
		if err != nil {
			t.Fatal(err)
		}
		got := h.server.wordsFor(ctx, &Caller{Username: "admin-user", Role: RoleAdmin}, op, planOperation{Operation: c.op, Path: c.path, Body: raw(c.body)})
		if got.whole() != c.en {
			t.Errorf("%s: %q, want %q", c.op, got.whole(), c.en)
		}
		step := say.Answer("de", planStep{Says: got.Says, With: got.With}).(planStep)
		if !strings.HasPrefix(step.Says, c.de) || step.Says == got.Says {
			t.Errorf("%s in German: %q, want %q", c.op, step.Says, c.de)
		}
		for i, v := range step.With {
			if v.Name == got.With[i].Name && v.Name != "Name" {
				t.Errorf("%s: %q has no German", c.op, v.Name)
			}
		}
	}
}

// What exactly stands behind the verb, not in the middle of the sentence.
func TestWhatIsDoneInGerman(t *testing.T) {
	for effect, want := range map[string]string{
		cellv1.EffectDelete: "In E2E Tafel etwas löschen: Eintrag 99999 entfernen",
		cellv1.EffectAdd:    "In E2E Tafel etwas hinzufügen: Eintrag 99999 entfernen",
		cellv1.EffectChange: "In E2E Tafel etwas ändern: Eintrag 99999 entfernen",
		cellv1.EffectRead:   "In E2E Tafel etwas nachsehen: Eintrag 99999 entfernen",
	} {
		if got := say.In("de", doesAs(effect, "E2E Tafel", "Eintrag 99999 entfernen")); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for quote, want := range map[string]string{
		"Eintrag 7 entfernen: Alte Rechnung": "In Tafel etwas löschen: Eintrag 7 entfernen: Alte Rechnung",
		"Remove Anna from the board":         "In Tafel etwas löschen: Remove Anna from the board",
		`title "Re: Offer"`:                  `In Tafel etwas löschen: title "Re: Offer"`,
	} {
		if got := say.In("de", doesAs(cellv1.EffectDelete, "Tafel", quote)); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Every operation that changes something has its line, in both languages.
func TestEveryCallHasWords(t *testing.T) {
	all, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	for id, op := range all {
		if op.Method == "GET" {
			continue
		}
		en := say.Deed(id, map[string]string{"on": "Nextcloud", "user": "Lea", "group": "Sales", "app": "Nextcloud", "agent": "ops", "mailbox": "office", "others": "Lea"})
		if en == "" {
			t.Errorf("%s has no words: say what it does in console/src/lib/told.ts and i18n/de/lib/told.ts, then npm run words", id)
		} else if de := say.In("de", en); de == en {
			t.Errorf("%s: no German for %q", id, en)
		}
	}
}
