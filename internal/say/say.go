// Package say puts what the platform says into a person's language (E-1134).
//
// Inside, the platform speaks English: code, logs, what is stored, and what
// agents read. On the way to a person, a text that is one of the platform's
// own sentences is said in theirs. The sentences and their German stand in
// the files below de; the words command takes them from the Go source. What
// is not among them, a name or a line of a log, stays as it is.
package say

import (
	"fmt"
	"regexp"
	"slices"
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

// longest is how much of a text that others may have written, or of a line,
// is looked at.
const longest = 4000

// table holds the sentences of one language.
type table struct {
	// whole are those without arguments, open those with, by two words in a
	// row, or one, that every text of theirs has.
	whole map[string]*sentence
	open  map[string][]*sentence
	// rows says how many sentences in a row one can hold that starts with a
	// word, "" being for those that start with an argument; row is the most.
	rows map[string]int
	row  int
	// commas are those that start small and have a comma of their own: no row
	// of things, though they look like one.
	commas []*sentence
	grammar

	kept memory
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
	if known, ok := t.kept.of(at); ok {
		return known.text, known.all
	}
	r := &round{table: t, left: enough}
	out, all := r.compose(text, words)
	t.kept.keep(at, answer{out, all})
	return out, all
}

// memory keeps what was said last: a page asks for the same texts again and
// again. It stays below two megabytes: so many texts, none longer than keeps.
type memory struct {
	mu   sync.Mutex
	said map[asked]answer
}

const (
	keptMost = 3000
	keeps    = 300
)

func (m *memory) of(at asked) (answer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.said[at]
	return a, ok
}

func (m *memory) keep(at asked, a answer) {
	if len(at.text) > keeps {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.said == nil || len(m.said) >= keptMost {
		m.said = map[asked]answer{}
	}
	m.said[at] = a
}

// round is one text on its way through the table. It can be cut in many
// places, and the pieces meet again and again: each is looked at once. left is
// how much more work it may take.
type round struct {
	*table
	seen map[asked]answer
	is   map[string]bool
	left int
}

// enough is the work for one text, in bytes looked at; what the platform says
// takes a tenth of it. A text somebody made up could be cut and read in any
// number of ways: then it stays as it is.
const enough = 1 << 18

func (t *round) say(text string, words int) (string, bool) {
	at := asked{text, words}
	if known, ok := t.seen[at]; ok {
		return known.text, known.all
	}
	if t.left <= 0 {
		return text, false
	}
	if known, ok := t.kept.of(at); ok {
		return known.text, known.all
	}
	out, all := t.compose(text, words)
	t.keep(at, answer{out, all})
	return out, all
}

func (t *round) keep(at asked, a answer) {
	if t.seen == nil {
		t.seen = map[asked]answer{}
	}
	t.seen[at] = a
	if t.left > 0 {
		t.kept.keep(at, a)
	}
}

// knows tells whether a text is a sentence of the platform's.
func (t *round) knows(text string) bool {
	if known, ok := t.is[text]; ok {
		return known
	}
	_, known, _ := t.look(text, 1)
	if t.is == nil {
		t.is = map[string]bool{}
	}
	t.is[text] = known
	return known
}

// item is what a line of a list starts with.
var item = regexp.MustCompile(`^\s*(- |\d+\. )|^\s+`)

// technical starts the part of a message only IT reads; the console looks for
// it (cell.Failure).
const technical = " Details: "

// compose says a text made of several: lines, sentences, a cause behind its
// heading.
func (t *round) compose(text string, words int) (string, bool) {
	if strings.Contains(text, "\n") {
		lines, all := strings.Split(text, "\n"), true
		for i, l := range lines {
			out, ok := t.table.say(l, words) // it has nothing to do with the others
			if !ok && words > 1 {
				return text, false
			}
			lines[i], all = out, all && ok
		}
		return strings.Join(lines, "\n"), all
	}
	if len(text) > longest {
		return text, false
	}
	if at := item.FindStringIndex(text); at != nil && at[1] < len(text) {
		out, all := t.say(text[at[1]:], words)
		return text[:at[1]] + out, all
	}
	if head, tail, ok := strings.Cut(text, technical); ok {
		out, all := t.say(head, words)
		return out + technical + tail, all
	}
	parts := sentences(text)
	if len(parts) > t.row+1 {
		return t.run(parts, words) // no sentence of the table is so long
	}
	if out, ok := t.beside(text, words); ok {
		return out, true
	}
	whole, ok, loose := t.look(text, words)
	if ok && !loose {
		return whole, true
	}
	// "The update of {title}" also fits "The update of Files: it stopped.":
	// what is known piece by piece is said so.
	out, all := t.apart(text, parts, words)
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

// andMore ends a row that names only the first few.
var andMore = regexp.MustCompile(` and (\d+) more$`)

// beside says things the code put in a row, "the files of Ada, the mail of
// Ben and 2 more", if it knows each of them. Read as one, all of it would be
// the files of somebody with a long name.
func (t *round) beside(text string, words int) (string, bool) {
	if !startsWith(text, unicode.IsLower) || strings.HasSuffix(text, ".") || t.whole[text] != nil {
		return "", false
	}
	row, rest := text, ""
	if at := andMore.FindStringSubmatchIndex(text); at != nil {
		row, rest = text[:at[0]], fmt.Sprintf(t.more, text[at[2]:at[3]])
	}
	parts := strings.Split(row, ", ")
	if len(parts) == 1 && rest == "" || slices.ContainsFunc(t.commas, func(s *sentence) bool { _, ok := s.match(t, text); return ok }) {
		return "", false
	}
	out, ok := t.each(parts, words)
	return strings.Join(out, ", ") + rest, ok
}

// each says the things of a row one by one. One that names several has a
// comma itself, so what is not known yet may go on behind it.
func (t *round) each(parts []string, words int) ([]string, bool) {
	if len(parts) == 0 {
		return nil, true
	}
	if !startsWith(parts[0], unicode.IsLower) {
		return nil, false // a name: it belongs to what is before it
	}
	for i := 1; i <= min(len(parts), 6) && t.left > 0; i++ {
		one := strings.Join(parts[:i], ", ")
		if likeName(one) {
			return nil, false
		}
		if said, ok, loose := t.look(one, words); ok && !loose {
			if rest, ok := t.each(parts[i:], words); ok {
				return append([]string{said}, rest...), true
			}
		}
	}
	return nil, false
}

func (t *round) apart(text string, parts []string, words int) (string, bool) {
	if len(parts) > 1 {
		return t.run(parts, words)
	}
	if out, ok := t.small(text, words); ok {
		return out, true
	}
	// "The update of Files: the app did not start."
	for at := strings.Index(text, ": "); at > 0 && t.left > 0; {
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
		return t.strung(strings.Split(text, "; "), words)
	}
	return text, !strings.ContainsFunc(text, unicode.IsLetter)
}

// strung says parts the code put in a row, the longest known stretch first:
// one of them may have a "; " of its own.
func (t *round) strung(parts []string, words int) (string, bool) {
	var out []string
	all := true
	for i := 0; i < len(parts); {
		next := i + 1
		for j := min(len(parts)-1, i+3); j > next && t.left > 0; j-- { // all of them were looked at before
			if s, ok, loose := t.look(strings.Join(parts[i:j], "; "), words); ok && !loose {
				out, i = append(out, s), j
				break
			}
		}
		if i >= next {
			continue
		}
		if s, ok := parts[i], false; likeName(s) {
			out, all = append(out, s), false
		} else {
			s, ok = t.say(s, words)
			out, all = append(out, s), all && ok
		}
		i = next
	}
	return strings.Join(out, "; "), all
}

// small says two sentences of which the second starts with a name in small
// letters: "It is locked. ada cannot sign in."
func (t *round) small(text string, words int) (string, bool) {
	for at := strings.Index(text, ". "); at > 0 && t.left > 0; {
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
func (t *round) noted(text string, words int) (out string, all, ok bool) {
	stem, stop := strings.CutSuffix(text, ".")
	in, ok := strings.CutSuffix(stem, ")")
	for at := strings.Index(in, " ("); ok && at > 0 && t.left > 0; {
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
func (t *round) joined(text string, words int) (string, bool) {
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

// run says sentences in a row, the longest known stretch first.
func (t *round) run(parts []string, words int) (string, bool) {
	var out []string
	all := true
	for i := 0; i < len(parts); {
		found := false
		row := max(t.rows[""], t.rows[firstWord(parts[i])])
		for j := min(len(parts), i+row); j > i+1; j-- {
			if s, ok, loose := t.look(strings.Join(parts[i:j], " "), words); ok && !loose {
				out, i, found = append(out, s), j, true
				break
			}
		}
		if !found {
			s, ok := t.say(parts[i], words)
			if !ok && words > 1 {
				return "", false // all of it or nothing (Whole)
			}
			out, i, all = append(out, s), i+1, all && ok
		}
	}
	return strings.Join(out, " "), all
}

// firstWord is the one a text starts with, in small letters.
func firstWord(text string) string {
	text = strings.TrimLeftFunc(text, func(r rune) bool { return !isWord(r) })
	if at := strings.IndexFunc(text, func(r rune) bool { return !isWord(r) }); at >= 0 {
		text = text[:at]
	}
	return strings.ToLower(text)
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
func (t *round) look(text string, words int) (out string, ok, loose bool) {
	if t.left -= len(text); t.left <= 0 {
		return "", false, false
	}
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
		if s := t.whole[w.text]; s != nil && (s.words >= words || s.note && s.words > 1) {
			return w.as(s.said(t, nil)), true, false
		}
	}
	// One that fits the text with its full stop may have more to say than one
	// that fits it without.
	most := 0
	for _, w := range ways {
		said, own, not := t.find(w.text, words)
		if own > 0 && (!ok || loose && !not || loose == not && own > most) {
			out, ok, loose, most = w.as(said), true, not, own
		}
		if ok && !loose && most*2 > len(text) {
			break
		}
	}
	return out, ok, loose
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

// find is the sentence with arguments a text is, filled in, and how many
// letters of its own it has: of several the one with the most.
func (t *round) find(text string, words int) (out string, letters int, loose bool) {
	if t.whole[text] != nil {
		return "", 0, false
	}
	var best *sentence
	var values []string
	try := func(s *sentence) {
		if s.words == 0 || best != nil && !loose && best.letters >= s.letters {
			return
		}
		if v, ok := s.match(t, text); ok && s.enough(t, v, words) {
			if l := s.loose(t, v); best == nil || loose && !l || loose == l && s.letters > best.letters {
				best, values, loose = s, v, l
			}
		}
	}
	ws := wordsOf(text)
	var done map[string]bool
	if len(ws) > 30 { // some of them twice
		done = map[string]bool{}
	}
	all := func(at string) {
		if len(t.open[at]) == 0 || done[at] {
			return
		}
		if done != nil {
			done[at] = true
		}
		for _, s := range t.open[at] {
			try(s)
		}
	}
	for i, w := range ws {
		all(w)
		if i > 0 {
			all(ws[i-1] + " " + w)
		}
	}
	if best == nil {
		return "", 0, false
	}
	return best.said(t, values), best.letters, loose
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' }

func wordsOf(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !isWord(r) })
}
