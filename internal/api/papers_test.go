package api

import (
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// A paper in another language is the same page: what one version shows of the
// cell, what it asks and what it links stands in every other.
func TestPapersSayTheSame(t *testing.T) {
	parts := regexp.MustCompile(`<[^>]+>|\{\{[^}]+\}\}`)
	label := regexp.MustCompile(` aria-label="[^"]*"`)
	of := func(name string) []string {
		b, err := papersHTML.ReadFile("papers/" + name + ".html")
		if err != nil {
			t.Fatal(err)
		}
		found := parts.FindAllString(label.ReplaceAllString(string(b), ""), -1)
		slices.Sort(found)
		return found
	}
	for _, name := range []string{"emergency", "moving", "evidence"} {
		en := of(name + ".en")
		for _, lang := range say.Languages() {
			has := of(name + "." + lang)
			for _, p := range slices.Compact(slices.Concat(en, has)) {
				n := func(in []string) int {
					return len(slices.DeleteFunc(slices.Clone(in), func(s string) bool { return s != p }))
				}
				if n(en) != n(has) {
					t.Errorf("%s has %s %d times in English and %d times in %s", name, p, n(en), n(has), lang)
				}
			}
		}
	}
}

// The papers speak the company's language, whoever makes them: somebody else
// may hold them on the day they are needed (E-1134).
func TestPapersSpeakTheCompanysLanguage(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	target := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, Data: map[string][]byte{"root": []byte("b"), "password": []byte("k")}}
	h := newHarness(t, config("cell-config", map[string]string{"domain": "acme.example", "tls": "acme"}), config(cell.Company, map[string]string{"name": "Bäckerei Weber", "language": "de"}),
		config(cell.BackupTargetStatus, map[string]string{cell.BackupTargetStatusKey: `{"configured":true,"kind":"sftp","where":"sftp://u1.example.net/b"}`}), config(cell.BackupSettings, nil), target)
	h.server.Now = func() time.Time { return at }
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/emergency-sheet", nil)
	req.Header.Set("Authorization", "Bearer admin")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Body.Close() }()
	page, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<html lang="de">`, "<title>Notfallblatt von Bäckerei Weber</title>", "Erstellt am 24. Dezember 2026", `const copied = "Kopiert"`} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the sheet of a company that reads German has no %s", want)
		}
	}
}
