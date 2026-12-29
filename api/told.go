package api

import (
	"cmp"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Brief is what an AI gets of an answer that holds far more than it needs to
// go on (x-brief, E-1201), of each entry when it is a list: the fields, "a.b"
// for b of each a, and the operation that has all of one, if there is one. An
// operation has a brief, or the shared response it answers with.
type Brief struct {
	Keep  []string `json:"keep"`
	Whole string   `json:"whole"`
	// Long: only a long answer comes in short (E-1497, E-1648).
	Long bool `json:"long"`
}

// long is an answer whose entries in short tell more than all of each: some
// ten of them. A model reads it again with every step it takes, and pays for
// that each time (E-1648).
const long = 8000

// answer is what the contract says of an operation's answer.
type answer struct {
	brief *Brief // nil without one
	means *modeltext.Meaning
	// verbatim: its texts are somebody else's (x-verbatim).
	verbatim bool
}

// answers are what the contract says of each operation's answer, as method and
// path and by the path that calls it by name.
var answers = sync.OnceValue(func() map[string]*answer {
	type response struct {
		Ref     string `json:"$ref"`
		Brief   *Brief `json:"x-brief"`
		Content map[string]struct {
			Schema *schema `json:"schema"`
		} `json:"content"`
	}
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]response `json:"responses"`
			Schemas   map[string]*schema  `json:"schemas"`
		} `json:"components"`
	}
	out := map[string]*answer{}
	if Contract(&doc) != nil {
		return out // the contract's tests say what is wrong
	}
	m := meanings{doc.Components.Schemas, map[string]*modeltext.Meaning{}}
	for path, item := range doc.Paths {
		for method, raw := range item {
			var op struct {
				ID        string              `json:"operationId"`
				Brief     *Brief              `json:"x-brief"`
				Verbatim  bool                `json:"x-verbatim"`
				Responses map[string]response `json:"responses"`
			}
			if json.Unmarshal(raw, &op) != nil || op.ID == "" {
				continue // what all of the path's operations share
			}
			a := &answer{brief: op.Brief, verbatim: op.Verbatim, means: &modeltext.Meaning{}}
			for code, r := range op.Responses {
				if code[0] != '2' {
					continue
				}
				if r.Ref != "" {
					r = doc.Components.Responses[strings.TrimPrefix(r.Ref, "#/components/responses/")]
				}
				a.brief = cmp.Or(a.brief, r.Brief)
				a.means.Also = append(a.means.Also, m.of(r.Content["application/json"].Schema))
			}
			out[strings.ToUpper(method)+" "+path], out["/v0/operations/"+op.ID] = a, a
		}
	}
	return out
})

// schema is what of a JSON Schema tells how a value reads.
type schema struct {
	Ref    string             `json:"$ref"`
	Unit   string             `json:"x-unit"`
	Format string             `json:"format"`
	Props  map[string]*schema `json:"properties"`
	Items  *schema            `json:"items"`
	// Any is true, false or a schema.
	Any json.RawMessage `json:"additionalProperties"`
	All []*schema       `json:"allOf"`
	One []*schema       `json:"oneOf"`
	Or  []*schema       `json:"anyOf"`
}

// meanings are what the values of the contract's schemas are, each named one
// once: some hold themselves.
type meanings struct {
	schemas map[string]*schema
	named   map[string]*modeltext.Meaning
}

func (m meanings) of(s *schema) *modeltext.Meaning {
	if s == nil {
		return nil
	}
	if name, ok := strings.CutPrefix(s.Ref, "#/components/schemas/"); ok {
		if m.named[name] == nil {
			m.named[name] = &modeltext.Meaning{}
			if of := m.of(m.schemas[name]); of != nil {
				*m.named[name] = *of
			}
		}
		return m.named[name]
	}
	out := &modeltext.Meaning{Is: s.Unit, Of: map[string]*modeltext.Meaning{}, Each: m.of(s.Items)}
	if s.Format == "date-time" {
		out.Is = s.Format
	}
	var any schema
	if json.Unmarshal(s.Any, &any) == nil {
		out.Each = cmp.Or(out.Each, m.of(&any))
	}
	for name, p := range s.Props {
		out.Of[name] = m.of(p)
	}
	for _, more := range slices.Concat(s.All, s.One, s.Or) {
		out.Also = append(out.Also, m.of(more))
	}
	return out
}

// answerOf is what the contract says of the answer of the operation called with
// method at path.
func answerOf(method, path string) *answer {
	path, _, _ = strings.Cut(path, "?")
	if strings.HasPrefix(path, "/v0/operations/") {
		return cmp.Or(answers()[path], &answer{})
	}
	parts := strings.Split(path, "/")
	for at, b := range answers() {
		if of, template, _ := strings.Cut(at, " "); of == method && slices.EqualFunc(parts, strings.Split(template, "/"), func(part, name string) bool {
			return part == name || strings.HasPrefix(name, "{") && part != ""
		}) {
			return b
		}
	}
	return &answer{}
}

