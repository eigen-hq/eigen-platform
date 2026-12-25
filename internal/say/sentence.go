package say

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sentence is one of the platform's with its arguments, and how another
// language says it.
type sentence struct {
	key    string
	pieces []piece
	to     []node
	// words and letters count what it has besides its arguments.
	words, letters int
}

// piece is a stretch of a sentence: its own words, or an argument.
type piece struct {
	text string
	name string
	kind string
	// tight is an argument right behind a word, as in "Your computer{name}
	// was reported lost.": its value is empty or brings its own space.
	tight bool
	// title is one that holds a name in the middle of a sentence, code one
	// that has no space in it.
	title, code bool
}

// The kinds of arguments, as the words files show them.
const (
	number = "#" // {#n}
	moment = "@" // {@at}: a time or a duration
	list   = "&" // {&names}: "a, b and c"
	either = "/" // {/names}: "a, b or c"
	ours   = "~" // {~why}: words of the platform's own
)

// node is a stretch of the translation: words, or an argument, which may
// choose between ways to say it: {n|1=Eine App|{n} Apps}.
type node struct {
	text  string
	name  string
	cases []choice
}

type choice struct {
	when string
	// other says it for every value without a way of its own.
	other bool
	say   []node
}

// plainText takes the marks of a words file out of a stretch of text.
var plainText = strings.NewReplacer(`\n`, "\n", `\{`, "{")

// read takes a key apart.
func read(key string) ([]piece, error) {
	var out []piece
	for rest := key; rest != ""; {
		at := opening(rest)
		if at < 0 {
			return append(out, piece{text: plainText.Replace(rest)}), nil
		}
		if at > 0 {
			out = append(out, piece{text: plainText.Replace(rest[:at])})
		}
		end := strings.IndexByte(rest[at:], '}')
		if end < 0 {
			return nil, fmt.Errorf("%q does not close a {", key)
		}
		name := rest[at+1 : at+end]
		bare := strings.TrimLeft(name, number+moment+list+either+ours)
		if bare == "" {
			return nil, fmt.Errorf("%q has an argument without a name", key)
		}
		before, _ := utf8.DecodeLastRuneInString(rest[:at])
		p := piece{name: bare, kind: name[:len(name)-len(bare)], tight: isWord(before)}
		// Behind a colon or in quotes people's words may stand too.
		p.title = p.kind == "" && titles.MatchString(bare) && !strings.HasSuffix(rest[:at], ": ") && !strings.HasSuffix(rest[:at], `"`)
		p.code = p.kind == "" && codes.MatchString(bare)
		out = append(out, p)
		rest = rest[at+end+1:]
	}
	return out, nil
}

// opening is where the first argument starts: at a { no backslash is before.
func opening(s string) int {
	for i := range len(s) {
		if s[i] == '{' && (i == 0 || s[i-1] != '\\') {
			return i
		}
	}
	return -1
}

