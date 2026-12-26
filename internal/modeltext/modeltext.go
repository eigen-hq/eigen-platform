// Package modeltext writes what the platform answers the way a model reads it
// best, and reads what a model writes: the same for the cell's agents and for
// people's own assistants.
package modeltext

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// None says of an empty list that a filter made it so, or "": a model
// takes nothing found for nothing there (E-845).
func None(path string, body []byte) string {
	_, query, _ := strings.Cut(path, "?")
	var list []json.RawMessage
	if query == "" || json.Unmarshal(body, &list) != nil || list == nil || len(list) > 0 {
		return ""
	}
	if q, err := url.QueryUnescape(query); err == nil {
		query = q
	}
	return "[nothing found with " + query + ". That does not show that it is not there: call this without it and look through all before you say so]\n"
}

// Description is what the contract says of an operation, without the numbers
// of the decisions it names: they are for those who build the platform.
func Description(s string) string {
	return strings.TrimSpace(forTheRecord.ReplaceAllString(s, ""))
}

var forTheRecord = regexp.MustCompile(`\s*\([^()]*\bE-\d+[^()]*\)`)

// FirstSentence is the start of a tool's description on one line, enough to
// know what the tool is for.
func FirstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.IndexAny(s, ".:"); i > 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "..."
	}
	return s
}

// Start is what a text says first: its whole sentences within n bytes, or as
// many of its words as fit, with … where something is missing.
func Start(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	if i := strings.LastIndex(s[:n], ". "); i > 0 {
		return s[:i+1] + " …"
	}
	if i := strings.LastIndex(s[:n], " "); i > 0 {
		return s[:i] + " …"
	}
	return Cut(s, n)
}

