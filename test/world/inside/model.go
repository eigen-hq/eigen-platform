package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// aiHost is where the played AI provider is, at a real one's address: whoever
// sets it up goes the way everyone goes.
const aiHost = "api.openai.com"

// model is that provider. It takes every key, except one that holds "wrong",
// and thinks nothing of its own: it says what a test told it to say.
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
	if key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); key == "" || strings.Contains(key, "wrong") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "Incorrect API key provided.", "type": "invalid_request_error", "code": "invalid_api_key"}})
		return
	}
	m.answers.ServeHTTP(w, r)
}

// next is the model's next turn.
func (m *model) next(c agenttest.Conversation) (agenttest.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, c)
	for _, q := range slices.Backward(m.cues) {
		if q.when.MatchString(c.Last) && c.Since < len(q.Turns) {
			return q.Turns[c.Since], nil
		}
	}
	return agenttest.Turn{Text: "I have nothing to add."}, nil
}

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
