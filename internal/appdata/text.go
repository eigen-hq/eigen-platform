package appdata

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	mdtable "github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
)

var markdown = converter.NewConverter(converter.WithPlugins(base.NewBasePlugin(), commonmark.NewCommonmarkPlugin(), mdtable.NewTablePlugin()))

var (
	htmlTag = regexp.MustCompile(`(?i)</?(p|div|br|ul|ol|li|h[1-6]|strong|em|b|i|span|a|table|tr|td|blockquote|pre|code|img|section|article)(\s[^<>]*)?/?>`)
	address = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:(//)?\S+$`)
	// secretWords are in the name of a column that people keep to
	// themselves, or programs do. Its values are never asked for.
	secretWords = regexp.MustCompile(`(?i)(passw|passwd|passphrase|secret|token|hash|salt|priv(ate)?_?key|api_?key|access_?key|signing|encrypt|cipher|credential|session|cookie|csrf|totp|otp(_|$)|mfa|two_?factor|2fa|recovery|backup_?code|nonce|verifier|signature|jwt|oauth|webhook)`)
)

// prose tells whether s holds words of people: a few words of letters, not
// a code, an address or a program's own format.
func prose(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || address.MatchString(s) || s[0] == '{' || s[0] == '[' {
		return false
	}
	if len(s) > 4000 {
		s = strings.ToValidUTF8(s[:4000], "")
	}
	words, letters, wide, all := 0, 0, 0, 0
	for _, w := range strings.Fields(s) {
		in := 0
		for _, c := range w {
			all++
			switch {
			case unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai):
				wide++
				letters++
			case unicode.IsLetter(c):
				in++
			}
		}
		letters += in
		if in >= 2 && in <= 30 && in*2 > utf8.RuneCountInString(w) {
			words++
		}
	}
	return (words >= 3 || wide >= 6) && letters*2 > all
}

// wordy tells whether s names something: a word at least, no code.
func wordy(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && len(s) <= 400 && !random(s) && !address.MatchString(s) && s[0] != '{' && s[0] != '[' && strings.ContainsFunc(s, unicode.IsLetter)
}

// random tells whether s looks made by a machine: a key, a hash, an id. No
// one searches for it, and it may open something.
func random(s string) bool {
	if len(s) < 16 || strings.ContainsAny(s, " \n\t@") {
		return false
	}
	digits, upper, lower, other, turns := 0, 0, 0, 0, 0
	var last int
	for _, c := range s {
		is := 0
		switch {
		case c >= '0' && c <= '9':
			digits++
			is = 1
		case c >= 'A' && c <= 'Z':
			upper++
			is = 2
		case c >= 'a' && c <= 'z':
			lower++
			is = 3
		case strings.ContainsRune("-_+/=.:$", c):
			other++
		default:
			return false // a word of a language
		}
		if is != 0 && last != 0 && is != last {
			turns++
		}
		if is != 0 {
			last = is
		}
	}
	// A file's name or a long word turns rarely between digits and letters.
	return digits > 0 && turns*5 >= len(s)-other || upper > 0 && lower > 0 && turns*3 >= len(s)-other
}

// harvest is what people wrote in a JSON value, as editors keep it: every
// text in it, in order, without what programs keep beside it.
func harvest(raw string) string {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	var out strings.Builder
	// Read token by token, as a map would lose the order.
	type level struct {
		list bool
		key  string
		// open: the next string is a key.
		open bool
	}
	at := []level{{list: true}}
	// closed is how much ended since the last piece of text: an editor cuts
	// a line into pieces of one look, each an object in the same list.
	closed := 100
	for out.Len() < partBytes*maxParts {
		t, err := d.Token()
		if err != nil {
			break
		}
		top := &at[len(at)-1]
		switch v := t.(type) {
		case json.Delim:
			switch v {
			case '{', '[':
				at = append(at, level{list: v == '[', open: v == '{', key: top.key})
				continue
			case ']':
				closed += 100
			default:
				closed++
			}
			at = at[:max(1, len(at)-1)]
			top = &at[len(at)-1]
		case string:
			if !top.list && top.open {
				top.key, top.open = v, false
				continue
			}
			key := strings.ToLower(top.key)
			switch {
			case secretWords.MatchString(key) || random(v) || address.MatchString(v):
			case editorText[key] && strings.TrimSpace(v) != "" || prose(v):
				if piece := key == "text" || key == "insert"; out.Len() > 0 && (!piece || closed > 1) {
					out.WriteByte('\n')
				}
				out.WriteString(v)
				closed = 0
			}
		}
		top.open = !top.list
	}
	text := strings.TrimSpace(out.String())
	if htmlTag.MatchString(text) {
		text = plain(text)
	}
	return text
}

// editorText are the names editors give what people typed: ProseMirror,
// TipTap, Slate, Lexical, Editor.js, Quill, Etherpad.
var editorText = map[string]bool{"text": true, "insert": true, "content": true, "title": true, "caption": true, "heading": true, "plaintext": true, "markdown": true}

// plain turns what an editor made (HTML) into text that keeps its lists,
// headings and tables.
func plain(s string) string {
	md, err := markdown.ConvertString(s)
	if err != nil {
		return s
	}
	return md
}

// written is a value's text as people wrote it.
func written(s string, k kind) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if k == kindData || (s[0] == '{' || s[0] == '[') && json.Valid([]byte(s)) {
		return harvest(s)
	}
	if isCard(s) {
		return card(s)
	}
	if n := len(htmlTag.FindAllStringIndex(s[:min(len(s), 20000)], 3)); n >= 2 {
		return plain(s)
	}
	return s
}

