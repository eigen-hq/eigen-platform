package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// aiHost is where the played AI provider is, at a real one's address: whoever
// sets it up goes the way everyone goes.
const aiHost = "api.openai.com"

// model is that provider. It takes every key, except one that holds "wrong",
// and one that holds "empty" is of an account without credit: it gets the
// list and no answer, as at the real ones. It thinks nothing of its own: it
// says what a test told it to say.
type model struct {
	answers http.Handler

	mu   sync.Mutex
	cues []cue
	// asked is what people and platform asked it, the newest last.
	asked []agenttest.Conversation
}

// cue is what the model does once somebody says something: turn by turn, each
// a few tool calls or its last words.
type cue struct {
	// When is a regular expression on the last thing somebody said.
	When  string           `json:"when"`
	Turns []agenttest.Turn `json:"turns"`
	// Slow is how many seconds it thinks before each turn.
	Slow int `json:"slow"`

	when *regexp.Regexp
}

func newModel() *model {
	m := &model{}
	played := agenttest.Serve(m.next)
	played.List("gpt-6.2-sol", "gpt-6-luna", "text-embedding-3-small")
	m.answers = played.Config.Handler
	return m
}

func (m *model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); {
	case key == "" || strings.Contains(key, "wrong"):
		no(w, http.StatusUnauthorized, "invalid_request_error", "invalid_api_key", "Incorrect API key provided.")
	case strings.Contains(key, "empty") && r.Method == http.MethodPost:
		no(w, http.StatusTooManyRequests, "insufficient_quota", "insufficient_quota", "You exceeded your current quota, please check your plan and billing details.")
	default:
		m.answers.ServeHTTP(w, r)
	}
}

// no is how the provider refuses.
func no(w http.ResponseWriter, status int, kind, code, words string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": words, "type": kind, "param": nil, "code": code}})
}

// next is the model's next turn.
func (m *model) next(c agenttest.Conversation) (agenttest.Turn, error) {
	turn, slow := m.turn(c)
	time.Sleep(time.Duration(slow) * time.Second)
	return turn, nil
}

func (m *model) turn(c agenttest.Conversation) (turn agenttest.Turn, slow int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, c)
	for _, q := range slices.Backward(m.cues) {
		if q.when.MatchString(c.Last) && c.Since < len(q.Turns) {
			return read(q.Turns[c.Since], c.Results), q.Slow
		}
	}
	return agenttest.Turn{Text: "I have nothing to add."}, 0
}

// blank is a name in what the model says, such as {{left}}.
var blank = regexp.MustCompile(`{{(\w+)}}`)

// read is a turn with its blanks filled from what the tools answered just
// now: {{left}} is the value they gave under "left". So what a person reads,
// and what the model calls next, comes from the app, as it does from a real
// model.
func read(t agenttest.Turn, results []string) agenttest.Turn {
	answers := strings.ReplaceAll(strings.Join(results, "\n"), `\"`, `"`)
	value := func(b string) (raw, text string, ok bool) {
		got := regexp.MustCompile(`"` + strings.Trim(b, `"{}`) + `"\s*:\s*("([^"]*)"|[^",}\]\s]+)`).FindStringSubmatch(answers)
		if got == nil {
			return "", "", false
		}
		return got[1], strings.Trim(got[1], `"`), true
	}
	t.Text = blank.ReplaceAllStringFunc(t.Text, func(b string) string {
		if _, text, ok := value(b); ok {
			return text
		}
		return b
	})
	t.Calls = slices.Clone(t.Calls)
	for i, call := range t.Calls {
		in, err := json.Marshal(call.Input)
		if err != nil {
			continue
		}
		// A blank alone keeps its type, so that a number stays one.
		t.Calls[i].Input = json.RawMessage(blankValue.ReplaceAllStringFunc(string(in), func(b string) string {
			if raw, _, ok := value(b); ok {
				return raw
			}
			return b
		}))
	}
	return t
}

// blankValue is a blank that is a value of its own in JSON.
var blankValue = regexp.MustCompile(`"{{\w+}}"`)

// cue takes what the model is to say from now on; a later one comes first.
func (m *model) cue(w http.ResponseWriter, r *http.Request) {
	var q cue
	err := json.NewDecoder(r.Body).Decode(&q)
	if err == nil {
		q.when, err = regexp.Compile(q.When)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("what the model is to say: %v", err), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cues = append(m.cues, q)
}

// told answers what the model was asked so far.
func (m *model) told(w http.ResponseWriter, _ *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m.asked)
}
