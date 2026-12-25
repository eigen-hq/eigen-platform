// Package say puts what the platform says into a person's language (E-1134).
//
// Inside, the platform speaks English: code, logs, what is stored, and what
// agents read. On the way to a person, a text that is one of the platform's
// own sentences is said in theirs. The sentences and their German stand in
// the files below de; the words command takes them from the Go source. What
// is not among them, a name or a line of a log, stays as it is.
package say

import (
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// In says a text of the platform's in a language. Parts it does not know stay
// as they are.
func In(lang, text string) string {
	t := tableOf(lang)
	if t == nil || text == "" {
		return text
	}
	out, _ := t.say(text, 1)
	return out
}

// Whole says a text that a person, an agent or an app may have written: it
// changes only if all of it is the platform's, in sentences of three words or
// more.
func Whole(lang, text string) string {
	t := tableOf(lang)
	if t == nil || text == "" || len(text) > longest {
		return text
	}
	if out, all := t.say(text, 3); all {
		return out
	}
	return text
}

// Knows tells whether all of a text can be said in a language.
func Knows(lang, text string) bool {
	t := tableOf(lang)
	if t == nil {
		return false
	}
	_, all := t.say(text, 1)
	return all
}

// Ours is a text as it is. The code says so of one that goes to people a way
// the words command cannot follow, such as the name of a client in the
// identity.
func Ours(text string) string { return text }

// longest is how much of a text that others may have written is looked at.
const longest = 4000

// table holds the sentences of one language.
type table struct {
	// whole are those without arguments, open those with, by two words in a
	// row, or one, that every text of theirs has.
	whole map[string]*sentence
	open  map[string][]*sentence
	grammar

	mu   sync.Mutex
	kept map[asked]answer
}

type asked struct {
	text  string
	words int
}

type answer struct {
	text string
	all  bool
}

// say is a text in the language, and whether all of it was known; a sentence
// counts from so many words on.
func (t *table) say(text string, words int) (string, bool) {
	at := asked{text, words}
	t.mu.Lock()
	known, ok := t.kept[at]
	t.mu.Unlock()
	if ok {
		return known.text, known.all
	}
	out, all := t.compose(text, words)
	if len(text) > keeps {
		return out, all // its parts are kept
	}
	t.mu.Lock()
	if len(t.kept) >= keptMost {
		clear(t.kept)
	}
	t.kept[at] = answer{out, all}
	t.mu.Unlock()
	return out, all
}

// A page asks for the same texts again and again. What is kept of them stays
// below two megabytes: so many, none longer than keeps.
const (
	keptMost = 4000
	keeps    = 400
)

// item is what a line of a list starts with.
var item = regexp.MustCompile(`^\s*(- |\d+\. )|^\s+`)

// technical starts the part of a message only IT reads; the console looks for
// it (cell.Failure).
const technical = " Details: "

// compose says a text made of several: lines, sentences, a cause behind its
// heading.
func (t *table) compose(text string, words int) (string, bool) {
	if strings.Contains(text, "\n") {
		return t.each(text, "\n", words)
	}
	if at := item.FindStringIndex(text); at != nil && at[1] < len(text) {
		out, all := t.say(text[at[1]:], words)
		return text[:at[1]] + out, all
	}
	if head, tail, ok := strings.Cut(text, technical); ok {
		out, all := t.say(head, words)
		return out + technical + tail, all
	}
	whole, ok, loose := t.look(text, words)
	if ok && !loose {
		return whole, true
	}
	// "The update of {title}" also fits "The update of Files: it stopped.":
	// what is known piece by piece is said so.
	out, all := t.apart(text, words)
	if !ok || all {
		return out, all
	}
	// "Files: it stopped." has a name in front, which nobody knows.
	if _, tail, ok := strings.Cut(text, ": "); ok {
		if _, known := t.say(tail, words); known {
			return out, false
		}
	}
	return whole, true
}

func (t *table) apart(text string, words int) (string, bool) {
	parts := sentences(text)
	if len(parts) > 1 {
		return t.run(parts, words)
	}
	if out, ok := t.small(text, words); ok {
		return out, true
	}
	// "The update of Files: the app did not start."
	for at := strings.Index(text, ": "); at > 0; {
		head, headAll := text[:at], false
		if !likeName(head) {
			if out, ok, _ := t.look(head, words); ok {
				head, headAll = out, true
			}
		}
		tail, tailAll := t.say(text[at+2:], words)
		if on := t.switched[tail]; headAll && on != "" {
			tail, tailAll = on, true
		}
		if headAll || tailAll && strings.Count(text[at+2:], " ") > 1 {
			return head + ": " + tail, headAll && tailAll
		}
		next := strings.Index(text[at+2:], ": ")
		if next < 0 {
			break
		}
		at += 2 + next
	}
	if out, all, ok := t.noted(text, words); ok {
		return out, all
	}
	if out, ok := t.joined(text, words); ok {
		return out, true
	}
	if strings.Contains(text, "; ") {
		return t.each(text, "; ", words)
	}
	return text, !strings.ContainsFunc(text, unicode.IsLetter)
}

// small says two sentences of which the second starts with a name in small
// letters: "It is locked. ada cannot sign in."
func (t *table) small(text string, words int) (string, bool) {
	for at := strings.Index(text, ". "); at > 0; {
		if head, all := t.say(text[:at+1], words); all {
			if tail, all := t.say(text[at+2:], words); all {
				return head + " " + tail, true
			}
		}
		next := strings.Index(text[at+2:], ". ")
		if next < 0 {
			break
		}
		at += 2 + next
	}
	return "", false
}

// noted says a sentence with something in brackets behind it, which stays as
// it is unless all of it is the platform's: "Locks a person out (name ada)."
func (t *table) noted(text string, words int) (out string, all, ok bool) {
	stem, stop := strings.CutSuffix(text, ".")
	in, ok := strings.CutSuffix(stem, ")")
	for at := strings.Index(in, " ("); ok && at > 0; {
		if head, known, _ := t.look(in[:at], words); known && !likeName(in[:at]) {
			note, all := t.say(in[at+2:], words)
			if !all {
				note = in[at+2:]
			}
			out := head + " (" + note + ")"
			if stop {
				out += "."
			}
			return out, all, true
		}
		next := strings.Index(in[at+2:], " (")
		if next < 0 {
			break
		}
		at += 2 + next
	}
	return "", false, false
}

// joined says what the code put together with an "and" or an "or", if it knows
// all of it and nothing in it could be a name.
func (t *table) joined(text string, words int) (string, bool) {
	for _, by := range [][2]string{{"and", t.and}, {"or", t.or}, {",", ","}} {
		if rest, ok := strings.CutPrefix(text, by[0]+" "); ok && by[0] != "," && !likeName(rest) {
			if out, all := t.say(rest, words); all {
				return by[1] + " " + out, true
			}
		}
		if by[0] != "," {
			by[0], by[1] = " "+by[0], " "+by[1]
		}
		parts := strings.Split(text, by[0]+" ")
		all := len(parts) > 1
		for i := 0; all && i < len(parts); i++ {
			if all = !likeName(parts[i]); all {
				parts[i], all = t.say(parts[i], words)
			}
		}
		if all {
			return strings.Join(parts, by[1]+" "), true
		}
	}
	return "", false
}

// each says the parts of a text one by one.
func (t *table) each(text, by string, words int) (string, bool) {
	parts, all := strings.Split(text, by), true
	for i, p := range parts {
		if by != "\n" && likeName(p) {
			all = false
			continue
		}
		out, ok := t.say(p, words)
		parts[i], all = out, all && ok
	}
	return strings.Join(parts, by), all
}

// run says sentences in a row, the longest known stretch first.
func (t *table) run(parts []string, words int) (string, bool) {
	const most = 12
	var out []string
	all := true
	for i := 0; i < len(parts); {
		found := false
		for j := min(len(parts), i+most); j > i+1; j-- {
			if s, ok, loose := t.look(strings.Join(parts[i:j], " "), words); ok && !loose {
				out, i, found = append(out, s), j, true
				break
			}
		}
		if !found {
			s, ok := t.say(parts[i], words)
			out, i, all = append(out, s), i+1, all && ok
		}
	}
	return strings.Join(out, " "), all
}

// sentences takes a text apart where one ends and the next begins.
func sentences(text string) []string {
	var out []string
	from := 0
	for i := 0; i+2 < len(text); i++ {
		if text[i+1] != ' ' || !strings.ContainsRune(".?!", rune(text[i])) {
			continue
		}
		next, n := utf8.DecodeRuneInString(text[i+2:])
		if next == '(' {
			next, _ = utf8.DecodeRuneInString(text[i+2+n:])
		}
		if text[i] != '.' || unicode.IsUpper(next) || unicode.IsDigit(next) || strings.ContainsRune(`"“„`, next) {
			out, from = append(out, text[from:i+1]), i+2
		}
	}
	return append(out, text[from:])
}

// look finds a text among the sentences, also with another end or beginning:
// a cause stands alone or in a longer sentence. It is loose if a name in it
// reads like more of the text.
func (t *table) look(text string, words int) (out string, ok, loose bool) {
	type way struct {
		text string
		as   func(string) string
	}
	ways := []way{{text, func(s string) string { return s }}}
	stem, stop := strings.CutSuffix(text, ".")
	stop = stop && !strings.HasSuffix(stem, ".")
	if stop {
		ways = append(ways, way{stem, ended})
	} else if text != "" && !strings.ContainsAny(text[len(text)-1:], ".:?!,;") {
		ways = append(ways, way{text + ".", func(s string) string { return strings.TrimSuffix(s, ".") }})
	}
	if first, n := utf8.DecodeRuneInString(text); unicode.IsUpper(first) {
		small := string(unicode.ToLower(first)) + text[n:]
		ways = append(ways, way{small, capital})
		if stop {
			ways = append(ways, way{strings.TrimSuffix(small, "."), func(s string) string { return ended(capital(s)) }})
		}
	}
	for _, w := range ways {
		if s := t.whole[w.text]; s != nil && s.words >= words {
			return w.as(s.said(t, nil)), true, false
		}
	}
	for _, w := range ways {
		if out, ok, loose := t.find(w.text, words); ok {
			return w.as(out), true, loose
		}
	}
	return "", false, false
}

func ended(s string) string {
	if s == "" || strings.ContainsAny(s[len(s)-1:], ".?!") {
		return s
	}
	return s + "."
}

func capital(s string) string {
	first, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[n:]
}

// find is the sentence with arguments a text is, filled in; of several the one
// with the most words of its own.
func (t *table) find(text string, words int) (out string, ok, loose bool) {
	if t.whole[text] != nil {
		return "", false, false
	}
	var best *sentence
	var values []string
	try := func(s *sentence) {
		if s.words < max(words, 1) || best != nil && !loose && best.letters >= s.letters {
			return
		}
		if v, ok := s.match(t, text); ok {
			if l := s.loose(t, v); best == nil || loose && !l || loose == l && s.letters > best.letters {
				best, values, loose = s, v, l
			}
		}
	}
	ws := wordsOf(text)
	for i, w := range ws {
		for _, s := range t.open[w] {
			try(s)
		}
		if i > 0 {
			for _, s := range t.open[ws[i-1]+" "+w] {
				try(s)
			}
		}
	}
	if best == nil {
		return "", false, false
	}
	return best.said(t, values), true, loose
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' }

func wordsOf(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !isWord(r) })
}