// isCard tells whether s is iCalendar or vCard, as calendars and address
// books keep their entries.
func isCard(s string) bool {
	return len(s) > 14 && (strings.EqualFold(s[:15], "BEGIN:VCALENDAR") || strings.EqualFold(s[:11], "BEGIN:VCARD"))
}

// cardWords are what a card tells, in words people read; empty for what
// needs none.
var cardWords = map[string]string{
	"SUMMARY": "", "FN": "", "DESCRIPTION": "", "NOTE": "", "DTSTART": "Start", "DTEND": "End", "DUE": "Due", "LOCATION": "Location", "STATUS": "Status", "RRULE": "Repeats",
	"ORGANIZER": "Organizer", "ATTENDEE": "Attendee", "CATEGORIES": "Categories", "ORG": "Company", "TITLE": "Role", "EMAIL": "Email", "TEL": "Phone", "ADR": "Address", "BDAY": "Birthday", "URL": "Web",
}

// card is what people wrote in a calendar's or an address book's entries.
func card(s string) string {
	s = strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(s)
	unescape := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)
	var out strings.Builder
	var first, rest []string
	flush := func() {
		if len(first)+len(rest) > 0 {
			out.WriteString(strings.Join(append(first, rest...), "\n") + "\n\n")
		}
		first, rest = nil, nil
	}
	skip := ""
	for line := range strings.Lines(s) {
		head, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || strings.TrimSpace(v) == "" {
			continue
		}
		name, params, _ := strings.Cut(strings.ToUpper(head), ";")
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			name = name[i+1:]
		}
		v = strings.TrimSpace(v)
		switch {
		case name == "BEGIN" && (strings.EqualFold(v, "VTIMEZONE") || strings.EqualFold(v, "VALARM")):
			skip = v
		case name == "END" && skip != "":
			if strings.EqualFold(v, skip) {
				skip = ""
			}
		case name == "END":
			flush()
		case skip != "" || strings.Contains(params, "ENCODING=B"):
		default:
			label, ok := cardWords[name]
			if !ok {
				continue
			}
			switch name {
			case "DTSTART", "DTEND", "DUE", "BDAY":
				v = cardTime(v)
			case "ATTENDEE", "ORGANIZER":
				v = strings.TrimPrefix(strings.TrimPrefix(v, "mailto:"), "MAILTO:")
			case "ADR", "ORG":
				v = strings.Join(strings.FieldsFunc(unescape.Replace(strings.ReplaceAll(v, ";", "\x00")), func(r rune) bool { return r == 0 }), ", ")
			default:
				v = unescape.Replace(v)
			}
			switch {
			case name == "SUMMARY" || name == "FN":
				first = append([]string{v}, first...)
			case label == "":
				first = append(first, v)
			case v != "":
				rest = append(rest, label+": "+v)
			}
		}
	}
	flush()
	return strings.TrimSpace(out.String())
}

func cardTime(v string) string {
	for form, as := range map[string]string{"20060102T150405Z": "2006-01-02 15:04 UTC", "20060102T150405": "2006-01-02 15:04", "20060102": "2006-01-02"} {
		if t, err := time.Parse(form, v); err == nil {
			return t.Format(as)
		}
	}
	return v
}

// say is a database's value as text, empty for none.
func say(v any, k kind, name string) string {
	switch v := v.(type) {
	case nil:
		return ""
	case time.Time:
		return sayTime(v)
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case []byte:
		return say(string(v), k, name)
	case string:
		if !utf8.ValidString(v) {
			return ""
		}
		switch k {
		case kindYesNo:
			switch strings.ToLower(v) {
			case "1", "t", "true", "y", "yes":
				return "yes"
			case "0", "f", "false", "n", "no":
				return "no"
			}
		case kindNumber:
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return say(n, k, name)
			}
		case kindTime:
			for _, form := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05", "2006-01-02"} {
				if t, err := time.Parse(form, v); err == nil {
					return sayTime(t)
				}
			}
		}
		return strings.TrimSpace(v)
	case int64:
		if k == kindYesNo {
			return say(v != 0, k, name)
		}
		if timeName.MatchString(name) {
			// Seconds or milliseconds since 1970, from 2001 on.
			switch {
			case v > 1e9 && v < 1e10:
				return sayTime(time.Unix(v, 0))
			case v > 1e12 && v < 1e13:
				return sayTime(time.UnixMilli(v))
			case v == 0:
				return ""
			}
		}
		return strconv.FormatInt(v, 10)
	case int32:
		return say(int64(v), k, name)
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1e15 {
			return say(int64(v), k, name)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func sayTime(t time.Time) string {
	t = t.UTC()
	if t.Year() < 1900 || t.Unix() == 0 {
		return ""
	}
	if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04 UTC")
}

var (
	camel = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	gap   = regexp.MustCompile(`[_\-.\s]+`)
)

// tokens are the words of a table's or a column's name.
func tokens(name string) []string {
	return strings.Fields(gap.ReplaceAllString(strings.ToLower(camel.ReplaceAllString(name, "$1 $2")), " "))
}

// title is a name in words people read: due_date is Due date.
func title(name string) string {
	s := strings.Join(tokens(name), " ")
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return name
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// oneLine is s as a title: its first line, cut.
func oneLine(s string, most int) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#*->• \t"))
		if line == "" || !strings.ContainsFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		if r := []rune(line); len(r) > most {
			cut := string(r[:most-3])
			if i := strings.LastIndexByte(cut, ' '); i > most/2 {
				cut = cut[:i]
			}
			return cut + "..."
		}
		return line
	}
	return ""
}
