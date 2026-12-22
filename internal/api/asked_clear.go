package api

import (
	"regexp"
	"strings"
	"unicode"
)

// Whether a person's words are a yes (E-691). The rule reads only what they
// wrote and errs to one side: a clear request turned down costs one more
// answer, a "do not" taken for a yes opens an app. It knows the words of
// German and English, and the plain "no" of a few more languages.

// anyOf matches one of words in a text of wordsOf.
func anyOf(words string) *regexp.Regexp {
	return regexp.MustCompile(" (?:" + strings.Join(strings.Fields(words), "|") + ") ")
}

var (
	// saysNo turns a request around, or takes a part out of it.
	saysNo = anyOf(`not no never none nobody nothing neither nor cannot without except instead avoid prevent forbid
		dont doesnt didnt cant wont shouldnt mustnt isnt arent
		nicht nichts nich nix nein nö nie niemals niemand\p{L}* kein\p{L}* weder ohne außer ausser statt anstatt anstelle
		vermeid\p{L}* verhinder\p{L}* verbiet\p{L}*
		ne pas jamais non sans nunca sin niet geen nooit não sem`)
	// depends makes it wait for something, or leaves it open.
	depends = anyOf(`if when whenever unless once whether until after before later wait or maybe perhaps might
		consider considering thinking wondering
		wenn falls sofern sobald solange ob erst zuerst vorher zuvor nachdem bevor später warte\p{L}* oder vielleicht
		eventuell evtl könnte überleg\p{L}*`)
	// takesBack does so in what the person wrote after it, where the words
	// of depends are too common ("tell me when it is done").
	takesBack = anyOf(`but only first stop wait hold cancel forget nevermind rather undo
		aber nur erst zuerst vorher zuvor allerdings stopp halt warte\p{L}* vergiss lieber doch stattdessen abbrechen
		rückgängig`)
	// polite is a request that looks like a question, unless asksBack says
	// that it is one.
	polite   = regexp.MustCompile(` (?:(?:can|could|would|will) you|(?:könnten|würden) sie|kannst|könntest|könnt|könntet|würdest|magst|bitte|please) `)
	asksBack = anyOf(`who whom whose what which why how where is are was were do does did has have should
		wer wen wem wessen was welche\p{L}* warum wieso wie wo ist sind war waren hat haben soll sollen sollte sollten`)
	// closes takes away, so what it names is not to be opened.
	closes = anyOf(`close block lock remove revoke deny withdraw take
		schließ\p{L}* schliess\p{L}* sperr\p{L}* blockier\p{L}* entfern\p{L}* entzieh\p{L}* nimm nehmt`)
)

var (
	nt = regexp.MustCompile("n['’‘`´]t\\b")
	// sentenceEnd ends a sentence, unless an abbreviation or a number
	// stands before it.
	sentenceEnd = regexp.MustCompile(`[.!?…]+["'”“’»«)*_]*\s+|\n\s*\n`)
	shortened   = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(?:\p{L}|\p{N}+|dr|mr|mrs|ms|st|nr|ca|bzw|usw|etc|inkl|evtl|ggf|vs|approx)\.\s+$`)
	listFollows = regexp.MustCompile(`:[*_]*[ \t]*\r?\n`)
)

// wordsOf is s in lower case, its words between single spaces.
func wordsOf(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
}

// spoken is wordsOf with "don't" as "do not".
func spoken(s string) string { return wordsOf(nt.ReplaceAllString(strings.ToLower(s), " not ")) }

// sentences splits what a person wrote. A line break alone ends none, and
// what follows "…:" at the end of a line belongs to it: "please do not:"
// holds for the whole list below.
func sentences(text string) []string {
	var out []string
	start := 0
	for _, at := range sentenceEnd.FindAllStringIndex(text, -1) {
		s := text[start:at[1]]
		if listFollows.MatchString(s) {
			break
		}
		if shortened.MatchString(s) {
			continue
		}
		out, start = append(out, s), at[1]
	}
	return append(out, text[start:])
}

// asking finds words in what a person wrote, oldest first: the whole
// sentences around them, and whether these clearly ask for something and
// nothing written later takes it back. "" when nobody wrote the words.
func asking(wrote []string, words string) (asks string, clear bool) {
	w := wordsOf(words)
	if strings.TrimSpace(w) == "" {
		return "", false
	}
	var later []string
	for i := len(wrote) - 1; i >= 0; i-- {
		all := sentences(wrote[i])
		// Where each sentence starts in the message's plain text.
		text, starts := " ", make([]int, len(all))
		for j, s := range all {
			starts[j] = len(text)
			if p := strings.TrimSpace(wordsOf(s)); p != "" {
				text += p + " "
			}
		}
		at := strings.LastIndex(text, w)
		if at < 0 {
			later = append(later, all...)
			continue
		}
		from, to := 0, 0
		for j, s := range starts {
			if s <= at+1 {
				from = j
			}
			if s < at+len(w)-1 {
				to = j
			}
		}
		clear = true
		for _, s := range all[from : to+1] {
			clear = clear && isRequest(s)
		}
		for _, s := range append(later, all[to+1:]...) {
			clear = clear && !withdraws(s)
		}
		return strings.TrimSpace(strings.Join(all[from:to+1], "")), clear
	}
	return "", false
}

// isRequest tells whether sentence s asks for what it says, now and without
// a condition.
func isRequest(s string) bool {
	p := spoken(s)
	return !saysNo.MatchString(p) && !depends.MatchString(p) &&
		(!strings.Contains(s, "?") || polite.MatchString(p) && !asksBack.MatchString(p))
}

// withdraws tells whether sentence s, written after a request, may take it
// back or limit it.
func withdraws(s string) bool {
	p := spoken(s)
	at := depends.FindStringIndex(p)
	return saysNo.MatchString(p) || takesBack.MatchString(p) || at != nil && at[0] == 0
}
