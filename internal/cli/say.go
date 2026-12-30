package cli

import (
	"fmt"
	"strings"
)

// language is the one of the person at the terminal: the command's own words,
// and what it asks the API for. German or English, as everywhere (E-1130).
var language = "en"

func speak(env func(string) string) {
	language = "en"
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := env(v); l != "" {
			if strings.HasPrefix(strings.ToLower(l), "de") {
				language = "de"
			}
			return
		}
	}
}

// say puts one of the command's own texts into that language. A test holds
// that each has its German (german.go).
func say(text string, args ...any) string {
	if language == "de" {
		if g, ok := german[text]; ok {
			text = g
		}
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}