// readText takes a translation apart.
func readText(text string) ([]node, error) {
	var out []node
	for rest := text; rest != ""; {
		at := opening(rest)
		if at < 0 {
			return append(out, node{text: plainText.Replace(rest)}), nil
		}
		if at > 0 {
			out = append(out, node{text: plainText.Replace(rest[:at])})
		}
		deep, end := 0, -1
		var cuts []int
		for i := at; i < len(rest) && end < 0; i++ {
			switch {
			case i > 0 && rest[i-1] == '\\':
			case rest[i] == '{':
				deep++
			case rest[i] == '}':
				if deep--; deep == 0 {
					end = i
				}
			case rest[i] == '|' && deep == 1:
				cuts = append(cuts, i)
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("%q does not close a {", text)
		}
		cuts = append(cuts, end)
		n := node{name: rest[at+1 : cuts[0]]}
		for i := range len(cuts) - 1 {
			way := rest[cuts[i]+1 : cuts[i+1]]
			c := choice{other: true}
			if when, say, ok := strings.Cut(way, "="); ok && !strings.Contains(when, "{") {
				c, way = choice{when: when}, say
			}
			var err error
			if c.say, err = readText(way); err != nil {
				return nil, err
			}
			n.cases = append(n.cases, c)
		}
		out = append(out, n)
		rest = rest[end+1:]
	}
	return out, nil
}

// arguments are the names a translation uses.
func arguments(ns []node) []string {
	var out []string
	for _, n := range ns {
		if n.name != "" {
			out = append(out, n.name)
		}
		for _, c := range n.cases {
			out = append(out, arguments(c.say)...)
		}
	}
	return out
}

// newSentence reads a key and its translation, and checks that they fit.
func newSentence(key, text string) (*sentence, error) {
	s := &sentence{key: key}
	var err error
	if s.pieces, err = read(key); err != nil {
		return nil, err
	}
	if s.to, err = readText(text); err != nil {
		return nil, err
	}
	var has []string
	for _, p := range s.pieces {
		if p.name != "" {
			has = append(has, p.name)
			continue
		}
		s.words += len(wordsOf(p.text))
		s.letters += len(p.text)
	}
	uses := arguments(s.to)
	var wrong []error
	for _, name := range has {
		if !slices.Contains(uses, name) {
			wrong = append(wrong, fmt.Errorf("%q loses {%s}", text, name))
		}
	}
	for _, name := range uses {
		if !slices.Contains(has, name) {
			wrong = append(wrong, fmt.Errorf("%q uses {%s}, which %q does not have", text, name, key))
		}
	}
	return s, errors.Join(wrong...)
}

// anchors are what the index can find a sentence by: two of its words in a
// row, or one. A word that touches an argument may be cut in half.
func (s *sentence) anchors() (pairs, words []string) {
	for i, p := range s.pieces {
		if p.name != "" {
			continue
		}
		text := p.text
		if i > 0 {
			text = strings.TrimLeftFunc(text, isWord)
		}
		if i < len(s.pieces)-1 {
			text = strings.TrimRightFunc(text, isWord)
		}
		ws := wordsOf(text)
		words = append(words, ws...)
		for i := 1; i < len(ws); i++ {
			pairs = append(pairs, ws[i-1]+" "+ws[i])
		}
	}
	return pairs, words
}

// match reads a sentence's arguments out of a text. If they can be read in
// two ways that would say something different, the text is left alone: no name
// may change.
func (s *sentence) match(t *table, text string) ([]string, bool) {
	// A full stop at the end is the sentence's, not of what it ends in; look
	// tries without it.
	if strings.HasSuffix(text, ".") && !strings.HasSuffix(text, "..") && s.endsInValue() {
		return nil, false
	}
	// Most sentences fail here, without a look at their arguments.
	for i, p := range s.pieces {
		if p.name != "" {
			continue
		}
		if i == 0 && !strings.HasPrefix(text, p.text) || i == len(s.pieces)-1 && !strings.HasSuffix(text, p.text) || !strings.Contains(text, p.text) {
			return nil, false
		}
	}
	first := (&reading{t: t, dead: map[[2]int]bool{}}).fill(s.pieces, text)
	if first == nil {
		return nil, false
	}
	last := (&reading{t: t, dead: map[[2]int]bool{}, far: true}).fill(s.pieces, text)
	if slices.Equal(first, last) {
		return first, true
	}
	if best, ok := s.best(t, text); ok {
		return best, true
	}
	return first, s.said(t, first) == s.said(t, last)
}

// endsInValue tells whether the last thing is an argument that is said in
// another way or at another place than in English.
func (s *sentence) endsInValue() bool {
	last := s.pieces[len(s.pieces)-1]
	if last.name == "" {
		return false
	}
	to := s.to[len(s.to)-1]
	return last.kind != "" && last.kind != ours || to.name != last.name || to.cases != nil
}

// best is the one of several readings in which most words of the platform's
// are known: "Ada never signed in, and …" has a name and then such words.
func (s *sentence) best(t *table, text string) ([]string, bool) {
	const most = 100
	var best []string
	top, twice := 0, false
	r := &reading{t: t, dead: map[[2]int]bool{}}
	all := r.every(s.pieces, text, most)
	if len(all) == most {
		return nil, false
	}
	for _, values := range all {
		n, i := 0, 0
		for _, p := range s.pieces {
			if p.name == "" {
				continue
			}
			if p.kind == ours && s.knows(t, p.name, values[i]) {
				n += len(wordsOf(values[i]))
			}
			i++
		}
		switch {
		case n > top:
			best, top, twice = values, n, false
		case n == top && best != nil && s.said(t, values) != s.said(t, best):
			twice = true
		}
	}
	return best, best != nil && !twice
}

// knows tells whether an argument's value is the platform's: a sentence, or
// one the translation has a way for.
func (s *sentence) knows(t *table, name, value string) bool {
	if hasWay(s.to, name, value) {
		return true
	}
	_, ok, _ := t.look(strings.TrimSpace(value), 1)
	return ok
}

func hasWay(ns []node, name, value string) bool {
	return slices.ContainsFunc(ns, func(n node) bool {
		return slices.ContainsFunc(n.cases, func(c choice) bool {
			return n.name == name && !c.other && c.when == value || hasWay(c.say, name, value)
		})
	})
}

// loose tells whether a value reads like more of the text around it. Words of
// the platform's at the end may be long: a cause and what to do.
func (s *sentence) loose(t *table, values []string) bool {
	i := 0
	for at, p := range s.pieces {
		if p.name == "" {
			continue
		}
		v := values[i]
		i++
		if p.kind == ours && (at == len(s.pieces)-1 || at == len(s.pieces)-2 && s.pieces[at+1].text == ".") {
			continue
		}
		if more.MatchString(v) {
			return true
		}
		// "from Sales or from Berlin" is no list of two names.
		if strings.HasPrefix(p.kind, list) || strings.HasPrefix(p.kind, either) {
			for _, part := range between.Split(v, -1)[1:] {
				if _, ok, _ := t.look(part, 1); ok && !likeName(part) {
					return true
				}
			}
		}
	}
	return false
}

// more is where a text goes on after a name.
var more = regexp.MustCompile(`: |\n|[.?!] `)

var between = regexp.MustCompile(`, | and\x{2060}? | or\x{2060}? `)

// reading looks for values of arguments; far tries the longest first. What
// led nowhere once is not tried again.
type reading struct {
	t    *table
	far  bool
	dead map[[2]int]bool
}

// fill finds values for the arguments with which the pieces make the text, or
// gives nil.
func (r *reading) fill(ps []piece, text string) []string {
	if len(ps) == 0 {
		if text == "" {
			return []string{}
		}
		return nil
	}
	p := ps[0]
	if p.name == "" {
		if rest, ok := strings.CutPrefix(text, p.text); ok {
			return r.fill(ps[1:], rest)
		}
		return nil
	}
	if len(ps) == 1 {
		if p.takes(text) {
			return []string{text}
		}
		return nil
	}
	at := [2]int{len(ps), len(text)}
	if r.dead[at] {
		return nil
	}
	next := ps[1]
	var ends []int
	for i := 0; i <= len(text); i++ {
		if next.name != "" || strings.HasPrefix(text[i:], next.text) {
			ends = append(ends, i)
		}
	}
	if r.far {
		slices.Reverse(ends)
	}
	for _, end := range ends {
		if !p.takes(text[:end]) || next.name != "" && next.kind == ours && end < len(text) && !r.t.starts(text[end:], ps[1:]) {
			continue
		}
		if rest := r.fill(ps[1:], text[end:]); rest != nil {
			return append([]string{text[:end]}, rest...)
		}
	}
	r.dead[at] = true
	return nil
}

// every is fill for all readings, at most so many.
func (r *reading) every(ps []piece, text string, most int) [][]string {
	if len(ps) == 0 {
		if text == "" {
			return [][]string{{}}
		}
		return nil
	}
	p := ps[0]
	if p.name == "" {
		if rest, ok := strings.CutPrefix(text, p.text); ok {
			return r.every(ps[1:], rest, most)
		}
		return nil
	}
	if len(ps) == 1 {
		if p.takes(text) {
			return [][]string{{text}}
		}
		return nil
	}
	at := [2]int{len(ps), len(text)}
	if r.dead[at] {
		return nil
	}
	var out [][]string
	for i := 0; i <= len(text) && len(out) < most; i++ {
		if next := ps[1]; next.name == "" && !strings.HasPrefix(text[i:], next.text) || !p.takes(text[:i]) {
			continue
		}
		for _, rest := range r.every(ps[1:], text[i:], most-len(out)) {
			out = append(out, append([]string{text[:i]}, rest...))
		}
	}
	r.dead[at] = len(out) == 0
	return out
}

// starts tells whether words of the platform's stand where two arguments
// meet: "3 apps" and ", 2 of them paused" have nothing in between.
func (t *table) starts(text string, ps []piece) bool {
	if len(ps) > 1 {
		return true
	}
	_, ok, _ := t.look(text, 1)
	return ok
}

var (
	digits = regexp.MustCompile(`^-?\d+([.,]\d+)*$`)
	// titles is what the code calls an argument that holds a name.
	titles = regexp.MustCompile(`(?i)^(title|name|displayname|username|email|mail|host|hostname|url|address|domain|version|image|id|key|path|user|owner|model|repo|ref|branch|commit|file|folder|label|tag|app|agent|person|by|who|whose|group|server|machine|site|bucket|port|size|currency|country|component|tool|method|product|doc|data|stamped|lose|latest|without|place|zone)s?(of)?\d*$`)
	codes  = regexp.MustCompile(`(?i)^(email|url|host|hostname|path|id|username|domain|image|port)\d*$`)
	// running is a stretch of a sentence, no name.
	running = regexp.MustCompile(`^(is|are|was|were|has|have|had|will|can|could|does|did|its|they|their|your|not|never|if|that|which) |(?i:\S[;,.]? (is|are|was|were|be|been|has|have|had|will|would|can|could|may|must|does|did|it|its|they|them|their|you|your|then|not|never|because|when|while|which|that|these|nobody|somebody|everyone|so|if|than)\b|;|[.?!] |[.,:]$)`)
)

// takes tells whether an argument can hold a value.
func (p piece) takes(value string) bool {
	if strings.HasPrefix(p.kind, number) {
		return digits.MatchString(value)
	}
	if p.title && running.MatchString(value) || p.code && strings.Contains(strings.TrimPrefix(value, " "), " ") {
		return false
	}
	if p.tight {
		value = strings.TrimPrefix(value, " ")
	}
	return p.name == "" || value == strings.TrimSpace(value) || p.kind == ours
}

// said is the translation with the arguments in it.
func (s *sentence) said(t *table, values []string) string {
	all := map[string]held{}
	i := 0
	for _, p := range s.pieces {
		if p.name != "" {
			all[p.name] = held{values[i], p.kind}
			i++
		}
	}
	var b strings.Builder
	write(&b, t, s.to, all)
	return b.String()
}

// held is what an argument has: its value in English, and of what kind it is.
type held struct{ value, kind string }

func write(b *strings.Builder, t *table, ns []node, values map[string]held) {
	for _, n := range ns {
		if n.name == "" {
			b.WriteString(n.text)
			continue
		}
		v := values[n.name]
		if strings.HasPrefix(v.kind, list) || strings.HasPrefix(v.kind, either) {
			b.WriteString(t.list(v, n))
			continue
		}
		if way := n.way(v.value); way != nil {
			write(b, t, way, values)
			continue
		}
		b.WriteString(t.argument(v, b.String()))
	}
}

// way is what an argument's value chooses, if anything.
func (n node) way(value string) []node {
	for _, c := range n.cases {
		if !c.other && c.when == value {
			return c.say
		}
	}
	for _, c := range n.cases {
		if c.other {
			return c.say
		}
	}
	return nil
}

// amount is a number with its unit, as sizes come.
var amount = regexp.MustCompile(`^\d+\.\d+ ?([KMGT]i?B|%|h|s)$`)

// argument says a value after what stands before it.
func (t *table) argument(v held, before string) string {
	switch {
	case v.value == "":
		return ""
	case v.kind == number, amount.MatchString(v.value):
		return strings.Replace(v.value, ".", ",", 1)
	case strings.HasPrefix(v.kind, moment), v.kind == ours:
		if out, ok := t.lasts(v.value, before); ok {
			return out
		}
		if out, ok := t.day(v.value); ok {
			return out
		}
		if v.kind != moment {
			return t.within(v.value)
		}
	}
	return v.value
}

// within says words that stand in a sentence. What could be a name stays: the
// words for it are in the translation of the sentence, {what|key=Schlüssel|{what}}.
func (t *table) within(value string) string {
	if likeName(value) {
		return value
	}
	out, _ := t.say(value, 1)
	return out
}

// likeName tells of one word, or two that start large: an app can be called
// Calendar or Team chat, as the platform's own words are.
func likeName(s string) bool {
	switch strings.Count(s, " ") {
	case 0:
		return true
	case 1:
		first, _ := utf8.DecodeRuneInString(s)
		return unicode.IsUpper(first)
	}
	return false
}

// Joined ends an "and" that joins names of which one has an "and" itself, or
// a single name that has one (cell.AndList): nobody sees it.
const Joined = "\u2060"

// list says "a, b and c". Parts that are the platform's are said one by one,
// each in the way the translation has for it.
func (t *table) list(v held, n node) string {
	for _, c := range n.cases {
		if !c.other && c.when == v.value {
			var b strings.Builder
			write(&b, t, c.say, nil)
			return b.String()
		}
	}
	and, says := " and", t.and
	if strings.HasPrefix(v.kind, either) {
		and, says = " or", t.or
	}
	head, tail, ok := v.value, "", false
	if strings.Contains(v.value, Joined) {
		head, tail, ok = strings.Cut(v.value, and+Joined+" ")
		head = strings.TrimSuffix(head, Joined)
	} else if at := strings.LastIndex(v.value, and+" "); at >= 0 {
		head, tail, ok = v.value[:at], v.value[at+len(and)+1:], true
	}
	if strings.HasSuffix(v.kind, ours) {
		// "Ana and 2 others" is a sentence of its own.
		if out, ok, loose := t.look(v.value, 1); ok && !loose && !likeName(v.value) {
			return out
		}
		one := func(part string) string {
			for _, c := range n.cases {
				if !c.other && c.when == part {
					var b strings.Builder
					write(&b, t, c.say, nil)
					return b.String()
				}
			}
			return t.within(part)
		}
		parts := strings.Split(head, ", ")
		for i := range parts {
			parts[i] = one(parts[i])
		}
		head, tail = strings.Join(parts, ", "), one(tail)
	}
	if !ok {
		return head
	}
	return head + " " + says + " " + tail
}