// Tool is what an app's MCP tool answered, once: a tool puts its data beside
// its text and writes it out there again (MCP: "for backwards compatibility"),
// and a model pays for both.
func Tool(res []byte) []byte {
	var out struct {
		Data    json.RawMessage `json:"structuredContent"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
			Kind string `json:"mimeType"`
			URI  string `json:"uri"`
			Of   struct {
				Text string `json:"text"`
				URI  string `json:"uri"`
			} `json:"resource"`
		} `json:"content"`
	}
	if json.Unmarshal(res, &out) != nil || out.Content == nil && len(out.Data) == 0 {
		return res // nothing a tool said
	}
	var said []string
	for _, c := range out.Content {
		text := c.Text + c.Of.Text
		switch {
		case text != "" && json.Valid([]byte(text)) && len(out.Data) > 0:
			continue // the data once more
		case text != "":
			said = append(said, text)
		case c.Type == "text":
		default:
			said = append(said, "["+strings.Join(slices.DeleteFunc([]string{c.Type, c.Kind, c.URI + c.Of.URI}, func(s string) bool { return s == "" }), ", ")+": not shown here]")
		}
	}
	if len(out.Data) > 0 && string(out.Data) != "null" {
		said = append(said, string(out.Data))
	}
	return []byte(strings.Join(said, "\n"))
}

// Answer is an answer of the API as the model reads it, about n bytes at
// most. How many entries a list has, or each list of an object, stands
// before it, so the number is the platform's and not the model's count. A
// list too long keeps every entry and loses its largest fields instead: with
// the middle cut out, the agent would speak for apps it never saw.
func Answer(body []byte, n int) string {
	var list []json.RawMessage
	if json.Unmarshal(body, &list) != nil || list == nil {
		return counts(body) + Cut(string(body), n)
	}
	said := fmt.Sprintf("[%d in this list]\n", len(list))
	if len(body) <= n {
		return said + string(body)
	}
	entries, size := make([]map[string]json.RawMessage, len(list)), map[string]int{}
	for i, raw := range list {
		if json.Unmarshal(raw, &entries[i]) != nil {
			return said + Cut(string(body), n)
		}
		for k, v := range entries[i] {
			size[k] += len(v)
		}
	}
	var left []string
	for len(body) > n && len(size) > 1 {
		big := ""
		for k := range size {
			if big == "" || size[k] > size[big] || size[k] == size[big] && k < big {
				big = k
			}
		}
		delete(size, big)
		left = append(left, big)
		for _, e := range entries {
			delete(e, big)
		}
		short, err := json.Marshal(entries)
		if err != nil {
			return said + Cut(string(body), n)
		}
		body = short
	}
	return said + "[too long, so every entry is here without: " + strings.Join(left, ", ") + ". Read one alone for those]\n" + Cut(string(body), n)
}

// Fields are the fields an answer keeps, each with what it keeps of its own
// object; nil keeps everything.
type Fields map[string]Fields

// Keep is the fields named, "a.b" for b in the object or the objects of a.
func Keep(names []string) Fields {
	out := Fields{}
	for _, name := range names {
		at := out
		for {
			head, rest, deeper := strings.Cut(name, ".")
			if !deeper {
				at[head] = nil
				break
			}
			if at[head] == nil {
				at[head] = Fields{}
			}
			at, name = at[head], rest
		}
	}
	return out
}

// Meaning is what the values of an answer are where that is more than their kind
// of JSON, such as a size in bytes or a time. Of are the fields of an object,
// Each is every entry of a list and every other field, Also is what else is
// said of the same value.
type Meaning struct {
	Is   string
	Of   map[string]*Meaning
	Each *Meaning
	Also []*Meaning
}

// field is the meaning of the field name, or of an entry of a list for "".
func (s *Meaning) field(name string) *Meaning {
	if s == nil {
		return nil
	}
	if f := s.Of[name]; f != nil && name != "" {
		return f
	}
	for _, more := range s.Also {
		if f := more.field(name); f != nil {
			return f
		}
	}
	return s.Each
}

func (s *Meaning) is() string {
	if s == nil {
		return ""
	}
	is := s.Is
	for _, more := range s.Also {
		is = cmp.Or(is, more.is())
	}
	return is
}

// Reading is how a model reads the texts and numbers of an answer: Say
// gives each in its words, from what the meaning says it is, "" where it says
// nothing.
type Reading struct {
	Meaning *Meaning
	Say     func(is string, v any) any
	// Whole keeps the fields that hold nothing.
	Whole bool

	of string // what the object or list it is in is
}

func (r Reading) at(name string) Reading {
	return Reading{r.Meaning.field(name), r.Say, r.Whole, r.is()}
}

func (r Reading) is() string { return cmp.Or(r.Meaning.is(), r.of) }

// Light is a JSON answer as r reads it, without the fields that hold nothing
// (null, "", [] and {}) and with <, > and & as they are, in the order it came.
// keep, when it is not nil, leaves only its fields, and of those none that is
// no (false). What is no JSON stays as it is. The second result says that a
// field is missing. Otherwise false and 0 stay: they are answers.
func Light(body []byte, keep Fields, r Reading) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var out bytes.Buffer
	left, err := light(dec, &out, keep, r)
	if err != nil || dec.More() || out.Len() == 0 {
		return body, false
	}
	return out.Bytes(), left
}

// light copies the next value of dec to out and tells whether it left a
// field out.
func light(dec *json.Decoder, out *bytes.Buffer, keep Fields, r Reading) (bool, error) {
	t, err := dec.Token()
	if err != nil {
		return false, err
	}
	open, ok := t.(json.Delim)
	if !ok {
		if r.Say != nil {
			t = r.Say(r.is(), t)
		}
		return false, plain(out, t)
	}
	left, first := false, true
	out.WriteByte(byte(open))
	for dec.More() {
		before, of, drop, name := out.Len(), keep, false, ""
		if !first {
			out.WriteByte(',')
		}
		if open == '{' {
			t, err := dec.Token()
			if err != nil {
				return false, err
			}
			name = t.(string)
			if keep != nil {
				_, kept := keep[name]
				of, drop = keep[name], !kept
			}
			if err := plain(out, name); err != nil {
				return false, err
			}
			out.WriteByte(':')
		}
		at := out.Len()
		in, err := light(dec, out, of, r.at(name))
		if err != nil {
			return false, err
		}
		if open == '{' && !r.Whole {
			switch string(out.Bytes()[at:]) {
			case "null", `""`, "[]", "{}":
				drop = true
			case "false":
				drop = drop || keep != nil
			}
		}
		left = left || in || drop
		if drop {
			out.Truncate(before)
			continue
		}
		first = false
	}
	end, err := dec.Token()
	if err != nil {
		return false, err
	}
	out.WriteByte(byte(end.(json.Delim)))
	return left, nil
}

// plain writes v as JSON without the escapes HTML needs.
func plain(out *bytes.Buffer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	out.Truncate(out.Len() - 1) // the line's end
	return nil
}

// counts says how many entries each longer list of a JSON object has, or
// "": a few entries a model counts right, and most objects are one thing
// with short lists of its own.
func counts(body []byte) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return ""
	}
	var found []string
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		var list []json.RawMessage
		if json.Unmarshal(fields[k], &list) == nil && len(list) > 4 {
			found = append(found, fmt.Sprintf("%d in %s", len(list), k))
		}
	}
	if len(found) == 0 {
		return ""
	}
	return "[" + strings.Join(found, ", ") + "]\n"
}

// Cut keeps at most n bytes of s: a third of them from its start and
// the rest from its end, where logs and lists matter most, cut on whole
// characters, with a line between that says how many bytes it left out.
func Cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// The marker for all of s is the longest one the cut can need.
	keep := n - len(fmt.Sprintf("\n[%d bytes left out]\n", len(s)))
	i, j := keep/3, len(s)-(keep-keep/3)
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	for j < len(s) && !utf8.RuneStart(s[j]) {
		j++
	}
	return fmt.Sprintf("%s\n[%d bytes left out]\n%s", s[:i], j-i, s[j:])
}
