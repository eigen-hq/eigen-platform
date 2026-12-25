package cell

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// PrintedValue is a value an app printed for people when it started (E-413),
// such as a setup token or its first admin's password.
type PrintedValue struct {
	// Label is what the app calls the value ("Setup token").
	Label string `json:"label"`
	Value string `json:"value"`
	// Context is the lines around it: the app's own words on what it is for.
	Context string `json:"context"`
}

// valueWord is a run of the characters of a token, a password or a key
// (base64 too), with the = of name=value cut off.
var valueWord = regexp.MustCompile(`[A-Za-z0-9_+/.~-]+={0,2}`)

// PrintedValues are the values in a log that look like what an app hands
// people: under a name of a secret on the line, as WithholdSecrets finds
// it, or alone on a line just below one that names a secret (Jenkins' first
// password). An agent reads each of them as <withheld>, so what this shows
// people never reaches a model. A value that is no random string ("basic",
// a path, a secret's name) is left out; each one counts once.
func PrintedValues(log string) []PrintedValue {
	lines := strings.Split(log, "\n")
	out := []PrintedValue{}
	seen := map[string]bool{}
	add := func(i int, label, value string) {
		if seen[value] || !random(value) {
			return
		}
		seen[value] = true
		out = append(out, PrintedValue{Label: label, Value: value, Context: nearLines(lines, i)})
	}
	for i, line := range lines {
		if name, ok := bareValue(lines, i); ok {
			add(i, name, strings.TrimSpace(line))
			continue
		}
		if !hintsSecret(strings.ToLower(line)) {
			continue
		}
		masked, ok := WithholdSecrets(line)
		if !ok {
			continue
		}
		// What the masked line lost is the value: words, compared as
		// counts, so a JSON line whose keys came back sorted still tells.
		left := map[string]int{}
		for _, w := range valueWord.FindAllString(masked, -1) {
			left[w]++
		}
		for _, at := range valueWord.FindAllStringIndex(line, -1) {
			w := line[at[0]:at[1]]
			if left[w] > 0 {
				left[w]--
				continue
			}
			add(i, label(line[:at[0]]), w)
		}
	}
	return out
}

// bareValue tells whether line i of lines is a value alone on its line with
// a line that names a secret at most three lines above it, and that name.
func bareValue(lines []string, i int) (string, bool) {
	v := strings.TrimSpace(lines[i])
	if len(v) < 16 || len(v) > 128 || valueWord.FindString(v) != v || !random(v) {
		return "", false
	}
	for j := i - 1; j >= 0 && j >= i-3; j-- {
		if secretName.MatchString(lines[j]) {
			return label(lines[j]), true
		}
	}
	return "", false
}

// random tells whether v looks generated: eight characters or more, letters
// and digits, not a path or an address.
func random(v string) bool {
	return len(v) >= 8 && strings.ContainsFunc(v, unicode.IsDigit) && strings.ContainsFunc(v, unicode.IsLetter) &&
		!strings.HasPrefix(v, "/") && !strings.HasPrefix(v, ".") && !strings.Contains(v, "://")
}

// label is the name before a value, as an app wrote it: the end of before
// after its last break (a query's ? or &, a JSON comma, a bracket, two
// spaces), or the word that names a secret when that is a sentence.
func label(before string) string {
	if i := strings.LastIndexAny(before, "?&,{}[]()|\t"); i >= 0 && strings.TrimSpace(strings.Trim(before[i+1:], `"':= `)) != "" {
		before = before[i+1:]
	} else if i := strings.LastIndex(strings.TrimRight(before, " :="), "  "); i >= 0 {
		before = before[i+2:]
	}
	l := strings.TrimLeft(strings.Trim(strings.TrimSpace(before), `"':=`), "-*>• ")
	if len(l) > 32 || l == "" {
		l = secretWord(before)
	}
	return strings.TrimSpace(l)
}

// secretWord is the word in s that names a secret ("password" for passw).
func secretWord(s string) string {
	at := secretName.FindStringIndex(s)
	if at == nil {
		return ""
	}
	word := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }
	start := strings.LastIndexFunc(s[:at[0]], word) + 1
	end := strings.IndexFunc(s[at[1]:], word)
	if end < 0 {
		end = len(s) - at[1]
	}
	return s[start : at[1]+end]
}

// nearLines is the lines near line i, the app's words on the value: up to six
// above and two below, without blank lines at either end.
func nearLines(lines []string, i int) string {
	near := lines[max(0, i-6):min(len(lines), i+3)]
	for len(near) > 0 && strings.TrimSpace(near[0]) == "" {
		near = near[1:]
	}
	for len(near) > 0 && strings.TrimSpace(near[len(near)-1]) == "" {
		near = near[:len(near)-1]
	}
	out := make([]string, len(near))
	for k, l := range near {
		out[k] = strings.TrimRight(l, " \r")
		if len(out[k]) > 300 {
			out[k] = out[k][:300]
		}
	}
	return strings.Join(out, "\n")
}

// withholdBare withholds each value alone on its line below one that names
// a secret, as bareValue finds it: what PrintedValues shows people.
func withholdBare(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if _, ok := bareValue(lines, i); ok {
			lines[i] = strings.Replace(l, strings.TrimSpace(l), "<withheld>", 1)
			continue
		}
		lines[i] = withholdSaid(l)
	}
	return strings.Join(lines, "\n")
}

var (
	// saidWord calls a value a secret in a sentence; saidValue is what may
	// be it behind that word: what comes next, or after a colon or "is".
	saidWord  = regexp.MustCompile(`(?i)\b(?:passw(?:ord|ort|d)|kennwort|passphrase|token|(?:api|access|setup|licen[cs]e|recovery)[ -](?:key|code))\b["']?`)
	saidValue = regexp.MustCompile(`(?i)(?:^|[:=]|\b(?:is|to|ist|lautet|auf)\b)[ \t]*(\S{8,})`)
	aDay      = regexp.MustCompile(`^["'(\[]?\d{4}-\d\d-\d\d`)
)

// saidWithin is how far behind the word its value may stand, as in MySQL's
// "A temporary password is generated for root@localhost: x".
const saidWithin = 120

// withholdSaid takes out of line the value a sentence calls a password or a
// token ("The admin password is x", "--password x"), one that looks generated.
func withholdSaid(line string) string {
	at := saidWord.FindStringIndex(line)
	if at == nil {
		return line
	}
	head, rest := line[:at[1]], line[at[1]:]
	for _, m := range slices.Backward(saidValue.FindAllStringSubmatchIndex(rest[:min(len(rest), saidWithin)], -1)) {
		start, end := m[2], len(rest)
		if i := strings.IndexAny(rest[start:], " \t"); i >= 0 {
			end = start + i
		}
		v := strings.Trim(rest[start:end], "\"'`()[]{}.,;")
		if random(v) && !aDay.MatchString(v) {
			rest = rest[:start] + strings.Replace(rest[start:end], v, "<withheld>", 1) + rest[end:]
		}
	}
	return head + rest
}
