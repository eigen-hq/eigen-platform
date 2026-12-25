package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Brief is what an AI gets of an answer that holds far more than it needs to
// go on (x-brief, E-1201), of each entry when it is a list: the fields, "a.b"
// for b of each a, and the operation that has all of one, if there is one. An
// operation has a brief, or the shared response it answers with.
type Brief struct {
	Keep  []string `json:"keep"`
	Whole string   `json:"whole"`
}

// briefs are the operations with x-brief, as method and path and by the path
// that calls them by name.
var briefs = sync.OnceValue(func() map[string]*Brief {
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]struct {
				Brief *Brief `json:"x-brief"`
			} `json:"responses"`
		} `json:"components"`
	}
	out := map[string]*Brief{}
	if yaml.Unmarshal(OpenAPI, &doc) != nil {
		return out // the contract's tests say what is wrong
	}
	for path, item := range doc.Paths {
		for method, raw := range item {
			var op struct {
				ID        string `json:"operationId"`
				Brief     *Brief `json:"x-brief"`
				Responses map[string]struct {
					Ref string `json:"$ref"`
				} `json:"responses"`
			}
			if json.Unmarshal(raw, &op) != nil || op.ID == "" {
				continue // what all of the path's operations share
			}
			for code, answer := range op.Responses {
				if b := doc.Components.Responses[strings.TrimPrefix(answer.Ref, "#/components/responses/")].Brief; b != nil && code[0] == '2' {
					op.Brief = b
				}
			}
			if op.Brief != nil {
				out[strings.ToUpper(method)+" "+path], out["/v0/operations/"+op.ID] = op.Brief, op.Brief
			}
		}
	}
	return out
})

// briefOf is the brief of the operation called with method at path.
func briefOf(method, path string) *Brief {
	path, _, _ = strings.Cut(path, "?")
	if strings.HasPrefix(path, "/v0/operations/") {
		return briefs()[path]
	}
	parts := strings.Split(path, "/")
	for at, b := range briefs() {
		if of, template, _ := strings.Cut(at, " "); of == method && slices.EqualFunc(parts, strings.Split(template, "/"), func(part, name string) bool {
			return part == name || strings.HasPrefix(name, "{") && part != ""
		}) {
			return b
		}
	}
	return nil
}

// Told is what the API answered to method at path as a model reads it, about n
// bytes at most: the same for the cell's agents and for people's own
// assistants.
func Told(method, path string, body []byte, n int) string {
	if toolCalled(method, path) {
		return ofTool(body, n)
	}
	said := modeltext.None(path, body)
	if b := briefOf(method, path); b != nil && !refused(body) {
		if short, left := modeltext.Light(body, modeltext.Keep(b.Keep)); left {
			note := "[in short, without what is empty or no"
			if b.Whole != "" {
				note += ": " + b.Whole + " has all of one"
			}
			return said + note + "]\n" + modeltext.Answer(short, n)
		}
	}
	// Said only where it saves more than it costs to say.
	const note = "[without the fields that hold nothing]\n"
	short, left := modeltext.Light(body, nil)
	switch {
	case !left:
		body = short
	case len(body)-len(short) > 2*len(note):
		said, body = said+note, short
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

// toolCalled tells a call of a tool of an app or of an outside MCP server, by
// its path or by name: the answer is the tool's.
func toolCalled(method, path string) bool {
	if method != http.MethodPost {
		return false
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
