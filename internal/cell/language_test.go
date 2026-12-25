package cell

import "testing"

// What a browser says it reads names one of the platform's languages.
func TestLanguageOf(t *testing.T) {
	for reads, want := range map[string]string{
		"":                                    "",
		"de":                                  "de",
		"de-DE,de;q=0.9,en-US;q=0.8,en;q=0.7": "de",
		"de-AT":                               "de",
		"en-US,en;q=0.9,de;q=0.8":             "en",
		"fr-FR,fr;q=0.9,en;q=0.5":             "en",
		"fr,de;q=0.4,en;q=0.2":                "de",
		"fr-FR":                               "",
		"*":                                   "",
		"de;q=0,en":                           "en",
		"not a language":                      "",
	} {
		if got := LanguageOf(reads); got != want {
			t.Errorf("%q: %q, want %q", reads, got, want)
		}
	}
	for _, l := range Languages {
		if LanguageName(l) == "" {
			t.Errorf("%s has no name for the agents", l)
		}
	}
}