// Read is what the API answered to method at path in the words of Told and in
// full.
func Read(method, path string, body []byte, loc *time.Location) []byte {
	r := answerOf(method, path).reading(loc)
	r.Whole = true
	body, _ = modeltext.Light(body, nil, r)
	return body
}

func (a *answer) reading(loc *time.Location) modeltext.Reading {
	return modeltext.Reading{Meaning: a.means, Say: a.said(loc)}
}

// said is how a model reads a text or number of an answer: sizes as people say
// them, times by the clock in loc.
func (a *answer) said(loc *time.Location) func(is string, v any) any {
	return func(is string, v any) any {
		switch v := v.(type) {
		case json.Number:
			if n, err := v.Float64(); err == nil && is == "bytes" {
				return inwords.Size(int64(n))
			}
		case string:
			switch {
			case is == "date-time":
				return byClock(v, loc)
			case !a.verbatim:
				return inwords.LocalTimes(v, loc)
			}
		}
		return v
	}
}

// byClock is the time at, as RFC 3339 writes it, by the clock in loc.
func byClock(at string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.In(loc).Format(time.RFC3339Nano)
}

var (
	cutTimes = regexp.MustCompile(`"\d{4}-\d\d-\d\dT[0-9:.]+Z"`)
	cutSizes = regexp.MustCompile(`":(\d+)\b`)
)

// ToldPiece is a piece of an answer's JSON with every time as Told writes it,
// and with sizes every number: what of it is a size only the whole tells.
func ToldPiece(body string, sizes bool, loc *time.Location) string {
	body = cutTimes.ReplaceAllStringFunc(inwords.LocalTimes(body, loc), func(at string) string {
		return `"` + byClock(at[1:len(at)-1], loc) + `"`
	})
	if !sizes {
		return body
	}
	return cutSizes.ReplaceAllStringFunc(body, func(n string) string {
		b, err := strconv.ParseInt(n[2:], 10, 64)
		if err != nil {
			return n
		}
		return `":"` + inwords.Size(b) + `"`
	})
}

// Told is what the API answered to method at path as a model reads it, about n
// bytes at most: the same for the cell's agents and for people's own
// assistants. Times are by the clock in loc, and sizes as people say them: a
// model that converts them itself gets them wrong (E-1285).
func Told(method, path string, body []byte, n int, loc *time.Location) string {
	if ToolCalled(method, path) {
		return ofTool(body, n)
	}
	loc = cmp.Or(loc, time.UTC)
	said, a := modeltext.None(path, body), answerOf(method, path)
	reading := a.reading(loc)
	// Said only where it saves more than it costs to say.
	const note = "[without the fields that hold nothing]\n"
	whole, light := modeltext.Light(body, nil, reading)
	if b := a.brief; b != nil && !refused(body) && (!b.Long || len(whole) > min(n, long)) {
		if short, left := modeltext.Light(body, modeltext.Keep(b.Keep), reading); left {
			note := "[in short, without what is empty or no"
			if b.Long {
				note = "[long, so every entry is here in short"
			}
			if b.Whole != "" {
				note += ": " + b.Whole + " has all of one"
			}
			return said + note + "]\n" + modeltext.Answer(short, n)
		}
	}
	switch {
	case !light:
		body = whole
	case len(body)-len(whole) > 2*len(note):
		said, body = said+note, whole
	default:
		body = Read(method, path, body, loc)
	}
	return said + modeltext.Answer(body, n)
}

// refused tells an answer that says no.
func refused(body []byte) bool {
	var no struct {
		Error any `json:"error"`
	}
	return json.Unmarshal(body, &no) == nil && no.Error != nil
}

// ToolCalled tells a call of a tool of an app or of an outside MCP server, by
// its path or by name: the answer is the tool's.
func ToolCalled(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	if of, ok := strings.CutPrefix(path, "/v0/operations/"); ok && strings.Contains(of, "%20") {
		return true // "erp createDocument" (E-1287)
	}
	at := strings.Split(strings.TrimPrefix(path, "/v0/"), "/")
	return len(at) == 4 && (at[0] == "apps" || at[0] == "mcp-servers") && at[2] == "tools" ||
		slices.Contains([]string{"/v0/operations/callAppTool", "/v0/operations/callMCPTool"}, path)
}

// ofTool is what a tool answered, once and without what MCP wraps it in.
func ofTool(res []byte, n int) string {
	var how struct {
		Failed bool `json:"isError"`
	}
	failed := json.Unmarshal(res, &how) == nil && how.Failed
	switch out := modeltext.Tool(res); {
	case len(out) == 0 && failed:
		return "[the tool failed and does not say why]"
	case len(out) == 0:
		return "[done; the tool says nothing more]"
	case failed:
		return "[the tool did not do it, and says why]\n" + modeltext.Answer(out, n)
	default:
		return modeltext.Answer(out, n)
	}
}
